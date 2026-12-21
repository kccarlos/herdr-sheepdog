import XCTest

/// Opt-in: the Standard mode rows (D1 to D6 of design-standard) on a device
/// against a real Mac. Skipped unless TEST_RUNNER_SHEEPDOG_SCREEN_TEST_HOST,
/// _ACCOUNT, _ATTACH=1 and _NONCE are set; the run script (standard/devcheck.sh)
/// launches the app with the password, the nonce and the row's switch
/// (_NO_UDP, or _UDP_LOSS and _UDP_AFTER). The test attaches, waits for each
/// line of TEST_RUNNER_SHEEPDOG_SCREEN_TEST_EXPECT ("|" between lines, in
/// order) in the app's screen log, taps the picture once, and prints the log.
// ui-only: a real Mac's Screen Sharing on a device; no fixture speaks it.
final class ScreenStandardUITests: XCTestCase {
    private let app = XCUIApplication()
    private let env = ProcessInfo.processInfo.environment
    private var log: XCUIElement { app.staticTexts["screen.test.log"] }
    private var badge: XCUIElement { app.buttons["screen.badge"] }
    private var handle: XCUIElement { app.buttons["screen.handle"] }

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
        XCTAssertTrue(waitForLog("screen test: launched \(env["SHEEPDOG_SCREEN_TEST_NONCE"] ?? "")"), "this run's app, not a leftover")
        let allow = XCUIApplication(bundleIdentifier: "com.apple.springboard").buttons["Allow"]
        if allow.waitForExistence(timeout: 5) { allow.tap() }
        for line in (env["SHEEPDOG_SCREEN_TEST_EXPECT"] ?? "").split(separator: "|").map(String.init) {
            XCTAssertTrue(waitForLog(line), "log line: \(line)")
            attach(line)
        }
        let connected = NSPredicate { [self] _, _ in badge.exists || handle.exists }
        if XCTWaiter().wait(for: [expectation(for: connected, evaluatedWith: nil)], timeout: 30) == .completed {
            attach("connected")
            app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.6)).tap()   // the script compares the Mac's screen around it
            attach("after a tap")
        }
        let lines = log.exists ? log.label.split(separator: "\n").filter { $0.hasPrefix("screen ") }.joined(separator: "\n") : ""
        print("STANDARD LOG BEGIN\n\(lines)\nSTANDARD LOG END")
    }

    private func waitForLog(_ text: String, timeout: Double = 120) -> Bool {
        let found = NSPredicate { [self] _, _ in log.exists && log.label.contains(text) }
        return XCTWaiter().wait(for: [expectation(for: found, evaluatedWith: nil)], timeout: timeout) == .completed
    }

    private func attach(_ name: String) {
        let shot = XCTAttachment(screenshot: XCUIScreen.main.screenshot())
        shot.name = name
        shot.lifetime = .keepAlways
        add(shot)
    }
}
