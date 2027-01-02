import XCTest

/// A thread beside its project's conversation on an iPad, or in its place, on the daemon's own samples.
final class IPadProjectUITests: UITestCase {
    private var daemon: ProjectDaemon?

    override func setUpWithError() throws {
        continueAfterFailure = false
        guard UIDevice.current.userInterfaceIdiom == .pad else { throw XCTSkip("iPad only") }
        XCUIDevice.shared.orientation = .landscapeLeft
    }

    override func tearDown() {
        daemon?.stub.stop()
        daemon = nil
        XCUIDevice.shared.orientation = .portrait
        super.tearDown()
    }

    private func any(_ app: XCUIApplication, _ id: String) -> XCUIElement { app.descendants(matching: .any)[id].firstMatch }

    private func open(_ stage: ProjectDaemon.Stage, chat: [String]? = nil, _ extra: [String] = []) throws -> XCUIApplication {
        let daemon = try ProjectDaemon(stage)
        self.daemon = daemon
        if let chat {
            let clock = ISO8601DateFormatter()
            let items = chat.enumerated().map { n, text -> [String: Any] in
                ["id": "1~\(n * 100).0", "line": n * 100, "kind": "assistant", "at": clock.string(from: Date(timeIntervalSinceNow: Double(n * 5 - 600))), "text": text]
            }
            daemon.chat = [["answer": ["rev": "1~90000", "items": items] as [String: Any]]]
        }
        let app = try daemon.launch(extra)
        tapWhenTappable(app.buttons["sidebar.project.p3k9"].firstMatch, "the project in the sidebar", timeout: 20)
        XCTAssertTrue(any(app, "project.page.p3k9").waitForExistence(timeout: 15), "the page did not open")
        return app
    }

    /// Catches a thread that comes as a sheet over the conversation, a draft or an open thread that is lost when
    /// the iPad turns, and an Escape that does nothing beside a field with the keyboard.
    // ui-only: real widths of a turned iPad, the split view made anew, and a key of a hardware keyboard.
    func testAThreadStandsBesideTheConversationAndStaysWhenTheIPadTurns() throws {
        let app = try open(.working)
        let first = app.buttons["project.thread.t2"].firstMatch
        tapWhenTappable(first, "a thread in the side column")
        let detail = any(app, "project.threadSheet.t2"), field = any(app, "project.composer")
        XCTAssertTrue(detail.waitForExistence(timeout: 10))
        XCTAssertTrue(first.waitForNonExistence(timeout: 5), "the detail takes the place of the side column")
        typeWhenFocused(field, "Keep the old site")
        XCTAssertTrue(field.frame.maxX <= detail.frame.minX + 1, "side by side: \(field.frame) \(detail.frame)")
        tapWhenTappable(app.buttons["project.result.files"].firstMatch, "2 files")
        XCTAssertTrue(any(app, "project.result.list").waitForExistence(timeout: 5))

        XCUIDevice.shared.orientation = .portrait
        XCTAssertTrue(app.buttons["sidebar.show"].firstMatch.waitForExistence(timeout: 10), "upright the sidebar is away")
        XCTAssertTrue(detail.waitForExistence(timeout: 10), "the thread is still open")
        XCTAssertTrue(any(app, "project.result.list").exists, "and its list of files")
        XCTAssertEqual(field.value as? String, "Keep the old site")
        XCTAssertTrue(field.frame.maxX <= detail.frame.minX + 1, "upright too: \(field.frame) \(detail.frame)")

        tapWhenTappable(app.buttons["project.live.t4"].firstMatch, "another thread, in the conversation")
        XCTAssertTrue(any(app, "project.threadSheet.t4").waitForExistence(timeout: 10))
        XCTAssertTrue(detail.waitForNonExistence(timeout: 5))
        XCTAssertTrue(app.buttons["project.live.t4"].firstMatch.isSelected, "its row is marked")
        tapWhenTappable(field, "the field")
        // XCTest's `.escape` sends no key to an app; ⌘. is the other way to press Esc's button.
        app.typeKey(".", modifierFlags: .command)
        XCTAssertTrue(any(app, "project.threadSheet.t4").waitForNonExistence(timeout: 5), "Escape closes the thread, also from the field")
        XCTAssertEqual(field.value as? String, "Keep the old site")
    }

    /// Catches two cards for one question on one screen, and an older question that hides the one of the thread, at
    /// once or when the iPad turns.
    // ui-only: two columns of one page, and the card that comes forward over the field.
    func testTheQuestionOfAnOpenThreadStandsOnceOverTheField() throws {
        let app = try open(.permission)
        let asker = app.buttons.matching(NSPredicate(format: "label == 'Open the thread New header'")).firstMatch
        XCTAssertTrue(any(app, "project.decision.1.else").waitForExistence(timeout: 15), "the lead's own question is older")
        tapWhenTappable(app.buttons["project.thread.t3"].firstMatch, "New header")
        XCTAssertTrue(any(app, "project.threadSheet.t3").waitForExistence(timeout: 10))
        XCTAssertTrue(asker.waitForExistence(timeout: 5), "its question comes forward")
        XCUIDevice.shared.orientation = .portrait
        XCTAssertTrue(app.buttons["sidebar.show"].firstMatch.waitForExistence(timeout: 10))
        XCTAssertTrue(asker.waitForExistence(timeout: 5), "also when the iPad turned")
        XCTAssertFalse(any(app, "project.thread.permission.card").exists, "and stands once")
        tapWhenTappable(app.buttons["project.ask.next"].firstMatch, "the next question")
        XCTAssertTrue(asker.waitForNonExistence(timeout: 5))
        tapWhenTappable(app.buttons["project.thread.toQuestion"].firstMatch, "Answer it in the conversation")
        XCTAssertTrue(asker.waitForExistence(timeout: 5))
    }

    /// Catches a detail in two narrow columns with the largest text, one without a way back, and a pan from the
    /// edge that brings the sidebar instead.
    // ui-only: a real text size, and a pan beside the split view's own.
    func testWithLargeTextAThreadStandsAloneAndLeadsBack() throws {
        let app = try open(.permission, ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityL"])
        XCUIDevice.shared.orientation = .portrait
        XCTAssertTrue(app.buttons["sidebar.show"].firstMatch.waitForExistence(timeout: 10))
        let row = app.buttons["project.live.t4"].firstMatch, page = any(app, "project.page.p3k9")
        func reach() {
            for _ in 0 ..< 12 where !row.waitUntilTappable(timeout: 2) { page.swipeDown(velocity: .slow) }
            tapWhenTappable(row, "Check the pictures")
            XCTAssertTrue(any(app, "project.threadSheet.t4").waitForExistence(timeout: 10))
        }
        reach()
        let back = app.buttons["project.detail.back"].firstMatch
        XCTAssertEqual(back.label, "Garden site, something needs you")
        XCTAssertFalse(any(app, "project.composer").isTappable, "the conversation is under it")
        XCTAssertTrue(app.buttons["sidebar.show"].firstMatch.isTappable, "the only way to the sidebar")
        tapWhenTappable(back, "back")
        XCTAssertTrue(row.waitUntilTappable(timeout: 10), "the conversation is where it was")
        reach()
        let edge = page.coordinate(withNormalizedOffset: CGVector(dx: 0.004, dy: 0.5))
        edge.press(forDuration: 0.05, thenDragTo: edge.withOffset(CGVector(dx: 400, dy: 0)))
        XCTAssertTrue(any(app, "project.threadSheet.t4").waitForNonExistence(timeout: 5), "a pan from the edge goes back")
        XCTAssertFalse(app.buttons["sidebar.conversation"].firstMatch.isTappable, "and brings no sidebar")
    }

    /// Catches a brief that closes when a change is asked for beside it, and one that stays when its thread runs.
    // ui-only: the keyboard of a field beside the page, which turns into another.
    func testABriefStaysBesideTheFieldAndBecomesItsThread() throws {
        let app = try open(.suggested)
        tapWhenTappable(app.buttons["project.suggestion.s4"].firstMatch, "Redirect the old addresses", timeout: 20)
        let brief = any(app, "project.brief.s4")
        XCTAssertTrue(brief.waitForExistence(timeout: 10))
        tapWhenTappable(app.buttons["project.brief.change"].firstMatch, "Ask for a change")
        waitForText(app.descendants(matching: .any), "project.composer", "value == %@", "About “Redirect the old addresses”: ", timeout: 10)
        XCTAssertTrue(brief.exists, "there is room for both")
        tapWhenTappable(app.buttons["project.brief.start"].firstMatch, "Start this one")
        XCTAssertTrue(any(app, "project.threadSheet.t4").waitForExistence(timeout: 15), "it is its thread's page now")
        XCTAssertTrue(app.buttons["project.suggestion.s4"].firstMatch.isSelected)
        tapWhenTappable(app.buttons["project.detail.close"].firstMatch, "✕")
        XCTAssertTrue(any(app, "project.threadSheet.t4").waitForNonExistence(timeout: 5))
    }

    /// Catches a conversation that jumps when its column gets narrower, or to its end when the iPad turns.
    // ui-only: cells of other widths have other heights, and a turned iPad makes a new list.
    func testTheConversationKeepsItsPlace() throws {
        let app = try open(.working, chat: (1 ... 40).map { "Step \($0). " + String(repeating: "The page is built again with the new theme and looked at. ", count: 6) })
        let page = any(app, "project.page.p3k9")
        XCTAssertTrue(app.staticTexts.matching(NSPredicate(format: "label BEGINSWITH 'Step 40.'")).firstMatch.waitForExistence(timeout: 15))
        let list = app.collectionViews["agentChat.list"].firstMatch
        for _ in 0 ..< 3 { list.swipeDown() }
        sleep(2) // sleep-ok: the fling has to end.
        func top() -> String {
            let edge = list.frame.minY
            let steps = app.staticTexts.matching(NSPredicate(format: "label BEGINSWITH 'Step '")).allElementsBoundByIndex
            return steps.filter { $0.frame.maxY > edge + 2 }.min { $0.frame.minY < $1.frame.minY }.map { String($0.label.prefix(8)) } ?? "nothing"
        }
        let before = top()
        XCTAssertNotEqual(before, "nothing")
        tapWhenTappable(app.buttons["project.thread.t2"].firstMatch, "a thread")
        XCTAssertTrue(any(app, "project.threadSheet.t2").waitForExistence(timeout: 10))
        XCTAssertEqual(top(), before, "beside the thread")
        XCUIDevice.shared.orientation = .portrait
        XCTAssertTrue(app.buttons["sidebar.show"].firstMatch.waitForExistence(timeout: 10))
        XCTAssertTrue(page.waitForExistence(timeout: 10))
        XCTAssertEqual(top(), before, "upright")
    }
}
