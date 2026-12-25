import XCTest

/// The Conversation must still be anchored to its newest row after its pane
/// is removed and reinserted. This runs against the paused offline demo so
/// none of the scripted agents add rows while the test switches panes.
final class ConversationPaneSwitchUITests: UITestCase {
    override func setUpWithError() throws {
        continueAfterFailure = false
    }

    // slow: up to 188 s on a slow CI runner (census 2026-12-15), so a hang fails after 5 min, not the default 3
    func testNewestMessageStaysVisibleAfterFivePaneSwitches() throws {
        executionTimeAllowance = 300
        let app = XCUIApplication()
        app.launchArguments = [
            "-sheepdogResetState",
            "-sheepdogNoAnimations",
            "-sheepdogDemoSilent",
            "-sheepdogDemoPaused",
            "-sheepdogOpenDemo",
        ]
        app.launch()
        XCTAssertTrue(app.descendants(matching: .any)["demo.header"].waitForExistence(timeout: 15), "the demo opened")

        // Four exchanges make the lazy stack taller than the viewport.
        let question = visibleButton(app, "demo.question.0")
        for _ in 1 ... 4 {
            tapWhenTappable(question, "the status question")
            waitUntilTappable(question, "the status question")
        }
        let replies = app.staticTexts.matching(
            NSPredicate(format: "label CONTAINS 'claude-auth is still fixing the login'")
        )
        XCTAssertTrue(replies.firstMatch.waitForExistence(timeout: 10), "the conversation has several messages")

        for pass in 1 ... 5 {
            showAgentsPane(app)
            // A row arriving while the Conversation is offscreen must not
            // leave its lazy list scrolled into empty space.
            tapWhenTappable(question, "the status question", file: #filePath, line: #line)
            waitUntilTappable(question, "the status question")
            showConversationPane(app)
            let newestRow = replies.element(boundBy: replies.count - 1)
            XCTAssertTrue(newestRow.waitForExistence(timeout: 2), "pass \(pass): the newest row is still in the list")
            XCTAssertTrue(newestRow.isHittable, "pass \(pass): the newest row is visible without scrolling")
        }
    }

    /// Catches three ways to lose the reader's place when an earlier page
    /// loads: the list jumps to the page's oldest row, by the pull or by the
    /// button, and a pull whose page takes half a second loads nothing.
    // ui-only: a finger's pull and the list springing back from it.
    // slow: a launch, two pages and the swipes up to them
    func testAnEarlierPageKeepsTheReadersPlace() throws {
        let iso = ISO8601DateFormatter()
        let noon = Calendar.current.startOfDay(for: Date()).addingTimeInterval(-5 * 86400 + 12 * 3600)
        func page(_ ids: Range<Int>) -> String {
            let items = ids.map { id in
                let at = noon.addingTimeInterval(Double(id / 20) * 43200 + Double(id % 20))
                let text = "Row \(id). " + String(repeating: "Some more words. ", count: id % 5)
                return #"{"id":\#(id),"ts":"\#(iso.string(from: at))","kind":"\#(id % 3 == 0 ? "shepherd" : "dog")","text":"\#(text)"}"#
            }
            let more = ids.lowerBound > 1 ? #","next_before":\#(ids.lowerBound)"# : ""
            return #"{"items":[\#(items.joined(separator: ","))]\#(more)}"#
        }
        let stub = try StubDaemon(.computer(name: "Mac", agents: "[]", questions: "[]"))
        stub.conversationHandler = { _ in page(81 ..< 121) }
        stub.olderHandler = { before in
            usleep(500_000) // sleep-ok: fixture delay in a fake: the slow page is the case under test
            return page(before - 40 ..< before)
        }
        let host = try stub.start()
        defer { stub.stop() }
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogComputers", "Mac=\(host)"]
        app.launch()

        let high = app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.3))
        let low = app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.85))
        // Too short to pull: a long swipe that met the top under the finger
        // loaded the earlier page here, the app kept the place, and the next
        // swipes went on to the top of that page.
        let flick = app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.4))
        let older = app.buttons["conversation.older"]
        func text(_ row: Int) -> XCUIElement {
            app.descendants(matching: .any).matching(NSPredicate(format: "label CONTAINS %@", "Row \(row).")).firstMatch
        }
        func top(_ row: Int) -> CGFloat? { (try? text(row).snapshot())?.frame.minY }
        XCTAssertTrue(text(120).waitForExistence(timeout: 20), "the newest page")
        for (first, pull) in [(81, true), (41, false)] {
            for _ in 0 ..< 20 where !older.isTappable {
                high.press(forDuration: 0.02, thenDragTo: flick, withVelocity: 3000, thenHoldForDuration: 0)
            }
            XCTAssertTrue(older.waitUntilTappable(timeout: 5), "the top of the list")
            // The swipe can still spring back.
            XCTAssertTrue(text(first).waitForExistence(timeout: 5), "row \(first), the first one")
            var before = try XCTUnwrap(top(first)), still = 0
            let settled = Date().addingTimeInterval(5)
            while still < 2, Date() < settled {
                usleep(200_000) // sleep-ok: polls until the list stands still, with a deadline
                let next = try XCTUnwrap(top(first))
                still = next == before ? still + 1 : 0
                before = next
            }
            XCTAssertEqual(still, 2, "the list stands still")
            if pull {
                high.press(forDuration: 0.05, thenDragTo: low, withVelocity: 600, thenHoldForDuration: 0.2)
            } else {
                older.tap()
            }
            // The button and the day heading above the row make room for the
            // new rows, so it ends a little higher than it was.
            let deadline = Date().addingTimeInterval(15)
            var now: CGFloat?
            repeat {
                now = top(first)
                usleep(200_000) // sleep-ok: polls for a lasting state, with a deadline
            } while !(now.map { (before - 120 ... before - 30).contains($0) } ?? false) && Date() < deadline
            XCTAssertTrue(now.map { (before - 120 ... before - 30).contains($0) } ?? false,
                          "row \(first) stays at the top after the \(pull ? "pull" : "tap"): was at \(before), now \(now.map { "\($0)" } ?? "not on screen")")
        }
    }

    /// The demo keeps the real screen under its cover, so each tab exists
    /// more than once. Pick the copy that is actually on screen.
    private func visibleButton(_ app: XCUIApplication, _ id: String) -> XCUIElement {
        let matches = app.buttons.matching(identifier: id)
        XCTAssertTrue(matches.firstMatch.waitForExistence(timeout: 10), id)
        let deadline = Date().addingTimeInterval(10)
        repeat {
            for index in 0 ..< matches.count where matches.element(boundBy: index).isTappable {
                return matches.element(boundBy: index)
            }
            usleep(150_000)
        } while Date() < deadline
        XCTFail("no visible \(id)")
        return matches.firstMatch
    }

    private func waitUntilTappable(_ element: XCUIElement, _ what: String, timeout: TimeInterval = 10) {
        XCTAssertTrue(element.waitUntilTappable(timeout: timeout), "\(what) never became tappable")
    }

    private func showConversationPane(_ app: XCUIApplication, file: StaticString = #filePath, line: UInt = #line) {
        let tabs = app.buttons.matching(identifier: "main.pane.conversation")
        XCTAssertTrue(tabs.firstMatch.waitForExistence(timeout: 10), "main.pane.conversation", file: file, line: line)
        let deadline = Date().addingTimeInterval(20)
        repeat {
            for index in 0 ..< tabs.count where tabs.element(boundBy: index).isTappable {
                let tab = tabs.element(boundBy: index)
                if tab.isSelected { return }
                tapWhenTappable(tab, "the Conversation tab", file: file, line: line)
                break
            }
            usleep(300_000)
        } while Date() < deadline
        XCTFail("the Conversation pane never opened", file: file, line: line)
    }

}
