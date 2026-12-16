import XCTest

/// A factory project on iPhone against `StubDaemon`: its coordinator's terminal, the status line and
/// question sheet, and the Board.
final class FactoryProjectBoardUITests: XCTestCase {
    override func setUpWithError() throws { continueAfterFailure = false }

    private func launch(host: String) -> XCUIApplication {
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogComputers", "Work Mac=\(host)"]
        app.launch()
        return app
    }

    private static let runningNotes = #"[{"id":"proj-1","name":"notes","goal":"A notes page with search","state":"running","counts":{"working":2,"owner_answer":1,"done":1},"folder":"~/code/notes","coordinator_pane":"coord-notes-1"}]"#
    /// Its coordinator is starting, so its page is the Board.
    private static let startingNotes = runningNotes.replacingOccurrences(of: #","coordinator_pane":"coord-notes-1""#, with: "")
    private static let stoppedNotes = #"[{"id":"proj-1","name":"notes","goal":"A notes page with search","state":"stopped","counts":{"owner_answer":1,"done":1},"folder":"~/code/notes"}]"#
    private static let finishedNotes = #"[{"id":"proj-1","name":"notes","goal":"A notes page with search","state":"finished","counts":{"done":2},"folder":"~/code/notes"}]"#
    private static let sampleGraph = #"{"protocol":1,"project":"proj-1","folder":"~/code/notes","tasks":[{"ref":"T10","title":"feat: import","stage":"owner_answer","why_waiting":"Delete the old notes table?","after":[],"dependents":[],"layer":0,"rounds":0,"steps":[{"name":"planned","state":"done"},{"name":"implementing","state":"now"}]},{"ref":"T8","title":"feat: tags","stage":"working","why_waiting":"Worker is working","after":[],"dependents":[],"layer":0,"rounds":1,"run_role":"worker","run_cli":"codex","run_started_at":"2026-11-25T11:01:00Z","last_actor_decision":{"at":"2026-11-25T11:03:00Z","by":"coordinator","decision":"sent back","why":"the tag index must be case-insensitive"},"steps":[{"name":"planned","state":"done"},{"name":"implementing","state":"now","text":"sent back from review round 1; 1 round done"},{"name":"review","state":"todo"}]},{"ref":"T14","title":"feat: search filters","stage":"done","after":[],"dependents":[],"layer":0,"rounds":0,"steps":[{"name":"planned","state":"done"},{"name":"merged","state":"done"}]}]}"#
    private static let sampleAsk = #"{"id":"fask-del-1","pane_id":"factory:proj-1","kind":"answer_prompt","agent":"notes","question":"Delete the old notes table?","summary":"Delete the old notes table?","factory":{"project":"proj-1","task":"T10","kind":"delete"},"options":[{"index":1,"label":"Keep it","default":true,"recommended":true},{"index":2,"label":"Delete it"}]}"#

    private func open(_ app: XCUIApplication) {
        showAgentsPane(app)
        tapWhenTappable(scrollToVisible(app, app.descendants(matching: .any)["flock.factory.proj-1"].firstMatch), "notes head")
    }

    private func waitForTerminal(_ app: XCUIApplication, _ text: String, file: StaticString = #filePath, line: UInt = #line) {
        let terminal = app.descendants(matching: .any)["agentScreen.terminal"].firstMatch
        XCTAssertTrue(terminal.waitForExistence(timeout: 15), "the terminal", file: file, line: line)
        let shows = XCTNSPredicateExpectation(predicate: NSPredicate(format: "value CONTAINS %@", text), object: terminal)
        XCTAssertEqual(XCTWaiter().wait(for: [shows], timeout: 15), .completed, "the terminal shows \(text)", file: file, line: line)
    }

    /// The owner's way through: the terminal, the question's card, the Board, Stop and Resume. What they were writing to the
    /// coordinator is still there when a new one has replaced it.
    func testProjectOpensItsTerminalQuestionSheetBoardStopAndResume() throws {
        let stub = try StubDaemon(.computer(name: "Work Mac", agents: "[]", questions: "[\(Self.sampleAsk)]", factory: Self.runningNotes, pendingAction: Self.sampleAsk))
        stub.enableEvents = true
        stub.factoryGraphs["proj-1"] = Self.sampleGraph
        stub.screens["coord-notes-1"] = "first coordinator\n"
        stub.screens["coord-notes-2"] = "second coordinator\n"
        stub.stopHandler = { [weak stub] _ in stub?.factoryState = Self.stoppedNotes; return (200, #"{"ok":true}"#) }
        stub.startHandler = { [weak stub] _ in
            stub?.factoryState = Self.runningNotes.replacingOccurrences(of: "coord-notes-1", with: "coord-notes-2")
            return (200, #"{"ok":true}"#)
        }
        stub.answerHandler = { [weak stub] _ in
            stub?.questionsState = "[]"
            stub?.pendingActionState = nil
            stub?.factoryState = Self.runningNotes.replacingOccurrences(of: #","owner_answer":1"#, with: "")
            return (200, #"{"ok":true,"spoken":"Answered."}"#)
        }
        let host = try stub.start(); defer { stub.stop() }

        let app = launch(host: host)
        open(app)
        waitForTerminal(app, "first coordinator")
        let status = app.buttons["factoryProject.status"].firstMatch
        XCTAssertEqual(status.label, "1 question for you")
        let draft = app.textFields["agentScreen.field"].firstMatch
        typeWhenFocused(draft, "Skip the export")

        tapWhenTappable(status, "status line")
        tapWhenTappable(app.buttons["question.fask-del-1.option.1"].firstMatch, "Keep it")
        XCTAssertTrue(app.buttons["question.fask-del-1.option.1"].waitForNonExistence(timeout: 10), "the last answer closes the sheet")
        XCTAssertTrue(stub.answerBodies().contains { $0.contains("fask-del-1") })
        let counts = app.buttons.matching(NSPredicate(format: "identifier == 'factoryProject.status' AND label == '2 working · 1 of 3 done'")).firstMatch
        XCTAssertTrue(counts.waitForExistence(timeout: 10), status.label)

        // Without a question the status line opens the Board; a terminal that was covered goes on when it is back.
        tapWhenTappable(counts, "status line")
        XCTAssertTrue(app.descendants(matching: .any)["factoryProject.board"].waitForExistence(timeout: 10))
        stub.screens["coord-notes-1"] = "first coordinator, later\n"
        app.navigationBars.buttons.element(boundBy: 0).tap()
        waitForTerminal(app, "first coordinator, later")

        tapWhenTappable(app.buttons["factoryProject.openBoard"].firstMatch, "Board")
        let stop = app.buttons["factoryProject.stop"].firstMatch
        tapWhenTappable(stop, "Stop")
        tapWhenTappable(app.buttons["Keep it running"].firstMatch, "Keep it running")
        XCTAssertEqual(stub.requests("POST /api/factory/projects/stop"), 0)
        tapWhenTappable(stop, "Stop again")
        tapWhenTappable(app.buttons["Stop the project"].firstMatch, "Stop the project")
        let resume = app.buttons["factoryProject.resume"].firstMatch
        XCTAssertTrue(resume.waitForExistence(timeout: 10))
        XCTAssertTrue(stub.stopBodies().contains { $0.contains("proj-1") })
        tapWhenTappable(resume, "Resume")
        XCTAssertTrue(stop.waitForExistence(timeout: 10), "the Board the owner opened stays")
        XCTAssertTrue(stub.startBodies().contains { $0.contains("~/code/notes") && $0.contains("A notes page with search") })

        app.navigationBars.buttons.element(boundBy: 0).tap()
        waitForTerminal(app, "second coordinator")
        XCTAssertEqual(draft.value as? String, "Skip the export")
    }

    /// No terminal, no dead end: the Board takes its place and gives it back.
    func testTheBoardTakesThePlaceOfATerminalThatGoesAway() throws {
        let stub = try StubDaemon(.computer(name: "Work Mac", agents: "[]", questions: "[]", factory: Self.runningNotes))
        stub.enableEvents = true
        stub.factoryGraphs["proj-1"] = Self.sampleGraph
        stub.screens["coord-notes-1"] = "notes coordinator ready\n"
        let host = try stub.start(); defer { stub.stop() }

        let app = launch(host: host)
        open(app)
        waitForTerminal(app, "notes coordinator ready")

        stub.factoryState = #"[{"id":"proj-1","name":"notes","goal":"A notes page with search","state":"running","counts":{"working":1},"folder":"~/code/notes"}]"#
        stub.emitFactoryChanged(project: "proj-1")
        XCTAssertTrue(app.staticTexts["The coordinator is starting. Its terminal opens on the project's page."].waitForExistence(timeout: 10))
        XCTAssertFalse(app.textFields["agentScreen.field"].exists)

        stub.factoryState = Self.runningNotes
        stub.emitFactoryChanged(project: "proj-1")
        waitForTerminal(app, "notes coordinator ready")

    }

    /// The Board was never opened, so it has no tasks to show and one thing to do.
    func testGoingOfflineOnTheTerminalOffersTryAgain() throws {
        let stub = try StubDaemon(.computer(name: "Work Mac", agents: "[]", questions: "[]", factory: Self.runningNotes))
        stub.enableEvents = true
        stub.screens["coord-notes-1"] = "notes coordinator ready\n"
        let host = try stub.start(); defer { stub.stop() }

        let app = launch(host: host)
        open(app)
        waitForTerminal(app, "notes coordinator ready")

        stub.stop()
        XCTAssertTrue(app.staticTexts["Can't reach Work Mac. This may be out of date."].waitForExistence(timeout: 60))
        XCTAssertTrue(app.buttons["factoryProject.reconnect"].exists)
        XCTAssertFalse(app.buttons["factoryProject.retry"].exists, "one Try again, not two")
    }

    func testCoordinatorWindowControlsAndRestrictions() throws {
        let stub = try StubDaemon(.computer(name: "Work Mac", agents: "[]", questions: "[]", factory: Self.runningNotes))
        stub.factoryGraphs["proj-1"] = Self.sampleGraph
        stub.screens["coord-notes-1"] = "● factory ask T10 \"Delete the old notes table?\"\n> Ready\n"
        let host = try stub.start(); defer { stub.stop() }

        let app = launch(host: host)
        open(app)

        let header = app.descendants(matching: .any)["agentScreen.header"].firstMatch
        XCTAssertTrue(header.waitForExistence(timeout: 10))
        XCTAssertTrue(header.label.contains("notes") && header.label.lowercased().contains("coordinator"), header.label)
        let terminal = app.descendants(matching: .any)["agentScreen.terminal"].firstMatch
        XCTAssertTrue(terminal.waitForExistence(timeout: 10))
        expectation(for: NSPredicate(format: "value CONTAINS 'factory ask T10'"), evaluatedWith: terminal)
        waitForExpectations(timeout: 15)

        XCTAssertTrue(app.descendants(matching: .any)["agentScreen.keyBar"].exists)
        let field = app.textFields["agentScreen.field"].firstMatch
        XCTAssertTrue(field.exists && field.label == "Message to the notes coordinator")
        for id in ["agentScreen.stop", "agentScreen.attach", "agentScreen.menu", "agentScreen.menu.rename", "agentScreen.menu.stop", "agentScreen.menu.close", "agentScreen.menu.files"] {
            XCTAssertFalse(app.descendants(matching: .any)[id].exists, "\(id) must be absent in coordinator window")
        }
        tapWhenTappable(app.buttons["agentScreen.key.more"].firstMatch, "More keys")
        XCTAssertTrue(app.buttons["moreKeys.done"].waitForExistence(timeout: 10))
        XCTAssertFalse(app.buttons["moreKeys.ctrlC"].exists, "no Interrupt row in coordinator More keys")
        tapWhenTappable(app.buttons["moreKeys.done"].firstMatch, "Done")
    }

    /// D10 interactive gaps: typing a clarifying prompt (without answering any ask or calling /say),
    /// Esc and Ctrl-C via keyboard/More keys allowed, and a 409 blocked refusal keeping the
    /// draft while keys still reach the dialog.
    func testCoordinatorWindowInputKeysAndBlockedRefusal() throws {
        let stub = try StubDaemon(.computer(name: "Work Mac", agents: "[]", questions: "[\(Self.sampleAsk)]", factory: Self.runningNotes, pendingAction: Self.sampleAsk))
        stub.enableEvents = true
        stub.factoryGraphs["proj-1"] = Self.sampleGraph
        stub.screens["coord-notes-1"] = "● factory ask T10 \"Delete the old notes table?\"\n> Ready\n"
        let host = try stub.start(); defer { stub.stop() }

        let app = launch(host: host)
        showAgentsPane(app)
        tapWhenTappable(scrollToVisible(app, app.descendants(matching: .any)["flock.factory.proj-1"].firstMatch), "notes head")

        let terminal = app.descendants(matching: .any)["agentScreen.terminal"].firstMatch
        XCTAssertTrue(terminal.waitForExistence(timeout: 10))
        expectation(for: NSPredicate(format: "value CONTAINS 'factory ask T10'"), evaluatedWith: terminal)
        waitForExpectations(timeout: 15)

        // 1. Esc on the key bar and ⌃C in More keys (Keys grid) work; keyboard toggle stays present.
        XCTAssertTrue(app.buttons["agentScreen.key.typing"].exists)
        let esc = app.buttons["agentScreen.key.esc"].firstMatch
        XCTAssertTrue(esc.waitForExistence(timeout: 5) && esc.isEnabled)
        tapWhenTappable(esc, "Esc")
        XCTAssertTrue(waitUntil(5) { stub.agentInputBodies().contains { $0.pane == "coord-notes-1" && $0.body.contains("\"esc\"") } })

        tapWhenTappable(app.buttons["agentScreen.key.more"].firstMatch, "More keys")
        XCTAssertTrue(app.buttons["moreKeys.done"].waitForExistence(timeout: 10))
        XCTAssertFalse(app.buttons["moreKeys.ctrlC"].exists, "no Interrupt row in coordinator More keys")
        let gridCtrlC = app.buttons["moreKeys.⌃C"].firstMatch
        XCTAssertTrue(gridCtrlC.waitForExistence(timeout: 5) && gridCtrlC.isEnabled)
        tapWhenTappable(gridCtrlC, "Keys grid Ctrl-C")
        XCTAssertTrue(waitUntil(5) { stub.agentInputBodies().contains { $0.pane == "coord-notes-1" && $0.body.contains("ctrl+c") } })
        tapWhenTappable(app.buttons["moreKeys.done"].firstMatch, "Done")

        // 2. Typing a clarifying question posts to /api/agents/<pane>/input, clears the field, and never answers an ask or calls /say.
        let field = app.textFields["agentScreen.field"].firstMatch
        let send = app.buttons["agentScreen.send"].firstMatch
        typeWhenFocused(field, "Why drop the old table?")
        tapWhenTappable(send, "Send clarifying question")
        XCTAssertTrue(waitUntil(5) { stub.agentInputBodies().contains { $0.pane == "coord-notes-1" && $0.body.contains("Why drop the old table?") } })
        XCTAssertTrue(waitUntil(5) {
            let v = field.value as? String
            return v == nil || v == "" || v == "Ask the notes coordinator…"
        }, "prompt field clears after sending")
        XCTAssertTrue(stub.answerBodies().isEmpty, "typing in the coordinator window never answers an ask")
        XCTAssertTrue(stub.sayBodies().isEmpty, "typing in the coordinator window is not an owner wake (/say)")

        // 3. Blocked coordinator 409 shows app.win.blocked, preserves unsent text, and keys still reach the dialog.
        stub.agentInputHandler = { _, body in
            if body.contains("\"text\"") {
                return (409, #"{"error":"notes is waiting at a prompt; answer it first"}"#)
            }
            return (200, #"{"kind":"keys","spoken":"Sent."}"#)
        }
        typeWhenFocused(field, "Hold on a second")
        tapWhenTappable(send, "Send while blocked")
        let blocked = app.descendants(matching: .any).matching(
            NSPredicate(format: "label == %@", "Not sent: the notes coordinator is waiting at its own prompt. Answer it with the keys, or on its card in Agents.")
        ).firstMatch
        XCTAssertTrue(blocked.waitForExistence(timeout: 10))
        XCTAssertEqual(field.value as? String, "Hold on a second", "blocked refusal must keep unsent draft in the box")
        let inputsBeforeKey = stub.agentInputBodies().count
        tapWhenTappable(app.buttons["agentScreen.key.enter"].firstMatch, "Enter while blocked")
        XCTAssertTrue(waitUntil(5) {
            stub.agentInputBodies().count > inputsBeforeKey && stub.agentInputBodies().last?.body.contains("\"enter\"") == true
        }, "keys still reach the coordinator's dialog while blocked")
    }

    /// D12: Opening another computer's project coordinator window talks to that computer
    /// directly without moving the voice off the current computer.
    func testRemoteComputerCoordinatorWindowUsesOriginatingComputer() throws {
        let workStub = try StubDaemon(.computer(name: "Work Mac", agents: "[]", questions: "[]", factory: "[]"))
        workStub.screens["coord-home-1"] = "WRONG_WORK_MAC_SCREEN\n"
        let homeHead = #"[{"id":"proj-home","name":"photos","goal":"Organise albums","state":"running","counts":{"working":1},"folder":"~/code/photos","coordinator_pane":"coord-home-1"}]"#
        let homeStub = try StubDaemon(.computer(name: "Home Mac", agents: "[]", questions: "[]", factory: homeHead))
        homeStub.factoryGraphs["proj-home"] = #"{"protocol":1,"project":"proj-home","folder":"~/code/photos","tasks":[]}"#
        homeStub.screens["coord-home-1"] = "HOME_COORDINATOR_LIVE_42\n> Ready\n"

        let workHost = try workStub.start(); defer { workStub.stop() }
        let homeHost = try homeStub.start(); defer { homeStub.stop() }

        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogComputers", "Work Mac=\(workHost);Home Mac=\(homeHost)"]
        app.launch()

        showAgentsPane(app)
        let workHeader = app.descendants(matching: .any).matching(identifier: "computerLabel.section.fixture-1").firstMatch
        XCTAssertTrue(workHeader.waitForExistence(timeout: 10))
        XCTAssertTrue(workHeader.label.contains("voice is here"), workHeader.label)

        tapWhenTappable(scrollToVisible(app, app.descendants(matching: .any)["flock.factory.proj-home"].firstMatch), "Home Mac photos head")

        let terminal = app.descendants(matching: .any)["agentScreen.terminal"].firstMatch
        XCTAssertTrue(terminal.waitForExistence(timeout: 10))
        expectation(for: NSPredicate(format: "value CONTAINS 'HOME_COORDINATOR_LIVE_42'"), evaluatedWith: terminal)
        waitForExpectations(timeout: 15)
        XCTAssertFalse((terminal.value as? String ?? "").contains("WRONG_WORK_MAC_SCREEN"))

        typeWhenFocused(app.textFields["agentScreen.field"].firstMatch, "Check album index")
        tapWhenTappable(app.buttons["agentScreen.send"].firstMatch, "Send to Home Mac coordinator")
        XCTAssertTrue(waitUntil(5) { homeStub.agentInputBodies().contains { $0.pane == "coord-home-1" && $0.body.contains("Check album index") } })
        XCTAssertTrue(workStub.agentInputBodies().isEmpty)

        app.navigationBars.buttons.element(boundBy: 0).tap()
        XCTAssertTrue(workMarker.waitForExistence(timeout: 10))
        XCTAssertTrue(workMarker.isSelected)
        XCTAssertEqual(workMarker.label, "Voice is on Work Mac")
    }

    func testBoardEmptyTasksAndLoadErrorStates() throws {
        let heads = #"[{"id":"proj-empty","name":"scratch","goal":"Plan the app","state":"running","counts":{},"folder":"~/code/scratch"},{"id":"proj-err","name":"broken","goal":"Fix builds","state":"running","counts":{"working":1},"folder":"~/code/broken"}]"#
        let stub = try StubDaemon(.computer(name: "Work Mac", agents: "[]", questions: "[]", factory: heads))
        stub.factoryGraphs["proj-empty"] = #"{"protocol":1,"project":"proj-empty","folder":"~/code/scratch","tasks":[]}"#
        stub.factoryGraphErrors["proj-err"] = (503, #"{"error":"factory is not available"}"#)
        let host = try stub.start(); defer { stub.stop() }

        let app = launch(host: host)
        showAgentsPane(app)
        tapWhenTappable(scrollToVisible(app, app.descendants(matching: .any)["flock.factory.proj-empty"].firstMatch), "scratch head")
        XCTAssertTrue(app.staticTexts["no tasks yet"].waitForExistence(timeout: 15))
        XCTAssertTrue(app.staticTexts["The coordinator plans when you say start."].exists)

        app.navigationBars.buttons.element(boundBy: 0).tap()
        tapWhenTappable(scrollToVisible(app, app.descendants(matching: .any)["flock.factory.proj-err"].firstMatch), "broken head")
        XCTAssertTrue(app.staticTexts["Can't load broken. Trying again."].waitForExistence(timeout: 15))
        XCTAssertTrue(app.staticTexts.matching(NSPredicate(format: "label CONTAINS 'The rest of the app still works.'")).firstMatch.exists)

        stub.factoryGraphErrors["proj-err"] = nil
        stub.factoryGraphs["proj-err"] = #"{"protocol":1,"project":"proj-err","folder":"~/code/broken","tasks":[]}"#
        tapWhenTappable(app.buttons["factoryProject.retry"].firstMatch, "Try again")
        XCTAssertTrue(app.staticTexts["no tasks yet"].waitForExistence(timeout: 15))
    }

    /// Stop refusal shown and cleared, Resume announced while it runs, a failed reload keeping the Board, and a project that is gone.
    func testStopRefusalResumeProgressTransientReloadAndGone() throws {
        let stub = try StubDaemon(.computer(name: "Work Mac", agents: "[]", questions: "[\(Self.sampleAsk)]", factory: Self.startingNotes, pendingAction: Self.sampleAsk))
        stub.enableEvents = true
        stub.factoryGraphs["proj-1"] = Self.sampleGraph
        let host = try stub.start(); defer { stub.stop() }

        let app = launch(host: host)
        showAgentsPane(app)
        tapWhenTappable(scrollToVisible(app, app.descendants(matching: .any)["flock.factory.proj-1"].firstMatch), "notes head")

        let board = app.descendants(matching: .any)["factoryProject.board"].firstMatch
        XCTAssertTrue(board.waitForExistence(timeout: 15))
        let stopBtn = app.buttons["factoryProject.stop"].firstMatch
        stub.stopHandler = { _ in (403, #"{"code":"proof_required","error":"proof_required"}"#) }
        tapWhenTappable(stopBtn, "Stop (unpaired)")
        tapWhenTappable(app.buttons["Stop the project"].firstMatch, "Confirm Stop (unpaired)")
        let stopRefusal = app.descendants(matching: .any).matching(NSPredicate(format: "label BEGINSWITH %@", "Not stopped: Work Mac no longer knows this phone.")).firstMatch
        XCTAssertTrue(stopRefusal.waitForExistence(timeout: 10))

        // In-flight Resume on the board announces "Resuming…" to VoiceOver (and successful Stop clears stale Stop refusal).
        stub.stopHandler = { [weak stub] _ in stub?.factoryState = Self.stoppedNotes; return (200, #"{"ok":true}"#) }
        tapWhenTappable(stopBtn, "Stop")
        tapWhenTappable(app.buttons["Stop the project"].firstMatch, "Confirm Stop")
        let resumeBtn = app.buttons["factoryProject.resume"].firstMatch
        XCTAssertTrue(resumeBtn.waitForExistence(timeout: 10))
        XCTAssertFalse(stopRefusal.exists, "successful Stop clears stale Stop refusal")
        XCTAssertEqual(resumeBtn.label, "Resume this project")

        stub.postDelay = 1.5
        stub.startHandler = { [weak stub] _ in stub?.factoryState = Self.startingNotes; return (200, #"{"ok":true}"#) }
        let startsBefore = stub.requests("POST /api/factory/projects/start")
        tapWhenTappable(resumeBtn, "Resume")
        XCTAssertTrue(waitUntil(5) { stub.requests("POST /api/factory/projects/start") > startsBefore })
        XCTAssertTrue(resumeBtn.label.hasPrefix("Resuming"), "in-flight Resume must announce Resuming, got: \(resumeBtn.label)")
        XCTAssertTrue(stopBtn.waitForExistence(timeout: 10))
        stub.postDelay = 0

        XCTAssertTrue(waitUntil(5) { stub.requests("GET /events") >= 1 })
        let graphsBefore = stub.requests("GET /api/factory/projects/proj-1/graph")
        stub.factoryGraphErrors["proj-1"] = (503, #"{"error":"herdr busy"}"#)
        stub.emitFactoryChanged(project: "proj-1")
        XCTAssertTrue(waitUntil(5) { stub.requests("GET /api/factory/projects/proj-1/graph") > graphsBefore })
        XCTAssertFalse(app.staticTexts["Can't load notes. Trying again."].exists, "transient reload failure must keep loaded board")
        XCTAssertTrue(app.descendants(matching: .any)["factoryProject.task.T8"].exists)
        stub.factoryGraphErrors["proj-1"] = nil

        // 404 project-gone dismisses with notice and refreshes the deleted head out of Agents.
        // The list drops the project only with the refusal: dropped earlier, it would close the board before the tap.
        stub.stopHandler = { [weak stub] _ in stub?.factoryState = "[]"; return (404, #"{"error":"factory project not found"}"#) }
        scrollToTop(app)
        tapWhenTappable(stopBtn, "Stop a deleted project")
        tapWhenTappable(app.buttons["Stop the project"].firstMatch, "Confirm Stop")
        XCTAssertTrue(app.staticTexts["This project is gone."].waitForExistence(timeout: 10))
        let goneHead = app.descendants(matching: .any)["flock.factory.proj-1"].firstMatch
        XCTAssertTrue(waitUntil(5) { !goneHead.exists }, "projectGone must refresh the computer so the deleted project head disappears")
    }

    func testUndeliveredGoalNoticePrefillsNewGoalAndClearsWhenSettled() throws {
        let undelivered = #"[{"id":"proj-1","name":"notes","goal":"Add keyboard shortcuts","state":"running","counts":{"done":1},"folder":"~/code/notes","coordinator_pane":"coord-notes-1","goal_undelivered":true}]"#
        let settled = #"[{"id":"proj-1","name":"notes","goal":"Add keyboard shortcuts","state":"running","counts":{"done":1},"folder":"~/code/notes","coordinator_pane":"coord-notes-1"}]"#
        let doneGraph = #"{"protocol":1,"project":"proj-1","folder":"~/code/notes","tasks":[{"ref":"T1","title":"feat: search","stage":"done","after":[],"dependents":[],"layer":0,"rounds":0,"steps":[{"name":"planned","state":"done"},{"name":"merged","state":"done"}]}]}"#

        let stub = try StubDaemon(.computer(name: "Work Mac", agents: "[]", questions: "[]", factory: undelivered))
        stub.factoryGraphs["proj-1"] = doneGraph
        stub.startHandler = { [weak stub] _ in
            stub?.factoryState = settled
            return (200, #"{"ok":true,"device_id":"dev-1"}"#)
        }
        let host = try stub.start(); defer { stub.stop() }

        let app = launch(host: host)
        showAgentsPane(app)
        tapWhenTappable(scrollToVisible(app, app.descendants(matching: .any)["flock.factory.proj-1"].firstMatch), "notes head")
        // The Board pushed over the terminal: its sheets must come up from there too.
        tapWhenTappable(app.buttons["factoryProject.openBoard"].firstMatch, "Board", timeout: 15)
        XCTAssertTrue(app.descendants(matching: .any)["factoryProject.board"].waitForExistence(timeout: 15))

        let notice = app.staticTexts["factoryProject.goalUndelivered"].firstMatch
        XCTAssertTrue(notice.waitForExistence(timeout: 10))
        XCTAssertEqual(notice.label, "The coordinator did not get the new goal. Give it the goal again.")

        tapWhenTappable(app.buttons["factoryProject.newGoal"].firstMatch, "New goal")
        XCTAssertTrue(app.descendants(matching: .any)["factoryProject.goalSheet"].waitForExistence(timeout: 10))
        let field = app.descendants(matching: .any)["factoryProject.goal.field"].firstMatch
        XCTAssertEqual(field.value as? String, "Add keyboard shortcuts", "New goal must prefill the undelivered goal")
        let submit = app.buttons["factoryProject.goal.submit"].firstMatch
        XCTAssertEqual(submit.label, "Give it this goal")
        XCTAssertTrue(submit.isEnabled, "prefilled undelivered goal must enable submit immediately")

        tapWhenTappable(submit, "Give it this goal")
        XCTAssertTrue(waitUntil(10) { !notice.exists }, "undelivered notice must disappear once settled")
        XCTAssertTrue(stub.startBodies().contains { $0.contains("~/code/notes") && $0.contains("Add keyboard shortcuts") })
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
