import Foundation
import XCTest
@testable import SheepdogKit

/// Task graph PR 2 (dev/design/0017-task-graph.md sections 3, 4 and 7): the pure state behind the
/// graph view. Written to fail first. The nine tasks of design example 2 in Not done are the boxes
/// fold:done (T1 to T4 and T9), T5, T6 (needs you), T7, T8 and the lines fold:done to T5 and T6,
/// T5 to T7, T6 to T8.
final class FactoryGraphHighlightTests: XCTestCase {
    private let graph = GraphFixtures.graph(GraphFixtures.nine(), .notDone)

    func testHighlightKeepsTheBoxItsLinesAndTheBoxesAtTheirOtherEnds() {
        let h = graph.highlight(of: "T5")
        XCTAssertTrue(h.isActive)
        XCTAssertEqual(h.boxes, ["fold:done", "T5", "T7"])
        XCTAssertEqual(h.lines, [.init(from: "fold:done", to: "T5"), .init(from: "T5", to: "T7")])
    }

    func testTheRestIsDimmedExceptABoxThatNeedsYou() throws {
        let h = graph.highlight(of: "T5")
        XCTAssertFalse(h.dims(try XCTUnwrap(graph.box("T5"))))
        XCTAssertFalse(h.dims(try XCTUnwrap(graph.box("T7"))))
        XCTAssertTrue(h.dims(try XCTUnwrap(graph.box("T8"))))
        let t6 = try XCTUnwrap(graph.box("T6"))
        XCTAssertTrue(t6.needsYou)
        XCTAssertFalse(h.dims(t6), "a box that needs you is never dimmed")
        XCTAssertFalse(h.dims(.init(from: "T5", to: "T7")))
        XCTAssertTrue(h.dims(.init(from: "T6", to: "T8")))
    }

    func testNothingIsHighlightedForNilOrAnIdThatIsNotABox() {
        for id in [nil, "T99", "fold:nothing"] {
            let h = graph.highlight(of: id)
            XCTAssertFalse(h.isActive, "\(String(describing: id))")
            XCTAssertTrue(h.boxes.isEmpty && h.lines.isEmpty)
            XCTAssertFalse(graph.boxes.contains { h.dims($0) })
            XCTAssertFalse(graph.lines.contains { h.dims($0) })
        }
    }

    func testABoxWithNoLineHighlightsOnlyItselfAndDimsEveryLine() {
        let g = GraphFixtures.graph([GT("A", "working"), GT("B", "working", after: ["A"]), GT("C", "queued")], .all)
        let h = g.highlight(of: "C")
        XCTAssertEqual(h.boxes, ["C"])
        XCTAssertTrue(h.lines.isEmpty)
        XCTAssertTrue(h.dims(.init(from: "A", to: "B")))
    }
}

final class FactoryGraphSelectionTests: XCTestCase {
    private let notDone = GraphFixtures.graph(GraphFixtures.nine(), .notDone)

    private func box(_ id: String, in graph: FactoryGraph? = nil) throws -> FactoryGraph.Box {
        try XCTUnwrap((graph ?? notDone).box(id), id)
    }

    func testTheFirstTouchHighlightsAndTheSecondOpensTheTask() throws {
        var s = FactoryGraphSelection()
        XCTAssertEqual(s.tap(try box("T5"), input: .touch), .highlighted("T5"))
        XCTAssertEqual(s.highlighted, "T5")
        XCTAssertEqual(s.tap(try box("T5"), input: .touch), .open(ref: "T5"))
    }

    func testATouchOnAnotherBoxMovesTheHighlight() throws {
        var s = FactoryGraphSelection(highlighted: "T5")
        XCTAssertEqual(s.tap(try box("T7"), input: .touch), .highlighted("T7"))
        XCTAssertEqual(s.highlighted, "T7")
    }

    func testAPointerClickReturnOrVoiceOverOpensAtOnce() throws {
        var fresh = FactoryGraphSelection()
        XCTAssertEqual(fresh.tap(try box("T5"), input: .direct), .open(ref: "T5"))
        var hovered = FactoryGraphSelection()
        hovered.point(at: "T7")
        XCTAssertEqual(hovered.highlighted, "T7", "hover and keyboard focus highlight")
        XCTAssertEqual(hovered.tap(try box("T7"), input: .direct), .open(ref: "T7"))
    }

    func testPointingAwayEndsAHoverHighlight() {
        var s = FactoryGraphSelection()
        s.point(at: "T7")
        XCTAssertEqual(s.highlighted, "T7")
        s.point(at: nil)
        XCTAssertNil(s.highlighted)
    }

    /// F7: "9 done" goes to All, "2 not started" goes to Not done; a fold is never highlighted.
    func testTappingAFoldMovesTheFilterOneStepAndHighlightsNothing() throws {
        for input in [FactoryGraphSelection.Input.touch, .direct] {
            var s = FactoryGraphSelection(highlighted: "T5")
            XCTAssertEqual(s.tap(try box("fold:done"), input: input), .setFilter(.all))
            XCTAssertNil(s.highlighted, "the filter changes, so the highlight ends (F10)")
        }
        let working = GraphFixtures.graph(GraphFixtures.nine(), .working)
        let wait = try XCTUnwrap(working.boxes.first { $0.kind == .notStartedFold })
        var s = FactoryGraphSelection()
        XCTAssertEqual(s.tap(wait, input: .touch), .setFilter(.notDone))
        XCTAssertNil(s.highlighted)
    }

    func testTheBackgroundAndAChangeOfFilterEndTheHighlight() {
        var s = FactoryGraphSelection(highlighted: "T5")
        s.tapBackground()
        XCTAssertNil(s.highlighted)
        s = FactoryGraphSelection(highlighted: "T5")
        s.filterChanged()
        XCTAssertNil(s.highlighted)
    }

    /// F9: a highlighted task that left the project is forgotten; one that is still there is kept,
    /// also when it finished (F8 holds its box, the view passes `held:`).
    func testARefreshForgetsAHighlightedTaskThatLeftTheProject() {
        var s = FactoryGraphSelection(highlighted: "T5")
        s.refresh(with: GraphFixtures.graph(GraphFixtures.nine().filter { $0.ref != "T5" }, .notDone, held: "T5"))
        XCTAssertNil(s.highlighted)
        s = FactoryGraphSelection(highlighted: "T5")
        var finished = GraphFixtures.nine()
        finished[4].stage = "done"
        s.refresh(with: GraphFixtures.graph(finished, .notDone, held: s.highlighted))
        XCTAssertEqual(s.highlighted, "T5")
    }
}

/// Carried over from the old graph tests (status words, dashed borders, VoiceOver labels), now on
/// FactoryGraph with All. Daemon JSON as in the old test; "dependents" is empty, so no "before".
final class FactoryGraphWordsTests: XCTestCase {
    func testStatusWordsDashedBordersAndLabelsOfEveryStage() throws {
        let json = #"""
        [{"ref":"T1","title":"Notes page","stage":"done","after":[],"dependents":[],"layer":0,"rounds":0,"steps":[{"name":"merged","state":"done"}]},
         {"ref":"T6","title":"Storage","stage":"done","after":[],"dependents":[],"layer":0,"rounds":0,"steps":[{"name":"split","state":"ended"}]},
         {"ref":"T9","title":"Export to PDF","stage":"done","after":[],"dependents":[],"layer":0,"rounds":0,"steps":[{"name":"dropped","state":"ended"}]},
         {"ref":"T15","title":"Old spike","stage":"done","after":[],"dependents":[],"layer":0,"rounds":0,"steps":[{"name":"closed","state":"ended"}]},
         {"ref":"T7","title":"Search","stage":"working","after":["T1","T6"],"dependents":[],"layer":1,"rounds":1,"steps":[]},
         {"ref":"T5","title":"Editor","stage":"ci","after":["T1"],"dependents":[],"layer":1,"rounds":0,"steps":[]},
         {"ref":"T10","title":"Import","stage":"owner_answer","after":["T6"],"dependents":[],"layer":1,"rounds":0,"steps":[]},
         {"ref":"T11","title":"Deploy","stage":"owner_gate","after":[],"dependents":[],"layer":1,"rounds":0,"steps":[]},
         {"ref":"T12","title":"Broken","stage":"blocked_or_failed","after":[],"dependents":[],"layer":1,"rounds":0,"steps":[]},
         {"ref":"T13","title":"Sync","stage":"waiting_on_dep","after":["T7"],"dependents":[],"layer":2,"rounds":0,"steps":[]},
         {"ref":"T14","title":"Filters","stage":"queued","after":["T7"],"dependents":[],"layer":2,"rounds":0,"steps":[]},
         {"ref":"T16","title":"Custom","stage":"plan_review","after":[],"dependents":[],"layer":2,"rounds":0,"steps":[]}]
        """#
        let tasks = try DaemonClient.decoder.decode([FactoryTask].self, from: Data(json.utf8))
        let graph = FactoryGraph(tasks: tasks, filter: .all)
        let expected: [(String, String, Bool, String)] = [
            ("T1", "done", false, "T1, Notes page, done"),
            ("T6", "split", true, "T6, Storage, split"),
            ("T9", "dropped", true, "T9, Export to PDF, dropped"),
            ("T15", "closed", true, "T15, Old spike, closed"),
            ("T7", "working", false, "T7, Search, working, after T1 and T6"),
            ("T5", "waiting on CI", false, "T5, Editor, waiting on CI, after T1"),
            ("T10", "waiting on you", false, "T10, Import, waiting on you, after T6"),
            ("T11", "waiting on you", false, "T11, Deploy, waiting on you"),
            ("T12", "blocked", false, "T12, Broken, blocked"),
            ("T13", "not started", true, "T13, Sync, not started, after T7"),
            ("T14", "not started", true, "T14, Filters, not started, after T7"),
            ("T16", "plan review", false, "T16, Custom, plan review"),
        ]
        for (ref, word, dashed, label) in expected {
            let box = try XCTUnwrap(graph.box(ref), ref)
            XCTAssertEqual(box.word, word, ref)
            XCTAssertEqual(box.isDashed, dashed, ref)
            XCTAssertEqual(box.accessibilityLabel, label, ref)
        }
    }

    /// The graph says and colours a task as its row does: nothing is under way in a project that stands still.
    func testWorkOfAPausedProjectIsQuiet() throws {
        let tasks = GraphFixtures.tasks([GT("T1", "working"), GT("T2", "ci"), GT("T3", "owner_gate"), GT("T4", "done", ended: "split"), GT("T5", "working")])
        func boxes(paused: Bool) -> [String] {
            let graph = FactoryGraph(tasks: tasks, filter: .all, asks: [GraphFixtures.ask(on: "T5")], paused: paused)
            return tasks.map { task in graph.box(task.ref).map { "\($0.word) \($0.tone)" } ?? "none" }
        }
        XCTAssertEqual(boxes(paused: false), ["working working", "waiting on CI working", "waiting on you needsYou", "split quiet", "working needsYou"])
        XCTAssertEqual(boxes(paused: true), ["paused quiet", "paused quiet", "waiting on you needsYou", "split quiet", "paused needsYou"])
    }
}
