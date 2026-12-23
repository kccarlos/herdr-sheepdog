import XCTest

/// The phone shell on the offline demo (no daemon): "Open shell here" in an
/// agent's ⋯ menu opens a shell window in typing mode with the key bar and
/// no composer; Close shell asks first. With `-sheepdogDemoTerm noShell`
/// the daemon offers no shell: no entry point, and Settings says why.
///
/// `TEST_RUNNER_SHEEPDOG_DEMO_SHOTS=<directory>` saves screenshots there
/// (`TEST_RUNNER_SHEEPDOG_DEMO_SHOTS_SUFFIX` is added to each name).
final class ShellDemoUITests: UITestCase {
    override func setUpWithError() throws {
        continueAfterFailure = false
    }

    private func shot(_ name: String) {
        let environment = ProcessInfo.processInfo.environment
        guard let dir = environment["SHEEPDOG_DEMO_SHOTS"] else { return }
        sleep(1) // sleep-ok: lets the screen settle for the picture; only when pictures are asked for
        let suffix = environment["SHEEPDOG_DEMO_SHOTS_SUFFIX"].map { "-" + $0 } ?? ""
        try? XCUIScreen.main.screenshot().pngRepresentation.write(to: URL(fileURLWithPath: dir).appendingPathComponent(name + suffix + ".png"))
    }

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

    private func launch(term: String? = nil) -> XCUIApplication {
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogDemoSilent"]
        if let term { app.launchArguments += ["-sheepdogDemoTerm", term] }
        app.launch()
        let tryDemo = app.buttons["settings.firstRun.tryDemo"]
        XCTAssertTrue(tryDemo.waitForExistence(timeout: 10))
        tryDemo.tap()
        XCTAssertTrue(app.descendants(matching: .any)["demo.header"].waitForExistence(timeout: 10))
        showAgentsPane(app)
        return app
    }

    func testOpenShellHereFromTheMenu() throws {
        let app = launch()
        tapVisible(app.buttons, "flock.agent.claude-auth.window")
        XCTAssertTrue(app.descendants(matching: .any)["agentScreen.terminal"].waitForExistence(timeout: 10))
        tapVisible(app.buttons, "agentScreen.menu")
        tapVisible(app.buttons, "agentScreen.menu.shell")

        let header = app.descendants(matching: .any).matching(identifier: "shell.header").firstMatch
        XCTAssertTrue(header.waitForExistence(timeout: 10))
        XCTAssertTrue(header.label.contains("Shell · shop"), header.label)
        // Typing mode from the start; the key bar, and no composer.
        XCTAssertTrue(app.descendants(matching: .any).matching(identifier: "shell.typingHint").firstMatch.waitForExistence(timeout: 10))
        XCTAssertTrue(app.buttons.matching(identifier: "agentScreen.key.esc").firstMatch.exists)
        XCTAssertFalse(app.descendants(matching: .any).matching(identifier: "agentScreen.field").allElementsBoundByIndex.contains { $0.isTappable }, "no composer")
        let terminal = app.descendants(matching: .any).matching(identifier: "agentScreen.terminal")
            .matching(NSPredicate(format: "value CONTAINS 'shop %'")).firstMatch
        XCTAssertTrue(terminal.waitForExistence(timeout: 10), "the shell's prompt")
        shot("shell")
        // A few scripted commands answer, about the sample project. The
        // terminal takes keys, not synthesized text: tap them.
        // The keyboard can still be sliding in when the prompt shows, and a
        // key tapped then is lost (CI run 50225327239 failed at "ls answers").
        // So see what each key does before the next: a lost key fails here,
        // not as a missing answer.
        let isReturn = NSPredicate(format: "label ==[c] 'return'")
        tapKey(app, "l", shows: "shop % l") { app.keyboards.keys["l"] }
        tapKey(app, "s", shows: "shop % ls") { app.keyboards.keys["s"] }
        tapKey(app, "Return", shows: "package.json") {
            let button = app.keyboards.buttons.matching(isReturn).firstMatch
            return button.exists ? button : app.keyboards.keys.matching(isReturn).firstMatch
        }
        shot("shell-ls")

        // Close shell asks first.
        tapVisible(app.buttons, "shell.menu")
        tapVisible(app.buttons, "shell.menu.close")
        let confirm = app.buttons.matching(identifier: "shell.close.confirm").firstMatch
        XCTAssertTrue(confirm.waitForExistence(timeout: 5))
        shot("shell-close")
        confirm.tap()
        // Back at the agent window: the shell window is gone.
        let gone = NSPredicate(format: "exists == false")
        expectation(for: gone, evaluatedWith: app.descendants(matching: .any).matching(identifier: "shell.header").firstMatch)
        waitForExpectations(timeout: 10)
    }

    /// Taps a keyboard key once and waits until the terminal shows `text`.
    /// On a new simulator iOS's "slide to type" tip can cover the keys a
    /// second or two after the first keyboard comes up (CI run 50569919962).
    /// Continue is tapped when the tip shows; a key the tip swallowed is the
    /// only one tapped again.
    private func tapKey(_ app: XCUIApplication, _ name: String, shows text: String, key: () -> XCUIElement) {
        let tip = app.buttons["Continue"]
        let shown = app.descendants(matching: .any).matching(identifier: "agentScreen.terminal")
            .matching(NSPredicate(format: "value CONTAINS %@", text)).firstMatch
        let deadline = Date().addingTimeInterval(20)
        var tapped = false
        repeat {
            if tip.exists, tip.isTappable {
                tip.tap()
                // The key may have landed before the tip came: give its echo time.
                if tapped { tapped = shown.waitForExistence(timeout: 5) }
            } else if !tapped {
                let key = key()
                if key.exists, key.isTappable {
                    key.tap()
                    tapped = true
                }
            }
            if tapped, shown.waitForExistence(timeout: 1) { return }
        } while Date() < deadline
        shot("shell-key-failed")
        XCTFail("\(name) \(tapped ? "was tapped, but" : "could not be tapped:") the terminal never showed \"\(text)\"")
    }

    /// + ▸ New shell asks where; one tap on the default space (the first,
    /// shop, before any agent window opened) opens the shell there.
    func testTheAgentsTabOffersAShell() throws {
        let app = launch()
        let place = app.descendants(matching: .any)["newShell.where"]
        tapMenuItem(app, menu: "toolbar.new", item: "new.shell", until: place)
        let header = app.descendants(matching: .any).matching(identifier: "shell.header").firstMatch
        tapVisible(app.buttons, "newShell.default")
        XCTAssertTrue(header.waitForExistence(timeout: 10))
        XCTAssertTrue(header.label.contains("Shell · shop"), header.label)
    }

    /// Also: the demo's Settings lists only what the demo has, no models or notifications to show as "—".
    func testNoShellOfferedMeansNoEntryAndSettingsSaysWhy() throws {
        let app = launch(term: "noShell")
        // Check Settings while the demo is still the active screen. Opening
        // an agent window can route its back gesture to the real app scene.
        // The demo's agents change state meanwhile, and a tap on the open
        // menu can be lost then, so tapMenuItem tries again until the row shows.
        let row = app.descendants(matching: .any).matching(identifier: "settings.shell").firstMatch
        tapMenuItem(app, menu: "toolbar.more", item: "toolbar.settings", until: row)
        XCTAssertTrue(app.staticTexts.matching(NSPredicate(format: "label CONTAINS 'setup page'")).firstMatch.exists)
        XCTAssertTrue(app.buttons["settings.leaveDemo"].exists)
        XCTAssertTrue(app.buttons["settings.voice"].exists, "the section that has Notifications outside the demo is on screen")
        XCTAssertFalse(app.buttons["settings.models"].exists)
        XCTAssertFalse(app.buttons["settings.notifications"].exists)
        tapWhenTappable(app.buttons["settings.done"], "Done")

        tapVisible(app.buttons, "flock.agent.claude-auth.window")
        XCTAssertTrue(app.descendants(matching: .any)["agentScreen.terminal"].waitForExistence(timeout: 10))
        tapVisible(app.buttons, "agentScreen.menu")
        XCTAssertTrue(app.buttons["agentScreen.menu.changes"].waitForExistence(timeout: 5))
        XCTAssertFalse(app.buttons["agentScreen.menu.shell"].exists, "no button that fails")
        shot("settings-shell-off")
    }
}
