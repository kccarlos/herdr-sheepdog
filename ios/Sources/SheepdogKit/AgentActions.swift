import Foundation

// The user's own agent actions (the daemon's dev/reference/ws-contract.md
// "Agent actions", feature `agent-actions`): New agent, Rename, Stop and
// Close from the app.

/// `GET /api/spaces`: herdr's workspaces with their agents, the project
/// folders that have no space yet, and the kinds a new agent may be.
public struct SpacesView: Codable, Equatable, Sendable {
    public struct Space: Codable, Equatable, Sendable, Identifiable {
        public var id: String
        public var name: String
        public var path: String
        public var git: Bool
        public var repo: String?
        public var branch: String?
        /// A linked git worktree (not the repository's main checkout).
        public var worktree: Bool
        public var agents: [SpaceAgent]
        public var shells: [String]
        public var commands: [WrapUp]
        /// Notifications for this space are muted.
        public var muted: Bool?
        /// When the mute ends; nil means until the user unmutes.
        public var until: Date?

        public var isMuted: Bool { muted == true }
    }

    public struct SpaceAgent: Codable, Equatable, Sendable {
        public var paneID: String
        public var alias: String
        public var name: String
        public var kind: String
        public var state: String
        public var title: String?

        enum CodingKeys: String, CodingKey {
            case paneID = "pane_id"
            case alias, name, kind, state, title
        }
    }

    public struct Folder: Codable, Equatable, Sendable {
        public var name: String
        public var path: String
        public var git: Bool
    }

    /// A kind a new agent may be, with the name the user hears.
    public struct Kind: Codable, Equatable, Sendable {
        public var kind: String
        public var name: String
        /// The short model choices; nil when the daemon lists none.
        public var models: [String]?
        /// How hard the model may think; nil when the daemon lists none.
        public var efforts: [String]?
    }

    /// A saved wrap-up command of a space.
    public struct WrapUp: Codable, Equatable, Sendable, Identifiable {
        public var id: String
        public var name: String
        public var command: String
    }

    /// A folder the daemon could not read (`needs_access`): macOS has not
    /// let it in yet. The rest of the answer is still good.
    public struct NeedsAccess: Codable, Equatable, Sendable, Hashable {
        public enum Reason: String, Codable, Sendable {
            /// The system refused.
            case denied
            /// The read did not answer in time: macOS is asking its user.
            case slow
        }

        public var path: String
        public var reason: Reason

        public init(path: String, reason: Reason) {
            self.path = path
            self.reason = reason
        }

        /// An unknown reason from a newer daemon reads as `denied`.
        public init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: CodingKeys.self)
            path = try c.decode(String.self, forKey: .path)
            let raw = try c.decodeIfPresent(String.self, forKey: .reason) ?? ""
            reason = Reason(rawValue: raw) ?? .denied
        }

        /// The folder's last path component ("Documents").
        public var folder: String {
            let name = (path as NSString).lastPathComponent
            return name.isEmpty ? path : name
        }

        /// The calm sentence for the banner.
        public var message: String {
            switch reason {
            case .denied:
                return "Sheepdog needs access to \(folder). On your computer, allow it in System Settings ▸ Privacy & Security ▸ Files and Folders."
            case .slow:
                return "Your computer is waiting for you to allow access to \(folder)."
            }
        }
    }

    public var spaces: [Space]
    public var folders: [Folder]
    public var kinds: [Kind]
    /// herdr can make a fresh worktree for a new agent.
    public var worktrees: Bool
    /// Folders macOS has not let the daemon read; `[]` when fine and from
    /// daemons that do not send it.
    public var needsAccess: [NeedsAccess]

    enum CodingKeys: String, CodingKey {
        case spaces, folders, kinds, worktrees
        case needsAccess = "needs_access"
    }

    public init(spaces: [Space], folders: [Folder], kinds: [Kind], worktrees: Bool, needsAccess: [NeedsAccess] = []) {
        self.spaces = spaces
        self.folders = folders
        self.kinds = kinds
        self.worktrees = worktrees
        self.needsAccess = needsAccess
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        spaces = try c.decode([Space].self, forKey: .spaces)
        folders = try c.decode([Folder].self, forKey: .folders)
        kinds = try c.decode([Kind].self, forKey: .kinds)
        worktrees = try c.decode(Bool.self, forKey: .worktrees)
        needsAccess = try c.decodeIfPresent([NeedsAccess].self, forKey: .needsAccess) ?? []
    }
}

/// What the New agent sheet offers, built from `GET /api/spaces`.
public struct NewAgentOptions: Codable, Equatable, Sendable {
    public struct Project: Codable, Equatable, Sendable, Identifiable, Hashable {
        public var name: String
        public var path: String
        /// A herdr workspace already works there.
        public var open: Bool
        /// A git checkout: a fresh worktree is possible.
        public var git: Bool
        /// The open space (herdr workspace id) the agent joins; nil for a
        /// folder that has no space yet.
        public var space: String?
        public var id: String { space ?? path }

        public init(name: String, path: String, open: Bool = false, git: Bool = false, space: String? = nil) {
            self.name = name
            self.path = path
            self.open = open
            self.git = git
            self.space = space
        }
    }

    public var kinds: [String]
    /// The daemon's name for each kind ("agy": "Antigravity").
    public var kindNames: [String: String]
    public var projects: [Project]
    /// herdr can make worktrees.
    public var worktree: Bool

    public init(kinds: [String], projects: [Project], worktree: Bool, kindNames: [String: String] = [:]) {
        self.kinds = kinds
        self.kindNames = kindNames
        self.projects = projects
        self.worktree = worktree
    }

    /// The open spaces first, then the free project folders.
    public init(spaces view: SpacesView) {
        self.kinds = view.kinds.map(\.kind)
        self.kindNames = Dictionary(view.kinds.map { ($0.kind, $0.name) }, uniquingKeysWith: { a, _ in a })
        self.worktree = view.worktrees
        self.projects = view.spaces.filter { !$0.path.isEmpty }.map {
            Project(name: $0.name, path: $0.path, open: true, git: $0.git, space: $0.id)
        } + view.folders.map { Project(name: $0.name, path: $0.path, git: $0.git) }
    }

    /// The sheet offers a new worktree only when herdr can make one and the
    /// folder is a git checkout.
    public func worktreePossible(_ project: Project) -> Bool {
        worktree && project.git
    }

    /// The name the sheet shows for a kind: the daemon's.
    public func kindName(_ kind: String) -> String {
        kindNames[kind] ?? kind
    }
}

/// The reply to an action: the line to show, and a new agent's pane.
public struct AgentActionReply: Codable, Equatable, Sendable {
    public var spoken: String?
    public var paneID: String?

    enum CodingKeys: String, CodingKey {
        case spoken
        case paneID = "pane_id"
    }

    public init(spoken: String? = nil, paneID: String? = nil) {
        self.spoken = spoken
        self.paneID = paneID
    }
}

/// A new agent that did not start: the daemon's `reason` code, its words
/// and the pane it left open, if any (`POST /api/agents`).
public struct AgentStartError: Error, Equatable, Sendable {
    public enum Reason: String, Sendable {
        case notInstalled = "not_installed"
        case notGit = "not_git"
        case branchExists = "branch_exists"
        case timeout
        case startFailed = "start_failed"
        /// Open again only (`EndedAgent`).
        case running
        case folderGone = "folder_gone"
    }

    public var reason: Reason
    public var message: String
    public var paneID: String?

    public init(reason: Reason, message: String, paneID: String? = nil) {
        self.reason = reason
        self.message = message
        self.paneID = paneID
    }

    /// The headline the New agent sheet shows, in plain words.
    public func title(kind: String, place: String) -> String {
        switch reason {
        case .notInstalled: return "\(kind) isn't installed on this computer"
        case .notGit: return "\(place) isn't a git repository"
        case .branchExists: return "That branch is checked out elsewhere"
        case .timeout: return "\(kind) didn't start in time"
        case .startFailed: return "\(kind) didn't start"
        case .running: return "\(kind) is open already"
        case .folderGone: return "\(place) is gone"
        }
    }

    /// What to do about it.
    public var fix: String {
        switch reason {
        case .notInstalled: return "Install it on your computer, then try again, or pick another agent."
        case .notGit: return "Start it in the folder itself, without a worktree."
        case .branchExists: return "Pick another branch name."
        case .running, .folderGone: return ""
        case .timeout, .startFailed: return paneID == nil ? "Try again in a moment." : "Its pane is still open: look at it to see why."
        }
    }
}

public enum AgentAction {
    /// The `bot-ready` feature.
    public static let feature = "agent-actions"

    /// The feature of a daemon that takes a model for a new agent.
    public static let modelFeature = "agent-model"
    /// New agent's first prompt takes photos and files (`POST /api/attachments`).
    public static let attachFeature = "new-agent-attachments"

    /// The feature of a daemon that says what is left of a subscription.
    public static let usageFeature = "plan-usage"

    /// The feature of a daemon that has the page Usage.
    public static let usagePageFeature = "usage-page"

    /// Where the last model started with a kind is remembered on this device.
    public static func lastModelKey(_ kind: String) -> String { "newAgent.model.\(kind)" }

    /// A model name the daemon accepts, or "" for the CLI's default (it
    /// checks again).
    public static func validModel(_ s: String) -> Bool {
        let allowed = CharacterSet(charactersIn: "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789._:/-")
        guard let first = s.unicodeScalars.first else { return true }
        return first.isASCII && CharacterSet.alphanumerics.contains(first) && s.count <= 64
            && s.unicodeScalars.allSatisfy(allowed.contains)
    }

    /// A branch name the daemon accepts for a fresh worktree (it checks
    /// again).
    public static func validBranch(_ s: String) -> Bool {
        let allowed = CharacterSet(charactersIn: "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789._/-")
        guard let first = s.unicodeScalars.first, CharacterSet.alphanumerics.contains(first), first.isASCII,
              s.count <= 80, s.unicodeScalars.allSatisfy(allowed.contains) else { return false }
        return !s.contains("..") && !s.contains("//") && !s.hasSuffix("/") && !s.hasSuffix(".lock") && !s.hasSuffix(".")
    }

    /// A worktree branch suggested from a first prompt or a project name:
    /// lowercase words joined by `-`.
    public static func suggestedBranch(from text: String) -> String {
        let words = text.lowercased().split { !$0.isLetter && !$0.isNumber }.filter { $0.allSatisfy(\.isASCII) }.prefix(4)
        let b = words.joined(separator: "-")
        return validBranch(b) ? b : ""
    }
}

/// The New agent sheet's Model row: the CLI's default (""), a listed name,
/// or a name the person types.
public struct AgentModelChoice: Equatable, Sendable {
    /// The picker's tag for typing a name; no model name is only a slash.
    public static let typing = "/"

    public var selection: String
    public var typed: String

    /// Starts at the model last started with this kind.
    public init(last: String = "", listed: [String] = []) {
        let other = !last.isEmpty && !listed.contains(last)
        selection = other ? Self.typing : last
        typed = other ? last : ""
    }

    /// The name to send; "" for the default.
    public var model: String {
        selection == Self.typing ? typed.trimmingCharacters(in: .whitespacesAndNewlines) : selection
    }
}

extension DaemonClient {
    /// `GET /api/spaces`.
    public func spaces() async throws -> SpacesView {
        let request = try request(encodedPath: "/api/spaces")
        let (data, response) = try await perform(request)
        return try decodeAction(SpacesView.self, data: data, response: response)
    }

    /// The New agent sheet's choices (`GET /api/spaces`).
    public func newAgentOptions() async throws -> NewAgentOptions {
        NewAgentOptions(spaces: try await spaces())
    }

    /// `POST /api/agents`: in the project's open space, or in a new space
    /// in its folder (a fresh worktree always opens a new space). It
    /// answers once the agent is ready.
    public func newAgent(kind: String, project: NewAgentOptions.Project, worktree: String? = nil, text: String? = nil,
                         model: String? = nil, effort: String? = nil) async throws -> AgentActionReply {
        try await startAgent(path: "/api/agents", body: Self.newAgentBody(kind: kind, project: project, worktree: worktree, text: text, model: model, effort: effort))
    }

    /// `POST /api/agents/reopen`: an agent that ended starts again with its
    /// conversation (`EndedAgent`). It answers as `newAgent` does.
    public func reopenAgent(id: String) async throws -> AgentActionReply {
        try await startAgent(path: "/api/agents/reopen", body: ["id": id])
    }

    /// `GET /api/agents/earlier`: the conversations from before, the newest first; `reopenAgent` opens one.
    public func earlierAgents() async throws -> [EndedAgent] {
        struct Reply: Decodable {
            var agents: [EndedAgent]

            enum CodingKeys: String, CodingKey {
                case agents = "earlier_agents"
            }
        }
        let request = try request(encodedPath: "/api/agents/earlier")
        let (data, response) = try await perform(request)
        return try decodeAction(Reply.self, data: data, response: response).agents
    }

    private func startAgent(path: String, body: [String: Any]) async throws -> AgentActionReply {
        let data = try JSONSerialization.data(withJSONObject: body)
        let request = try request(encodedPath: path, method: "POST", body: data)
        let (reply, response) = try await perform(request)
        if let failure = Self.startError(data: reply, response: response) { throw failure }
        return try decodeAction(AgentActionReply.self, data: reply, response: response)
    }

    static func newAgentBody(kind: String, project: NewAgentOptions.Project, worktree: String?, text: String?,
                             model: String?, effort: String? = nil) -> [String: Any] {
        var body: [String: Any] = ["kind": kind]
        if let worktree, !worktree.isEmpty {
            body["dir"] = project.path
            body["worktree"] = ["branch": worktree]
        } else if let space = project.space {
            body["space"] = space
        } else {
            body["dir"] = project.path
        }
        if let text, !text.isEmpty { body["text"] = text }
        if let model, !model.isEmpty { body["model"] = model }
        if let effort, !effort.isEmpty { body["effort"] = effort }
        return body
    }

    /// A failed start with a `reason` code; nil for anything else.
    static func startError(data: Data, response: URLResponse) -> AgentStartError? {
        guard let http = response as? HTTPURLResponse, !(200 ..< 300).contains(http.statusCode),
              let object = (try? JSONSerialization.jsonObject(with: data)) as? [String: Any],
              let code = object["reason"] as? String, let reason = AgentStartError.Reason(rawValue: code)
        else { return nil }
        let pane = (object["pane_id"] as? String).flatMap { $0.isEmpty ? nil : $0 }
        return AgentStartError(reason: reason, message: object["error"] as? String ?? "", paneID: pane)
    }

    /// `POST /api/agents/{pane}/rename`.
    public func renameAgent(paneID: String, name: String) async throws -> AgentActionReply {
        try await postAction(encodedPath: DaemonClient.agentPath(paneID: paneID, suffix: "rename"), body: ["name": name])
    }

    /// `POST /api/agents/{pane}/interrupt`: stop the current turn.
    public func interruptAgent(paneID: String) async throws -> AgentActionReply {
        try await postAction(encodedPath: DaemonClient.agentPath(paneID: paneID, suffix: "interrupt"), body: [:])
    }

    /// `POST /api/agents/{pane}/close`.
    public func closeAgent(paneID: String) async throws -> AgentActionReply {
        try await postAction(encodedPath: DaemonClient.agentPath(paneID: paneID, suffix: "close"), body: [:])
    }

    /// `POST /api/shells/{pane_id}/close`: end a phone shell (the user
    /// confirmed). Leaving the window only detaches.
    public func closeShell(paneID: String) async throws -> AgentActionReply {
        let agentPath = DaemonClient.agentPath(paneID: paneID, suffix: "close")
        let path = "/api/shells/" + agentPath.dropFirst("/api/agents/".count)
        return try await postAction(encodedPath: path, body: [:])
    }

    private func postAction(encodedPath: String, body: [String: Any]) async throws -> AgentActionReply {
        let data = try JSONSerialization.data(withJSONObject: body)
        let request = try request(encodedPath: encodedPath, method: "POST", body: data)
        let (reply, response) = try await perform(request)
        return try decodeAction(AgentActionReply.self, data: reply, response: response)
    }

    /// 2xx decodes; 401 is the token; anything else carries the daemon's
    /// plain words.
    private func decodeAction<T: Decodable>(_ type: T.Type, data: Data, response: URLResponse) throws -> T {
        guard let http = response as? HTTPURLResponse else { throw DaemonError.malformed("no HTTP response") }
        let object = (try? JSONSerialization.jsonObject(with: data)) as? [String: Any]
        switch http.statusCode {
        case 200 ..< 300:
            do {
                return try DaemonClient.decoder.decode(T.self, from: data)
            } catch {
                throw DaemonError.malformed("the daemon's answer did not decode")
            }
        case 401:
            throw DaemonError.unauthorized(endpoint: endpoint.display)
        default:
            let message = (object?["error"] as? String) ?? ""
            throw DaemonError.rejected(status: http.statusCode, message: message)
        }
    }
}
