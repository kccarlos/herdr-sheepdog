import XCTest

/// The iPad's menus under a re-render storm (`RenderChurnUITests` has the
/// iPhone's and the helpers): the sidebar's `+` and `⋯`, the capsule's and
/// the floating capsule's voice menu in portrait, a pane's split and ⋯ menus. Skipped on
/// iPhone; ios.yml runs these on an iPad simulator. They check what the user
/// sees (the menu stays open, its item unchanged), not body
/// counts: see `assertMenuStaysOpen`'s `countsDraws`.
final class IPadRenderChurnUITests: UITestCase {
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
                               "-sheepdogOpenDemo", "-sheepdogRenderChurn", "-sheepdogCountRenders"]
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
        // Closing taps where nothing opens (the tap also reaches the view
        // under the menu): the sidebar's title for a menu in the detail, the
        // sidebar's empty end for one in its header. The left edge halfway
        // down, the usual spot, is a sidebar row: on a 13-inch iPad the
        // demo's "Pair your computer", which leaves the demo.
        let sidebarTitle = element(app, "toolbar.new").coordinate(withNormalizedOffset: CGVector(dx: -3, dy: 0.5))
        let sidebarEnd = app.coordinate(withNormalizedOffset: CGVector(dx: 0.03, dy: 0.92))
        // With no menu open nothing is refreshed: the count is of open menus only.
        let idle = RenderCounts(app)
        sleep(2) // sleep-ok: the churn window measured; nothing is waited for
        let idleAfter = RenderCounts(app)
        XCTAssertEqual(idleAfter["menu.refresh.hook"], 1, "MenuRefreshProbe installed its hook (\(idleAfter.text))")
        XCTAssertGreaterThan(idleAfter["churn"] - idle["churn"], 5, "the churn runs (\(idleAfter.text))")
        XCTAssertEqual(idleAfter["menu.refresh"] - idle["menu.refresh"], 0, "no menu open, none refreshed (\(idleAfter.text))")
        assertMenu(app, menu: app.buttons.matching(identifier: "voice.menu"), item: app.buttons["voice.manageComputers"], probe: "voice", closeAt: sidebarTitle,
                   countsRefreshes: true)
        assertMenu(app, menu: app.buttons.matching(identifier: "toolbar.new"), item: app.buttons["new.agent"], probe: "new", closeAt: sidebarEnd, countsRefreshes: true)
        assertMenu(app, menu: app.buttons.matching(identifier: "toolbar.more"), item: app.buttons["toolbar.settings"], probe: "more", closeAt: sidebarEnd, countsRefreshes: true)

        // An agent in the detail: its split and ⋯ menus.
        tapWhenTappable(element(app, "sidebar.agent.claude-auth"), "claude-auth in the sidebar")
        XCTAssertTrue(element(app, "agentScreen.terminal").waitForExistence(timeout: 10))
        assertMenu(app, menu: app.buttons.matching(identifier: "pane.split"), item: app.collectionViews.buttons["claude-migration"].firstMatch, probe: "split", closeAt: sidebarTitle, countsRefreshes: true)
        assertMenu(app, menu: app.buttons.matching(identifier: "agentScreen.menu"), item: app.buttons["agentScreen.menu.copy"], probe: "agent", closeAt: sidebarTitle,
                   countsRefreshes: true)
        // Still a SwiftUI Menu, refreshed while open: proof the probe sees
        // refreshes, so the 0 checks above cannot pass on a probe that counts
        // nothing.
        assertMenu(app, menu: app.buttons.matching(identifier: "agentScreen.attach"), item: app.buttons["Photo"], probe: "attach", closeAt: sidebarTitle,
                   countsRefreshes: true, expectsRefreshes: true)
    }

    /// `assertMenuStaysOpen`, and the close tap did not leave the demo.
    private func assertMenu(_ app: XCUIApplication, menu: XCUIElementQuery, item: XCUIElement, probe: String, closeAt: XCUICoordinate,
                            countsRefreshes: Bool = false, expectsRefreshes: Bool = false, line: UInt = #line) {
        assertMenuStaysOpen(app, menu: menu, item: item, probe: probe, countsDraws: false, countsRefreshes: countsRefreshes,
                            expectsRefreshes: expectsRefreshes, closeAt: closeAt, line: line)
        XCTAssertTrue(element(app, "demo.header").exists, "\(probe): closing the menu left the demo", line: line)
    }

    /// Portrait, sidebar hidden: the floating capsule's voice menu.
    func testPortraitCapsuleMenuStaysOpenWhileTheSessionRerenders() throws {
        XCUIDevice.shared.orientation = .portrait
        let app = launchDemo()
        let menu = app.buttons.matching(identifier: "voice.menu")
        XCTAssertTrue(menu.firstMatch.waitForExistence(timeout: 10), "the capsule")
        assertMenuStaysOpen(app, menu: menu, item: app.buttons["voice.manageComputers"], probe: "voice", countsDraws: false, countsRefreshes: true)
    }
}
