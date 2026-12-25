import XCTest

/// On herdr-core the app keeps an agent's earlier output itself: a finger
/// reaches it, and Latest returns. The rest is in `TerminalHistoryTests`;
/// this is the one place where a real drag moves the terminal.
final class TerminalHistoryUITests: UITestCase {
    // ui-only: gesture. A unit test cannot put a finger on the terminal's pan recognizer.
    func testADragShowsEarlierOutputAndLatestReturns() throws {
        let pane = "p-history"
        let stub = try StubDaemon(.computer(
            name: "Work Mac",
            agents: #"[{"pane_id":"\#(pane)","alias":"claude-notes","kind":"claude","state":"working","workspace_label":"notes"}]"#,
            questions: "[]"
        ))
        stub.herdrBackend = "hc"
        stub.enableTerm = true
        stub.helloFeatures = ["term"]
        stub.screens[pane] = (1 ... 300).map { "output line \($0)." }.joined(separator: "\n")
        let host = try stub.start()
        defer { stub.stop() }

        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogComputers", "Work Mac=\(host)"]
        app.launch()
        showAgentsPane(app)
        openAgentWindow(app, alias: "claude-notes")

        let any = app.descendants(matching: .any), id = "agentScreen.terminal"
        waitForText(any, id, "value CONTAINS %@", "output line 300.", timeout: 15)
        let latest = app.buttons["agentScreen.latest"]
        XCTAssertFalse(latest.exists)

        any[id].swipeDown()
        any[id].swipeDown()
        waitForText(any, id, "NOT (value CONTAINS %@)", "output line 300.", timeout: 10)
        let shot = XCTAttachment(screenshot: app.screenshot())
        shot.name = "terminal-earlier-output"
        shot.lifetime = .keepAlways
        add(shot)

        tapWhenTappable(latest, "Latest")
        waitForText(any, id, "value CONTAINS %@", "output line 300.", timeout: 10)
        XCTAssertTrue(latest.waitForNonExistence(timeout: 5))
    }
}
