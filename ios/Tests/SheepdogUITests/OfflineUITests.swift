import XCTest

/// Write and read while the computer cannot be reached. Offline demo, no daemon: the test takes the demo's
/// computer away and brings it back (`DemoConnection`).
final class OfflineUITests: UITestCase {
    private func post(_ name: String) {
        CFNotificationCenterPostNotification(CFNotificationCenterGetDarwinNotifyCenter(), CFNotificationName(name as CFString), nil, nil, true)
    }

    private func launch() -> XCUIApplication {
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogOpenDemo", "-sheepdogAgentChat", "-sheepdogDemoSilent",
                               "-sheepdogShortQuietPeriod", "-sheepdogDemoConnection"]
        app.launch()
        showAgentsPane(app)
        openAgentWindow(app, alias: "claude-auth", until: app.collectionViews["agentChat.list"])
        return app
    }

    private func send(_ words: String, _ app: XCUIApplication) {
        typeWhenFocused(app.textFields["agentScreen.field"], words)
        tapWhenTappable(app.buttons["agentScreen.send"], "Send")
    }

    private func waiting(_ app: XCUIApplication) -> XCUIElementQuery { app.descendants(matching: .any).matching(identifier: "agentChat.waiting") }

    // ui-only: the real field, list and link together. Catches a field that goes off with the connection,
    // and messages that are lost, doubled or out of order when it comes back.
    func testTwoMessagesWrittenOfflineArriveOnceAndInOrder() throws {
        let app = launch()
        post("sheepdog.demo.connection.lost")
        XCTAssertTrue(app.descendants(matching: .any)["offlineLine"].waitForExistence(timeout: 30), "the line that says so")
        send("Also log every try", app)
        send("And run the tests", app)
        XCTAssertTrue(waiting(app).element(boundBy: 1).waitForExistence(timeout: 10))
        XCTAssertTrue(waiting(app).element(boundBy: 1).label.contains("2 messages go when"), waiting(app).element(boundBy: 1).label)
        post("sheepdog.demo.connection.back")
        tapWhenTappable(app.buttons["offlineLine.Try now"], "Try now")
        XCTAssertTrue(waiting(app).firstMatch.waitForNonExistence(timeout: 30), "both went")
        // The demo's chat is the record of what it got.
        let words = app.descendants(matching: .any).matching(identifier: "agentChat.user")
        let both = NSPredicate(format: "label == 'You: Also log every try' OR label == 'You: And run the tests'")
        let arrived = words.matching(both)
        XCTAssertTrue(arrived.element(boundBy: 1).waitForExistence(timeout: 15), "both are in the record")
        XCTAssertEqual(arrived.count, 2)
        XCTAssertLessThan(arrived.matching(NSPredicate(format: "label ENDSWITH 'try'")).firstMatch.frame.minY,
                          arrived.matching(NSPredicate(format: "label ENDSWITH 'tests'")).firstMatch.frame.minY)
    }

    // ui-only: where the buttons really stand, and that Edit puts aside what was in the field.
    func testEditAndDeleteOfAWaitingMessage() throws {
        let app = launch()
        post("sheepdog.demo.connection.lost")
        XCTAssertTrue(app.descendants(matching: .any)["offlineLine"].waitForExistence(timeout: 30))
        send("Also log every try", app)
        XCTAssertTrue(waiting(app).firstMatch.waitForExistence(timeout: 10))
        let field = app.textFields["agentScreen.field"]
        typeWhenFocused(field, "Later")
        let delete = app.buttons["agentChat.waiting.delete"]
        let edge = delete.frame.maxX
        sleep(1) // sleep-ok: the buttons take no touch for half a second after they changed
        tapWhenTappable(app.buttons["agentChat.waiting.edit"], "Edit")
        XCTAssertTrue(waitFor(field, value: "Also log every try"), "the message is in the field")
        XCTAssertFalse(delete.exists, "while it is edited it has no buttons")
        typeWhenFocused(field, ", please")
        tapWhenTappable(app.buttons["agentScreen.send"], "Send")
        XCTAssertTrue(waitFor(field, value: "Later"), "what was in the field is back")
        XCTAssertTrue(delete.waitForExistence(timeout: 5))
        XCTAssertEqual(delete.frame.maxX, edge, accuracy: 0.5)
        sleep(1) // sleep-ok: as above
        tapWhenTappable(delete, "Delete")
        XCTAssertTrue(waiting(app).firstMatch.waitForNonExistence(timeout: 5))
    }

    private func waitFor(_ field: XCUIElement, value: String) -> Bool {
        let holds = XCTNSPredicateExpectation(predicate: NSPredicate(format: "value == %@", value), object: field)
        return XCTWaiter().wait(for: [holds], timeout: 10) == .completed
    }
}
