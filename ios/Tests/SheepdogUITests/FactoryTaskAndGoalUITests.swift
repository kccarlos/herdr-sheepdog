import XCTest

/// Failing UI tests for app-factory PR 10 against `StubDaemon` (no daemon
/// checkout): tapping a task opens the read-only task view (steps, run line,
/// last decision + why, rounds, empty states, no worker window), New goal on
/// a stopped project, then Reopen once it is finished, with real daemon refusals.
final class FactoryTaskAndGoalUITests: UITestCase {
    override func setUpWithError() throws { continueAfterFailure = false }

    private func launch(host: String) -> XCUIApplication {
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogComputers", "Work Mac=\(host)"]
        app.launch()
        return app
    }

    private static let runningNotes = #"[{"id":"proj-1","name":"notes","goal":"A notes page with search","state":"running","counts":{"working":1,"queued":1,"done":1},"folder":"~/code/notes"}]"#
    private static let stoppedNotes = #"[{"id":"proj-1","name":"notes","goal":"A notes page with search","state":"stopped","counts":{"queued":1,"done":1},"folder":"~/code/notes"}]"#
    private static let finishedNotes = #"[{"id":"proj-1","name":"notes","goal":"A notes page with search","state":"finished","counts":{"done":2},"folder":"~/code/notes"}]"#
    private static let sampleGraph = #"{"protocol":1,"project":"proj-1","folder":"~/code/notes","tasks":[{"ref":"T8","title":"feat: tags","brief":"Tags on a note, and a tag filter on the notes page.","stage":"working","why_waiting":"Worker is working","after":["T6"],"dependents":["T11"],"layer":1,"rounds":2,"model":"gpt-6.2-sol","terminal":"w-8","run_role":"worker","run_cli":"codex","run_started_at":"2026-11-25T11:01:00Z","last_actor_decision":{"at":"2026-11-25T11:05:00Z","by":"coordinator","decision":"sent back","why":"the tag index must be case-insensitive"},"steps":[{"name":"planned","state":"done"},{"name":"implementing","state":"now","text":"sent back from review round 1; 1 round done"},{"name":"review","state":"todo","text":"needs 2 passing, at most 5"}]},{"ref":"T11","title":"feat: sync","stage":"queued","after":[],"dependents":[],"layer":2,"rounds":0,"steps":[]},{"ref":"T9","title":"feat: export to PDF","stage":"done","after":[],"dependents":[],"layer":0,"rounds":0,"last_actor_decision":{"at":"2026-11-25T11:04:00Z","by":"coordinator","decision":"dropped T9","why":"owner said to skip the export"},"steps":[{"name":"planned","state":"done"},{"name":"dropped","state":"ended","text":"ended without merging"}]}]}"#

    /// Tapping a task opens the task view with steps, run role/cli/model, last decision + why,
    /// rounds, brief, VoiceOver labels, dropped task view, empty states, and no worker window.
    func testTapTaskOpensTaskViewWithStepsRunLastDecisionRoundsEmptyAndNoWorkerWindow() throws {
        func question(_ task: String) -> String {
            #"{"id":"ask-\#(task)","pane_id":"factory:proj-1","kind":"answer_prompt","agent":"notes","question":"About \#(task)?","summary":"About \#(task)?","factory":{"project":"proj-1","task":"\#(task)","kind":"choice"},"options":[{"index":1,"label":"Yes","default":true},{"index":2,"label":"No"}]}"#
        }
        let stub = try StubDaemon(.computer(name: "Work Mac", agents: "[]", questions: "[\(question("T8")),\(question("T11"))]", factory: Self.runningNotes))
        stub.factoryGraphs["proj-1"] = Self.sampleGraph
        let host = try stub.start(); defer { stub.stop() }

        let app = launch(host: host)
        showAgentsPane(app)
        tapWhenTappable(scrollToVisible(app, app.descendants(matching: .any)["flock.factory.proj-1"].firstMatch), "notes head")
        XCTAssertTrue(app.descendants(matching: .any)["factoryProject.board"].waitForExistence(timeout: 15))

        let t8 = scrollToVisible(app, app.buttons["factoryProject.task.T8"].firstMatch)
        XCTAssertTrue(t8.label.hasPrefix("T8, feat: tags, Sent back from review round 1, "), t8.label)
        tapWhenTappable(t8, "T8 row")
        XCTAssertTrue(app.descendants(matching: .any)["factoryTask.view"].waitForExistence(timeout: 10))
        XCTAssertTrue(app.staticTexts["feat: tags"].exists)
        XCTAssertTrue(app.buttons["question.ask-T8.option.1"].exists, "the task's own question can be answered here")
        XCTAssertFalse(app.buttons["question.ask-T11.option.1"].exists, "not another task's")
        XCTAssertFalse(app.descendants(matching: .any)["agentScreen.terminal"].exists || app.buttons["factoryTask.window"].exists, "no worker window in v1")

        let step1 = app.descendants(matching: .any)["factoryTask.step.1"].firstMatch
        XCTAssertTrue(scrollToVisible(app, step1).label.hasPrefix("implementing, now: sent back from review round 1; 1 round done. Running now: worker, codex, gpt-6.2-sol"), step1.label)
        XCTAssertTrue(scrollToVisible(app, app.descendants(matching: .any)["factoryTask.lastDecision"].firstMatch).exists)
        XCTAssertTrue(app.staticTexts.matching(NSPredicate(format: "label BEGINSWITH 'coordinator · ' AND label CONTAINS ':05'")).firstMatch.exists, "a decision of an earlier day has its time too")
        XCTAssertTrue(app.staticTexts.matching(NSPredicate(format: "label CONTAINS 'The tag index must be case-insensitive'")).firstMatch.exists)
        XCTAssertTrue(scrollToVisible(app, app.descendants(matching: .any)["factoryTask.brief"].firstMatch).exists)
        XCTAssertTrue(app.staticTexts["After T6"].exists)

        app.navigationBars.buttons.element(boundBy: 0).tap()
        tapWhenTappable(scrollToVisible(app, app.buttons["factoryProject.doneFold"].firstMatch), "done fold")
        tapWhenTappable(scrollToVisible(app, app.descendants(matching: .any)["factoryProject.task.T9"].firstMatch), "T9 dropped row")
        XCTAssertTrue(app.descendants(matching: .any)["factoryTask.view"].waitForExistence(timeout: 10))
        XCTAssertTrue(app.descendants(matching: .any).matching(NSPredicate(format: "label CONTAINS 'ended without merging'")).firstMatch.exists)
        XCTAssertTrue(app.staticTexts.matching(NSPredicate(format: "label CONTAINS 'Owner said to skip the export'")).firstMatch.exists)
        XCTAssertFalse(app.descendants(matching: .any).matching(NSPredicate(format: "label CONTAINS 'Running now'")).firstMatch.exists)

        app.navigationBars.buttons.element(boundBy: 0).tap()
        scrollToTop(app)
        let notStarted = scrollToVisible(app, app.buttons["factoryProject.notStartedFold"].firstMatch)
        XCTAssertEqual(notStarted.value as? String, "Hidden", "closed while another task is under way")
        XCTAssertFalse(app.buttons["factoryProject.task.T11"].exists)
        tapWhenTappable(notStarted, "not started fold")
        tapWhenTappable(scrollToVisible(app, app.buttons["factoryProject.task.T11"].firstMatch), "T11 empty row")
        XCTAssertTrue(app.staticTexts["No steps recorded yet."].waitForExistence(timeout: 10))
        XCTAssertFalse(app.descendants(matching: .any)["factoryTask.lastDecision"].exists || app.descendants(matching: .any)["factoryTask.brief"].exists)
    }

    /// New goal on a stopped project: Cancel sends nothing; submit posts `/api/factory/projects/start`
    /// with folder + new goal and updates the board to running. Once it is finished, a refused Reopen says why
    /// and keeps the typed goal, and the next try goes on.
    // slow: shares a launch (44 s on a Mac mini, more on a CI runner)
    func testNewGoalOnStoppedProjectPostsStartAndUpdatesBoard() throws {
        let stub = try StubDaemon(.computer(name: "Work Mac", agents: "[]", questions: "[]", factory: Self.stoppedNotes))
        stub.enableEvents = true
        stub.factoryGraphs["proj-1"] = Self.sampleGraph
        stub.startHandler = { [weak stub] _ in
            stub?.factoryState = #"[{"id":"proj-1","name":"notes","goal":"Add keyboard shortcuts","state":"running","counts":{"working":1,"done":1},"folder":"~/code/notes"}]"#
            return (200, #"{"ok":true,"device_id":"dev-1"}"#)
        }
        let host = try stub.start(); defer { stub.stop() }

        let app = launch(host: host)
        showAgentsPane(app)
        tapWhenTappable(scrollToVisible(app, app.descendants(matching: .any)["flock.factory.proj-1"].firstMatch), "stopped notes head")
        XCTAssertTrue(app.descendants(matching: .any)["factoryProject.board"].waitForExistence(timeout: 15))

        let goalSheet = app.descendants(matching: .any)["factoryProject.goalSheet"].firstMatch
        tapMenuItem(app, menu: "factoryProject.menu", item: "factoryProject.newGoal", until: goalSheet)
        let submit = app.buttons["factoryProject.goal.submit"].firstMatch
        XCTAssertEqual(submit.label, "Start with this goal")
        XCTAssertFalse(submit.isEnabled, "empty goal disables submit")
        tapWhenTappable(app.buttons["factoryProject.goal.cancel"].firstMatch, "Cancel")
        XCTAssertEqual(stub.requests("POST /api/factory/projects/start"), 0)

        // Opus B1 & Carbon 1/2: Resume on a 400 start-check reply shows `ac.refused`
        // ("…press Resume again.") plus each check, detail, and parsed command fix with Copy.
        stub.startHandler = { _ in
            (400, #"{"error":"not starting; fix these first","results":[{"name":"git version","status":"ok","detail":"git 2.47"},{"name":"start claude","status":"fail","detail":"claude is not signed in","fix":"run: claude auth login (opens a browser), then try again"}]}"#)
        }
        tapWhenTappable(app.buttons["factoryProject.resume"].firstMatch, "Resume with failing checks")
        let resumeRefusal = app.staticTexts["Not started: a start check failed. Fix it, then press Resume again."].firstMatch
        XCTAssertTrue(resumeRefusal.waitForExistence(timeout: 10))
        XCTAssertTrue(app.staticTexts["git version"].exists)
        XCTAssertTrue(app.staticTexts["start claude"].exists)
        XCTAssertTrue(app.staticTexts.matching(NSPredicate(format: "label CONTAINS 'claude is not signed in'")).firstMatch.exists)
        XCTAssertFalse(app.staticTexts.matching(NSPredicate(format: "label CONTAINS 'Fix: run:'")).firstMatch.exists, "command fix must strip raw 'run:' prefix")
        XCTAssertTrue(app.buttons["Copy the command claude auth login"].exists, "command fix must offer Copy")

        stub.startHandler = { [weak stub] _ in
            stub?.factoryState = #"[{"id":"proj-1","name":"notes","goal":"Add keyboard shortcuts","state":"running","counts":{"working":1,"done":1},"folder":"~/code/notes"}]"#
            return (200, #"{"ok":true,"device_id":"dev-1"}"#)
        }
        tapMenuItem(app, menu: "factoryProject.menu", item: "factoryProject.newGoal", until: goalSheet)
        typeWhenFocused(app.descendants(matching: .any)["factoryProject.goal.field"].firstMatch, "Add keyboard shortcuts")
        tapWhenTappable(submit, "Start with this goal")

        XCTAssertTrue(app.staticTexts["Add keyboard shortcuts"].waitForExistence(timeout: 10))
        XCTAssertTrue(app.descendants(matching: .any)["Running, Work Mac"].waitForExistence(timeout: 10))
        XCTAssertFalse(resumeRefusal.exists, "moving to running clears stale Resume start-check refusal")
        XCTAssertTrue(stub.startBodies().contains { $0.contains("~/code/notes") && $0.contains("Add keyboard shortcuts") })

        let listens = XCTNSPredicateExpectation(predicate: NSPredicate { _, _ in stub.requests("GET /events") >= 1 }, object: nil)
        XCTAssertEqual(XCTWaiter().wait(for: [listens], timeout: 10), .completed, "the app listens for changes")
        stub.factoryState = Self.finishedNotes
        stub.emitFactoryChanged(project: "proj-1")
        XCTAssertTrue(app.staticTexts["Finished. To go on, reopen it with a new goal."].waitForExistence(timeout: 10))
        let reopen = app.buttons["factoryProject.reopen"].firstMatch
        XCTAssertEqual(reopen.label, "Reopen with a new goal")
        tapWhenTappable(reopen, "Reopen with a new goal")
        XCTAssertEqual(submit.label, "Reopen with this goal")

        stub.startHandler = { _ in (409, #"{"code":"already_closed","error":"This project is finished. Give it a new goal."}"#) }
        let field = app.descendants(matching: .any)["factoryProject.goal.field"].firstMatch
        typeWhenFocused(field, "Add dark mode")
        tapWhenTappable(submit, "Submit, refused")
        XCTAssertTrue(app.staticTexts["This project is finished. Give it a new goal."].waitForExistence(timeout: 10))
        XCTAssertEqual(field.value as? String, "Add dark mode", "a refusal keeps the typed goal")

        stub.startHandler = { _ in (400, #"{"error":"start checks failed","results":[{"name":"start claude","status":"fail","detail":"claude is not signed in","fix":"run: claude auth login"}]}"#) }
        tapWhenTappable(submit, "Submit, failing checks")
        XCTAssertTrue(app.staticTexts["Not started: a start check failed. Fix it, then press Reopen again."].waitForExistence(timeout: 10))
        XCTAssertTrue(app.staticTexts.matching(NSPredicate(format: "label CONTAINS 'claude is not signed in'")).firstMatch.exists)
        XCTAssertFalse(app.staticTexts.matching(NSPredicate(format: "label CONTAINS 'Fix: run:'")).firstMatch.exists)
        XCTAssertTrue(app.buttons["Copy the command claude auth login"].exists, "the goal sheet's command fix offers Copy")

        stub.startHandler = { [weak stub] _ in
            stub?.factoryState = #"[{"id":"proj-1","name":"notes","goal":"Add dark mode","state":"running","counts":{"working":1,"done":2},"folder":"~/code/notes"}]"#
            return (200, #"{"ok":true,"device_id":"dev-1"}"#)
        }
        tapWhenTappable(submit, "Reopen with dark mode")
        XCTAssertTrue(app.staticTexts["Add dark mode"].waitForExistence(timeout: 10))
        XCTAssertTrue(app.descendants(matching: .any)["Running, Work Mac"].waitForExistence(timeout: 10))
        XCTAssertTrue(stub.startBodies().contains { $0.contains("~/code/notes") && $0.contains("Add dark mode") })
    }
}
