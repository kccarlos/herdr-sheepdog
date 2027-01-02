import XCTest

/// The change a question is about, against the fixture daemon: it stands in the card,
/// whole behind See all, and only an answer answers.
final class EditCardUITests: UITestCase {
    private let pane = "p-edit"

    private static func screen(_ rows: [String], file: String = "src/webhook.ts") -> String {
        let rule = String(repeating: "─", count: 72), dashes = String(repeating: "╌", count: 72)
        let name = file.split(separator: "/").last.map(String.init) ?? file
        return ([rule, " Edit file", " \(file)", "", dashes] + rows + [
            dashes, "", " Do you want to make this edit to \(name)?", " ❯ 1. Yes",
            "   2. Yes, and switch to accept edits (auto-approve file edits and common file commands) for this session (shift+tab)",
            "   3. No", "", " tab to amend · esc to cancel",
        ]).joined(separator: "\n")
    }

    private static func lines(_ word: String) -> [String] {
        ["  1 -const \(word) = 0"] + (1 ... 30).map { String(format: "%3d +const \(word)%d = %d", $0, $0, $0) }
    }

    override func setUpWithError() throws {
        continueAfterFailure = false
        guard post("/api/inject/remove", ["pane_id": "none"]) != 0 else { throw XCTSkip("no sheepdog daemon on \(Fixture.host)") }
        _ = post("/api/inject/remove", ["pane_id": pane])
    }

    override func tearDownWithError() throws { _ = post("/api/inject/remove", ["pane_id": pane]) }

    private func open(_ screen: String, _ more: [String] = []) -> XCUIApplication {
        XCTAssertEqual(post("/api/inject/blocked", ["pane_id": pane, "alias": "edits", "kind": "claude", "screen": screen]), 200)
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogAddress", Fixture.host] + more
        app.launch()
        let bar = app.buttons["questions.answer"], yes = app.buttons["approval.option.1"]
        let there = NSPredicate { _, _ in bar.exists || yes.exists }
        expectation(for: there, evaluatedWith: NSNull())
        waitForExpectations(timeout: 20)
        if bar.exists { tapWhenTappable(bar, "the Answer bar") }
        // Not `waitUntilTappable`: at the largest text the answers start below the screen.
        let stands = XCTNSPredicateExpectation(predicate: NSPredicate(format: "exists == true AND isEnabled == true"), object: yes)
        XCTAssertEqual(XCTWaiter().wait(for: [stands], timeout: 10), .completed, "its answers never took a touch")
        return app
    }

    /// Regression: See all or ✕ answers, the answers under the whole change do not, or
    /// another change comes up under a finger and takes its tap.
    // ui-only: a full-screen cover over the card that closes by itself when another change comes, with real touches.
    func testTheWholeChangeAndItsAnswers() throws {
        let app = open(Self.screen(Self.lines("limit")))
        tapWhenTappable(app.buttons["approval.edit.all"], "See all")
        let yes = app.buttons["edit.option.1"]
        XCTAssertTrue(yes.waitForExistence(timeout: 10))
        XCTAssertTrue(yes.waitUntilTappable(timeout: 10), "its answers never took a touch")
        shot(app, "edit-full")
        tapWhenTappable(app.buttons["edit.close"], "Close")
        XCTAssertTrue(yes.waitForNonExistence(timeout: 10))
        XCTAssertTrue(app.buttons["approval.option.1"].exists, "closing it answers nothing")

        tapWhenTappable(app.buttons["approval.edit.all"], "See all")
        XCTAssertTrue(yes.waitForExistence(timeout: 10))
        XCTAssertEqual(post("/api/inject/blocked", ["pane_id": pane, "alias": "edits", "kind": "claude", "screen": Self.screen(Self.lines("wait"))]), 200)
        XCTAssertTrue(yes.waitForNonExistence(timeout: 20), "another change closes it")
        tapWhenTappable(app.buttons["approval.edit.all"], "See all of the new one")
        tapWhenTappable(yes, "Yes under the whole change")
        XCTAssertTrue(yes.waitForNonExistence(timeout: 20), "answered")
    }

    /// Regression: a drag that begins on an answer, or on "more changed lines", and ends on it
    /// presses it. Under the whole change nothing scrolls, so nothing else takes the touch.
    // ui-only: a real touch on a real button.
    func testATouchThatMovedPressesNothing() throws {
        let app = open(Self.screen(Self.lines("limit")))
        func drag(_ button: XCUIElement) {
            // Up, not down: the card stands in a sheet, which a drag down closes, unanswered.
            for (dx, dy) in [(-60.0, 0.0), (20, 0), (0, -14)] {
                let start = button.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5))
                start.press(forDuration: 0.05, thenDragTo: start.withOffset(CGVector(dx: dx, dy: dy)), withVelocity: .slow, thenHoldForDuration: 0.1)
            }
        }
        let all = app.buttons["approval.edit.all"], yes = app.buttons["edit.option.1"]
        XCTAssertTrue(all.waitUntilTappable(timeout: 10))
        drag(all)
        drag(app.buttons["approval.option.1"])
        XCTAssertFalse(yes.waitForExistence(timeout: 2), "the whole change did not open")
        tapWhenTappable(all, "See all")
        XCTAssertTrue(yes.waitForExistence(timeout: 10))
        XCTAssertTrue(yes.waitUntilTappable(timeout: 10))
        drag(yes)
        XCTAssertFalse(yes.waitForNonExistence(timeout: 2), "no drag answered")
        XCTAssertTrue(yes.waitUntilTappable(timeout: 10))
        yes.tap()
        XCTAssertTrue(yes.waitForNonExistence(timeout: 20), "a touch that stands still answers")
    }

    /// Pictures for the boards: short, secret and cut, and the largest text.
    // ui-only: the layout at a real size, up to the largest text: No can be touched beside Yes.
    func testStates() throws {
        for (name, screen) in [
            ("short", Self.screen([" 42  const body = 1", " 43 -await send(body)", " 43 +await retry(body)"])),
            ("env", Self.screen([" 1 -TOKEN=a", " 1 +TOKEN=b"], file: ".env")),
            ("cannot", Self.screen([" 1 -a", " 1 +b"]).components(separatedBy: "\n").suffix(9).joined(separator: "\n")),
            ("long", Self.screen(Self.lines("limit"))),
        ] {
            _ = post("/api/inject/remove", ["pane_id": pane])
            let app = open(screen)
            XCTAssertTrue(app.descendants(matching: .any)["approval.edit"].firstMatch.waitForExistence(timeout: 10), name)
            shot(app, "edit-\(name)")
        }
        let app = open(Self.screen(Self.lines("limit")), ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"])
        tapWhenTappable(app.buttons["approval.edit.all"], "See all")
        XCTAssertTrue(app.buttons["edit.option.1"].waitForExistence(timeout: 10))
        XCTAssertTrue(app.buttons["edit.option.1"].waitUntilTappable(timeout: 10), "its answers never took a touch")
        XCTAssertTrue(app.buttons["edit.option.3"].isHittable, "No stands beside Yes")
        shot(app, "edit-largest")
    }

    private func shot(_ app: XCUIApplication, _ name: String) {
        let picture = XCTAttachment(screenshot: app.screenshot())
        picture.name = name
        picture.lifetime = .keepAlways
        add(picture)
    }

    @discardableResult
    private func post(_ path: String, _ body: [String: Any]) -> Int {
        guard let url = URL(string: "http://\(Fixture.host)" + path) else { return 0 }
        var request = URLRequest(url: url)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = try? JSONSerialization.data(withJSONObject: body)
        var code = 0
        let done = expectation(description: path)
        URLSession.shared.dataTask(with: request) { _, response, _ in
            code = (response as? HTTPURLResponse)?.statusCode ?? 0
            done.fulfill()
        }.resume()
        wait(for: [done], timeout: 10)
        return code
    }
}
