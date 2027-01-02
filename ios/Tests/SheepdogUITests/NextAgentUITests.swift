import XCTest

/// After an answer one line names the next agent that needs you, and one tap goes there. The line and
/// the next card come where the last answer stood, so a finger that taps on must answer nothing.
final class NextAgentUITests: UITestCase {
    /// Three agents ask on two computers: pay first, then blog on the other one, then shop.
    // ui-only: real quick taps on a place where another button comes meanwhile, and the way back.
    func testQuickTapsWhereTheLastAnswerStoodAnswerNothing() throws {
        try XCTSkipIf(UIDevice.current.userInterfaceIdiom == .pad, "the way back is the iPhone's")
        let pay = StubDaemon.blocked(alias: "pay", space: "shop", pane: "w1:p1", question: "Make this edit?", created: "2026-10-23T09:00:00Z")
        let blog = StubDaemon.blocked(alias: "blog", space: "site", pane: "h1:p1", question: "Publish the post now?", created: "2026-10-23T09:01:00Z")
        let shop = StubDaemon.blocked(alias: "shop", space: "shop", pane: "w1:p2", question: "Run the tests?", created: "2026-10-23T09:02:00Z")
        let work = try StubDaemon(.computer(name: "Work Mac", agents: "[\(pay.agent),\(shop.agent)]", questions: "[\(pay.question),\(shop.question)]"))
        let home = try StubDaemon(.computer(name: "Home Mac", agents: "[\(blog.agent)]", questions: "[\(blog.question)]"))
        work.screens = ["w1:p1": "pay waits\n", "w1:p2": "shop waits\n"]
        home.screens = ["h1:p1": "blog waits\n"]
        work.answerHandler = { [weak work] _ in
            work?.questionsState = "[\(shop.question)]"
            return (200, #"{"ok":true,"spoken":"Answered."}"#)
        }
        let workHost = try work.start(), homeHost = try home.start()
        defer { work.stop(); home.stop() }

        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogComputers", "Work Mac=\(workHost);Home Mac=\(homeHost)"]
        app.launch()
        showAgentsPane(app)
        openAgentWindow(app, alias: "pay")

        // The lowest answer, tapped twice: the second tap lands on the line that comes there.
        let no = app.buttons["question.pay.option.2"]
        tapSettled(no, "No", times: 2)
        let line = app.buttons["nextLine.open"]
        XCTAssertTrue(line.waitForExistence(timeout: 10), "the line after the answer")
        XCTAssertEqual(line.label, "Next: blog · Home Mac, 2 waiting", "the oldest question over both computers")
        XCTAssertEqual(app.descendants(matching: .any)["approval.answered"].label, "You chose No")
        XCTAssertFalse(app.buttons["question.blog.option.1"].exists, "nothing opens by itself")

        // Three taps on the line: the first opens the next agent, the others land on its page, where
        // the keys of its terminal come (regression: one opened More keys).
        tapSettled(line, "Next", times: 3)
        XCTAssertTrue(app.buttons["question.blog.option.1"].waitForExistence(timeout: 15), "blog's page with its question")
        XCTAssertFalse(line.exists)
        XCTAssertEqual(work.answerBodies().count, 1, "only the first tap answered")
        XCTAssertEqual(home.answerBodies().count, 0, "no tap answered the next agent")

        XCTAssertFalse(app.navigationBars["More keys"].exists, "no tap pressed a key of the next agent")
        XCTAssertEqual(home.agentInputBodies().count, 0, "nothing was sent to the next agent")

        // Back goes to the list, not through pay.
        tapWhenTappable(app.navigationBars.buttons.element(boundBy: 0), "Back")
        XCTAssertTrue(app.buttons["main.pane.conversation"].firstMatch.waitForExistence(timeout: 10), "the list")
        XCTAssertEqual(work.answerBodies().count + home.answerBodies().count, 1)
    }

    /// Regression: the card did not say that others wait, or how long it has.
    // ui-only: one tap from a real card to another agent's page, with a quick second one on that page.
    func testTheCardShowsItsPlaceAndTheNextWithoutAnAnswer() throws {
        let pay = StubDaemon.blocked(alias: "pay", space: "shop", pane: "w1:p1", question: "Make this edit?", created: "2026-10-23T09:00:00Z")
        let blog = StubDaemon.blocked(alias: "blog", space: "site", pane: "h1:p1", question: "Publish the post now?", created: "2026-10-23T09:01:00Z")
        let work = try StubDaemon(.computer(name: "Work Mac", agents: "[\(pay.agent)]", questions: "[\(pay.question)]"))
        let home = try StubDaemon(.computer(name: "Home Mac", agents: "[\(blog.agent)]", questions: "[\(blog.question)]"))
        work.screens = ["w1:p1": "pay waits\n"]
        home.screens = ["h1:p1": "blog waits\n"]
        let workHost = try work.start(), homeHost = try home.start()
        defer { work.stop(); home.stop() }

        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogComputers", "Work Mac=\(workHost);Home Mac=\(homeHost)"]
        app.launch()
        showAgentsPane(app)
        openAgentWindow(app, alias: "pay")
        let next = app.buttons["project.ask.next"]
        XCTAssertTrue(next.waitForExistence(timeout: 15), "others wait")
        XCTAssertEqual(next.label, "Show the next question")
        // VoiceOver says the place once, as the button's value.
        XCTAssertTrue((next.value as? String ?? "").contains("1 of 2"), "\(next.value ?? "no value")")
        tapSettled(next, "the next question", times: 2)
        XCTAssertTrue(app.buttons["question.blog.option.1"].waitForExistence(timeout: 15), "blog's page with its question")
        XCTAssertTrue((app.buttons["project.ask.next"].value as? String ?? "").contains("2 of 2"), "the second tap did not go back")
        XCTAssertEqual(work.answerBodies().count + home.answerBodies().count, 0)
    }

    /// Regression: at the largest text every question on an agent's page stood behind "Answer". Or the card
    /// grew past the screen, under the title and over the keys, and nothing of it scrolled.
    // ui-only: a finger has to reach every answer between the real navigation bar and the real keys.
    func testAtTheLargestTextEveryAnswerIsInReach() throws {
        let pay = StubDaemon.blocked(alias: "pay", space: "shop", pane: "w1:p1", question: "Run all the tests of the shop?")
        let long = #"{"index":2,"label":"Yes, and don’t ask again for npm test commands in shop"},{"index":3,"label":"No"}"#
        let asks = pay.question.replacingOccurrences(of: #"{"index":2,"label":"No"}"#, with: long)
        let work = try StubDaemon(.computer(name: "Work Mac", agents: "[\(pay.agent)]", questions: "[\(asks)]"))
        work.screens = ["w1:p1": "pay waits\n"]
        let host = try work.start()
        defer { work.stop() }

        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogComputers", "Work Mac=\(host)",
                               "-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"]
        app.launch()
        showAgentsPane(app)
        openAgentWindow(app, alias: "pay")
        let yes = app.buttons["question.pay.option.1"], no = app.buttons["question.pay.option.3"]
        XCTAssertTrue(yes.waitForExistence(timeout: 15), "not behind Answer")
        XCTAssertFalse(app.buttons["questions.answer"].exists)
        XCTAssertTrue(yes.isHittable && no.isHittable, "both in reach without a scroll")
        XCTAssertGreaterThan(yes.frame.height, 60, "the scrolling question presses it flat")
        let question = app.descendants(matching: .any)["question.pay.summary"].firstMatch
        XCTAssertGreaterThanOrEqual(question.frame.minY, app.navigationBars.firstMatch.frame.maxY, "the card begins under the title")
        XCTAssertLessThanOrEqual(app.descendants(matching: .any)["agentScreen.keyBar"].firstMatch.frame.maxY, app.frame.maxY, "the keys are on the screen")

        // The long answer scrolls between the question and these two, to its last line.
        let second = app.buttons["question.pay.option.2"], rest = yes.frame
        try XCTSkipIf(second.frame.maxY <= rest.minY, "a screen on which all of it is in view")
        for _ in 0 ..< 4 where second.frame.maxY > rest.minY {
            let start = question.frame.midY > 200 ? question.frame.midY : rest.minY - 60
            let finger = app.coordinate(withNormalizedOffset: .zero).withOffset(CGVector(dx: rest.minX + 60, dy: start))
            finger.press(forDuration: 0.05, thenDragTo: finger.withOffset(CGVector(dx: 0, dy: -150)))
        }
        XCTAssertLessThanOrEqual(second.frame.maxY, rest.minY, "the end of the long answer comes into view")
        XCTAssertEqual(yes.frame, rest, "Yes stands still")
        XCTAssertEqual(work.answerBodies().count, 0, "a scroll answers nothing")
        second.coordinate(withNormalizedOffset: CGVector(dx: 0.3, dy: 0.9)).tap()
        XCTAssertTrue(app.descendants(matching: .any)["approval.answered"].waitForExistence(timeout: 10))
        XCTAssertEqual(work.answerBodies().count, 1)
        XCTAssertTrue(app.descendants(matching: .any)["approval.answered"].label.contains("ask again"), app.descendants(matching: .any)["approval.answered"].label)
    }

    /// Regression: the answers under the whole change did not say where they were given, so no next
    /// agent was named; or the whole change stayed open over the line.
    // ui-only: a cover that closes over the page on which the line has to stand.
    func testAnAnswerUnderTheWholeChangeClosesItAndNamesTheNext() throws {
        let file = #"{"path":"src/webhook.ts","status":"modified","state":"shown","masked":false,"added":1,"deleted":0"#
        let pay = StubDaemon.blocked(alias: "pay", space: "shop", pane: "w1:p1", question: "Make this edit?")
        let edit = #","edit":{"state":"shown","hash":"h1","added":1,"deleted":0,"files":[\#(file)}],"head_lines":0,"whole":false,"source":"transcript"}}"#
        let asks = String(pay.question.dropLast()) + edit
        let shop = StubDaemon.blocked(alias: "shop", space: "shop", pane: "w1:p2", question: "Run the tests?", created: "2026-10-23T09:02:00Z")
        let work = try StubDaemon(.computer(name: "Work Mac", agents: "[\(pay.agent),\(shop.agent)]", questions: "[\(asks),\(shop.question)]"))
        work.helloFeatures = ["pending-edit"]
        work.screens = ["w1:p1": "pay waits\n", "w1:p2": "shop waits\n"]
        work.routeHandler = { method, path, _ in
            guard method == "GET", path.hasPrefix("/api/pending/"), path.hasSuffix("/edit") else { return nil }
            return (200, #"{"hash":"h1","files":[\#(file),"diff":"@@ -1 +1,2 @@\n const a = 1\n+const b = 2\n"}]}"#)
        }
        work.answerHandler = { [weak work] _ in
            work?.questionsState = "[\(shop.question)]"
            return (200, #"{"ok":true,"spoken":"Answered."}"#)
        }
        let host = try work.start()
        defer { work.stop() }

        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogComputers", "Work Mac=\(host)"]
        app.launch()
        showAgentsPane(app)
        openAgentWindow(app, alias: "pay")
        tapWhenTappable(app.buttons.matching(NSPredicate(format: "identifier ENDSWITH '.edit.all'")).firstMatch, "See all")
        let yes = app.buttons["edit.option.1"]
        XCTAssertTrue(yes.waitForExistence(timeout: 10), "the whole change")
        tapSettled(yes, "Yes under the whole change", times: 1)
        XCTAssertTrue(yes.waitForNonExistence(timeout: 10), "it closes")
        let line = app.buttons["nextLine.open"]
        XCTAssertTrue(line.waitForExistence(timeout: 10), "the line after the answer")
        XCTAssertEqual(line.label, "Next: shop")
        XCTAssertEqual(work.answerBodies().count, 1)
    }

    /// The daemon says the question is gone: it was not this answer, so no next agent is named.
    // ui-only: the tap's way from a real card to what stands in its place on the page.
    func testNoLineAfterAnAnswerThatWasNotTaken() throws {
        let pay = StubDaemon.blocked(alias: "pay", space: "shop", pane: "w1:p1", question: "Make this edit?")
        let shop = StubDaemon.blocked(alias: "shop", space: "shop", pane: "w1:p2", question: "Run the tests?", created: "2026-10-23T09:02:00Z")
        let work = try StubDaemon(.computer(name: "Work Mac", agents: "[\(pay.agent),\(shop.agent)]", questions: "[\(pay.question),\(shop.question)]"))
        work.screens = ["w1:p1": "pay waits\n"]
        work.answerHandler = { _ in (409, #"{"error":"gone"}"#) }
        let host = try work.start()
        defer { work.stop() }

        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogComputers", "Work Mac=\(host)"]
        app.launch()
        showAgentsPane(app)
        openAgentWindow(app, alias: "pay")
        tapSettled(app.buttons["question.pay.option.1"], "Yes", times: 1)
        XCTAssertTrue(app.descendants(matching: .any)["question.pay.gone"].waitForExistence(timeout: 10), "the card says it is gone")
        XCTAssertFalse(app.buttons["nextLine.open"].exists)
    }

    /// Taps quickly, several times, once the element takes touches: nothing does in its first half second.
    private func tapSettled(_ element: XCUIElement, _ what: String, times: Int) {
        XCTAssertTrue(element.waitForExistence(timeout: 15), what)
        sleep(1) // sleep-ok: the line looks the same before and after its half second
        element.tap(withNumberOfTaps: times, numberOfTouches: 1)
    }
}
