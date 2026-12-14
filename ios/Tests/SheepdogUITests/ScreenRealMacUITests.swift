import XCTest

/// Opt-in: a real Mac's screen on a device (design PR 6). Skipped unless
/// TEST_RUNNER_SHEEPDOG_SCREEN_TEST_HOST, _ACCOUNT and _PASSWORD are set;
/// the password is read from the Mac's Keychain at run time, never stored.
/// Proves the picture arrives in High Performance, the toolbar hides after
/// 4 s and comes back, and the Mac keys' ⋯ sheet stays when the bar goes.
final class ScreenRealMacUITests: XCTestCase {
    func testTheMacScreenShowsInHighPerformance() throws {
        let environment = ProcessInfo.processInfo.environment
        let keys = ["SHEEPDOG_SCREEN_TEST_HOST", "SHEEPDOG_SCREEN_TEST_ACCOUNT", "SHEEPDOG_SCREEN_TEST_PASSWORD"]
        guard keys.allSatisfy({ environment[$0]?.isEmpty == false }) else {
            throw XCTSkip("Set TEST_RUNNER_SHEEPDOG_SCREEN_TEST_HOST, _ACCOUNT and _PASSWORD to run against a real Mac.")
        }
        let app = XCUIApplication()
        app.launchArguments += ["-sheepdogNoAnimations"]
        for key in keys { app.launchEnvironment[key] = environment[key] }
        app.launch()
        let allow = XCUIApplication(bundleIdentifier: "com.apple.springboard").buttons["Allow"]
        if allow.waitForExistence(timeout: 5) { allow.tap() }

        let badge = app.buttons["screen.badge"]
        let handle = app.buttons["screen.handle"]
        // Connected: the toolbar, or its handle once the toolbar has hidden.
        let connected = NSPredicate { _, _ in badge.exists || handle.exists }
        XCTAssertEqual(XCTWaiter().wait(for: [expectation(for: connected, evaluatedWith: nil)], timeout: 90), .completed)
        // The codec comes with the first statistics, about a second in; the
        // toolbar may have hidden by then, so bring it back to read it.
        var label = ""
        for _ in 0..<20 where !(label.contains("HEVC") || label.contains("H.264")) {
            if !badge.exists, handle.exists { handle.tap() }
            label = badge.exists ? badge.label : ""
            if !label.contains("HEVC"), !label.contains("H.264") { sleep(1) }
        }
        XCTAssertTrue(label.hasPrefix("High Performance, "), label)
        XCTAssertTrue(label.contains("HEVC") || label.contains("H.264"), label)
        badge.tap()
        XCTAssertTrue(app.descendants(matching: .any)["screen.details"].waitForExistence(timeout: 3))
        attach("connected")

        // The toolbar hides 4 s after the last touch; the handle brings it back.
        XCTAssertTrue(handle.waitForExistence(timeout: 10))
        sleep(2)
        attach("toolbar hidden")
        handle.tap()
        XCTAssertTrue(badge.waitForExistence(timeout: 5))

        // Mac keys above the keyboard; the ⋯ sheet stays when the bar goes.
        app.buttons["screen.keyboard"].tap()
        let more = app.buttons["screen.key.more"]
        XCTAssertTrue(more.waitForExistence(timeout: 10))
        attach("keyboard")
        more.tap()
        let sheet = app.navigationBars["Mac keys"]
        XCTAssertTrue(sheet.waitForExistence(timeout: 5))
        sleep(2)
        XCTAssertTrue(sheet.exists, "the sheet must outlive the key bar")
        attach("Mac keys sheet")
        app.buttons["screen.moreKeys.done"].tap()

        if !app.buttons["screen.done"].exists { handle.tap() }
        app.buttons["screen.done"].tap()
        XCTAssertTrue(app.staticTexts["screen.test.status"].waitForExistence(timeout: 10))
    }

    private func attach(_ name: String) {
        let shot = XCTAttachment(screenshot: XCUIScreen.main.screenshot())
        shot.name = name
        shot.lifetime = .keepAlways
        add(shot)
    }

    /// iPhone: a Mac idle at its lock screen sleeps its displays after about
    /// 30 s. The session outlives that (no reconnect), a tap on the note wakes
    /// it, and rotating both ways changes the Mac's display each time.
    func testAnIdleSessionOutlivesTheMacsDisplaySleep() throws {
        let environment = ProcessInfo.processInfo.environment
        let keys = ["SHEEPDOG_SCREEN_TEST_HOST", "SHEEPDOG_SCREEN_TEST_ACCOUNT", "SHEEPDOG_SCREEN_TEST_PASSWORD"]
        guard keys.allSatisfy({ environment[$0]?.isEmpty == false }) else {
            throw XCTSkip("Set TEST_RUNNER_SHEEPDOG_SCREEN_TEST_HOST, _ACCOUNT and _PASSWORD to run against a real Mac.")
        }
        guard UIDevice.current.userInterfaceIdiom == .phone else { throw XCTSkip("iPhone only; the iPad test rotates its window.") }
        XCUIDevice.shared.orientation = .portrait
        let app = XCUIApplication()
        app.launchArguments += ["-sheepdogNoAnimations"]
        for key in keys { app.launchEnvironment[key] = environment[key] }
        app.launch()
        let allow = XCUIApplication(bundleIdentifier: "com.apple.springboard").buttons["Allow"]
        if allow.waitForExistence(timeout: 5) { allow.tap() }
        let badge = app.buttons["screen.badge"], handle = app.buttons["screen.handle"]
        let connected = NSPredicate { _, _ in badge.exists || handle.exists }
        XCTAssertEqual(XCTWaiter().wait(for: [expectation(for: connected, evaluatedWith: nil)], timeout: 90), .completed)
        let log = app.staticTexts["screen.test.log"]
        func connects() -> Int { log.label.components(separatedBy: "screen connected").count - 1 }
        XCTAssertEqual(connects(), 1, log.label)

        sleep(45)
        XCTAssertEqual(connects(), 1, "display sleep dropped the session: \(log.label)")
        let asleep = app.buttons["screen.asleep"]
        if asleep.exists {
            asleep.tap()
            XCTAssertTrue(asleep.waitForNonExistence(timeout: 5), "the tap woke the Mac")
        }
        app.windows.firstMatch.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).tap()
        for orientation in [UIDeviceOrientation.landscapeLeft, .portrait] {
            let calls = log.label.components(separatedBy: " ask=").count - 1
            XCUIDevice.shared.orientation = orientation
            let done = NSPredicate { _, _ in log.label.contains("call=\(calls + 1) done") || log.label.contains("call=\(calls + 1) failed") }
            XCTAssertEqual(XCTWaiter().wait(for: [expectation(for: done, evaluatedWith: nil)], timeout: 40), .completed, log.label)
            XCTAssertTrue(log.label.contains("call=\(calls + 1) done"), log.label)
        }
        let attachment = XCTAttachment(string: log.label)
        attachment.name = "screen log"
        attachment.lifetime = .keepAlways
        add(attachment)
        XCTAssertEqual(connects(), 1, "one connect, no reconnect")
        XCTAssertFalse(app.descendants(matching: .any)["screen.ended"].exists)
    }
}
