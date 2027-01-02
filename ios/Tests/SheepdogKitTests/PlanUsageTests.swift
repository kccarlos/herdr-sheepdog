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

    /// Catches: other words than the page's, a model's window without that
    /// model picked, one that has started again, and an empty line.
    func testTheLineSaysWhatIsLeftAndWhenItIsFullAgain() {
        let all = [window(300, 62, hours: 3.75), window(10080, 81, hours: 120), window(10080, 40, hours: 120, model: "Fable")]
        XCTAssertEqual(line(all), "5 hours: 62% left, full again at 3:45 PM · Week: 81% left, full again on Monday, 12:00 PM")
        XCTAssertEqual(line(all, model: "claude-fable-5-2"),
                       "5 hours: 62% left, full again at 3:45 PM · Week: 81% left, full again on Monday, 12:00 PM · Week, Fable: 40% left, full again on Monday, 12:00 PM")
        XCTAssertEqual(line([window(300, 0, hours: 3.75), window(10080, 100, hours: 120)]), "5 hours: nothing left until 3:45 PM · Week: nothing used yet")
        XCTAssertNil(line([window(300, 62, hours: 0), window(60, 5, hours: 1)]), "started again, and a length without a name")
        XCTAssertNil(line([]))
    }

    /// Catches: old numbers shown as today's.
    func testOldNumbersSayOfWhenTheyAre() {
        let ages: [(Double, String)] = [(0.9, ""), (1, " · as of 11:00 AM"), (3.5, " · as of 8:30 AM"), (26, " · as of Tuesday, 10:00 AM"), (200, " · as of December 22")]
        for (age, words) in ages {
            XCTAssertEqual(line([window(300, 81, hours: 3.75, age: age)]), "5 hours: 81% left, full again at 3:45 PM" + words)
        }
    }

    private func clock(_ zone: String = "UTC") -> UsageClock {
        var calendar = utc
        calendar.timeZone = TimeZone(identifier: zone)!
        return UsageClock(now: now, calendar: calendar, locale: Locale(identifier: "en_GB"))
    }

    /// Catches: what is used shown as left, a number after its time, red at 10 per cent, a time of
    /// another zone, and one over midnight that names a day.
    func testWhatOneLimitSays() {
        func says(_ left: Int, _ hours: Double?, zone: String = "UTC") -> [String] {
            let window = PlanUsage.Window(minutes: 300, group: "Gemini", left: left, resetsAt: hours.map { now.addingTimeInterval($0 * 3600) })
            return PlanUsage(windows: [window]).limits(clock(zone)).map { [$0.name, $0.number ?? "-", $0.low ? "red" : "", $0.text].joined(separator: "|") }
        }
        XCTAssertEqual(says(62, 3.75), ["5 hours, Gemini|62% left||Full again at 15:45"])
        XCTAssertEqual(says(62, 13.5), ["5 hours, Gemini|62% left||Full again at 01:30"])
        XCTAssertEqual(says(62, 3.75, zone: "Asia/Tokyo"), ["5 hours, Gemini|62% left||Full again at 00:45"])
        XCTAssertEqual(says(10, 120), ["5 hours, Gemini|10% left||Full again on Monday, 12:00"])
        XCTAssertEqual(says(9, 120), ["5 hours, Gemini|9% left|red|Full again on Monday, 12:00"])
        XCTAssertEqual(says(0, 3.75), ["5 hours, Gemini|-|red|Nothing left until 15:45"])
        XCTAssertEqual(says(100, nil), ["5 hours, Gemini|100% left||Nothing used yet"])
        XCTAssertEqual(says(9, 0), ["5 hours, Gemini|-||Full again since 12:00, not read yet."])
        XCTAssertEqual(says(0, -3), ["5 hours, Gemini|-||Full again since 09:00, not read yet."])
    }

    private struct Down: Error {}

    /// Catches: one program's failure that hides another's numbers, "install CodexBar" for a failure,
    /// and numbers that are gone, or look new, after a later reading failed.
    @MainActor
    func testEachProgramHasItsOwnBlock() async {
        let board = PlanUsageBoard()
        let claude = UsageProgram(kind: "claude", name: "Claude Code"), codex = UsageProgram(kind: "codex", name: "Codex"), agy = UsageProgram(kind: "agy", name: "Antigravity")
        let numbers = PlanUsage(windows: [window(300, 62, hours: 3.75)])
        var answers: [String: PlanUsage] = ["claude": numbers, "codex": PlanUsage(windows: [])]
        let source = PlanUsageBoard.Source(programs: { [claude, codex, agy] }, read: { kind in
            guard let answer = answers[kind] else { throw Down() }
            return answer
        })
        func block(_ program: UsageProgram, offline: Bool = false) -> PlanUsageBoard.Block {
            board.block(program, computer: "Work Mac", offline: offline, clock: clock())
        }
        XCTAssertEqual(block(claude), .reading)
        XCTAssertEqual(block(claude, offline: true), .words("Loads when Work Mac is connected."))
        let limit = PlanUsage.Limit(name: "5 hours", left: 62, low: false, text: "Full again at 15:45")
        await board.open(source, now: { [now] in now })
        XCTAssertEqual(board.programs, [claude, codex, agy])
        XCTAssertEqual(block(claude), .limits([limit], asOf: nil))
        XCTAssertEqual(block(codex), .words("Codex does not say what is left."))
        XCTAssertEqual(block(agy), .failed)

        answers = ["claude": PlanUsage(windows: [], failed: true), "agy": PlanUsage(windows: [])]
        await board.open(source, now: { [now] in now })
        XCTAssertEqual(block(claude), .limits([limit], asOf: nil))
        XCTAssertEqual(block(agy), .words("Not known. To see it here, install CodexBar on Work Mac."))

        board.forget()
        XCTAssertNil(board.programs)
        XCTAssertEqual(block(claude), .reading)
        await board.open(.init(programs: { throw Down() }, read: { _ in throw Down() }))
        XCTAssertTrue(board.failed)
    }

    /// Catches: an answer that shows as the next computer's, which was asked before a new pairing.
    @MainActor
    func testAnAnswerFromBeforeIsDropped() async {
        let board = PlanUsageBoard()
        let answer = PlanUsage(windows: [window(300, 62, hours: 3.75)])
        await board.open(.init(programs: { [UsageProgram(kind: "claude", name: "Claude Code")] }, read: { _ in
            board.forget()
            return answer
        }))
        XCTAssertEqual(board.block(UsageProgram(kind: "claude", name: "Claude Code"), computer: "", offline: false, clock: clock()), .reading)
    }

    /// Catches: a state of the boards that the demo does not reach, and one that no longer decodes.
    @MainActor
    func testTheDemoShowsEveryState() async throws {
        let demo = DemoDaemon(clock: { [now] in now })
        demo.board = .usage
        demo.start()
        defer { demo.stop() }
        let client = DaemonClient(endpoint: DemoDaemon.endpoint, session: DemoDaemon.session())
        var texts: Set<String> = []
        for _ in 0 ..< 3 {
            for program in try await client.usagePrograms() where !demo.hangs(URL(string: "http://demo/api/usage/\(program.kind)")!) {
                let usage = try await client.planUsage(kind: program.kind)
                texts.formUnion(usage.failed == true ? ["failed"] : usage.windows.isEmpty ? ["none"] : usage.limits(clock()).map(\.text))
            }
        }
        for start in ["Full again at", "Full again on", "Full again since", "Nothing used yet", "Nothing left until", "failed", "none"] {
            XCTAssertTrue(texts.contains { $0.hasPrefix(start) }, "no \(start)")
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
