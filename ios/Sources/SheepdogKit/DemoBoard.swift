import Foundation

/// The states of the demo that a board shows and the script never reaches by itself
/// (`-sheepdogDemoBoard <name>`, debug builds). Each part fills in its own.
public enum DemoBoard: String, CaseIterable, Sendable {
    /// The computer cannot be reached, `/events` neither.
    case offline
    /// Agents whose keys differ.
    case keys
    /// Every state of a plan's limits.
    case usage
    /// Many agents that change all the time.
    case calm
    /// Agents that left something running, and agents that a usage limit stopped.
    case running
}
