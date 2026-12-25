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
}
