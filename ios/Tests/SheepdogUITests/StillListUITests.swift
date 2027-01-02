import XCTest

/// Nothing in the list of agents moves under the finger, on the Agents page against a `StubDaemon`.
/// The rules one by one are `StillListTests`'; here are a real finger, a real list and a computer
/// that keeps saying something else.
final class StillListUITests: UITestCase {
    private var stub: StubDaemon!
    /// The computer says something else each second.
    private var ticks: Timer?
    private var turn = 0
    private var finger: SynthesizedTouches.Touches?

    override func setUpWithError() throws {
        continueAfterFailure = false
        try XCTSkipIf(UIDevice.current.userInterfaceIdiom == .pad, "the iPhone's list; the iPad has the same holder and no pill")
    }

    override func tearDownWithError() throws {
        ticks?.invalidate() // here, because a failed check leaves the test without its `defer`
        ticks = nil
        try? lifted() // a finger that is still down takes the next test's taps
        stub?.stop()
        stub = nil
    }

    private struct Row {
        var alias: String
        var state = "working"
        var code: String?
    }

    private func say(_ rows: [Row], questions: [String] = []) {
        let agents = rows.map { row in
            let group = ["blocked": "needs_you", "idle": "done"][row.state] ?? row.state // as the computer sorts them
            let code = row.code.map { #","code_state":"\#($0)""# } ?? ""
            return #"{"pane_id":"\#(row.alias)","alias":"\#(row.alias)","kind":"claude","state":"\#(row.state)","current_task":"Fix it","first_seen":"2026-10-23T09:00:00Z","attention":{"group":"\#(group)","unread":false,"pinned":false,"turn":1,"seen":1}\#(code)}"#
        }
        stub.questionsState = "[" + questions.map {
            #"{"id":"q-\#($0)","pane_id":"\#($0)","kind":"answer_prompt","agent":"\#($0)","question":"Run npm test?","summary":"npm test","created_at":"2026-10-23T09:00:00Z","options":[{"index":1,"label":"Yes"},{"index":2,"label":"No"}]}"#
        }.joined(separator: ",") + "]"
        stub.agentsState = "[" + agents.joined(separator: ",") + "]"
        stub.emitFactoryChanged(project: "none") // the app asks for the state at each
    }

    private static let names = (1 ... 30).map { String(format: "agent%02d", $0) }

    private func launch() throws -> XCUIApplication {
        stub = try StubDaemon(.computer(name: "Work Mac", agents: "[]", questions: "[]"))
        stub.enableEvents = true
        say(Self.names.map { Row(alias: $0, code: $0 == "agent03" ? "all on main" : nil) })
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogComputers", "Work Mac=\(try stub.start())"]
        app.launch()
        showAgentsPane(app)
        return app
    }

    /// Every card on the screen: where it is, and how high.
    private func frames(_ app: XCUIApplication) throws -> [String: CGRect] {
        var found: [String: CGRect] = [:]
        func look(_ element: XCUIElementSnapshot) {
            let parts = element.identifier.split(separator: ".")
            if parts.count == 3, element.identifier.hasPrefix("flock.agent."), found[element.identifier] == nil { found[element.identifier] = element.frame }
            element.children.forEach(look)
        }
        look(try app.snapshot())
        return found
    }

    /// A finger that stays on the list, beside the cards: on one its long press would open the card's menu.
    /// Then a tap, 0.2 s after it: XCTest takes no second touch while one is on its way.
    private func rest(at y: CGFloat, seconds: TimeInterval, thenTap tap: CGPoint? = nil) throws {
        let point = CGPoint(x: 8, y: y)
        finger = try SynthesizedTouches.begin([[(0, point), (seconds, point)]] + (tap.map { [[(seconds + 0.2, $0), (seconds + 0.5, $0)]] } ?? []))
    }

    /// Waits until the finger has left, and the tap after it.
    private func lifted() throws {
        guard let touches = finger else { return }
        finger = nil
        XCTAssertEqual(XCTWaiter().wait(for: [touches.done], timeout: 60), .completed)
        if let failure = touches.failure { throw failure }
    }

    private func waitForState(_ app: XCUIApplication, _ alias: String, _ words: String) {
        let state = app.staticTexts["flock.agent.\(alias).state"].firstMatch
        let said = XCTNSPredicateExpectation(predicate: NSPredicate(format: "label BEGINSWITH %@", words), object: state)
        XCTAssertEqual(XCTWaiter().wait(for: [said], timeout: 10), .completed, "\(alias): \(words)")
    }

    /// 5.2 (M7) with a finger that stays on the list. Catches any row in view that changes its place or its
    /// height meanwhile, no word of a question that came, and a tap on it that does not go to the card.
    // ui-only: a finger that stays down on the real list while the computer says something else.
    // slow: one launch, and a finger that stays down for 30 s while the rows are read.
    func testEveryRowStaysWhileAFingerIsOnTheList() throws {
        let app = try launch()
        let row = app.descendants(matching: .any)["flock.agent.agent04"].firstMatch
        XCTAssertTrue(row.waitForExistence(timeout: 20))
        let before = try frames(app)
        XCTAssertGreaterThan(before.count, 4)
        try rest(at: row.frame.midY, seconds: 30)

        var rows = Self.names.map { Row(alias: $0, code: $0 == "agent03" ? "all on main" : nil) }
        func expectStill(_ what: String) throws { XCTAssertEqual(try frames(app), before, what) }
        rows[0].code = "3 files not committed"
        rows[1].state = "idle"
        say(rows)
        waitForState(app, "agent02", "Idle")
        try expectStill("a third line comes")
        rows[2].code = nil
        rows[1].state = "done"
        say(rows)
        waitForState(app, "agent02", "Done")
        try expectStill("a third line goes, and one is done")
        rows.remove(at: 4)
        rows.insert(Row(alias: "aaa"), at: 0)
        say(rows)
        waitForState(app, "agent05", "Closed")
        try expectStill("one closes, and there is a new one")
        rows[rows.count - 1].state = "blocked"
        say(rows, questions: ["agent30"])
        let pill = app.buttons["flock.needsYou"].firstMatch
        XCTAssertTrue(pill.waitForExistence(timeout: 5), "1 needs you")
        try expectStill("a question")

        try lifted()
        // The rows move, and the card is at the top: in view, so nothing has to say it.
        XCTAssertTrue(app.buttons.matching(NSPredicate(format: "identifier ENDSWITH '.option.1'")).firstMatch.waitForExistence(timeout: 10))
        XCTAssertTrue(pill.waitForNonExistence(timeout: 5))
        XCTAssertNotEqual(try frames(app), before)
    }

    /// Catches a tap that opens the agent which slid under the finger: 30 agents, and each second another
    /// one is first.
    // ui-only: taps on a real list that scrolls and changes.
    // slow: one launch and a few rounds of a swipe, a finger that rests and a tap.
    func testTheTappedAgentOpensWhileAllOfThemChange() throws {
        let app = try launch()
        XCTAssertTrue(app.buttons["flock.agent.agent01.window"].firstMatch.waitForExistence(timeout: 20))
        ticks = Timer(timeInterval: 1, repeats: true) { [self] _ in
            turn += 1
            say(Self.names.enumerated().map { n, name in Row(alias: name, state: (n + turn) % 3 == 0 ? "done" : "working", code: (n + turn) % 4 == 0 ? "all on main" : nil) })
        }
        RunLoop.main.add(ticks!, forMode: .common)
        let header = app.descendants(matching: .any)["agentScreen.header"].firstMatch
        var opened = 0
        // Where the buttons will stand is known only once the finger is down: a tap beside them does not count.
        for _ in 0 ..< 12 where opened < 3 {
            app.swipeUp(velocity: .slow)
            let middle = app.frame.midY
            guard let near = try frames(app).values.min(by: { abs($0.midY - middle) < abs($1.midY - middle) }) else { return XCTFail("a row in the middle") }
            let tap = CGPoint(x: near.maxX - 30, y: near.minY + 28)
            let down = Date(), rests: TimeInterval = 9
            try rest(at: middle, seconds: rests, thenTap: tap)
            // What the user sees: the rows that stay where they are while two more changes come.
            var seen: [String: CGRect] = [:], stands = false
            while !stands, Date().timeIntervalSince(down) < rests - 3 {
                seen = try frames(app)
                let next = turn + 2
                let changed = XCTNSPredicateExpectation(predicate: NSPredicate { [self] _, _ in turn >= next }, object: nil)
                XCTAssertEqual(XCTWaiter().wait(for: [changed], timeout: 10), .completed)
                stands = try frames(app) == seen
            }
            let inTime = Date().timeIntervalSince(down) < rests
            try lifted()
            XCTAssertTrue(stands, "the rows stand still under the finger")
            func away(_ row: CGRect) -> CGFloat { abs(row.minY + 28 - tap.y) }
            guard let (id, frame) = seen.min(by: { away($0.value) < away($1.value) }) else { return XCTFail("a row at the tap") }
            let alias = String(id.dropFirst("flock.agent.".count))
            let hits = inTime && away(frame) < 16
            let opens = header.waitForExistence(timeout: hits ? 15 : 2)
            if hits { XCTAssertTrue(opens, "\(alias) opens") }
            guard opens else { continue }
            // Rows that were read too late say nothing of the tap.
            if inTime { XCTAssertTrue(header.label.contains(alias), "\(alias) opens, not \(header.label)") }
            if hits { opened += 1 }
            app.navigationBars.buttons.element(boundBy: 0).tap()
            // Not "the first row can be tapped": in a scrolled list that one is over the edge.
            XCTAssertTrue(header.waitForNonExistence(timeout: 10), "back to the list")
            XCTAssertTrue(app.scrollViews["flock.list"].waitUntilTappable(timeout: 10), "the list")
        }
        XCTAssertEqual(opened, 3, "three taps on a button")
    }
}
