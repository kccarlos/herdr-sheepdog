import XCTest

/// Opt-in: the fixed smoothness scene (dev/guides/screen-measurement.md),
/// played on a device against a real Mac, for Sheepdog or for another
/// screen-sharing app given by bundle id, while ios/scripts/measure-screen.sh
/// records with xctrace. Skipped unless TEST_RUNNER_SHEEPDOG_SCENE_APP is set.
///
/// Environment (each with the TEST_RUNNER_ prefix on the xcodebuild line):
/// - SHEEPDOG_SCENE_APP: the app's bundle id.
/// - SHEEPDOG_SCENE_STEP: `explore` (log the app's elements), `connect` (log
///   the session details), `probe` (one scroll stroke down, then a
///   screenshot: how far one stroke scrolls), `scene` (default), or for
///   Sheepdog `unlock` (types the password into the Mac's lock screen and ends).
/// - SHEEPDOG_SCENE_UNLOCK=1: unlock the Mac first, then play the scene.
/// - SHEEPDOG_SCREEN_TEST_HOST, _ACCOUNT: as ScreenRealMacUITests (Sheepdog only; another app
///   must already have the Mac saved).
/// - For Sheepdog, SHEEPDOG_SCREEN_TEST_ATTACH=1 and _NONCE: the run script launches the app
///   itself (devicectl) with the Mac account's password and, when the Mac is locked, the
///   _UNLOCK token, and this test attaches. The password is never in the test runner's
///   environment, because xcodebuild writes that environment into the result bundle's session
///   log. The app signs in at the lock screen itself.
/// - SHEEPDOG_SCREEN_TEST_PASSWORD: only for another app, whose sign-in this test types (its
///   setup and unlock steps); that run still puts the password in the runner's environment.
/// - SHEEPDOG_SCENE_MAC: the saved Mac's name in another app's list.
/// - SHEEPDOG_SCENE_DRAG: `x,y,dx`, the window's title bar and how far to
///   drag it, as fractions of the screen (default 0.5,0.1,0.25).
/// - SHEEPDOG_SCENE_LEAD: seconds between "SCENE ready" and the scroll (25).
/// - SHEEPDOG_SCENE_GAP: seconds between scroll strokes (0.2); a long gap lets
///   each stroke's momentum end before the next stroke starts.
///
/// Each phase runs in an XCTest activity "SCENE phase scroll|drag|video",
/// which XCTest records as a signpost, so screen_metrics.py can cut the trace
/// by phase.
/// "SCENE ready" and "SCENE video" activities cue the recording script.
final class ScreenSceneUITests: XCTestCase {
    static let sheepdog = "com.github.kccarlos.herdr-sheepdog-ios"
    private let env = ProcessInfo.processInfo.environment

    func testScene() throws {
        guard let bundle = env["SHEEPDOG_SCENE_APP"], !bundle.isEmpty else {
            throw XCTSkip("Set TEST_RUNNER_SHEEPDOG_SCENE_APP to an app's bundle id to play the scene.")
        }
        let step = env["SHEEPDOG_SCENE_STEP"] ?? "scene"
        let app = XCUIApplication(bundleIdentifier: bundle)
        // A Mac serves High Performance to one viewer: never leave a session open.
        defer { app.terminate() }
        var shown = ""
        if bundle == Self.sheepdog {
            shown = try connectSheepdog(app)
        } else {
            app.launchArguments += ["-MarionetteDiagnostics"]
            app.launch()
            let allow = XCUIApplication(bundleIdentifier: "com.apple.springboard").buttons["Allow"]
            if allow.waitForExistence(timeout: 5) { allow.tap() }
            if step == "explore" {
                // SHEEPDOG_SCENE_TAPS: labels to tap first, comma-separated.
                for label in (env["SHEEPDOG_SCENE_TAPS"] ?? "").split(separator: ",") {
                    let target = app.descendants(matching: .any)[String(label)].firstMatch
                    if target.waitForExistence(timeout: 5) { target.tap() }
                }
                return explore(app)
            }
            if step == "setup" { return try setupOther(app) }
            try connectOther(app)
            shown = details(app)
        }
        mark("details \(shown)")
        if step == "unlock" || env["SHEEPDOG_SCENE_UNLOCK"] == "1" { unlock(app, bundle: bundle) }
        if step == "unlock" { return }
        if bundle != Self.sheepdog, app.buttons["collapse-controls"].exists { app.buttons["collapse-controls"].tap() }
        sleep(2)
        let frame = app.windows.firstMatch.frame
        func at(_ x: Double, _ y: Double) -> CGPoint { CGPoint(x: frame.minX + frame.width * x, y: frame.minY + frame.height * y) }
        // SHEEPDOG_SCENE_CLICK=x,y[;x,y...]: taps (clicks on the Mac) first, e.g. to close a dialog.
        for pair in (env["SHEEPDOG_SCENE_CLICK"] ?? "").split(separator: ";") {
            let click = pair.split(separator: ",").compactMap { Double($0) }
            guard click.count == 2 else { continue }
            try SynthesizedTouches.play([[(0, at(click[0], click[1])), (0.05, at(click[0], click[1]))]])
            sleep(2)
        }
        attach("connected")
        if step == "connect" || step == "explore" { return explore(app) }
        if step == "probe" {
            try SynthesizedTouches.play([
                SynthesizedTouches.line(from: at(0.42, 0.85), to: at(0.42, 0.5), seconds: 0.8),
                SynthesizedTouches.line(from: at(0.58, 0.85), to: at(0.58, 0.5), seconds: 0.8),
            ])
            sleep(3)
            return attach("probe stroke")
        }

        let lead = Double(env["SHEEPDOG_SCENE_LEAD"] ?? "") ?? 25
        mark("ready")
        Thread.sleep(forTimeInterval: lead)

        // Scroll: two-finger strokes up and down, 0.8 s each with 0.2 s apart, 10 s,
        // in the lower part of the screen: a scroll goes to whatever is under its
        // start, and a stray Mac dialog sat under the old band's upper end.
        // Each stroke is an activity "SCENE stroke", to time the first frame after it.
        let gap = Double(env["SHEEPDOG_SCENE_GAP"] ?? "") ?? 0.2
        try phase("scroll") {
            for i in 0..<10 {
                let down = i % 2 == 0
                let (y0, y1) = down ? (0.85, 0.5) : (0.5, 0.85)
                try XCTContext.runActivity(named: "SCENE stroke") { _ in try SynthesizedTouches.play([
                    SynthesizedTouches.line(from: at(0.42, y0), to: at(0.42, y1), seconds: 0.8),
                    SynthesizedTouches.line(from: at(0.58, y0), to: at(0.58, y1), seconds: 0.8),
                ]) }
                Thread.sleep(forTimeInterval: gap)
            }
        }
        attach("after scroll")
        // Drag: long-press the title bar, then one stroke down, back up and down
        // again (one press: a second press would miss the moved title bar), 5 s.
        // The window ends moved, so the "after drag" screenshot shows it moved.
        let drag = (env["SHEEPDOG_SCENE_DRAG"] ?? "0.5,0.1,0.25").split(separator: ",").compactMap { Double($0) }
        let (dx, dy, dd) = drag.count == 3 ? (drag[0], drag[1], drag[2]) : (0.5, 0.1, 0.25)
        try phase("drag") {
            let (top, low) = (at(dx, dy), at(dx, dy + dd))
            try SynthesizedTouches.play([SynthesizedTouches.line(from: top, to: low, seconds: 1.7, hold: 0.8)
                + SynthesizedTouches.line(from: low, to: top, seconds: 1.7, offset: 2.5).dropFirst()
                + SynthesizedTouches.line(from: top, to: low, seconds: 1.7, offset: 4.2).dropFirst()])
        }
        attach("after drag")
        // Video: the script starts it on the Mac at "SCENE video"; hands off.
        mark("video")
        Thread.sleep(forTimeInterval: 3)
        try phase("video") {
            Thread.sleep(forTimeInterval: 5)
            attach("video")
            Thread.sleep(forTimeInterval: 5)
        }
        attach("video end")   // differs from "video" only if the video plays
        mark("done")
    }

    /// Connects and returns the session details (mode, codec, display size).
    private func connectSheepdog(_ app: XCUIApplication) throws -> String {
        let keys = ["SHEEPDOG_SCREEN_TEST_HOST", "SHEEPDOG_SCREEN_TEST_ACCOUNT", "SHEEPDOG_SCREEN_TEST_NONCE"]
        guard keys.allSatisfy({ env[$0]?.isEmpty == false }), env["SHEEPDOG_SCREEN_TEST_ATTACH"] == "1" else {
            throw XCTSkip("Run through measure-screen.sh: it sets TEST_RUNNER_SHEEPDOG_SCREEN_TEST_HOST, _ACCOUNT, _ATTACH=1 and _NONCE and launches the app with the password.")
        }
        // This run's app, not one left over: the run script quits the app and launches it with this nonce.
        XCTAssertTrue(app.wait(for: .runningForeground, timeout: 180), "the run script launched the app")
        if UIDevice.current.userInterfaceIdiom == .pad {
            // iPadOS restores the last run's screen window: close it, bring the app back without a relaunch
            // (which would lose the script's environment) and open a new one.
            let leftover = app.buttons["screen.window.close"]
            if leftover.waitForExistence(timeout: 5) { leftover.tap(); app.activate() }
            tapWhenTappable(app.buttons["screen.test.openWindow"], "Open the screen window")
        }
        let log = app.staticTexts["screen.test.log"]
        let launched = NSPredicate { _, _ in log.exists && log.label.contains("screen test: launched \(self.env["SHEEPDOG_SCREEN_TEST_NONCE"] ?? "")") }
        XCTAssertEqual(XCTWaiter().wait(for: [expectation(for: launched, evaluatedWith: nil)], timeout: 30), .completed, "this run's app, not a leftover")
        let allow = XCUIApplication(bundleIdentifier: "com.apple.springboard").buttons["Allow"]
        if allow.waitForExistence(timeout: 5) { allow.tap() }
        let badge = app.buttons["screen.badge"], handle = app.buttons["screen.handle"]
        let connected = NSPredicate { _, _ in badge.exists || handle.exists }
        XCTAssertEqual(XCTWaiter().wait(for: [expectation(for: connected, evaluatedWith: nil)], timeout: 90), .completed)
        // The codec comes with the first statistics. The toolbar hides 4 s
        // after a touch, so bring it back each time before reading.
        var shown = ""
        let details = app.descendants(matching: .any)["screen.details"]
        for _ in 0..<20 where !shown.contains("·") {
            if handle.exists { handle.tap() }
            if !details.exists, badge.waitForExistence(timeout: 2) { tapMenuItem(app, menu: "screen.badge", item: "screen.mode.details", until: details, timeout: 10) }
            if details.waitForExistence(timeout: 2) { shown = details.label }
            if !shown.contains("·") { sleep(1) }
        }
        XCTAssertTrue(handle.waitForExistence(timeout: 15), "the toolbar must hide before the scene")
        return shown
    }

    /// Another app: save the Mac (host, account, password) once. Its log holds
    /// the typed password, so the run script deletes this run's log and results.
    private func setupOther(_ app: XCUIApplication) throws {
        let keys = ["SHEEPDOG_SCREEN_TEST_HOST", "SHEEPDOG_SCREEN_TEST_ACCOUNT", "SHEEPDOG_SCREEN_TEST_PASSWORD", "SHEEPDOG_SCENE_MAC"]
        guard keys.allSatisfy({ env[$0]?.isEmpty == false }) else { throw XCTSkip("Set \(keys.joined(separator: ", ")).") }
        let close = app.buttons["Close"]
        if close.waitForExistence(timeout: 3) { close.tap() }
        app.buttons["Add Computer"].tap()
        let fields: [(String, String)] = [
            ("address", env["SHEEPDOG_SCREEN_TEST_HOST"]!), ("name", env["SHEEPDOG_SCENE_MAC"]!),
            ("username", env["SHEEPDOG_SCREEN_TEST_ACCOUNT"]!),
        ]
        for (id, text) in fields {
            let field = app.textFields[id]
            XCTAssertTrue(field.waitForExistence(timeout: 10), id)
            field.tap()
            field.typeText(text)
        }
        let password = app.secureTextFields["password"]
        password.tap()
        password.typeText(env["SHEEPDOG_SCREEN_TEST_PASSWORD"]!)
        app.navigationBars["New Computer"].buttons["Add"].tap()
        XCTAssertTrue(app.descendants(matching: .any).matching(NSPredicate(format: "label BEGINSWITH %@", env["SHEEPDOG_SCENE_MAC"]!)).firstMatch.waitForExistence(timeout: 10))
    }

    /// Another app: tap the saved Mac in its list and wait for the remote display.
    private func connectOther(_ app: XCUIApplication) throws {
        let name = env["SHEEPDOG_SCENE_MAC"] ?? ""
        let mac = app.descendants(matching: .any).matching(NSPredicate(format: "label BEGINSWITH %@", name)).firstMatch
        XCTAssertTrue(mac.waitForExistence(timeout: 20), "no saved Mac named \(name)")
        mac.tap()
        if env["SHEEPDOG_SCENE_STEP"] == "connect" { sleep(15); return }
        let display = app.descendants(matching: .any).matching(NSPredicate(format: "value CONTAINS[c] 'display'")).firstMatch
        XCTAssertTrue(display.waitForExistence(timeout: 60), "no remote display")
        sleep(5)
    }

    /// Types the Mac account's password into the Mac's lock screen through
    /// the session (KC's approval, 12-14); the Mac locks again when the
    /// session ends. No screenshot until the field is gone, and the run script
    /// redacts the password in the log and deletes the result bundle.
    private func unlock(_ app: XCUIApplication, bundle: String) {
        if bundle == Self.sheepdog {
            // The app signed in itself (the script gave it the password and a lock-check token); a Mac
            // that was not locked gets no token and needs no sign-in. Nothing is typed here.
            let handle = app.buttons["screen.handle"]
            if env["SHEEPDOG_SCREEN_TEST_UNLOCK"]?.isEmpty == false {
                let log = app.staticTexts["screen.test.log"]
                let signedIn = NSPredicate { _, _ in log.exists && log.label.contains("screen test: signed in at the lock screen") }
                XCTAssertEqual(XCTWaiter().wait(for: [expectation(for: signedIn, evaluatedWith: nil)], timeout: 60), .completed, "the app signed in at the lock screen")
            }
            XCTAssertTrue(handle.waitForExistence(timeout: 15), "the toolbar must hide before the scene")
        } else {
            app.textViews["remote-display"].typeText(env["SHEEPDOG_SCREEN_TEST_PASSWORD"]! + "\n")
        }
        sleep(5)
    }

    /// Another app's session details, from its diagnostics (-MarionetteDiagnostics).
    private func details(_ app: XCUIApplication) -> String {
        let display = app.descendants(matching: .any).matching(NSPredicate(format: "value CONTAINS[c] 'display'")).firstMatch
        return display.exists ? "\(display.label) | \(display.value ?? "")" : ""
    }

    private func explore(_ app: XCUIApplication) {
        sleep(3)
        attach("explore")
        let tree = XCTAttachment(string: app.debugDescription)
        tree.name = "elements"
        tree.lifetime = .keepAlways
        add(tree)
    }

    private func phase(_ name: String, _ body: () throws -> Void) throws {
        try XCTContext.runActivity(named: "SCENE phase \(name)") { _ in try body() }
    }

    /// A line the recording script watches for in xcodebuild's output.
    private func mark(_ text: String) {
        XCTContext.runActivity(named: "SCENE \(text)") { _ in }
    }

    private func attach(_ name: String) {
        let shot = XCTAttachment(screenshot: XCUIScreen.main.screenshot())
        shot.name = name
        shot.lifetime = .keepAlways
        add(shot)
    }
}
