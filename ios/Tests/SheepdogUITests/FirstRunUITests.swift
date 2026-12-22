import XCTest

/// What a stranger meets with no daemon, or a daemon the phone cannot use:
/// the first screen says what the app needs and offers the demo, and each
/// failure says the plain fix with a link to it. Needs no daemon checkout
/// (a closed port, or `StubDaemon` inside the test runner), so it runs on
/// Xcode Cloud too.
final class FirstRunUITests: XCTestCase {
    override func setUpWithError() throws {
        continueAfterFailure = false
    }

    private func tapWhenReady(_ element: XCUIElement, _ what: String, timeout: TimeInterval = 15) {
        XCTAssertTrue(element.waitForExistence(timeout: timeout), "\(what) never appeared")
        element.tap()
    }

    func testFirstRunSaysWhatTheAppNeedsAndOffersTheDemo() throws {
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations"]
        app.launch()

        let intro = app.descendants(matching: .any)["settings.firstRun.intro"]
        XCTAssertTrue(intro.waitForExistence(timeout: 15), "the first run explains itself")
        let requirement = app.staticTexts.containing(NSPredicate(format: "label CONTAINS 'sheepdog setup'")).firstMatch
        XCTAssertTrue(requirement.exists, "the first run names `sheepdog setup`")
        XCTAssertTrue(app.descendants(matching: .any)["settings.firstRun.guide"].exists, "a link to the setup guide")
        XCTAssertTrue(app.descendants(matching: .any)["legal.privacy"].waitForExistence(timeout: 5), "the Welcome screen links to the privacy policy")
        let demo = app.buttons["settings.firstRun.tryDemo"]
        XCTAssertTrue(demo.isTappable, "Try the demo is on the first screen without scrolling")
        XCTAssertEqual(app.keyboards.count, 0, "no keyboard covers the first screen")
    }

    func testUnreachableDaemonSaysSameWiFiOrTailscale() throws {
        let app = XCUIApplication()
        // A closed loopback port: nothing answers, as with a daemon that is
        // down or a phone on another network.
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogAddress", "127.0.0.1:9"]
        app.launch()
        tapWhenReady(app.buttons["controls.orb"], "the orb")

        let banner = app.descendants(matching: .any)["banner"]
        XCTAssertTrue(banner.waitForExistence(timeout: 20))
        let fix = app.staticTexts.containing(NSPredicate(format: "label CONTAINS 'same Wi-Fi'")).firstMatch
        XCTAssertTrue(fix.waitForExistence(timeout: 5), "the banner names the fix")
        XCTAssertTrue(app.descendants(matching: .any)["banner.help"].exists, "and links to it")

        // The Agents page reads the computer's link: Reconnecting… inside
        // the 30 s quiet period, then Can't reach with Try now.
        tapWhenReady(app.buttons["main.pane.flock"], "the Agents pane")
        XCTAssertTrue(app.buttons["flock.unreachable.retry"].waitForExistence(timeout: 45))
        XCTAssertTrue(app.staticTexts["Can't reach your computer"].exists)
        XCTAssertTrue(app.descendants(matching: .any)["flock.unreachable.help"].exists)
    }

    func testWrongTokenOpensTheDaemonScreenWithTheFix() throws {
        let stub = try StubDaemon(.wrongToken)
        let host = try stub.start()
        defer { stub.stop() }

        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogAddress", host]
        app.launch()

        // The link finds out by itself, with the voice off: its first probe
        // is refused, and only a new scan helps.
        let sheet = app.descendants(matching: .any)["pairing.scanAgain"]
        XCTAssertTrue(sheet.waitForExistence(timeout: 20), "a refused phone opens \"Please scan again\"")
        XCTAssertTrue(app.staticTexts["Please scan again"].exists)
        XCTAssertTrue(app.buttons["pairing.primary"].exists, "the scanner is one tap away")
    }

    func testNotSheepdogSaysCheckTheAddress() throws {
        let stub = try StubDaemon(.notSheepdog)
        let host = try stub.start()
        defer { stub.stop() }

        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogAddress", host]
        app.launch()
        tapMenuItem(app, menu: "toolbar.more", item: "toolbar.settings")
        tapWhenReady(app.buttons["settings.daemon"], "Daemon")
        tapWhenReady(app.buttons["settings.test"], "Test connection")
        let result = app.descendants(matching: .any)["settings.probe.result"]
        XCTAssertTrue(result.waitForExistence(timeout: 20))
        XCTAssertTrue(app.staticTexts.containing(NSPredicate(format: "label CONTAINS %@", "isn't a sheepdog daemon")).firstMatch.exists)
    }
}
