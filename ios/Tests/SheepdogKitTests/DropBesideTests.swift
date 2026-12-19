#if os(iOS)
import XCTest
@testable import Sheepdog

/// The rule behind an iPad drop: SceneUI.beside decides where a dragged
/// agent lands. Unit-tested here; the drag gesture itself is not, because
/// a system drag session is too flaky on a simulator.
@MainActor
final class DropBesideTests: XCTestCase {
    /// One pane: the dropped agent becomes the second pane and has focus.
    func testOnePaneGainsTheDroppedAgentAsItsSecondPane() {
        let ui = SceneUI()
        ui.detail = .agent("a")
        ui.beside("b")
        XCTAssertEqual(ui.detail.panes, ["a", "b"])
        XCTAssertEqual(ui.focusedPane, 1)
    }

    /// Two panes, the first focused: the second (not focused) makes way.
    func testOfTwoPanesTheUnfocusedSecondMakesWay() {
        let ui = SceneUI()
        ui.detail = .pair("a", "b")
        ui.focusedPane = 0
        ui.beside("c")
        XCTAssertEqual(ui.detail.panes, ["a", "c"])
        XCTAssertEqual(ui.focusedPane, 1)
    }

    /// Two panes, the second focused: the first (not focused) makes way.
    func testOfTwoPanesTheUnfocusedFirstMakesWay() {
        let ui = SceneUI()
        ui.detail = .pair("a", "b")
        ui.focusedPane = 1
        ui.beside("c")
        XCTAssertEqual(ui.detail.panes, ["c", "b"])
        XCTAssertEqual(ui.focusedPane, 0)
    }

    /// An agent already on screen is focused, not shown twice.
    func testAnAgentOnScreenIsFocusedNotShownTwice() {
        let ui = SceneUI()
        ui.detail = .pair("a", "b")
        ui.focusedPane = 0
        ui.beside("b")
        XCTAssertEqual(ui.detail.panes, ["a", "b"])
        XCTAssertEqual(ui.focusedPane, 1)
    }
}
#endif
