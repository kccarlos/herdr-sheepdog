import XCTest

/// Later and Put away on the Agents page against a `StubDaemon`. First of all
/// the safety rule (dev/reference/ws-contract.md "Later and Put away"): the
/// card that can be swiped is made of answer buttons, so a touch that moved
/// must never answer.
final class RowSwipeUITests: UITestCase {
    private var stub: StubDaemon!

    override func setUpWithError() throws {
        continueAfterFailure = false
    }

    override func tearDownWithError() throws {
        stub?.stop()
        stub = nil
    }

    private static let question = #"{"id":"q1","pane_id":"p1","kind":"answer_prompt","agent":"shop","question":"Run npm test?","summary":"shop asks to run npm test.","created_at":"2026-10-23T09:00:00Z","own_words":"decline","options":[{"index":1,"label":"Yes"},{"index":2,"label":"No"}]}"#

    private static func agents(later: Bool = false, away: Bool = false, more: Int = 0) -> String {
        let until = ISO8601DateFormatter().string(from: Date().addingTimeInterval(3600))
        let off = later ? #","later":{"pending_id":"q1","until":"\#(until)"}"# : ""
        let gone = away ? #","put_away":true"# : ""
        return #"[{"pane_id":"p1","alias":"shop","kind":"claude","state":"blocked","attention":{"group":"needs_you","unread":false,"pinned":false,"turn":1,"seen":1\#(off)}},"#
            + #"{"pane_id":"p2","alias":"migrate","kind":"codex","state":"done","attention":{"group":"done","unread":\#(away ? "false" : "true"),"pinned":false,"turn":2,"seen":\#(away ? 2 : 1)\#(gone)}}"#
            + (0 ..< more).map { #",{"pane_id":"m\#($0)","alias":"more\#($0)","kind":"codex","state":"done","attention":{"group":"done","unread":false,"pinned":false,"turn":1,"seen":1}}"# }.joined() + "]"
    }

    /// The Agents page of a computer that serves `agent-later` as the daemon does.
    private func launch(_ arguments: [String] = [], more: Int = 0) throws -> XCUIApplication {
        stub = try StubDaemon(.computer(name: "Work Mac", agents: Self.agents(more: more), questions: "[\(Self.question)]"))
        stub.helloFeatures = ["agent-later"]
        stub.routeHandler = { [unowned stub = stub!] method, path, body in
            guard method == "POST" else { return nil }
            if path.hasSuffix("/p2/put-away") {
                let on = body.contains(#""on":true"#)
                stub.agentsState = Self.agents(away: on)
                return (200, #"{"ok":true,"attention":{"group":"done","unread":\#(!on),"pinned":false,"turn":2,"seen":\#(on ? 2 : 1)\#(on ? #","put_away":true"# : "")},"undo":{"on":\#(!on),"turn":2}}"#)
            }
            return nil
        }
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogComputers", "Work Mac=\(try stub.start())"] + arguments
        app.launch()
        if UIDevice.current.userInterfaceIdiom == .pad {
            tapWhenTappable(app.descendants(matching: .any)["sidebar.allAgents"].firstMatch, "All agents")
        } else {
            showAgentsPane(app)
        }
        return app
    }

    private func yes(_ app: XCUIApplication) -> XCUIElement {
        app.buttons.matching(NSPredicate(format: "identifier ENDSWITH '.option.1'")).firstMatch
    }

    /// Catches: a drag that begins on Yes and ends on it answering, sideways or
    /// down, and a tap on a pale answer of an open row answering instead of
    /// closing it. The button is wide: each of these drags also ends on it, where
    /// a plain SwiftUI button fires.
    // ui-only: a real touch on a real button inside a scroll view, which no unit test has; the way back to the button is `RowSwipeTests`'.
    // slow: one launch and nine touches.
    func testATouchThatMovedNeverAnswers() throws {
        let app = try launch()
        let yes = yes(app)
        XCTAssertTrue(yes.waitForExistence(timeout: 20))
        XCTAssertTrue(yes.waitUntilTappable(timeout: 10))
        let later = app.buttons["flock.agent.shop.swipe"].firstMatch
        let times = app.buttons["later.hour"].firstMatch
        for (dx, dy) in [(-20.0, 0.0), (-60, 0), (-200, 0), (20, 0), (0, 18), (-14, 12)] {
            let start = yes.coordinate(withNormalizedOffset: CGVector(dx: 0.85, dy: 0.5))
            start.press(forDuration: 0.05, thenDragTo: start.withOffset(CGVector(dx: dx, dy: dy)), withVelocity: .slow, thenHoldForDuration: 0.1)
            if dx == -200 {
                // The long one opens the times. They lie over the answers, so a tap on Yes would choose one: tap beside them.
                XCTAssertTrue(times.waitUntilTappable(timeout: 5), "over half of the row opens the times")
                app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.12)).tap()
                XCTAssertTrue(times.waitForNonExistence(timeout: 5), "a tap beside the times closes them")
            } else if later.waitForExistence(timeout: 1) {
                // It is open. The first tap, on the pale answer, only closes it.
                XCTAssertFalse(times.exists, "no times after (\(dx), \(dy))")
                yes.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).tap()
            }
            XCTAssertTrue(later.waitForNonExistence(timeout: 5), "the row is closed after (\(dx), \(dy))")
            XCTAssertEqual(stub.requests("POST /api/agents/p1/later"), 0, "no drag put it off, here (\(dx), \(dy))")
        }
        // A flick: its last step passes the 10 pt as the finger leaves.
        XCTAssertTrue(yes.waitUntilTappable(timeout: 10))
        let middle = yes.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5))
        middle.press(forDuration: 0, thenDragTo: middle.withOffset(CGVector(dx: 0, dy: 14)), withVelocity: .fast, thenHoldForDuration: 0)
        XCTAssertFalse(yes.waitForNonExistence(timeout: 1), "the card still asks after a flick")
        XCTAssertEqual(stub.answerBodies(), [], "a flick does not answer")
        // A tap that stands still answers, and it is the only answer there was:
        // whatever a drag had sent would be here before it.
        XCTAssertTrue(yes.waitUntilTappable(timeout: 10))
        yes.tap()
        let one = XCTNSPredicateExpectation(predicate: NSPredicate { [stub] _, _ in !stub!.answerBodies().isEmpty }, object: nil)
        XCTAssertEqual(XCTWaiter().wait(for: [one], timeout: 10), .completed, "the tap answers")
        XCTAssertEqual(stub.answerBodies().count, 1)
        XCTAssertEqual(stub.requests("POST /api/agents/p1/later"), 0, "nor did a drag put it off")
    }

    /// Catches: the user's own words sent by a touch that moved (they go out by a way of
    /// their own), answers that stay dead after a flick, and a tap on another row that
    /// opens it instead of only closing the swipe.
    // ui-only: real touches, a flick's speed and the keyboard.
    // slow: one launch, words typed and four touches.
    func testOwnWordsAFlickAndATapBeside() throws {
        let app = try launch()
        let yes = yes(app)
        XCTAssertTrue(yes.waitUntilTappable(timeout: 20))
        let later = app.buttons["flock.agent.shop.swipe"].firstMatch
        func swipe(_ button: XCUIElement) {
            let start = button.coordinate(withNormalizedOffset: CGVector(dx: 0.85, dy: 0.5))
            start.press(forDuration: 0.05, thenDragTo: start.withOffset(CGVector(dx: -60, dy: 0)), withVelocity: .slow, thenHoldForDuration: 0.1)
            XCTAssertTrue(later.waitForExistence(timeout: 5), "the row is open")
        }
        let other = app.descendants(matching: .any)["flock.agent.migrate"].firstMatch
        let height = other.frame.height
        swipe(yes)
        app.buttons["flock.agent.migrate.toggle"].firstMatch.coordinate(withNormalizedOffset: CGVector(dx: 0.3, dy: 0.5)).tap()
        XCTAssertTrue(later.waitForNonExistence(timeout: 5), "a tap beside closes the row")
        XCTAssertEqual(other.frame.height, height, accuracy: 1, "and does not open the other")

        let field = app.descendants(matching: .any).matching(NSPredicate(format: "identifier ENDSWITH '.ownWords'")).firstMatch
        tapWhenTappable(field, "the field")
        field.typeText("Use pnpm")
        let send = app.buttons.matching(NSPredicate(format: "identifier ENDSWITH '.sendOwnWords'")).firstMatch
        XCTAssertTrue(send.waitUntilTappable(timeout: 10))
        swipe(send)
        send.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).tap()
        XCTAssertTrue(later.waitForNonExistence(timeout: 5), "a tap on its own card closes it")

        send.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).press(forDuration: 0, thenDragTo: send.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5))
            .withOffset(CGVector(dx: 0, dy: 14)), withVelocity: .fast, thenHoldForDuration: 0)
        XCTAssertEqual(stub.answerBodies(), [], "neither touch sent the words")
        XCTAssertTrue(send.waitUntilTappable(timeout: 10), "the answers live again after a flick")
        send.tap()
        let one = XCTNSPredicateExpectation(predicate: NSPredicate { [stub] _, _ in !stub!.answerBodies().isEmpty }, object: nil)
        XCTAssertEqual(XCTWaiter().wait(for: [one], timeout: 10), .completed, "a tap sends them")
        XCTAssertEqual(stub.answerBodies().count, 1)
    }

    /// Catches: a list that does not scroll, because the rows' swipe keeps every touch on it
    /// (a `DragGesture` did, wherever the finger began), and one that scrolls while a row is swiped.
    // ui-only: who gets a real touch, the row or the list around it.
    // slow: one launch and eleven drags.
    func testADragUpOnACardScrollsTheList() throws {
        let isPad = UIDevice.current.userInterfaceIdiom == .pad
        let app = try launch(more: isPad ? 60 : 20)
        let yes = yes(app)
        XCTAssertTrue(yes.waitUntilTappable(timeout: 20))
        let list = app.scrollViews[isPad ? "allAgents.grid" : "flock.list"].firstMatch
        let header = app.descendants(matching: .any)["flock.section.done"].firstMatch
        let card = app.descendants(matching: .any)["flock.agent.shop"].firstMatch
        let row = app.buttons["flock.agent.migrate.toggle"].firstMatch
        let later = app.buttons["flock.agent.shop.swipe"].firstMatch
        let away = app.buttons["flock.agent.migrate.swipe"].firstMatch
        let last = app.buttons["flock.agent.more\(isPad ? 59 : 19).toggle"].firstMatch
        XCTAssertTrue(app.buttons["flock.agent.more0.toggle"].firstMatch.exists, "its rows are there")
        XCTAssertTrue(!last.exists || last.frame.minY > app.frame.maxY, "the list is longer than the screen")
        let top = header.frame.minY
        // Left of the cards. On iPad the grid's frame goes under the sidebar.
        let margin = app.coordinate(withNormalizedOffset: .zero).withOffset(CGVector(dx: card.frame.minX - 10, dy: list.frame.minY + 40))

        /// How far the list went up. Then it goes back, by its margin, where no card is.
        func moves(_ from: XCUICoordinate, _ way: CGVector = CGVector(dx: 0, dy: -200), flick: Bool = false) -> CGFloat {
            from.press(forDuration: flick ? 0 : 0.05, thenDragTo: from.withOffset(way), withVelocity: flick ? .fast : .slow, thenHoldForDuration: flick ? 0 : 0.1)
            let moved = top - (header.exists ? header.frame.minY : -.infinity)
            for _ in 0 ..< 12 where !header.exists || abs(header.frame.minY - top) > 1 {
                margin.press(forDuration: 0.05, thenDragTo: margin.withOffset(CGVector(dx: 0, dy: list.frame.height * 0.7)), withVelocity: .default, thenHoldForDuration: 0.1)
            }
            XCTAssertEqual(header.frame.minY, top, accuracy: 1, "the list is back at its top")
            return moved
        }
        let middle = CGVector(dx: 0.5, dy: 0.5)
        var moved: [(String, CGFloat)] = []
        moved.append(("the section's title", moves(header.coordinate(withNormalizedOffset: middle))))
        moved.append(("the card's head", moves(card.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0)).withOffset(CGVector(dx: 0, dy: 24)))))
        moved.append(("Yes", moves(yes.coordinate(withNormalizedOffset: middle))))
        moved.append(("a row", moves(row.coordinate(withNormalizedOffset: middle))))
        moved.append(("a row, by a flick", moves(row.coordinate(withNormalizedOffset: middle), flick: true)))

        let sideways = moves(yes.coordinate(withNormalizedOffset: CGVector(dx: 0.85, dy: 0.5)), CGVector(dx: -60, dy: -20))
        let opened = later.waitForExistence(timeout: 5)
        yes.coordinate(withNormalizedOffset: middle).tap()
        let closed = later.waitForNonExistence(timeout: 5)
        moved.append(("Yes, after the row was closed", moves(yes.coordinate(withNormalizedOffset: middle))))

        let all = moved.map { "\($0.0) \(Int($0.1.isFinite ? $0.1 : 9999))" }.joined(separator: ", ")
        XCTAssertTrue(moved.allSatisfy { $0.1 >= 100 }, "the list goes up with the finger from: \(all)")
        XCTAssertTrue(opened, "a slanted swipe opens the row")
        XCTAssertTrue(closed, "a tap closes it")
        XCTAssertEqual(sideways, 0, accuracy: 1, "and the list stands still meanwhile")
        XCTAssertFalse(later.exists || away.exists, "no row is open")
        XCTAssertEqual(stub.answerBodies(), [], "and nothing was answered")
        XCTAssertEqual(stub.requests("POST /api/agents/p1/later") + stub.requests("POST /api/agents/p2/put-away"), 0, "put off or put away")
    }

    /// Catches: a long swipe that does not put the row away, a row that stays, and an
    /// Undo that does not bring it back.
    // ui-only: the gesture, and the line over the dock.
    func testALongSwipePutsAwayAndUndoBringsItBack() throws {
        let app = try launch()
        let row = scrollToVisible(app, app.buttons["flock.agent.migrate.toggle"].firstMatch)
        let start = row.coordinate(withNormalizedOffset: CGVector(dx: 0.95, dy: 0.5))
        start.press(forDuration: 0.05, thenDragTo: row.coordinate(withNormalizedOffset: CGVector(dx: 0.05, dy: 0.5)), withVelocity: .default, thenHoldForDuration: 0.1)
        XCTAssertTrue(row.waitForNonExistence(timeout: 10), "the row leaves")
        tapWhenTappable(app.buttons["rowMoves.action"].firstMatch, "Undo")
        XCTAssertTrue(row.waitForExistence(timeout: 10), "and is back")
        XCTAssertEqual(stub.requests("POST /api/agents/p2/put-away"), 2)
    }

    /// Catches: ⌘Z in the search field takes back a Put away instead of the letters.
    // ui-only: who has the keyboard.
    func testCommandZIsTheFieldsWhileOneHasTheKeyboard() throws {
        // The line stays longer than its 5 seconds: on a slow Mac it was gone before the keys came.
        let app = try launch(["-sheepdogUndoSeconds", "60"])
        func putAway() {
            let row = scrollToVisible(app, app.buttons["flock.agent.migrate.toggle"].firstMatch)
            let start = row.coordinate(withNormalizedOffset: CGVector(dx: 0.95, dy: 0.5))
            start.press(forDuration: 0.05, thenDragTo: row.coordinate(withNormalizedOffset: CGVector(dx: 0.05, dy: 0.5)), withVelocity: .default, thenHoldForDuration: 0.1)
            XCTAssertTrue(row.waitForNonExistence(timeout: 10), "the row leaves")
        }
        let undo = app.buttons["rowMoves.action"].firstMatch
        putAway()
        XCTAssertTrue(undo.waitForExistence(timeout: 5))
        // iOS drops a ⌘Z that is the very first key an app gets, in the simulator at least; after any
        // other key, as here, each one comes.
        app.typeKey("j", modifierFlags: [])
        app.typeKey("z", modifierFlags: .command)
        XCTAssertTrue(app.buttons["flock.agent.migrate.toggle"].firstMatch.waitForExistence(timeout: 10), "⌘Z brings it back")
        XCTAssertEqual(stub.requests("POST /api/agents/p2/put-away"), 2)
        putAway()
        let search = app.textFields["agents.search"].firstMatch
        search.tap()
        search.typeText("x")
        app.typeKey("z", modifierFlags: .command)
        XCTAssertNotEqual(search.value as? String, "x", "the letter is taken back")
        XCTAssertTrue(undo.exists, "the line with Undo is still there, so the key could have pressed it")
        XCTAssertFalse(undo.waitForNonExistence(timeout: 1))
        XCTAssertEqual(stub.requests("POST /api/agents/p2/put-away"), 3, "the field had the keyboard")
    }
}
