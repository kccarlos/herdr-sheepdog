#if os(iOS)
import SwiftUI
import XCTest
@testable import Sheepdog

/// `StableMenu` is equal to the last one whenever its value is, whatever
/// closures its parent made this time: that is what lets SwiftUI skip an
/// open menu's body when the screen re-renders. (Whether SwiftUI asks is
/// its own business; IPadRenderChurnUITests checks what the user sees.)
@MainActor
final class StableMenuTests: XCTestCase {
    private func menu(_ value: Int, _ title: String) -> StableMenu<Int, Text, Text> {
        StableMenu(value: value, probe: "test", content: { _ in Text(title) }, label: { _ in Text(title) })
    }

    func testTheSameValueWithNewClosuresIsEqual() {
        XCTAssertTrue(menu(1, "a") == menu(1, "b"))
    }

    func testAnotherValueIsNotEqual() {
        XCTAssertFalse(menu(1, "a") == menu(2, "a"))
    }
}
#endif
