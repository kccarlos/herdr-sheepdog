import XCTest

/// A Mac screen that does not connect (design PR 10, board 7 b), with no
/// daemon and no Mac: the debug hook connects to a closed loopback port, so
/// nothing ever reaches a real Mac's Screen Sharing.
final class ScreenErrorsUITests: XCTestCase {
    /// Port 9 (discard) is closed on the test Mac: a refusal, as when Screen Sharing is off.
    private func launchAgainstAClosedPort(_ arguments: [String] = []) -> XCUIApplication {
        let app = XCUIApplication()
        app.launchArguments += ["-sheepdogNoAnimations"] + arguments
        app.launchEnvironment["SHEEPDOG_SCREEN_TEST_HOST"] = "127.0.0.1"
        app.launchEnvironment["SHEEPDOG_SCREEN_TEST_PORT"] = "9"
        app.launchEnvironment["SHEEPDOG_SCREEN_TEST_ACCOUNT"] = "studio"
        app.launchEnvironment["SHEEPDOG_SCREEN_TEST_PASSWORD"] = "not-a-password"
        app.launch()
        return app
    }

    func testAClosedPortSaysScreenSharingIsOffAndTryAgainAsksForThePassword() throws {
        let app = launchAgainstAClosedPort()
        let title = app.staticTexts["Screen Sharing is off on Test Mac"]
        XCTAssertTrue(title.waitForExistence(timeout: 30), "the refusal comes back in about 3 s")
        XCTAssertTrue(app.buttons["screen.page.tryAgain"].exists)
        XCTAssertTrue(app.buttons["screen.page.showMeHow"].exists)
        XCTAssertTrue(app.buttons["screen.page.done"].exists, "every page has a way out")
        XCTAssertFalse(app.buttons["Standard"].exists)
        attach(app, "screen sharing off")

        // The password was dropped with the failure: Try again asks for it.
        app.buttons["screen.page.tryAgain"].tap()
        XCTAssertTrue(app.staticTexts["Sign in to Test Mac"].waitForExistence(timeout: 10))
        attach(app, "sign in again")
        // Cancel ends it: back where it started (the debug hook shows the status page).
        app.buttons["Cancel"].tap()
        XCTAssertTrue(app.staticTexts["Disconnected."].waitForExistence(timeout: 10))
    }

    /// At the largest text size the page's buttons scroll with it, so Done
    /// is never pushed off the screen.
    func testAtTheLargestTextSizeDoneCanBeReached() throws {
        let app = launchAgainstAClosedPort(["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"])
        XCTAssertTrue(app.staticTexts["Screen Sharing is off on Test Mac"].waitForExistence(timeout: 30))
        let done = app.buttons["screen.page.done"]
        for _ in 0..<6 where !done.isHittable { app.swipeUp() }
        XCTAssertTrue(done.isHittable, "Done scrolls into reach")
        attach(app, "screen sharing off, largest text")
    }

    private func attach(_ app: XCUIApplication, _ name: String) {
        let shot = XCTAttachment(screenshot: app.screenshot())
        shot.name = name
        shot.lifetime = .keepAlways
        add(shot)
    }
}
