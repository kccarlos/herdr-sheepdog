import XCTest

/// Phase 4 on the offline demo (no daemon): the ⋯ menu opens the agent's
/// changes (in the browser, with its Files | Changes switch), a file opens
/// its diff, and the diff's jump menu opens another file's.
///
/// `TEST_RUNNER_SHEEPDOG_DEMO_SHOTS=<directory>` saves screenshots there.
final class ChangesDemoUITests: XCTestCase {
    override func setUpWithError() throws {
        continueAfterFailure = false
    }

    private func shot(_ name: String) {
        guard let dir = ProcessInfo.processInfo.environment["SHEEPDOG_DEMO_SHOTS"] else { return }
        try? XCUIScreen.main.screenshot().pngRepresentation.write(to: URL(fileURLWithPath: dir).appendingPathComponent(name + ".png"))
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

    private func openWindow() -> XCUIApplication {
        let app = XCUIApplication(bundleIdentifier: sheepdogBundleID)
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogDemoSilent"]
        app.launch()
        let tryDemo = app.buttons["settings.firstRun.tryDemo"]
        XCTAssertTrue(tryDemo.waitForExistence(timeout: 10))
        tryDemo.tap()
        XCTAssertTrue(app.descendants(matching: .any)["demo.header"].waitForExistence(timeout: 10))
        showAgentsPane(app)
        tapVisible(app.buttons, "flock.agent.claude-auth.window")
        // The first terminal on a simulator that just booted can take well
        // over 10 s to come up (the first test of a CI job).
        XCTAssertTrue(app.descendants(matching: .any)["agentScreen.terminal"].waitForExistence(timeout: 30))
        return app
    }

    func testChangesListAndDiff() throws {
        let app = openWindow()
        let file = app.buttons["changes.file.internal/auth/token.go"]
        tapMenuItem(app, menu: "agentScreen.menu", item: "agentScreen.menu.changes", until: file)
        XCTAssertTrue(file.waitForExistence(timeout: 10))
        XCTAssertTrue(file.label.contains("9 added"), file.label)
        XCTAssertTrue(app.buttons["browser.tab.files"].exists, "the Changes entry opens the browser on Changes")
        sleep(1)
        shot("changes-list")

        file.tap()
        let lines = app.descendants(matching: .any)["diff.lines"]
        XCTAssertTrue(lines.waitForExistence(timeout: 10))
        XCTAssertFalse(app.staticTexts["internal/auth/token.go"].exists, "the path is under the bar once, not again in the diff")
        XCTAssertTrue(app.staticTexts.containing(NSPredicate(format: "label BEGINSWITH 'Added:'")).firstMatch.exists || app.descendants(matching: .any).containing(NSPredicate(format: "label BEGINSWITH 'Added:'")).firstMatch.exists)
        sleep(1)
        shot("changes-diff")
        app.buttons["diff.wrap"].tap()
        XCTAssertTrue(lines.exists)

        // The jump menu lists the other files with their counts and opens one.
        tapWhenTappable(app.buttons["diff.jump"], "Go to another file")
        let other = app.buttons["diff.jump.docs/reports/login-loop.md"]
        XCTAssertTrue(other.waitForExistence(timeout: 10))
        XCTAssertTrue(other.label.contains("added"), "its counts are there: \(other.label)")
        XCTAssertFalse(other.label.contains("removed"), other.label)
        XCTAssertTrue(app.buttons["diff.jump.internal/auth/token.go"].label.hasSuffix("showing"), "the file being read is marked")
        tapWhenTappable(other, "login-loop.md")
        XCTAssertTrue(app.staticTexts["login-loop.md"].waitForExistence(timeout: 10), "its diff is open")
        XCTAssertTrue(lines.exists)
    }
}
