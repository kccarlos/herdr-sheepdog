import Foundation

/// The factory's wire shapes and `DaemonClient` routes: the heads in
/// `/api/state`'s `factory`, the `factory` object on a `fask-` question,
/// and the read-only views the project page reads. Go's `internal/factory`
/// (`ProjectHead`, `ProjectView`, `GraphView`) and `internal/web/factory.go`
/// are the source of truth (dev/reference/ws-contract.md "Factory").
/// At the state boundary, malformed factory heads and card metadata are dropped.

/// A project's state word. Anything else reads as `.unknown`, as `Agent.State`.
public enum FactoryProjectState: String, Codable, Equatable, Sendable {
    case running, stopped, finished, unknown

    public init(from decoder: Decoder) throws {
        let raw = try decoder.singleValueContainer().decode(String.self)
        self = FactoryProjectState(rawValue: raw) ?? .unknown
    }
}

/// The open alert of a project: shown as the daemon wrote it.
public struct FactoryProjectAlert: Codable, Equatable, Hashable, Sendable {
    public var kind: String
    public var cause: String
    public var fix: String?

    public init(kind: String, cause: String, fix: String? = nil) {
        self.kind = kind
        self.cause = cause
        self.fix = fix
    }
}

/// One entry of `/api/state`'s `factory` (Go `ProjectHead`).
public struct FactoryProjectHead: Codable, Equatable, Hashable, Identifiable, Sendable {
    public var id: String
    public var name: String
    public var goal: String
    public var state: FactoryProjectState
    @FactoryDefaultEmpty public var counts: [String: Int]
    public var folder: String?
    /// Left out by the daemon when no coordinator runs.
    public var coordinatorPane: String?
    public var alert: FactoryProjectAlert?
    /// It runs, but no agent works and the alert lets none start. Left out otherwise, and by an older daemon.
    public var blocked: Bool?
    @FactoryDefaultEmpty public var goalUndelivered: Bool
    /// The plan the goal came from; left out for any other goal, and by a daemon older than plans.
    public var plan: String?

    enum CodingKeys: String, CodingKey {
        case id, name, goal, state, counts, folder, alert, blocked, plan
        case coordinatorPane = "coordinator_pane"
        case goalUndelivered = "goal_undelivered"
    }
}

/// The `factory` object on a `fask-` question card: its project (the id),
/// the task when the ask is about one, and the ask's own kind word.
public struct FactoryAskMeta: Codable, Equatable, Sendable {
    public var project: String
    public var task: String?
    public var kind: String
    /// The role that asks (`worker`, `coordinator`); nil from an older daemon.
    public var askedBy: String?

    enum CodingKeys: String, CodingKey {
        case project, task, kind
        case askedBy = "asked_by"
    }

    public init(project: String, task: String? = nil, kind: String, askedBy: String? = nil) {
        self.project = project
        self.task = task
        self.kind = kind
        self.askedBy = askedBy
    }
}

/// An entry of `GET /api/factory/projects` (Go `ProjectView`).
public struct FactoryProject: Decodable, Equatable, Identifiable, Sendable {
    public var id: String
    public var name: String
    public var folder: String?
    public var repoURL: String?
    public var goal: String
    public var state: FactoryProjectState
    public var running: Bool
    public var live: Bool?
    public var status: String?
    public var counts: [String: Int]
    public var coordinatorPane: String?
    public var alert: FactoryProjectAlert?
    public var goalUndelivered: Bool
    /// Set instead of the rest when the project's state file did not load.
    public var error: String?

    enum CodingKeys: String, CodingKey {
        case id, name, folder, goal, state, running, live, status, counts, alert, error
        case repoURL = "repo_url"
        case coordinatorPane = "coordinator_pane"
        case goalUndelivered = "goal_undelivered"
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decode(String.self, forKey: .id)
        name = try c.decodeIfPresent(String.self, forKey: .name) ?? id
        folder = try c.decodeIfPresent(String.self, forKey: .folder)
        repoURL = try c.decodeIfPresent(String.self, forKey: .repoURL)
        goal = try c.decodeIfPresent(String.self, forKey: .goal) ?? ""
        state = try c.decodeIfPresent(FactoryProjectState.self, forKey: .state) ?? .unknown
        running = try c.decodeIfPresent(Bool.self, forKey: .running) ?? false
        live = try c.decodeIfPresent(Bool.self, forKey: .live)
        status = try c.decodeIfPresent(String.self, forKey: .status)
        counts = try c.decodeIfPresent([String: Int].self, forKey: .counts) ?? [:]
        coordinatorPane = try c.decodeIfPresent(String.self, forKey: .coordinatorPane)
        alert = try c.decodeIfPresent(FactoryProjectAlert.self, forKey: .alert)
        goalUndelivered = try c.decodeIfPresent(Bool.self, forKey: .goalUndelivered) ?? false
        error = try c.decodeIfPresent(String.self, forKey: .error)
    }
}

/// One step of a task (`done`, `now`, `todo`, `skipped`, `ended`).
public struct FactoryStep: Decodable, Hashable, Sendable {
    public var name: String
    public var state: String
    public var text: String?
}

/// A log line (Go `LogEntry`): `last_actor_decision` on a task.
public struct FactoryLogEntry: Decodable, Hashable, Sendable {
    public var at: Date?
    public var by: String
    public var task: String?
    public var decision: String?
    public var why: String?
    public var kind: String?
}

/// A task of the graph (Go `TaskView`).
public struct FactoryTask: Decodable, Hashable, Identifiable, Sendable {
    public var ref: String
    public var title: String
    public var brief: String?
    public var stage: String
    public var whyWaiting: String?
    @FactoryDefaultEmpty public var after: [String]
    @FactoryDefaultEmpty public var dependents: [String]
    public var layer: Int
    public var rounds: Int
    public var model: String?
    public var terminal: String?
    public var lastRule: String?
    public var lastDecision: String?
    @FactoryDefaultEmpty public var steps: [FactoryStep]
    /// The live run's role, CLI and start; nil when no run is live.
    public var runRole: String?
    public var runCLI: String?
    public var runStartedAt: Date?
    /// When a done task ended; nil from an older daemon.
    public var endedAt: Date?
    /// The newest decision by the coordinator or the owner on this task.
    public var lastActorDecision: FactoryLogEntry?

    public var id: String { ref }

    enum CodingKeys: String, CodingKey {
        case ref, title, brief, stage, after, dependents, layer, rounds, model, terminal, steps
        case whyWaiting = "why_waiting"
        case lastRule = "last_rule"
        case lastDecision = "last_decision"
        case runRole = "run_role"
        case runCLI = "run_cli"
        case runStartedAt = "run_started_at"
        case endedAt = "ended_at"
        case lastActorDecision = "last_actor_decision"
    }
}

/// `GET /api/factory/projects/{id}/graph` (Go `GraphView`).
public struct FactoryGraphView: Decodable, Equatable, Sendable {
    public var `protocol`: Int?
    public var project: String
    public var folder: String?
    public var tasks: [FactoryTask]
}

/// The change a rule ask proposes (`set` on a `flow.Ask`).
public struct FactorySettingChange: Codable, Equatable, Sendable {
    public var name: String
    public var value: String
    public var was: String?

    public init(name: String, value: String, was: String? = nil) {
        self.name = name
        self.value = value
        self.was = was
    }
}

/// An open ask of `GET /api/factory/asks` (`flow.Ask` plus `command`).
public struct FactoryAsk: Decodable, Equatable, Identifiable, Sendable {
    public var id: String
    @FactoryDefaultEmpty public var project: String
    public var folder: String?
    public var kind: String
    public var gated: Bool
    public var question: String
    @FactoryDefaultEmpty public var options: [String]
    public var recommend: String?
    public var task: String?
    public var set: FactorySettingChange?
    public var at: Date?
    public var status: String?
    public var command: String?
}

/// A structured refusal from a factory write route (`code`, `error`, optional `fix`).
public struct FactoryRefusal: Error, Equatable, Sendable {
    public var status: Int
    public var code: String
    public var message: String
    public var fix: String?
}

/// One row of `GET /api/factory/projects/{id}/settings` (Go `flow.SettingRow`).
public struct FactorySettingRow: Decodable, Equatable, Identifiable, Sendable {
    public var name: String
    public var label: String
    public var value: String
    public var defaultValue: String
    public var min: Int
    public var max: Int
    @FactoryDefaultEmpty public var allowed: [String]
    @FactoryDefaultEmpty public var clis: [String]
    @FactoryDefaultEmpty public var models: [String: [String]]
    public var problem: String?
    public var note: String?
    /// What the setting does, where it belongs and what it counts; an older daemon sends none of them.
    public var help: String?
    public var group: String?
    public var unit: String?
    @FactoryDefaultEmpty public var top: Bool

    public var id: String { name }
    public var isModels: Bool { !clis.isEmpty }
    public var isChoice: Bool { !isModels && !allowed.isEmpty }
    public var isNumber: Bool { !isModels && !isChoice && max >= min && (min != 0 || max != 0) }
    public var isChanged: Bool { value != defaultValue && problem == nil }
    /// Its row can go back to the default, also from a value that is not allowed. Models do that in their editor.
    public var canReset: Bool { value != defaultValue && !isModels }
    public var displayDefault: String { display(defaultValue) }
    public var changedLine: String? { isChanged ? "Changed. Default \(withUnit(displayDefault))." : nil }
    public var rangeLine: String? { isNumber ? "From \(min) to \(withUnit(String(max)))" : nil }
    /// "1 minute", "5 minutes", "10 percent", as the daemon's read-back says it.
    public func withUnit(_ number: String) -> String {
        guard isNumber, let unit = unit?.nonEmpty else { return number }
        return "\(number) \(number == "1" && unit.hasSuffix("s") ? String(unit.dropLast()) : unit)"
    }
    public var displayValue: String { display(value) }
    private func display(_ value: String) -> String {
        guard isModels else { return value.nonEmpty ?? "not set" }
        let formatted = FactoryModelCandidate.parse(value)
            .map { "\($0.cli) · \($0.model) · \($0.effort)" }
            .joined(separator: ", ")
        return formatted.nonEmpty ?? "not set"
    }

    public var metaLine: String {
        if isModels {
            let formatted = FactoryModelCandidate.format(
                FactoryModelCandidate.parse(defaultValue), separator: " then "
            )
            return "default \(formatted.nonEmpty ?? "not set")"
        }
        if isNumber { return "default \(displayDefault) · allowed \(min)–\(max)" }
        if isChoice {
            let list = allowed.map { $0.nonEmpty ?? "not set" }.joined(separator: ", ")
            return "default \(displayDefault) · allowed \(list)"
        }
        return "default \(displayDefault)"
    }

    public var storedProblemMessage: String? {
        guard let text = problem?.nonEmpty else { return nil }
        let prefix = isNumber
            ? "The stored value \(value.nonEmpty ?? "not set") is not allowed (allowed \(min)–\(max))"
            : text
        return "\(prefix). Change it before the next start."
    }

    public func keptNotice(was: String?) -> String {
        let shown: String
        if isModels {
            let formatted = FactoryModelCandidate.format(
                FactoryModelCandidate.parse(was ?? ""), separator: " then "
            )
            shown = formatted.nonEmpty ?? "not set"
        } else {
            shown = was?.trimmed.nonEmpty ?? "not set"
        }
        return "Kept at \(shown). Nothing changed."
    }

    /// What the row shows once its question is settled.
    public struct Settled: Equatable, Sendable {
        public var text: String
        public var done = true
        /// After Save, the row with its new value: shown before the reload answers.
        public var saved: FactorySettingRow?
    }

    /// Nil while the question is open or the answer is on its way: only an answer the daemon took says "Saved."
    public func settled(_ phase: ApprovalFlow.Phase, option: Int, change: FactorySettingChange?, projectFinished: Bool) -> Settled? {
        switch phase {
        case .answered where option == 1:
            var saved = self
            if let change { (saved.value, saved.problem) = (change.value, nil) }
            let text = isModels
                ? "Saved. The next agent started for this role uses it. Running agents keep their model."
                : "Saved. The engine uses it from now on."
            return Settled(text: text, saved: saved)
        case .answered:
            return Settled(text: keptNotice(was: change?.was))
        case let .gone(message):
            let finished = "Not saved: the project finished before you answered, so this change was cancelled. You can make it again."
            return Settled(text: projectFinished ? finished : message, done: false)
        case .open, .sending:
            return nil
        }
    }

    public static func errorMessage(_ error: Error, computerName: String, linkUsable: Bool = true) -> String {
        if let r = error as? FactoryRefusal, r.code != "proof_required", !r.message.isEmpty { return r.message }
        if case let .rejected(status, msg) = error as? DaemonError,
           !(status == 403 && msg.hasPrefix("proof_required")), !msg.isEmpty { return msg }
        return factoryActionError(
            error, computerName: computerName, linkUsable: linkUsable,
            prefix: "Not changed: ", retry: "try again"
        )
    }

    public static func answerError(_ raw: String, computerName: String) -> String {
        let text = raw.hasPrefix("The daemon refused: ") ? String(raw.dropFirst(20)) : raw
        if text.hasPrefix("proof_required") || text.hasPrefix("proof_rejected") {
            let err = DaemonError.rejected(status: 403, message: "proof_required")
            return factoryActionError(
                err, computerName: computerName, linkUsable: true,
                prefix: "Not saved: ", retry: "try again"
            )
        }
        if text.hasPrefix("out_of_range:") {
            let detail = String(text.dropFirst(13)).trimmed
            return "Not saved: another setting changed after you asked. \(detail)"
        }
        if let colon = text.range(of: ": "),
           colon.lowerBound > text.startIndex,
           text[..<colon.lowerBound].allSatisfy({ $0.isASCII && ($0.isLowercase || $0 == "_") }),
           let detail = String(text[colon.upperBound...]).trimmed.nonEmpty {
            return detail
        }
        return text
    }

    public static func parseFix(_ fix: String) -> (command: String?, rest: String) {
        let text = fix.trimmed
        guard text.lowercased().hasPrefix("run:") else { return (nil, text) }
        let body = String(text.dropFirst(4)).trimmed
        let cut = [body.range(of: " ("), body.range(of: ", then ")]
            .compactMap { $0?.lowerBound }
            .min()
        if let cut {
            return (String(body[..<cut]).trimmed.nonEmpty, String(body[cut...]).trimmed)
        }
        return (body.nonEmpty, "")
    }

    enum CodingKeys: String, CodingKey {
        case name, label, value, min, max, allowed, clis, models, problem, note, help, group, unit, top
        case defaultValue = "default"
    }
}

/// Where each setting is shown. A daemon that explains its settings (`help`) also groups them;
/// an older one only marks the `top` rows, and the rest stay in one fold.
public struct FactorySettingsLayout: Sendable {
    public struct Section: Sendable {
        public let title: String?
        public var rows: [FactorySettingRow]
    }

    public let usesWords: Bool
    /// The main page, in the daemon's order.
    public private(set) var main: [FactorySettingRow] = []
    public private(set) var more: [Section] = []
    public private(set) var engine: [Section] = []

    public init(rows: [FactorySettingRow]) {
        usesWords = rows.contains { $0.help?.trimmed.nonEmpty != nil }
        for row in rows {
            let group = row.group ?? ""
            if usesWords ? group == "main" : row.top {
                main.append(row)
            } else if !usesWords {
                Self.add(row, under: nil, to: &more)
            } else if group.isEmpty || group == "Engine" {
                Self.add(row, under: nil, to: &engine)
            } else if group.hasPrefix("Engine: ") {
                Self.add(row, under: String(group.dropFirst("Engine: ".count)), to: &engine)
            } else {
                Self.add(row, under: group, to: &more)
            }
        }
    }

    public var numbers: [FactorySettingRow] { main.filter { !$0.isModels } }
    public var models: [FactorySettingRow] { main.filter(\.isModels) }
    public var engineCount: Int { engine.reduce(0) { $0 + $1.rows.count } }
    public var engineTitle: String { "Engine (\(engineCount))" }
    public var moreTitle: String {
        usesWords ? "More settings" : "All settings (\(more.reduce(0) { $0 + $1.rows.count }))"
    }

    private static func add(_ row: FactorySettingRow, under title: String?, to sections: inout [Section]) {
        if let index = sections.firstIndex(where: { $0.title == title }) {
            sections[index].rows.append(row)
        } else {
            sections.append(Section(title: title, rows: [row]))
        }
    }
}

// Go can omit an ask's project and send null for nil collections.
private protocol FactoryEmptyValue {
    init()
}

extension Array: FactoryEmptyValue {}
extension Dictionary: FactoryEmptyValue {}
extension String: FactoryEmptyValue {}
extension Bool: FactoryEmptyValue {}

/// Supports synthesized decoding for fields where Go can send a nil collection or omit a value.
@propertyWrapper
public struct FactoryDefaultEmpty<Value: Decodable & Equatable & Sendable>: Decodable, Equatable, Sendable {
    public var wrappedValue: Value

    public init(from decoder: Decoder) throws {
        wrappedValue = try decoder.singleValueContainer().decode(Value.self)
    }

    fileprivate init(_ value: Value) { wrappedValue = value }
}

extension FactoryDefaultEmpty: Encodable where Value: Encodable {
    public func encode(to encoder: Encoder) throws {
        var container = encoder.singleValueContainer()
        try container.encode(wrappedValue)
    }
}

extension FactoryDefaultEmpty: Hashable where Value: Hashable {}

private extension KeyedDecodingContainer {
    func decode<Value: FactoryEmptyValue>(_ type: FactoryDefaultEmpty<Value>.Type, forKey key: Key) throws -> FactoryDefaultEmpty<Value> {
        try decodeIfPresent(type, forKey: key) ?? FactoryDefaultEmpty(Value())
    }
}

/// One start-check result from `POST /api/factory/projects/check` or a 400 start refusal.
public struct FactoryStartCheck: Decodable, Equatable, Sendable {
    public let name, status: String
    public let detail, fix: String?
    public init(name: String, status: String, detail: String? = nil, fix: String? = nil) {
        self.name = name; self.status = status; self.detail = detail; self.fix = fix
    }
    public var statusWord: String { ["ok": "pass", "warn": "warning", "skip": "skipped"][status] ?? status }
    public var commandFix: (command: String, rest: String?)? {
        guard let raw = fix?.trimmed.nonEmpty else { return nil }
        let (command, rest) = FactorySettingRow.parseFix(raw)
        guard let command else { return nil }
        return (command, (rest.hasPrefix(",") ? String(rest.dropFirst()).trimmed : rest).nonEmpty)
    }
}

/// A 400 start refusal carrying the daemon's start-check results.
public struct FactoryStartChecksError: LocalizedError, Equatable, Sendable {
    public let message: String
    public let results: [FactoryStartCheck]
    public init(message: String, results: [FactoryStartCheck]) { self.message = message; self.results = results }
    public var errorDescription: String? { message }
}

private struct FactoryStartChecksReply: Decodable { let error: String?; let results: [FactoryStartCheck] }

extension DaemonClient {
    /// `GET /api/factory/projects`.
    public func factoryProjects() async throws -> [FactoryProject] {
        struct Reply: Decodable { let projects: [FactoryProject] }
        return try await factoryGet(Reply.self, encodedPath: "/api/factory/projects", what: "the project list").projects
    }

    /// `GET /api/factory/projects/{id}/graph`; the id is escaped as one path segment.
    public func factoryGraph(projectID: String) async throws -> FactoryGraphView {
        try await factoryGet(FactoryGraphView.self, encodedPath: "/api/factory/projects/\(factoryPathSegment(projectID))/graph", what: "the project graph")
    }

    /// `GET /api/factory/asks` — the open asks.
    public func factoryAsks() async throws -> [FactoryAsk] {
        struct Reply: Decodable { let asks: [FactoryAsk] }
        return try await factoryGet(Reply.self, encodedPath: "/api/factory/asks", what: "the ask list").asks
    }

    /// `GET /api/factory/projects/{id}/settings`.
    public func factorySettings(projectID: String) async throws -> [FactorySettingRow] {
        struct Reply: Decodable { let rows: [FactorySettingRow] }
        let path = "/api/factory/projects/\(factoryPathSegment(projectID))/settings"
        return try await factoryGet(Reply.self, encodedPath: path, what: "the settings").rows
    }

    /// `POST /api/factory/projects/{id}/settings`: proposes a change as a read-back `rule` ask.
    public func proposeFactorySetting(projectID: String, name: String, value: String) async throws -> FactoryAsk {
        struct Reply: Decodable {
            let ok: Bool
            let ask: FactoryAsk
        }
        let path = "/api/factory/projects/\(factoryPathSegment(projectID))/settings"
        let reply: Reply = try await factoryPost(
            path, ["name": name, "value": value], what: "the setting proposal", structuredRefusal: true
        )
        guard reply.ok else { throw DaemonError.malformed("the setting proposal did not complete") }
        return reply.ask
    }

    /// Start, resume, give a new goal, or reopen a project via `POST /api/factory/projects/start`.
    public func startFactory(folder: String, goal: String) async throws { try await factoryPost("/api/factory/projects/start", ["folder": folder, "goal": goal]) }
    /// `POST /api/factory/projects/check` — runs start checks on the daemon's computer.
    public func checkFactory(folder: String) async throws -> [FactoryStartCheck] {
        struct Reply: Decodable { let results: [FactoryStartCheck] }
        let body = try JSONSerialization.data(withJSONObject: ["folder": folder], options: .withoutEscapingSlashes)
        var req = try request(encodedPath: "/api/factory/projects/check", method: "POST", body: body)
        req.timeoutInterval = max(DaemonClient.actionTimeout.map { $0 + 5 } ?? 0, 45)
        return try await factoryReply(Reply.self, request: req, what: "the start checks").results
    }
    public func resumeFactory(folder: String, goal: String) async throws { try await startFactory(folder: folder, goal: goal) }
    public func stopFactory(projectID: String) async throws { try await factoryPost("/api/factory/projects/stop", ["project": projectID]) }

    func factoryPathSegment(_ id: String) -> String {
        let allowed = CharacterSet.urlPathAllowed.subtracting(CharacterSet(charactersIn: "/%?#"))
        return id.addingPercentEncoding(withAllowedCharacters: allowed) ?? id
    }

    private func factoryPost(_ path: String, _ fields: [String: String]) async throws {
        struct Reply: Decodable { let ok: Bool }
        let reply: Reply = try await factoryPost(path, fields, what: "the project action reply")
        guard reply.ok else { throw DaemonError.malformed("the project action did not complete") }
    }

    private func factoryPost<T: Decodable>(
        _ path: String, _ fields: [String: String], what: String, structuredRefusal: Bool = false
    ) async throws -> T {
        let body = try JSONSerialization.data(withJSONObject: fields, options: .withoutEscapingSlashes)
        let req = try request(encodedPath: path, method: "POST", body: body)
        return try await factoryReply(T.self, request: req, what: what, structuredRefusal: structuredRefusal)
    }

    /// One factory read. Unlike `sendJSON`, a 404 is not "an older daemon":
    /// the factory routes answer it for an unknown project, and 503 for a
    /// daemon with no factory; both carry the daemon's words (`.rejected`).
    private func factoryGet<T: Decodable>(_ type: T.Type, encodedPath: String, what: String) async throws -> T {
        try await factoryReply(type, request: request(encodedPath: encodedPath), what: what)
    }

    func factoryReply<T: Decodable>(
        _ type: T.Type, request: URLRequest, what: String, structuredRefusal: Bool = false
    ) async throws -> T {
        let (data, response) = try await perform(request)
        guard let http = response as? HTTPURLResponse else { throw DaemonError.malformed("no HTTP response") }
        switch http.statusCode {
        case 200 ..< 300:
            do {
                return try DaemonClient.decoder.decode(T.self, from: data)
            } catch {
                throw DaemonError.malformed("\(what) did not decode")
            }
        case 401:
            throw DaemonError.unauthorized(endpoint: endpoint.display)
        default:
            if http.statusCode == 400, let checks = try? DaemonClient.decoder.decode(FactoryStartChecksReply.self, from: data) {
                throw FactoryStartChecksError(message: checks.error ?? "start checks failed", results: checks.results)
            }
            let obj = (try? JSONSerialization.jsonObject(with: data)) as? [String: Any]
            let msg = (obj?["error"] as? String) ?? ""
            let code = (obj?["code"] as? String) ?? ""
            let fix = (obj?["fix"] as? String)?.trimmed.nonEmpty
            if structuredRefusal, http.statusCode != 404, !code.isEmpty || fix != nil {
                throw FactoryRefusal(status: http.statusCode, code: code, message: msg, fix: fix)
            }
            throw DaemonError.rejected(status: http.statusCode, message: msg)
        }
    }
}
