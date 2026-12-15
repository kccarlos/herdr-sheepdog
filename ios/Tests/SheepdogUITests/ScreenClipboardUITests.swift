import XCTest

/// Opt-in: Paste to Mac and Copy from Mac against a real Mac on a device
/// (design-sound-clipboard, Revision 1 M4 steps 4 to 7, Revision 2 N2).
/// Skipped unless TEST_RUNNER_SHEEPDOG_SCREEN_TEST_HOST, _ACCOUNT and _PASSWORD
/// are set. The run script opens a plain-text document holding B in TextEdit and,
/// once the app has signed in at the Mac's lock screen, brings TextEdit to the
/// front and puts C on the Mac's clipboard. Through the session this test then
/// presses the Mac's own ⌘V at the end (C; the end is ⌘A then →), copies all on the Mac (B C) and
/// copies that to the device with Copy from Mac, types x and copies only x on the
/// Mac, and pastes the device's text (B C) at the end with Paste to Mac, then
/// ⌘S. The script reads the file (B C x B C) and the Mac's clipboard (B C). The
/// test runner cannot write the device's clipboard (iOS refuses a process in the
/// background), so the device's text comes from Copy from Mac. Every wait is for
/// an element or a log line, never a sleep.
final class ScreenClipboardUITests: XCTestCase {
    private let app = XCUIApplication()
    private let env = ProcessInfo.processInfo.environment
    private var badge: XCUIElement { app.buttons["screen.badge"] }
    private var handle: XCUIElement { app.buttons["screen.handle"] }
    private var log: XCUIElement { app.staticTexts["screen.test.log"] }
    private var bar: XCUIElement { app.buttons["screen.key.more"] }
    private var isPad: Bool { UIDevice.current.userInterfaceIdiom == .pad }

    func testPasteToMacAndCopyFromMacOnARealMac() throws {
        let keys = ["SHEEPDOG_SCREEN_TEST_HOST", "SHEEPDOG_SCREEN_TEST_ACCOUNT", "SHEEPDOG_SCREEN_TEST_PASSWORD"]
        guard keys.allSatisfy({ env[$0]?.isEmpty == false }) else {
            throw XCTSkip("Set TEST_RUNNER_SHEEPDOG_SCREEN_TEST_HOST, _ACCOUNT and _PASSWORD to run against a real Mac.")
        }
        XCUIDevice.shared.orientation = .portrait
        connect()
        // The script's C, copied on the Mac once TextEdit is in front.
        XCTAssertTrue(waitForLog("screen clipboard offer=", count: 1, timeout: 60), "the Mac announced C")

        // M5: with wantsClipboard on, the Mac's own ⌘V still pastes its own clipboard (C).
        endOfDocument()
        inSheet { tapWhenTappable(reveal(app.buttons["screen.shortcut.editing.paste"]), "Paste on the Mac") }
        attach("after the Mac's own paste")

        // V4 in band: ⌘A, ⌘C on the Mac; Copy from Mac only after a newer offer.
        commandThen { app.keyboards.keys["a"].tap() }
        copyOnTheMac(closing: false)
        tapWhenTappable(reveal(app.buttons["screen.clipboard.copy"]), "Copy from Mac")
        XCTAssertTrue(waitForLog("screen clipboard outcome=copied", count: 1, timeout: 90))
        attach("copied from the Mac")
        tapWhenTappable(app.buttons["screen.moreKeys.done"], "Done")

        // The Mac's clipboard becomes x: a paste that raced ⌘V would show x, not B C.
        endOfDocument()
        app.keyboards.keys["x"].tap()
        latched(app.buttons["screen.key.Shift"]) { tapWhenTappable(app.buttons["screen.key.Left arrow"], "←") }
        copyOnTheMac(closing: true)

        // V3: Paste to Mac at the end, with no Allow Paste question.
        endOfDocument()
        openSheet()
        tapWhenTappable(reveal(app.buttons["screen.clipboard.paste"]), "Paste to Mac")
        let springboard = XCUIApplication(bundleIdentifier: "com.apple.springboard")
        XCTAssertFalse(springboard.buttons["Allow Paste"].waitForExistence(timeout: 2), "no Allow Paste question")
        XCTAssertTrue(waitForLog("screen clipboard outcome=", count: 2, timeout: 60), "an outcome for Paste to Mac")
        XCTAssertTrue(waitForLog("screen clipboard outcome=pasted", count: 1, timeout: 5), "pasted, not only on the Mac's clipboard")
        attach("pasted")

        commandThen { app.keyboards.keys["s"].tap() }
        let lines = log.label.split(separator: "\n").filter { $0.contains("screen clipboard") }.joined(separator: "\n")
        print("CLIP LOG BEGIN\n\(lines)\nCLIP LOG END")
        attach("saved")
    }

    /// Opt-in memory run (S9): the run script puts a picture alone on the Mac's clipboard
    /// once the app has signed in. Copy from Mac fetches every flavour before it can
    /// look for text (L2): it says the clipboard has no text, and the app's memory
    /// during the fetch is measured.
    func testCopyFromMacWithAPictureOnly() throws {
        let keys = ["SHEEPDOG_SCREEN_TEST_HOST", "SHEEPDOG_SCREEN_TEST_ACCOUNT", "SHEEPDOG_SCREEN_TEST_PASSWORD"]
        guard keys.allSatisfy({ env[$0]?.isEmpty == false }), env["SHEEPDOG_CLIP_PICTURE"] == "1" else {
            throw XCTSkip("Set TEST_RUNNER_SHEEPDOG_CLIP_PICTURE=1 and the real-Mac variables for the memory run.")
        }
        XCUIDevice.shared.orientation = .portrait
        connect()
        XCTAssertTrue(waitForLog("screen clipboard offer=", count: 1, timeout: 60), "the Mac announced the picture")
        openSheet()
        let options = XCTMeasureOptions()
        options.iterationCount = 1
        measure(metrics: [XCTMemoryMetric(application: app)], options: options) {
            tapWhenTappable(reveal(app.buttons["screen.clipboard.copy"]), "Copy from Mac")
            XCTAssertTrue(waitForLog("screen clipboard outcome=", count: 1, timeout: 90), "an outcome for Copy from Mac")
        }
        XCTAssertTrue(waitForLog("screen clipboard outcome=noText", count: 1, timeout: 1), log.label)
        XCTAssertTrue(app.staticTexts["screen.clipboard.footer"].label.contains("has no text"))
        attach("a picture only")
        let lines = log.label.split(separator: "\n").filter { $0.contains("screen clipboard") }.joined(separator: "\n")
        print("CLIP LOG BEGIN\n\(lines)\nCLIP LOG END")
    }

    /// ⌘C through the sheet's "Copy on the Mac", then waits for the Mac to announce a newer clipboard.
    private func copyOnTheMac(closing: Bool) {
        let before = offers().last ?? 0
        inSheet(closing: closing) { tapWhenTappable(reveal(app.buttons["screen.shortcut.editing.copy"]), "Copy on the Mac") }
        let newer = NSPredicate { [self] _, _ in (offers().last ?? 0) > before }
        XCTAssertEqual(XCTWaiter().wait(for: [expectation(for: newer, evaluatedWith: nil)], timeout: 20), .completed, "the Mac announced the copy")
    }

    /// ⌘A, then →: the caret at the end of the document (⌘→ ends only the wrapped line).
    private func endOfDocument() {
        commandThen { app.keyboards.keys["a"].tap() }
        tapWhenTappable(app.buttons["screen.key.Right arrow"], "→")
    }

    private func commandThen(_ key: () -> Void) {
        showKeyBar()
        latched(app.buttons["screen.key.Command"], key)
    }

    /// Latches a modifier in the key bar, waits for the latch, presses the next key, waits for the release.
    private func latched(_ modifier: XCUIElement, _ key: () -> Void) {
        tapWhenTappable(modifier, modifier.identifier)
        let latched = NSPredicate(format: "label CONTAINS 'latched'")
        XCTAssertEqual(XCTWaiter().wait(for: [expectation(for: latched, evaluatedWith: modifier)], timeout: 5), .completed)
        key()
        let released = NSPredicate(format: "NOT (label CONTAINS 'latched')")
        XCTAssertEqual(XCTWaiter().wait(for: [expectation(for: released, evaluatedWith: modifier)], timeout: 5), .completed)
    }

    /// The sheet opens at half height: the shortcuts below the Clipboard rows need a swipe.
    private func reveal(_ element: XCUIElement) -> XCUIElement {
        for _ in 0..<3 where !(element.exists && element.isHittable) { app.collectionViews.firstMatch.swipeUp() }
        return element
    }

    private func inSheet(closing: Bool = true, _ action: () -> Void) {
        openSheet()
        action()
        if closing { tapWhenTappable(app.buttons["screen.moreKeys.done"], "Done") }
    }

    private func openSheet() {
        showKeyBar()
        tapWhenTappable(bar, "More Mac keys")
        XCTAssertTrue(app.navigationBars["Mac keys"].waitForExistence(timeout: 5))
    }

    /// The bar rides on the keyboard; a sheet can take the keyboard away.
    private func showKeyBar() {
        guard app.navigationBars["Mac keys"].exists || !bar.waitForExistence(timeout: 2) else { return }
        for _ in 0..<2 where !bar.exists {
            showToolbar()
            tapWhenTappable(app.buttons["screen.keyboard"], "Keyboard")
            _ = bar.waitForExistence(timeout: 5)
        }
        XCTAssertTrue(bar.exists, "the Mac key bar")
    }

    private func offers() -> [Int] {
        log.label.split(separator: "\n").compactMap { line in
            line.hasPrefix("screen clipboard offer=") ? Int(line.dropFirst("screen clipboard offer=".count)) : nil
        }
    }

    private func connect() {
        app.terminate()
        app.launchArguments = ["-sheepdogNoAnimations"]
        for key in ["SHEEPDOG_SCREEN_TEST_HOST", "SHEEPDOG_SCREEN_TEST_ACCOUNT", "SHEEPDOG_SCREEN_TEST_PASSWORD", "SHEEPDOG_SCREEN_TEST_UNLOCK"] {
            app.launchEnvironment[key] = env[key]
        }
        app.launchEnvironment["SHEEPDOG_SCREEN_TEST_COMPUTER"] = "clipboard-test"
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
        let asleep = app.buttons["screen.asleep"]
        if asleep.waitForExistence(timeout: 3) {
            tapWhenTappable(asleep, "the asleep note")
            XCTAssertTrue(asleep.waitForNonExistence(timeout: 15), "the Mac's displays woke")
        }
        // The app signs in at the Mac's lock screen; TextEdit is in front after it.
        XCTAssertTrue(waitForLog("screen test: signed in at the lock screen", count: 1, timeout: 30) || env["SHEEPDOG_SCREEN_TEST_UNLOCK"]?.isEmpty != false)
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
}
