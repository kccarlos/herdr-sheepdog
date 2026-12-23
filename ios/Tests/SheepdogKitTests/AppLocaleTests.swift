import SheepdogKit
import XCTest

final class AppLocaleTests: XCTestCase {
    func testOnlyANonEnglishLocaleBecomesEnglish() {
        XCTAssertEqual(Locale.app(Locale(identifier: "zh-Hans_CN")).identifier, "en_US")
        XCTAssertEqual(Locale.app(Locale(identifier: "zh-Hant_TW")).identifier, "en_US")
        // An English phone keeps its own region: its date order and clock.
        XCTAssertEqual(Locale.app(Locale(identifier: "en_GB")).identifier, "en_GB")
    }
}
