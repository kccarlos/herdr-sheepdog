import Foundation

/// An agent that ended and can be opened again with its conversation: `ended_agents` of `GET /api/state`
/// (feature `agent-reopen`), newest first. A daemon without the feature sends none. Or a conversation that
/// Claude Code or Codex had before, `GET /api/agents/earlier` (feature `agent-earlier`): its name is what it
/// was about, and it ended when something was last written in it.
public struct EndedAgent: Codable, Equatable, Identifiable, Sendable {
    public static let feature = "agent-reopen"
    public static let earlierFeature = "agent-earlier"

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

    /// The same for an earlier conversation, with its program first.
    public func earlierLine(now: Date) -> String { "\(program) · \(line(now: now))" }

    private var program: String { kind == "codex" ? "Codex" : "Claude Code" }

    /// Why it was not opened, and what to do.
    public func words(for error: AgentStartError, earlier: Bool = false) -> String {
        switch error.reason {
        case .running where earlier: return "This conversation is open, or was a moment ago. Close it there, wait 5 minutes and try again."
        case .running: return "\(name) is open already."
        case .folderGone: return "The folder of \(name) is gone: \(cwd)"
        case .notInstalled: return "\(program) isn't installed on this computer. Install it there, then try again."
        case .notGit, .branchExists, .timeout, .startFailed: return "\(error.title(kind: name, place: folder)). \(error.fix)"
        }
    }
}
