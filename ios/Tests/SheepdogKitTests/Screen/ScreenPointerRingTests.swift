import XCTest
@testable import SheepdogKit

/// Option A: the ring shows while the Mac hides its cursor and just after a
/// move, never for an idle visible cursor. Plain numbers are the clock.
final class ScreenPointerRingTests: XCTestCase {
    func testTheRingShowsForAHiddenCursorOrARecentMoveOnly() {
        var ring = ScreenPointerRing()
        XCTAssertFalse(ring.shows(at: 0), "the Mac's own cursor marks the pointer")
        XCTAssertNil(ring.hidesAt(after: 0))
        ring.moved(at: 10)
        XCTAssertTrue(ring.shows(at: 11.4), "just after a move")
        XCTAssertEqual(ring.hidesAt(after: 11.4), 11.5)
        XCTAssertFalse(ring.shows(at: 11.5), "gone after 1.5 s still")
        XCTAssertNil(ring.hidesAt(after: 11.5))
        ring.cursorHidden = true
        XCTAssertTrue(ring.shows(at: 100), "the Mac hides its cursor while you type")
        XCTAssertNil(ring.hidesAt(after: 100), "it stays while the cursor is hidden")
        ring.cursorHidden = false
        XCTAssertFalse(ring.shows(at: 100))
    }
}
