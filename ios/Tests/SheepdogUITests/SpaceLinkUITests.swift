import XCTest

/// A space name opens that space (D), in the offline demo's fixed list
/// (`-sheepdogDemoAttention`, no daemon): the expanded card's "Space · shop"
/// opens Spaces pushed to that space's page; Back goes to the Spaces list.
/// iPhone; the iPad's sidebar heading is in IPadUITests.
final class SpaceLinkUITests: XCTestCase {
    override func setUpWithError() throws {
        continueAfterFailure = false
    }

    private func launchDemo() -> XCUIApplication {
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogDemoSilent", "-sheepdogDemoAttention", "-sheepdogOpenDemo"]
        app.launch()
        XCTAssertTrue(app.descendants(matching: .any)["demo.header"].waitForExistence(timeout: 20), "the demo opened")
        return app
    }

    /// Catches: the card's space line staying plain text, or opening the
    /// sheet without pushing the agent's space.
    // slow: the demo's launch takes ~12 s of its ~21 s (31 s at most in 20 runs on a loaded Mac).
    func testTheCardsSpaceOpensThatSpace() throws {
        guard UIDevice.current.userInterfaceIdiom == .phone else { throw XCTSkip("iPhone; IPadUITests has the sidebar's") }
        let app = launchDemo()
        showAgentsPane(app)
        tapWhenTappable(scrollToVisible(app, app.buttons["flock.agent.claude-migration.toggle"].firstMatch), "the card")
        let link = scrollToVisible(app, app.buttons["flock.agent.claude-migration.space"].firstMatch)
        XCTAssertEqual(link.label, "Open space shop")
        tapWhenTappable(link, "the space link")
        XCTAssertTrue(app.buttons["space.agent.claude-migration"].waitForExistence(timeout: 15), "the space's page")
        XCTAssertFalse(app.buttons["spaces.row.shop"].exists, "pushed past the list")
        tapWhenTappable(app.navigationBars.buttons.element(boundBy: 0), "Back")
        XCTAssertTrue(app.buttons["spaces.row.shop"].waitForExistence(timeout: 10), "Back goes to the Spaces list")
    }
}
