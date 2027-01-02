import Foundation

/// iPad ▸ All agents: the filter over the running agents.
public enum AgentFilter: String, CaseIterable, Identifiable, Sendable {
    case all, waiting, working

    public var id: String { rawValue }

    public var title: String {
        switch self {
        case .all: return "All"
        case .waiting: return "Waiting"
        case .working: return "Working"
        }
    }

    public func matches(_ agent: Agent) -> Bool {
        switch self {
        case .all: return true
        case .waiting: return agent.shownState == .blocked
        case .working: return agent.state == .working || agent.isStillRunning
        }
    }

    /// What the page says when the filter leaves nothing.
    public var emptyText: String {
        switch self {
        case .all: return "No agents running."
        case .waiting: return "No agent is waiting on you."
        case .working: return "No agent is working right now."
        }
    }

    /// The cards in two columns, left to right then down, so the order
    /// reads the same as the list.
    public static func columns<T>(_ items: [T]) -> ([T], [T]) {
        var left: [T] = []
        var right: [T] = []
        for (index, item) in items.enumerated() {
            if index.isMultiple(of: 2) { left.append(item) } else { right.append(item) }
        }
        return (left, right)
    }

    /// The columns for the screen's text size: one at the accessibility
    /// sizes (a half-width card does not fit its words), otherwise the two
    /// of `columns(_:)`.
    public static func columns<T>(_ items: [T], accessibilitySize: Bool) -> [[T]] {
        if accessibilitySize { return [items] }
        let (left, right) = columns(items)
        return [left, right]
    }
}

extension Agent {
    /// The worker's messages before the newest one (`lastWorkerMessage`),
    /// newest first: the expanded card's "Earlier" list on iPad.
    public func earlierWorkerMessages(limit: Int = 3) -> [JournalEntry] {
        let written = (journal ?? []).filter { !($0.lastAssistant?.trimmed.isEmpty ?? true) }
        guard written.count > 1 else { return [] }
        return Array(written.dropLast().reversed().prefix(limit))
    }
}

extension FactoryAgentsList {
    /// All agents ▸ the running agents a filter shows.
    public func shown(_ filter: AgentFilter) -> [Agent] { agents.running.filter(filter.matches) }

    /// The factory asks a filter shows: the open ones and `settled`, the
    /// one just answered that lingers after the state dropped it
    /// (`settledAsk(from:)`). Working shows no ask.
    public func asks(_ filter: AgentFilter, settled: PendingAction?) -> [PendingAction] {
        filter == .working ? [] : factoryAsks + (settled.map { [$0] } ?? [])
    }

    /// Whether All agents has a card under the filter; false shows the
    /// filter's empty state (`AgentFilter.emptyText`). Only running
    /// agents count: an exited or unknown one has no card.
    public func hasMatches(_ filter: AgentFilter, settled: PendingAction?) -> Bool {
        if !shown(filter).isEmpty || !asks(filter, settled: settled).isEmpty { return true }
        switch filter {
        case .all: return !items.isEmpty
        case .waiting: return !needsYouHeads.isEmpty
        case .working: return !workingHeads.isEmpty
        }
    }

    /// The agents a window can split beside or switch to: the running
    /// ones but `paneID`, never a factory worker or coordinator.
    public func others(than paneID: String) -> [Agent] {
        (agents.running + agents.moved).filter { $0.paneID != paneID }
    }
}

/// All agents ▸ Expand all / Collapse all: it opens and closes every shown
/// card that has no question (a card with a question shows it already).
public struct ExpandAll: Equatable, Sendable {
    /// The cards the button opens and closes.
    public let ids: [String]

    public init(shown: [Agent], hasQuestion: (String) -> Bool) {
        ids = shown.map(\.paneID).filter { !hasQuestion($0) }
    }

    /// Every one of them is open: the button says Collapse all.
    public func allExpanded(_ expanded: Set<String>) -> Bool {
        !ids.isEmpty && ids.allSatisfy(expanded.contains)
    }

    /// The open cards after a press.
    public func toggled(_ expanded: Set<String>) -> Set<String> {
        allExpanded(expanded) ? expanded.subtracting(ids) : expanded.union(ids)
    }
}

extension ComputerSnapshot {
    /// All agents' subtitle: the current computer's counts plus those of
    /// every other computer that is online. Nothing waits on a current one that is `away`.
    public static func allAgentsSummary(current: FactoryAgentsList, away: Bool = false, others: [ComputerSnapshot]) -> String {
        let lists = [current] + others.filter(\.reachability.isOnline).map(\.factoryList)
        return summaryLine(
            agents: lists.reduce(0) { $0 + $1.agents.running.count },
            projects: lists.reduce(0) { $0 + $1.items.count },
            waiting: lists.dropFirst(away ? 1 : 0).reduce(0) { $0 + $1.waitingCount }
        )
    }
}
