import Foundation
import XCTest
@testable import SheepdogKit

/// iOS PR 2 "settings in plain words" (`docs/dev/design/factory-ui.md` section 5 and the PR table).
/// The daemon (PR 1) sends `help` and `group` on every row; the app must also work with an older daemon that sends neither.
/// The pure layout rules live in `FactorySettingsLayout`, so no view is needed to test them.
final class FactorySettingsWordsTests: XCTestCase {
    /// A newer daemon, in the daemon's row order. `max_rounds` keeps `top`: with words, `group` decides, not `top`.
    static let wordsJSON = #"""
    {"protocol":1,"rows":[
      {"name":"max_running","label":"Tasks at once","help":"How many tasks the factory works on at the same time.","group":"main","value":"5","default":"5","min":1,"max":20,"top":true},
      {"name":"review_rounds","label":"Reviews before a merge","help":"How many times a change must pass review.","group":"main","value":"2","default":"2","min":1,"max":5},
      {"name":"pool_floor_percent","label":"Quota to keep","help":"Keeps the last part of your model quota for you.","group":"main","unit":"percent","value":"10","default":"1","min":0,"max":50},
      {"name":"models.coordinator","label":"Coordinator models","help":"Plan the project.","group":"main","value":"claude/opus/medium","default":"claude/opus/medium","min":0,"max":0,"clis":["claude","codex"],"top":true},
      {"name":"models.plan_reviewer","label":"Plan checker models","help":"Check a plan before work starts.","group":"main","value":"","default":"","min":0,"max":0,"clis":["claude"],"top":true},
      {"name":"task_size_limit","label":"Largest task","help":"The biggest task the coordinator may plan.","group":"Task size","value":"400","default":"400","min":50,"max":2000},
      {"name":"max_rounds","label":"Most reviews per try","help":"How many reviews one try may have.","group":"Reviews","value":"5","default":"5","min":2,"max":10,"top":true},
      {"name":"build_hours","label":"Hours per try","help":"How many hours a worker may work on one try.","group":"Time, tests and disk","value":"4","default":"4","min":1,"max":24},
      {"name":"start_minutes","label":"Time to start","help":"How many minutes an agent gets to start up.","group":"Engine: Agents","unit":"minutes","value":"2","default":"2","min":1,"max":10},
      {"name":"quiet_minutes","label":"Silent agent","help":"An agent that shows no sign of life is interrupted.","group":"Engine: Agents","value":"20","default":"20","min":5,"max":120},
      {"name":"review_minutes","label":"Time for a review","help":"How many minutes one review may take.","group":"Engine: Reviews","value":"45","default":"45","min":5,"max":240},
      {"name":"sweep_minutes","label":"Cleanup","help":"How often the factory clears away leftovers.","group":"","value":"5","default":"5","min":1,"max":60},
      {"name":"future_knob","label":"A new one","help":"A setting this app does not know.","group":"Extras","value":"1","default":"1","min":0,"max":3}
    ]}
    """#

    private func decode(_ json: String) throws -> [FactorySettingRow] {
        struct Reply: Decodable { let rows: [FactorySettingRow] }
        return try DaemonClient.decoder.decode(Reply.self, from: Data(json.utf8)).rows
    }

    private func ids(_ rows: [FactorySettingRow]) -> [String] { rows.map(\.name) }

    func testRowsDecodeWithAndWithoutTheNewFields() throws {
        let rows = try decode(Self.wordsJSON)
        XCTAssertEqual(rows[0].help, "How many tasks the factory works on at the same time.")
        XCTAssertEqual(rows[0].group, "main")
        XCTAssertEqual(rows.first { $0.name == "start_minutes" }?.group, "Engine: Agents")

        let old = try decode(FactorySettingsTests.sampleRowsJSON)
        XCTAssertTrue(old.allSatisfy { $0.help == nil && $0.group == nil }, "an older daemon sends neither field")
        XCTAssertEqual(old.first { $0.name == "max_running" }?.label, "max running", "the old label is shown as sent")
    }

    func testOlderDaemonKeepsTodaysLayout() throws {
        let layout = FactorySettingsLayout(rows: try decode(FactorySettingsTests.sampleRowsJSON))
        XCTAssertFalse(layout.usesWords)
        XCTAssertEqual(ids(layout.numbers), ["max_running"], "main keeps the `top` rows")
        XCTAssertEqual(ids(layout.models), [
            "models.coordinator", "models.worker", "models.reviewer", "models.retro",
            "models.plan_reviewer", "models.integrator",
        ])
        XCTAssertEqual(layout.moreTitle, "All settings (5)")
        XCTAssertEqual(layout.more.count, 1)
        XCTAssertNil(layout.more[0].title)
        XCTAssertEqual(ids(layout.more[0].rows), ["review_rounds", "ci_stalled_minutes", "second_reviewer", "design_gate", "dispatch_workflow"])
        XCTAssertTrue(layout.engine.isEmpty)
        XCTAssertEqual(layout.engineCount, 0)
    }

    func testNewDaemonPutsEachRowOnMainUnderMoreOrInTheEngineFold() throws {
        let rows = try decode(Self.wordsJSON)
        let layout = FactorySettingsLayout(rows: rows)
        XCTAssertTrue(layout.usesWords)

        XCTAssertEqual(ids(layout.numbers), ["max_running", "review_rounds", "pool_floor_percent"])
        XCTAssertEqual(ids(layout.models), ["models.coordinator", "models.plan_reviewer"])
        XCTAssertEqual(layout.moreTitle, "More settings")

        XCTAssertEqual(layout.more.map(\.title), ["Task size", "Reviews", "Time, tests and disk", "Extras"],
                       "groups in the daemon's order; an unknown group keeps the name the daemon sent")
        XCTAssertEqual(ids(layout.more[1].rows), ["max_rounds"], "group wins over `top`")
        XCTAssertEqual(ids(layout.more[3].rows), ["future_knob"])

        XCTAssertEqual(layout.engine.map(\.title), ["Agents", "Reviews", nil], "the Engine prefix is not shown; no heading when none is given")
        XCTAssertEqual(ids(layout.engine[0].rows), ["start_minutes", "quiet_minutes"])
        XCTAssertEqual(ids(layout.engine[2].rows), ["sweep_minutes"], "an empty group is an engine setting")
        XCTAssertEqual(layout.engineCount, 4)
        XCTAssertEqual(layout.engineTitle, "Engine (4)")
    }

    func testNothingIsHiddenInEitherLayout() throws {
        for json in [Self.wordsJSON, FactorySettingsTests.sampleRowsJSON] {
            let rows = try decode(json)
            let layout = FactorySettingsLayout(rows: rows)
            let shown = layout.numbers + layout.models + layout.more.flatMap(\.rows) + layout.engine.flatMap(\.rows)
            XCTAssertEqual(Set(ids(shown)), Set(ids(rows)))
            XCTAssertEqual(shown.count, rows.count, "no row is shown twice")
        }
        XCTAssertTrue(FactorySettingsLayout(rows: []).numbers.isEmpty)
    }

    func testChangedAndRangeWording() throws {
        var row = try XCTUnwrap(decode(Self.wordsJSON).first { $0.name == "max_running" })
        XCTAssertNil(row.changedLine, "nothing is said about a row at its default")
        XCTAssertEqual(row.rangeLine, "From 1 to 20")
        row.value = "8"
        XCTAssertEqual(row.changedLine, "Changed. Default 5.")

        var gate = try XCTUnwrap(decode(FactorySettingsTests.sampleRowsJSON).first { $0.name == "design_gate" })
        gate.value = "owner"
        XCTAssertEqual(gate.changedLine, "Changed. Default not set.")
        XCTAssertNil(gate.rangeLine, "only a number has a range")

        row.problem = "Tasks at once 8: allowed 1–20"
        XCTAssertNil(row.changedLine, "a stored problem is shown as a problem, not as changed")
    }

    func testTheUnitIsSaidWithTheNumbers() throws {
        let rows = try decode(Self.wordsJSON)
        var start = try XCTUnwrap(rows.first { $0.name == "start_minutes" })
        XCTAssertEqual(start.rangeLine, "From 1 to 10 minutes")
        start.value = "5"
        XCTAssertEqual(start.changedLine, "Changed. Default 2 minutes.")
        start.defaultValue = "1"
        XCTAssertEqual(start.changedLine, "Changed. Default 1 minute.", "one of it, as the read-back says it")

        let quota = try XCTUnwrap(rows.first { $0.name == "pool_floor_percent" })
        XCTAssertEqual(quota.changedLine, "Changed. Default 1 percent.")
        XCTAssertEqual(quota.rangeLine, "From 0 to 50 percent")
        XCTAssertEqual(rows.first { $0.name == "max_running" }?.withUnit("5"), "5", "no unit, nothing added")
    }

    func testChangedModelsAreWrittenLikeTheRow() throws {
        var row = try XCTUnwrap(decode(Self.wordsJSON).first { $0.name == "models.coordinator" })
        row.value = "claude/sonnet/medium"
        XCTAssertEqual(row.displayValue, "claude · sonnet · medium")
        XCTAssertEqual(row.changedLine, "Changed. Default claude · opus · medium.")
        row.defaultValue = "claude/opus/medium, codex/gpt/high"
        XCTAssertEqual(row.changedLine, "Changed. Default claude · opus · medium, codex · gpt · high.")
        row.defaultValue = ""
        XCTAssertEqual(row.changedLine, "Changed. Default not set.")
    }

    func testBlankHelpIsNoExplanation() throws {
        let blank = #"{"rows":[{"name":"a","label":"a","help":" ","value":"1","default":"1","min":0,"max":3,"top":true}]}"#
        XCTAssertFalse(FactorySettingsLayout(rows: try decode(blank)).usesWords)
    }
}
