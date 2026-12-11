import Foundation

// docs/dev/design/task-graph.md sections 3 and 4. Pure state, no SwiftUI.

extension FactoryGraph {
    /// What a highlighted box makes strong (section 4): the box, the boxes at the other ends of
    /// its lines, and those lines. Everything else is dimmed, except a box that needs you.
    public struct Highlight: Equatable, Sendable {
        public let isActive: Bool
        public let boxes: Set<String>
        public let lines: Set<Line>

        public func dims(_ box: Box) -> Bool { isActive && !box.needsYou && !boxes.contains(box.id) }
        public func dims(_ line: Line) -> Bool { isActive && !lines.contains(line) }
    }

    /// nil or an id that is not a box: nothing is highlighted.
    public func highlight(of id: String?) -> Highlight {
        guard let id, boxes.contains(where: { $0.id == id }) else { return Highlight(isActive: false, boxes: [], lines: []) }
        let near = lines.filter { $0.from == id || $0.to == id }
        return Highlight(isActive: true, boxes: Set([id] + near.flatMap { [$0.from, $0.to] }), lines: Set(near))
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

    public mutating func tap(_ box: FactoryGraph.Box, input: Input) -> Outcome {
        guard box.kind == .task else {
            highlighted = nil
            return .setFilter(box.kind == .doneFold ? .all : .notDone)
        }
        if input == .direct || highlighted == box.id { return .open(ref: box.id) }
        highlighted = box.id
        return .highlighted(box.id)
    }

    /// Pointer hover or keyboard focus on a box; nil when it leaves.
    public mutating func point(at id: String?) { highlighted = id }
    public mutating func tapBackground() { highlighted = nil }
    /// F10: the filter changed.
    public mutating func filterChanged() { highlighted = nil }
    /// F9: forget a highlighted task that is no longer in the graph.
    public mutating func refresh(with graph: FactoryGraph) {
        if !graph.boxes.contains(where: { $0.id == highlighted }) { highlighted = nil }
    }
}
