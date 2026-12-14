import XCTest

/// Opt-in, iPad only: a real Mac's screen in its own window (design PR 11,
/// board 6). Skipped unless TEST_RUNNER_SHEEPDOG_SCREEN_TEST_HOST, _ACCOUNT
/// and _PASSWORD are set; the password is read from the Mac's Keychain at run
/// time, never stored. Proves the window connects in High Performance, the
/// Mac's display follows rotation and window resizes with one display change
/// each and no second connect, touch and the Mac keys reach the Mac, and
/// Done closes the window.
final class ScreenIPadWindowUITests: XCTestCase {
    private let app = XCUIApplication()
    private var badge: XCUIElement { app.buttons["screen.badge"] }
    private var handle: XCUIElement { app.buttons["screen.handle"] }

    func testTheMacScreenOpensInItsOwnWindowAndFollowsItsSize() throws {
        let environment = ProcessInfo.processInfo.environment
        let keys = ["SHEEPDOG_SCREEN_TEST_HOST", "SHEEPDOG_SCREEN_TEST_ACCOUNT", "SHEEPDOG_SCREEN_TEST_PASSWORD"]
        guard keys.allSatisfy({ environment[$0]?.isEmpty == false }) else {
            throw XCTSkip("Set TEST_RUNNER_SHEEPDOG_SCREEN_TEST_HOST, _ACCOUNT and _PASSWORD to run against a real Mac.")
        }
        guard UIDevice.current.userInterfaceIdiom == .pad else { throw XCTSkip("iPad only.") }
        // TEST_RUNNER_SHEEPDOG_SCREEN_TEST_START=portrait connects in portrait and rotates to landscape.
        let start: UIDeviceOrientation = environment["SHEEPDOG_SCREEN_TEST_START"] == "portrait" ? .portrait : .landscapeLeft
        let turned: UIDeviceOrientation = start == .portrait ? .landscapeLeft : .portrait
        XCUIDevice.shared.orientation = start
        app.launchArguments += ["-sheepdogNoAnimations"]
        for key in keys { app.launchEnvironment[key] = environment[key] }
        app.launch()
        let allow = XCUIApplication(bundleIdentifier: "com.apple.springboard").buttons["Allow"]
        // iPadOS restores the last run's screen window, with no password: it says the session ended.
        let leftover = app.buttons["screen.window.close"]
        if leftover.waitForExistence(timeout: 5) {
            attach("restored window")
            leftover.tap()
            // In full-screen windowing the launcher window is now hidden: start again.
            app.terminate()
            app.launch()
        }
        XCTAssertTrue(app.buttons["screen.test.openWindow"].waitForExistence(timeout: 10))
        app.buttons["screen.test.openWindow"].tap()
        if allow.waitForExistence(timeout: 5) { allow.tap() }

        let connected = NSPredicate { [self] _, _ in badge.exists || handle.exists }
        XCTAssertEqual(XCTWaiter().wait(for: [expectation(for: connected, evaluatedWith: nil)], timeout: 90), .completed)
        let landscape = badgeLabel()
        XCTAssertTrue(landscape.hasPrefix("High Performance, "), landscape)
        attach("connected: \(landscape)")
        attachText("windows", "\(app.windows.count) windows\n" + app.debugDescription)

        // Touch: a tap at the top left moves the Mac's pointer there (a menu opens when the Mac is unlocked).
        XCTAssertTrue(handle.waitForExistence(timeout: 10))
        let picture = app.windows.element(boundBy: app.windows.count - 1)
        picture.coordinate(withNormalizedOffset: CGVector(dx: 0.02, dy: 0.02)).withOffset(CGVector(dx: 6, dy: 8)).tap()
        sleep(2)
        attach("tapped the menu bar")
        handle.tap()
        app.buttons["screen.keyboard"].tap()
        let escape = app.buttons["screen.key.Escape"]
        XCTAssertTrue(escape.waitForExistence(timeout: 10))
        attach("keyboard")
        // The Mac keys sit on the keyboard, not at the top of the window.
        let bar = app.otherElements["screen.keyBar"].frame
        XCTAssertGreaterThan(bar.minY, 200, "key bar at \(bar)")
        // Keys: one letter into whatever has focus on the Mac, then Delete takes it back. Never Return.
        app.typeText("a")
        sleep(1)
        attach("typed a")
        app.typeText(XCUIKeyboardKey.delete.rawValue)
        escape.tap()
        sleep(1)
        attach("after Delete and Escape")
        if !app.buttons["screen.keyboard"].exists { handle.tap() }
        app.buttons["screen.keyboard"].tap()
        sleep(2)

        // Rotation: one display change each way, the same session.
        // The launcher window lists the screen log lines (hidden behind this one in full-screen windowing).
        let log = app.staticTexts["screen.test.log"]
        let calls = log.label.components(separatedBy: " ask=").count - 1
        XCUIDevice.shared.orientation = turned
        XCTAssertTrue(waitForLog(log, "screen sizer call=\(calls + 1) "), log.label)
        XCTAssertTrue(waitForLog(log, "call=\(calls + 1) done", or: "call=\(calls + 1) failed", timeout: 40), log.label)
        sleep(2)
        let portrait = badgeLabel()
        attach("turned: \(portrait)")
        let turnApplied = log.label.contains("call=\(calls + 1) done")
        XCUIDevice.shared.orientation = start
        // After a refused change the Mac still has the first display: turning back asks for nothing.
        if turnApplied {
            XCTAssertTrue(waitForLog(log, "call=\(calls + 2) done", or: "call=\(calls + 2) failed", timeout: 40), log.label)
        }
        sleep(2)
        let back = badgeLabel()
        attach("back: \(back)")
        XCTAssertNotEqual(portrait, landscape, "the Mac's display follows rotation")
        XCTAssertEqual(back, landscape)
        sleep(3)
        XCTAssertFalse(app.descendants(matching: .any)["screen.ended"].exists, "the session outlives the rotations")
        XCTAssertEqual(log.label.components(separatedBy: " ask=").count - 1, calls + (turnApplied ? 2 : 1),
                       "one display change per rotation: \(log.label)")
        attachText("screen log", log.label)
        attachText("windows after rotation", "\(app.windows.count) windows\n" + app.debugDescription)
        XCTAssertEqual(log.label.components(separatedBy: "screen connected").count - 1, 1, "one connect, no reconnect")

        // Done ends the session and closes the window.
        if !app.buttons["screen.done"].exists { handle.tap() }
        app.buttons["screen.done"].tap()
        XCTAssertTrue(badge.waitForNonExistence(timeout: 10))
        XCTAssertFalse(handle.exists)
        sleep(2)
        attach("after Done")
    }

    private func waitForLog(_ log: XCUIElement, _ text: String, or other: String? = nil, timeout: Double = 15) -> Bool {
        let found = NSPredicate { _, _ in log.label.contains(text) || other.map { log.label.contains($0) } == true }
        return XCTWaiter().wait(for: [expectation(for: found, evaluatedWith: nil)], timeout: timeout) == .completed
    }

    /// The mode badge's label, once the codec is in it.
    private func badgeLabel() -> String {
        var label = ""
        for _ in 0..<20 where !(label.contains("HEVC") || label.contains("H.264")) {
            if !badge.exists, handle.exists { handle.tap() }
            label = badge.exists ? badge.label : ""
            if !label.contains("HEVC"), !label.contains("H.264") { sleep(1) }
        }
        return label
    }

    private func attach(_ name: String) {
        let shot = XCTAttachment(screenshot: XCUIScreen.main.screenshot())
        shot.name = name
        shot.lifetime = .keepAlways
        add(shot)
    }

    private func attachText(_ name: String, _ text: String) {
        let item = XCTAttachment(string: text)
        item.name = name
        item.lifetime = .keepAlways
        add(item)
    }
}
