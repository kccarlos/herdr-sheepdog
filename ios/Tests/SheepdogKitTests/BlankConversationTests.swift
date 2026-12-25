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
    /// or when it is too small to hold a row, and no record for a blank page.
    @MainActor
    func testOnlyAListAtRestWithMessagesAndNoRowLooksBlank() {
        func blank(noRow: Bool = true, messages: Bool = true, scrolling: Bool = false, height: CGFloat = 600) -> Bool {
            RowsOnScreen.looksBlank(noRowOnScreen: noRow, hasMessages: messages, scrolling: scrolling, listHeight: height)
        }
        XCTAssertTrue(blank())
        XCTAssertFalse(blank(noRow: false), "a row is on screen")
        XCTAssertFalse(blank(messages: false), "nothing to show")
        XCTAssertFalse(blank(scrolling: true), "moving")
        XCTAssertFalse(blank(height: 100), "a sliver")
    }

    /// Catches one blank page recorded again and again, and a later one not
    /// recorded.
    @MainActor
    func testEachBlankIsTakenOnce() {
        let rows = RowsOnScreen()
        XCTAssertTrue(rows.takeBlank())
        XCTAssertFalse(rows.takeBlank(), "the same blank")
        rows.set("a", visible: true)
        XCTAssertFalse(rows.takeBlank(), "a row is on screen")
        rows.set("a", visible: false)
        XCTAssertTrue(rows.takeBlank(), "a later blank")
    }
}
