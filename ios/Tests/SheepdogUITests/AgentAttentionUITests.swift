import XCTest

/// The grouped Agents list on the offline demo's fixed attention list
/// (`-sheepdogDemoAttention`, no daemon, nothing scripted to move):
/// codex-docs waits on you, codex-payments works, claude-auth finished a
/// turn nobody looked at, claude-migration finished one that was seen.
///
/// `TEST_RUNNER_SHEEPDOG_REDESIGN_SHOTS=<dir>` saves screenshots there.
///
/// Here: opening an agent's window marks its turn seen, and a muted space
/// shows on its agents. The section order and pinning from a card are
/// `AgentAttentionLargestTextUITests`' (at the largest text size, where
/// only a few rows fit); the order rule and the pinned row moving up are
/// the unit tests' (AttentionFixtureTests, AttentionOverlayTests,
/// MultiComputerIsolationTests).
final class AgentAttentionUITests: XCTestCase {
    override func setUpWithError() throws {
        continueAfterFailure = false
    }

    private func shot(_ name: String) {
        let env = ProcessInfo.processInfo.environment
        guard let dir = env["SHEEPDOG_REDESIGN_SHOTS"] else { return }
        let suffix = env["SHEEPDOG_SHOTS_SUFFIX"] ?? "light"
        try? XCUIScreen.main.screenshot().pngRepresentation.write(to: URL(fileURLWithPath: dir).appendingPathComponent("attention-\(name)-\(suffix).png"))
    }

    private func launch() -> XCUIApplication {
        launchAttentionDemo()
    }

    private func element(_ app: XCUIApplication, _ id: String) -> XCUIElement {
        app.descendants(matching: .any).matching(identifier: id).firstMatch
    }

    private func toggle(_ app: XCUIApplication, _ alias: String) -> XCUIElement {
        app.buttons["flock.agent.\(alias).toggle"].firstMatch
    }

    /// The agent's card header, scrolled into view from the top of the list.
    private func showToggle(_ app: XCUIApplication, _ alias: String) -> XCUIElement {
        scrollToTop(app)
        return scrollToVisible(app, toggle(app, alias))
    }

    // slow: up to 132 s on a slow CI runner (census 2026-12-15), so a hang fails after 4 min, not the default 3
    func testOnlyTheUnreadAgentIsUnreadAndOpeningItMarksItSeen() throws {
        executionTimeAllowance = 240
        let app = launch()
        let auth = showToggle(app, "claude-auth")
        XCTAssertTrue(auth.value as? String == "Unread", "got \(String(describing: auth.value))")
        XCTAssertTrue(element(app, "flock.agent.claude-auth.unread").exists)
        XCTAssertFalse(element(app, "flock.agent.claude-migration.unread").exists)
        XCTAssertNotEqual(showToggle(app, "claude-migration").value as? String, "Unread")

        // Open its window and come back: the daemon marked the turn seen.
        _ = showToggle(app, "claude-auth")
        openAgentWindow(app, alias: "claude-auth")
        tapWhenTappable(app.navigationBars.buttons.element(boundBy: 0), "Back from claude-auth's window")
        showAgentsPane(app)
        let read = NSPredicate(format: "value != 'Unread'")
        expectation(for: read, evaluatedWith: showToggle(app, "claude-auth"))
        waitForExpectations(timeout: 15)
        XCTAssertFalse(element(app, "flock.agent.claude-auth.unread").exists)
    }

    // slow: up to 145 s on a slow CI runner (census 2026-12-15), so a hang fails after 4 min, not the default 3
    func testMuteASpaceShowsItOnItsAgentsAndInSpaces() throws {
        executionTimeAllowance = 240
        let app = launch()
        XCTAssertFalse(element(app, "flock.agent.codex-docs.muted").exists)
        let shop = app.buttons["spaces.row.shop"]
        tapMenuItem(app, menu: "toolbar.more", item: "toolbar.spaces", until: shop)
        shop.tap()
        tapWhenTappable(scrollToVisible(app, app.buttons["space.mute"].firstMatch), "Mute notifications")
        tapWhenTappable(scrollToVisible(app, app.buttons["mute.hour"].firstMatch), "For 1 hour")
        XCTAssertTrue(scrollToVisible(app, element(app, "space.muteStatus")).exists, "the detail says it is muted")
        shot("space-muted")

        app.navigationBars.buttons.element(boundBy: 0).tap()
        XCTAssertTrue(scrollToVisible(app, element(app, "spaces.row.shop.muted")).exists, "the row says until when")
        tapWhenTappable(scrollToVisible(app, app.buttons["spaces.done"]), "Done")
        showAgentsPane(app)
        // codex-docs waits on you in a muted space: it is listed and answerable.
        _ = showToggle(app, "codex-docs")
        XCTAssertTrue(element(app, "flock.agent.codex-docs.muted").waitForExistence(timeout: 15), "bell.slash on its agents")
        _ = showToggle(app, "claude-auth")
        XCTAssertTrue(element(app, "flock.agent.claude-auth.muted").exists)
        XCTAssertEqual(toggle(app, "claude-auth").value as? String, "Unread, Muted space")
    }
}

/// The list at the largest accessibility text size: the sections and their
/// agents stay in order, each row can be scrolled to past the capsule, and
/// an open card's actions (one per line at these sizes, their own layout
/// branch) still offer Pin.
final class AgentAttentionLargestTextUITests: XCTestCase {
    override func setUpWithError() throws {
        continueAfterFailure = false
    }

    // slow: one launch at the largest text, a scroll per row, then a pin (the pin alone took up to 291 s at the default size on a slow CI runner)
    func testSectionsAreInOrderAndAnOpenCardCanBePinned() throws {
        executionTimeAllowance = 420
        let app = launchAttentionDemo(["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"])
        assertListOrder(app, attentionListOrder)

        scrollToTop(app)
        tapWhenTappable(scrollToVisible(app, app.buttons["flock.agent.claude-migration.toggle"].firstMatch), "claude-migration's card")
        tapWhenTappable(revealAboveCapsule(app, scrollToVisible(app, app.buttons["flock.agent.claude-migration.pinButton"].firstMatch)), "Pin to top")
        // The card moved up the list: find it again from the top.
        scrollToTop(app)
        let toggle = scrollToVisible(app, app.buttons["flock.agent.claude-migration.toggle"].firstMatch)
        XCTAssertEqual(toggle.value as? String, "Pinned")
        let pinned = app.descendants(matching: .any)["flock.agent.claude-migration.pinned"].firstMatch
        XCTAssertTrue(pinned.waitForExistence(timeout: 10), "the pin glyph")

        // And back: the same button unpins.
        tapWhenTappable(revealAboveCapsule(app, scrollToVisible(app, app.buttons["flock.agent.claude-migration.pinButton"].firstMatch)), "Unpin")
        expectation(for: NSPredicate(format: "exists == false"), evaluatedWith: pinned)
        waitForExpectations(timeout: 10)
    }
}

/// Top to bottom, as the list is read: at large text only the rows on
/// screen are in the tree, so `assertListOrder` finds each by scrolling down.
private let attentionListOrder = [
    "flock.section.needs_you", "flock.agent.codex-docs",
    "flock.section.working", "flock.agent.codex-payments",
    "flock.section.done", "flock.agent.claude-auth", "flock.agent.claude-migration",
]

private extension XCTestCase {
    /// The attention demo, on its Agents pane.
    func launchAttentionDemo(_ textSize: [String] = []) -> XCUIApplication {
        let app = XCUIApplication(bundleIdentifier: sheepdogBundleID)
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogDemoSilent", "-sheepdogDemoAttention", "-sheepdogOpenDemo"] + textSize
        app.launch()
        let header = app.descendants(matching: .any)["demo.header"]
        var opened = header.waitForExistence(timeout: 20)
        if !opened {
            // A cold or overloaded simulator can leave the first process
            // unresponsive on initial launch: start it afresh once.
            app.terminate()
            app.launch()
            opened = header.waitForExistence(timeout: 30)
        }
        XCTAssertTrue(opened, "the demo opened")
        showAgentsPane(app)
        return app
    }
}
