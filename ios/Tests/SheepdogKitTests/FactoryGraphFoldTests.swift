import Foundation
import XCTest
@testable import SheepdogKit

/// Task graph PR 1 (dev/design/0017-task-graph.md): the filter table and the fold rules F1 to F6,
/// F8, F9 and F11, with the worked examples of section 6. Written to fail first.
final class FactoryGraphFilterTests: XCTestCase {
    private func task(_ stage: String, ended: String? = nil) -> FactoryTask {
        GraphFixtures.tasks([GT("T1", stage, ended: ended)])[0]
    }

    /// Section 2, one row per kind of task: [notDone, working, all].
    func testEachRowOfTheFilterTable() {
        let rows: [(String, [Bool])] = [
            ("owner_gate", [true, true, true]), ("owner_answer", [true, true, true]),
            ("blocked_or_failed", [true, true, true]),
            ("working", [true, true, true]), ("ci", [true, true, true]), ("a_stage_the_app_does_not_know", [true, true, true]),
            ("queued", [true, false, true]), ("waiting_on_dep", [true, false, true]),
            ("done", [false, false, true]),
        ]
        for (stage, expected) in rows {
            let got = FactoryGraphFilter.allCases.map { $0.keeps(task(stage), hasAsk: false) }
            // allCases is notDone, working, all
            XCTAssertEqual(got, expected, "stage \(stage)")
        }
    }

    func testAnyOtherDoneTaskIncludingClosedIsFoldedUnlessAll() {
        XCTAssertFalse(FactoryGraphFilter.notDone.keeps(task("done", ended: "closed"), hasAsk: false))
        XCTAssertFalse(FactoryGraphFilter.working.keeps(task("done", ended: "closed"), hasAsk: false))
        XCTAssertTrue(FactoryGraphFilter.all.keeps(task("done", ended: "closed"), hasAsk: false))
    }

    func testAnOpenAskKeepsATaskAtAnyStageInEveryFilter() {
        for stage in ["done", "queued", "waiting_on_dep", "working", "mystery"] {
            for f in FactoryGraphFilter.allCases {
                XCTAssertTrue(f.keeps(task(stage), hasAsk: true), "\(f) \(stage)")
            }
        }
    }

    func testStoredValueRoundTripsAndAnUnreadableOneIsNotDone() {
        for f in FactoryGraphFilter.allCases { XCTAssertEqual(FactoryGraphFilter(stored: f.rawValue), f) }
        XCTAssertEqual(FactoryGraphFilter(stored: nil), .notDone)
        XCTAssertEqual(FactoryGraphFilter(stored: "bogus"), .notDone)
        XCTAssertEqual(FactoryGraphFilter(stored: ""), .notDone)
        XCTAssertEqual(FactoryGraphFilter.allCases, [.notDone, .working, .all])
    }
}

final class FactoryGraphFoldTests: XCTestCase {
    // The worked examples and the F1 to F11 cases are shared with the panel in
    // Fixtures/factory-graph.json (FactoryGraphFixtureTests); what is left here is not.
    typealias Fix = GraphFixtures

    // MARK: F4 lines

    func testF4NoLineInsideABox() {
        let tasks = [GT("A", "working"), GT("Q1", "queued", after: ["A"]), GT("Q2", "queued", after: ["Q1"]),
                     GT("D1", "done"), GT("D2", "done", after: ["D1"]), GT("D3", "done", after: ["D2"])]
        let g = Fix.graph(tasks, .working)
        XCTAssertFalse(g.boxes.isEmpty)
        XCTAssertTrue(g.lines.allSatisfy { $0.from != $0.to })
        XCTAssertEqual(g.box("fold:done")?.taskRefs, ["D1", "D2", "D3"])
    }

    /// Two tasks with one ref are one box, the last task wins; no line goes from a box to itself.
    func testDuplicateTaskRefsDoNotCrash() {
        for f in FactoryGraphFilter.allCases {
            let g = Fix.graph([GT("T1", "working"), GT("T1", "working", after: ["T1"]), GT("T2", "working", after: ["T1"])], f)
            XCTAssertFalse(g.boxes.isEmpty, "\(f)")
            XCTAssertNotNil(g.box("T2"), "\(f)")
            XCTAssertEqual(g.boxes.filter { $0.taskRefs.contains("T1") }.map(\.taskRefs), [["T1"]], "\(f)")
            XCTAssertTrue(g.lines.allSatisfy { $0.from != $0.to }, "\(f)")
        }
    }

    // MARK: F8, F9, F11

    func testF9ALiveUpdateKeepsIdsAndSlidesAFinishedTaskIntoTheFold() {
        let before = Fix.graph(Fix.nine(), .notDone)
        var after = Fix.nine()
        after[4].stage = "done" // T5 finishes
        let g = Fix.graph(after, .notDone)
        XCTAssertEqual(before.ids, ["fold:done", "T5", "T6", "T7", "T8"])
        XCTAssertEqual(g.ids, ["fold:done", "T6", "T7", "T8"])
        XCTAssertEqual(g.box("fold:done")?.taskRefs, ["T1", "T2", "T3", "T4", "T5", "T9"])
        // Same input, same graph.
        XCTAssertEqual(before, Fix.graph(Fix.nine(), .notDone))
    }

    func testF9AFoldKeepsItsIdWhenAnUnrelatedTaskChanges() throws {
        let base = Fix.nine()
        let id = try XCTUnwrap(Fix.graph(base, .working).box(holding: "T7")?.id)
        let changed = base + [GT("T10", "working"), GT("T11", "done")]
        XCTAssertEqual(Fix.graph(changed, .working).box(holding: "T7")?.id, id)
    }

    // MARK: edges of the input

    func testNoTasksNoBoxes() {
        for f in FactoryGraphFilter.allCases {
            let g = FactoryGraph(tasks: [], filter: f)
            XCTAssertEqual(g.boxes, [])
            XCTAssertEqual(g.lines, [])
        }
    }

    func testOneTask() {
        let g = Fix.graph([GT("T1", "working")], .notDone)
        XCTAssertEqual(g.ids, ["T1"])
        XCTAssertNotNil(g.box("T1"))
        XCTAssertNil(g.box("T1")?.column)
        XCTAssertEqual(g.box("T1")?.isWorking, true)
        XCTAssertEqual(g.shownCount, 1)
        let done = Fix.graph([GT("T1", "done")], .notDone)
        XCTAssertEqual(done.ids, ["T1"])
    }

    func testAllDoneUnderAll() {
        let g = Fix.graph([GT("A", "done"), GT("B", "done", after: ["A"])], .all)
        XCTAssertEqual(g.ids, ["A", "B"])
        XCTAssertEqual(g.lineNames, ["A>B"])
    }

    // MARK: the real shape, 160 tasks

    func testRealShapeNotDoneWorkingAndAll() throws {
        for seed in [1, 7, 42] as [UInt64] {
            let specs = Fix.realShape(seed: seed)
            XCTAssertEqual(specs.count, 160)
            let notDone = Fix.graph(specs, .notDone)
            XCTAssertEqual(notDone.boxes.count, 8, "seed \(seed)")
            XCTAssertEqual(notDone.lines.count, 4)
            XCTAssertEqual(notDone.box("fold:done")?.taskRefs.count, 153)
            XCTAssertEqual(notDone.shownCount, 7)
            XCTAssertEqual(notDone.foldedCount, 153)
            XCTAssertEqual(notDone.accessibilityLabel, "Task graph, 7 tasks shown, 153 folded")

            let working = Fix.graph(specs, .working)
            XCTAssertEqual(working.boxes.count, 7, "seed \(seed)")
            XCTAssertEqual(working.boxes.filter { $0.kind == .notStartedFold }.map(\.taskRefs.count), [2])
            XCTAssertEqual(working.lines.count, 3)

            let all = Fix.graph(specs, .all)
            XCTAssertEqual(all.boxes.count, 160)
            XCTAssertEqual(all.lines.count, 111)
            XCTAssertEqual(all.columnCount, 11)
            XCTAssertEqual(all.foldedCount, 0)
            XCTAssertFalse(Self.hasCycle(all))
        }
    }

    func testAllDone160TasksAreOneBox() {
        let specs = (0..<160).map { GT("T\($0)", "done", after: $0 > 0 ? ["T\($0 - 1)"] : []) }
        let g = Fix.graph(specs, .notDone)
        XCTAssertEqual(g.ids, ["fold:done"])
        XCTAssertEqual(g.box("fold:done")?.taskRefs.count, 160)
        XCTAssertEqual(g.lines, [])
        XCTAssertEqual(g.message, .everyTaskDone)
    }

    // MARK: random graphs

    /// 100 random graphs (400 with PropertyRuns.full; no seed is on record as having found a bug),
    /// three filters, a held ref: no cycle, no task lost or doubled, no task that needs you hidden,
    /// every kept task is a box of its own, no empty column.
    func testRandomGraphsKeepEveryRule() throws {
        var drawnBoxes = 0
        let seeds = PropertyRuns.full ? 400 : 100
        for seed in 0..<seeds {
            let (specs, asks, heldPick) = Fix.random(seed: UInt64(seed))
            let tasks = Fix.tasks(specs)
            let pending = asks.enumerated().map { Fix.ask(on: $1, id: "fask-\($0)") }
            for f in FactoryGraphFilter.allCases {
                for held in [nil, heldPick] {
                    let g = FactoryGraph(tasks: tasks, filter: f, asks: pending, held: held)
                    let why = "seed \(seed) \(f) held \(held ?? "-")"
                    drawnBoxes += g.boxes.count
                    XCTAssertFalse(g.boxes.isEmpty, why)
                    // no task lost or doubled
                    XCTAssertEqual(g.boxes.flatMap(\.taskRefs).sorted(), tasks.map(\.ref).sorted(), why)
                    XCTAssertEqual(Set(g.boxes.map(\.id)).count, g.boxes.count, why)
                    XCTAssertEqual(g.shownCount + g.foldedCount, tasks.count, why)
                    // kept tasks are boxes of their own; the rest are in folds (or the one done task drawn instead)
                    let blockers = Set(tasks.filter { t in
                        t.stage == "done" && ["dropped", "split"].contains(t.steps.first { $0.state == "ended" }?.name ?? "")
                            && tasks.contains { $0.stage != "done" && $0.after.contains(t.ref) }
                    }.map(\.ref))
                    let kept = tasks.filter { f.keeps($0, hasAsk: asks.contains($0.ref)) || $0.ref == held || blockers.contains($0.ref) }
                    let unkeptDone = tasks.filter { t in !kept.contains { $0.ref == t.ref } && t.stage == "done" }
                    for t in tasks {
                        let isKept = kept.contains { $0.ref == t.ref }
                        let b = try XCTUnwrap(g.box(holding: t.ref), why)
                        if isKept {
                            XCTAssertEqual(b.kind, .task, "\(t.ref) \(why)")
                        } else if t.stage == "done" {
                            XCTAssertTrue(b.kind == .doneFold || (unkeptDone.count == 1 && b.kind == .task), "\(t.ref) \(why)")
                        } else {
                            XCTAssertEqual(b.kind, .notStartedFold, "\(t.ref) \(why)")
                        }
                        // nothing that needs you is hidden
                        if ["owner_gate", "owner_answer"].contains(t.stage) || asks.contains(t.ref) {
                            XCTAssertEqual(b.kind, .task, "needs you \(t.ref) \(why)")
                            XCTAssertTrue(b.needsYou, "\(t.ref) \(why)")
                        }
                    }
                    // lines
                    XCTAssertFalse(Self.hasCycle(g), why)
                    XCTAssertEqual(g.lines.count, Set(g.lines).count, why)
                    let byID = Dictionary(g.boxes.map { ($0.id, $0) }, uniquingKeysWith: { a, _ in a })
                    for l in g.lines {
                        let from = try XCTUnwrap(byID[l.from], why), to = try XCTUnwrap(byID[l.to], why)
                        XCTAssertNotEqual(l.from, l.to, why)
                        // a line stands for a real dependency
                        let real = tasks.contains { t in to.taskRefs.contains(t.ref) && t.after.contains { from.taskRefs.contains($0) } }
                        XCTAssertTrue(real, "\(l) \(why)")
                        if f != .all {
                            XCTAssertTrue(to.kind != .doneFold && !(to.kind == .task && tasks.first { $0.ref == to.id }?.stage == "done"),
                                          "F5 \(l) \(why)")
                        }
                    }
                    // columns
                    let cols = Set(g.boxes.compactMap(\.column))
                    XCTAssertEqual(cols, Set(0..<g.columnCount), "no empty column \(why)")
                    for b in g.boxes {
                        let incoming = g.lines.filter { $0.to == b.id }.compactMap { byID[$0.from]?.column }
                        if g.lines.contains(where: { $0.from == b.id || $0.to == b.id }) {
                            XCTAssertEqual(b.column, (incoming.max() ?? -1) + 1, "column of \(b.id) \(why)")
                        } else {
                            XCTAssertNil(b.column, "loose \(b.id) \(why)")
                        }
                    }
                }
            }
        }
        XCTAssertGreaterThan(drawnBoxes, 1000 * seeds / 400, "the graphs are not trivially small")
    }

    static func hasCycle(_ g: FactoryGraph) -> Bool {
        var indegree: [String: Int] = [:]
        for b in g.boxes { indegree[b.id] = 0 }
        for l in g.lines { indegree[l.to, default: 0] += 1 }
        var queue = indegree.filter { $0.value == 0 }.map(\.key)
        var removed = 0
        while let n = queue.popLast() {
            removed += 1
            for l in g.lines where l.from == n {
                indegree[l.to, default: 0] -= 1
                if indegree[l.to] == 0 { queue.append(l.to) }
            }
        }
        return removed != indegree.count
    }

    // MARK: VoiceOver (slice14-wording.md "The task graph in the app")

    func testTaskLabelNamesRealRefsBeforeAndAfter() throws {
        var tasks = [GT("T12", "done"), GT("T13", "done"), GT("T8", "working", after: ["T12", "T13"], title: "Tags"),
                     GT("T11", "queued", after: ["T8"])]
        var g = Fix.graph(tasks, .all)
        XCTAssertEqual(g.box("T8")?.accessibilityLabel, "T8, Tags, working, after T12 and T13, before T11")
        // The refs are real even when the neighbours are folded.
        g = Fix.graph(tasks, .working)
        XCTAssertEqual(g.box("T8")?.accessibilityLabel, "T8, Tags, working, after T12 and T13, before T11")
        // After three refs: "and 4 more".
        tasks = (1...7).map { GT("D\($0)", "working") } + [GT("W", "working", after: (1...7).map { "D\($0)" }, title: "Wide")]
        let label = try XCTUnwrap(Fix.graph(tasks, .all).box("W")?.accessibilityLabel)
        XCTAssertEqual(label, "W, Wide, working, after D1, D2, D3 and 4 more")
    }

    func testATaskLabelDoesNotNameATaskThatLeftTheProject() {
        let g = Fix.graph([GT("A"), GT("B", after: ["A", "GONE"], title: "Bee"), GT("C", after: ["GONE"], title: "Sea")], .all)
        XCTAssertEqual(g.box("B")?.accessibilityLabel, "B, Bee, working, after A")
        XCTAssertEqual(g.box("C")?.accessibilityLabel, "C, Sea, working")
    }

    func testFoldLabelsNameTheRefsAroundThem() throws {
        let g = Fix.graph(Fix.nine(), .notDone)
        XCTAssertEqual(g.box("fold:done")?.accessibilityLabel, "5 done tasks, folded, before T5 and T6")
    }

    func testVoiceOverOrderNeedsYouThenColumnsThenFolds() {
        let tasks = [GT("A", "done"), GT("B", "done"), GT("W1", "working", after: ["A"]), GT("W2", "working", after: ["W1"]),
                     GT("G", "owner_gate")]
        let g = Fix.graph(tasks, .notDone)
        XCTAssertEqual(g.accessibilityOrder, ["G", "W1", "W2", "fold:done"])
    }
}
