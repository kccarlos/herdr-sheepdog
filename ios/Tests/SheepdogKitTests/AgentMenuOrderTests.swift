#if os(iOS)
@testable import Sheepdog
import SheepdogKit
import XCTest

/// The menus that list agents (the iPad Split picker, ⋯ ▸ Switch agent)
/// keep each item in its place while states change: a CI run lost a tap on
/// the Split picker when a waiting agent jumped to the top under it.
final class AgentMenuOrderTests: XCTestCase {
    func testTheSplitPickerListsAgentsByNameWhateverTheirState() {
        // The order the app lists running agents in: waiting first, then working, then done.
        let running = [
            Agent(paneID: "p3", alias: "codex-payments", state: .blocked),
            Agent(paneID: "p2", alias: "codex-docs", state: .working),
            Agent(paneID: "p1", alias: "claude-migration", state: .done),
        ]
        let pane = PaneChrome(splitCandidates: running, onSplit: { _ in }, onGone: {})
        XCTAssertEqual(pane.key.splitCandidates.map(\.name), ["claude-migration", "codex-docs", "codex-payments"])
    }
}
#endif
