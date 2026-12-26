import XCTest

/// The one-time AI-services consent: the first real connection asks, Agree
/// goes on, Not now asks again, and the demo never asks (withdrawing is
/// `AIConsentTests` and `VoiceConsentTests`). Needs no daemon (a closed loopback
/// port): the screen comes before anything is sent.
final class ConsentUITests: UITestCase {
    /// An iPad is tested in landscape: in portrait a relaunched app opens
    /// with the sidebar over the conversation, and the first tap closes it.
    override func setUpWithError() throws {
        continueAfterFailure = false
        if UIDevice.current.userInterfaceIdiom == .pad { XCUIDevice.shared.orientation = .landscapeLeft }
    }

    override func tearDown() {
        if UIDevice.current.userInterfaceIdiom == .pad { XCUIDevice.shared.orientation = .portrait }
    }

    private func launchConfigured(_ extra: [String] = []) -> XCUIApplication {
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogAskConsent", "-sheepdogAddress", "127.0.0.1:9"] + extra
        app.launch()
        return app
    }

    /// `TEST_RUNNER_SHEEPDOG_CONSENT_SHOTS=<directory>` saves screenshots there.
    private func shot(_ name: String) {
        guard let dir = ProcessInfo.processInfo.environment["SHEEPDOG_CONSENT_SHOTS"] else { return }
        try? XCUIScreen.main.screenshot().pngRepresentation.write(to: URL(fileURLWithPath: dir).appendingPathComponent(name + ".png"))
    }

    private func consentScreen(_ app: XCUIApplication) -> XCUIElement {
        app.descendants(matching: .any)["consent.screen"]
    }

    func testFirstRealConnectAsksAndAgreeGoesOn() throws {
        let app = launchConfigured()
        tapWhenTappable(app.buttons["controls.orb"], "the orb")
        XCTAssertTrue(consentScreen(app).waitForExistence(timeout: 15), "the first real connect shows the consent")
        XCTAssertTrue(app.staticTexts["Your voice goes to AI services"].exists)
        XCTAssertTrue(app.descendants(matching: .any)["consent.learnMore"].exists, "Learn more")
        // The text is exactly true: the push relay, the gateway and photos are named.
        for phrase in ["push relay", "forwards notifications it cannot read", "Never your screens, commands or questions", "task titles and pull request links", "the Sheepdog project's shared one", "reads it in passing and stores no questions, answers, plans or files", "its code is open source", "keeps your computer's name", "passes it to its own AI service"] {
            let match = app.staticTexts.containing(NSPredicate(format: "label CONTAINS %@", phrase))
            XCTAssertTrue(match.firstMatch.exists, "the consent says: \(phrase)")
        }
        XCTAssertFalse(app.staticTexts.containing(NSPredicate(format: "label CONTAINS 'runs no server'")).firstMatch.exists)
        // Nothing is sent before Agree: no connection banner yet.
        XCTAssertFalse(app.descendants(matching: .any)["banner"].exists)

        // Not now sends nothing, and the next tap asks again.
        tapWhenTappable(app.buttons["consent.notNow"], "Not now")
        XCTAssertTrue(consentScreen(app).waitForNonExistence(timeout: 5))
        XCTAssertFalse(app.descendants(matching: .any)["banner"].exists, "nothing was sent")
        tapWhenTappable(app.buttons["controls.orb"], "the orb")
        XCTAssertTrue(consentScreen(app).waitForExistence(timeout: 10), "it asks again")

        tapWhenTappable(app.buttons["consent.agree"], "Agree")
        // Agree goes on with the connect that asked: a closed port, so the
        // banner with the plain fix.
        XCTAssertTrue(app.descendants(matching: .any)["banner"].waitForExistence(timeout: 20), "Agree continues the connect")
        XCTAssertFalse(consentScreen(app).exists)
    }

    func testDemoNeverAsks() throws {
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogDemoSilent", "-sheepdogAskConsent"]
        app.launch()
        tapWhenTappable(app.buttons["settings.firstRun.tryDemo"], "Try the demo")
        XCTAssertTrue(app.descendants(matching: .any)["demo.header"].waitForExistence(timeout: 15))
        XCTAssertFalse(consentScreen(app).exists, "the demo needs no consent")
        // A suggested question is a typed line: it goes through too. The
        // sent line in the conversation is the state to wait for: a consent
        // screen stops the line before it is sent. (A fixed 3 s wait here
        // also passed when neither tap landed.)
        // An iPad has no tab bar: the demo is already on the conversation.
        if UIDevice.current.userInterfaceIdiom == .phone { tapVisible(app, "main.pane.conversation") }
        tapVisible(app, "demo.question.1")
        let sent = app.descendants(matching: .any).matching(NSPredicate(format: "identifier == 'bubble.shepherd' AND label CONTAINS %@", "Why did the migration fail?")).firstMatch
        XCTAssertTrue(sent.waitForExistence(timeout: 15), "the suggested question is sent")
        XCTAssertFalse(consentScreen(app).exists, "the demo needs no consent to send a line")
    }

    /// Settings > Privacy says what an AI personal assistant gets.
    // ui-only: that the section is on the screen a person reaches from Settings; no unit test sees a SwiftUI Form.
    func testSettingsPrivacyHasTheAssistantsSection() throws {
        let app = launchConfigured()
        openPrivacy(app)
        let section = app.staticTexts["privacy.assistants"]
        XCTAssertTrue(section.waitForExistence(timeout: 5), "the section about AI personal assistants")
    }

    private func openPrivacy(_ app: XCUIApplication) {
        tapMenuItem(app, menu: "toolbar.more", item: "toolbar.settings")
        let row = app.buttons["settings.privacy"]
        for _ in 0 ..< 8 where !row.isTappable { app.swipeUp() }
        tapWhenTappable(row, "Privacy")
        XCTAssertTrue(app.descendants(matching: .any)["privacy.list"].waitForExistence(timeout: 10))
    }

    /// Taps the copy of `id` that can be tapped: the demo's cover keeps a
    /// second copy of the main view under it.
    private func tapVisible(_ app: XCUIApplication, _ id: String, timeout: TimeInterval = 10, file: StaticString = #filePath, line: UInt = #line) {
        let matches = app.buttons.matching(identifier: id)
        XCTAssertTrue(matches.firstMatch.waitForExistence(timeout: timeout), "no \(id)", file: file, line: line)
        let deadline = Date().addingTimeInterval(timeout)
        repeat {
            for i in (0 ..< matches.count).reversed() where matches.element(boundBy: i).isTappable {
                matches.element(boundBy: i).tap()
                return
            }
            usleep(150_000) // sleep-ok: poll interval; the loop ends on a tappable copy or the deadline
        } while Date() < deadline
        XCTFail("no visible \(id)", file: file, line: line)
    }

    /// Light, dark and the largest text size, for the review of the consent
    /// screen and Settings > Privacy. Only with `TEST_RUNNER_SHEEPDOG_CONSENT_SHOTS` set.
    func testScreenshots() throws {
        try XCTSkipIf(ProcessInfo.processInfo.environment["SHEEPDOG_CONSENT_SHOTS"] == nil, "screenshots only on request")
        let variants: [(String, [String])] = [
            ("light", []),
            ("dark", ["-sheepdogDark"]),
            ("xxxl", ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"]),
        ]
        defer { XCUIDevice.shared.appearance = .light }
        for (name, args) in variants {
            XCUIDevice.shared.appearance = name == "dark" ? .dark : .light
            let app = launchConfigured(args)
            tapWhenTappable(app.buttons["controls.orb"], "the orb")
            XCTAssertTrue(consentScreen(app).waitForExistence(timeout: 15))
            shot("consent-\(name)")
            app.swipeUp()
            shot("consent-\(name)-2")
            app.terminate()

            let settings = launchConfigured(args)
            openPrivacy(settings)
            shot("privacy-\(name)")
            settings.swipeUp()
            shot("privacy-\(name)-2")
            settings.terminate()
        }
    }
}
