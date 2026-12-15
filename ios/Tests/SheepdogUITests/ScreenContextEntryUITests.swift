import XCTest

/// An agent page's ⋯ ▸ Show screen (phase 2): it runs Settings' own Show
/// screen for the agent's Mac, and closing Settings lands on the agent page.
/// Against a `StubDaemon` (no daemon checkout); `-sheepdogScreenMacFound`
/// marks the loopback computer as a Mac seen with Screen Sharing, which a
/// loopback address never gets from a probe.
final class ScreenContextEntryUITests: XCTestCase {
    func testShowScreenFromTheAgentMenuReturnsToTheAgent() throws {
        continueAfterFailure = false
        let stub = try StubDaemon(.computer(
            name: "Work Mac",
            agents: #"[{"pane_id":"w1:p1","alias":"auth","kind":"codex","state":"working","workspace_label":"webapp"}]"#,
            questions: "[]"
        ))
        stub.screens["w1:p1"] = "AUTH_TERMINAL\n• Waiting for the browser sign-in\n"
        let host = try stub.start()
        defer { stub.stop() }

        let isPad = UIDevice.current.userInterfaceIdiom == .pad
        // iPad: the agent pane beside the sidebar, which landscape shows.
        if isPad { XCUIDevice.shared.orientation = .landscapeLeft }
        defer { if isPad { XCUIDevice.shared.orientation = .portrait } }
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogScreenMacFound", "-sheepdogComputers", "Work Mac=\(host)"]
        app.launch()
        if isPad {
            tapWhenTappable(app.descendants(matching: .any)["sidebar.agent.auth"].firstMatch, "the agent in the sidebar", timeout: 20)
            XCTAssertTrue(app.descendants(matching: .any)["agentScreen.terminal"].waitForExistence(timeout: 30))
        } else {
            showAgentsPane(app)
            openAgentWindow(app, alias: "auth")
        }

        // A reset may keep the first-time mark: either page is right. The
        // fixture is on loopback, so the first-time page names no host.
        let page = app.buttons.matching(NSPredicate(format: "label == 'Continue' OR identifier == 'screen.connect'")).firstMatch
        tapMenuItem(app, menu: "agentScreen.menu", item: "agentScreen.menu.showScreen", until: page)
        XCTAssertTrue(page.exists, "Show screen opened the first-time or sign-in page")

        // Back to Settings' top, then Done: the agent page is in front again.
        let bar = app.navigationBars.matching(NSPredicate(format: "identifier IN {'Show screen', 'Sign in'}")).firstMatch
        tapWhenTappable(bar.buttons.element(boundBy: 0), "Back")
        tapWhenTappable(app.buttons["settings.done"].firstMatch, "Done")
        let menu = app.buttons["agentScreen.menu"]
        XCTAssertTrue(menu.waitForExistence(timeout: 10))
        let settingsGone = NSPredicate { _, _ in !app.buttons["settings.done"].exists && menu.isHittable }
        XCTAssertEqual(XCTWaiter().wait(for: [expectation(for: settingsGone, evaluatedWith: nil)], timeout: 10), .completed,
                       "Settings gave way to the agent page")
    }
}
