import XCTest

/// iPad UI tests for app-factory PR 13 against `StubDaemon`:
/// factory projects in the iPad sidebar and All agents, selecting one to show
/// the board with list + graph side by side, tapping a graph node to open
/// `FactoryTaskView`, D12 remote computer board without moving voice, empty and
/// error states with plain fix text, and VoiceOver labels via identifiers only.
final class IPadFactoryUITests: XCTestCase {
    private let environment = ProcessInfo.processInfo.environment

    override func setUpWithError() throws {
        continueAfterFailure = false
        guard UIDevice.current.userInterfaceIdiom == .pad else { throw XCTSkip("iPad only") }
        XCUIDevice.shared.orientation = .landscapeLeft
    }

    override func tearDown() {
        XCUIDevice.shared.orientation = .portrait
        super.tearDown()
    }

    private func launch(computers: String, extra: [String] = []) -> XCUIApplication {
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogComputers", computers] + extra
        app.launch()
        return app
    }

    private func element(_ app: XCUIApplication, _ id: String) -> XCUIElement {
        app.descendants(matching: .any)[id].firstMatch
    }

    private func shot(_ name: String) {
        guard let directory = environment["SHEEPDOG_IPAD_SHOTS"] else { return }
        let suffix = environment["SHEEPDOG_SHOTS_SUFFIX"] ?? "light"
        let image = XCUIScreen.main.screenshot().image
        let upright = UIGraphicsImageRenderer(size: image.size, format: {
            let format = UIGraphicsImageRendererFormat()
            format.scale = image.scale
            return format
        }()).pngData { _ in image.draw(in: CGRect(origin: .zero, size: image.size)) }
        try? upright.write(to: URL(fileURLWithPath: directory).appendingPathComponent("\(name)-\(suffix).png"))
    }

    private static let sampleGraph = graph.replacingOccurrences(of: "2026-11-25T11:26:00Z", with: Date(timeIntervalSinceNow: -370).ISO8601Format())
        .replacingOccurrences(of: "2026-11-25T11:01:00Z", with: Date(timeIntervalSinceNow: -1090).ISO8601Format())
    private static let graph = #"""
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

    // slow: up to 253 s on a slow CI runner (census 2026-12-15), so a hang fails after 6 min, not the default 3
    func testSidebarListsFactoryProjectsOpensBoardWithGraphAndNavigatesToTask() throws {
        executionTimeAllowance = 360
        let heads = #"""
        [{"id":"proj-1","name":"notes","goal":"A notes page with search","state":"running","counts":{"working":2,"owner_answer":1,"done":4},"folder":"~/code/notes"},
         {"id":"proj-2","name":"photos","goal":"Faster thumbnails","state":"stopped","counts":{"done":2,"queued":4},"folder":"~/code/photos"},
         {"id":"proj-3","name":"recipes","goal":"Import recipes","state":"finished","counts":{"done":8},"folder":"~/code/recipes"}]
        """#
        let agents = #"[{"pane_id":"p-pay","alias":"payments","kind":"claude","state":"working","workspace_label":"webapp"},{"pane_id":"p-w8","alias":"worker-t8","kind":"codex","state":"working","workspace_label":"notes","labels":{"sheepdog.project":"proj-1","sheepdog.role":"worker"}}]"#
        let stub = try StubDaemon(.computer(name: "Work Mac", agents: agents, questions: "[\(Self.sampleAsk)]", factory: heads, pendingAction: Self.sampleAsk))
        stub.factoryGraphs["proj-1"] = Self.sampleGraph
        let host = try stub.start(); defer { stub.stop() }

        let app = launch(computers: "Work Mac=\(host)")
        let section = element(app, "sidebar.factorySection")
        XCTAssertTrue(section.waitForExistence(timeout: 15))
        XCTAssertEqual(section.label, "Factory projects, 2, and 1 done")

        let notesRow = element(app, "sidebar.factory.proj-1")
        let photosRow = element(app, "sidebar.factory.proj-2")
        let paymentsRow = element(app, "sidebar.agent.payments")
        XCTAssertTrue(notesRow.exists && photosRow.exists && paymentsRow.exists)
        XCTAssertEqual(notesRow.label, "notes factory, running, 1 waiting on you")
        XCTAssertEqual(photosRow.label, "photos factory, stopped")
        XCTAssertLessThan(photosRow.frame.minY, paymentsRow.frame.minY)
        XCTAssertFalse(element(app, "sidebar.factory.proj-3").exists)
        XCTAssertFalse(element(app, "sidebar.agent.worker-t8").exists)

        tapWhenTappable(notesRow, "notes in iPad sidebar")
        XCTAssertTrue(notesRow.isSelected)

        let board = element(app, "factoryProject.board")
        let graph = element(app, "factoryProject.graph")
        XCTAssertTrue(board.waitForExistence(timeout: 15))
        XCTAssertTrue(graph.waitForExistence(timeout: 10))
        // Not done (the default): T1, T4 and T9 are done and fold into one box; T6 stays because T8 waits for it.
        XCTAssertEqual(graph.label, "Task graph, 4 tasks shown, 3 folded")

        let taskT8 = element(app, "factoryProject.task.T8")
        XCTAssertTrue(taskT8.exists)
        XCTAssertLessThanOrEqual(taskT8.frame.maxX, graph.frame.minX + 2, "task list and graph sit side by side")
        let nodeT7 = element(app, "factoryProject.graph.node.T7")
        let nodeT10 = element(app, "factoryProject.graph.node.T10")
        XCTAssertEqual(nodeT7.label, "T7, Search, working, after T1 and T4")
        XCTAssertEqual(element(app, "factoryProject.graph.node.T6").label, "T6, Storage, split, before T8")
        XCTAssertEqual(element(app, "factoryProject.graph.node.fold:done").label, "3 done tasks, folded, before T7 and T10")
        XCTAssertTrue(app.segmentedControls["factoryProject.graph.filter"].exists, "the filter is a control of three choices")
        XCTAssertEqual(nodeT10.label, "T10, Import, waiting on you, after T4")
        XCTAssertLessThanOrEqual(
            nodeT7.frame.maxX, graph.frame.maxX - 1,
            "third layer node T7 fits inside the graph card without right-edge clipping"
        )
        XCTAssertLessThanOrEqual(
            nodeT10.frame.maxX, graph.frame.maxX - 1,
            "third layer node T10 fits inside the graph card without right-edge clipping"
        )
        shot("13b-board-graph")

        // T9 (dropped, nothing waits for it) is folded in Not done; All draws it.
        XCTAssertFalse(element(app, "factoryProject.graph.node.T9").exists)
        tapWhenTappable(app.segmentedControls["factoryProject.graph.filter"].buttons["All"], "All in the graph filter")
        _ = waitUntil { graph.label == "Task graph, 7 tasks shown" }
        XCTAssertEqual(graph.label, "Task graph, 7 tasks shown")
        let droppedNode = element(app, "factoryProject.graph.node.T9")
        XCTAssertEqual(droppedNode.label, "T9, Export to PDF, dropped")
        // A touch highlights first; the bar offers Open task, and a second tap on the box opens it too.
        tapWhenTappable(droppedNode, "T9 node in graph")
        XCTAssertTrue(element(app, "factoryProject.graph.bar").waitForExistence(timeout: 5))
        // The bar is at the bottom of the card, below the fold here.
        let openTask = revealAboveCapsule(app, scrollToVisible(app, element(app, "factoryProject.graph.open")))
        shot("graph-bar")
        tapWhenTappable(openTask, "Open task in the graph bar")
        let taskView = element(app, "factoryTask.view")
        XCTAssertTrue(taskView.waitForExistence(timeout: 10))
        XCTAssertTrue(element(app, "factoryTask.lastDecision").exists)
        let edge = element(app, "sidebar.conversation").frame.maxX
        XCTAssertTrue(waitForCapsule(app) { $0.maxX <= edge + 12 }, "a page over the Board: the capsule docks in the sidebar")
        tapWhenTappable(app.navigationBars.buttons.element(boundBy: 0), "Back from graph task to notes board")
        XCTAssertTrue(board.waitForExistence(timeout: 10))
        XCTAssertTrue(waitForCapsule(app) { $0.minX >= edge }, "back over the Board")

        // Tap a dropped task in Done to push FactoryTaskView, verify its toolbar Back button pops cleanly,
        // and verify re-tapping the selected project in the sidebar also pops back to the board.
        scrollToTop(app)
        let doneFold = revealAboveCapsule(app, scrollToVisible(app, app.buttons["factoryProject.doneFold"].firstMatch))
        tapWhenTappable(doneFold, "Done fold on board")
        let taskT9 = revealAboveCapsule(app, scrollToVisible(app, element(app, "factoryProject.task.T9")))
        tapWhenTappable(taskT9, "task T9 on board")
        XCTAssertTrue(taskView.waitForExistence(timeout: 10))
        XCTAssertTrue(element(app, "factoryTask.lastDecision").exists)
        tapWhenTappable(app.navigationBars.buttons.element(boundBy: 0), "Back to notes board")
        XCTAssertTrue(board.waitForExistence(timeout: 10))

        scrollToTop(app)
        let visibleT8 = revealAboveCapsule(app, scrollToVisible(app, element(app, "factoryProject.task.T8")))
        tapWhenTappable(visibleT8, "task T8 on board")
        XCTAssertTrue(taskView.waitForExistence(timeout: 10))
        tapWhenTappable(notesRow, "selected notes project in sidebar")
        XCTAssertTrue(board.waitForExistence(timeout: 10))
        XCTAssertTrue(
            taskView.waitForNonExistence(timeout: 5),
            "re-selecting the project in the sidebar pops pushed detail views"
        )
    }

    /// A running project shows its terminal, whose keys the voice capsule must not cover, with its
    /// Board beside it. Turning the iPad keeps the words not sent.
    // slow: up to 186 s on a slow CI runner (census 2026-12-15), so a hang fails after 5 min, not the default 3
    func testProjectShowsItsTerminalWithTheBoardBesideIt() throws {
        executionTimeAllowance = 300
        let heads = #"[{"id":"proj-1","name":"notes","goal":"A notes page","state":"running","counts":{"working":2,"owner_answer":1,"done":4},"folder":"~/code/notes","coordinator_pane":"coord-1"}]"#
        let stub = try StubDaemon(.computer(name: "Work Mac", agents: "[]", questions: "[\(Self.sampleAsk)]", factory: heads, pendingAction: Self.sampleAsk))
        stub.enableTerm = true
        stub.helloFeatures = ["agent-actions", "term"]
        stub.factoryGraphs["proj-1"] = Self.sampleGraph
        stub.factoryGraphErrors["proj-1"] = (503, #"{"error":"factory is not available"}"#)
        stub.factorySettings["proj-1"] = FactorySettingsUITests.settingsJSON()
        stub.screens["coord-1"] = """
        ● notes coordinator · 3 active tasks
          T7  Search box and filters    review round 2 (claude)
          T8  Tag index autocomplete    implementing (codex)
          T10 Import legacy notes       waiting on your answer

        ● factory ask T10 "Delete the old notes table?"
          Options: Keep it (Recommended) · Delete it

        > Monitoring T7 and T8 while waiting on T10.
        """
        let host = try stub.start(); defer { stub.stop() }

        let app = launch(computers: "Work Mac=\(host)")
        tapWhenTappable(element(app, "sidebar.factory.proj-1"), "notes in sidebar", timeout: 15)
        let terminal = element(app, "agentScreen.terminal"), board = element(app, "factoryProject.board")
        XCTAssertTrue(terminal.waitForExistence(timeout: 10))
        let edge = element(app, "sidebar.conversation").frame.maxX
        XCTAssertTrue(waitForCapsule(app) { $0.maxX <= edge + 12 && !$0.intersects(terminal.frame) }, "docked in the sidebar, off the terminal's keys")

        func assertSideBySide(_ place: String) {
            XCTAssertTrue(board.waitForExistence(timeout: 15), "the Board, \(place)")
            XCTAssertTrue(waitUntil(10) { terminal.frame.maxX <= board.frame.minX + 1 }, "terminal left, Board right, \(place)")
            XCTAssertFalse(app.buttons["factoryProject.openBoard"].exists, "no Board button beside the Board")
            let status = element(app, "factoryProject.status")
            XCTAssertEqual(status.label, "1 question for you")
            XCTAssertNotEqual(status.elementType, .button, "nothing to open: the Board and its question are there")
            XCTAssertFalse(element(app, "factoryProject.boardStatus").exists, "the question is said once, not again on the Board")
        }
        // With nothing wide on the Board, its half must not shrink and the terminal's grow.
        let retry = app.buttons["factoryProject.retry"].firstMatch
        XCTAssertTrue(retry.waitForExistence(timeout: 10))
        let page = element(app, "factoryProject.status").frame
        XCTAssertEqual(terminal.frame.midX, page.minX + page.width / 4, accuracy: 1, "half each")
        stub.factoryGraphErrors["proj-1"] = nil
        tapWhenTappable(retry, "Try again")
        assertSideBySide("in landscape")
        _ = waitUntil { element(app, "factoryProject.graph").exists }
        shot("13c-terminal-board")

        let field = element(app, "agentScreen.field"), words = "Keep the old notes"
        func assertWords(_ place: String) {
            XCTAssertTrue(waitUntil(15) { field.exists && field.value as? String == words }, "the words not sent, \(place): \(field.exists ? "\(field.value ?? "")" : "no field")")
        }
        typeWhenFocused(field, words)
        XCUIDevice.shared.orientation = .portrait
        XCTAssertTrue(waitUntil(15) { app.windows.firstMatch.frame.width < app.windows.firstMatch.frame.height }, "portrait")
        assertWords("after turning to portrait")
        assertSideBySide("in portrait")
        XCTAssertTrue(element(app, "sidebar.show").waitForExistence(timeout: 10), "the sidebar stays out over the page")
        XCUIDevice.shared.orientation = .landscapeLeft
        XCTAssertTrue(waitUntil(15) { app.windows.firstMatch.frame.width > app.windows.firstMatch.frame.height }, "landscape")
        assertWords("after turning back to landscape")

        tapWhenTappable(app.buttons["factoryProject.settings"].firstMatch, "Settings on the Board")
        let setting = element(app, "factorySettings.row.max_running")
        XCTAssertTrue(setting.waitForExistence(timeout: 10))
        tapWhenTappable(element(app, "sidebar.factory.proj-1"), "the project again")
        XCTAssertTrue(setting.waitForNonExistence(timeout: 10), "choosing the project again closes its settings")
        XCTAssertTrue(terminal.waitForExistence(timeout: 10))
        assertWords("after its settings")
    }

    /// A composer left open on the capsule must not come back by itself: it would take the keyboard,
    /// and words for the coordinator would go to Sheepdog.
    func testTheComposerDoesNotComeBackWhenAProjectsTerminalGoes() throws {
        func heads(_ pane: String) -> String { #"[{"id":"proj-1","name":"notes","goal":"A notes page","state":"running","counts":{"working":2},"folder":"~/code/notes"\#(pane)}]"# }
        let stub = try StubDaemon(.computer(name: "Work Mac", agents: "[]", questions: "[]", factory: heads(#","coordinator_pane":"coord-1""#)))
        stub.enableEvents = true
        stub.factoryGraphs["proj-1"] = Self.sampleGraph
        stub.screens["coord-1"] = "notes coordinator ready\n"
        let host = try stub.start(); defer { stub.stop() }

        let app = launch(computers: "Work Mac=\(host)")
        XCTAssertTrue(element(app, "sidebar.factory.proj-1").waitForExistence(timeout: 15))
        tapWhenTappable(element(app, "controls.type"), "the keyboard on the capsule")
        XCTAssertTrue(element(app, "type.field").waitForExistence(timeout: 10))
        tapWhenTappable(element(app, "sidebar.factory.proj-1"), "notes in sidebar")
        XCTAssertTrue(element(app, "agentScreen.terminal").waitForExistence(timeout: 10))

        stub.factoryState = heads("")
        stub.emitFactoryChanged(project: "proj-1")
        XCTAssertTrue(element(app, "agentScreen.terminal").waitForNonExistence(timeout: 15))
        let edge = element(app, "sidebar.conversation").frame.maxX
        XCTAssertTrue(waitForCapsule(app) { $0.minX >= edge }, "the capsule over the Board, not its composer")
        XCTAssertFalse(element(app, "type.field").exists)
    }

    func testAllAgentsHeadsBlockedCoordinatorDeduplicationAndRemoteProjectD12() throws {
        let workHeads = #"[{"id":"proj-notes","name":"notes","goal":"A notes page with search","state":"running","counts":{"working":2,"done":3},"folder":"~/code/notes","coordinator_pane":"coord-notes-1"},{"id":"proj-done","name":"recipes","goal":"Import recipes","state":"finished","counts":{"done":4},"folder":"~/code/recipes"}]"#
        let coordAgent = #"[{"pane_id":"coord-notes-1","alias":"coord-notes","kind":"claude","state":"blocked","workspace_label":"notes"}]"#
        let coordDialog = #"{"id":"ap-coord","pane_id":"coord-notes-1","kind":"answer_prompt","agent":"notes","question":"Allow gh pr list?","command":"gh pr list","options":[{"index":1,"label":"Yes","default":true},{"index":2,"label":"No"}]}"#
        let workStub = try StubDaemon(.computer(name: "Work Mac", agents: coordAgent, questions: "[\(coordDialog)]", factory: workHeads, pendingAction: coordDialog))

        let homeHeads = #"[{"id":"proj-home","name":"photos","goal":"Organise albums","state":"stopped","counts":{"done":1,"queued":1},"folder":"~/code/photos"}]"#
        let homeStub = try StubDaemon(.computer(name: "Home Mac", agents: "[]", questions: "[]", factory: homeHeads))
        homeStub.factoryGraphs["proj-home"] = #"{"protocol":1,"project":"proj-home","folder":"~/code/photos","tasks":[{"ref":"T1","title":"Schema","stage":"done","after":[],"dependents":["T2"],"layer":0,"rounds":0,"steps":[{"name":"merged","state":"done"}]},{"ref":"T2","title":"Grid","stage":"queued","after":["T1"],"dependents":[],"layer":1,"rounds":0,"steps":[]}]}"#

        let workHost = try workStub.start(); defer { workStub.stop() }
        let homeHost = try homeStub.start(); defer { homeStub.stop() }

        let app = launch(computers: "Work Mac=\(workHost);Home Mac=\(homeHost)")
        let notesSidebar = element(app, "sidebar.factory.proj-notes")
        let homeSidebar = element(app, "sidebar.factory.proj-home")
        XCTAssertTrue(notesSidebar.waitForExistence(timeout: 15) && homeSidebar.waitForExistence(timeout: 15))
        XCTAssertEqual(notesSidebar.label, "notes factory, running, 1 waiting on you")
        XCTAssertFalse(element(app, "sidebar.agent.coord-notes").exists)

        let homeSidebarHeader = element(app, "computerLabel.sidebar.fixture-2")
        XCTAssertTrue(homeSidebarHeader.waitForExistence(timeout: 10))

        tapWhenTappable(element(app, "sidebar.allAgents"), "All agents")
        XCTAssertTrue(element(app, "flock.factory.proj-notes").waitForExistence(timeout: 10))
        XCTAssertFalse(element(app, "flock.agent.coord-notes").exists)
        XCTAssertFalse(element(app, "flock.factory.proj-done").exists)
        let doneFold = scrollToVisible(app, app.buttons["flock.section.done"].firstMatch)
        let doneFoldLabel = doneFold.label
        tapWhenTappable(doneFold, "Done fold")
        XCTAssertTrue(scrollToVisible(app, element(app, "flock.factory.proj-done")).exists)

        // Tap a FactoryHeadCard directly inside All agents (covers FactoryHeadCard.onOpen + D12).
        let homeCard = revealAboveCapsule(app, scrollToVisible(app, element(app, "flock.factory.proj-home")))
        tapWhenTappable(homeCard, "Home Mac photos card in All agents")
        XCTAssertTrue(element(app, "factoryProject.board").waitForExistence(timeout: 15))
        XCTAssertTrue(scrollToVisible(app, element(app, "factoryProject.task.T2")).exists)
        XCTAssertTrue(element(app, "computerLabel.sidebar.fixture-1").label.contains("voice is here"), "the voice stays on Work Mac")

        // Return to All agents, check multi-computer counts/labels, and also verify sidebar remote open.
        tapWhenTappable(element(app, "sidebar.allAgents"), "All agents again")
        let allTitle = element(app, "allAgents.title")
        XCTAssertTrue(allTitle.waitForExistence(timeout: 10))
        let homeSectionHeader = scrollToVisible(app, element(app, "computerLabel.section.fixture-2"))
        let sidebarSummary = homeSidebarHeader.label
        let sectionSummary = homeSectionHeader.label
        let titleLabel = allTitle.label

        tapWhenTappable(homeSidebar, "Home Mac photos in sidebar")
        let homeGraph = element(app, "factoryProject.graph")
        XCTAssertTrue(homeGraph.waitForExistence(timeout: 15))
        XCTAssertEqual(homeGraph.label, "Task graph, 2 tasks shown", "one done task is drawn as itself, not folded")
        XCTAssertTrue(element(app, "computerLabel.sidebar.fixture-1").label.contains("voice is here"), "the voice stays on Work Mac")

        continueAfterFailure = true
        XCTAssertEqual(doneFoldLabel, "Done (1)", "decorative chevron in Done fold must be hidden from VoiceOver")
        XCTAssertTrue(sidebarSummary.contains("1 factory project"), sidebarSummary)
        XCTAssertFalse(sidebarSummary.contains("No agents"), sidebarSummary)
        XCTAssertTrue(sectionSummary.contains("1 factory project"), sectionSummary)
        XCTAssertFalse(sectionSummary.contains("No agents"), sectionSummary)
        XCTAssertTrue(titleLabel.contains("3 factory projects"), titleLabel)
    }

    // slow: up to 139 s on a slow CI runner (census 2026-12-15), so a hang fails after 4 min, not the default 3
    func testEmptyAndErrorStatesWithPlainFixTextAndVoiceOver() throws {
        executionTimeAllowance = 240
        let heads = #"[{"id":"proj-empty","name":"scratch","goal":"Plan the app","state":"running","counts":{},"folder":"~/code/scratch","alert":{"kind":"agents_down","cause":"claude coordinator is signed out","fix":"sign in to claude at this Mac"}},{"id":"proj-err","name":"broken","goal":"Fix builds","state":"stopped","counts":{"done":1,"queued":1},"folder":"~/code/broken"}]"#
        let stub = try StubDaemon(.computer(name: "Work Mac", agents: "[]", questions: "[]", factory: heads))
        stub.factoryGraphs["proj-empty"] = #"{"protocol":1,"project":"proj-empty","folder":"~/code/scratch","tasks":[]}"#
        stub.factoryGraphErrors["proj-err"] = (503, #"{"error":"factory is not available"}"#)
        stub.startHandler = { _ in (400, #"{"error":"1 start check failed","results":[{"name":"claude","status":"fail","detail":"claude is not signed in","fix":"run: claude auth login"}]}"#) }
        let host = try stub.start(); defer { stub.stop() }

        let app = launch(computers: "Work Mac=\(host)")
        let emptyProj = element(app, "sidebar.factory.proj-empty")
        XCTAssertTrue(emptyProj.waitForExistence(timeout: 15))
        XCTAssertFalse(element(app, "sidebar.empty").exists)

        tapWhenTappable(emptyProj, "scratch in sidebar")
        XCTAssertTrue(element(app, "factoryProject.board").waitForExistence(timeout: 15))
        XCTAssertFalse(element(app, "factoryProject.graph").exists)
        XCTAssertEqual(element(app, "factoryProject.alert.cause").label, "The scratch coordinator is not running: claude coordinator is signed out")
        XCTAssertEqual(element(app, "factoryProject.alert.fix").label, "Fix: sign in to claude at this Mac")
        XCTAssertEqual(element(app, "factoryProject.emptyTasks.heading").label, "no tasks yet")
        XCTAssertEqual(element(app, "factoryProject.emptyTasks.detail").label, "The coordinator plans when you say start.")

        tapWhenTappable(element(app, "sidebar.factory.proj-err"), "broken in sidebar")
        let errHeading = element(app, "factoryProject.loadError.heading")
        XCTAssertTrue(errHeading.waitForExistence(timeout: 15))
        XCTAssertEqual(errHeading.label, "Can't load broken. Trying again.")
        XCTAssertTrue(element(app, "factoryProject.loadError.detail").label.contains("The rest of the app still works."))

        stub.factoryGraphErrors["proj-err"] = nil
        stub.factoryGraphs["proj-err"] = #"{"protocol":1,"project":"proj-err","folder":"~/code/broken","tasks":[{"ref":"T1","title":"Base","stage":"done","after":[],"dependents":["T2"],"layer":0,"rounds":0,"steps":[{"name":"merged","state":"done"}]},{"ref":"T2","title":"Fix","stage":"queued","after":["T1"],"dependents":[],"layer":1,"rounds":0,"steps":[]}]}"#
        let retryBtn = app.buttons["factoryProject.retry"].firstMatch
        XCTAssertEqual(retryBtn.label, "Try again")
        tapWhenTappable(retryBtn, "Try again")
        XCTAssertTrue(element(app, "factoryProject.graph").waitForExistence(timeout: 15))

        tapWhenTappable(app.buttons["factoryProject.resume"].firstMatch, "Resume broken")
        let actionErr = element(app, "factoryProject.actionError")
        XCTAssertTrue(actionErr.waitForExistence(timeout: 10))
        XCTAssertEqual(actionErr.label, "Not started: a start check failed. Fix it, then press Resume again.")
        XCTAssertEqual(app.buttons["factoryProject.check.copy"].firstMatch.label, "Copy the command claude auth login")

        let zeroStub = try StubDaemon(.computer(name: "Work Mac", agents: "[]", questions: "[]", factory: "[]"))
        let zeroHost = try zeroStub.start(); defer { zeroStub.stop() }
        let zeroApp = launch(computers: "Work Mac=\(zeroHost)")
        XCTAssertTrue(element(zeroApp, "sidebar.empty").waitForExistence(timeout: 15))
        XCTAssertEqual(element(zeroApp, "sidebar.empty.message").label, "No agents running.")
        tapWhenTappable(element(zeroApp, "sidebar.allAgents"), "All agents empty")
        XCTAssertTrue(element(zeroApp, "flock.empty").waitForExistence(timeout: 10))

        let offlineApp = launch(computers: "Work Mac=\(zeroHost)", extra: ["-sheepdogNoNetwork"])
        tapWhenTappable(element(offlineApp, "sidebar.allAgents"), "All agents offline")
        XCTAssertTrue(element(offlineApp, "flock.noNetwork").waitForExistence(timeout: 15))
    }

    func testBoardGraphAtLargestText() throws {
        let heads = #"""
        [{"id":"proj-1","name":"notes","goal":"A notes page with search","state":"running",
          "counts":{"working":2,"owner_answer":1,"done":4},"folder":"~/code/notes"}]
        """#
        let stub = try StubDaemon(.computer(name: "Work Mac", agents: "[]", questions: "[]", factory: heads))
        stub.factoryGraphs["proj-1"] = Self.sampleGraph
        let host = try stub.start()
        defer { stub.stop() }

        let app = launch(
            computers: "Work Mac=\(host)",
            extra: ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"]
        )
        let notesRow = element(app, "sidebar.factory.proj-1")
        XCTAssertTrue(notesRow.waitForExistence(timeout: 15))
        tapWhenTappable(notesRow, "notes at AX5")
        let graph = scrollToVisible(app, element(app, "factoryProject.graph"))
        XCTAssertEqual(graph.label, "Task graph, 4 tasks shown, 3 folded")
        // At the largest text the filter is a menu, not three segments.
        XCTAssertFalse(app.segmentedControls["factoryProject.graph.filter"].exists)
        XCTAssertTrue(element(app, "factoryProject.graph.filter").exists)
        let doneFold = app.buttons["factoryProject.doneFold"].firstMatch
        XCTAssertTrue(doneFold.exists)
        XCTAssertLessThanOrEqual(
            doneFold.frame.maxY, graph.frame.minY + 2,
            "at AX5 the graph must stack below the task list"
        )
        XCTAssertLessThan(
            abs(element(app, "factoryProject.task.T8").frame.minX - graph.frame.minX), 8,
            "at AX5 the graph aligns with the full-width task column"
        )
        let t7 = revealAboveCapsule(app, scrollToVisible(app, element(app, "factoryProject.graph.node.T7")))
        shot("13b-board-graph-ax5")
        tapWhenTappable(t7, "T7 at AX5")
        shot("graph-highlight-ax5")
        let openTask = revealAboveCapsule(app, scrollToVisible(app, element(app, "factoryProject.graph.open")))
        shot("graph-bar-ax5")
        tapWhenTappable(openTask, "Open task at AX5")
        XCTAssertTrue(element(app, "factoryTask.view").waitForExistence(timeout: 10))
    }

    /// Filter, fold, highlight and second tap (design sections 2 to 4) on the sample graph.
    // slow: up to 112 s on a slow CI runner (census 2026-12-15), twice that for the variance between runners
    func testGraphFilterFoldTapAndSecondTapOpen() throws {
        executionTimeAllowance = 240
        let heads = #"""
        [{"id":"proj-1","name":"notes","goal":"A notes page with search","state":"running",
          "counts":{"working":2,"owner_answer":1,"done":4},"folder":"~/code/notes"}]
        """#
        let stub = try StubDaemon(.computer(name: "Work Mac", agents: "[]", questions: "[]", factory: heads))
        stub.factoryGraphs["proj-1"] = Self.sampleGraph
        let host = try stub.start()
        defer { stub.stop() }

        let app = launch(computers: "Work Mac=\(host)")
        tapWhenTappable(element(app, "sidebar.factory.proj-1"), "notes in iPad sidebar")
        let graph = element(app, "factoryProject.graph")
        XCTAssertTrue(graph.waitForExistence(timeout: 15))
        let filter = app.segmentedControls["factoryProject.graph.filter"]
        XCTAssertTrue(filter.buttons["Not done"].isSelected, "Not done is the default")
        XCTAssertEqual(graph.label, "Task graph, 4 tasks shown, 3 folded")
        shot("graph-not-done")

        // F7: tapping the done fold moves the filter to All, and nothing is folded.
        let fold = element(app, "factoryProject.graph.node.fold:done")
        XCTAssertTrue(fold.waitForExistence(timeout: 5))
        tapWhenTappable(fold, "the done fold")
        _ = waitUntil { graph.label == "Task graph, 7 tasks shown" }
        XCTAssertTrue(filter.buttons["All"].isSelected)
        XCTAssertEqual(graph.label, "Task graph, 7 tasks shown")
        XCTAssertFalse(fold.exists)
        shot("graph-all")

        // The filter is kept on the device: Working folds the done tasks again.
        tapWhenTappable(filter.buttons["Working"], "Working in the graph filter")
        _ = waitUntil { graph.label == "Task graph, 4 tasks shown, 3 folded" }
        XCTAssertEqual(graph.label, "Task graph, 4 tasks shown, 3 folded")
        shot("graph-working")

        // A touch highlights and shows the bar; a second tap on the same box opens the task.
        XCTAssertFalse(element(app, "factoryProject.graph.bar").exists)
        tapWhenTappable(element(app, "factoryProject.graph.node.T7"), "T7 in the graph")
        let bar = element(app, "factoryProject.graph.bar")
        XCTAssertTrue(bar.waitForExistence(timeout: 5))
        XCTAssertTrue(bar.label.contains("T7"), bar.label)
        shot("graph-highlight")
        // A tap on the background, left of T7 and above the fold, ends it.
        let origin = graph.frame, node = element(app, "factoryProject.graph.node.T7").frame
        graph.coordinate(withNormalizedOffset: .zero)
            .withOffset(CGVector(dx: (node.minX - origin.minX) / 2, dy: node.midY - origin.minY)).tap()
        XCTAssertTrue(bar.waitForNonExistence(timeout: 5))
        tapWhenTappable(element(app, "factoryProject.graph.node.T7"), "T7 in the graph")
        XCTAssertTrue(bar.waitForExistence(timeout: 5))
        XCTAssertFalse(element(app, "factoryTask.view").exists, "the first tap does not open the task")
        // A change of filter ends the highlight (F10).
        tapWhenTappable(filter.buttons["All"], "All in the graph filter")
        XCTAssertTrue(bar.waitForNonExistence(timeout: 5))
        tapWhenTappable(element(app, "factoryProject.graph.node.T7"), "T7 in the graph")
        tapWhenTappable(element(app, "factoryProject.graph.node.T7"), "T7 again")
        XCTAssertTrue(element(app, "factoryTask.view").waitForExistence(timeout: 10))
    }

    private static let skipEdgeWrappedGraph = #"""
    {"protocol":1,"project":"proj-1","folder":"~/code/notes","tasks":[
      {"ref":"T1","title":"Approve gate","stage":"owner_gate","why_waiting":"Approve T1?","after":[],"dependents":["T2","T3"],"layer":0,"rounds":1,"steps":[{"name":"planned","state":"done"},{"name":"implementing","state":"done"},{"name":"CI","state":"now"}]},
      {"ref":"T2","title":"Wait on dep","stage":"waiting_on_dep","why_waiting":"Waiting on T1","after":["T1"],"dependents":["T3"],"layer":1,"rounds":0,"steps":[{"name":"planned","state":"now"}]},
      {"ref":"T3","title":"Ship it","stage":"done","after":["T1","T2"],"dependents":[],"layer":2,"rounds":0,"steps":[{"name":"planned","state":"done"},{"name":"merged","state":"done"}]}
    ]}
    """#

    func testGraphNodeGrowthAndSkipEdgeLayout() throws {
        let heads = #"""
        [{"id":"proj-1","name":"notes","goal":"Verify graph nodes and skip edges","state":"running",
          "counts":{"owner_gate":1,"waiting_on_dep":1,"done":1},"folder":"~/code/notes"}]
        """#
        let stub = try StubDaemon(.computer(name: "Work Mac", agents: "[]", questions: "[]", factory: heads))
        stub.factoryGraphs["proj-1"] = Self.skipEdgeWrappedGraph
        let host = try stub.start()
        defer { stub.stop() }

        // All, so the done task stays a box with its lines (Not done would draw no line into it).
        let app = launch(computers: "Work Mac=\(host)", extra: ["-factoryGraphFilter", "all"])
        let notesRow = element(app, "sidebar.factory.proj-1")
        XCTAssertTrue(notesRow.waitForExistence(timeout: 15))
        tapWhenTappable(notesRow, "notes in iPad sidebar")

        let graph = element(app, "factoryProject.graph")
        XCTAssertTrue(graph.waitForExistence(timeout: 15))
        XCTAssertEqual(graph.label, "Task graph, 3 tasks shown")

        // Three columns are 132 pt boxes and 44 pt gaps, 516 pt with the card's padding. This iPad's
        // card is narrower (472 pt in landscape beside the list), so it scrolls sideways to the last.
        func assertNodesFit(_ context: String) {
            let t1 = element(app, "factoryProject.graph.node.T1")
            let t2 = element(app, "factoryProject.graph.node.T2")
            let t3 = element(app, "factoryProject.graph.node.T3")
            XCTAssertTrue(t1.waitForExistence(timeout: 10), context)
            XCTAssertTrue(t2.exists && t3.exists, context)
            XCTAssertEqual(t1.frame.height, t3.frame.height, accuracy: 1, "\(context): the tallest box sets the height of all")
            XCTAssertEqual(t1.frame.width, t3.frame.width, accuracy: 1, "\(context): boxes are one width")
            XCTAssertGreaterThanOrEqual(t1.frame.width, 131, "\(context): boxes are 132 pt")
            for (name, node) in [("T1", t1), ("T2", t2), ("T3", t3)] {
                XCTAssertGreaterThanOrEqual(node.frame.minY, graph.frame.minY, "\(context): \(name) inside graph top")
                XCTAssertLessThanOrEqual(node.frame.maxY, graph.frame.maxY - 4, "\(context): \(name) inside graph bottom")
            }
            XCTAssertLessThan(t1.frame.maxX, t2.frame.minX, "\(context): T1 left of T2")
            XCTAssertLessThan(t2.frame.maxX, t3.frame.minX, "\(context): T2 left of T3")
            let row = graph.coordinate(withNormalizedOffset: .zero)
                .withOffset(CGVector(dx: 0, dy: t1.frame.midY - graph.frame.minY))
            if t3.frame.maxX > graph.frame.maxX {
                row.withOffset(CGVector(dx: graph.frame.width * 0.85, dy: 0))
                    .press(forDuration: 0.05, thenDragTo: row.withOffset(CGVector(dx: graph.frame.width * 0.15, dy: 0)))
            }
            _ = waitUntil { t3.frame.maxX <= graph.frame.maxX }
            XCTAssertLessThanOrEqual(t3.frame.maxX, graph.frame.maxX, "\(context): T3 scrolls inside graph right")
        }

        assertNodesFit("landscape")
        shot("fix-graph-landscape")

        XCUIDevice.shared.orientation = .portrait
        XCTAssertTrue(graph.waitForExistence(timeout: 10))
        let showSidebar = element(app, "sidebar.show")
        if !showSidebar.waitForExistence(timeout: 5) {
            let hideSidebar = element(app, "sidebar.hide")
            if hideSidebar.isTappable {
                tapWhenTappable(hideSidebar, "Hide sidebar in portrait")
                _ = showSidebar.waitForExistence(timeout: 5)
            }
        }
        assertNodesFit("portrait")
        shot("fix-graph-portrait")
    }

    func testGraphNodeGrowthAndSkipEdgeAtLargestText() throws {
        let heads = #"""
        [{"id":"proj-1","name":"notes","goal":"Verify graph nodes at AX5","state":"running",
          "counts":{"owner_gate":1,"waiting_on_dep":1,"done":1,"queued":1},"folder":"~/code/notes"}]
        """#
        let ax5WideGraph = #"""
        {"protocol":1,"project":"proj-1","folder":"~/code/notes","tasks":[
          {"ref":"T1","title":"Approve gate","stage":"owner_gate","why_waiting":"Approve T1?","after":[],"dependents":["T2","T3","T4"],"layer":0,"rounds":1,"steps":[{"name":"planned","state":"done"},{"name":"implementing","state":"done"},{"name":"CI","state":"now"}]},
          {"ref":"T2","title":"Wait on dep","stage":"waiting_on_dep","why_waiting":"Waiting on T1","after":["T1"],"dependents":["T3"],"layer":1,"rounds":0,"steps":[{"name":"planned","state":"now"}]},
          {"ref":"T3","title":"Ship it","stage":"done","after":["T1","T2"],"dependents":["T4"],"layer":2,"rounds":0,"steps":[{"name":"planned","state":"done"},{"name":"merged","state":"done"}]},
          {"ref":"T4","title":"Follow up","stage":"queued","after":["T1","T3"],"dependents":[],"layer":3,"rounds":0,"steps":[]}
        ]}
        """#
        let stub = try StubDaemon(.computer(name: "Work Mac", agents: "[]", questions: "[]", factory: heads))
        stub.factoryGraphs["proj-1"] = ax5WideGraph
        let host = try stub.start()
        defer { stub.stop() }

        let app = launch(
            computers: "Work Mac=\(host)",
            extra: ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL", "-factoryGraphFilter", "all"]
        )
        let notesRow = element(app, "sidebar.factory.proj-1")
        XCTAssertTrue(notesRow.waitForExistence(timeout: 15))
        tapWhenTappable(notesRow, "notes at AX5")

        // Keep the landscape sidebar visible so 4 AX5 columns (4 × 250 pt + gaps > detail width)
        // genuinely exercise horizontal scrolling inside the graph card rather than fitting unclipped.
        let graph = scrollToVisible(app, element(app, "factoryProject.graph"))
        XCTAssertEqual(graph.label, "Task graph, 4 tasks shown")
        let t1 = revealAboveCapsule(app, scrollToVisible(app, element(app, "factoryProject.graph.node.T1")))
        let t2 = element(app, "factoryProject.graph.node.T2")
        let t3 = element(app, "factoryProject.graph.node.T3")
        let t4 = element(app, "factoryProject.graph.node.T4")
        XCTAssertTrue(t1.exists && t2.exists && t3.exists && t4.exists)

        let t1Height = t1.frame.height
        let t2Height = t2.frame.height
        let t3Height = t3.frame.height
        for (name, node) in [("T1", t1), ("T2", t2), ("T3", t3)] {
            XCTAssertGreaterThanOrEqual(node.frame.minY, graph.frame.minY, "AX5: \(name) inside graph top")
            XCTAssertLessThanOrEqual(node.frame.maxY, graph.frame.maxY - 4, "AX5: \(name) inside graph bottom")
        }
        XCTAssertEqual(t1Height, t3Height, accuracy: 1, "AX5: the tallest box (wrapped 'needs your approval') sets the height of all")
        XCTAssertEqual(t2Height, t3Height, accuracy: 1, "AX5: the tallest box sets the height of all")
        XCTAssertGreaterThan(t1.frame.width, 132, "AX5: boxes grow with the text")
        XCTAssertLessThanOrEqual(t1.frame.width, 250, "AX5: boxes stop at 250 pt")
        XCTAssertGreaterThan(
            t4.frame.maxX, graph.frame.maxX - 1,
            "AX5: 4-layer graph beside landscape sidebar must overflow horizontally instead of shrinking nodes"
        )

        // Swipe the graph card horizontally to bring T4 into view.
        let dragY = min(0.7, max(0.3, (t1.frame.midY - graph.frame.minY) / max(1, graph.frame.height)))
        let dragFrom = graph.coordinate(withNormalizedOffset: CGVector(dx: 0.85, dy: dragY))
        let dragTo = graph.coordinate(withNormalizedOffset: CGVector(dx: 0.15, dy: dragY))
        for _ in 0 ..< 3 where !(t4.isTappable && t4.frame.maxX <= graph.frame.maxX) {
            dragFrom.press(forDuration: 0.05, thenDragTo: dragTo)
        }
        _ = waitUntil { t4.isTappable && t4.frame.maxX <= graph.frame.maxX }
        XCTAssertTrue(t4.isTappable, "AX5: T4 becomes tappable after scrolling graph horizontally")
        XCTAssertLessThanOrEqual(t4.frame.maxX, graph.frame.maxX, "AX5: T4 scrolls inside graph right edge")
        XCTAssertGreaterThanOrEqual(t4.frame.minY, graph.frame.minY, "AX5: T4 inside graph top")
        XCTAssertLessThanOrEqual(t4.frame.maxY, graph.frame.maxY - 4, "AX5: T4 inside graph bottom")
        shot("fix-graph-ax5")
    }

    // slow: up to 114 s on a slow CI runner (census 2026-12-15), twice that for the variance between runners
    func testSecondaryComputerWithoutFactoryProjectsKeepsTwoColumnGridAndOnlineTotals() throws {
        executionTimeAllowance = 240
        let workHeads = #"""
        [{"id":"proj-1","name":"notes","goal":"A notes page with search","state":"running",
          "counts":{"working":2,"owner_answer":1,"done":4},"folder":"~/code/notes"}]
        """#
        let workAgents = #"""
        [{"pane_id":"p-pay","alias":"payments","kind":"claude","state":"working","workspace_label":"webapp"}]
        """#
        let workStub = try StubDaemon(.computer(
            name: "Work Mac", agents: workAgents, questions: "[\(Self.sampleAsk)]",
            factory: workHeads, pendingAction: Self.sampleAsk
        ))

        let homeBlocked = StubDaemon.blocked(
            alias: "writer", space: "blog", pane: "h1:p1", question: "Publish the post now?"
        )
        let homeWorking = #"""
        {"pane_id":"h1:p2","alias":"editor","kind":"codex","state":"working","workspace_label":"photos"}
        """#
        let homeStub = try StubDaemon(.computer(
            name: "Home Mac", agents: "[\(homeBlocked.agent),\(homeWorking)]",
            questions: "[\(homeBlocked.question)]", factory: "[]"
        ))

        let workHost = try workStub.start()
        defer { workStub.stop() }
        let homeHost = try homeStub.start()
        defer { homeStub.stop() }

        let app = launch(computers: "Work Mac=\(workHost);Home Mac=\(homeHost);Lab Mac=127.0.0.1:9")
        let allAgentsNav = element(app, "sidebar.allAgents")
        XCTAssertTrue(allAgentsNav.waitForExistence(timeout: 15))
        expectation(for: NSPredicate(format: "label CONTAINS %@", "2 waiting"), evaluatedWith: allAgentsNav)
        waitForExpectations(timeout: 15)

        tapWhenTappable(allAgentsNav, "All agents")
        let allTitle = element(app, "allAgents.title")
        XCTAssertTrue(allTitle.waitForExistence(timeout: 10))
        let titleLabel = allTitle.label

        let homeHeader = scrollToVisible(app, element(app, "computerLabel.section.fixture-2"))
        XCTAssertTrue(homeHeader.label.contains("2 agents, 1 waiting"), homeHeader.label)

        let writerCard = revealAboveCapsule(app, scrollToVisible(app, element(app, "flock.agent.writer")))
        let editorCard = revealAboveCapsule(app, scrollToVisible(app, element(app, "flock.agent.editor")))
        XCTAssertTrue(writerCard.exists && editorCard.exists)
        let writerMaxX = writerCard.frame.maxX
        let editorMinX = editorCard.frame.minX

        continueAfterFailure = true
        XCTAssertTrue(titleLabel.contains("3 agents"), titleLabel)
        XCTAssertTrue(titleLabel.contains("1 factory project"), titleLabel)
        XCTAssertTrue(titleLabel.contains("2 waiting"), titleLabel)
        XCTAssertLessThanOrEqual(
            writerMaxX, editorMinX,
            "secondary computer without factory projects keeps its two-column running grid in All agents"
        )
    }

    func testAnsweredFactoryAskLingersInAllAgents() throws {
        let heads = #"""
        [{"id":"proj-1","name":"notes","goal":"A notes page with search","state":"running",
          "counts":{"working":2,"owner_answer":1,"done":4},"folder":"~/code/notes"}]
        """#
        let agents = #"""
        [{"pane_id":"p-pay","alias":"payments","kind":"claude","state":"working","workspace_label":"webapp"}]
        """#
        let stub = try StubDaemon(.computer(
            name: "Work Mac", agents: agents, questions: "[\(Self.sampleAsk)]",
            factory: heads, pendingAction: nil
        ))
        stub.pendingActionState = Self.sampleAsk
        stub.answerHandler = { [weak stub] _ in
            stub?.questionsState = "[]"
            stub?.pendingActionState = nil
            return (200, #"{"ok":true,"spoken":"Answered."}"#)
        }
        let host = try stub.start()
        defer { stub.stop() }

        let app = launch(computers: "Work Mac=\(host)")
        XCTAssertTrue(element(app, "sidebar.factory.proj-1").waitForExistence(timeout: 15))
        tapWhenTappable(element(app, "sidebar.allAgents"), "All agents")
        XCTAssertTrue(element(app, "factoryAsk.fask-del-1.card").waitForExistence(timeout: 10))

        let statesBeforeAnswer = stub.requests("GET /api/state")
        let option1 = revealAboveCapsule(
            app, scrollToVisible(app, app.buttons["factoryAsk.fask-del-1.option.1"].firstMatch)
        )
        tapWhenTappable(option1, "Keep it option on factory ask")
        XCTAssertTrue(waitUntil(5) {
            stub.requests("POST /api/pending/answer") >= 1 && stub.requests("GET /api/state") > statesBeforeAnswer
        }, "post-answer /api/state refresh completed")
        usleep(150_000)
        let lingeredInAll = element(app, "factoryAsk.fask-del-1.answered").exists

        // Working filter hides settled asks, while All shows it while lingering.
        tapWhenTappable(element(app, "allAgents.filter.working"), "Working filter")
        XCTAssertFalse(element(app, "factoryAsk.fask-del-1.card").exists)
        tapWhenTappable(element(app, "allAgents.filter.all"), "All filter")

        XCTAssertTrue(
            lingeredInAll,
            "settled factory ask card must linger with confirmation after /api/state drops the open ask"
        )
    }

    /// A page opened from a project belongs to it: anything else chosen in the sidebar, and the project going away, closes it,
    /// so a setting is never changed on a project other than the one that is selected.
    func testProjectPagesCloseWhenAnotherProjectIsChosenOrTheirsIsGone() throws {
        let notes = #"{"id":"proj-1","name":"notes","goal":"A notes page","state":"running","counts":{},"folder":"~/code/notes"}"#
        let photos = #"{"id":"proj-2","name":"photos","goal":"Faster thumbnails","state":"running","counts":{},"folder":"~/code/photos"}"#
        let stub = try StubDaemon(.computer(name: "Work Mac", agents: "[]", questions: "[]", factory: "[\(notes),\(photos)]"))
        stub.enableEvents = true
        for (id, value) in [("proj-1", "3"), ("proj-2", "7")] {
            stub.factoryGraphs[id] = #"{"protocol":1,"project":"\#(id)","tasks":[]}"#
            stub.factorySettings[id] = #"{"protocol":1,"rows":[{"name":"max_running","label":"max running","value":"\#(value)","default":"5","min":1,"max":20,"top":true}]}"#
        }
        let host = try stub.start()
        defer { stub.stop() }
        let app = launch(computers: "Work Mac=\(host)")
        let row = element(app, "factorySettings.row.max_running")
        func openSettings() {
            tapWhenTappable(app.buttons["factoryProject.settings"].firstMatch, "Settings", timeout: 15)
            XCTAssertTrue(row.waitForExistence(timeout: 10))
        }

        tapWhenTappable(element(app, "sidebar.factory.proj-1"), "notes in sidebar", timeout: 15)
        openSettings()
        XCTAssertEqual(app.textFields["max running"].value as? String, "3")

        tapWhenTappable(element(app, "sidebar.factory.proj-2"), "photos in sidebar")
        XCTAssertTrue(row.waitForNonExistence(timeout: 5), "another project closes the first one's settings")
        openSettings()
        XCTAssertEqual(app.textFields["max running"].value as? String, "7", "the selected project's own settings")

        tapWhenTappable(element(app, "sidebar.allAgents"), "All agents")
        XCTAssertTrue(row.waitForNonExistence(timeout: 5), "All agents closes them")

        tapWhenTappable(element(app, "sidebar.factory.proj-2"), "photos in sidebar again")
        openSettings()
        stub.factoryState = "[\(notes)]"
        stub.emitFactoryChanged(project: "proj-2")
        XCTAssertTrue(app.staticTexts["This project is gone."].waitForExistence(timeout: 10))
        XCTAssertTrue(row.waitForNonExistence(timeout: 5), "a project that is gone closes them")
    }

    func testGoneFactoryProjectOnIPadShowsProjectGoneInsteadOfAgentGone() throws {
        let heads = #"""
        [{"id":"proj-1","name":"notes","goal":"A notes page with search","state":"running",
          "counts":{"working":2,"owner_answer":1,"done":4},"folder":"~/code/notes"}]
        """#
        let agents = #"""
        [{"pane_id":"p-pay","alias":"payments","kind":"claude","state":"working","workspace_label":"webapp"}]
        """#
        let stub = try StubDaemon(.computer(name: "Work Mac", agents: agents, questions: "[]", factory: heads))
        stub.enableEvents = true
        stub.factoryGraphs["proj-1"] = Self.sampleGraph
        let host = try stub.start()
        defer { stub.stop() }

        let app = launch(computers: "Work Mac=\(host)")
        XCTAssertTrue(element(app, "sidebar.factory.proj-1").waitForExistence(timeout: 15))
        XCTAssertTrue(waitUntil(5) { stub.requests("GET /events") >= 1 })

        tapWhenTappable(element(app, "sidebar.factory.proj-1"), "notes in sidebar")
        let board = element(app, "factoryProject.board")
        XCTAssertTrue(board.waitForExistence(timeout: 15))

        stub.factoryState = "[]"
        stub.emitFactoryChanged(project: "proj-1")
        XCTAssertTrue(board.waitForNonExistence(timeout: 10))
        continueAfterFailure = true
        XCTAssertFalse(app.staticTexts["That agent is gone"].exists, "a factory project must never show IPadAgentGone")
        XCTAssertFalse(element(app, "agentGone.back").exists)
        XCTAssertTrue(app.staticTexts["This project is gone."].waitForExistence(timeout: 3))
    }

    // slow: up to 113 s on a slow CI runner (census 2026-12-15), twice that for the variance between runners
    func testSidebarAndAllAgentsAtLargestText() throws {
        executionTimeAllowance = 240
        let workHeads = #"""
        [{"id":"proj-1","name":"customer-portal-migration","goal":"Migrate portal","state":"running",
          "counts":{"working":2,"owner_answer":1,"done":1},"folder":"~/code/customer-portal-migration"},
         {"id":"proj-2","name":"recipes","goal":"Import recipes","state":"finished",
          "counts":{"done":4},"folder":"~/code/recipes"}]
        """#
        let homeHeads = #"""
        [{"id":"proj-home","name":"photos","goal":"Organise albums","state":"stopped",
          "counts":{"done":1,"queued":1},"folder":"~/code/photos"}]
        """#
        let workStub = try StubDaemon(.computer(
            name: "Work Mac", agents: "[]", questions: "[\(Self.sampleAsk)]",
            factory: workHeads, pendingAction: Self.sampleAsk
        ))
        workStub.factoryGraphs["proj-1"] = Self.sampleGraph
        let homeStub = try StubDaemon(.computer(name: "Home Mac", agents: "[]", questions: "[]", factory: homeHeads))

        let workHost = try workStub.start()
        defer { workStub.stop() }
        let homeHost = try homeStub.start()
        defer { homeStub.stop() }

        let app = launch(
            computers: "Work Mac=\(workHost);Home Mac=\(homeHost)",
            extra: ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"]
        )
        let longRow = element(app, "sidebar.factory.proj-1")
        XCTAssertTrue(longRow.waitForExistence(timeout: 15))
        XCTAssertEqual(longRow.label, "customer-portal-migration factory, running, 1 waiting on you")
        XCTAssertLessThanOrEqual(longRow.frame.maxX, 390.5)

        let homeSidebarHeader = element(app, "computerLabel.sidebar.fixture-2")
        XCTAssertTrue(homeSidebarHeader.waitForExistence(timeout: 10))
        let homeSidebarSummary = homeSidebarHeader.label

        tapWhenTappable(element(app, "sidebar.allAgents"), "All agents at AX5")
        let allTitle = element(app, "allAgents.title")
        XCTAssertTrue(allTitle.waitForExistence(timeout: 10))
        let titleLabel = allTitle.label

        let askCard = scrollToVisible(app, element(app, "factoryAsk.fask-del-1.card"))
        let askMaxY = askCard.frame.maxY
        let headCard = scrollToVisible(app, element(app, "flock.factory.proj-1"))
        XCTAssertLessThanOrEqual(askMaxY, headCard.frame.minY, "AX5 collapses All agents to a single column")

        let doneFold = revealAboveCapsule(app, scrollToVisible(app, app.buttons["flock.section.done"].firstMatch))
        let doneFoldLabel = doneFold.label

        scrollToTop(app)
        let tappableHead = revealAboveCapsule(app, scrollToVisible(app, element(app, "flock.factory.proj-1")))
        tapWhenTappable(tappableHead, "project head in All agents at AX5")
        XCTAssertTrue(element(app, "factoryProject.board").waitForExistence(timeout: 15))

        continueAfterFailure = true
        XCTAssertTrue(homeSidebarSummary.contains("1 factory project"), homeSidebarSummary)
        XCTAssertTrue(titleLabel.contains("3 factory projects"), titleLabel)
        XCTAssertEqual(doneFoldLabel, "Done (1)")
    }

    func testAllAgentsShowsEmptyStateWhenOnlyExitedAgentsExist() throws {
        let agents = #"""
        [{"pane_id":"p-old","alias":"old","kind":"claude","state":"exited","workspace_label":"webapp"},
         {"pane_id":"p-stale","alias":"stale","kind":"codex","state":"unknown","workspace_label":"webapp"}]
        """#
        let stub = try StubDaemon(.computer(name: "Work Mac", agents: agents, questions: "[]", factory: "[]"))
        let host = try stub.start()
        defer { stub.stop() }

        let app = launch(computers: "Work Mac=\(host)")
        XCTAssertTrue(element(app, "sidebar.empty").waitForExistence(timeout: 15))
        tapWhenTappable(element(app, "sidebar.allAgents"), "All agents")
        XCTAssertTrue(
            element(app, "allAgents.empty").waitForExistence(timeout: 10),
            "All agents must show its empty state when only exited or unknown agents exist"
        )
        XCTAssertTrue(app.staticTexts["No agents running."].exists)
        XCTAssertFalse(element(app, "allAgents.showAll").exists)
        XCTAssertFalse(element(app, "allAgents.grid").exists)
    }

    func testPaneSplitAndSwitchMenusExcludeFactoryCoordinatorAndWorkerPanes() throws {
        let heads = #"""
        [{"id":"proj-1","name":"notes","goal":"A notes page with search","state":"running",
          "counts":{"working":2,"done":3},"folder":"~/code/notes","coordinator_pane":"coord-notes-1"}]
        """#
        let agents = #"""
        [{"pane_id":"p-pay","alias":"payments","kind":"claude","state":"working","workspace_label":"webapp"},
         {"pane_id":"p-api","alias":"api","kind":"codex","state":"idle","workspace_label":"webapp"},
         {"pane_id":"p-w8","alias":"worker-t8","kind":"codex","state":"working","workspace_label":"notes",
          "labels":{"sheepdog.project":"proj-1","sheepdog.role":"worker"}},
         {"pane_id":"coord-notes-1","alias":"coord-notes","kind":"claude","state":"blocked","workspace_label":"notes"}]
        """#
        let coordDialog = #"""
        {"id":"ap-coord","pane_id":"coord-notes-1","kind":"answer_prompt","agent":"notes",
         "question":"Allow gh pr list?","command":"gh pr list",
         "options":[{"index":1,"label":"Yes","default":true},{"index":2,"label":"No"}]}
        """#
        let stub = try StubDaemon(.computer(
            name: "Work Mac", agents: agents, questions: "[\(coordDialog)]",
            factory: heads, pendingAction: coordDialog
        ))
        let host = try stub.start()
        defer { stub.stop() }

        let app = launch(computers: "Work Mac=\(host)")
        let paymentsRow = element(app, "sidebar.agent.payments")
        XCTAssertTrue(paymentsRow.waitForExistence(timeout: 15))
        tapWhenTappable(paymentsRow, "payments in sidebar")
        XCTAssertTrue(element(app, "agentScreen.header").waitForExistence(timeout: 10))

        // Split menu must offer ordinary agents and exclude factory worker and coordinator panes.
        let splitButton = element(app, "pane.split")
        let apiSplit = app.collectionViews.buttons["api"].firstMatch
        for _ in 0 ..< 3 where !apiSplit.exists {
            tapWhenTappable(splitButton, "Split menu")
            _ = apiSplit.waitForExistence(timeout: 5)
        }
        XCTAssertTrue(apiSplit.exists, "ordinary agent api appears in Split menu")
        let splitHasCoord = app.collectionViews.buttons["coord-notes"].exists
            || element(app, "pane.split.coord-notes").exists
        let splitHasWorker = app.collectionViews.buttons["worker-t8"].exists
            || element(app, "pane.split.worker-t8").exists
        // Close it on the sidebar's computer name (one computer: plain text).
        // closeMenu's tap point lands on the "api" row since the sidebar shows
        // its computer, and would open api in place of payments.
        let header = element(app, "computerLabel.sidebar.fixture-1")
        // A coordinate tap: under the open menu nothing is hittable. The
        // agent actions tap below waits until it is, i.e. the menu closed.
        header.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).tap()

        // Agent actions Switch agent submenu must likewise exclude factory worker and coordinator panes.
        tapWhenTappable(element(app, "agentScreen.menu"), "Agent actions menu")
        let switchMenu = app.collectionViews.buttons["Switch agent"].firstMatch
        XCTAssertTrue(switchMenu.waitForExistence(timeout: 5), "Switch agent submenu appears")
        tapWhenTappable(switchMenu, "Switch agent submenu")
        let apiSwitch = app.collectionViews.buttons["api"].firstMatch
        XCTAssertTrue(apiSwitch.waitForExistence(timeout: 5), "ordinary agent api appears in Switch agent")
        let switchHasCoord = app.collectionViews.buttons["coord-notes"].exists
        let switchHasWorker = app.collectionViews.buttons["worker-t8"].exists

        continueAfterFailure = true
        XCTAssertFalse(splitHasCoord, "blocked factory coordinator must not appear in Split menu")
        XCTAssertFalse(splitHasWorker, "factory worker must not appear in Split menu")
        XCTAssertFalse(switchHasCoord, "blocked factory coordinator must not appear in Switch agent menu")
        XCTAssertFalse(switchHasWorker, "factory worker must not appear in Switch agent menu")
    }

    private func waitUntil(_ timeout: TimeInterval = 5, _ check: () -> Bool) -> Bool {
        let deadline = Date().addingTimeInterval(timeout)
        while Date() < deadline {
            if check() { return true }
            usleep(100_000)
        }
        return check()
    }
}
