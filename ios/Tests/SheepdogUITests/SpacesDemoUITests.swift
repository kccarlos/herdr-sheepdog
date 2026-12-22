import XCTest

/// ⋯ ▸ Spaces in the offline demo: the list, a space's page, Close refused
/// while its agents work, and removing a dirty worktree (two confirms).
final class SpacesDemoUITests: XCTestCase {
    override func setUpWithError() throws {
        continueAfterFailure = false
    }

    /// `TEST_RUNNER_SHEEPDOG_REDESIGN_SHOTS=<dir>` saves screenshots there.
    private func shot(_ name: String) {
        let env = ProcessInfo.processInfo.environment
        guard let dir = env["SHEEPDOG_REDESIGN_SHOTS"] else { return }
        let suffix = env["SHEEPDOG_SHOTS_SUFFIX"] ?? "light"
        try? XCUIScreen.main.screenshot().pngRepresentation.write(to: URL(fileURLWithPath: dir).appendingPathComponent("\(env["SHEEPDOG_SHOTS_PREFIX"] ?? "ui")-\(name)-\(suffix).png"))
    }

    func testSpacesListDetailAndWorktreeRemoval() throws {
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogDemoSilent", "-sheepdogOpenDemo"]
        app.launch()
        XCTAssertTrue(app.descendants(matching: .any)["demo.header"].waitForExistence(timeout: 15))
        let shop = app.buttons["spaces.row.shop"]
        tapMenuItem(app, menu: "toolbar.more", item: "toolbar.spaces", until: shop)
        XCTAssertTrue(app.buttons["spaces.row.shop-fix-login"].exists, "the worktree space")
        sleep(1)
        shot("spaces")

        // shop: its agents and commands; Close waits for the agents.
        shop.tap()
        XCTAssertTrue(app.buttons["space.agent.claude-auth"].waitForExistence(timeout: 10))
        scrollToVisible(app, app.buttons["space.command.Run tests"])
        sleep(1)
        shot("space-detail")
        scrollToVisible(app, app.staticTexts["space.close.blocked"])
        app.navigationBars.buttons.element(boundBy: 0).tap()

        // The worktree: Remove asks, then asks again for the changes.
        let tree = app.buttons["spaces.row.shop-fix-login"]
        XCTAssertTrue(tree.waitForExistence(timeout: 5))
        tree.tap()
        let menu = app.buttons["space.worktree.shop-fix-login"]
        XCTAssertTrue(menu.waitForExistence(timeout: 10))
        menu.tap()
        let remove = app.buttons["space.worktree.remove"]
        XCTAssertTrue(remove.waitForExistence(timeout: 5))
        remove.tap()
        let confirm = app.buttons["space.worktree.remove.confirm"].firstMatch
        XCTAssertTrue(confirm.waitForExistence(timeout: 5))
        shot("worktree-remove")
        confirm.tap()
        let force = app.buttons["space.worktree.remove.force"].firstMatch
        XCTAssertTrue(force.waitForExistence(timeout: 5), "a dirty checkout asks a second time")
        force.tap()
        let gone = NSPredicate(format: "exists == false")
        expectation(for: gone, evaluatedWith: app.buttons["spaces.row.shop-fix-login"])
        waitForExpectations(timeout: 10)
    }

    /// Wrap up: run a line once without saving it, and edit a saved one.
    // slow: a whole walkthrough (open a space, run a line, confirm, edit and save a command); CI median 66 s over 5 runs (2026-12-21), ~35 s locally
    func testRunACommandAndEditASavedOne() throws {
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogDemoSilent", "-sheepdogOpenDemo"]
        app.launch()
        XCTAssertTrue(app.descendants(matching: .any)["demo.header"].waitForExistence(timeout: 15))
        let shop = app.buttons["spaces.row.shop"]
        tapMenuItem(app, menu: "toolbar.more", item: "toolbar.spaces", until: shop)
        tapWhenTappable(shop, "the shop space")

        scrollToVisible(app, app.buttons["space.command.runOnce"]).tap()
        typeWhenFocused(app.textFields["space.command.line"], "make lint")
        sleep(1)
        shot("run-command")
        tapWhenTappable(app.buttons["space.command.save"], "Run")
        let ok = app.alerts.buttons["OK"]
        XCTAssertTrue(ok.waitForExistence(timeout: 10), "it says where the line runs")
        // An alert still coming up is in the tree before it can take a tap,
        // so wait until its OK is tappable. (On CI the app once never went
        // idle after this tap; a slowed alert did not reproduce that.)
        tapWhenTappable(ok, "the alert's OK")
        XCTAssertFalse(app.buttons["space.command.make lint"].exists, "a one-off line is not saved")

        // Edit "Lint" from its menu.
        let lint = scrollToVisible(app, app.buttons["space.command.Lint"])
        lint.press(forDuration: 1.2)
        let edit = app.buttons["space.command.edit"]
        XCTAssertTrue(edit.waitForExistence(timeout: 5))
        tapWhenTappable(edit, "Edit")
        let name = app.textFields["space.command.name"]
        XCTAssertTrue(name.waitForExistence(timeout: 5))
        XCTAssertEqual(name.value as? String, "Lint")
        tapWhenTappable(name, "the name field")
        typeWhenFocused(name, " all")
        sleep(1)
        shot("edit-command")
        app.buttons["space.command.save"].tap()
        sleep(1)
        XCTAssertTrue(scrollToVisible(app, app.buttons["space.command.Lint all"]).exists, "the edit is saved")
    }
}
