import XCTest

/// The iPad layout, in the offline demo (no daemon). Skipped on iPhone;
/// ios.yml runs these on an iPad simulator.
///
/// `TEST_RUNNER_SHEEPDOG_IPAD_SHOTS=<dir>` also saves screenshots there as
/// `ipad-<screen>-<suffix>.png` (`TEST_RUNNER_SHEEPDOG_SHOTS_SUFFIX`, light
/// by default). The appearance and text size are the simulator's.
final class IPadUITests: UITestCase {
    private let environment = ProcessInfo.processInfo.environment
    private var windowedCleanup: (() -> Void)?

    override func setUpWithError() throws {
        continueAfterFailure = false
        guard UIDevice.current.userInterfaceIdiom == .pad else { throw XCTSkip("iPad only") }
        XCUIDevice.shared.orientation = .landscapeLeft
    }

    override func tearDown() {
        windowedCleanup?()
        windowedCleanup = nil
        XCUIDevice.shared.orientation = .portrait
        super.tearDown()
    }

    private func launchDemo(_ extra: [String] = []) -> XCUIApplication {
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogDemoSilent", "-sheepdogOpenDemo"] + extra
        app.launch()
        var header = app.descendants(matching: .any)["demo.header"].waitForExistence(timeout: 15)
        if !header {
            // A cold or overloaded simulator can leave the first process
            // unresponsive (its UI query times out): start it afresh once.
            shot("launch-failed")
            app.terminate()
            app.launch()
            header = app.descendants(matching: .any)["demo.header"].waitForExistence(timeout: 30)
        }
        XCTAssertTrue(header)
        return app
    }

    private func element(_ app: XCUIApplication, _ id: String) -> XCUIElement {
        app.descendants(matching: .any)[id].firstMatch
    }

    private func shot(_ name: String) {
        guard let directory = environment["SHEEPDOG_IPAD_SHOTS"] else { return }
        sleep(2) // sleep-ok: lets the screen settle for the picture; only when pictures are asked for
        let suffix = environment["SHEEPDOG_SHOTS_SUFFIX"] ?? "light"
        // Drawn upright: in landscape the raw capture is sideways.
        let image = XCUIScreen.main.screenshot().image
        let upright = UIGraphicsImageRenderer(size: image.size, format: {
            let format = UIGraphicsImageRendererFormat()
            format.scale = image.scale
            return format
        }()).pngData { _ in image.draw(in: CGRect(origin: .zero, size: image.size)) }
        try? upright.write(to: URL(fileURLWithPath: directory).appendingPathComponent("ipad-\(name)-\(suffix).png"))
    }

    /// A space heading under the voice computer opens Spaces pushed to that
    /// space (D), its row a 44 pt target; Back goes to the list. Catches the
    /// heading staying a plain header or opening the list unpushed.
    func testSidebarSpaceHeadingOpensThatSpace() throws {
        let app = launchDemo()
        let heading = app.buttons["sidebar.space.shop"].firstMatch
        XCTAssertTrue(heading.waitForExistence(timeout: 15), "the heading is a button")
        XCTAssertGreaterThanOrEqual(heading.frame.height, 44)
        tapWhenTappable(heading, "the space heading")
        XCTAssertTrue(app.buttons["space.agent.claude-auth"].waitForExistence(timeout: 15), "the space's page")
        tapWhenTappable(app.navigationBars.buttons["BackButton"], "Back")
        XCTAssertTrue(app.buttons["spaces.row.shop"].waitForExistence(timeout: 10), "Back goes to the Spaces list")
    }

    /// Landscape: the sidebar with Conversation, All agents and the agents
    /// by space; the Conversation in the detail with the capsule floating at
    /// its foot, clear of the sidebar. A sidebar row opens the agent's
    /// window in the detail.
    func testSidebarAndDetail() throws {
        let app = launchDemo()
        XCTAssertTrue(element(app, "sidebar.conversation").waitForExistence(timeout: 10))
        let capsule = element(app, "voice.capsule")
        XCTAssertTrue(capsule.waitForExistence(timeout: 10), "the capsule floats over the detail")
        XCTAssertGreaterThanOrEqual(capsule.frame.minX, element(app, "sidebar.conversation").frame.maxX, "never over the sidebar")
        // The element is the capsule's content inside its 7 pt side padding.
        XCTAssertEqual(capsule.frame.width, 366 - 14, accuracy: 2, "366 pt wide")
        XCTAssertFalse(element(app, "type.field").exists, "the composer is the capsule's keyboard button, not a field of its own")
        let agent = element(app, "sidebar.agent.claude-auth")
        XCTAssertTrue(agent.waitForExistence(timeout: 10))
        shot("conversation")

        agent.tap()
        XCTAssertTrue(element(app, "agentScreen.terminal").waitForExistence(timeout: 10), "the window opens in the detail")
        XCTAssertTrue(element(app, "agentScreen.header").exists)
        // Beside a terminal the capsule waits at the foot of the sidebar, with no keyboard button (the
        // terminal owns the keyboard), and rides above the terminal's keyboard.
        let edge = element(app, "sidebar.conversation").frame.maxX
        XCTAssertTrue(waitForCapsule(app) { $0.maxX <= edge + 12 }, "the capsule docks in the sidebar")
        shot("agent")
        XCTAssertFalse(app.buttons.matching(identifier: "controls.type").allElementsBoundByIndex.contains { $0.isHittable }, "no composer while docked")
        tapWhenTappable(element(app, "agentScreen.key.typing"), "the key bar's keyboard key")
        let keyboard = app.keyboards.firstMatch
        XCTAssertTrue(keyboard.waitForExistence(timeout: 10), "the terminal's keyboard")
        XCTAssertTrue(waitForCapsule(app) { $0.maxX <= edge + 12 && $0.maxY <= keyboard.frame.minY + 1 }, "docked above the keyboard")

        element(app, "sidebar.allAgents").tap()
        XCTAssertTrue(element(app, "flock.agent.claude-auth").waitForExistence(timeout: 10))
        XCTAssertTrue(waitForCapsule(app) { $0.minX >= edge }, "back over the detail")
        shot("all-agents")
    }

    /// A filter that matches no agent shows its empty state, and its Show
    /// all brings every agent back. The demo is paused, so no agent asks
    /// a question and Waiting stays empty however slow the Mac is. Show all
    /// stays where it is when the first-run coach mark goes: it goes by
    /// itself after 9 s, and a button that moves then loses the tap.
    func testAllAgentsEmptyFilterShowsAll() throws {
        let app = launchDemo(["-sheepdogDemoPaused"])
        let all = element(app, "sidebar.allAgents")
        XCTAssertTrue(all.waitForExistence(timeout: 10))
        all.tap()
        XCTAssertTrue(element(app, "flock.agent.codex-payments").waitForExistence(timeout: 10))
        element(app, "allAgents.filter.waiting").tap()
        XCTAssertTrue(element(app, "allAgents.empty").waitForExistence(timeout: 5), "no agent is waiting")
        XCTAssertFalse(element(app, "flock.agent.codex-payments").exists)
        shot("all-agents-waiting-empty")
        let showAll = element(app, "allAgents.showAll")
        XCTAssertTrue(showAll.exists)
        let place = showAll.frame
        XCTAssertTrue(app.buttons["controls.coachMark"].firstMatch.waitForNonExistence(timeout: 15), "the coach mark goes by itself")
        XCTAssertEqual(showAll.frame, place, "Show all stays in place when the coach mark goes")
        showAll.tap()
        XCTAssertTrue(element(app, "flock.agent.codex-payments").waitForExistence(timeout: 5), "Show all lists every agent again")
        XCTAssertTrue(element(app, "flock.agent.claude-auth").exists)
        XCTAssertFalse(element(app, "allAgents.empty").exists)
        XCTAssertTrue(element(app, "allAgents.filter.all").isSelected, "the All filter is on")
    }

    /// Portrait: the sidebar hides, the detail's header carries Show
    /// sidebar and the capsule floats at the window's centre; it moves to
    /// the content's centre when the sidebar slides over.
    // slow: up to 115 s on a slow CI runner (census 2026-12-15), twice that for the variance between runners
    func testPortraitHidesTheSidebar() throws {
        executionTimeAllowance = 240
        XCUIDevice.shared.orientation = .portrait
        let app = launchDemo()
        let capsule = element(app, "voice.capsule")
        XCTAssertTrue(capsule.waitForExistence(timeout: 10), "the capsule floats over the detail")
        XCTAssertTrue(element(app, "sidebar.show").exists)
        XCTAssertEqual(capsule.frame.midX, app.windows.firstMatch.frame.midX, accuracy: 2, "centred with the sidebar hidden")
        shot("portrait-conversation")
        element(app, "sidebar.show").tap()
        let agent = element(app, "sidebar.agent.claude-migration")
        XCTAssertTrue(agent.waitForExistence(timeout: 5))
        let sidebarEdge = element(app, "sidebar.conversation").frame.maxX
        XCTAssertTrue(waitForCapsule(app) { $0.minX >= sidebarEdge }, "the capsule moved clear of the sidebar")
        let title = app.staticTexts.matching(NSPredicate(format: "label == 'Conversation'")).firstMatch
        XCTAssertEqual(title.frame.midX, app.windows.firstMatch.frame.midX, accuracy: 2, "the sidebar lies over the detail, which keeps the window's width")
        shot("portrait-sidebar")
        agent.tap()
        XCTAssertTrue(element(app, "agentScreen.terminal").waitForExistence(timeout: 10))
        shot("portrait-agent")
        // Nothing floats over the terminal's key bar: its keys take the touch.
        let keyboardKey = app.buttons.matching(identifier: "agentScreen.key.typing").firstMatch
        XCTAssertTrue(keyboardKey.waitForExistence(timeout: 10), "the key bar")
        XCTAssertTrue(keyboardKey.isHittable, "a terminal's key bar is never covered")
    }

    /// A relaunch in portrait opens on the detail, although iPadOS kept the last run's split view.
    /// Catches the split view being made before its columns are known, which gets the sidebar put
    /// back over the Conversation. On the app's own screen: the demo opens too late to be restored.
    // ui-only: iPadOS state restoration across a relaunch of a real split view
    func testRelaunchInPortraitKeepsTheSidebarHidden() throws {
        XCUIDevice.shared.orientation = .portrait
        let app = XCUIApplication()
        let configured = ["-sheepdogNoAnimations", "-sheepdogAddress", "127.0.0.1:1"]
        app.launchArguments = ["-sheepdogResetState"] + configured
        app.launch()
        XCTAssertTrue(element(app, "sidebar.show").waitForExistence(timeout: 30))
        // iPadOS saves a window's state when the app leaves the screen.
        XCUIDevice.shared.press(.home)
        // Either background state: whether iPadOS goes on to suspend the app is its own choice.
        wait(for: [expectation(for: NSPredicate { _, _ in [.runningBackground, .runningBackgroundSuspended].contains(app.state) },
                               evaluatedWith: app)], timeout: 30)
        app.terminate()
        app.launchArguments = configured
        app.launch()
        XCTAssertTrue(element(app, "sidebar.show").waitForExistence(timeout: 30), "the sidebar is hidden")
        XCTAssertFalse(element(app, "sidebar.conversation").exists, "nothing lies over the Conversation")
    }

    /// Two agents side by side: the split menu puts one beside the other,
    /// each pane has its own keys and composer and ✕, and a sidebar row
    /// dragged onto the detail replaces the pane that is not focused.
    func testTwoPanesSideBySide() throws {
        // Paused: the demo's agents change state on the clock, and the Split
        // picker lists them by state, so an unpaused picker can reorder under
        // the tap (a CI run lost the claude-migration tap that way).
        let app = launchDemo(["-sheepdogDemoPaused"])
        let auth = element(app, "sidebar.agent.claude-auth")
        tapWhenTappable(auth, "claude-auth in the sidebar")
        tapWhenTappable(element(app, "pane.split"), "Split")
        tapWhenTappable(app.collectionViews.buttons["claude-migration"].firstMatch, "claude-migration in the picker")
        let terminals = app.descendants(matching: .any).matching(identifier: "agentScreen.terminal")
        let two = NSPredicate(format: "count == 2")
        expectation(for: two, evaluatedWith: terminals)
        waitForExpectations(timeout: 10)
        XCTAssertTrue(element(app, "panes.divider").exists)
        XCTAssertEqual(app.descendants(matching: .any).matching(identifier: "pane.close").count, 2)
        shot("split")

        app.descendants(matching: .any).matching(identifier: "pane.close").firstMatch.tap()
        let one = NSPredicate(format: "count == 1")
        expectation(for: one, evaluatedWith: terminals)
        waitForExpectations(timeout: 30)

        XCUIDevice.shared.orientation = .portrait
        // Right after the rotation a tap on Split can be lost while the
        // layout settles: tap again until the picker is up.
        let splitButton = element(app, "pane.split")
        let payments = app.collectionViews.buttons["codex-payments"].firstMatch
        for _ in 0 ..< 3 where !payments.exists {
            tapWhenTappable(splitButton, "Split", timeout: 15)
            _ = payments.waitForExistence(timeout: 5)
        }
        tapWhenTappable(payments, "codex-payments in the picker", timeout: 15)
        expectation(for: two, evaluatedWith: terminals)
        waitForExpectations(timeout: 30)
        shot("split-portrait")
    }

    /// ⋯ ▸ Open in New Window gives the agent a window of its own. The demo
    /// is paused: this test is about the windows, and a second scene whose terminal streams beside the first keeps the main
    /// thread busy enough on a CI Mac for an accessibility snapshot to time
    /// out ("Failed to get matching snapshots"), twice in a row on one run.
    func testOpenInNewWindow() throws {
        let app = launchDemo(["-sheepdogDemoPaused"])
        let auth = element(app, "sidebar.agent.claude-auth")
        tapWhenTappable(auth, "claude-auth in the sidebar")
        XCTAssertTrue(element(app, "agentScreen.menu").waitForExistence(timeout: 10))
        // Each window has its own ⋯ menu: two once the new window is open.
        let menus = app.buttons.matching(identifier: "agentScreen.menu")
        tapMenuItem(app, menu: "agentScreen.menu", item: "agentScreen.menu.newWindow")
        let deadline = Date().addingTimeInterval(15)
        while menus.count < 2, Date() < deadline { usleep(300_000) }
        XCTAssertEqual(menus.count, 2, "the agent has a window of its own")
        shot("new-window")
        // Close it, so the next launch does not restore it.
        tapWhenTappable(element(app, "agentScreen.menu"), "the new window's menu")
        tapWhenTappable(element(app, "agentWindow.closeWindow"), "Close Window")
        XCTAssertTrue(element(app, "sidebar.conversation").waitForExistence(timeout: 10), "back to the main window")
    }

    /// A hardware keyboard: ⌘1…9 jump to the agents in sidebar order (also
    /// from inside a terminal), ⌘⇧M mutes, ⌘N opens New agent.
    func testKeyboardShortcuts() throws {
        let app = launchDemo()
        XCTAssertTrue(element(app, "sidebar.agent.claude-migration").waitForExistence(timeout: 10))
        app.typeKey("2", modifierFlags: .command)
        let header = app.descendants(matching: .any).matching(NSPredicate(format: "identifier == 'agentScreen.header' AND label BEGINSWITH 'claude-migration'")).firstMatch
        XCTAssertTrue(header.waitForExistence(timeout: 10), "⌘2 opens the second agent")
        element(app, "agentScreen.terminal").tap()
        app.typeKey("1", modifierFlags: .command)
        let first = app.descendants(matching: .any).matching(NSPredicate(format: "identifier == 'agentScreen.header' AND label BEGINSWITH 'claude-auth'")).firstMatch
        XCTAssertTrue(first.waitForExistence(timeout: 10), "⌘1 works from the terminal too")

        // The capsule floats over the Conversation, not over a terminal.
        tapWhenTappable(element(app, "sidebar.conversation"), "Conversation in the sidebar")
        // Any status line that says so: the real main view stays under the
        // demo's cover with its own (unmuted) one, and `firstMatch` was
        // sometimes that one. A key press sent while the window was still
        // switching agents was lost now and then, so press again until it
        // reads muted (a toggle: a late first press is undone by the second
        // and redone by the third).
        let muted = NSPredicate(format: "label CONTAINS[c] 'muted' OR label CONTAINS[c] 'mic off'")
        let mutedStatus = app.staticTexts.matching(identifier: "controls.statusLine").matching(muted).firstMatch
        for _ in 0 ..< 3 where !mutedStatus.exists {
            app.typeKey("m", modifierFlags: [.command, .shift])
            _ = mutedStatus.waitForExistence(timeout: 5)
        }
        XCTAssertTrue(mutedStatus.exists, "⌘⇧M mutes")
        app.typeKey("m", modifierFlags: [.command, .shift])

        app.typeKey("n", modifierFlags: .command)
        XCTAssertTrue(app.navigationBars["New agent"].waitForExistence(timeout: 10), "⌘N opens New agent as a form sheet")
        shot("new-agent-sheet")
    }

    // ui-only: the keyboard's shortcut belongs to the pane on the screen, which only a real iPad window has.
    func testCommandFLooksInTheChatOfThePaneThatIsAlone() throws {
        let app = launchDemo(["-sheepdogAgentChat"])
        XCTAssertTrue(element(app, "sidebar.agent.claude-auth").waitForExistence(timeout: 10))
        app.typeKey("1", modifierFlags: .command)
        XCTAssertTrue(app.collectionViews["agentChat.list"].waitForExistence(timeout: 15), "its chat")
        // iOS now and then keeps the first ⌘F of an app for itself (`ChatFindKey`), also after another key: once more then.
        for _ in 0 ..< 2 where !app.textFields["chatFind.field"].exists {
            app.typeKey("f", modifierFlags: .command)
            _ = app.textFields["chatFind.field"].waitForExistence(timeout: 5)
        }
        XCTAssertTrue(app.textFields["chatFind.field"].exists, "⌘F with one pane")
        XCTAssertEqual(app.collectionViews["agentChat.list"].frame.maxX - app.buttons["chatFind.done"].frame.maxX, 20, accuracy: 1, "the iPad's margin")
        app.typeKey(".", modifierFlags: .command) // `AgentChatUITests`: XCTest sends no Esc
        XCTAssertTrue(app.textFields["chatFind.field"].waitForNonExistence(timeout: 10), "⌘. closes it")
    }

    /// Several computers: the sidebar's computer level (in the store's
    /// order, the voice computer marked), and All agents' sections.
    func testSidebarComputerLevel() throws {
        let home = StubDaemon.blocked(alias: "writer", space: "blog", pane: "h1:p1", question: "Publish the post now?")
        let workStub = try StubDaemon(.computer(name: "Work Mac", agents: #"[{"pane_id":"w1:p1","alias":"api","kind":"claude","state":"working","workspace_label":"webapp"}]"#, questions: "[]"))
        let homeStub = try StubDaemon(.computer(name: "Home Mac", agents: "[\(home.agent)]", questions: "[\(home.question)]"))
        let workHost = try workStub.start()
        let homeHost = try homeStub.start()
        defer { workStub.stop(); homeStub.stop() }

        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogComputers", "Work Mac=\(workHost);Home Mac=\(homeHost)"]
        app.launch()
        XCTAssertTrue(element(app, "computerLabel.sidebar.fixture-1").waitForExistence(timeout: 15), "the current computer's row")
        XCTAssertTrue(element(app, "computerLabel.sidebar.fixture-1").label.contains("voice is here"))
        XCTAssertTrue(element(app, "computerLabel.sidebar.fixture-2").waitForExistence(timeout: 15))
        XCTAssertFalse(element(app, "computerLabel.sidebar.fixture-2").label.contains("voice is here"))
        XCTAssertTrue(element(app, "computerLabel.sidebarAgent.writer").waitForExistence(timeout: 15), "Home Mac's waiting agent")
        element(app, "sidebar.allAgents").tap()
        XCTAssertTrue(element(app, "computerLabel.section.fixture-1").waitForExistence(timeout: 10), "All agents: Work Mac's section")
        XCTAssertTrue(element(app, "computerLabel.section.fixture-2").waitForExistence(timeout: 10), "All agents: Home Mac's section")
        XCTAssertLessThan(element(app, "computerLabel.section.fixture-1").frame.minY, element(app, "computerLabel.section.fixture-2").frame.minY, "All agents keeps pairing order")
        shot("several-computers")
        XCTAssertLessThan(element(app, "computerLabel.sidebar.fixture-1").frame.minY, element(app, "computerLabel.sidebar.fixture-2").frame.minY, "the sidebar keeps pairing order")
    }

    /// UI reach pass A, one computer on iPad: the sidebar names it above its
    /// empty message, with Show screen and "Add a computer", and All agents
    /// keeps the header above its empty state. Catches the sidebar's empty
    /// message and All agents' FlockUnavailableView replacing the header.
    func testOneComputerHeaderStaysInTheEmptyStates() throws {
        let stub = try StubDaemon(.daemon(update: nil))
        let host = try stub.start()
        defer { stub.stop() }

        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogScreenMacFound", "-sheepdogComputers", "Work Mac=\(host)"]
        app.launch()
        let header = element(app, "computerLabel.sidebar.fixture-1")
        XCTAssertTrue(header.waitForExistence(timeout: 15), "the sidebar's computer row")
        XCTAssertTrue(header.label.hasPrefix("Work Mac"), header.label)
        XCTAssertTrue(element(app, "sidebar.empty").waitForExistence(timeout: 15), "the empty message under it")
        // The header follows the link (not published) once the daemon answers.
        let answered = XCTNSPredicateExpectation(predicate: NSPredicate(format: "label CONTAINS 'no agents'"), object: header)
        XCTAssertEqual(XCTWaiter().wait(for: [answered], timeout: 10), .completed, header.label)
        XCTAssertLessThan(header.frame.minY, element(app, "sidebar.empty").frame.minY)
        XCTAssertTrue(element(app, "computer.showScreen.sidebar.fixture-1").exists, "Show screen for a saved Mac")
        XCTAssertTrue(element(app, "sidebar.addComputer").exists, "Add a computer")
        tapWhenTappable(element(app, "sidebar.allAgents"), "All agents")
        XCTAssertTrue(element(app, "computerLabel.section.fixture-1").waitForExistence(timeout: 10), "All agents keeps the header")
        XCTAssertTrue(element(app, "flock.empty.refresh").waitForExistence(timeout: 10), "above its empty state")
        shot("one-computer-empty")
    }

    /// iPadOS 26/27 Windowed Apps / Stage Manager: the system window-controls
    /// pill must never overlap the sidebar title, the detail header's Show
    /// sidebar / All agents / agent-pane controls, or the compact top bar's
    /// Conversation / Agents switcher.
    // slow: up to 149 s on a slow CI runner (census 2026-12-15), so a hang fails after 4 min, not the default 3
    func testWindowedControlsClearHeaders() throws {
        executionTimeAllowance = 240
        let agents = #"[{"pane_id":"p-1","alias":"ordinary-qa","kind":"claude","state":"working","workspace_label":"webapp"}]"#
        let stub = try StubDaemon(.computer(name: "Work Mac", agents: agents, questions: "[]", factory: "[]"))
        let host = try stub.start()

        let app = XCUIApplication()
        let sb = XCUIApplication(bundleIdentifier: "com.apple.springboard")
        let screenW = max(sb.frame.width, sb.frame.height)
        let screenH = min(sb.frame.width, sb.frame.height)

        // The system resizes the window after the finger lifts: wait until
        // its frame has left `before` and then reads the same twice, 0.3 s
        // apart. A drag that moved nothing ends at the deadline; the
        // callers check the frame they wanted.
        func waitForWindowToSettle(from before: CGRect) {
            let win = app.windows.firstMatch
            let deadline = Date().addingTimeInterval(10)
            var last = win.frame
            while last == before, Date() < deadline {
                usleep(100_000) // sleep-ok: poll interval; the loop ends on a changed frame or the deadline
                last = win.frame
            }
            while Date() < deadline {
                usleep(300_000) // sleep-ok: the gap between two reads that must agree; ends on agreement or the deadline
                let now = win.frame
                if now == last { return }
                last = now
            }
        }

        func dragCorner(to target: CGPoint) {
            let win = app.windows.firstMatch
            guard win.exists else { return }
            let frame = win.frame
            guard frame.minX.isFinite, frame.minY.isFinite, !frame.isEmpty else { return }
            let start = sb.coordinate(withNormalizedOffset: .zero).withOffset(CGVector(dx: frame.maxX - 6, dy: frame.maxY - 6))
            let end = sb.coordinate(withNormalizedOffset: .zero).withOffset(CGVector(dx: target.x, dy: target.y))
            start.press(forDuration: 0.15, thenDragTo: end, withVelocity: .default, thenHoldForDuration: 0.1)
            waitForWindowToSettle(from: frame)
        }

        func restoreFullScreen() {
            for _ in 0 ..< 4 {
                let win = app.windows.firstMatch
                guard app.state == .runningForeground, win.exists else { break }
                let frame = win.frame
                if frame.width >= screenW - 20 && frame.height >= screenH - 20 { break }
                dragCorner(to: CGPoint(x: screenW - 4, y: screenH - 4))
            }
        }

        // Registered for tearDown() (not defer) because continueAfterFailure = false
        // unwinds via Objective-C exception on assertion failure, bypassing defer.
        windowedCleanup = {
            restoreFullScreen()
            stub.stop()
        }

        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogComputers", "Work Mac=\(host)"]
        app.launch()
        XCTAssertTrue(app.windows.firstMatch.waitForExistence(timeout: 15), "app window appeared")
        restoreFullScreen()
        XCTAssertTrue(element(app, "sidebar.agent.ordinary-qa").waitForExistence(timeout: 15))

        let wc = sb.buttons["window-controls:com.github.kccarlos.herdr-sheepdog-ios"].firstMatch

        func assertClearsWindowControls(_ target: XCUIElement, _ name: String, file: StaticString = #filePath, line: UInt = #line) {
            XCTAssertTrue(wc.waitForExistence(timeout: 5), "window controls must exist when checking \(name)", file: file, line: line)
            XCTAssertTrue(target.waitForExistence(timeout: 5), "\(name) must exist", file: file, line: line)
            let winFrame = app.windows.firstMatch.frame
            let wcFrame = wc.frame
            let targetFrame = target.frame
            XCTAssertTrue(winFrame.minX.isFinite && winFrame.minY.isFinite && !winFrame.isEmpty, "app window frame \(winFrame) must be non-empty", file: file, line: line)
            XCTAssertTrue(wcFrame.minX.isFinite && wcFrame.minY.isFinite && !wcFrame.isEmpty, "window controls frame \(wcFrame) must be non-empty", file: file, line: line)
            XCTAssertTrue(targetFrame.minX.isFinite && targetFrame.minY.isFinite && !targetFrame.isEmpty, "\(name) frame \(targetFrame) must be non-empty", file: file, line: line)
            XCTAssertTrue(winFrame.intersects(wcFrame), "window controls \(wcFrame) must lie inside app window \(winFrame) when checking \(name)", file: file, line: line)
            XCTAssertFalse(wcFrame.intersects(targetFrame), "window controls \(wcFrame) must not overlap \(name) \(targetFrame)", file: file, line: line)
        }

        shot("windowed-full")

        // Regular windowed, landscape-aspect on both 11-inch (820 pt tall) and
        // 13-inch (1032 pt tall) iPads so GeometryProxy.isPortrait stays false.
        let regularTarget = CGPoint(x: screenW - (screenW - 898) / 2, y: min(screenH - 35, 780))
        for _ in 0 ..< 3 {
            let frame = app.windows.firstMatch.frame
            if frame.width < screenW - 20 && wc.waitForExistence(timeout: 3) { break }
            dragCorner(to: regularTarget)
        }
        let regularWin = app.windows.firstMatch.frame
        // An iPad set to Full Screen Apps (Settings ▸ Multitasking & Gestures) has no window to
        // resize. Nothing in the test can tell that setting apart from a resize that broke (a
        // full-size window shows no window controls in either mode), so only a run that says so
        // skips: TEST_RUNNER_SHEEPDOG_FULL_SCREEN_APPS=1. Everywhere else, CI too, it fails below.
        if regularWin.width >= screenW - 20, ProcessInfo.processInfo.environment["SHEEPDOG_FULL_SCREEN_APPS"] == "1" {
            throw XCTSkip("The window cannot be resized: this iPad runs apps full screen. The test needs Windowed Apps (Settings ▸ Multitasking & Gestures).")
        }
        XCTAssertLessThan(regularWin.width, screenW - 20, "corner drag must shrink window from full screen (\(regularWin))")
        XCTAssertGreaterThan(regularWin.width, regularWin.height, "regular windowed frame must stay landscape (\(regularWin))")
        XCTAssertTrue(wc.waitForExistence(timeout: 5), "window controls must appear after resizing window to \(regularWin)")

        let title = app.staticTexts["Sheepdog"].firstMatch
        assertClearsWindowControls(title, "sidebar title")
        XCTAssertGreaterThanOrEqual(title.frame.width, 95, "sidebar title must not truncate in windowed mode")
        shot("windowed-898")

        // Regular windowed with sidebar hidden (Conversation).
        tapWhenTappable(element(app, "sidebar.hide"), "Hide sidebar")
        let showSidebar = element(app, "sidebar.show")
        XCTAssertTrue(showSidebar.waitForExistence(timeout: 5), "Show sidebar appeared on Conversation")
        assertClearsWindowControls(showSidebar, "Show sidebar on Conversation")
        shot("windowed-898-hidden")

        // Regular windowed with sidebar hidden (All agents).
        tapWhenTappable(showSidebar, "Show sidebar")
        tapWhenTappable(element(app, "sidebar.allAgents"), "All agents")
        tapWhenTappable(element(app, "sidebar.hide"), "Hide sidebar on All agents")
        XCTAssertTrue(showSidebar.waitForExistence(timeout: 5), "Show sidebar appeared on All agents")
        let allTitle = element(app, "allAgents.title")
        assertClearsWindowControls(showSidebar, "Show sidebar on All agents")
        assertClearsWindowControls(allTitle, "All agents header")
        shot("windowed-898-allagents-hidden")

        // Regular windowed with sidebar hidden (agent pane).
        tapWhenTappable(showSidebar, "Show sidebar for agent pane")
        tapWhenTappable(element(app, "sidebar.agent.ordinary-qa"), "ordinary-qa in sidebar")
        let agentHeader = element(app, "agentScreen.header")
        XCTAssertTrue(agentHeader.waitForExistence(timeout: 5), "agent pane header appeared")
        tapWhenTappable(element(app, "sidebar.hide"), "Hide sidebar on agent pane")
        XCTAssertTrue(showSidebar.waitForExistence(timeout: 5), "Show sidebar appeared on agent pane")
        assertClearsWindowControls(showSidebar, "Show sidebar on agent pane")
        assertClearsWindowControls(agentHeader, "agent pane header")

        // Return to Conversation and resize to compact windowed (~375 pt wide).
        tapWhenTappable(showSidebar, "Show sidebar before compact resize")
        tapWhenTappable(element(app, "sidebar.conversation"), "Conversation")
        let convSegment = element(app, "main.pane.conversation")
        let compactTarget = CGPoint(x: screenW - (screenW - 375) / 2, y: screenH - 20)
        for _ in 0 ..< 3 {
            if convSegment.exists && app.windows.firstMatch.frame.width < 500 { break }
            dragCorner(to: compactTarget)
        }
        let compactWin = app.windows.firstMatch.frame
        XCTAssertLessThan(compactWin.width, 500, "corner drag must shrink window to compact width (\(compactWin))")
        XCTAssertTrue(convSegment.waitForExistence(timeout: 10), "narrow window switches to compact TopBar")
        assertClearsWindowControls(convSegment, "Conversation control")
        let agentsSegment = element(app, "main.pane.flock")
        assertClearsWindowControls(agentsSegment, "Agents control")
        shot("windowed-375")
    }
}
