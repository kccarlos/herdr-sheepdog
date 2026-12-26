import XCTest

/// "Sheepdog read this wrong": the report opens over whatever shows the button.
final class MisreadUITests: UITestCase {
    private static let report = "- Sheepdog: 1.2.3 (darwin/arm64)\n- Read as: a screen that Sheepdog cannot read\n\n[REDACTED] press any key"

    override func setUpWithError() throws { continueAfterFailure = false }

    private func launch(_ stub: StubDaemon, _ extra: [String] = []) throws -> XCUIApplication {
        stub.misreads = ["w1:p1": Self.report, "w1:p2": Self.report]
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogComputers", "Work Mac=\(try stub.start())"] + extra
        app.launch()
        return app
    }

    // ui-only: the notice on a real card, and the sheet with its Copy button.
    func testAnAgentAtAnUnreadScreenOffersTheReport() throws {
        let stub = try StubDaemon(.computer(name: "Work Mac", agents: #"[{"pane_id":"w1:p1","alias":"agy","kind":"agy","state":"done","last_block":{"question":"","answered":true,"unread":true}}]"#, questions: "[]"))
        defer { stub.stop() }
        let app = try launch(stub)
        showAgentsPane(app)
        XCTAssertTrue(app.staticTexts["flock.agent.agy.unreadScreen"].waitForExistence(timeout: 15))
        tapWhenTappable(app.buttons["flock.agent.agy.misread"].firstMatch, "Sheepdog read this wrong")
        let text = app.staticTexts["misread.text"]
        XCTAssertTrue(text.waitForExistence(timeout: 10))
        XCTAssertEqual(text.label, Self.report)
        XCTAssertTrue(app.staticTexts["misread.check"].exists, "nothing says to read it first")
        let copy = app.buttons["misread.copy"].firstMatch
        tapWhenTappable(copy, "Copy")
        expectation(for: NSPredicate(format: "label == 'Copied'"), evaluatedWith: copy)
        waitForExpectations(timeout: 5)
    }

    // ui-only: at the largest text the question is in a sheet of its own, and only one sheet is up at a time.
    func testTheReportOpensFromTheQuestionsSheet() throws {
        let asks = StubDaemon.blocked(alias: "api", space: "webapp", pane: "w1:p2", question: "Run it?")
        let stub = try StubDaemon(.computer(name: "Work Mac", agents: "[\(asks.agent)]", questions: "[\(asks.question)]"))
        defer { stub.stop() }
        let app = try launch(stub, ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"])
        tapWhenTappable(app.buttons["questions.answer"].firstMatch, "Answer", timeout: 20)
        let button = app.buttons.matching(NSPredicate(format: "identifier ENDSWITH '.misread'")).firstMatch
        tapWhenTappable(scrollToVisible(app, button), "Sheepdog read this wrong")
        XCTAssertTrue(app.staticTexts["misread.check"].waitForExistence(timeout: 10))
        tapWhenTappable(app.buttons["misread.close"].firstMatch, "Done")
        XCTAssertTrue(app.staticTexts["misread.check"].waitForNonExistence(timeout: 10))
        XCTAssertTrue(app.buttons["questions.answer"].waitForExistence(timeout: 10), "the question went away")
    }
}
