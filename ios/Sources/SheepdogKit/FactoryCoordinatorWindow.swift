import Foundation

/// The coordinator's terminal as a project's page.
public struct FactoryCoordinatorWindow: Equatable {
    public let projectName: String
    /// Set while a coordinator runs.
    public let coordinatorPane: String?

    public init(head: FactoryProjectHead) {
        projectName = head.name
        coordinatorPane = head.state == .running ? head.coordinatorPane?.trimmed.nonEmpty : nil
    }

    public var headerAccessibilityLabel: String { "\(projectName) coordinator, running" }
    public var promptPlaceholder: String { "Ask the \(projectName) coordinator…" }
    public var promptAccessibilityLabel: String { "Message to the \(projectName) coordinator" }
    /// The pane closed and the project's state has not caught up yet.
    public var endedHeading: String { "The \(projectName) coordinator is not running" }
    public var endedBody: String { "The terminal comes back when a coordinator runs again." }

    public static func inputErrorMessage(_ error: Error, projectName: String, computerName: String) -> String {
        if case let .rejected(409, message) = error as? DaemonError,
           message.contains("waiting at a prompt") {
            return "Not sent: the \(projectName) coordinator is waiting at its own prompt. Answer it with the keys, or on its card in Agents."
        }
        return "Not sent to the \(projectName) coordinator on \(computerName). \((error as? DaemonError)?.message ?? error.localizedDescription)"
    }
}
