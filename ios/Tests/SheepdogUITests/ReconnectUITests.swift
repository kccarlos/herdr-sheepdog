import XCTest

/// A daemon restart mid-session: the app reconnects by itself, with no
/// banner. (It used to end the session on the first failed retry and then
/// say "Reconnecting…" forever.)
///
/// Needs the fake-voice fixture daemon on 127.0.0.1:7797 (`--voice=fake`, the
/// app launches with `-sheepdogFakeVoice`, so both sides agree a voice is on) and
/// `scripts/fixture-daemon-restarter.sh` running on the Mac: the test asks
/// for a restart by creating `/tmp/sd-bugs/control/restart`, and the script
/// kills the daemon, writes `stopped` once it no longer listens, and starts it
/// again 3 s later. The app's time limits count from that file, not from the
/// request: a slow Mac can take a minute to stop the daemon. Skipped without
/// either.
/// ios.yml runs it with the restarter in its own step.
final class ReconnectUITests: UITestCase {
    private let daemon = "http://\(Fixture.voiceHost)"
    private let control = URL(fileURLWithPath: Fixture.controlDir)

    override func setUpWithError() throws {
        continueAfterFailure = false
        guard reachable(daemon) else {
            throw XCTSkip("no sheepdog daemon on \(Fixture.voiceHost)")
        }
        guard FileManager.default.fileExists(atPath: control.path) else {
            throw XCTSkip("scripts/fixture-daemon-restarter.sh is not running (no \(control.path))")
        }
    }

    func testADaemonRestartReconnectsByItselfWithNoBanner() throws {
        let app = XCUIApplication()
        // The one-time Voice Isolation tip is a banner too, and it comes the
        // second time the voice listens, which is the reconnect: mark it as
        // shown (an argument-domain default outlives the reset).
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogAddress", Fixture.voiceHost, "-sheepdogFakeVoice", "-hint.micmode.shown", "YES", "-sheepdogProbeArgs"]
        app.launch()
        // If the launch joins a background launch of the app, the app runs
        // without the arguments above (a Live Activity left by an earlier run
        // did that; see DebugLaunch.noLiveActivity). Then the reset, the
        // fixture address, the fake voice and the hint are all missing, and
        // the run proves nothing about reconnecting. Say so, rather than let
        // the Voice Isolation tip (or anything else) fail the test later.
        XCTAssertTrue(app.descendants(matching: .any)["debug.launchArgs"].waitForExistence(timeout: 15), "the launch arguments did not reach the app (the launch joined a background launch of it), so this run says nothing about reconnecting")

        let status = app.staticTexts["controls.statusLine"]
        // The orb is disabled while the app connects, and a tap on it then does
        // nothing (the test would wait for a listening state that never comes).
        // Wait for it to be enabled before the first tap.
        let orb = app.buttons["controls.orb"]
        expectation(for: NSPredicate(format: "enabled == true"), evaluatedWith: orb)
        waitForExpectations(timeout: 20)
        tapWhenReady(orb, "the orb")
        // The first real connect asks things this test does not own: the
        // AI-services consent (ConsentUITests covers it: Agree goes on with the
        // connect), the microphone primer (its own screen, "Allow the
        // microphone"), and the system microphone prompt (an earlier test in
        // the job resets the app's permission, see VoiceRobustnessUITests). The
        // session never listens until they are answered, so answer them while
        // we wait.
        let springboard = XCUIApplication(bundleIdentifier: "com.apple.springboard")
        let promptDeadline = Date().addingTimeInterval(30)
        while status.label != "Listening — just talk", Date() < promptDeadline {
            let agree = app.buttons["consent.agree"]
            if agree.exists { agree.tap() }
            let primerAllow = app.buttons["primer.allow"]
            if primerAllow.exists { primerAllow.tap() }
            let allow = springboard.alerts.buttons["Allow"].firstMatch
            if allow.exists { allow.tap() }
            usleep(300_000) // sleep-ok: poll interval while the prompts are answered; the loop ends on the state or the 30 s deadline
        }
        XCTAssertTrue(waitFor(status, label: "Listening — just talk", timeout: 15), "connected first; got \(status.label)")

        // Kill the daemon; it comes back 3 s later. Markers of an earlier run go
        // first: the restarter clears them only once it sees the request.
        let stopped = control.appendingPathComponent("stopped").path
        try? FileManager.default.removeItem(atPath: stopped)
        try? FileManager.default.removeItem(at: control.appendingPathComponent("restarted"))
        FileManager.default.createFile(atPath: control.appendingPathComponent("restart").path, contents: Data())

        // Watch from the request on, so a short "Reconnecting…" is not missed,
        // but time the app from the stop itself: until then the daemon is up and
        // "Listening" is right. No banner at any point in here.
        let banner = app.descendants(matching: .any)["banner"]
        let neverStopped = Date().addingTimeInterval(90)
        var stoppedAt: Date?
        var reconnecting = false
        while true {
            guard noBannerShown(banner) else { return }
            if status.exists, status.label == "Reconnecting…" { reconnecting = true }
            if stoppedAt == nil {
                stoppedAt = (try? FileManager.default.attributesOfItem(atPath: stopped))?[.modificationDate] as? Date
            }
            if let stoppedAt {
                if reconnecting || Date() >= stoppedAt.addingTimeInterval(10) { break }
            } else if Date() >= neverStopped {
                break
            }
            usleep(250_000) // sleep-ok: poll interval; the loop ends on the state, 10 s after the stop or the 90 s deadline
        }
        let stop = try XCTUnwrap(stoppedAt, "the fixture daemon was never stopped (the restarter wrote no 'stopped' file), so this run says nothing about reconnecting; see restarter.log")
        XCTAssertTrue(reconnecting, "the drop shows as Reconnecting…; got \(status.label)")
        // The app stays quiet about a drop for 30 s (ComputerLink.quietPeriod).
        // A restart that takes longer, on a slow Mac, may show a banner.
        let quietEnds = stop.addingTimeInterval(30)
        shot(app, "28-reconnecting-quietly")
        // The app's 30 s start over when the daemon answers again: the restarter
        // writes this file only after its own check. A slow Mac can take long
        // to start the daemon, and that says nothing about the app.
        let restarted = control.appendingPathComponent("restarted").path
        let daemonDeadline = Date().addingTimeInterval(90)
        while !FileManager.default.fileExists(atPath: restarted), Date() < daemonDeadline {
            if banner.exists, Date() < quietEnds { XCTFail("a banner appeared while the daemon restarted") }
            usleep(250_000) // sleep-ok: poll interval; the loop ends on the restarter's file or the 90 s deadline
        }
        XCTAssertTrue(FileManager.default.fileExists(atPath: restarted), "the fixture daemon never came back (the restarter wrote no 'restarted' file), so this run says nothing about reconnecting; see restarter.log")
        // The app may wait up to 15 s before its next try (its backoff's cap),
        // so only a restart that leaves it that long must stay without a banner.
        let short = Date() < quietEnds.addingTimeInterval(-15)
        XCTAssertTrue(waitFor(status, label: "Listening — just talk", timeout: 30, noBanner: short ? banner : nil), "reconnects by itself once the daemon is back; got \(status.label)")
        if short { XCTAssertFalse(banner.exists, "no banner for a restart shorter than the quiet period") }
        // The event stream retries on its own 2 s timer, so the chip may
        // lag the socket by a moment.
        XCTAssertTrue(waitForMenuItem(app, menu: "voice.menu", item: "chip.connection", label: "Connection: Connected", timeout: 20))
        XCTAssertFalse(banner.exists, "no banner")
    }

    // MARK: - Helpers

    /// Polls until `element`'s label is `label`, failing at once if a
    /// banner shows up meanwhile.
    private func waitFor(_ element: XCUIElement, label: String, timeout: TimeInterval, noBanner banner: XCUIElement? = nil, file: StaticString = #filePath, line: UInt = #line) -> Bool {
        let deadline = Date().addingTimeInterval(timeout)
        repeat {
            if let banner, !noBannerShown(banner, file: file, line: line) { return false }
            if element.exists, element.label == label { return true }
            usleep(250_000)
        } while Date() < deadline
        return false
    }

    /// Fails, naming what it says, if the banner is up.
    private func noBannerShown(_ banner: XCUIElement, file: StaticString = #filePath, line: UInt = #line) -> Bool {
        guard banner.exists else { return true }
        let labels = banner.descendants(matching: .any).allElementsBoundByIndex.map { "\($0.elementType.rawValue):\($0.label)" }
        XCTFail("a banner appeared: \(labels.joined(separator: " | "))", file: file, line: line)
        return false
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
    }
}
