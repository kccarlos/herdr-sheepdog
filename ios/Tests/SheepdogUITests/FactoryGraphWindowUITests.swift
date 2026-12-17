import XCTest

/// Task graph PR 3 (dev/design/0017-task-graph.md section 5, "The full-screen window"): UI tests for
/// the window on iPhone and iPad against `StubDaemon`. Written to fail first: the window does not
/// exist yet. Second Mac only (iPhone 18 Pro and iPad Air 11 M4).
///
/// Identifiers the window must have (the contract; every one is new, so a query cannot be met by the
/// card under the window):
/// - `factoryProject.graphButton`: iPhone, label "Open the task graph", never on iPad.
/// - `factoryProject.graph.full`: iPad, in the graph card, label "Full screen".
/// - `factoryGraph.window`: the whole window, over the whole screen.
/// - The title "notes graph", `factoryGraph.close` ("Close"), `factoryGraph.fit` ("Fit").
/// - `factoryGraph.filter`: segmented control with Not done, Working, All; a menu at accessibility sizes.
/// - `factoryGraph.canvas`: the pan and pinch area; `factoryGraph.graph`: the graph, label as the card's
///   ("Task graph, 4 tasks shown, 3 folded"); `factoryGraph.node.<box id>`: a box.
/// - `factoryGraph.bar`: the highlighted task's bar, pinned at the bottom, outside the canvas, with
///   `factoryGraph.open` ("Open task") in it. Open task pushes `factoryTask.view` inside the window.
/// The way to the board ("open the notes project") is one helper, `openBoard`, because the project page
/// is redesigned later (factory-ui.md): the Graph button must stay one tap from the board.
class FactoryGraphWindowUITests: XCTestCase {
    private static let heads = #"[{"id":"proj-1","name":"notes","goal":"A notes page with search","state":"running","counts":{"working":2,"owner_answer":1,"done":4},"folder":"~/code/notes"}]"#

    private static let sampleGraph = #"""
    {"protocol":1,"project":"proj-1","folder":"~/code/notes","tasks":[
      {"ref":"T1","title":"Notes page","stage":"done","after":[],"dependents":["T4","T7"],"layer":0,"rounds":0,"steps":[{"name":"planned","state":"done"},{"name":"merged","state":"done"}]},
      {"ref":"T6","title":"Storage","stage":"done","after":[],"dependents":["T8"],"layer":0,"rounds":0,"steps":[{"name":"planned","state":"done"},{"name":"split","state":"ended","text":"ended without merging"}]},
      {"ref":"T9","title":"Export to PDF","stage":"done","after":[],"dependents":[],"layer":0,"rounds":0,"last_actor_decision":{"at":"2026-11-25T11:02:00Z","by":"owner","decision":"dropped T9","why":"skip PDF export for v1"},"steps":[{"name":"planned","state":"done"},{"name":"dropped","state":"ended","text":"ended without merging"}]},
      {"ref":"T4","title":"Search box","stage":"done","after":["T1"],"dependents":["T7","T10"],"layer":1,"rounds":0,"steps":[{"name":"planned","state":"done"},{"name":"merged","state":"done"}]},
      {"ref":"T7","title":"Search","stage":"working","why_waiting":"In review round 2","after":["T1","T4"],"dependents":[],"layer":2,"rounds":1,"run_role":"reviewer","run_cli":"claude","run_started_at":"2026-11-25T11:26:00Z","steps":[{"name":"planned","state":"done"},{"name":"implementing","state":"done"},{"name":"review","state":"now","text":"review round 2; needs 2 passing, at most 5"},{"name":"CI","state":"todo"},{"name":"merged","state":"todo"}]},
      {"ref":"T8","title":"Tags","stage":"working","why_waiting":"Worker is working","after":["T6"],"dependents":[],"layer":2,"rounds":1,"run_role":"worker","run_cli":"codex","run_started_at":"2026-11-25T11:01:00Z","steps":[{"name":"planned","state":"done"},{"name":"implementing","state":"now","text":"sent back from review round 1; 1 round done"},{"name":"review","state":"todo"}]},
      {"ref":"T10","title":"Import","stage":"owner_answer","why_waiting":"Delete the old notes table?","after":["T4"],"dependents":[],"layer":2,"rounds":0,"steps":[{"name":"planned","state":"done"},{"name":"implementing","state":"now"}]}
    ]}
"""#

    private static let sampleAsk = #"{"id":"fask-del-1","pane_id":"factory:proj-1","kind":"answer_prompt","agent":"notes","question":"Delete the old notes table?","summary":"Delete the old notes table?","factory":{"project":"proj-1","task":"T10","kind":"delete"},"options":[{"index":1,"label":"Keep it","default":true,"recommended":true},{"index":2,"label":"Delete it"}]}"#

    override func setUpWithError() throws {
        continueAfterFailure = false
        if UIDevice.current.userInterfaceIdiom == .pad { XCUIDevice.shared.orientation = .landscapeLeft }
    }

    override func tearDown() {
        if UIDevice.current.userInterfaceIdiom == .pad { XCUIDevice.shared.orientation = .portrait }
        super.tearDown()
    }

    private var isPad: Bool { UIDevice.current.userInterfaceIdiom == .pad }

    private func element(_ app: XCUIApplication, _ id: String) -> XCUIElement {
        app.descendants(matching: .any)[id].firstMatch
    }

    private func waitUntil(_ timeout: TimeInterval = 5, _ check: () -> Bool) -> Bool {
        let deadline = Date().addingTimeInterval(timeout)
        while Date() < deadline {
            if check() { return true }
            usleep(200_000)
        }
        return check()
    }

    /// Starts the stub, launches the app and opens the notes project's board.
    private func openBoard(_ stub: StubDaemon, extra: [String] = []) throws -> XCUIApplication {
        let host = try stub.start()
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogComputers", "Work Mac=\(host)"] + extra
        app.launch()
        if isPad {
            tapWhenTappable(element(app, "sidebar.factory.proj-1"), "notes in the iPad sidebar")
        } else {
            showAgentsPane(app)
            tapWhenTappable(scrollToVisible(app, element(app, "flock.factory.proj-1")), "notes head")
        }
        XCTAssertTrue(element(app, "factoryProject.board").waitForExistence(timeout: 15))
        return app
    }

    private func makeStub() throws -> StubDaemon {
        let stub = try StubDaemon(.computer(name: "Work Mac", agents: "[]", questions: "[\(Self.sampleAsk)]", factory: Self.heads, pendingAction: Self.sampleAsk))
        stub.factoryGraphs["proj-1"] = Self.sampleGraph
        return stub
    }

    /// The Graph button (iPhone) or the card's full-screen button (iPad).
    private func openWindow(_ app: XCUIApplication) {
        // At the largest text the iPad's card is below the tasks.
        let entry = revealAboveCapsule(app, scrollToVisible(app, element(app, isPad ? "factoryProject.graph.full" : "factoryProject.graphButton")))
        tapWhenTappable(entry, isPad ? "full screen in the graph card" : "Graph button")
        XCTAssertTrue(element(app, "factoryGraph.window").waitForExistence(timeout: 10), "the window opens")
    }

    private func closeWindow(_ app: XCUIApplication) {
        tapWhenTappable(element(app, "factoryGraph.close"), "Close")
        XCTAssertTrue(waitUntil(10) { !element(app, "factoryGraph.window").exists }, "the window closes")
    }

    // MARK: open and close

    func testGraphButtonOpensTheWindowOverTheWholeScreenAndCloseReturnsToTheBoardOnIPhone() throws {
        guard !isPad else { throw XCTSkip("iPhone only") }
        let stub = try makeStub(); defer { stub.stop() }
        let app = try openBoard(stub)

        XCTAssertFalse(element(app, "factoryProject.graph").exists, "a phone has no graph card")
        let button = scrollToVisible(app, element(app, "factoryProject.graphButton"))
        XCTAssertEqual(button.label, "Open the task graph")
        openWindow(app)

        let window = element(app, "factoryGraph.window")
        let screen = app.windows.firstMatch.frame
        XCTAssertGreaterThanOrEqual(window.frame.width, screen.width - 1, "it covers the whole screen")
        XCTAssertGreaterThanOrEqual(window.frame.height, screen.height - 1)
        XCTAssertTrue(element(app, "notes graph").exists, "the title")
        XCTAssertEqual(element(app, "factoryGraph.close").label, "Close")
        XCTAssertEqual(element(app, "factoryGraph.fit").label, "Fit")
        XCTAssertTrue(app.segmentedControls["factoryGraph.filter"].exists)
        XCTAssertTrue(app.segmentedControls["factoryGraph.filter"].buttons["Not done"].isSelected, "the default filter")
        XCTAssertEqual(element(app, "factoryGraph.graph").label, "Task graph, 4 tasks shown, 3 folded")
        XCTAssertFalse(element(app, "factoryGraph.bar").exists, "no task is highlighted yet")

        closeWindow(app)
        XCTAssertTrue(element(app, "factoryProject.board").exists, "the board is as it was")
        XCTAssertTrue(element(app, "factoryProject.graphButton").exists)
    }

    func testFullScreenButtonOpensTheWindowAndCloseReturnsToTheCardOnIPad() throws {
        guard isPad else { throw XCTSkip("iPad only") }
        let stub = try makeStub(); defer { stub.stop() }
        let app = try openBoard(stub)

        let card = element(app, "factoryProject.graph")
        XCTAssertTrue(card.waitForExistence(timeout: 10))
        XCTAssertFalse(element(app, "factoryProject.graphButton").exists, "the card and the button are never both there")
        XCTAssertEqual(element(app, "factoryProject.graph.full").label, "Full screen")
        openWindow(app)

        let window = element(app, "factoryGraph.window")
        let screen = app.windows.firstMatch.frame
        XCTAssertGreaterThanOrEqual(window.frame.width, screen.width - 1, "it covers the whole screen, not the pane")
        XCTAssertGreaterThanOrEqual(window.frame.height, screen.height - 1)
        XCTAssertTrue(element(app, "notes graph").exists, "the title")
        XCTAssertEqual(element(app, "factoryGraph.graph").label, "Task graph, 4 tasks shown, 3 folded")

        closeWindow(app)
        XCTAssertTrue(card.exists)
        XCTAssertEqual(card.label, "Task graph, 4 tasks shown, 3 folded", "the card is as it was")
    }

    // MARK: the filter is kept

    // slow: up to 172 s on a slow CI runner (census 2026-12-15), so a hang fails after 5 min, not the default 3
    func testTheFilterIsOneValueForTheWindowAndTheBoard() throws {
        executionTimeAllowance = 300
        let stub = try makeStub(); defer { stub.stop() }
        // No -factoryGraphFilter on the launch line: a value there would shadow what the controls write.
        let app = try openBoard(stub)
        openWindow(app)

        let filter = app.segmentedControls["factoryGraph.filter"]
        tapWhenTappable(filter.buttons["All"], "All in the window's filter")
        XCTAssertTrue(waitUntil { element(app, "factoryGraph.graph").label == "Task graph, 7 tasks shown" })
        XCTAssertTrue(filter.buttons["All"].isSelected)
        closeWindow(app)
        if isPad {
            XCTAssertEqual(element(app, "factoryProject.graph").label, "Task graph, 7 tasks shown", "the card follows the window")
        }

        openWindow(app)
        XCTAssertTrue(app.segmentedControls["factoryGraph.filter"].buttons["All"].isSelected, "kept for the next time")
        XCTAssertEqual(element(app, "factoryGraph.graph").label, "Task graph, 7 tasks shown")
        tapWhenTappable(app.segmentedControls["factoryGraph.filter"].buttons["Not done"], "Not done in the window's filter")
        XCTAssertTrue(waitUntil { element(app, "factoryGraph.graph").label == "Task graph, 4 tasks shown, 3 folded" })
        closeWindow(app)
        if isPad {
            XCTAssertEqual(element(app, "factoryProject.graph").label, "Task graph, 4 tasks shown, 3 folded")
        }
    }

    // MARK: Open task

    func testOpenTaskIsInTheBarPinnedBelowTheGraphAndOpensTheTaskInsideTheWindow() throws {
        let stub = try makeStub(); defer { stub.stop() }
        let app = try openBoard(stub)
        openWindow(app)

        let window = element(app, "factoryGraph.window"), bar = element(app, "factoryGraph.bar")
        XCTAssertFalse(bar.exists)
        tapWhenTappable(element(app, "factoryGraph.node.T7"), "T7 in the window")
        XCTAssertTrue(bar.waitForExistence(timeout: 5), "the first touch highlights and shows the bar")
        XCTAssertTrue(bar.label.contains("T7"))
        XCTAssertFalse(element(app, "factoryTask.view").exists, "the first touch does not open")

        // The bar is pinned at the bottom of the window and does not cover the graph, so Open task
        // never scrolls away or sits on a box.
        let canvas = element(app, "factoryGraph.canvas"), open = element(app, "factoryGraph.open")
        XCTAssertEqual(open.label, "Open task")
        XCTAssertGreaterThan(bar.frame.minY, window.frame.midY, "in the lower half")
        XCTAssertLessThanOrEqual(bar.frame.maxY, window.frame.maxY + 1)
        XCTAssertLessThanOrEqual(canvas.frame.maxY, bar.frame.minY + 1, "the canvas ends where the bar starts")
        XCTAssertTrue(bar.frame.insetBy(dx: -1, dy: -1).contains(open.frame), "Open task is inside the bar")

        tapWhenTappable(open, "Open task")
        XCTAssertTrue(element(app, "factoryTask.view").waitForExistence(timeout: 10), "the task opens")
        // By its title: on iPhone the board's own bar, under the window, is in the tree too.
        tapWhenTappable(app.navigationBars["T7"].buttons.element(boundBy: 0), "Back from the task")
        XCTAssertTrue(element(app, "factoryGraph.window").waitForExistence(timeout: 10), "Back returns to the window, not the board")
        XCTAssertTrue(element(app, "factoryGraph.bar").waitForExistence(timeout: 5))
        XCTAssertTrue(element(app, "factoryGraph.bar").label.contains("T7"), "the highlight is kept")
        XCTAssertEqual(element(app, "factoryGraph.graph").label, "Task graph, 4 tasks shown, 3 folded")
    }

    // MARK: largest text

    func testTheWindowAtTheLargestText() throws {
        let stub = try makeStub(); defer { stub.stop() }
        let app = try openBoard(stub, extra: ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"])
        openWindow(app)

        let window = element(app, "factoryGraph.window")
        XCTAssertFalse(app.segmentedControls["factoryGraph.filter"].exists, "three words do not fit: the filter is a menu")
        let filter = element(app, "factoryGraph.filter")
        XCTAssertTrue(filter.exists)
        // The opening view shows the first task that needs you (T10).
        tapWhenTappable(element(app, "factoryGraph.node.T10"), "T10 in the window")
        let bar = element(app, "factoryGraph.bar"), open = element(app, "factoryGraph.open")
        XCTAssertTrue(bar.waitForExistence(timeout: 5))

        for (name, control) in [("Close", element(app, "factoryGraph.close")), ("Fit", element(app, "factoryGraph.fit")),
                                ("filter", filter), ("Open task", open)] {
            XCTAssertTrue(control.isTappable, "\(name) can be tapped")
            XCTAssertGreaterThanOrEqual(control.frame.minX, window.frame.minX - 1, name)
            XCTAssertLessThanOrEqual(control.frame.maxX, window.frame.maxX + 1, name)
            XCTAssertGreaterThanOrEqual(control.frame.minY, window.frame.minY - 1, name)
            XCTAssertLessThanOrEqual(control.frame.maxY, window.frame.maxY + 1, name)
            XCTAssertGreaterThanOrEqual(control.frame.height, 44, "\(name) keeps a 44 pt target")
        }
        XCTAssertGreaterThan(open.frame.width, bar.frame.width * 0.7, "the bar stacks: Open task has the full width under the text")
        XCTAssertGreaterThan(open.frame.minY, bar.frame.minY + 44, "Open task is below the task's words")
        XCTAssertLessThanOrEqual(element(app, "factoryGraph.canvas").frame.maxY, bar.frame.minY + 1)
    }

    // MARK: what moves the graph

    func testTwoTapsOnOneSpotOpenTheTask() throws {
        let stub = try makeStub(); defer { stub.stop() }
        let app = try openBoard(stub)
        openWindow(app)
        let box = element(app, "factoryGraph.node.T10").frame
        let spot = app.coordinate(withNormalizedOffset: .zero).withOffset(CGVector(dx: box.midX, dy: box.midY))
        spot.tap()
        XCTAssertTrue(element(app, "factoryGraph.bar").waitForExistence(timeout: 5))
        XCTAssertEqual(element(app, "factoryGraph.node.T10").frame.midY, box.midY, accuracy: 1, "the bar does not move a graph that fits")
        spot.tap()
        XCTAssertTrue(element(app, "factoryTask.view").waitForExistence(timeout: 10), "the second tap opens the task")
    }

    func testARefreshKeepsAPlaceReachedWithoutADragOnIPhone() throws {
        guard !isPad else { throw XCTSkip("iPhone only") }
        let stub = try StubDaemon(.computer(name: "Work Mac", agents: "[]", questions: "[]", factory: Self.heads)); defer { stub.stop() }
        stub.enableEvents = true
        let tasks = (1...160).map { #"{"ref":"T\#($0)","title":"Step \#($0)","stage":"\#($0 == 160 ? "owner_answer" : "queued")","after":[],"dependents":[],"layer":0,"rounds":0,"steps":[]}"# }
        stub.factoryGraphs["proj-1"] = #"{"protocol":1,"project":"proj-1","folder":"~/code/notes","tasks":[\#(tasks.joined(separator: ","))]}"#
        let app = try openBoard(stub)
        openWindow(app)
        XCTAssertTrue(waitUntil { element(app, "factoryGraph.node.T160").isTappable }, "opens on the task that needs you")
        // The status bar scrolls without a drag, as VoiceOver does.
        app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0)).withOffset(CGVector(dx: 0, dy: 6)).tap()
        let first = element(app, "factoryGraph.node.T1")
        XCTAssertTrue(waitUntil { first.isTappable }, "scrolled to the top")
        // The same graph again, in a window with a new title.
        stub.factoryState = Self.heads.replacingOccurrences(of: #""name":"notes""#, with: #""name":"ideas""#)
        stub.emitFactoryChanged(project: "proj-1")
        XCTAssertTrue(element(app, "ideas graph").waitForExistence(timeout: 30))
        XCTAssertTrue(first.isTappable, "the refresh moves nothing")
    }
}

/// The same tests on an iPad: CI runs a class there when its name starts with IPad.
final class IPadFactoryGraphWindowUITests: FactoryGraphWindowUITests {}
