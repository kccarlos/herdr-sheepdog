import XCTest

/// Opt-in: Trackpad mode against a real Mac on a device (design-trackpad.md,
/// device checks D1–D5 and D10). Skipped unless TEST_RUNNER_SHEEPDOG_SCREEN_TEST_HOST,
/// _ACCOUNT and _PASSWORD are set; the password is read from the Mac's Keychain
/// at run time, never stored. A Mac locks when a session ends; with
/// TEST_RUNNER_SHEEPDOG_SCREEN_TEST_UNLOCK set to the time the run script found the Mac locked
/// (seconds since 1970), the app types it itself at the lock screen in its first session, never
/// XCUITest, which logs what it types. Only the first launch gets that token; the later ones
/// only check the badge, at whatever the Mac shows.
///
/// Switches to Trackpad through the badge menu, then moves, clicks,
/// right-clicks, scrolls, zooms and drags a window with synthesized fingers,
/// moves to the Dock with the keyboard up, rotates (iPad: resizes the window
/// when TEST_RUNNER_SHEEPDOG_SCREEN_TEST_WINDOWED=1), and checks the mode is kept for
/// one made-up Mac and not another across launches. What lands on the Mac is
/// judged by the screenshots; the screen log says how far the Mac's own
/// pointer was from ours whenever it reported one.
final class ScreenTrackpadUITests: XCTestCase {
    private let app = XCUIApplication()
    private let env = ProcessInfo.processInfo.environment
    private var badge: XCUIElement { app.buttons["screen.badge"] }
    private var handle: XCUIElement { app.buttons["screen.handle"] }
    private var log: XCUIElement { app.staticTexts["screen.test.log"] }
    private var isPad: Bool { UIDevice.current.userInterfaceIdiom == .pad }
    private var unlockGiven = false

    func testTrackpadModeOnARealMac() throws {
        let keys = ["SHEEPDOG_SCREEN_TEST_HOST", "SHEEPDOG_SCREEN_TEST_ACCOUNT", "SHEEPDOG_SCREEN_TEST_PASSWORD"]
        guard keys.allSatisfy({ env[$0]?.isEmpty == false }) else {
            throw XCTSkip("Set TEST_RUNNER_SHEEPDOG_SCREEN_TEST_HOST, _ACCOUNT and _PASSWORD to run against a real Mac.")
        }
        // Portrait: synthesized touches use portrait screen points, so a landscape iPad sent
        // some of them to the system's edge gestures.
        XCUIDevice.shared.orientation = .portrait
        connect(computer: "trackpad-test-a")
        if env["SHEEPDOG_SCREEN_TEST_UNLOCK"]?.isEmpty == false {
            XCTAssertTrue(log.label.contains("screen test: signed in"), "the run script's lock check came with the launch")
        }
        if modeName() == "Trackpad" { choose("screen.mode.touch") }   // an earlier run's leftover
        attach("touch: the default")

        choose("screen.mode.trackpad")   // waits for the hint
        attach("trackpad: hint and ring")
        XCTAssertEqual(modeName(), "Trackpad")

        // D2: the open menu keeps the toolbar past its 4 s.
        showToolbar()
        badge.tap()
        let details = app.buttons["screen.mode.details"]
        XCTAssertTrue(details.waitForExistence(timeout: 5))
        sleep(5)
        XCTAssertTrue(details.exists && badge.exists, "menu and toolbar stay while the menu is open")
        attach("menu open after 5 s")
        details.tap()
        XCTAssertTrue(app.descendants(matching: .any)["screen.details"].waitForExistence(timeout: 3))
        XCTAssertTrue(handle.waitForExistence(timeout: 10), "the toolbar hides again once the menu closed")
        // Closed without choosing (a tap outside it).
        showToolbar()
        badge.tap()
        XCTAssertTrue(details.waitForExistence(timeout: 5))
        app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.85)).tap()
        XCTAssertTrue(details.waitForNonExistence(timeout: 5))
        // SwiftUI does not say the menu closed then, so the toolbar goes when the hold (15 s) ends.
        XCTAssertTrue(handle.waitForExistence(timeout: 22), "a menu closed by a tap outside lets the toolbar hide")

        // D1: move. Fast strokes up-left slam the pointer into the top left corner (the Apple menu).
        for _ in 0..<3 { try stroke(from: (0.7, 0.7), to: (0.2, 0.2), seconds: 0.25) }
        attach("moved to the top left corner")
        try tap()
        sleep(1)
        attach("click: the Apple menu opens under the ring")
        try tap()
        sleep(1)
        // A slow stroke down and right: about a fifth of the screen.
        try stroke(from: (0.3, 0.3), to: (0.5, 0.5), seconds: 1.5)
        attach("moved slowly to the middle")
        try twoFingerTap()
        sleep(1)
        attach("two-finger tap: a context menu at the ring")
        try stroke(from: (0.5, 0.5), to: (0.42, 0.45), seconds: 0.6)   // out of the menu, up and left
        try tap()
        sleep(1)
        attach("menu closed")
        // Scroll: two fingers, at the pointer.
        for down in [true, false] {
            let (y0, y1) = down ? (0.7, 0.4) : (0.4, 0.7)
            try SynthesizedTouches.play([SynthesizedTouches.line(from: at(0.4, y0), to: at(0.4, y1), seconds: 0.6),
                                         SynthesizedTouches.line(from: at(0.6, y0), to: at(0.6, y1), seconds: 0.6)])
            sleep(2)
            attach("scrolled \(down ? "down" : "up")")
        }
        // Pinch: zooms this view around the pointer; a two-finger double tap fits again.
        try SynthesizedTouches.play([SynthesizedTouches.line(from: at(0.45, 0.6), to: at(0.25, 0.6), seconds: 0.5),
                                     SynthesizedTouches.line(from: at(0.55, 0.6), to: at(0.75, 0.6), seconds: 0.5)])
        sleep(1)
        attach("pinched: zoomed around the ring")
        try stroke(from: (0.5, 0.5), to: (0.6, 0.6), seconds: 1)
        attach("zoomed: the view follows the pointer")
        // Both taps in one event record: two records are further apart than a double tap.
        let (a, b) = (at(0.45, 0.65), at(0.55, 0.65))
        try SynthesizedTouches.play([[(0, a), (0.06, a)], [(0, b), (0.06, b)], [(0.2, a), (0.26, a)], [(0.2, b), (0.26, b)]])
        sleep(1)
        attach("two-finger double tap: back to fit")

        // D5: drag a window by its title bar, touch and hold then move, then tap then touch and move.
        // A Finder window from the Dock (TEST_RUNNER_SHEEPDOG_TRACKPAD_DOCK=x,y, fractions, tapped in
        // Touch mode); the pointer goes from the top left corner onto its title bar by
        // TEST_RUNNER_SHEEPDOG_TRACKPAD_TITLE=dx,dy view points, slowly (no acceleration, so one
        // view point of travel moves the pointer one view point at fit).
        let dock = (env["SHEEPDOG_TRACKPAD_DOCK"] ?? "0.056,0.125").split(separator: ",").compactMap { Double($0) }
        let title = (env["SHEEPDOG_TRACKPAD_TITLE"] ?? "200,160").split(separator: ",").compactMap { Double($0) }
        choose("screen.mode.touch")
        XCTAssertTrue(handle.waitForExistence(timeout: 10))
        try tap(at(dock[0], dock[1]))
        sleep(2)
        attach("a Finder window from the Dock")
        choose("screen.mode.trackpad")
        XCTAssertEqual(modeName(), "Trackpad")
        XCTAssertTrue(handle.waitForExistence(timeout: 10))
        for _ in 0..<3 { try stroke(from: (0.7, 0.7), to: (0.2, 0.2), seconds: 0.25) }
        let start = at(0.3, 0.4)
        try SynthesizedTouches.play([SynthesizedTouches.line(from: start, to: CGPoint(x: start.x + title[0], y: start.y + title[1]), seconds: 3)])
        usleep(400_000)
        attach("pointer on the title bar")
        // Each drag must begin on our side (the screen log), and the tap before the second must
        // not click first, or the Mac takes the press for a double click and the window stays.
        var (began, ended) = (gestureCount("dragBegan"), gestureCount("dragEnded"))
        try SynthesizedTouches.play([SynthesizedTouches.line(from: at(0.5, 0.4), to: at(0.5, 0.55), seconds: 1, hold: 0.8)])
        XCTAssertTrue(waitForGestures("dragEnded", ended + 1), "touch and hold, then move, drags")
        XCTAssertEqual(gestureCount("dragBegan"), began + 1, "touch and hold, then move, drags")
        sleep(1)
        attach("touch and hold, move: the window moved down")
        (began, ended) = (gestureCount("dragBegan"), gestureCount("dragEnded"))
        let clicks = gestureCount("click")
        try SynthesizedTouches.play([[(0, at(0.5, 0.5)), (0.05, at(0.5, 0.5))],
                                     SynthesizedTouches.line(from: at(0.5, 0.55), to: at(0.5, 0.4), seconds: 1, offset: 0.2)])
        XCTAssertTrue(waitForGestures("dragEnded", ended + 1), "tap, then touch and move, drags")
        XCTAssertEqual(gestureCount("dragBegan"), began + 1, "tap, then touch and move, drags")
        XCTAssertEqual(gestureCount("click"), clicks, "the tap of a tap-drag does not click")
        sleep(1)
        attach("tap, then touch and move: the window moved back up")

        // D1: the keyboard up, the pointer down to the Dock stays above the Mac key bar.
        showToolbar()
        app.buttons["screen.keyboard"].tap()
        XCTAssertTrue(app.buttons["screen.key.more"].waitForExistence(timeout: 10))
        for _ in 0..<3 { try stroke(from: (0.5, 0.2), to: (0.5, 0.45), seconds: 0.2) }
        sleep(1)
        attach("keyboard up: the pointer at the Dock, above the key bar")
        showToolbar()
        app.buttons["screen.keyboard"].tap()
        XCTAssertTrue(app.buttons["screen.key.more"].waitForNonExistence(timeout: 5))

        // D1/D10: rotation (and an iPad window resize): the ring stays on the same thing.
        try stroke(from: (0.5, 0.6), to: (0.5, 0.4), seconds: 1)
        attach("before the display change")
        let turns: [UIDeviceOrientation] = [.landscapeLeft, .portrait]
        for orientation in turns {
            let calls = log.label.components(separatedBy: " ask=").count - 1
            let panes = log.label.components(separatedBy: "screen pane session").count
            XCUIDevice.shared.orientation = orientation
            let turned = NSPredicate { [self] _, _ in log.label.components(separatedBy: "screen pane session").count > panes }
            if XCTWaiter().wait(for: [expectation(for: turned, evaluatedWith: nil)], timeout: 8) != .completed {
                attachText("not turned", "the device did not turn (orientation lock?): rotation not checked here")
                break
            }
            XCTAssertTrue(waitForLog("call=\(calls + 1) done", timeout: 40), log.label)
            sleep(3)
            attach("after turning to \(orientation == .portrait ? "portrait" : "landscape"): the ring on the same thing")
            try stroke(from: (0.5, 0.5), to: (0.55, 0.5), seconds: 1)
            attach("a small move after the turn: no jump")
        }
        if isPad, env["SHEEPDOG_SCREEN_TEST_WINDOWED"] == "1" {
            for (dx, dy) in [(-360.0, -160.0), (360.0, 160.0)] {
                let calls = log.label.components(separatedBy: " ask=").count - 1
                let frame = window.frame
                let corner = app.coordinate(withNormalizedOffset: .zero).withOffset(CGVector(dx: frame.maxX - 3, dy: frame.maxY - 3))
                corner.press(forDuration: 0.6, thenDragTo: corner.withOffset(CGVector(dx: dx, dy: dy)))
                XCTAssertTrue(waitForLog("call=\(calls + 1) done", timeout: 40), log.label)
                sleep(3)
                attach("window resized by \(Int(dx)), \(Int(dy)): the ring on the same thing")
            }
        }
        attachText("screen log", log.label)
        // What our side recognised. Whether the Mac clicked, and whether a
        // window really moved, only the pictures show: our drag feedback fires
        // with nothing under the pointer too, so it is not counted here.
        let gestures = log.label.components(separatedBy: "\n").filter { $0.hasPrefix("screen gesture ") }
        for (kind, least) in [("click", 2), ("secondaryClick", 1)] {
            XCTAssertGreaterThanOrEqual(gestures.filter { $0 == "screen gesture \(kind)" }.count, least, kind)
        }
        XCTAssertEqual(log.label.components(separatedBy: "screen connected").count - 1, 1, "one connect, no reconnect")

        // D3: kept for this Mac across launches, not for another.
        done()
        connect(computer: "trackpad-test-a")
        XCTAssertEqual(modeName(), "Trackpad", "the mode is kept for this Mac")
        attach("relaunched: still Trackpad")
        done()
        connect(computer: "trackpad-test-b")
        XCTAssertEqual(modeName(), "Touch", "another Mac starts in Touch")
        done()
        connect(computer: "trackpad-test-a")
        choose("screen.mode.touch")   // leave nothing behind
        done()
    }

    // MARK: helpers

    /// How many "screen gesture <name>" lines the screen log has.
    private func gestureCount(_ name: String) -> Int {
        log.exists ? log.label.components(separatedBy: "\n").filter { $0 == "screen gesture \(name)" }.count : 0
    }

    private func waitForGestures(_ name: String, _ count: Int) -> Bool {
        let reached = NSPredicate { [self] _, _ in gestureCount(name) >= count }
        return XCTWaiter().wait(for: [expectation(for: reached, evaluatedWith: nil)], timeout: 5) == .completed
    }

    private var window: XCUIElement { isPad ? app.windows.element(boundBy: app.windows.count - 1) : app.windows.firstMatch }

    private func connect(computer: String) {
        app.terminate()
        app.launchArguments = ["-sheepdogNoAnimations"]
        for key in ["SHEEPDOG_SCREEN_TEST_HOST", "SHEEPDOG_SCREEN_TEST_ACCOUNT", "SHEEPDOG_SCREEN_TEST_PASSWORD"] {
            app.launchEnvironment[key] = env[key]
        }
        // The sign-in token is for one launch: the first.
        app.launchEnvironment["SHEEPDOG_SCREEN_TEST_UNLOCK"] = unlockGiven ? nil : env["SHEEPDOG_SCREEN_TEST_UNLOCK"]
        unlockGiven = true
        app.launchEnvironment["SHEEPDOG_SCREEN_TEST_COMPUTER"] = computer
        app.launch()
        let allow = XCUIApplication(bundleIdentifier: "com.apple.springboard").buttons["Allow"]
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
        if allow.waitForExistence(timeout: 5) { allow.tap() }
        let connected = NSPredicate { [self] _, _ in badge.exists || handle.exists }
        XCTAssertEqual(XCTWaiter().wait(for: [expectation(for: connected, evaluatedWith: nil)], timeout: 90), .completed)
        // The app signs in at the Mac's lock screen; give the desktop a moment.
        sleep(4)
    }

    private func done() {
        showToolbar()
        tapWhenTappable(app.buttons["screen.done"], "Done")
        XCTAssertTrue(badge.waitForNonExistence(timeout: 10))
    }

    /// The toolbar with a fresh 4 s: one already up may hide under the next
    /// tap, so wait for its handle and tap that.
    private func showToolbar() {
        XCTAssertTrue(handle.waitForExistence(timeout: 8), "the toolbar hides 4 s after the last touch")
        tapWhenTappable(handle, "the toolbar's handle")
        XCTAssertTrue(badge.waitForExistence(timeout: 5))
    }

    /// "Touch" or "Trackpad", from the badge's label ("Input: Touch").
    private func modeName() -> String {
        showToolbar()
        return badge.label.replacingOccurrences(of: "Input: ", with: "")
    }

    /// Switches through the badge menu; the new mode's hint is what shows it worked,
    /// so an earlier hint must be gone first.
    private func choose(_ item: String) {
        let hint = app.descendants(matching: .any)["screen.hint"]
        XCTAssertTrue(hint.waitForNonExistence(timeout: 10))
        showToolbar()
        tapMenuItem(app, menu: "screen.badge", item: item, until: hint)
    }

    private func at(_ x: Double, _ y: Double) -> CGPoint {
        let frame = window.frame
        return CGPoint(x: frame.minX + frame.width * x, y: frame.minY + frame.height * y)
    }

    private func stroke(from: (Double, Double), to: (Double, Double), seconds: Double) throws {
        try SynthesizedTouches.play([SynthesizedTouches.line(from: at(from.0, from.1), to: at(to.0, to.1), seconds: seconds)])
        usleep(400_000)   // past a double tap's 0.3 s, so the next touch is not a drag
    }

    private func tap(_ point: CGPoint? = nil) throws {
        let point = point ?? at(0.5, 0.65)
        try SynthesizedTouches.play([[(0, point), (0.05, point)]])
        usleep(400_000)
    }

    private func twoFingerTap() throws {
        try SynthesizedTouches.play([[(0, at(0.45, 0.65)), (0.06, at(0.45, 0.65))], [(0, at(0.55, 0.65)), (0.06, at(0.55, 0.65))]])
    }

    private func waitForLog(_ text: String, timeout: Double) -> Bool {
        let found = NSPredicate { [self] _, _ in log.label.contains(text) || log.label.contains(text.replacingOccurrences(of: "done", with: "failed")) }
        return XCTWaiter().wait(for: [expectation(for: found, evaluatedWith: nil)], timeout: timeout) == .completed && log.label.contains(text)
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
