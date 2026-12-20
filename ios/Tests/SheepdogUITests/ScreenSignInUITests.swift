import XCTest

/// The Mac password stays out of iCloud Keychain and Passwords: after Connect
/// iOS must not offer "Save Password?" (it did with the .username and
/// .password content types, on the iPhone and the simulator).
final class ScreenSignInUITests: XCTestCase {
    func testConnectOffersNoSavePasswordPrompt() throws {
        let app = XCUIApplication(bundleIdentifier: sheepdogBundleID)
        app.launchArguments += ["-sheepdogScreenSignIn", "-sheepdogNoAnimations"]
        app.launch()
        tapWhenTappable(app.buttons["fixture.signIn"], "Sign in")
        typeWhenFocused(app.textFields["Mac account name"], "studio")
        typeWhenFocused(app.secureTextFields["Password"], "not-a-real-password")
        tapWhenTappable(app.buttons["screen.connect"], "Connect")
        XCTAssertTrue(app.staticTexts["Connected 1"].waitForExistence(timeout: 10))
        // The offer, when it comes, slides up a moment after the page closes.
        let offer = app.descendants(matching: .any).matching(NSPredicate(format: "label CONTAINS[c] 'Save Password'")).firstMatch
        XCTAssertFalse(offer.waitForExistence(timeout: 5), "iOS offered to save the Mac password")
    }
}
