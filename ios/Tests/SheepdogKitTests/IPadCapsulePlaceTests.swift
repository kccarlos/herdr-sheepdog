import XCTest
@testable import SheepdogKit

final class IPadCapsulePlaceTests: XCTestCase {
    /// One rule decides the sidebar's capsule: a wrong row means two
    /// capsules at once, or none beside a terminal or on a pushed page.
    func testTheSidebarDocksTheCapsuleOnlyWhereTheDetailCannotTakeIt() {
        let rows: [(root: Bool, pushed: Bool, shown: Bool, docks: Bool, what: String)] = [
            (true, false, true, false, "Conversation, All agents or a Board: over the detail"),
            (false, false, true, true, "a terminal in front, sidebar shown"),
            (false, false, false, false, "a terminal, sidebar hidden: a clean view"),
            (true, true, true, true, "a page pushed over a root that takes the capsule"),
            (true, true, false, false, "the same, sidebar hidden"),
        ]
        for row in rows {
            XCTAssertEqual(IPadCapsulePlace.sidebarDocks(rootTakesCapsule: row.root, pagePushed: row.pushed, sidebarShown: row.shown), row.docks, row.what)
        }
    }
}
