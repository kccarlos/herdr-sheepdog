import Foundation

// STUBS for task graph PR 2 (docs/dev/design/task-graph.md sections 3 and 4). They compile and
// answer wrongly on purpose; the writer replaces them. Pure state, no SwiftUI.

/// The board layout rule moves out of `FactoryTaskGraph` (which PR 2 deletes) under this name.
public typealias FactoryBoardLayout = FactoryTaskGraph.BoardLayout

extension FactoryGraph {
    /// What a highlighted box makes strong (section 4): the box, the boxes at the other ends of
    /// its lines, and those lines. Everything else is dimmed, except a box that needs you.
    public struct Highlight: Equatable, Sendable {
        public let isActive: Bool
        public let boxes: Set<String>
        public let lines: Set<Line>

        public func dims(_ box: Box) -> Bool { false }
        public func dims(_ line: Line) -> Bool { false }
    }

    /// nil or an id that is not a box: nothing is highlighted.
    public func highlight(of id: String?) -> Highlight {
        Highlight(isActive: false, boxes: [], lines: [])
    }
}

/// Which box is highlighted, and what a tap, a click, a focus or a change of filter does to it.
/// The view holds one and passes `highlighted` to `FactoryGraph.init(held:)` (F8).
public struct FactoryGraphSelection: Equatable, Sendable {
    public enum Input: Sendable {
        /// A finger: the first tap highlights, the second opens.
        case touch
        /// A pointer click, Return on a focused box, or VoiceOver: opens at once.
        case direct
    }

    public enum Outcome: Equatable, Sendable {
        case highlighted(String)
        case open(ref: String)
        /// A fold was tapped (F7): the view sets the filter.
        case setFilter(FactoryGraphFilter)
    }

    public private(set) var highlighted: String?

    public init(highlighted: String? = nil) { self.highlighted = highlighted }

    public mutating func tap(_ box: FactoryGraph.Box, input: Input) -> Outcome { .highlighted("") }
    /// Pointer hover or keyboard focus on a box; nil when it leaves.
    public mutating func point(at id: String?) {}
    public mutating func tapBackground() {}
    /// F10: the filter changed.
    public mutating func filterChanged() {}
    /// F9: forget a highlighted task that is no longer in the graph.
    public mutating func refresh(with graph: FactoryGraph) {}
}
