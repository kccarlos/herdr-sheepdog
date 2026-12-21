#if os(iOS)
import RemoteDesktopCore
import XCTest
@testable import SheepdogKit

/// When a failed High Performance attempt tries Standard (design: Standard
/// mode fallback, 3.1). The rule follows the vendored recovery advice, so
/// only the rows that matter are pinned here.
final class ScreenModeRuleTests: XCTestCase {
    /// Catches: a weaker try after "not encrypted" or after a Mac that failed
    /// to prove itself; `busy` (always High Performance's media) no longer
    /// falling back.
    func testStandardIsTriedOnlyWhereTheBackEndOffersIt() {
        XCTAssertTrue(ScreenModeRule.fallsBack(after: .modeUnavailable(mode: .highPerformance, reason: .mediaBlocked)))
        XCTAssertTrue(ScreenModeRule.fallsBack(after: .busy(detail: "another viewer")))
        XCTAssertFalse(ScreenModeRule.fallsBack(after: .modeUnavailable(mode: .highPerformance, reason: .notPermitted)))
        XCTAssertFalse(ScreenModeRule.fallsBack(after: .serverNotAuthenticated(detail: "x")))
        // A wrong password and Cancel are the person's answer: a vendored change offering Standard there must show here.
        XCTAssertFalse(ScreenModeRule.fallsBack(after: .authenticationFailed(detail: nil)))
        XCTAssertFalse(ScreenModeRule.fallsBack(after: .cancelled))
    }
}
#endif
