import Foundation

extension Agent.State {
    /// The agent's pane is alive in herdr: it is working, waiting on you,
    /// sitting idle or finished. `unknown` and `exited` are panes herdr no
    /// longer reports on, or that closed — not running.
    public var isRunning: Bool {
        switch self {
        case .idle, .working, .blocked, .done, .running: return true
        case .unknown, .exited: return false
        }
    }
}

/// The agents as the screen shows it: the running agents in the order that
/// matters (needs you, working, then done; pinned first within a group and
/// unread first within Done; see `AgentOrder`), and the rest folded away.
/// A blocked agent is always running, so it can never be folded.
public struct Flock: Equatable, Sendable {
    public private(set) var running: [Agent]
    public private(set) var notRunning: [Agent]
    /// Put away or put off (`Agent.isMovedAway`): on pages of their own, and in
    /// no section and no count.
    public private(set) var moved: [Agent]

    public init(_ agents: [Agent]) {
        let sorted = Flock.sorted(agents)
        running = sorted.filter { $0.group != .notRunning && !$0.isMovedAway }
        moved = sorted.filter { $0.group != .notRunning && $0.isMovedAway }
        notRunning = sorted.filter { $0.group == .notRunning }
    }

    /// Every agent, running ones first, in display order.
    public var all: [Agent] { running + moved + notRunning }

    /// The running agents under their headers: Needs you, Working, Running, Done.
    /// An empty section is left out.
    public var sections: [FlockSection] {
        [AgentGroup.needsYou, .working, .running, .done].compactMap { group in
            let members = running.filter { $0.group == group }
            return members.isEmpty ? nil : FlockSection(group: group, agents: members)
        }
    }

    /// Agents waiting on the user: what the Agents pane tab's badge counts.
    /// Blocked only: unread done agents show as a dot, not in the badge.
    public var waitingCount: Int { running.filter { $0.shownState == .blocked }.count }

    public var isEmpty: Bool { running.isEmpty && moved.isEmpty && notRunning.isEmpty }

    public static func sorted(_ agents: [Agent]) -> [Agent] {
        AgentOrder.sorted(agents)
    }
}

extension [Agent] {
    /// By alias (case-insensitive), then pane, whatever the states: the
    /// sidebar and the menus that list agents (the Split picker, ⋯ ▸ Switch
    /// agent) keep each item in its place while states change.
    public var inNameOrder: [Agent] {
        sorted {
            let order = $0.alias.localizedCaseInsensitiveCompare($1.alias)
            return order == .orderedSame ? $0.paneID < $1.paneID : order == .orderedAscending
        }
    }
}

extension Agent {
    /// The chip's one line. A blocked agent leads with what it needs, in a
    /// short verb, so the cut-off part is the detail and not the point:
    /// "Needs approval · git push origin main", "Needs you · which branch?"
    /// (review B2). Anyone else: `subtitle(pendingQuestion:)`.
    public func chipSubtitle(pending: PendingAction?) -> String? {
        let mine = pending.flatMap { $0.paneID == paneID ? $0 : nil }
        if waitsElsewhere { return Agent.waitsElsewhereSays }
        guard shownState == .blocked else { return subtitle(pendingQuestion: mine?.question ?? mine?.spokenSummary) }
        if let mine, mine.isAnswerPrompt {
            let detail = [mine.command, mine.question, mine.summary].compactMap { $0?.trimmed }.first { !$0.isEmpty }
            return "Needs approval" + (detail.map { " · \($0)" } ?? "")
        }
        let question = [mine?.question, mine?.spokenSummary, lastBlock?.answered == true ? nil : lastBlock?.question]
            .compactMap { $0?.trimmed }.first { !$0.isEmpty }
        return "Needs you" + (question.map { " · \($0)" } ?? "")
    }
}

/// Whether an agent strip chip names a computer (app-redesign.md 1.1):
/// only a blocked agent on another computer, and only once a second
/// computer is paired. With one computer the strip looks as it always did.
public enum AgentStripLabel {
    public static func computer(state: Agent.State, agentComputer: String?, pairedComputers: Int) -> String? {
        guard pairedComputers > 1, state == .blocked,
              let name = agentComputer?.trimmingCharacters(in: .whitespacesAndNewlines), !name.isEmpty
        else { return nil }
        return name
    }
}
