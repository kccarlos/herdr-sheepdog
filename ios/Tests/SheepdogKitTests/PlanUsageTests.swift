@testable import SheepdogKit
import XCTest

final class PlanUsageTests: XCTestCase {
    override func tearDown() {
        StubProtocol.handler = nil
        StubProtocol.seen = []
    }

    private let now = Date(timeIntervalSince1970: 1_798_632_000) // Wed 2026-12-30 12:00 UTC
    private var utc: Calendar {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = TimeZone(identifier: "UTC")!
        return calendar
    }

    private func line(_ windows: [PlanUsage.Window], model: String = "") -> String? {
        // The space before AM and PM is a narrow one on newer systems.
        PlanUsage(windows: windows).line(model: model, now: now, calendar: utc, locale: Locale(identifier: "en_US"))?
            .replacingOccurrences(of: "\u{202F}", with: " ")
    }

    private func window(_ minutes: Int, _ left: Int, hours: Double, model: String? = nil, age: Double? = nil) -> PlanUsage.Window {
        .init(minutes: minutes, model: model, left: left, resetsAt: now.addingTimeInterval(hours * 3600),
              asOf: age.map { now.addingTimeInterval(-$0 * 3600) })
    }

    /// Catches: a day where the time is meant, a model's window without that
    /// model picked, one that has started again, and an empty line.
    func testTheLineSaysWhatIsLeftAndWhenItStartsAgain() {
        let all = [window(300, 62, hours: 3.75), window(10080, 81, hours: 120), window(10080, 40, hours: 120, model: "Fable")]
        XCTAssertEqual(line(all), "5 hours: 62% left, resets 3:45 PM · Week: 81% left, resets Mon")
        XCTAssertEqual(line(all, model: "claude-fable-5-2"),
                       "5 hours: 62% left, resets 3:45 PM · Week: 81% left, resets Mon · Week, Fable: 40% left, resets Mon")
        XCTAssertNil(line([window(300, 62, hours: 0), window(60, 5, hours: 1)]), "started again, and a length without a name")
        XCTAssertNil(line([]))
    }

    /// Catches: old numbers shown as today's, and "1 hours".
    func testOldNumbersSayHowOldTheyAre() {
        let ages: [(Double, String)] = [(0.9, ""), (1, " · as of 1 hour ago"), (3.9, " · as of 3 hours ago"), (24, " · as of 1 day ago"), (50, " · as of 2 days ago")]
        for (age, words) in ages {
            XCTAssertEqual(line([window(10080, 81, hours: 120, age: age)]), "Week: 81% left, resets Mon" + words)
        }
    }

    /// Catches: another address, or the daemon's names not decoding.
    func testTheDaemonIsAskedForTheKind() async throws {
        StubProtocol.handler = { _ in (200, Data(#"{"windows":[{"minutes":300,"left":62,"resets_at":"2026-12-30T15:45:00Z"},{"minutes":10080,"model":"Fable","left":40,"resets_at":"2027-01-04T12:00:00Z","as_of":"2026-12-30T09:00:00Z"}]}"#.utf8)) }
        let usage = try await StubProtocol.client().planUsage(kind: "claude")
        XCTAssertEqual(usage.windows, [window(300, 62, hours: 3.75), window(10080, 40, hours: 120, model: "Fable", age: 3)])
        // Another test's late request can be in the list too.
        let asked = StubProtocol.seen.first { $0.url?.absoluteString == "http://127.0.0.1:7799/api/usage/claude" }
        XCTAssertEqual(asked?.httpMethod, "POST")
    }
}
