import Foundation

/// An agent that ended and can be opened again with its conversation: `ended_agents` of `GET /api/state`
/// (feature `agent-reopen`), newest first. A daemon without the feature sends none.
public struct EndedAgent: Codable, Equatable, Identifiable, Sendable {
    public static let feature = "agent-reopen"

    public var id: String
    public var kind: String
    public var name: String
    public var cwd: String
    public var endedAt: Date

    enum CodingKeys: String, CodingKey {
        case id, kind, name, cwd
        case endedAt = "ended_at"
    }

    public init(id: String, kind: String, name: String, cwd: String, endedAt: Date) {
        self.id = id
        self.kind = kind
        self.name = name
        self.cwd = cwd
        self.endedAt = endedAt
    }

    /// The last part of its folder.
    public var folder: String { (cwd as NSString).lastPathComponent }

    /// Under its name: where it worked and when it ended.
    public func line(now: Date) -> String { "\(folder) · \(FileTimeText.relative(endedAt, now: now))" }

    /// Why it was not opened, and what to do.
    public func words(for error: AgentStartError) -> String {
        switch error.reason {
        case .running: return "\(name) is open already."
        case .folderGone: return "The folder of \(name) is gone: \(cwd)"
        case .notInstalled: return "\(kind == "codex" ? "Codex" : "Claude Code") isn't installed on this computer. Install it there, then try again."
        case .notGit, .branchExists, .timeout, .startFailed: return "\(error.title(kind: name, place: folder)). \(error.fix)"
        }
    }
}
