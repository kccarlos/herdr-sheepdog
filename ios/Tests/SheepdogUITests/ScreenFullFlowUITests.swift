import XCTest

/// Opt-in: the whole way to a real Mac's screen on a device (design PR 10):
/// Settings, Show screen, the first-time page, sign in, the session, Done,
/// back on Settings. Skipped unless TEST_RUNNER_SHEEPDOG_SCREEN_FLOW_HOST,
/// _ACCOUNT and _PASSWORD are set; the password is read from the Mac's
/// Keychain at run time, never stored. The app's debug build fills the
/// sign-in page from its launch environment, so XCTest never types the
/// account or password and never writes them to its log. On a device with
/// no passcode the Remember switch is off and dimmed (board 14 a), so
/// nothing is saved.
final class ScreenFullFlowUITests: XCTestCase {
    func testSettingsShowScreenSignInSessionDone() throws {
        let environment = ProcessInfo.processInfo.environment
        guard let host = environment["SHEEPDOG_SCREEN_FLOW_HOST"], !host.isEmpty,
              let account = environment["SHEEPDOG_SCREEN_FLOW_ACCOUNT"], !account.isEmpty,
              let password = environment["SHEEPDOG_SCREEN_FLOW_PASSWORD"], !password.isEmpty else {
            throw XCTSkip("Set TEST_RUNNER_SHEEPDOG_SCREEN_FLOW_HOST, _ACCOUNT and _PASSWORD to run against a real Mac.")
        }
        continueAfterFailure = false
        let app = XCUIApplication(bundleIdentifier: sheepdogBundleID)
        // A paired computer at the Mac's address; its daemon need not answer.
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogComputers", "Test Mac=\(host):7777"]
        app.launchEnvironment["SHEEPDOG_SCREEN_FLOW_ACCOUNT"] = account
        app.launchEnvironment["SHEEPDOG_SCREEN_FLOW_PASSWORD"] = password
        app.launch()
        let springboard = XCUIApplication(bundleIdentifier: "com.apple.springboard")
        // A shared device: a system alert left by another app, or this app's
        // first-run primer, may be in front. Clear them before starting.
        for _ in 0..<5 {
            // Only Sheepdog's own alert: another app's is not this test's to answer.
            if springboard.alerts.firstMatch.exists, springboard.alerts.firstMatch.label.contains("Sheepdog"), springboard.buttons["Allow"].exists {
                springboard.buttons["Allow"].tap()
            }
            if app.buttons["Not now"].exists { app.buttons["Not now"].tap() }
            sleep(1)
        }
        attach("start")

        tapMenuItem(app, menu: "voice.menu", item: "voice.manageComputers")
        XCTAssertTrue(app.buttons["settings.daemon"].waitForExistence(timeout: 10))
        // The probe asks iOS for the local network the first time.
        if springboard.buttons["Allow"].waitForExistence(timeout: 5) { springboard.buttons["Allow"].tap() }
        let row = app.buttons["computer.showScreen"]
        if !row.waitForExistence(timeout: 20) {
            // The first probe may have been refused the network: open Settings again.
            app.buttons["settings.done"].firstMatch.tap()
            sleep(61)
            tapMenuItem(app, menu: "voice.menu", item: "voice.manageComputers")
        }
        XCTAssertTrue(row.waitForExistence(timeout: 30), "the probe found the Mac's Screen Sharing")
        attach("settings with Show screen")
        tapWhenTappable(row, "Show screen")

        // The first-time page shows once per Mac on a device (a reset keeps that mark).
        let next = app.buttons["Continue"]
        let name = app.textFields["Mac account name"]
        if next.waitForExistence(timeout: 5) {
            attach("first time")
            next.tap()
        }
        XCTAssertTrue(name.waitForExistence(timeout: 10))
        let connect = app.buttons["screen.connect"]
        XCTAssertTrue(connect.isEnabled, "the debug build filled in the account")
        let remember = app.switches.firstMatch
        XCTAssertTrue(remember.exists)
        XCTAssertFalse(remember.isEnabled, "no passcode on the test device: Remember is off and dimmed")
        attach("sign in")
        connect.tap()
        if springboard.buttons["Allow"].waitForExistence(timeout: 3) { springboard.buttons["Allow"].tap() }

        let badge = app.buttons["screen.badge"]
        let handle = app.buttons["screen.handle"]
        let connected = NSPredicate { _, _ in badge.exists || handle.exists }
        XCTAssertEqual(XCTWaiter().wait(for: [expectation(for: connected, evaluatedWith: nil)], timeout: 90), .completed)
        assertNoOfferToSaveThePassword(app, springboard)
        if !badge.exists { handle.tap() }
        XCTAssertTrue(badge.waitForExistence(timeout: 5))
        XCTAssertTrue((badge.value as? String ?? "").hasPrefix("High Performance"), badge.debugDescription)
        attach("the Mac's screen")

        // Q10: back within 60 s resumes the same session.
        XCUIDevice.shared.press(.home)
        sleep(5)
        app.activate()
        XCTAssertEqual(XCTWaiter().wait(for: [expectation(for: connected, evaluatedWith: nil)], timeout: 10), .completed, "back within 60 s: the picture again")
        XCTAssertFalse(name.exists, "no sign-in within 60 s")
        attach("back after 5 s")
        // Later than 60 s it reconnects behind Face ID; nothing is saved here, so it asks for the password.
        XCUIDevice.shared.press(.home)
        sleep(65)
        app.activate()
        XCTAssertTrue(name.waitForExistence(timeout: 20), "back after 65 s: sign in again")
        attach("back after 65 s")
        // Sign in again (nothing saved on this device), then Done ends on Settings.
        tapWhenTappable(connect, "Connect")
        XCTAssertEqual(XCTWaiter().wait(for: [expectation(for: connected, evaluatedWith: nil)], timeout: 90), .completed)
        assertNoOfferToSaveThePassword(app, springboard)
        if !app.buttons["screen.done"].exists { handle.tap() }
        tapWhenTappable(app.buttons["screen.done"], "Done")
        XCTAssertTrue(row.waitForExistence(timeout: 15), "Done goes back to Settings")
        attach("back on Settings")
    }

    /// The Mac password stays on this device: iOS never offers to save it to Passwords.
    private func assertNoOfferToSaveThePassword(_ app: XCUIApplication, _ springboard: XCUIApplication) {
        for owner in [app, springboard] {
            XCTAssertFalse(owner.buttons["Not Now"].waitForExistence(timeout: 3), "iOS offered to save the Mac password")
        }
    }

    private func attach(_ name: String) {
        let shot = XCTAttachment(screenshot: XCUIScreen.main.screenshot())
        shot.name = name
        shot.lifetime = .keepAlways
        add(shot)
    }
}
