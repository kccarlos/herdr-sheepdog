import XCTest

/// Pairing by code (dev/reference/ws-contract.md "Pairing"). The Simulator has
/// no camera, so the tests open the code the way the voice page hands it
/// to the app (`sheepdog://pair#…`): the app asks first, then pairs. The
/// first two need no daemon (the code points at a closed port); the
/// walkthrough pairs with the pair fixture daemon over pinned TLS, with a
/// fresh one-time code from its loopback `/api/pair?new=1`.
final class PairingLinkUITests: UITestCase {
    private let deadLink = URL(string: "sheepdog://pair#pair=1&d=deadbeef&n=Studio&k=AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA&e=code&u=127.0.0.1%3A9")!

    /// Opens the link the way another app does, tapping iOS's "Open in
    /// Sheepdog?" if it comes; once more if neither it nor the sheet came.
    private func open(_ link: URL, in app: XCUIApplication) {
        let springboard = XCUIApplication(bundleIdentifier: "com.apple.springboard")
        let open = springboard.buttons["Open"]
        for _ in 0 ..< 2 {
            app.open(link)
            let deadline = Date().addingTimeInterval(10)
            repeat {
                if open.exists {
                    open.tap()
                    return
                }
                if app.descendants(matching: .any)["pairing.confirm"].exists { return }
                usleep(250_000)
            } while Date() < deadline
        }
    }

    override func setUpWithError() throws {
        continueAfterFailure = false
    }

    /// The app asks before it pairs, with animations on: Settings slides
    /// away, then the question shows (queued until Settings reported its
    /// dismissal, not after a guessed delay), stays up while the session
    /// re-renders ten times a second, and declining brings Settings back.
    func testPairingLinkOverSettingsIsQueuedNotDropped() throws {
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogRenderChurnOnPairing", "-sheepdogCountRenders"]
        // The churn starts with the question, not with the app: on a busy
        // CI runner it took a whole core, and XCTest was told that the app
        // runs only after its 60 s ("does not have a process ID").
        // It goes on for as long as the app runs, and XCTest leaves the app
        // running until the next test launches its own: on a three-core CI
        // runner that load lands on the next test's fixture requests. A
        // teardown block ends it even when an assertion fails first, and it
        // is registered before launch() because a launch that fails (no
        // process ID in time) can still leave the app running; it skips the
        // terminate when the app never started.
        addTeardownBlock { if app.state != .notRunning { app.terminate() } }
        app.launch()
        XCTAssertTrue(app.buttons["settings.scan"].waitForExistence(timeout: 10), "first run opens Settings")

        // Nothing is contacted: the test declines.
        open(URL(string: deadLink.absoluteString + "&u=203.0.113.9%3A7777")!, in: app)
        let confirm = app.descendants(matching: .any)["pairing.confirm"]
        XCTAssertTrue(confirm.waitForExistence(timeout: 10), "the question shows after Settings closed")
        XCTAssertTrue(app.staticTexts["Pair with Studio?"].exists, "it names the computer")
        let addresses = app.descendants(matching: .any).matching(identifier: "pairing.address").allElementsBoundByIndex.map(\.label)
        XCTAssertEqual(addresses.count, 2, "\(addresses)")
        XCTAssertTrue(addresses.first?.contains("203.0.113.9:7777") == true && addresses.first?.contains("May be on the internet") == true, "\(addresses)")
        XCTAssertEqual(addresses.last, "127.0.0.1:9")
        let warning = app.descendants(matching: .any)["pairing.internet"]
        XCTAssertTrue(warning.exists, "said above the title too")
        XCTAssertLessThan(warning.frame.maxY, app.staticTexts["pairing.title"].frame.minY, "a long name cannot push it down")
        for i in 0 ..< 10 {
            usleep(200_000)
            XCTAssertTrue(confirm.exists, "the question is still up after \(i * 200 + 200) ms")
        }
        // A sheet closed and opened again can be back between two looks.
        let counts = RenderCounts(app)
        XCTAssertGreaterThan(counts["churn"], 0, "the session re-renders under the question")
        XCTAssertEqual(counts["pairing.appear"], 1, "the question came up once, not again on a re-render")
        app.buttons["pairing.secondary"].tap()
        XCTAssertTrue(app.buttons["settings.scan"].waitForExistence(timeout: 10), "declining returns to the first-run Settings")
    }

    /// The demo covers the app: a link closes it and asks.
    // ui-only: the system hands the link to an app covered by a full-screen cover, which has to close first.
    func testPairingLinkOverTheDemoAsks() throws {
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogDemoSilent", "-sheepdogOpenDemo"]
        app.launch()
        XCTAssertTrue(app.descendants(matching: .any)["demo.header"].waitForExistence(timeout: 15))

        // Not `app.open`: it launches the app again, and that opens the demo again.
        XCUIDevice.shared.system.open(deadLink)
        XCTAssertTrue(app.staticTexts["Pair with Studio?"].waitForExistence(timeout: 10))
        XCTAssertFalse(app.descendants(matching: .any)["demo.header"].exists)
    }

    /// The question can be up while its computer is paired another way: Pair
    /// looks again and does not replace the key. The debug launch shows the
    /// question for `fixture-1`, which has another key.
    // ui-only: a tap on the view's Pair button; the check sits in the view.
    func testPairLooksAgainForAPairedComputer() throws {
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogNoNetwork",
                               "-sheepdogComputers", "Work Mac=127.0.0.1:9", "-sheepdogPairingScreen", "confirm"]
        app.launch()
        XCTAssertTrue(app.staticTexts["Pair with Studio Mac?"].waitForExistence(timeout: 10))
        app.buttons["pairing.primary"].tap()
        XCTAssertTrue(app.staticTexts["Work Mac is already paired"].waitForExistence(timeout: 10))
    }

    func testPairReportsAnUnreachableCode() throws {
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations"]
        app.launch()
        XCTAssertTrue(app.buttons["settings.scan"].waitForExistence(timeout: 10))

        open(deadLink, in: app)
        XCTAssertTrue(app.buttons["pairing.primary"].waitForExistence(timeout: 10))
        app.buttons["pairing.primary"].tap()
        XCTAssertTrue(app.descendants(matching: .any)["pairing.failed"].waitForExistence(timeout: 20))
        XCTAssertTrue(app.staticTexts["None of the code's addresses answered"].exists)
        XCTAssertTrue(app.buttons["pairing.primary"].exists, "Scan again")
    }

    /// Scan → enroll → a TLS-pinned session → Settings shows the pairing →
    /// Remove. The code is one-time, so each run asks for a new one.
    func testPairingWalkthrough() throws {
        let link = try freshLink()
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogShowStreamErrors"]
        app.launch()
        XCTAssertTrue(app.buttons["settings.scan"].waitForExistence(timeout: 10))

        open(link, in: app)
        XCTAssertTrue(app.descendants(matching: .any)["pairing.confirm"].waitForExistence(timeout: 10))
        app.buttons["pairing.primary"].tap()
        let paired = app.descendants(matching: .any)["pairing.paired"]
        XCTAssertTrue(paired.waitForExistence(timeout: 30), "enrolled and signed in")
        XCTAssertTrue(app.staticTexts.containing(NSPredicate(format: "label BEGINSWITH 'Paired with'")).firstMatch.exists)
        app.buttons["pairing.primary"].tap()

        // Settings ▸ Connection: the address, the date and the pin.
        tapMenuItem(app, menu: "toolbar.more", item: "toolbar.settings")
        tapWhenReady(app.buttons["settings.daemon"], "Settings ▸ Connection")
        let line = app.descendants(matching: .any)["settings.pairedLine"]
        XCTAssertTrue(line.waitForExistence(timeout: 10))
        app.buttons["settings.test"].tap()
        XCTAssertTrue(app.staticTexts["Encrypted, key checked."].waitForExistence(timeout: 20), "Test connection goes over pinned TLS with a ticket")

        // Remove: the computer forgets this phone; back to the first run.
        app.buttons["settings.remove"].tap()
        tapWhenReady(app.buttons["settings.remove.confirm"].firstMatch, "Remove")
        // Not a wait for `settings.scan`: the paired screen has that button too.
        XCTAssertTrue(line.waitForNonExistence(timeout: 15), "the paired computer is gone")
        XCTAssertTrue(app.buttons["settings.scan"].waitForExistence(timeout: 15))
    }

    private func tapWhenReady(_ element: XCUIElement, _ what: String, timeout: TimeInterval = 15) {
        let deadline = Date().addingTimeInterval(timeout)
        while Date() < deadline, !(element.exists && element.isTappable) { usleep(200_000) }
        XCTAssertTrue(element.exists, "\(what) never appeared")
        element.tap()
    }

    /// A new pairing code from the pair fixture's loopback-only route, as
    /// the `sheepdog://pair#…` form the voice page hands to the app.
    /// With no pair port given, nothing listening (or something that is
    /// not a sheepdog) skips the test. When the port is given
    /// (`SHEEPDOG_FIXTURE_PAIR_PORT`, as on CI) the daemon must be there, so
    /// that fails too. A daemon that does not answer in 10 s always fails,
    /// naming the error, so a CI failure says which it was.
    private func freshLink() throws -> URL {
        var request = URLRequest(url: URL(string: "http://\(Fixture.pairHost)/api/pair?new=1")!)
        request.timeoutInterval = 10
        var body: Data?
        var failure: Error?
        let done = expectation(description: "pair code")
        URLSession.shared.dataTask(with: request) { data, _, error in
            body = data
            failure = error
            done.fulfill()
        }.resume()
        // The request's own 10 s timeout bounds the wait; the extra seconds
        // only let its error arrive.
        let waited = XCTWaiter().wait(for: [done], timeout: 15)
        guard waited == .completed else {
            XCTFail("the pair fixture on \(Fixture.pairHost) answered nothing within 15 s (\(waited))")
            throw URLError(.timedOut)
        }
        if (failure as? URLError)?.code == .cannotConnectToHost {
            if Fixture.pairPortGiven {
                XCTFail("no pair fixture daemon on \(Fixture.pairHost), though SHEEPDOG_FIXTURE_PAIR_PORT names it")
                throw URLError(.cannotConnectToHost)
            }
            throw XCTSkip("no pair fixture daemon on \(Fixture.pairHost)")
        }
        if let failure {
            XCTFail("the pair fixture on \(Fixture.pairHost) did not hand out a code: \(failure)")
            throw failure
        }
        guard let body, let object = try? JSONSerialization.jsonObject(with: body) as? [String: Any],
              let link = object["link"] as? String, let hash = link.firstIndex(of: "#")
        else {
            if Fixture.pairPortGiven {
                XCTFail("the pair fixture on \(Fixture.pairHost) answered no pairing link: \(String(decoding: body ?? Data(), as: UTF8.self).prefix(200))")
                throw URLError(.cannotParseResponse)
            }
            throw XCTSkip("no pair fixture daemon on \(Fixture.pairHost)")
        }
        return try XCTUnwrap(URL(string: "sheepdog://pair" + link[hash...]))
    }
}
