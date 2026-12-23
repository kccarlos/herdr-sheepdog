import XCTest

/// Opt-in: the Standard mode rows (D1 to D6 of design-standard) on a device
/// against a real Mac. Skipped unless TEST_RUNNER_SHEEPDOG_SCREEN_TEST_HOST,
/// _ACCOUNT, _ATTACH=1 and _NONCE are set; the run script (standard/devcheck.sh)
/// launches the app with the password, the nonce and the row's switch
/// (_NO_UDP, or _UDP_LOSS and _UDP_AFTER). The row says, in TEST_RUNNER_…:
/// - SHEEPDOG_SCREEN_TEST_EXPECT: log lines that must come, in this order ("|" between);
/// - SHEEPDOG_SCREEN_TEST_ABSENT: log lines that must never come;
/// - SHEEPDOG_SCREEN_TEST_NO_SIGNIN=1: the sign-in page must never show;
/// - SHEEPDOG_SCREEN_TEST_WITHIN: seconds from this run's launch to a picture or the asleep note.
/// Every wait is for an element or a log line, never a sleep.
final class ScreenStandardUITests: UITestCase {
    private let app = XCUIApplication()
    private let env = ProcessInfo.processInfo.environment
    private var log: XCUIElement { app.staticTexts["screen.test.log"] }
    private var badge: XCUIElement { app.buttons["screen.badge"] }
    private var handle: XCUIElement { app.buttons["screen.handle"] }
    /// The sign-in page was seen at some check while waiting.
    private var sawSignIn = false

    // ui-only: a real Mac's Screen Sharing on a device; no fixture speaks it.
    func testTheRowsLogLinesOnARealMac() throws {
        guard ["SHEEPDOG_SCREEN_TEST_HOST", "SHEEPDOG_SCREEN_TEST_ACCOUNT", "SHEEPDOG_SCREEN_TEST_NONCE"].allSatisfy({ env[$0]?.isEmpty == false }),
              env["SHEEPDOG_SCREEN_TEST_ATTACH"] == "1" else {
            throw XCTSkip("Run through standard/devcheck.sh: it launches the app with the password and the row's switch.")
        }
        XCTAssertTrue(app.wait(for: .runningForeground, timeout: 180), "the run script launched the app")
        if UIDevice.current.userInterfaceIdiom == .pad {
            let leftover = app.buttons["screen.window.close"]
            if leftover.waitForExistence(timeout: 5) { leftover.tap(); app.activate() }
            tapWhenTappable(app.buttons["screen.test.openWindow"], "Open the screen window")
        }
        var lines = [String]()
        func read() -> [String] { log.exists ? log.label.components(separatedBy: "\n") : [] }
        let launched = "screen test: launched \(env["SHEEPDOG_SCREEN_TEST_NONCE"] ?? "")"
        var at = try XCTUnwrap(waitFor(launched, after: 0, in: &lines, timeout: 30), "this run's app, not a leftover")
        let started = Date()   // from this run's launch, before the Allow wait
        let allow = XCUIApplication(bundleIdentifier: "com.apple.springboard").buttons["Allow"]
        if allow.waitForExistence(timeout: 5) { allow.tap() }

        // A picture (or the asleep note) within the row's limit, counted from the launch.
        let shown = NSPredicate { [self] _, _ in noteSignIn(); return badge.exists || handle.exists || app.buttons["screen.asleep"].exists }
        let within = env["SHEEPDOG_SCREEN_TEST_WITHIN"].flatMap(Double.init) ?? 120
        XCTAssertEqual(XCTWaiter().wait(for: [expectation(for: shown, evaluatedWith: nil)], timeout: max(within - Date().timeIntervalSince(started), 1)), .completed,
                       "a picture or the asleep note within \(Int(within)) s")
        print("STANDARD picture after \(Int(Date().timeIntervalSince(started))) s")
        attach("connected")

        // The row's lines, each after the one before.
        for line in (env["SHEEPDOG_SCREEN_TEST_EXPECT"] ?? "").split(separator: "|").map(String.init) {
            guard let found = waitFor(line, after: at, in: &lines, timeout: 120) else { XCTFail("log line, in order: \(line)"); break }
            at = found + 1
        }
        XCTAssertTrue(badge.exists || handle.exists, "the picture is still there")
        app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.6)).tap()   // the script compares the Mac's screen around it
        attach("after a tap")

        lines = read()
        for absent in (env["SHEEPDOG_SCREEN_TEST_ABSENT"] ?? "").split(separator: "|").map(String.init) {
            XCTAssertFalse(lines.contains { $0.contains(absent) }, "must not happen: \(absent)")
        }
        if env["SHEEPDOG_SCREEN_TEST_NO_SIGNIN"] == "1" { XCTAssertFalse(sawSignIn, "the sign-in page showed") }
        print("STANDARD LOG BEGIN\n\(lines.filter { $0.hasPrefix("screen ") }.joined(separator: "\n"))\nSTANDARD LOG END")
    }

    private func noteSignIn() { if app.buttons["screen.connect"].exists { sawSignIn = true } }

    /// The index of the first line at or after `after` that holds `text`, waiting for it.
    private func waitFor(_ text: String, after: Int, in lines: inout [String], timeout: Double) -> Int? {
        var found: Int?
        var seen = [String]()
        let predicate = NSPredicate { [self] _, _ in
            noteSignIn()
            seen = log.exists ? log.label.components(separatedBy: "\n") : []
            found = seen.indices.first { $0 >= after && seen[$0].contains(text) }
            return found != nil
        }
        _ = XCTWaiter().wait(for: [expectation(for: predicate, evaluatedWith: nil)], timeout: timeout)
        lines = seen
        return found
    }

    private func attach(_ name: String) {
        let shot = XCTAttachment(screenshot: XCUIScreen.main.screenshot())
        shot.name = name
        shot.lifetime = .keepAlways
        add(shot)
    }
}
