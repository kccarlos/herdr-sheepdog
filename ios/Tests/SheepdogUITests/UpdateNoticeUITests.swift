import XCTest

/// Settings' update line, against `StubDaemon` (no daemon checkout, so it
/// runs on Xcode Cloud too): shown when `/api/state` reports a newer
/// release. No line without an update, and none in the demo without
/// `-sheepdogDemoUpdate`, are the unit tests' (UpdateNoticeTests,
/// DemoUpdateFlagTests, DemoDaemonTests.testUpdateOnlyWhenARecordingSetsOne):
/// here they could only be checked as an absence after a fixed wait.
final class UpdateNoticeUITests: UITestCase {
    override func setUpWithError() throws {
        continueAfterFailure = false
    }

    private func tapWhenReady(_ element: XCUIElement, _ what: String, timeout: TimeInterval = 15) {
        XCTAssertTrue(element.waitForExistence(timeout: timeout), "\(what) never appeared")
        element.tap()
    }

    /// `-sheepdogDemoUpdate`: the offline demo shows the notice, for the
    /// launch video's shot 10b without an older daemon. On the same launch,
    /// the capsule's menu: the silent demo starts its voice session by itself,
    /// and End swaps the session's controls. Which controls and what is in ⋯
    /// are the unit tests' (VoiceMenuControlsTests, BarMenuButtonTests).
    func testDemoUpdateFlagShowsTheNotice() throws {
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogDemoSilent", "-sheepdogOpenDemo", "-sheepdogDemoPaused", "-sheepdogDemoUpdate"]
        app.launch()
        let banner = app.descendants(matching: .any)["updateNotice"]
        XCTAssertTrue(banner.waitForExistence(timeout: 15), "the update notice in the demo")
        XCTAssertTrue(banner.label.contains("v0.1.17") || app.staticTexts.containing(NSPredicate(format: "label CONTAINS 'v0.1.17'")).firstMatch.exists)
        if let dir = ProcessInfo.processInfo.environment["SHEEPDOG_DEMO_SHOTS"] {
            sleep(1)
            let suffix = ProcessInfo.processInfo.environment["SHEEPDOG_DEMO_SHOTS_SUFFIX"] ?? "light"
            try? app.screenshot().pngRepresentation.write(to: URL(fileURLWithPath: dir).appendingPathComponent("demo-update-\(suffix).png"))
        }

        openVoiceMenu(app, showing: "voice.stop")
        XCTAssertTrue(app.buttons["voice.newConversation"].exists)
        XCTAssertEqual(app.buttons.matching(identifier: "voice.start").count, 0)
        tapMenuItem(app, menu: "voice.menu", item: "controls.end")
        XCTAssertTrue(app.buttons["controls.end"].waitForNonExistence(timeout: 10), "the menu closes")
        openVoiceMenu(app, showing: "voice.start")
        XCTAssertTrue(app.buttons["voice.newConversation"].exists)
        XCTAssertEqual(app.buttons.matching(identifier: "voice.stop").count, 0, "no Stop once the session has ended")
    }

    /// Opens the capsule's menu and waits for `item`. The demo's cover keeps a
    /// second copy of the button in the tree: tap the one on screen.
    private func openVoiceMenu(_ app: XCUIApplication, showing item: String) {
        XCTAssertTrue(waitForCapsule(app) { _ in true }, "the capsule never settled")
        guard let menu = app.buttons.matching(identifier: "voice.menu").allElementsBoundByIndex.last(where: \.isTappable) else {
            return XCTFail("no capsule menu on screen")
        }
        tapWhenTappable(menu, "the capsule's menu")
        XCTAssertTrue(app.buttons[item].waitForExistence(timeout: 10), "no \(item) in the capsule's menu")
    }

    func testSettingsShowsAnAvailableUpdate() throws {
        let stub = try StubDaemon(.daemon(update: #"{"current":"v0.1.4","latest":"v0.1.5","available":true,"how":"brew upgrade sheepdog","auto_restart":true}"#))
        let host = try stub.start()
        defer { stub.stop() }

        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogAddress", host]
        app.launch()
        tapMenuItem(app, menu: "toolbar.more", item: "toolbar.settings")

        let line = app.descendants(matching: .any)["settings.update"]
        XCTAssertTrue(line.waitForExistence(timeout: 15), "the update line")
        XCTAssertTrue(line.label.contains("sheepdog v0.1.5 is available"), line.label)
        XCTAssertTrue(line.label.contains("brew upgrade sheepdog"), line.label)
        XCTAssertTrue(line.label.contains("restarts itself when idle"), line.label)

        let shot = XCTAttachment(screenshot: app.screenshot())
        shot.name = "settings-update"
        shot.lifetime = .keepAlways
        add(shot)
        if let dir = ProcessInfo.processInfo.environment["SHEEPDOG_SHOTS_DIR"], !dir.isEmpty {
            try? app.screenshot().pngRepresentation.write(to: URL(fileURLWithPath: dir).appendingPathComponent("settings-update.png"))
        }
    }
}
