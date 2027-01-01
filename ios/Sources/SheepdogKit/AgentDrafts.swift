import Foundation
import Observation

/// Words typed to an agent and not sent yet.
@MainActor
@Observable
public final class PromptDraft {
    public var text = ""
    /// Written on the lines of its changes.
    public let comments = DiffComments()

    public init() {}

    /// `words` reached the agent: the field is empty again, unless it holds other words by now.
    public func clear(sent words: String) {
        if text.trimmed == words.trimmed { text = "" }
    }

    /// The most of a message a quote takes.
    static let quoteLines = 12, quoteCharacters = 600

    /// `words` as "> " lines after what is typed, with a new line under them to write on.
    public func quote(_ words: String) {
        let whole = words.trimmed
        guard !whole.isEmpty else { return }
        var part = String(whole.split(separator: "\n", omittingEmptySubsequences: false).prefix(Self.quoteLines)
            .joined(separator: "\n").prefix(Self.quoteCharacters)).trimmed
        if part != whole { part += "…" }
        let quoted = part.split(separator: "\n", omittingEmptySubsequences: false).map { "> \($0)" }.joined(separator: "\n")
        var before = text
        while before.last?.isWhitespace == true { before.removeLast() }
        text = (before.isEmpty ? "" : before + "\n\n") + quoted + "\n"
    }

    /// Words that were held come back to be changed, before what was typed since.
    public func putBack(_ words: String) {
        text = text.trimmed.isEmpty ? words : words + "\n\n" + text
    }
}

/// What the user writes on question cards and has not sent, by question. One question can be on
/// several cards at once, which share it. Only in memory.
@MainActor
@Observable
public final class OwnWordsDrafts {
    public var words: [String: String] = [:]
    /// The keyboard is in one of the fields.
    public var typing = false

    public init() {}
}

/// The unsent words of each agent's window, kept while the app runs: closing the window, or showing
/// another agent in it, keeps them. Every window on an agent shares one draft. Only in memory:
/// the words can be private.
@MainActor
public final class AgentDrafts {
    private struct Place: Hashable {
        let computer: String
        let paneID: String
    }

    private var drafts: [Place: (firstSeen: Date?, draft: PromptDraft)] = [:]

    public init() {}

    /// The agent's draft, on the computer with this daemon id. Pane ids are used again: a later agent
    /// in the pane (`Agent.firstSeen`) starts with an empty one, and the earlier agent's is forgotten.
    public func draft(computer: String, agent: Agent) -> PromptDraft {
        let place = Place(computer: computer, paneID: agent.paneID)
        if let kept = drafts[place], kept.firstSeen == agent.firstSeen { return kept.draft }
        let draft = PromptDraft()
        drafts[place] = (firstSeen: agent.firstSeen, draft: draft)
        return draft
    }

    /// The computer was removed from the app.
    public func forget(computer: String) {
        drafts = drafts.filter { $0.key.computer != computer }
    }
}
