import Foundation

/// The one line about a project, over its coordinator's terminal and on its Board
/// (docs/dev/design/factory-ui.md section 2).
public struct FactoryStatusLine: Equatable, Sendable {
    public enum Kind: Sendable { case offline, question, prompt, alert, progress }

    public let kind: Kind
    public let text: String
    /// Amber means the owner has something to do; everything else is gray.
    public let isAmber: Bool

    public init(_ kind: Kind, _ text: String, isAmber: Bool = false) {
        self.kind = kind
        self.text = text
        self.isAmber = isAmber
    }
}

extension FactoryProjectHead {
    /// Set while a coordinator runs.
    var livePane: String? { state == .running ? coordinatorPane?.trimmed.nonEmpty : nil }
}

extension ComputerSnapshot {
    private var isOffline: Bool { if case .offline = reachability { true } else { false } }

    /// The pane whose terminal is the project's page; nil when the page is the Board.
    public func coordinatorPane(of projectID: String) -> String? {
        guard !isOffline else { return nil }
        return factoryHeads.first { $0.id == projectID }?.livePane
    }

    /// The first that fits.
    public func statusLine(of item: FactoryAgentsList.Item) -> FactoryStatusLine {
        if isOffline { return .init(.offline, "Can't reach \(name). This may be out of date.") }
        if item.openAsks > 0 {
            return .init(.question, item.openAsks == 1 ? "1 question for you" : "\(item.openAsks) questions for you", isAmber: true)
        }
        if item.coordinatorBlocked {
            return .init(.prompt, "The coordinator is waiting at a prompt. Answer it with the keys.", isAmber: true)
        }
        if let alert = item.alertLine { return .init(.alert, alert, isAmber: item.alertIsAmber) }
        return .init(.progress, item.head.counts.values.contains { $0 > 0 } ? item.countsLine : "No plan yet")
    }
}
