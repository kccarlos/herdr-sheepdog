import SheepdogKit
import XCTest

final class AppLocaleTests: XCTestCase {
    /// 22:13 UTC as the app shows it on a phone set to `identifier`.
    private func time(on identifier: String) -> String {
        let formatter = DateFormatter()
        formatter.locale = .app(Locale(identifier: identifier))
        formatter.timeZone = TimeZone(identifier: "UTC")
        formatter.dateStyle = .none
        formatter.timeStyle = .short
        // The space before "PM" is a narrow one.
        return formatter.string(from: Date(timeIntervalSince1970: 1_700_000_000))
            .replacingOccurrences(of: "\u{202F}", with: " ")
    }

    func testAChinesePhoneKeepsItsClockInEnglish() {
        XCTAssertEqual(time(on: "zh_CN"), "22:13")
        XCTAssertEqual(time(on: "zh_US"), "10:13 PM")
        // The phone's own 24-hour setting, against its region's habit.
        XCTAssertEqual(time(on: "zh_US@hours=h23"), "22:13")
    }

    func testOnlyTheLanguageChanges() {
        let app = Locale.app(Locale(identifier: "zh-Hant_TW"))
        XCTAssertEqual(app.language.languageCode, .english)
        XCTAssertEqual(app.region, .taiwan)
        // An English phone is left as it is.
        XCTAssertEqual(Locale.app(Locale(identifier: "en_GB")).identifier, "en_GB")
    }
}
