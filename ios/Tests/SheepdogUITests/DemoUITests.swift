import XCTest

/// The offline demo, as an App Store reviewer would meet it: no daemon, no
/// network. From the first-run screen, "Try the demo" shows the scripted
/// agents; codex-payments' approval can be answered; a suggested question gets an
/// answer; Leave returns to the setup.
final class DemoUITests: XCTestCase {
    override func setUpWithError() throws {
        continueAfterFailure = false
        addUIInterruptionMonitor(withDescription: "permissions") { alert in
            // The demo may ask for the microphone and speech recognition;
            // the test answers questions by tap.
            for title in ["Don’t Allow", "Don't Allow", "OK"] where alert.buttons[title].exists {
                alert.buttons[title].tap()
                return true
            }
            return false
        }
    }

    /// Where the device can recognise speech on-device (Xcode Cloud's
    /// simulators can), the demo asks for speech recognition and the
    /// microphone. Answer both before tapping anything, so no alert
    /// interrupts a tap. The test asks its questions by tap.
    private func dismissPermissionAlerts() {
        let springboard = XCUIApplication(bundleIdentifier: "com.apple.springboard")
        for _ in 0 ..< 3 {
            let alert = springboard.alerts.firstMatch
            guard alert.waitForExistence(timeout: 4) else { return }
            for title in ["Don’t Allow", "Don't Allow", "OK"] where alert.buttons[title].exists {
                alert.buttons[title].tap()
                break
            }
        }
    }

    /// The real main view stays under the demo's full-screen cover and
    /// keeps its identifiers: tap the one on screen.
    private func tapVisible(_ query: XCUIElementQuery, _ id: String) {
        let matches = query.matching(identifier: id)
        XCTAssertTrue(matches.firstMatch.waitForExistence(timeout: 10), id)
        // It can exist a moment before it is hittable (a sheet or the
        // demo's cover still animating, slower on a CI Mac): keep looking.
        let deadline = Date().addingTimeInterval(10)
        repeat {
            for i in 0 ..< matches.count where matches.element(boundBy: i).isTappable {
                matches.element(boundBy: i).tap()
                return
            }
            usleep(200_000)
        } while Date() < deadline
        XCTFail("no visible \(id)")
    }

    /// `TEST_RUNNER_SHEEPDOG_DEMO_SHOTS=<directory>` saves screenshots there.
    private func shot(_ name: String) {
        guard let dir = ProcessInfo.processInfo.environment["SHEEPDOG_DEMO_SHOTS"] else { return }
        try? XCUIScreen.main.screenshot().pngRepresentation.write(to: URL(fileURLWithPath: dir).appendingPathComponent(name + ".png"))
    }

    /// The voice session's controls are in the capsule's menu, and ⋯ holds
    /// only places (UI reach pass, item C). Catches Stop or New
    /// conversation missing from the capsule (the only place left for
    /// them), the old ⋯ items coming back, and Stop staying after End.
    /// The silent demo starts its voice session by itself.
    func testVoiceControlsAreInTheCapsuleMenuNotInMore() throws {
        // On iPad, ⋯ is in the sidebar, which sits beside the detail in landscape.
        // Local runs only: CI runs this class on an iPhone.
        if UIDevice.current.userInterfaceIdiom == .pad {
            XCUIDevice.shared.orientation = .landscapeLeft
            addTeardownBlock { XCUIDevice.shared.orientation = .portrait }
        }
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogDemoSilent", "-sheepdogDemoPaused", "-sheepdogOpenDemo"]
        app.launch()
        XCTAssertTrue(app.descendants(matching: .any)["demo.header"].waitForExistence(timeout: 15))

        // The capsule while the session runs: New conversation, Stop, End.
        openMenu(app, "voice.menu", until: "voice.stop")
        XCTAssertTrue(app.buttons["voice.newConversation"].exists)
        XCTAssertTrue(app.buttons["controls.end"].exists)
        XCTAssertEqual(app.buttons.matching(identifier: "voice.start").count, 0)
        shot("capsule-menu-running")
        dismissMenu(app, item: "voice.stop")

        // After End: New conversation stays, Start replaces Stop and End.
        tapMenuItem(app, menu: "voice.menu", item: "controls.end")
        openMenu(app, "voice.menu", until: "voice.start")
        XCTAssertTrue(app.buttons["voice.newConversation"].exists)
        XCTAssertEqual(app.buttons.matching(identifier: "voice.stop").count, 0, "no Stop once the session has ended")
        shot("capsule-menu-ended")
        dismissMenu(app, item: "voice.start")

        // ⋯: Spaces and Settings. Absence counts only once the menu is open.
        openMenu(app, "toolbar.more", until: "toolbar.settings")
        XCTAssertTrue(app.buttons["toolbar.spaces"].exists)
        for gone in ["toolbar.newConversation", "toolbar.stop", "toolbar.end"] {
            XCTAssertEqual(app.buttons.matching(identifier: gone).count, 0, "\(gone) left ⋯")
        }
        shot("more-menu")
    }

    /// Closes an open menu with a tap beside it, until `item` is gone: at
    /// the left edge on iPhone (as `closeMenu`), at the right edge on iPad,
    /// where the left edge is the sidebar and a tap there can open an
    /// agent (no capsule there).
    private func dismissMenu(_ app: XCUIApplication, item: String) {
        let gone = NSPredicate(format: "exists == false")
        let x: CGFloat = UIDevice.current.userInterfaceIdiom == .pad ? 0.97 : 0.03
        for _ in 0 ..< 4 {
            app.coordinate(withNormalizedOffset: CGVector(dx: x, dy: 0.45)).tap()
            let wait = XCTNSPredicateExpectation(predicate: gone, object: app.buttons[item])
            if XCTWaiter().wait(for: [wait], timeout: 2) == .completed { return }
        }
        XCTFail("\(item)'s menu stayed open")
    }

    /// Opens the visible copy of a menu until `item` shows; a tap can be
    /// lost while something still animates.
    private func openMenu(_ app: XCUIApplication, _ menu: String, until item: String) {
        for _ in 0 ..< 4 {
            tapVisible(app.buttons, menu)
            if app.buttons[item].waitForExistence(timeout: 3) { return }
            closeMenu(app)
        }
        XCTFail("no \(item) in \(menu)")
    }

    func testTryTheDemoFromTheFirstRun() throws {
        let app = XCUIApplication()
        // Silent: no speech synthesis or recognition. On Xcode Cloud the
        // simulator's audio server hangs and the app aborts starting it.
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogDemoSilent"]
        app.launch()

        let tryDemo = app.buttons["settings.firstRun.tryDemo"]
        XCTAssertTrue(tryDemo.waitForExistence(timeout: 10))
        tryDemo.tap()
        XCTAssertTrue(app.descendants(matching: .any)["demo.header"].waitForExistence(timeout: 10))
        dismissPermissionAlerts()

        // The scripted agents, in the real Agents pane.
        showAgentsPane(app)
        for alias in ["claude-auth", "codex-payments", "claude-migration", "codex-docs"] {
            XCTAssertTrue(app.descendants(matching: .any)["flock.agent.\(alias)"].waitForExistence(timeout: 10), alias)
        }

        // codex-payments asks after ~16 s; approve it on the card.
        let approve = app.buttons["approval.option.1"]
        XCTAssertTrue(approve.waitForExistence(timeout: 40))
        shot("demo-approval")
        approve.tap()
        // The card shows "answered" only briefly before the demo agent moves
        // on and its question closes: either one proves the answer landed.
        let answered = app.descendants(matching: .any)["approval.answered"]
        let deadline = Date().addingTimeInterval(15)
        while !answered.exists, approve.exists, Date() < deadline {
            RunLoop.current.run(until: Date().addingTimeInterval(0.25))
        }
        XCTAssertTrue(answered.exists || !approve.exists, "the approval was answered")

        // A suggested question gets the scripted answer in the conversation.
        tapVisible(app.buttons, "main.pane.conversation")
        tapVisible(app.buttons, "demo.question.0")
        let answer = app.staticTexts.containing(NSPredicate(format: "label CONTAINS 'claude-auth is done'")).firstMatch
        XCTAssertTrue(answer.waitForExistence(timeout: 15))
        shot("demo-conversation")

        app.buttons["demo.leave"].tap()
        XCTAssertTrue(app.buttons["settings.firstRun.tryDemo"].waitForExistence(timeout: 10), "back to the first-run setup")
    }

    /// The approval can be answered aloud: the demo's "Yes, go ahead." chip
    /// stands in for the recognised speech, and the conversation records
    /// the approval as given by voice.
    func testApproveByVoiceInTheDemo() throws {
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogDemoSilent", "-sheepdogOpenDemo"]
        app.launch()
        XCTAssertTrue(app.descendants(matching: .any)["demo.header"].waitForExistence(timeout: 15))
        XCTAssertTrue(app.buttons["approval.option.1"].waitForExistence(timeout: 40), "codex-payments' question")
        tapVisible(app.buttons, "demo.sayYes")
        let approved = app.staticTexts.containing(NSPredicate(format: "label CONTAINS 'You approved' AND label CONTAINS 'by voice'")).firstMatch
        XCTAssertTrue(approved.waitForExistence(timeout: 10), "the approval says it was given by voice")
    }

    /// Settings ▸ Health ▸ Show technical events brings back the plumbing
    /// the conversation hides: the demo's seeded reconnect that lost
    /// nothing is absent, shown with the switch on, and gone again with it
    /// off (docs/dev/design/conversation-timeline.md, section 6).
    // slow: up to 262 s on a slow CI runner (census 2026-12-15), so a hang fails after 7 min, not the default 3
    func testShowTechnicalEventsRevealsAHiddenReconnect() throws {
        executionTimeAllowance = 420
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogDemoSilent", "-sheepdogOpenDemo"]
        app.launch()
        XCTAssertTrue(app.descendants(matching: .any)["demo.header"].waitForExistence(timeout: 15))
        dismissPermissionAlerts()
        tapVisible(app.buttons, "main.pane.conversation")

        let reconnect = app.descendants(matching: .any).matching(NSPredicate(format: "(identifier == 'divider.notice' OR identifier == 'bubble.plumbing') AND label CONTAINS 'Voice reconnected'")).firstMatch
        let restart = app.descendants(matching: .any).matching(NSPredicate(format: "identifier == 'divider.notice' AND label CONTAINS 'Sheepdog started'")).firstMatch
        XCTAssertTrue(restart.waitForExistence(timeout: 15), "the conversation loaded, with the daemon's start")
        XCTAssertFalse(reconnect.exists, "a reconnect that lost nothing is plumbing")

        func setSwitch() {
            tapMenuItem(app, menu: "voice.menu", item: "chip.connection")
            tapWhenTappable(app.buttons["chip.health"], "Health in the chip's popover")
            let toggle = app.switches["health.technicalEvents"]
            let list = app.collectionViews["health.list"].exists ? app.collectionViews["health.list"] : app.collectionViews.firstMatch
            for _ in 0 ..< 6 where !(toggle.exists && toggle.isTappable) {
                list.swipeUp()
            }
            XCTAssertTrue(toggle.waitForExistence(timeout: 10), "Show technical events")
            // The switch is at the row's right end; the middle is its label.
            toggle.coordinate(withNormalizedOffset: CGVector(dx: 0.92, dy: 0.5)).tap()
            // Back to Connection, then Done.
            app.navigationBars.buttons.element(boundBy: 0).tap()
            tapWhenTappable(app.buttons["Done"], "Done")
        }

        setSwitch()
        XCTAssertTrue(app.descendants(matching: .any)["conversation.technicalTag"].waitForExistence(timeout: 10), "the tag says the view is technical")
        XCTAssertTrue(reconnect.waitForExistence(timeout: 10), "Show technical events adds the reconnect")
        shot("technical-on")

        setSwitch()
        XCTAssertTrue(waitForGone(reconnect, timeout: 10), "off again: the reconnect is hidden")

        // A clean launch must not inherit this preference from an earlier test.
        setSwitch()
        XCTAssertTrue(app.descendants(matching: .any)["conversation.technicalTag"].waitForExistence(timeout: 10))
        app.terminate()
        app.launch()
        XCTAssertTrue(app.descendants(matching: .any)["demo.header"].waitForExistence(timeout: 15))
        XCTAssertTrue(restart.waitForExistence(timeout: 15))
        XCTAssertFalse(app.descendants(matching: .any)["conversation.technicalTag"].exists, "reset clears technical events")
    }

    private func waitForGone(_ element: XCUIElement, timeout: TimeInterval) -> Bool {
        let gone = expectation(for: NSPredicate(format: "exists == false"), evaluatedWith: element)
        return XCTWaiter().wait(for: [gone], timeout: timeout) == .completed
    }

    /// Opening the demo asks for nothing: the microphone and speech
    /// recognition prompts wait for the first tap on the microphone.
    // slow: up to 113 s on a slow CI runner (census 2026-12-15), twice that for the variance between runners
    func testOpeningTheDemoShowsNoMicrophonePrompt() throws {
        executionTimeAllowance = 240
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogOpenDemo"]
        // No earlier answer: a prompt would show if the demo asked.
        app.resetAuthorizationStatus(for: .microphone)
        app.launch()
        XCTAssertTrue(app.descendants(matching: .any)["demo.header"].waitForExistence(timeout: 15))
        XCTAssertTrue(app.buttons["approval.option.1"].waitForExistence(timeout: 40), "the demo is running")
        let springboard = XCUIApplication(bundleIdentifier: "com.apple.springboard")
        XCTAssertFalse(springboard.alerts.firstMatch.waitForExistence(timeout: 4), "no permission prompt in the demo's first seconds")
    }

    func testClosingTypingBoxRepeatedly() throws {
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogDemoSilent", "-sheepdogDemoPaused", "-sheepdogOpenDemo"]
        app.launch()
        XCTAssertTrue(app.descendants(matching: .any)["demo.header"].waitForExistence(timeout: 15))
        stressCloseTypingBox(app)
    }
}
