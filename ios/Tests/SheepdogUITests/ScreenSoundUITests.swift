import XCTest

/// Opt-in: Mac sound against a real Mac on a device (design-sound-clipboard,
/// Revision 1 M4 steps 2 and 3). Skipped unless TEST_RUNNER_SHEEPDOG_SCREEN_TEST_HOST,
/// _ACCOUNT and _PASSWORD are set; the run script reads the password from the
/// Mac's Keychain at run time and plays a sound on the Mac in a loop.
///
/// Turns Mac sound on, off and on again, holds it with the launcher's stand-in
/// voice (`screen.test.holdVoice`), and leaves the app and comes back. Every
/// wait is for a log line or an element, never a sleep, except a 2 s window of
/// sound: the player logs its counts only when it stops, so there is no lasting
/// state to wait for. The Mac streams frames even in silence, so the counts
/// prove the stream, not what you hear.
final class ScreenSoundUITests: XCTestCase {
    private let app = XCUIApplication(bundleIdentifier: sheepdogBundleID)
    private let env = ProcessInfo.processInfo.environment
    private var badge: XCUIElement { app.buttons["screen.badge"] }
    private var handle: XCUIElement { app.buttons["screen.handle"] }
    private var log: XCUIElement { app.staticTexts["screen.test.log"] }
    private var sound: XCUIElement { app.buttons["screen.sound"] }
    private var isPad: Bool { UIDevice.current.userInterfaceIdiom == .pad }

    func testMacSoundOnARealMac() throws {
        let keys = ["SHEEPDOG_SCREEN_TEST_HOST", "SHEEPDOG_SCREEN_TEST_ACCOUNT", "SHEEPDOG_SCREEN_TEST_PASSWORD"]
        guard keys.allSatisfy({ env[$0]?.isEmpty == false }) else {
            throw XCTSkip("Set TEST_RUNNER_SHEEPDOG_SCREEN_TEST_HOST, _ACCOUNT and _PASSWORD to run against a real Mac.")
        }
        XCUIDevice.shared.orientation = .portrait
        connect()
        XCTAssertTrue(waitForLog("screen sound=off", count: 1, timeout: 10), "off at each connect")

        // On, about 2 s of Mac sound (about 200 frames), off, on again.
        toggleSound()
        XCTAssertTrue(waitForLog("screen sound=on", count: 1, timeout: 10))
        sleep(2)
        attach("sound on")
        toggleSound()
        XCTAssertTrue(waitForLog("screen sound chunks=", count: 1, timeout: 10), "the player's counts at its stop")
        let counts = try XCTUnwrap(log.label.components(separatedBy: "screen sound chunks=").dropFirst().first)
        XCTAssertGreaterThan(Int(counts.prefix { $0 != "/" }) ?? 0, 0, "the player scheduled Mac sound")
        XCTAssertTrue(waitForLog("screen sound=off", count: 2, timeout: 10))
        toggleSound()
        XCTAssertTrue(waitForLog("screen sound=on", count: 2, timeout: 10))

        // A voice takes the audio session: Mac sound stops, and the menu says why.
        let hold = app.buttons["screen.test.holdVoice"]
        XCTAssertTrue(hold.waitForExistence(timeout: 5))
        tapWhenTappable(hold, "the stand-in voice")
        XCTAssertTrue(waitForLog("screen sound=held-voice", count: 1, timeout: 10))
        showToolbar()
        tapWhenTappable(app.buttons["screen.more"], "More")
        XCTAssertTrue(sound.waitForExistence(timeout: 5))
        XCTAssertTrue(sound.label.contains("off while the voice is on"), sound.label)
        XCTAssertFalse(sound.isEnabled, "nobody can turn it on under the voice")
        attach("held by the voice")
        // Leaving the app closes the menu without a tap that could reach the Mac;
        // still held, so no background line.
        XCUIDevice.shared.press(.home)
        XCTAssertTrue(app.wait(for: .runningBackground, timeout: 10))
        app.activate()
        XCTAssertTrue(sound.waitForNonExistence(timeout: 10))
        tapWhenTappable(hold, "the stand-in voice")
        XCTAssertTrue(waitForLog("screen sound=on", count: 3, timeout: 10), "back by itself when the voice ends")

        // The background: no sound, then a fresh player.
        XCUIDevice.shared.press(.home)
        XCTAssertTrue(app.wait(for: .runningBackground, timeout: 10))
        app.activate()
        XCTAssertTrue(waitForLog("screen sound=held-background", count: 1, timeout: 20))
        XCTAssertTrue(waitForLog("screen sound=on", count: 4, timeout: 30))
        let lines = log.label.split(separator: "\n").filter { $0.contains("screen sound") }.joined(separator: "\n")
        attachText("sound log", lines)
        print("SOUND LOG BEGIN\n\(lines)\nSOUND LOG END")
        showToolbar()
        tapWhenTappable(app.buttons["screen.done"], "Done")
    }

    private func connect() {
        app.terminate()
        app.launchArguments = ["-sheepdogNoAnimations"]
        if env["SHEEPDOG_SOUND_LARGE_TEXT"] == "1" {   // the long menu title at the largest text size
            app.launchArguments += ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"]
        }
        for key in ["SHEEPDOG_SCREEN_TEST_HOST", "SHEEPDOG_SCREEN_TEST_ACCOUNT", "SHEEPDOG_SCREEN_TEST_PASSWORD", "SHEEPDOG_SCREEN_TEST_UNLOCK"] {
            app.launchEnvironment[key] = env[key]
        }
        app.launchEnvironment["SHEEPDOG_SCREEN_TEST_COMPUTER"] = "sound-test"
        app.launchEnvironment["SHEEPDOG_SCREEN_TEST_HOLD_VOICE"] = "1"
        app.launch()
        if isPad {
            // iPadOS restores the last run's screen window, with no password: close it and start again.
            let leftover = app.buttons["screen.window.close"]
            if leftover.waitForExistence(timeout: 5) {
                leftover.tap()
                app.terminate()
                app.launch()
            }
            tapWhenTappable(app.buttons["screen.test.openWindow"], "Open the screen window")
        }
        let allow = XCUIApplication(bundleIdentifier: "com.apple.springboard").buttons["Allow"]
        if allow.waitForExistence(timeout: 5) { allow.tap() }
        let connected = NSPredicate { [self] _, _ in badge.exists || handle.exists }
        XCTAssertEqual(XCTWaiter().wait(for: [expectation(for: connected, evaluatedWith: nil)], timeout: 90), .completed)
        // A Mac whose displays sleep sends no picture: wake them first.
        let asleep = app.buttons["screen.asleep"]
        if asleep.waitForExistence(timeout: 3) {
            tapWhenTappable(asleep, "the asleep note")
            XCTAssertTrue(asleep.waitForNonExistence(timeout: 15), "the Mac's displays woke")
        }
    }

    private func toggleSound() {
        showToolbar()
        tapMenuItem(app, menu: "screen.more", item: "screen.sound")
    }

    private func showToolbar() {
        if badge.exists, badge.isHittable { return }
        XCTAssertTrue(handle.waitForExistence(timeout: 8), "the toolbar hides 4 s after the last touch")
        tapWhenTappable(handle, "the toolbar's handle")
        XCTAssertTrue(badge.waitForExistence(timeout: 5))
    }

    private func waitForLog(_ text: String, count: Int, timeout: Double) -> Bool {
        let found = NSPredicate { [self] _, _ in log.label.components(separatedBy: text).count - 1 >= count }
        return XCTWaiter().wait(for: [expectation(for: found, evaluatedWith: nil)], timeout: timeout) == .completed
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
