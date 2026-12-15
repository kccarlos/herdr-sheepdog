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

    /// Opt-in, on a device (not in CI): the same against a really paired
    /// daemon with one agent, and the Mac's own Screen Sharing. Needs
    /// TEST_RUNNER_SHEEPDOG_CONTEXT_PAIR_LINK (a fresh sheepdog://pair#… link)
    /// and TEST_RUNNER_SHEEPDOG_SCREEN_FLOW_ACCOUNT and _PASSWORD, which the
    /// debug build puts in the sign-in page, so XCTest never types them.
    func testShowScreenFromTheAgentMenuOnARealMac() throws {
        let environment = ProcessInfo.processInfo.environment
        guard let link = environment["SHEEPDOG_CONTEXT_PAIR_LINK"].flatMap(URL.init(string:)),
              let account = environment["SHEEPDOG_SCREEN_FLOW_ACCOUNT"], !account.isEmpty,
              let password = environment["SHEEPDOG_SCREEN_FLOW_PASSWORD"], !password.isEmpty else {
            throw XCTSkip("Set TEST_RUNNER_SHEEPDOG_CONTEXT_PAIR_LINK, _SCREEN_FLOW_ACCOUNT and _PASSWORD to run against a real Mac.")
        }
        continueAfterFailure = false
        let isPad = UIDevice.current.userInterfaceIdiom == .pad
        if isPad { XCUIDevice.shared.orientation = .landscapeLeft }
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations"]
        app.launchEnvironment["SHEEPDOG_SCREEN_FLOW_ACCOUNT"] = account
        app.launchEnvironment["SHEEPDOG_SCREEN_FLOW_PASSWORD"] = password
        app.launch()
        let springboard = XCUIApplication(bundleIdentifier: "com.apple.springboard")
        func allowSystemAlerts() {
            if springboard.alerts.firstMatch.exists, springboard.alerts.firstMatch.label.contains("Sheepdog"), springboard.buttons["Allow"].exists {
                springboard.buttons["Allow"].tap()
            }
            if app.buttons["Not now"].exists { app.buttons["Not now"].tap() }
        }

        // Real pairing: the link as another app opens it, then Pair.
        XCTAssertTrue(app.buttons["settings.scan"].waitForExistence(timeout: 15), "first run opens Settings")
        app.open(link)
        if springboard.buttons["Open"].waitForExistence(timeout: 5) { springboard.buttons["Open"].tap() }
        tapWhenTappable(app.buttons["pairing.primary"], "Pair", timeout: 15)
        XCTAssertTrue(app.descendants(matching: .any)["pairing.paired"].waitForExistence(timeout: 30), "paired")
        app.buttons["pairing.primary"].tap()
        for _ in 0..<4 { allowSystemAlerts(); sleep(1) }

        // The Settings root finds the Mac's Screen Sharing (one computer). The
        // first probe can race the Local Network prompt: once more after its
        // one-minute throttle, the only timed step.
        let row = app.buttons["computer.showScreen"]
        tapMenuItem(app, menu: "voice.menu", item: "voice.manageComputers", until: app.buttons["settings.done"].firstMatch)
        if !row.waitForExistence(timeout: 20) {
            allowSystemAlerts()
            tapWhenTappable(app.buttons["settings.done"].firstMatch, "Done")
            sleep(61)
            tapMenuItem(app, menu: "voice.menu", item: "voice.manageComputers", until: app.buttons["settings.done"].firstMatch)
        }
        XCTAssertTrue(row.waitForExistence(timeout: 30), "the probe found the Mac's Screen Sharing")
        tapWhenTappable(app.buttons["settings.done"].firstMatch, "Done")

        if isPad {
            tapWhenTappable(app.descendants(matching: .any)["sidebar.agent.auth"].firstMatch, "the agent in the sidebar", timeout: 20)
        } else {
            showAgentsPane(app)
            openAgentWindow(app, alias: "auth")
        }
        XCTAssertTrue(app.descendants(matching: .any)["agentScreen.terminal"].waitForExistence(timeout: 30))
        attach("the agent page")
        let menu = app.buttons["agentScreen.menu"]
        menu.tap()
        XCTAssertTrue(app.buttons["agentScreen.menu.showScreen"].waitForExistence(timeout: 10))
        attach("the agent menu with Show screen")
        app.buttons["agentScreen.menu.showScreen"].tap()
        attach("right after Show screen")

        let next = app.buttons["Continue"]
        let connect = app.buttons["screen.connect"]
        XCTAssertTrue(connect.waitForExistence(timeout: 10) || next.exists, "the first-time or sign-in page")
        if next.exists { tapWhenTappable(next, "Continue") }
        XCTAssertTrue(connect.waitForExistence(timeout: 10))
        tapWhenTappable(connect, "Connect")
        if springboard.buttons["Allow"].waitForExistence(timeout: 3) { springboard.buttons["Allow"].tap() }
        let badge = app.buttons["screen.badge"]
        let handle = app.buttons["screen.handle"]
        let connected = NSPredicate { _, _ in badge.exists || handle.exists }
        XCTAssertEqual(XCTWaiter().wait(for: [expectation(for: connected, evaluatedWith: nil)], timeout: 90), .completed)
        if !badge.exists { handle.tap() }
        XCTAssertTrue(badge.waitForExistence(timeout: 5))
        XCTAssertTrue((badge.value as? String ?? "").hasPrefix("High Performance"), badge.debugDescription)
        attach("the Mac's screen")

        if isPad {
            // The iPad's Multitasking mode decides what is in front now.
            let agentShows = menu.exists && menu.isTappable
            attachText("ipad windows", "\(app.windows.count) windows, agent pane in view: \(agentShows), Settings open: \(app.buttons["settings.done"].exists)")
            if agentShows {
                // The window for this Mac is open: it comes forward, no sign-in.
                menu.tap()
                tapWhenTappable(app.buttons["agentScreen.menu.showScreen"], "Show screen again")
                XCTAssertTrue(badge.waitForExistence(timeout: 10) || handle.exists)
                XCTAssertFalse(connect.waitForExistence(timeout: 3), "no sign-in for a Mac already on screen")
                attach("Show screen again: the open window")
            }
        }
        if !app.buttons["screen.done"].exists { handle.tap() }
        tapWhenTappable(app.buttons["screen.done"], "Done")
        let back = NSPredicate { _, _ in !badge.exists && !app.buttons["settings.done"].exists && menu.exists && menu.isTappable }
        XCTAssertEqual(XCTWaiter().wait(for: [expectation(for: back, evaluatedWith: nil)], timeout: 20), .completed,
                       "back on the agent page")
        attach("back on the agent")
        if isPad { XCUIDevice.shared.orientation = .portrait }
    }

    private func attach(_ name: String) {
        let shot = XCTAttachment(screenshot: XCUIScreen.main.screenshot())
        shot.name = name
        shot.lifetime = .keepAlways
        add(shot)
    }

    private func attachText(_ name: String, _ text: String) {
        let note = XCTAttachment(string: text)
        note.name = name
        note.lifetime = .keepAlways
        add(note)
    }
}
