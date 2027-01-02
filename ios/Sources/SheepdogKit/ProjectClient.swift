import Foundation

/// The daemon answered a project's request with no, and says why.
public struct ProjectRefusal: LocalizedError, Equatable, Sendable {
    public var status: Int
    /// One of `projects.Code…`, for the few that the app treats apart.
    public var code: String
    public var message: String
    public var fix: String?

    public init(status: Int, code: String, message: String, fix: String? = nil) {
        self.status = status
        self.code = code
        self.message = message
        self.fix = fix
    }

    /// What happened, then what to do.
    public var sentence: String {
        [message, fix ?? ""].map(\.trimmed).filter { !$0.isEmpty }.joined(separator: " ")
    }

    public var errorDescription: String? { sentence }

    /// The project, the thread or the item went away meanwhile.
    public var isGone: Bool { ["unknown_project", "unknown_thread", "unknown_item"].contains(code) }

    /// Another folder is the way out: it stands at the folder.
    public var isAboutFolder: Bool { ["folder", "folder_taken", "factory_running"].contains(code) }

    init?(data: Data, status: Int) {
        struct Body: Decodable { let code: String?, error: String?, fix: String? }
        guard let body = try? JSONDecoder().decode(Body.self, from: data), let code = body.code, !code.isEmpty else { return nil }
        self.init(status: status, code: code, message: body.error ?? "", fix: body.fix)
    }

    /// A failed act in words for where it was tapped. The daemon's refusals are sentences already, but
    /// for `proof_required`.
    public static func words(_ error: Error, linkUsable: Bool, computer: String) -> String {
        if let refusal = error as? ProjectRefusal {
            guard refusal.code != "proof_required" else {
                return "\(computer) no longer knows this device. Pair it again in Settings ▸ \(computer), then try again."
            }
            return refusal.sentence.nonEmpty ?? "\(computer) did not take it. Try again."
        }
        if case let .rejected(_, message) = error as? DaemonError, let message = message.trimmed.nonEmpty {
            return message.prefix(1).uppercased() + message.dropFirst() + (message.hasSuffix(".") ? "" : ".")
        }
        return RequestFailure(error, linkUsable: linkUsable, name: computer).message
    }
}

/// How words for the lead went.
public struct ProjectSaid: Decodable, Equatable, Sendable {
    /// They wait in the lead's held message.
    public var isHeld: Bool
    /// The results that went with them.
    public var included: Int
    /// They were the first ones, and started the lead: they are the project's goal now.
    public var started: Bool

    private enum CodingKeys: String, CodingKey { case kind, included, started }

    public init(isHeld: Bool = false, included: Int = 0, started: Bool = false) {
        self.isHeld = isHeld
        self.included = included
        self.started = started
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        isHeld = c.string(.kind) == "held"
        included = c.read(.included) ?? 0
        started = c.read(.started) ?? false
    }
}

/// What a new project starts with. Empty: the daemon's own choice.
public struct ProjectStart: Equatable, Sendable {
    public var folder: String
    /// Without one nothing starts yet (`Projects.optionalGoalFeature`).
    public var goal: String
    public var name: String
    public var kind: String
    public var model: String
    public var effort: String

    public init(folder: String, goal: String, name: String = "", kind: String = "", model: String = "", effort: String = "") {
        self.folder = folder
        self.goal = goal
        self.name = name
        self.kind = kind
        self.model = model
        self.effort = effort
    }

    var body: [String: Any] {
        var body = ["folder": folder]
        for (key, value) in [("goal", goal), ("name", name), ("kind", kind), ("model", model), ("effort", effort)] where !value.trimmed.isEmpty {
            body[key] = value.trimmed
        }
        return body
    }
}

/// An act of the owner that answers with the whole project.
public enum ProjectAct: Equatable, Sendable {
    case stopAll
    case goOn
    /// The same conversation again in a new terminal.
    case reopenLead
    case freshLead
    case settings(name: String?, atOnce: Int?)
    case archive(Bool)
    /// `option` counts from 0.
    case choose(Int64, option: Int)
    case answer(Int64, words: String)
    case dismiss(Int64)
    case addNote(String, pinned: Bool)
    case pinNote(Int64, Bool)
    case deleteNote(Int64)
    case stopThread(String)
    case closeThread(String)
    /// Suggestions of a card become threads, in this order.
    case startSuggested(card: Int64, [String])
    /// What was ready then was on the screen: it is not new on the owner's other devices.
    case opened(Date)

    /// The route below `/api/projects/{id}`, its method and body.
    var request: (path: String, method: String, body: [String: Any]?) {
        switch self {
        case .stopAll: return ("stop", "POST", [:])
        case .goOn: return ("continue", "POST", [:])
        case .reopenLead: return ("lead", "POST", ["how": "reopen"])
        case .freshLead: return ("lead", "POST", ["how": "fresh"])
        case let .settings(name, atOnce):
            var body: [String: Any] = [:]
            if let name = name?.trimmed.nonEmpty { body["name"] = name }
            if let atOnce { body["at_once"] = atOnce }
            return ("settings", "POST", body)
        case let .archive(on): return ("archive", "POST", ["on": on])
        case let .choose(n, option): return ("decisions/\(n)", "POST", ["option": option])
        case let .answer(n, words): return ("decisions/\(n)", "POST", ["text": words.trimmed])
        case let .dismiss(n): return ("decisions/\(n)", "POST", ["dismiss": true])
        case let .addNote(text, pinned): return ("notes", "POST", ["text": text.trimmed, "pinned": pinned])
        case let .pinNote(n, on): return ("notes/\(n)", "POST", ["pinned": on])
        case let .deleteNote(n): return ("notes/\(n)", "DELETE", nil)
        case let .stopThread(id): return ("threads/\(DaemonClient.pathPart(id))/stop", "POST", [:])
        case let .closeThread(id): return ("threads/\(DaemonClient.pathPart(id))/close", "POST", [:])
        case let .startSuggested(card, items): return ("suggestions/\(card)/start", "POST", ["items": items])
        case let .opened(ready): return ("opened", "POST", ["ready_at": RFC3339Date.string(from: ready)])
        }
    }

    /// Taps that mean the same share a key, so a second one joins the first. All answers of one decision do.
    public var key: String {
        switch self {
        case let .choose(n, _), let .answer(n, _), let .dismiss(n): "decision.\(n)"
        case let .pinNote(n, _), let .deleteNote(n): "note.\(n)"
        case let .addNote(text, _): "note.\(text)"
        case .reopenLead, .freshLead: "lead"
        case .stopAll: "stop"
        case .goOn: "continue"
        case .settings: "settings"
        case .archive: "archive"
        case let .stopThread(id), let .closeThread(id): "thread.\(id)"
        // All starts of a card: a second tap joins the first.
        case let .startSuggested(card, _): "suggested.\(card)"
        case .opened: "opened"
        }
    }

    /// Stop waits until the turns have ended, and a lead takes as long as a new agent.
    var timeout: TimeInterval {
        switch self {
        case .stopAll, .reopenLead, .freshLead, .stopThread: 60
        case .startSuggested: 100
        default: 30
        }
    }

    /// False: one request, whatever becomes of it. Without an answer the project is read again instead,
    /// so that no thread starts twice.
    var repeats: Bool {
        if case .startSuggested = self { false } else { true }
    }
}

/// The requests of projects. `DaemonClient` is the real one; the tests pass their own.
public protocol ProjectRequests: AnyObject, Sendable {
    func projects() async throws -> ProjectList
    func project(_ id: String) async throws -> ProjectDetail
    func startProject(_ start: ProjectStart) async throws -> ProjectHead
    func say(project id: String, text: String) async throws -> ProjectSaid
    func act(project id: String, _ act: ProjectAct) async throws -> ProjectDetail
}

extension DaemonClient: ProjectRequests {
    /// An id as one part of a path.
    static func pathPart(_ id: String) -> String {
        var allowed = CharacterSet.urlPathAllowed
        allowed.remove(charactersIn: "/%?#")
        return id.addingPercentEncoding(withAllowedCharacters: allowed) ?? id
    }

    private static func projectPath(_ id: String, _ rest: String = "") -> String {
        "/api/projects/\(pathPart(id))" + (rest.isEmpty ? "" : "/\(rest)")
    }

    public func projects() async throws -> ProjectList {
        try await project(ProjectList.self, path: "/api/projects")
    }

    public func project(_ id: String) async throws -> ProjectDetail {
        try await project(ProjectDetail.self, path: Self.projectPath(id))
    }

    public func startProject(_ start: ProjectStart) async throws -> ProjectHead {
        try await project(ProjectHead.self, path: "/api/projects", method: "POST", body: start.body)
    }

    public func say(project id: String, text: String) async throws -> ProjectSaid {
        try await project(ProjectSaid.self, path: Self.projectPath(id, "say"), method: "POST", body: ["text": text])
    }

    public func act(project id: String, _ act: ProjectAct) async throws -> ProjectDetail {
        let request = act.request
        return try await project(ProjectDetail.self, path: Self.projectPath(id, request.path), method: request.method, body: request.body)
    }

    /// One chat over all leads, in the shape of an agent's.
    public func projectChat(_ id: String, _ ask: AgentChatLog.Ask = .newest) async throws -> AgentChatPage {
        try await chatPage(encodedPath: Self.projectPath(id, "chat"), ask)
    }

    public func projectChatImage(_ id: String, ref: String) async throws -> Data {
        try await chatPicture(encodedPath: Self.projectPath(id, "chat/image"), ref: ref)
    }

    private func project<T: Decodable>(_ type: T.Type, path: String, method: String = "GET", body: [String: Any]? = nil) async throws -> T {
        let data = try body.map { try JSONSerialization.data(withJSONObject: $0) }
        let request = try request(encodedPath: path, method: method, body: data)
        let (reply, response) = try await perform(request)
        guard let http = response as? HTTPURLResponse else { throw DaemonError.malformed("no HTTP response") }
        switch http.statusCode {
        case 200 ..< 300:
            do {
                return try DaemonClient.decoder.decode(T.self, from: reply)
            } catch {
                throw DaemonError.malformed("the project did not decode")
            }
        case 401:
            throw DaemonError.unauthorized(endpoint: endpoint.display)
        default:
            if let refusal = ProjectRefusal(data: reply, status: http.statusCode) { throw refusal }
            let object = (try? JSONSerialization.jsonObject(with: reply)) as? [String: Any]
            throw DaemonError.rejected(status: http.statusCode, message: object?["error"] as? String ?? "")
        }
    }
}
