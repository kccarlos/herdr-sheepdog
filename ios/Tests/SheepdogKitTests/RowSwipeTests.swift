import XCTest
@testable import SheepdogKit

/// The safety rule of the swipe: a touch that moved more than 10 pt, in any
/// direction, answers nothing, also when it is back on the button.
final class RowSwipeTests: XCTestCase {
    private let width = 358.0

    private func drag(_ way: [(Double, Double)], from start: RowSwipe = RowSwipe()) -> RowSwipe {
        var swipe = start
        for (x, y) in way { swipe.drag(x: x, y: y) }
        return swipe
    }

    func testATouchThatMovedStaysMovedOnTheWayBack() {
        for far in [(-20.0, 0.0), (-60, 0), (-200, 0), (20, 0), (0, 20), (0, -60), (-8, 8)] {
            var swipe = drag([(far.0 / 2, far.1 / 2), far, (far.0 / 2, far.1 / 2), (0, 0)])
            XCTAssertTrue(swipe.moved, "\(far), and back to the button")
            XCTAssertEqual(swipe.end(width: width), .closed)
            XCTAssertTrue(swipe.moved, "the button's action can come after the finger has left")
            swipe.rest()
            XCTAssertFalse(swipe.moved)
        }
        XCTAssertFalse(drag([(-10, 0)]).moved, "10 pt is a tap")
        XCTAssertFalse(drag([(5, 5)]).moved)
    }

    func testItStartsOnlyTwiceAsMuchSidewaysAsDown() {
        XCTAssertEqual(drag([(-20, 10)]).offset, -20)
        XCTAssertEqual(drag([(-20, 11)]).offset, 0)
        // A list that scrolls does not swipe later in the same touch.
        XCTAssertEqual(drag([(0, 12), (-200, 12)]).offset, 0)
        XCTAssertEqual(drag([(30, 0)]).offset, 0, "nothing is to the right")
    }

    func testWhereItEnds() {
        func end(_ x: Double) -> RowSwipe.End { var s = drag([(-12, 0), (x, 0)]); return s.end(width: width) }
        XCTAssertEqual(end(-30), .closed)
        XCTAssertEqual(end(-60), .open)
        XCTAssertEqual(end(-179), .open)
        XCTAssertEqual(end(-180), .through, "over half of the row")
        var open = drag([(-60, 0)])
        _ = open.end(width: width)
        XCTAssertTrue(open.isOpen)
        XCTAssertEqual(open.offset, -96)
        open.drag(x: 12, y: 0)
        open.drag(x: 80, y: 0)
        XCTAssertEqual(open.end(width: width), .closed, "pushed back")
    }

    /// The list can take a touch before its width is known.
    func testNothingGoesThroughWithoutAWidth() {
        var swipe = drag([(-300, 0)])
        XCTAssertNotEqual(swipe.end(width: 0), .through)
    }

    private let here = CGPoint(x: 300, y: 200)

    /// Catches: a flick that counts twice, and so puts a row away at once, when the
    /// gesture's state is reset before `.onEnded`.
    func testATouchEndsOnceInEitherOrder() {
        var touch = DragTouch()
        touch.drags(from: here)
        XCTAssertTrue(touch.leaves())
        XCTAssertFalse(touch.ends(from: here), "it has ended already")
        XCTAssertFalse(touch.leaves())

        touch.drags(from: here)
        XCTAssertTrue(touch.ends(from: here))
        XCTAssertTrue(touch.leaves())
        XCTAssertFalse(touch.leaves(), "the state's reset comes after it")
    }

    /// Catches: answers that look live and stay dead after a flick of which SwiftUI gave only
    /// one end, and a button freed by an older touch.
    func testAButtonIsFreeAfterEveryTouchAndNotBefore() {
        var flick = DragTouch()
        XCTAssertTrue(flick.ends(from: here), "no change came before")
        XCTAssertTrue(flick.leaves())
        XCTAssertTrue(flick.moved, "the button's action can come after the finger has left")
        XCTAssertTrue(flick.rest(flick.mark))
        XCTAssertFalse(flick.moved)

        var touch = DragTouch()
        touch.drags(from: here)
        XCTAssertTrue(touch.leaves())
        let first = touch.mark
        XCTAssertFalse(touch.ends(from: here))
        XCTAssertFalse(touch.rest(first), "its late end starts the wait again")
        touch.drags(from: here)
        XCTAssertFalse(touch.rest(touch.mark), "a finger is down")
        XCTAssertTrue(touch.moved)
    }

    /// Catches: the second tap of a double tap on the card that slid under the finger, and
    /// an older move's end freeing the list after a newer one.
    func testTheListHoldsItsAnswersAfterEachMove() {
        var hold = SlideHold()
        XCTAssertFalse(hold.holds)
        let away = hold.begin(), undo = hold.begin()
        hold.end(away)
        XCTAssertTrue(hold.holds, "Undo came meanwhile")
        hold.end(undo)
        XCTAssertFalse(hold.holds)
    }
}
