import XCTest

/// iOS PR 2 "settings in plain words" against `StubDaemon`: a daemon that sends `help` and `group`
/// (`docs/dev/design/factory-ui.md` section 5). The older-daemon layout stays covered by `FactorySettingsUITests`.
final class FactorySettingsWordsUITests: XCTestCase {
    override func setUpWithError() throws { continueAfterFailure = false }

    static let tasksHelp = "How many tasks the factory works on at the same time."
    static let engineHelp = "How many minutes an agent gets to start up."

    static func rows(maxRunning: String = "5", startMinutes: String = "2") -> String {
        #"{"protocol":1,"rows":["#
            + #"{"name":"max_running","label":"Tasks at once","help":"\#(tasksHelp)","group":"main","value":"\#(maxRunning)","default":"5","min":1,"max":20,"top":true},"#
            + #"{"name":"models.worker","label":"Worker models","help":"Write the code.","group":"main","value":"claude/sonnet/medium","default":"claude/sonnet/medium","min":0,"max":0,"clis":["claude","codex"],"top":true},"#
            + #"{"name":"task_size_limit","label":"Largest task","help":"The biggest task the coordinator may plan.","group":"Task size","value":"400","default":"400","min":50,"max":2000},"#
            + #"{"name":"start_minutes","label":"Time to start","help":"\#(engineHelp)","group":"Engine: Agents","unit":"minutes","value":"\#(startMinutes)","default":"2","min":1,"max":10}]}"#
    }

    private func openSettings(_ stub: StubDaemon) throws -> XCUIApplication {
        let host = try stub.start()
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogComputers", "Work Mac=\(host)"]
        app.launch()
        showAgentsPane(app)
        tapWhenTappable(scrollToVisible(app, app.descendants(matching: .any)["flock.factory.proj-1"].firstMatch), "notes head")
        tapWhenTappable(scrollToVisible(app, app.buttons["factoryProject.settings"].firstMatch), "Settings")
        return app
    }

    private func stubWithWords(maxRunning: String = "5") throws -> StubDaemon {
        let stub = try StubDaemon(.computer(name: "Work Mac", agents: "[]", questions: "[]", factory: FactorySettingsUITests.runningNotes))
        stub.enableEvents = true
        stub.factoryGraphs["proj-1"] = FactorySettingsUITests.emptyGraph
        stub.factorySettings["proj-1"] = Self.rows(maxRunning: maxRunning)
        return stub
    }

    /// The daemon's side of one change: the read-back card, then the rows after Save.
    private func answer(_ stub: StubDaemon, _ question: String, name: String, was: String, value: String, rowsAfter: String) {
        stub.proposeSettingHandler = { [weak stub] proj, _ in
            let ask = #"{"id":"ask-rule-1","project":"\#(proj)","kind":"rule","gated":true,"question":"\#(question)","options":["Save","Keep current"],"recommend":"Save","set":{"name":"\#(name)","value":"\#(value)","was":"\#(was)"},"asked_by":"engine","at":"2026-12-10T09:00:00Z","status":"open"}"#
            let card = #"{"id":"fask-ask-rule-1","pane_id":"factory:\#(proj)","kind":"answer_prompt","agent":"notes","question":"\#(question)","summary":"\#(question)","factory":{"project":"\#(proj)","kind":"rule"},"options":[{"index":1,"label":"Save","default":true,"recommended":true},{"index":2,"label":"Keep current"}]}"#
            stub?.factoryAsks = #"{"protocol":1,"asks":[\#(ask)]}"#
            stub?.questionsState = "[\(card)]"
            stub?.pendingActionState = card
            stub?.emitFactoryChanged(project: proj)
            return (200, #"{"ok":true,"ask":\#(ask)}"#)
        }
        stub.answerHandler = { [weak stub] _ in
            stub?.factorySettings["proj-1"] = rowsAfter
            stub?.factoryAsks = #"{"protocol":1,"asks":[]}"#
            stub?.questionsState = "[]"
            stub?.pendingActionState = nil
            stub?.emitFactoryChanged(project: "proj-1")
            return (200, #"{"ok":true,"spoken":"Answered Save."}"#)
        }
    }

    /// Main page: the words under each name, never behind a tap; the rest is one tap (More settings) and one more (Engine).
    func testMainPageThenMoreSettingsThenEngineFold() throws {
        let stub = try stubWithWords()
        defer { stub.stop() }
        let app = try openSettings(stub)

        XCTAssertTrue(app.staticTexts[Self.tasksHelp].waitForExistence(timeout: 10), "the explanation is shown without a tap")
        XCTAssertTrue(app.descendants(matching: .any)["factorySettings.row.models.worker"].exists)
        XCTAssertFalse(app.staticTexts["Largest task"].exists, "other groups are not on the main page")
        XCTAssertFalse(app.buttons["factorySettings.allFold"].exists, "the old fold is for older daemons")

        tapWhenTappable(scrollToVisible(app, app.buttons["factorySettings.moreLink"].firstMatch), "More settings")
        XCTAssertTrue(app.navigationBars["More settings"].waitForExistence(timeout: 10))
        XCTAssertTrue(app.staticTexts["Largest task"].exists)
        let fold = scrollToVisible(app, app.buttons["factorySettings.engineFold"].firstMatch)
        XCTAssertEqual(fold.label, "Engine (1)")
        XCTAssertFalse(app.staticTexts[Self.engineHelp].exists, "the Engine fold starts closed")
        tapWhenTappable(fold, "Engine fold")
        XCTAssertTrue(scrollToVisible(app, app.staticTexts[Self.engineHelp].firstMatch).exists)
        XCTAssertTrue(app.staticTexts["Agents"].exists, "a small heading per engine group, without the Engine prefix")
    }

    /// Change, the read-back card and Save stay (confirming is a safety rule); the row then says what changed.
    func testChangeIsReadBackSavedAndShownAsChanged() throws {
        let stub = try stubWithWords()
        defer { stub.stop() }
        let question = "This project: Tasks at once 6 (now 5). Save?"
        answer(stub, question, name: "max_running", was: "5", value: "6", rowsAfter: Self.rows(maxRunning: "6"))
        let app = try openSettings(stub)

        XCTAssertFalse(app.staticTexts["Changed. Default 5."].exists)
        tapWhenTappable(scrollToVisible(app, app.buttons["factorySettings.increment.max_running"].firstMatch), "+ Tasks at once")
        tapWhenTappable(scrollToVisible(app, app.buttons["Change Tasks at once"].firstMatch), "Change")
        XCTAssertTrue(app.staticTexts[question].waitForExistence(timeout: 10), "the read-back uses the plain name")
        tapWhenTappable(scrollToVisible(app, app.buttons["Save (Recommended)"].firstMatch), "Save")
        XCTAssertTrue(app.staticTexts["Saved. The engine uses it from now on."].waitForExistence(timeout: 5))
        XCTAssertTrue(scrollToVisible(app, app.staticTexts["Changed. Default 5."].firstMatch).exists)
        XCTAssertTrue(app.buttons["Set Tasks at once back to the default, 5"].exists)
    }

    /// The same on More settings, down in the Engine fold: focus, the read-back and the saved value all reach the pushed page.
    // slow: up to 205 s on a slow CI runner (census 2026-12-15), so a hang fails after 5 min, not the default 3
    func testChangeOnMoreSettingsInTheEngineFold() throws {
        executionTimeAllowance = 300
        let stub = try stubWithWords()
        defer { stub.stop() }
        let question = "This project: Time to start 3 minutes (now 2 minutes). Save?"
        answer(stub, question, name: "start_minutes", was: "2", value: "3", rowsAfter: Self.rows(startMinutes: "3"))
        let app = try openSettings(stub)

        tapWhenTappable(scrollToVisible(app, app.textFields["Tasks at once"].firstMatch), "the main page's field")
        XCTAssertTrue(app.staticTexts["From 1 to 20"].waitForExistence(timeout: 5), "the range shows while its field has focus")
        tapWhenTappable(scrollToVisible(app, app.buttons["factorySettings.moreLink"].firstMatch), "More settings")
        tapWhenTappable(scrollToVisible(app, app.textFields["Largest task"].firstMatch), "a field on More settings")
        XCTAssertTrue(app.staticTexts["From 50 to 2000"].waitForExistence(timeout: 5), "and on More settings")

        tapWhenTappable(scrollToVisible(app, app.buttons["factorySettings.engineFold"].firstMatch), "Engine fold")
        tapWhenTappable(scrollToVisible(app, app.buttons["factorySettings.increment.start_minutes"].firstMatch), "+ Time to start")
        // "Largest task" keeps the keyboard up, and on a short phone (iPhone 13) Change and Save end
        // under it, where a swipe of the whole app did not move the form: drag the form itself.
        // (`app.scrollViews.firstMatch` can be the keyboard's predictions bar.)
        let form = app.scrollViews.containing(.button, identifier: "factorySettings.increment.start_minutes").firstMatch
        let largest = app.textFields["Largest task"].firstMatch
        tapWhenTappable(revealInForm(form, app.buttons["Change Time to start"].firstMatch, avoiding: largest), "Change")
        XCTAssertTrue(app.staticTexts[question].waitForExistence(timeout: 10))
        tapWhenTappable(revealInForm(form, app.buttons["Save (Recommended)"].firstMatch, avoiding: largest), "Save")
        XCTAssertTrue(app.staticTexts["Saved. The engine uses it from now on."].waitForExistence(timeout: 5))
        XCTAssertTrue(revealInForm(form, app.staticTexts["Changed. Default 2 minutes."].firstMatch, avoiding: largest).exists)
        XCTAssertEqual(app.textFields["Time to start"].value as? String, "3")
    }
}
