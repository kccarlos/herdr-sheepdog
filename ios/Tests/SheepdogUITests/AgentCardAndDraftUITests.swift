import XCTest

/// From an agent's card: its whole last message, then its window, whose unsent words stay when it closes.
final class AgentCardAndDraftUITests: UITestCase {
    override func setUpWithError() throws { continueAfterFailure = false }

    // ui-only: the button inside a card that folds and the sheet over it, then a real window closed by Back and opened again.
    func testTheWholeMessageOpensAndUnsentWordsStay() throws {
        let agents = #"[{"pane_id":"w1:p1","alias":"api","kind":"claude","state":"done","first_seen":"2026-10-21T09:00:00Z","journal":[{"at":"2026-10-23T09:00:00Z","event":"done","last_assistant":"The first line … the end"}]}]"#
        let stub = try StubDaemon(.computer(name: "Work Mac", agents: agents, questions: "[]"))
        defer { stub.stop() }
        stub.helloFeatures = ["chat"]
        stub.messages = ["w1:p1": "The first line\n\nThe middle the card leaves out\n\nThe end"]
        stub.screens = ["w1:p1": "API_TERMINAL_111\n"]
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogComputers", "Work Mac=\(try stub.start())"]
        app.launch()
        showAgentsPane(app)

        tapWhenTappable(app.buttons["flock.agent.api.toggle"].firstMatch, "the card", timeout: 15)
        let whole = app.buttons["flock.agent.api.message.whole"].firstMatch
        XCTAssertTrue(whole.waitForExistence(timeout: 10), "Read the whole message")
        tapWhenTappable(scrollToVisible(app, whole), "Read the whole message")
        let middle = app.staticTexts["The middle the card leaves out"]
        XCTAssertTrue(middle.waitForExistence(timeout: 10), "the whole message")
        tapWhenTappable(app.buttons["wholeMessage.close"].firstMatch, "Done")
        XCTAssertTrue(middle.waitForNonExistence(timeout: 10))

        let terminal = app.descendants(matching: .any)["agentScreen.terminal"]
        let field = app.textFields["agentScreen.field"]
        let words = "Run the tests again"
        openAgentWindow(app, alias: "api")
        waitForText(app.descendants(matching: .any), "agentScreen.terminal", "value CONTAINS %@", "API_TERMINAL_111", timeout: 15)
        typeWhenFocused(field, words)
        tapWhenTappable(app.navigationBars.buttons.element(boundBy: 0), "Back")
        XCTAssertTrue(terminal.waitForNonExistence(timeout: 10), "the window closed")
        openAgentWindow(app, alias: "api")
        waitForText(app.textFields, "agentScreen.field", "value == %@", words, timeout: 10)
    }
}
