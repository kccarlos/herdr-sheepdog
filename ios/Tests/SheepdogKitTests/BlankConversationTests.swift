import Foundation
import XCTest
@testable import SheepdogKit

final class BlankConversationTests: XCTestCase {
    /// Catches the record losing its count from one launch to the next, or
    /// taking in more than the count and the version.
    func testTheRecordIsACountAndTheAppVersion() throws {
        let name = "blank-conversation-tests"
        let defaults = try XCTUnwrap(UserDefaults(suiteName: name))
        defaults.removePersistentDomain(forName: name)
        defer { defaults.removePersistentDomain(forName: name) }
        XCTAssertEqual(BlankConversationLog.record(version: "1.2.3 (4)", defaults: defaults), "blank conversation: count 1, app 1.2.3 (4)")
        XCTAssertEqual(BlankConversationLog.record(version: "1.2.3 (4)", defaults: defaults), "blank conversation: count 2, app 1.2.3 (4)")
    }

    /// Catches a record while there is nothing to show, while the list moves,
    /// or when it is too small to hold a row.
    @MainActor
    func testOnlyAListAtRestWithMessagesIsLookedAt() {
        func judged(messages: Bool = true, scrolling: Bool = false, height: CGFloat = 600) -> Bool {
            RowsOnScreen.canLookBlank(hasMessages: messages, scrolling: scrolling, listHeight: height)
        }
        XCTAssertTrue(judged())
        XCTAssertFalse(judged(messages: false), "nothing to show")
        XCTAssertFalse(judged(scrolling: true), "moving")
        XCTAssertFalse(judged(height: 100), "a sliver")
    }

    /// Catches either kind of blank page going unseen. The numbers were read
    /// from a list with the fault of #1100: the second stood past its end,
    /// white, while SwiftUI reported nine rows on screen.
    @MainActor
    func testAListWithNoRowOrPastItsEndLooksBlank() {
        XCTAssertTrue(RowsOnScreen.looksBlank(rowsOnScreen: 9, offset: 878, contentHeight: 792), "past its end")
        XCTAssertTrue(RowsOnScreen.looksBlank(rowsOnScreen: 0, offset: 909, contentHeight: 1497), "no row")
        XCTAssertFalse(RowsOnScreen.looksBlank(rowsOnScreen: 10, offset: 1761, contentHeight: 2349))
        XCTAssertFalse(RowsOnScreen.looksBlank(rowsOnScreen: 10, offset: nil, contentHeight: nil), "no scroll view to read")
    }

    /// Catches one blank page recorded again and again, also while its rows
    /// are reported on screen, and a later one not recorded.
    @MainActor
    func testEachBlankIsTakenOnce() {
        let rows = RowsOnScreen()
        XCTAssertTrue(rows.takeBlank(true))
        XCTAssertFalse(rows.takeBlank(true), "the same blank")
        rows.set("a", visible: true)
        XCTAssertFalse(rows.takeBlank(true), "a row reported, the page still blank")
        XCTAssertFalse(rows.takeBlank(false), "not blank")
        XCTAssertTrue(rows.takeBlank(true), "a later blank")
    }
}
