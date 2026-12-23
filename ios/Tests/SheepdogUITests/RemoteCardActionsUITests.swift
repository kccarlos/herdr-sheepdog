import XCTest

/// Pin and seen on another computer's agent card (reach pass B2): each goes
/// to that agent's own computer, never to the voice computer. Two
/// `StubDaemon`s with an unseen, finished agent on the same pane id; no
/// fixture daemon.
final class RemoteCardActionsUITests: UITestCase {
    private var stubs: [StubDaemon] = []

    override func setUpWithError() throws {
        continueAfterFailure = false
    }

    override func tearDownWithError() throws {
        stubs.forEach { $0.stop() }
        stubs = []
    }

    private func agents(_ alias: String, pinned: Bool) -> String {
        #"[{"pane_id":"p1","alias":"\#(alias)","kind":"claude","state":"done","attention":{"group":"done","unread":true,"pinned":\#(pinned),"turn":2,"seen":1}}]"#
    }

    private func waitFor(_ what: String, _ condition: @escaping () -> Bool) {
        let met = XCTNSPredicateExpectation(predicate: NSPredicate { _, _ in condition() }, object: nil)
        XCTAssertEqual(XCTWaiter().wait(for: [met], timeout: 10), .completed, what)
    }

    /// Catches: a card on another computer offering no Pin (the old
    /// `computer == nil` gate), or its pin or seen mark going to the voice
    /// computer. (The pin showing at once is the unit test's.)
    // slow: two stub computers must both connect before the second one's card can be used (19 s on an iPhone 13, up to 35 s on a simulator).
    func testPinAndSeenOnAnotherComputersCardGoToThatComputer() throws {
        let work = try StubDaemon(.computer(name: "Work Mac", agents: agents("work-docs", pinned: false), questions: "[]"))
        let home = try StubDaemon(.computer(name: "Home Mac", agents: agents("home-docs", pinned: false), questions: "[]"))
        // Home Mac's next state shows the pin, as a real daemon's would.
        let pinned = agents("home-docs", pinned: true)
        home.attentionHandler = { [unowned home] _, route in
            if route == "pin" { home.agentsState = pinned }
        }
        stubs = [work, home]
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogComputers",
                               "Work Mac=\(try work.start());Home Mac=\(try home.start())"]
        app.launch()
        if UIDevice.current.userInterfaceIdiom == .pad {
            // iPad: the All agents pane shows the same cards.
            tapWhenTappable(app.descendants(matching: .any)["sidebar.allAgents"].firstMatch, "All agents")
        } else {
            showAgentsPane(app)
        }

        let toggle = app.buttons["flock.agent.home-docs.toggle"].firstMatch
        XCTAssertTrue(toggle.waitForExistence(timeout: 15), "Home Mac's agent is listed")
        tapWhenTappable(scrollToVisible(app, toggle), "home-docs's card")
        waitFor("expanding the card marks it seen on Home Mac") { home.requests("POST /api/agents/p1/seen") == 1 }

        let pin = app.buttons["flock.agent.home-docs.pinButton"].firstMatch
        tapWhenTappable(revealAboveCapsule(app, scrollToVisible(app, pin)), "Pin to top")
        XCTAssertTrue(app.descendants(matching: .any)["flock.agent.home-docs.pinned"].waitForExistence(timeout: 10), "the pin glyph")
        waitFor("Home Mac got the pin") { home.requests("POST /api/agents/p1/pin") == 1 }
        XCTAssertEqual(work.requests("POST /api/agents/"), 0, "nothing went to the voice computer")
    }

    /// Catches: the Files sheet of another computer's card not saying whose
    /// files it shows.
    // slow: two stub computers must both connect first, as above.
    // ui-only: navigation; only the card's own sheet says whether it passes its computer to the header.
    func testFilesOnAnotherComputersCardNameThatComputer() throws {
        let work = try StubDaemon(.computer(name: "Work Mac", agents: agents("work-docs", pinned: false), questions: "[]"))
        let home = try StubDaemon(.computer(name: "Home Mac", agents: agents("home-docs", pinned: false), questions: "[]"))
        work.helloFeatures = ["files"]
        home.helloFeatures = ["files"]
        stubs = [work, home]
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogComputers",
                               "Work Mac=\(try work.start());Home Mac=\(try home.start())"]
        app.launch()
        if UIDevice.current.userInterfaceIdiom == .pad {
            tapWhenTappable(app.descendants(matching: .any)["sidebar.allAgents"].firstMatch, "All agents")
        } else {
            showAgentsPane(app)
        }

        let toggle = app.buttons["flock.agent.home-docs.toggle"].firstMatch
        XCTAssertTrue(toggle.waitForExistence(timeout: 15), "Home Mac's agent is listed")
        tapWhenTappable(scrollToVisible(app, toggle), "home-docs's card")
        let files = app.buttons["flock.agent.home-docs.files"].firstMatch
        tapWhenTappable(revealAboveCapsule(app, scrollToVisible(app, files)), "Files")
        let header = app.descendants(matching: .any).matching(NSPredicate(format: "label == %@", "home-docs, Home Mac")).firstMatch
        XCTAssertTrue(header.waitForExistence(timeout: 10), "the sheet's header names Home Mac")
    }
}
