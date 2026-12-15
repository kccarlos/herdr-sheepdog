import XCTest

/// An agent page's ⋯ ▸ Show screen (phase 2): it runs Settings' own Show
/// screen for the agent's Mac, and once that screen closes, Settings gives
/// way to the agent page by itself. Against a `StubDaemon` (no daemon
/// checkout); `-sheepdogScreenMacFound` marks the loopback computer as a Mac
/// seen with Screen Sharing, which a loopback address never gets from a
/// probe. Loopback also gives Connect no address to try, so it fails at once
/// with no network: nothing reaches a real Mac.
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
        // The debug build fills the sign-in page; nothing real.
        app.launchEnvironment["SHEEPDOG_SCREEN_FLOW_ACCOUNT"] = "studio"
        app.launchEnvironment["SHEEPDOG_SCREEN_FLOW_PASSWORD"] = "not-a-password"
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
        let next = app.buttons["Continue"]
        if next.exists { tapWhenTappable(next, "Continue") }
        tapWhenTappable(app.buttons["screen.connect"], "Connect")

        // The failure page (a cover on iPhone, its own window on iPad), then
        // its Done: no tap on Settings' Done, the agent page is in front again.
        tapWhenTappable(app.buttons["screen.page.done"], "the failure page's Done", timeout: 30)
        let menu = app.buttons["agentScreen.menu"]
        let settingsGone = NSPredicate { _, _ in !app.buttons["settings.done"].exists && menu.exists && menu.isHittable }
        XCTAssertEqual(XCTWaiter().wait(for: [expectation(for: settingsGone, evaluatedWith: nil)], timeout: 15), .completed,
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
        // iPadOS can restore a screen window from an earlier run: close it and start again.
        let leftover = app.buttons["screen.window.close"]
        if isPad, leftover.waitForExistence(timeout: 5) {
            leftover.tap()
            app.terminate()
            app.launch()
        }
        // The device keeps no pairing: a relaunch with a reset unpairs, pass or fail.
        addTeardownBlock {
            let reset = XCUIApplication()
            reset.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations"]
            reset.launch()
            reset.terminate()
            if isPad { XCUIDevice.shared.orientation = .portrait }
        }
        let springboard = XCUIApplication(bundleIdentifier: "com.apple.springboard")
        func allowSystemAlerts() {
            if springboard.alerts.firstMatch.exists, springboard.alerts.firstMatch.label.contains("Sheepdog"), springboard.buttons["Allow"].exists {
                springboard.buttons["Allow"].tap()
            }
            if app.buttons["Not now"].exists { app.buttons["Not now"].tap() }
        }

        // Real pairing: the link as another app opens it, then Pair.
        XCTAssertTrue(app.buttons["settings.scan"].waitForExistence(timeout: 15), "first run opens Settings")
        // On a device app.open(_:) loses the launched process; the system opens the link as another app would.
        XCUIDevice.shared.system.open(link)
        if springboard.buttons["Open"].waitForExistence(timeout: 5) { springboard.buttons["Open"].tap() }
        tapWhenTappable(app.buttons["pairing.primary"], "Pair", timeout: 15)
        // System prompts can cover the page: answer them while waiting for each state.
        func wait(_ state: @escaping () -> Bool, _ what: String, timeout: TimeInterval = 30) {
            let reached = NSPredicate { _, _ in allowSystemAlerts(); return state() }
            XCTAssertEqual(XCTWaiter().wait(for: [expectation(for: reached, evaluatedWith: nil)], timeout: timeout), .completed, what)
        }
        let paired = app.descendants(matching: .any)["pairing.paired"]
        wait({ paired.exists }, "paired")
        app.buttons["pairing.primary"].tap()
        let voiceMenu = app.buttons["voice.menu"]
        wait({ voiceMenu.exists && voiceMenu.isHittable }, "the main page, with no prompt over it")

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
            let show = app.descendants(matching: .any)["sidebar.show"].firstMatch
            if show.waitForExistence(timeout: 3) { show.tap() }
            tapWhenTappable(app.descendants(matching: .any)["sidebar.agent.auth"].firstMatch, "the agent in the sidebar", timeout: 20)
        } else {
            showAgentsPane(app)
            openAgentWindow(app, alias: "auth")
        }
        XCTAssertTrue(app.descendants(matching: .any)["agentScreen.terminal"].waitForExistence(timeout: 30))
        attach("the agent page")
        let menu = app.buttons["agentScreen.menu"]
        let next = app.buttons["Continue"]
        let connect = app.buttons["screen.connect"]
        let page = app.buttons.matching(NSPredicate(format: "label == 'Continue' OR identifier == 'screen.connect'")).firstMatch
        tapMenuItem(app, menu: "agentScreen.menu", item: "agentScreen.menu.showScreen", until: page)
        attach("Show screen opened Settings' screen page")
        if next.exists { tapWhenTappable(next, "Continue") }
        XCTAssertTrue(connect.waitForExistence(timeout: 10))
        // Remember is dimmed, with this note, only on a device with no passcode.
        let noPasscode = app.descendants(matching: .any).matching(NSPredicate(format: "label BEGINSWITH 'Set a passcode'")).firstMatch.exists
        attachText("passcode", noPasscode ? "no passcode: Remember is off, nothing is saved" : "passcode set: Remember is on, the password is saved")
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
                tapMenuItem(app, menu: "agentScreen.menu", item: "agentScreen.menu.showScreen", until: badge.exists ? badge : handle)
                XCTAssertFalse(connect.waitForExistence(timeout: 3), "no sign-in for a Mac already on screen")
                attach("Show screen again: the open window")
            } else {
                attachText("second tap", "not tried: the agent pane is not in view next to the screen window (Full Screen Apps)")
            }
        }
        // The toolbar hides itself after a few seconds: show it and tap its Done
        // at once, again if it hid first, until the screen closes.
        let done = app.buttons["screen.done"]
        let closed = NSPredicate { _, _ in !badge.exists && !handle.exists }
        for _ in 0..<3 where badge.exists || handle.exists {
            if !done.exists, handle.exists { handle.tap() }
            guard done.waitForExistence(timeout: 2) else { continue }
            let frame = done.frame
            app.coordinate(withNormalizedOffset: .zero).withOffset(CGVector(dx: frame.midX, dy: frame.midY)).tap()
            _ = XCTWaiter().wait(for: [expectation(for: closed, evaluatedWith: nil)], timeout: 5)
        }
        let back = NSPredicate { _, _ in !badge.exists && !app.buttons["settings.done"].exists && menu.exists && menu.isTappable }
        let landed = XCTWaiter().wait(for: [expectation(for: back, evaluatedWith: nil)], timeout: 20)
        attach("after Done")
        XCTAssertEqual(landed, .completed, "back on the agent page")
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
