import CoreGraphics
import Foundation

// docs/dev/design/task-graph.md section 5 and PR 3. Pure rules behind the full-screen graph
// window. STUBS: they return empty values until the PR 3 writer makes the tests green.

/// Where a project shows its graph: the card (regular width), the **Graph** button that opens the
/// window (compact width), or nothing (fewer than two tasks).
public enum FactoryGraphPlacement: Equatable, Sendable {
    case card, button, none

    public init(tasks: [FactoryTask], regularWidth: Bool) { self = .none }
}

/// What the window shows for the tasks it has now: the graph (nil when fewer than two tasks are
/// left) and the one line of words above it. The window closes only when the project is gone,
/// so it has no state of its own for a task that left or for every task done.
public struct FactoryGraphWindowContent: Equatable, Sendable {
    public let graph: FactoryGraph?
    public let notice: String?

    public init(tasks: [FactoryTask], filter: FactoryGraphFilter, asks: [PendingAction] = [], held: String? = nil,
                unreachableComputer: String? = nil) {
        graph = nil
        notice = nil
    }
}

/// Pan and pinch: from the scale that fits up to 2; Fit goes back to the fitting scale, centred.
public enum FactoryGraphZoom {
    public static let maximum: CGFloat = 0

    /// The scale at which the whole content is on screen, at most 1. 1 for an empty content or viewport.
    public static func fit(content: CGSize, viewport: CGSize) -> CGFloat { 0 }

    /// A pinch or a command, kept between the fit scale and the maximum.
    public static func clamp(_ scale: CGFloat, content: CGSize, viewport: CGSize) -> CGFloat { scale }

    /// The scroll offset after Fit: the scaled content centred on an axis it does not fill.
    public static func fitOffset(content: CGSize, viewport: CGSize) -> CGPoint { .zero }
}

extension FactoryGraphLayout {
    /// What the window must draw for the part of the graph at `rect` (graph coordinates; the view
    /// grows the visible rectangle by a margin): the boxes whose frame meets it and the lines
    /// whose route meets it, also a long line with both ends outside. Nothing else is drawn, so
    /// no drawing is as large as the whole graph.
    public struct Visible: Equatable, Sendable {
        public let boxes: Set<String>
        public let lines: [Route]
    }

    public func visible(in rect: CGRect) -> Visible { Visible(boxes: [], lines: []) }
}
