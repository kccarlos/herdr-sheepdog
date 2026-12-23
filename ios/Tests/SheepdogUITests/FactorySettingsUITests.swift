import XCTest

/// UI tests for app-factory PR 11a against `StubDaemon`: read-only settings screen from
/// `FactoryProjectView`, top rows & "All settings (N)" VoiceOver fold, chips & notes,
/// stored-value problem alerts, live `factory.changed` reloads, finished projects (D11),
/// and load error / retry / empty states.
final class FactorySettingsUITests: UITestCase {
    override func setUpWithError() throws { continueAfterFailure = false }

    func launch(host: String) -> XCUIApplication {
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogComputers", "Work Mac=\(host)"]
        app.launch()
        return app
    }

    static let runningNotes = #"[{"id":"proj-1","name":"notes","goal":"A notes page with search","state":"running","counts":{"working":1,"done":2},"folder":"~/code/notes"}]"#
    /// A project that goes away while its settings are open takes them with it.
    func testSettingsCloseWhenTheirProjectIsGone() throws {
        let stub = try StubDaemon(.computer(name: "Work Mac", agents: "[]", questions: "[]", factory: Self.runningNotes))
        stub.enableEvents = true
        stub.factoryGraphs["proj-1"] = Self.emptyGraph
        stub.factorySettings["proj-1"] = Self.settingsJSON()
        let host = try stub.start()
        defer { stub.stop() }
        let app = launch(host: host)
        showAgentsPane(app)
        tapWhenTappable(scrollToVisible(app, app.descendants(matching: .any)["flock.factory.proj-1"].firstMatch), "notes head")
        tapWhenTappable(scrollToVisible(app, app.buttons["factoryProject.settings"].firstMatch), "Settings")
        let row = app.descendants(matching: .any)["factorySettings.row.max_running"].firstMatch
        XCTAssertTrue(row.waitForExistence(timeout: 10))

        stub.factoryState = "[]"
        stub.factoryGraphs["proj-1"] = nil
        stub.factorySettings["proj-1"] = nil
        stub.emitFactoryChanged(project: "proj-1")
        XCTAssertTrue(row.waitForNonExistence(timeout: 10))
        XCTAssertTrue(app.buttons["factoryProject.settings"].waitForNonExistence(timeout: 10), "the board closes too")
    }

    static let emptyGraph = #"{"protocol":1,"project":"proj-1","folder":"~/code/notes","tasks":[]}"#

    static func settingsJSON(
        maxRunning: String = "3",
        worker: String = "claude/sonnet/medium",
        planReviewer: String = "",
        maxRounds: String = "3",
        taskSizeLimit: String = "400"
    ) -> String {
        #"{"protocol":1,"rows":[{"name":"models.coordinator","label":"coordinator models","value":"claude/opus/medium","default":"claude/opus/medium","min":0,"max":0,"clis":["claude","codex","agy"],"top":true},"#
            + #"{"name":"models.worker","label":"worker models","value":"\#(worker)","default":"claude/sonnet/medium","min":0,"max":0,"clis":["claude","codex","agy"],"models":{"agy":["gemini-4-carbon","gemini-4-neon"]},"top":true},"#
            + #"{"name":"models.reviewer","label":"reviewer models","value":"claude/opus/medium, claude/sonnet/medium","default":"claude/opus/medium, claude/sonnet/medium","min":0,"max":0,"clis":["claude","codex","agy"],"top":true},"#
            + #"{"name":"models.retro","label":"retro models","value":"claude/opus/high","default":"claude/opus/high","min":0,"max":0,"clis":["claude","agy"],"top":true},"#
            + #"{"name":"models.plan_reviewer","label":"plan reviewer models","value":"\#(planReviewer)","default":"","min":0,"max":0,"clis":["claude","agy"],"top":true},"#
            + #"{"name":"max_running","label":"max running","value":"\#(maxRunning)","default":"3","min":1,"max":20,"top":true},"#
            + #"{"name":"review_rounds","label":"review rounds","value":"2","default":"2","min":1,"max":5},"#
            + #"{"name":"max_rounds","label":"max rounds","value":"\#(maxRounds)","default":"5","min":2,"max":10},"#
            + #"{"name":"task_size_limit","label":"task size limit","value":"\#(taskSizeLimit)","default":"400","min":50,"max":2000},"#
            + #"{"name":"second_reviewer","label":"second reviewer","value":"opus","default":"opus","min":0,"max":0,"allowed":["opus","codex"],"note":"not used while reviewer models are set"},"#
            + #"{"name":"dispatch_workflow","label":"dispatch workflow","value":"","default":"","min":0,"max":0}]}"#
    }

    func waitUntil(_ timeout: TimeInterval = 5, _ check: () -> Bool) -> Bool {
        let deadline = Date().addingTimeInterval(timeout)
        while Date() < deadline {
            if check() { return true }
            usleep(100_000)
        }
        return check()
    }
}
