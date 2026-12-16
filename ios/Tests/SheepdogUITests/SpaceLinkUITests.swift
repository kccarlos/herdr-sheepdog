import XCTest

/// A space name opens that space (D), in the offline demo's fixed list
/// (`-sheepdogDemoAttention`, no daemon): the expanded card's "Space · shop"
/// on iPhone, the sidebar's space heading on iPad. Both open Spaces pushed
/// to that space's page; Back goes to the Spaces list.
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

    /// The page of "shop" is up (its agent row), not the list, then Back
    /// shows the list. Fails when the link opens the list unpushed.
    private func assertSpacePageThenList(_ app: XCUIApplication, file: StaticString = #filePath, line: UInt = #line) {
        XCTAssertTrue(app.buttons["space.agent.claude-migration"].waitForExistence(timeout: 15), "the space's page", file: file, line: line)
        XCTAssertFalse(app.buttons["spaces.row.shop"].exists, "pushed past the list", file: file, line: line)
        tapWhenTappable(app.navigationBars.buttons.element(boundBy: 0), "Back", file: file, line: line)
        XCTAssertTrue(app.buttons["spaces.row.shop"].waitForExistence(timeout: 10), "Back goes to the Spaces list", file: file, line: line)
    }

    /// Catches: the card's space line staying plain text, or opening the
    /// sheet without pushing the agent's space.
    func testTheCardsSpaceOpensThatSpace() throws {
        guard UIDevice.current.userInterfaceIdiom == .phone else { throw XCTSkip("the iPhone card; iPad has its sidebar test") }
        let app = launchDemo()
        showAgentsPane(app)
        tapWhenTappable(scrollToVisible(app, app.buttons["flock.agent.claude-migration.toggle"].firstMatch), "the card")
        let link = scrollToVisible(app, app.buttons["flock.agent.claude-migration.space"].firstMatch)
        XCTAssertEqual(link.label, "Open space shop")
        tapWhenTappable(link, "the space link")
        assertSpacePageThenList(app)
    }

    /// Catches: the sidebar heading staying a plain header, or pushing a
    /// space other than the one its agents are in.
    // slow: the demo's launch (~12 s) and the two iPad rotations (~3 s) take half of its ~31 s.
    func testTheSidebarsSpaceHeadingOpensThatSpace() throws {
        guard UIDevice.current.userInterfaceIdiom == .pad else { throw XCTSkip("iPad only") }
        XCUIDevice.shared.orientation = .landscapeLeft
        defer { XCUIDevice.shared.orientation = .portrait }
        let app = launchDemo()
        let heading = app.buttons["sidebar.space.shop"].firstMatch
        XCTAssertTrue(heading.waitForExistence(timeout: 15), "the heading is a button")
        XCTAssertGreaterThanOrEqual(heading.frame.height, 44, "a 44 pt target")
        tapWhenTappable(heading, "the space heading")
        assertSpacePageThenList(app)
    }
}
