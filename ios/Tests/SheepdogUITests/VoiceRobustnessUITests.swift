import XCTest

/// Screenshots of the voice-robustness UI: the mic button's states, the
/// first-run coach mark, hold-to-talk, the microphone-mode row, the voice
/// provider section and the detector's diagnostics.
///
/// Needs the fixture daemon on 127.0.0.1:7799 (`--voice=off`); the app is
/// launched with `-sheepdogFakeVoice` (pretend the live session is up, no
/// microphone) and `-sheepdogFakeProviders` (the provider contract's
/// example when the daemon has no `/api/voice/providers` yet). Not in CI.
final class VoiceRobustnessUITests: XCTestCase {
    private let daemon = "http://\(Fixture.host)"
    /// Main-thread stalls of the app (MainThreadStallRecorder) and when this
    /// test tapped, attached to the result: a missed tap on a CI runner then
    /// shows whether the app was busy at that moment.
    private let stallLog = NSTemporaryDirectory() + "voice-robustness-stalls.log"
    private var taps: [String] = []

    override func setUpWithError() throws {
        continueAfterFailure = false
        guard reachable(daemon) else {
            throw XCTSkip("no sheepdog daemon on \(Fixture.host)")
        }
        try? FileManager.default.removeItem(atPath: stallLog)
    }

    override func tearDownWithError() throws {
        let stalls = (try? String(contentsOfFile: stallLog, encoding: .utf8)) ?? "(no stall log)\n"
        let attachment = XCTAttachment(string: taps.joined(separator: "\n") + "\n" + stalls)
        attachment.name = "main-thread stalls"
        attachment.lifetime = .keepAlways
        add(attachment)
    }

    // slow: up to 118 s on a slow CI runner (census 2026-12-15), twice that for the variance between runners
    func testVoiceRobustnessScreens() throws {
        executionTimeAllowance = 240
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogAddress", Fixture.host, "-sheepdogFakeVoice", "-sheepdogFakeProviders", "-sheepdogResetHints", "-sheepdogStallLog", stallLog]
        app.launch()

        // Connect: the first time the voice listens, the coach mark.
        tapWhenReady(app.buttons["controls.orb"], "the orb")
        // The microphone prompt: an earlier test in the job (DemoUITests)
        // resets the app's microphone permission, undoing the job's
        // `simctl privacy grant`, so the session start asks. The default
        // interruption handler only runs on a tap, and a wait is not one, so
        // the prompt stayed up and the session on "Connecting…" until the
        // retry (first iteration failed in every shard-4 run).
        let status = app.staticTexts["Listening — just talk"]
        let springboard = XCUIApplication(bundleIdentifier: "com.apple.springboard")
        let deadline = Date().addingTimeInterval(20)
        while !status.exists, Date() < deadline {
            let allow = springboard.alerts.buttons["Allow"].firstMatch
            if allow.exists { allow.tap() }
            usleep(300_000)
        }
        XCTAssertTrue(status.waitForExistence(timeout: 5), "the status line says what to do")
        XCTAssertTrue(app.descendants(matching: .any)["controls.coachMark"].waitForExistence(timeout: 5), "first run shows the coach mark")
        let mic = app.buttons["controls.mute"]
        XCTAssertEqual(mic.label, "Mute microphone", "the mic button names its action")
        shot(app, "19-coach-mark")

        // The coach mark leaves by itself after 9 s, which a slow CI Mac
        // can reach before this line: tap Got it if it is still up, and go
        // on once it is gone either way.
        let gotIt = app.buttons["controls.coachMark.dismiss"]
        if gotIt.isTappable { gotIt.tap() }
        XCTAssertTrue(app.descendants(matching: .any)["controls.coachMark"].waitForNonExistence(timeout: 10), "the coach mark goes")
        sleep(1)
        shot(app, "20-mic-live")

        // Muted: red and slashed — the one loud "muted" — and, the first
        // time, the status line says what Mute does instead of a caption of
        // its own; then how to undo it.
        mic.tap()
        XCTAssertTrue(app.staticTexts["Mic off — Sheepdog can still talk"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.staticTexts["Muted — tap to unmute"].waitForExistence(timeout: 10))
        XCTAssertEqual(app.buttons["controls.mute"].label, "Unmute microphone")
        sleep(1)
        shot(app, "21-mic-muted")
        app.buttons["controls.mute"].tap()
        XCTAssertTrue(app.staticTexts["Listening — just talk"].waitForExistence(timeout: 5))

        // Settings: Models (voice provider), microphone mode, hold to
        // talk, diagnostics.
        tapMenuItem(app, menu: "toolbar.more", item: "toolbar.settings")
        tapWhenReady(app.buttons["settings.models"], "Settings ▸ Models")
        XCTAssertTrue(app.buttons["settings.voiceProvider.openai"].waitForExistence(timeout: 10), "the provider section shows")
        sleep(1)
        shot(app, "34-settings-models")
        tapWhenReady(app.navigationBars["Models"].buttons.firstMatch, "Back to Settings")
        tapWhenReady(app.buttons["settings.voice"], "Settings ▸ Voice")
        // A button while the microphone runs, a note while it is off.
        let micMode = app.descendants(matching: .any)["settings.microphoneMode"].firstMatch
        XCTAssertTrue(micMode.waitForExistence(timeout: 5))
        sleep(1)
        shot(app, "22-settings-voice-microphone")
        tapWhenReady(app.navigationBars["Voice"].buttons.firstMatch, "Back to Settings")

        // Diagnostics: the voice detection numbers.
        tapWhenReady(app.buttons["settings.diagnostics"], "Settings ▸ Diagnostics")
        for _ in 0 ..< 4 { app.swipeUp() }
        XCTAssertTrue(app.descendants(matching: .any)["settings.diag.gate"].waitForExistence(timeout: 5))
        sleep(1)
        shot(app, "23-settings-voice-detection")
        tapWhenReady(app.navigationBars["Diagnostics"].buttons.firstMatch, "Back to Settings")

        // Hold to talk on. It applies at once; Done only closes the sheet.
        tapWhenReady(app.buttons["settings.voice"], "Settings ▸ Voice")
        let hold = app.switches["settings.holdToTalk"]
        XCTAssertTrue(hold.waitForExistence(timeout: 5))
        let holdSwitch = hold.switches.firstMatch
        // Where the switch was just before and after the tap, so a missed tap
        // shows whether it landed on a switch that moved or one that held still.
        record(holdSwitch, "before")
        taps.append("\(Self.stamp()) tap Hold to talk on")
        holdSwitch.tap()
        taps.append("\(Self.stamp()) tapped")
        record(holdSwitch, "after")
        // The switch first, then what the app made of it: a tap that never
        // landed fails here, a setting the app did not apply fails below.
        let turnedOn = waitForValue(holdSwitch, "1")
        if !turnedOn { attachTree(app, "hold-to-talk tap missed") }
        XCTAssertTrue(turnedOn, "the Hold to talk switch turned on (value \(String(describing: holdSwitch.value)), frame \(holdSwitch.frame))")
        tapWhenReady(app.navigationBars["Voice"].buttons.firstMatch, "Back to Settings")
        tapWhenReady(app.buttons["settings.done"], "Done")
        XCTAssertTrue(app.staticTexts["Hold the orb to talk"].waitForExistence(timeout: 5))
        XCTAssertFalse(app.buttons["controls.mute"].isTappable, "no mute in hold-to-talk")
        shot(app, "24-hold-to-talk")

        // Hold the orb: the gate opens for as long as the thumb is down.
        app.descendants(matching: .any)["controls.orb"].press(forDuration: 1.0)
        XCTAssertTrue(app.staticTexts["Hold the orb to talk"].waitForExistence(timeout: 5), "released: closed again")

        // Back to open mic for the next run.
        tapMenuItem(app, menu: "toolbar.more", item: "toolbar.settings")
        tapWhenReady(app.buttons["settings.voice"], "Settings ▸ Voice")
        let hold2 = app.switches["settings.holdToTalk"]
        XCTAssertTrue(hold2.waitForExistence(timeout: 5))
        let holdSwitch2 = hold2.switches.firstMatch
        taps.append("\(Self.stamp()) tap Hold to talk off")
        holdSwitch2.tap()
        taps.append("\(Self.stamp()) tapped")
        XCTAssertTrue(waitForValue(holdSwitch2, "0"), "the Hold to talk switch turned off (value \(String(describing: holdSwitch2.value)))")
        tapWhenReady(app.navigationBars["Voice"].buttons.firstMatch, "Back to Settings")
        tapWhenReady(app.buttons["settings.done"], "Done")

        // The connection sheet names the voice provider.
        let provider = app.descendants(matching: .any)["chip.voiceProvider"]
        tapMenuItem(app, menu: "voice.menu", item: "chip.connection", until: provider)
        XCTAssertTrue(provider.waitForExistence(timeout: 10))
        sleep(1)
        shot(app, "25-chip-voice-provider")
    }

    // MARK: - Helpers

    private static func stamp() -> String {
        let f = DateFormatter()
        f.dateFormat = "HH:mm:ss.SSS"
        return f.string(from: Date())
    }

    /// One snapshot of the switch (frame, value) and whether it can be hit,
    /// stamped, into the "main-thread stalls" attachment.
    private func record(_ element: XCUIElement, _ when: String) {
        let snap = try? element.snapshot()
        taps.append("\(Self.stamp()) \(when): frame \(snap.map { "\($0.frame)" } ?? "none") value \(String(describing: snap?.value)) hittable \(element.isHittable)")
    }

    private func attachTree(_ app: XCUIApplication, _ name: String) {
        let tree = XCTAttachment(string: app.debugDescription)
        tree.name = name + " (tree)"
        tree.lifetime = .keepAlways
        add(tree)
        let screen = XCTAttachment(screenshot: app.screenshot())
        screen.name = name
        screen.lifetime = .keepAlways
        add(screen)
    }

    private func waitForValue(_ element: XCUIElement, _ value: String, timeout: TimeInterval = 5) -> Bool {
        let done = XCTNSPredicateExpectation(predicate: NSPredicate(format: "value == %@", value), object: element)
        return XCTWaiter().wait(for: [done], timeout: timeout) == .completed
    }

    private func tapWhenReady(_ element: XCUIElement, _ what: String, timeout: TimeInterval = 10, file: StaticString = #filePath, line: UInt = #line) {
        XCTAssertTrue(element.waitForExistence(timeout: timeout), "\(what) never appeared", file: file, line: line)
        let deadline = Date().addingTimeInterval(timeout)
        while !element.isTappable, Date() < deadline { usleep(150_000) }
        element.tap()
    }

    private func reachable(_ base: String) -> Bool {
        guard let url = URL(string: base + "/api/hello") else { return false }
        var ok = false
        let done = expectation(description: "hello")
        var request = URLRequest(url: url)
        request.timeoutInterval = 3
        URLSession.shared.dataTask(with: request) { _, response, _ in
            ok = (response as? HTTPURLResponse)?.statusCode == 200
            done.fulfill()
        }.resume()
        wait(for: [done], timeout: 6)
        return ok
    }

    private func shot(_ app: XCUIApplication, _ name: String) {
        let screenshot = app.screenshot()
        let attachment = XCTAttachment(screenshot: screenshot)
        attachment.name = name
        attachment.lifetime = .keepAlways
        add(attachment)
        guard let directory = FileManager.default.urls(for: .documentDirectory, in: .userDomainMask).first else { return }
        try? screenshot.pngRepresentation.write(to: directory.appendingPathComponent("\(name).png"))
    }
}
