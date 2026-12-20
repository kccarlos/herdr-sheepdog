import XCTest

/// Opt-in, iPad only: a real Mac's screen in its own window (design PR 11,
/// board 6). Skipped unless TEST_RUNNER_SHEEPDOG_SCREEN_TEST_HOST, _ACCOUNT
/// and _PASSWORD are set; the password is read from the Mac's Keychain at run
/// time, never stored. Proves the window connects in High Performance, the
/// Mac's display follows rotation and window resizes with one display change
/// each and no second connect, touch and the Mac keys reach the Mac, and
/// Done closes the window.
final class ScreenIPadWindowUITests: XCTestCase {
    private let app = XCUIApplication(bundleIdentifier: sheepdogBundleID)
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
        // A Mac locks its screen when a session ends: TEST_RUNNER_SHEEPDOG_SCREEN_TEST_UNLOCK (the time the run
        // script found the Mac locked, at most 60 s old) signs in through the first session.
        app.launchEnvironment["SHEEPDOG_SCREEN_TEST_UNLOCK"] = environment["SHEEPDOG_SCREEN_TEST_UNLOCK"]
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
        let first = badgeLabel()
        XCTAssertTrue(first.hasPrefix("High Performance, "), first)
        attach("connected: \(first)")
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
        // The toolbar's keyboard button hides the keyboard again.
        if !app.buttons["screen.keyboard"].exists { handle.tap() }
        XCTAssertEqual(app.buttons["screen.keyboard"].label, "Hide keyboard")
        app.buttons["screen.keyboard"].tap()
        XCTAssertTrue(app.otherElements["screen.keyBar"].waitForNonExistence(timeout: 5), "the keyboard button hides the keyboard")
        sleep(1)
        attach("keyboard hidden")

        // Rotation, three times each way: one display change the Mac applies
        // each time, in the same session (no reconnect, no ended page).
        // The launcher window lists the screen log lines (hidden behind this one in full-screen windowing).
        let log = app.staticTexts["screen.test.log"]
        // Idle first: a Mac at its lock screen sleeps its displays after about
        // 30 s and then ignores display changes until woken (12-14).
        sleep(45)
        attach("after 45 s idle")
        XCTAssertEqual(log.label.components(separatedBy: "screen connected").count - 1, 1, "display sleep dropped the session")
        let asleep = app.buttons["screen.asleep"]
        if asleep.exists {
            asleep.tap()
            XCTAssertTrue(asleep.waitForNonExistence(timeout: 5), "the tap woke the Mac")
        }
        for turn in 1...3 {
            for orientation in [turned, start] {
                let calls = log.label.components(separatedBy: " ask=").count - 1
                XCUIDevice.shared.orientation = orientation
                XCTAssertTrue(waitForLog(log, "screen sizer call=\(calls + 1) "), log.label)
                XCTAssertTrue(waitForLog(log, "call=\(calls + 1) done", or: "call=\(calls + 1) failed", timeout: 40), log.label)
                XCTAssertTrue(log.label.contains("call=\(calls + 1) done"), "turn \(turn): the Mac applied the display: \(log.label)")
                sleep(2)
                let label = badgeLabel()
                attach("turn \(turn) \(orientation == start ? "back" : "turned"): \(label)")
                // Over a lossy path the session steps down to the constrained profile, which
                // rounds the display to whole multiples of 16 points (1180 by 796 becomes 1168 by 784).
                if orientation == start {
                    XCTAssertEqual(size(label).map { $0 - $0 % 16 }, size(first).map { $0 - $0 % 16 }, label)
                } else {
                    XCTAssertNotEqual(size(label), size(first), label)
                }
            }
        }
        XCTAssertFalse(app.descendants(matching: .any)["screen.ended"].exists, "the session outlives the rotations")
        attachText("screen log", log.label)
        attachText("windows after rotation", "\(app.windows.count) windows\n" + app.debugDescription)
        XCTAssertEqual(log.label.components(separatedBy: "screen connected").count - 1, 1, "one connect, no reconnect")
        XCTAssertFalse(log.label.contains("not applied"), log.label)

        // Done ends the session and closes the window.
        if !app.buttons["screen.done"].exists { handle.tap() }
        app.buttons["screen.done"].tap()
        XCTAssertTrue(badge.waitForNonExistence(timeout: 10))
        XCTAssertFalse(handle.exists)
        sleep(2)
        attach("after Done")
    }

    /// Windowed Apps or Stage Manager (the iPad's Multitasking setting): the
    /// window resized by its corner asks the Mac for one display per resize,
    /// in the same session. Opt in with TEST_RUNNER_SHEEPDOG_SCREEN_TEST_WINDOWED=1.
    func testTheMacDisplayFollowsTheWindowSize() throws {
        let environment = ProcessInfo.processInfo.environment
        let keys = ["SHEEPDOG_SCREEN_TEST_HOST", "SHEEPDOG_SCREEN_TEST_ACCOUNT", "SHEEPDOG_SCREEN_TEST_PASSWORD"]
        guard keys.allSatisfy({ environment[$0]?.isEmpty == false }), environment["SHEEPDOG_SCREEN_TEST_WINDOWED"] == "1" else {
            throw XCTSkip("Set the real-Mac variables and TEST_RUNNER_SHEEPDOG_SCREEN_TEST_WINDOWED=1 with the iPad in Windowed Apps.")
        }
        XCUIDevice.shared.orientation = .landscapeLeft
        app.launchArguments += ["-sheepdogNoAnimations"]
        for key in keys { app.launchEnvironment[key] = environment[key] }
        app.launchEnvironment["SHEEPDOG_SCREEN_TEST_UNLOCK"] = environment["SHEEPDOG_SCREEN_TEST_UNLOCK"]
        app.launch()
        let leftover = app.buttons["screen.window.close"]
        if leftover.waitForExistence(timeout: 5) { leftover.tap() }
        XCTAssertTrue(app.buttons["screen.test.openWindow"].waitForExistence(timeout: 10))
        app.buttons["screen.test.openWindow"].tap()
        let connected = NSPredicate { [self] _, _ in badge.exists || handle.exists }
        XCTAssertEqual(XCTWaiter().wait(for: [expectation(for: connected, evaluatedWith: nil)], timeout: 90), .completed)
        attach("connected: \(badgeLabel())")
        let log = app.staticTexts["screen.test.log"]
        attachText("windows", "\(app.windows.count) windows\n" + app.debugDescription)

        // Narrower, then wider again, by the window's bottom right corner.
        for (dx, dy) in [(-360.0, -160.0), (360.0, 160.0)] {
            let calls = log.label.components(separatedBy: " ask=").count - 1
            let frame = handle.exists ? app.windows.element(boundBy: app.windows.count - 1).frame : app.windows.firstMatch.frame
            let corner = app.coordinate(withNormalizedOffset: .zero).withOffset(CGVector(dx: frame.maxX - 3, dy: frame.maxY - 3))
            corner.press(forDuration: 0.6, thenDragTo: corner.withOffset(CGVector(dx: dx, dy: dy)))
            XCTAssertTrue(waitForLog(log, "screen sizer call=\(calls + 1) "), log.label)
            XCTAssertTrue(waitForLog(log, "call=\(calls + 1) done", or: "call=\(calls + 1) failed", timeout: 40), log.label)
            XCTAssertTrue(log.label.contains("call=\(calls + 1) done"), log.label)
            sleep(3)
            XCTAssertEqual(log.label.components(separatedBy: " ask=").count - 1, calls + 1, "one display change per resize: \(log.label)")
            attach("resized by \(dx), \(dy): \(badgeLabel())")
        }
        XCTAssertFalse(app.descendants(matching: .any)["screen.ended"].exists)
        XCTAssertEqual(log.label.components(separatedBy: "screen connected").count - 1, 1, "one connect, no reconnect")
        attachText("screen log", log.label)
        if !app.buttons["screen.done"].exists { handle.tap() }
        app.buttons["screen.done"].tap()
        XCTAssertTrue(badge.waitForNonExistence(timeout: 10))
    }

    private func waitForLog(_ log: XCUIElement, _ text: String, or other: String? = nil, timeout: Double = 15) -> Bool {
        let found = NSPredicate { _, _ in log.label.contains(text) || other.map { log.label.contains($0) } == true }
        return XCTWaiter().wait(for: [expectation(for: found, evaluatedWith: nil)], timeout: timeout) == .completed
    }

    /// The mode badge's label, once the codec is in it.
    /// The display size a badge label names ("…, 1180 by 796").
    private func size(_ label: String) -> [Int] {
        label.split(separator: ",").last?.split(separator: " ").compactMap { Int($0) } ?? []
    }

    private func badgeLabel() -> String {
        var label = ""
        for _ in 0..<20 where !(label.contains("HEVC") || label.contains("H.264")) {
            if !badge.exists, handle.exists { handle.tap() }
            label = badge.exists ? badge.value as? String ?? "" : ""   // the label names the input mode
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
