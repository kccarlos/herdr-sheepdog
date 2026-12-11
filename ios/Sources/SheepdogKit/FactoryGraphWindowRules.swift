import CoreGraphics
import Foundation

// docs/dev/design/task-graph.md section 5: the pure rules behind the full-screen graph window.

/// Where a project shows its graph: the card (regular width), the **Graph** button that opens the
/// window (compact width), or nothing (fewer than two tasks).
public enum FactoryGraphPlacement: Equatable, Sendable {
    case card, button, none

    public init(tasks: [FactoryTask], regularWidth: Bool) {
        self = !FactoryGraph.canDraw(tasks) ? .none : regularWidth ? .card : .button
    }
}

extension FactoryGraph {
    /// Two tasks or more; a repeated ref is one task.
    static func canDraw(_ tasks: [FactoryTask]) -> Bool { Set(tasks.map(\.ref)).count > 1 }
}

/// What the window shows for the tasks it has now: the graph (nil when fewer than two tasks are
/// left) and the one line of words above it. The window closes only when the project is gone,
/// so it has no state of its own for a task that left or for every task done.
public struct FactoryGraphWindowContent: Equatable, Sendable {
    public let graph: FactoryGraph?
    public let notice: String?

    public init(tasks: [FactoryTask], filter: FactoryGraphFilter, asks: [PendingAction] = [], held: String? = nil,
                unreachableComputer: String? = nil) {
        let graph = FactoryGraph.canDraw(tasks) ? FactoryGraph(tasks: tasks, filter: filter, asks: asks, held: held) : nil
        let words: String? = switch graph?.message {
        case _ where graph == nil: "Nothing to draw yet. The graph needs two tasks."
        case .everyTaskDone: "Every task is done."
        case .nothingWorking: "Nothing is being worked on."
        case nil: nil
        }
        let stale = unreachableComputer.map { "Can't reach \($0). This graph may be out of date." }
        self.graph = graph
        notice = [stale, words].compactMap { $0 }.joined(separator: " ").nonEmpty
    }
}

/// Pan and pinch: from the scale that fits up to 2; Fit goes back to the fitting scale, centred.
public enum FactoryGraphZoom {
    public static let maximum: CGFloat = 2

    /// The scale at which the whole content is on screen, at most 1. 1 for an empty content or viewport.
    public static func fit(content: CGSize, viewport: CGSize) -> CGFloat {
        guard min(content.width, content.height, viewport.width, viewport.height) > 0 else { return 1 }
        return min(1, viewport.width / content.width, viewport.height / content.height)
    }

    /// A pinch or a command, kept between the fit scale and the maximum.
    public static func clamp(_ scale: CGFloat, content: CGSize, viewport: CGSize) -> CGFloat {
        min(max(scale, fit(content: content, viewport: viewport)), maximum)
    }

    /// The scroll offset after Fit: the scaled content centred on an axis it does not fill.
    public static func fitOffset(content: CGSize, viewport: CGSize) -> CGPoint {
        let scale = fit(content: content, viewport: viewport)
        return CGPoint(x: (content.width * scale - viewport.width) / 2, y: (content.height * scale - viewport.height) / 2)
    }
}
