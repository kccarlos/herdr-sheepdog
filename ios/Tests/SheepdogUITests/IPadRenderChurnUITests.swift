import XCTest

/// The iPad's menus under a re-render storm (`RenderChurnUITests` has the
/// iPhone's and the helpers): the sidebar's `+` and `⋯`, the capsule's and
/// the floating capsule's voice menu in portrait, a pane's split and ⋯ menus. Skipped on
/// iPhone; ios.yml runs these on an iPad simulator. They check what the user
/// sees (the menu stays open, its item unchanged), not body
/// counts: see `assertMenuStaysOpen`'s `countsDraws`.
final class IPadRenderChurnUITests: XCTestCase {
    override func setUpWithError() throws {
        continueAfterFailure = false
        guard UIDevice.current.userInterfaceIdiom == .pad else { throw XCTSkip("iPad only") }
        XCUIDevice.shared.orientation = .landscapeLeft
    }

    override func tearDown() {
        XCUIDevice.shared.orientation = .portrait
        super.tearDown()
    }

    private func launchDemo() -> XCUIApplication {
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogDemoSilent", "-sheepdogDemoPaused",
                               "-sheepdogOpenDemo", "-sheepdogRenderChurn"]
        app.launch()
        XCTAssertTrue(app.descendants(matching: .any)["demo.header"].waitForExistence(timeout: 15))
        return app
    }

    private func element(_ app: XCUIApplication, _ id: String) -> XCUIElement {
        app.descendants(matching: .any)[id].firstMatch
    }

    // slow: up to 286 s on a slow CI runner (census 2026-12-15), so a hang fails after 7 min, not the default 3
    func testSidebarAndPaneMenusStayOpenWhileTheSessionRerenders() throws {
        executionTimeAllowance = 420
        let app = launchDemo()
        XCTAssertTrue(element(app, "sidebar.conversation").waitForExistence(timeout: 10))
        assertSidebarMenu(app, menu: app.buttons.matching(identifier: "voice.menu"), item: app.buttons["voice.manageComputers"], probe: "voice")
        assertSidebarMenu(app, menu: app.buttons.matching(identifier: "toolbar.new"), item: app.buttons["new.agent"], probe: "new")
        assertSidebarMenu(app, menu: app.buttons.matching(identifier: "toolbar.more"), item: app.buttons["toolbar.settings"], probe: "more")

        // An agent in the detail: its split and ⋯ menus.
        tapWhenTappable(element(app, "sidebar.agent.claude-auth"), "claude-auth in the sidebar")
        XCTAssertTrue(element(app, "agentScreen.terminal").waitForExistence(timeout: 10))
        assertSidebarMenu(app, menu: app.buttons.matching(identifier: "pane.split"), item: app.collectionViews.buttons["claude-migration"].firstMatch, probe: "split")
        assertSidebarMenu(app, menu: app.buttons.matching(identifier: "agentScreen.menu"), item: app.buttons["agentScreen.menu.copy"], probe: "agent")
    }

    /// Closes each menu on the sidebar's title row, left of `+`, where
    /// nothing opens. The usual spot (the left edge halfway down) is a
    /// sidebar row in landscape: on a 13-inch iPad the demo's "Pair your
    /// computer", which leaves the demo, so every later menu failed.
    private func assertSidebarMenu(_ app: XCUIApplication, menu: XCUIElementQuery, item: XCUIElement, probe: String, line: UInt = #line) {
        let titleRow = element(app, "toolbar.new").coordinate(withNormalizedOffset: CGVector(dx: -0.5, dy: 0.5))
        assertMenuStaysOpen(app, menu: menu, item: item, probe: probe, countsDraws: false, closeAt: titleRow, line: line)
        XCTAssertTrue(element(app, "demo.header").exists, "\(probe): closing the menu left the demo", line: line)
    }

    /// Portrait, sidebar hidden: the floating capsule's voice menu.
    func testPortraitCapsuleMenuStaysOpenWhileTheSessionRerenders() throws {
        XCUIDevice.shared.orientation = .portrait
        let app = launchDemo()
        let menu = app.buttons.matching(identifier: "voice.menu")
        XCTAssertTrue(menu.firstMatch.waitForExistence(timeout: 10), "the capsule")
        assertMenuStaysOpen(app, menu: menu, item: app.buttons["voice.manageComputers"], probe: "voice", countsDraws: false)
    }
}
