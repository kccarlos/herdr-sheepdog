import Foundation
import XCTest
@testable import SheepdogKit

/// Task graph PR 1 (docs/dev/design/task-graph.md): the filter table and the fold rules F1 to F6,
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
    typealias Fix = GraphFixtures

    // MARK: worked examples (design section 6)

    func testNineTasksNotDone() throws {
        let g = Fix.graph(Fix.nine(), .notDone)
        XCTAssertEqual(g.ids, ["fold:done", "T5", "T6", "T7", "T8"])
        let fold = try XCTUnwrap(g.box("fold:done"))
        XCTAssertEqual(fold.kind, .doneFold)
        XCTAssertEqual(fold.taskRefs, ["T1", "T2", "T3", "T4", "T9"])
        XCTAssertEqual(g.lineNames, ["fold:done>T5", "fold:done>T6", "T5>T7", "T6>T8"])
        XCTAssertEqual(g.box("T6")?.needsYou, true)
        XCTAssertEqual(g.box("T5")?.needsYou, false)
        XCTAssertNil(g.message)
        XCTAssertEqual(g.shownCount, 4)
        XCTAssertEqual(g.foldedCount, 5)
        XCTAssertEqual(g.accessibilityLabel, "Task graph, 4 tasks shown, 5 folded")
    }

    func testNineTasksWorkingFoldsTheTwoQueuedOnesApart() throws {
        let g = Fix.graph(Fix.nine(), .working)
        let f7 = try XCTUnwrap(g.box(holding: "T7"))
        let f8 = try XCTUnwrap(g.box(holding: "T8"))
        XCTAssertEqual(f7.kind, .notStartedFold)
        XCTAssertEqual(f8.kind, .notStartedFold)
        XCTAssertEqual(f7.taskRefs, ["T7"])
        XCTAssertEqual(f8.taskRefs, ["T8"])
        XCTAssertNotEqual(f7.id, f8.id)
        XCTAssertEqual(g.ids, ["fold:done", "T5", "T6", f7.id, f8.id])
        XCTAssertEqual(g.lineNames, ["fold:done>T5", "fold:done>T6", "T5>\(f7.id)", "T6>\(f8.id)"])
    }

    func testADroppedTaskThatSomethingStillWaitsForIsKeptInEveryFilter() throws {
        for f in FactoryGraphFilter.allCases {
            let g = Fix.graph(Fix.nine(t7AlsoAfterT9: true), f)
            let t9 = try XCTUnwrap(g.box("T9"), "\(f)")
            XCTAssertEqual(t9.kind, .task)
            XCTAssertEqual(t9.word, "dropped")
            XCTAssertTrue(t9.isDashed)
            XCTAssertTrue(g.lineNames.contains(f == .working ? "T9>\(g.box(holding: "T7")?.id ?? "?")" : "T9>T7"), "\(f)")
        }
        let g = Fix.graph(Fix.nine(t7AlsoAfterT9: true), .notDone)
        XCTAssertEqual(g.box("fold:done")?.taskRefs, ["T1", "T2", "T3", "T4"])
    }

    func testASplitTaskIsKeptLikeADroppedOneAndAClosedOneIsNot() throws {
        let tasks = [GT("A", "done", ended: "split"), GT("B", "done", ended: "closed"), GT("C", "done"),
                     GT("W", "working", after: ["A", "B", "C"])]
        let g = Fix.graph(tasks, .notDone)
        XCTAssertEqual(g.box("A")?.kind, .task)
        XCTAssertEqual(g.box("fold:done")?.taskRefs, ["B", "C"])
        XCTAssertEqual(g.lineNames, ["A>W", "fold:done>W"])
    }

    func testADroppedTaskNothingUnfinishedWaitsForIsJustDone() {
        let g = Fix.graph([GT("A", "done", ended: "dropped"), GT("B", "done"), GT("W", "working"),
                           GT("X", "done", after: ["A"])], .notDone)
        XCTAssertEqual(g.ids, ["fold:done", "W"])
        XCTAssertEqual(g.box("fold:done")?.taskRefs, ["A", "B", "X"])
    }

    func testDiamondWithAHiddenMiddle() throws {
        let g = Fix.graph(Fix.diamond(c: "queued"), .working)
        let fold = try XCTUnwrap(g.box(holding: "B"))
        XCTAssertEqual(fold.kind, .notStartedFold)
        XCTAssertEqual(fold.taskRefs, ["B", "C"])
        XCTAssertEqual(g.ids, ["A", "D", fold.id])
        XCTAssertEqual(g.lineNames, ["A>\(fold.id)", "\(fold.id)>D"])
        XCTAssertEqual(fold.accessibilityLabel, "2 not started tasks, folded, after A, before D")
    }

    func testDiamondWithCInCIKeepsBothWays() throws {
        let g = Fix.graph(Fix.diamond(c: "ci"), .working)
        let fold = try XCTUnwrap(g.box(holding: "B"))
        XCTAssertEqual(fold.taskRefs, ["B"])
        XCTAssertEqual(g.ids, ["A", "C", "D", fold.id])
        XCTAssertEqual(g.lineNames, ["A>\(fold.id)", "A>C", "\(fold.id)>D", "C>D"])
    }

    func testAllShowsEveryTaskAndEveryLine() {
        let g = Fix.graph(Fix.diamond(c: "queued"), .all)
        XCTAssertEqual(g.ids, ["A", "B", "C", "D"])
        XCTAssertEqual(g.lineNames, ["A>B", "A>C", "B>D", "C>D"])
        XCTAssertEqual(g.foldedCount, 0)
        XCTAssertEqual(g.accessibilityLabel, "Task graph, 4 tasks shown")
    }

    // MARK: F1, F3 the done fold

    func testF1ManyDoneTasksAreOneFoldWithAFixedId() throws {
        let tasks = [GT("D1", "done"), GT("D2", "done"), GT("D3", "done"), GT("W", "working", after: ["D1", "D3"])]
        let g = Fix.graph(tasks, .notDone)
        XCTAssertEqual(g.ids, ["fold:done", "W"])
        XCTAssertEqual(g.box("fold:done")?.taskRefs, ["D1", "D2", "D3"])
        XCTAssertEqual(g.lineNames, ["fold:done>W"])
        // F3: the same id with another set of done tasks.
        let g2 = Fix.graph(tasks + [GT("D4", "done")], .notDone)
        XCTAssertEqual(g2.box("fold:done")?.taskRefs.count, 4)
        let g3 = Fix.graph([GT("D1", "done"), GT("D2", "done"), GT("W", "working")], .working)
        XCTAssertNotNil(g3.box("fold:done"))
    }

    func testF1ExactlyOneDoneTaskIsDrawnAsItself() throws {
        let g = Fix.graph([GT("D1", "done"), GT("W", "working", after: ["D1"])], .notDone)
        XCTAssertEqual(g.ids, ["D1", "W"])
        XCTAssertEqual(g.box("D1")?.kind, .task)
        XCTAssertEqual(g.lineNames, ["D1>W"])
        XCTAssertEqual(g.shownCount, 2)
    }

    func testF1NoDoneTaskMeansNoDoneFold() {
        let g = Fix.graph([GT("A", "working"), GT("B", "queued", after: ["A"])], .notDone)
        XCTAssertEqual(g.ids, ["A", "B"])
        XCTAssertNil(g.box("fold:done"))
    }

    func testAnAskOnADoneTaskKeepsItShown() {
        let tasks = [GT("D1", "done"), GT("D2", "done"), GT("D3", "done"), GT("W", "working")]
        let g = Fix.graph(tasks, .notDone, asks: ["D2"])
        XCTAssertEqual(g.box("D2")?.kind, .task)
        XCTAssertEqual(g.box("D2")?.needsYou, true)
        XCTAssertEqual(g.box("fold:done")?.taskRefs, ["D1", "D3"])
    }

    // MARK: F2 chains

    func testF2AChainOfUnfinishedTasksIsOneFoldWithOneLineEachSide() throws {
        let tasks = [GT("A", "working"), GT("Q1", "queued", after: ["A"]), GT("Q2", "waiting_on_dep", after: ["Q1"]),
                     GT("D", "blocked_or_failed", after: ["Q2"])]
        let g = Fix.graph(tasks, .working)
        let fold = try XCTUnwrap(g.box(holding: "Q1"))
        XCTAssertEqual(fold.taskRefs, ["Q1", "Q2"])
        XCTAssertEqual(g.lineNames, ["A>\(fold.id)", "\(fold.id)>D"])
    }

    func testF2TasksBetweenDifferentKeptTasksStayApart() throws {
        let tasks = [GT("A", "working"), GT("B", "working"), GT("Q1", "queued", after: ["A"]), GT("Q2", "queued", after: ["B"])]
        let g = Fix.graph(tasks, .working)
        XCTAssertNotEqual(g.box(holding: "Q1")?.id, g.box(holding: "Q2")?.id)
        XCTAssertEqual(g.boxes.count, 4)
    }

    func testF2F3AFoldIsNamedByTheKeptTasksOnBothSides() {
        let tasks = [GT("A", "working"), GT("Q1", "queued", after: ["A"]), GT("Q2", "queued", after: ["A"]),
                     GT("D1", "blocked_or_failed", after: ["Q1"]), GT("D2", "blocked_or_failed", after: ["Q2"])]
        XCTAssertEqual(Fix.graph(tasks, .working).ids, ["A", "D1", "D2", "fold:A|D1", "fold:A|D2"])
    }

    func testF3TheRefsInAFoldIdAreSorted() {
        let kept = (1...8).reversed().map { "K\($0)" }
        let g = Fix.graph(kept.map { GT($0, "working") } + [GT("Q", "queued", after: kept)], .working)
        XCTAssertEqual(g.box(holding: "Q")?.id, "fold:K1,K2,K3,K4,K5,K6,K7,K8|")
    }

    // MARK: F4 lines

    func testF4AMissingRefDrawsNothingAndATaskIsNotLost() {
        let g = Fix.graph([GT("T1", "working"), GT("T2", "working", after: ["GONE", "T1"])], .all)
        XCTAssertEqual(g.ids, ["T1", "T2"])
        XCTAssertEqual(g.lineNames, ["T1>T2"])
        XCTAssertEqual(g.shownCount, 2)
    }

    func testF4ARepeatedDependencyIsOneLine() {
        let g = Fix.graph([GT("T1", "working"), GT("T2", "working", after: ["T1", "T1"])], .all)
        XCTAssertEqual(g.lines.count, 1)
        XCTAssertEqual(g.lineNames, ["T1>T2"])
    }

    func testF4OneLineBetweenTwoBoxesHoweverManyTasksTheyHold() {
        let tasks = [GT("D1", "done"), GT("D2", "done"), GT("D3", "done"), GT("W1", "working", after: ["D1", "D2"]),
                     GT("W2", "working", after: ["D3"])]
        let g = Fix.graph(tasks, .notDone)
        XCTAssertEqual(g.lineNames, ["fold:done>W1", "fold:done>W2"])
        XCTAssertEqual(g.lines.count, 2)
    }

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

    func testTheLastOfTwoTasksWithOneRefWins() {
        let g = Fix.graph([GT("T1", "working", title: "First"), GT("T1", "ci", title: "Last"), GT("T2", "working", after: ["T1"])], .notDone)
        XCTAssertEqual(g.boxes.map(\.id), ["T1", "T2"])
        XCTAssertEqual(g.box("T1")?.word, "waiting on CI")
        XCTAssertEqual(g.box("T1")?.accessibilityLabel, "T1, Last, waiting on CI, before T2")
        XCTAssertEqual(g.shownCount, 2)
    }

    // MARK: F5, F6

    func testF5NothingEntersTheDoneFoldOrADoneTaskWhileFolding() throws {
        let tasks = [GT("D1", "done"), GT("D2", "done", after: ["D1"]), GT("W", "working", after: ["D2"]),
                     GT("X", "done", after: ["D1"], ended: "dropped"), GT("Y", "queued", after: ["X"])]
        for f in [FactoryGraphFilter.notDone, .working] {
            let g = Fix.graph(tasks, f)
            let y = try XCTUnwrap(g.box(holding: "Y"))
            XCTAssertTrue(g.lineNames.contains("X>\(y.id)"), "\(f)")
            XCTAssertNotNil(g.box("fold:done"))
            XCTAssertFalse(g.lines.contains { $0.to == "fold:done" || $0.to == "X" }, "\(f)")
        }
        // In All the same dependencies are drawn.
        XCTAssertEqual(Fix.graph(tasks, .all).lineNames, ["D1>D2", "D2>W", "D1>X", "X>Y"])
    }

    func testF5HoldsWhenNothingIsFolded() {
        let tasks = [GT("A", "working"), GT("B", "done", after: ["A"])]
        let g = Fix.graph(tasks, .notDone, asks: ["B"])
        XCTAssertEqual(g.ids, ["A", "B"])
        XCTAssertEqual(g.lines, [])
        XCTAssertEqual(Fix.graph(tasks, .all, asks: ["B"]).lineNames, ["A>B"])
    }

    func testF6ALineToAFoldIsLeftOutWhenOtherLinesJoinTheTwoBoxesTheLongWay() {
        let tasks = [GT("D1", "done"), GT("D2", "done"), GT("W1", "working", after: ["D1"]),
                     GT("W2", "working", after: ["D1", "W1"])]
        let g = Fix.graph(tasks, .notDone)
        XCTAssertEqual(g.lineNames, ["fold:done>W1", "W1>W2"])
    }

    func testF6ALineBetweenTwoTasksIsNeverLeftOut() {
        let tasks = [GT("A", "working"), GT("B", "working", after: ["A"]), GT("C", "working", after: ["A", "B"])]
        XCTAssertEqual(Fix.graph(tasks, .notDone).lineNames, ["A>B", "B>C", "A>C"])
    }

    // MARK: F8, F9, F11

    func testF8AHeldTaskIsKeptUntilTheHoldEnds() {
        let tasks = [GT("A", "working"), GT("Q", "queued", after: ["A"]), GT("D1", "done"), GT("D2", "done")]
        let held = Fix.graph(tasks, .working, held: "Q")
        XCTAssertEqual(held.box("Q")?.kind, .task)
        XCTAssertEqual(Fix.graph(tasks, .working).box(holding: "Q")?.kind, .notStartedFold)
        // A held task that has finished stays until the hold ends.
        let finished = [GT("A", "working"), GT("Q", "done", after: ["A"]), GT("D1", "done"), GT("D2", "done")]
        XCTAssertEqual(Fix.graph(finished, .notDone, held: "Q").box("Q")?.kind, .task)
        XCTAssertEqual(Fix.graph(finished, .notDone).box("fold:done")?.taskRefs, ["Q", "D1", "D2"])
        XCTAssertEqual(Fix.graph(finished, .notDone, held: "Q").box("fold:done")?.taskRefs, ["D1", "D2"])
    }

    /// The one done task is drawn anyway (F1), so highlighting it may not move anything.
    func testF8HoldingTheOneDoneTaskChangesNothing() {
        let tasks = [GT("T1", "done"), GT("T2", "queued", after: ["T1"]), GT("T3", "queued", after: ["T1"])]
        let g = Fix.graph(tasks, .working)
        XCTAssertEqual(g.box("T1")?.kind, .task)
        XCTAssertEqual(g.message, .nothingWorking)
        XCTAssertEqual(Fix.graph(tasks, .working, held: "T1"), g)
    }

    func testF9AHeldTaskThatLeftTheProjectIsForgotten() {
        let tasks = [GT("A", "working"), GT("B", "working", after: ["A"])]
        let g = Fix.graph(tasks, .notDone, held: "GONE")
        XCTAssertEqual(g.ids, ["A", "B"])
        XCTAssertEqual(g, Fix.graph(tasks, .notDone))
    }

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

    func testF11EveryTaskDoneKeepsTheFoldAndSaysSo() {
        let g = Fix.graph([GT("A", "done"), GT("B", "done", after: ["A"]), GT("C", "done")], .notDone)
        XCTAssertEqual(g.ids, ["fold:done"])
        XCTAssertEqual(g.message, .everyTaskDone)
        XCTAssertEqual(g.box("fold:done")?.taskRefs, ["A", "B", "C"])
        XCTAssertEqual(g.columnCount, 0)
    }

    func testF11NothingWorkingKeepsTheFoldsAndSaysSo() {
        let g = Fix.graph([GT("A", "done"), GT("B", "done"), GT("Q1", "queued"), GT("Q2", "waiting_on_dep", after: ["Q1"])], .working)
        XCTAssertNotNil(g.box("fold:done"))
        XCTAssertNotNil(g.box(holding: "Q1"))
        XCTAssertEqual(g.message, .nothingWorking)
        let busy = Fix.graph([GT("A", "done"), GT("B", "done"), GT("W", "working")], .working)
        XCTAssertNil(busy.message)
        XCTAssertNotNil(busy.box("W"))
    }

    /// F1 draws a lone done task as itself, but the filter does not keep it: F11 still speaks.
    func testF11TheMessageStaysAboveALoneDoneTask() {
        let done = Fix.graph([GT("A", "done")], .notDone)
        XCTAssertEqual(done.ids, ["A"])
        XCTAssertEqual(done.message, .everyTaskDone)
        let parked = Fix.graph([GT("A", "done"), GT("Q", "queued", after: ["A"])], .working)
        XCTAssertEqual(parked.box("A")?.kind, .task)
        XCTAssertEqual(parked.message, .nothingWorking)
    }

    func testF11AllShowsNoMessage() {
        XCTAssertNil(Fix.graph([GT("A", "done"), GT("B", "done")], .all).message)
        XCTAssertEqual(Fix.graph([GT("A", "done"), GT("B", "done")], .all).ids, ["A", "B"])
    }

    func testTheFlagsOfEachStage() {
        func stages(_ flag: (FactoryGraph.Box) -> Bool) -> Set<String> {
            let all = ["owner_gate", "owner_answer", "blocked_or_failed", "working", "ci", "queued", "waiting_on_dep", "done", "mystery"]
            return Set(Fix.graph(all.map { GT($0, $0) }, .all).boxes.filter(flag).map(\.id))
        }
        XCTAssertEqual(stages(\.needsYou), ["owner_gate", "owner_answer"], "needsYou")
        XCTAssertEqual(stages(\.isWorking), ["working", "ci"], "isWorking")
        XCTAssertEqual(stages(\.isDashed), ["queued", "waiting_on_dep"], "isDashed")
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

    func testAnUnknownStageIsShownInNotDoneAndWorking() {
        for f in [FactoryGraphFilter.notDone, .working, .all] {
            let g = Fix.graph([GT("T1", "mystery"), GT("T2", "done")], f)
            XCTAssertEqual(g.box("T1")?.kind, .task, "\(f)")
            XCTAssertEqual(g.box("T1")?.word, "mystery", "\(f)")
        }
    }

    func testAllDoneUnderAll() {
        let g = Fix.graph([GT("A", "done"), GT("B", "done", after: ["A"])], .all)
        XCTAssertEqual(g.ids, ["A", "B"])
        XCTAssertEqual(g.lineNames, ["A>B"])
    }

    /// The daemon refuses a cycle in a plan, but a bad input must not hang or lose a task.
    func testACycleInTheInputDoesNotHangOrLoseATask() {
        let tasks = [GT("A", "working", after: ["B"], layer: 0), GT("B", "working", after: ["A"], layer: 0), GT("C", "working", after: ["A"], layer: 1)]
        for f in FactoryGraphFilter.allCases {
            let g = Fix.graph(tasks, f)
            XCTAssertEqual(g.boxes.flatMap(\.taskRefs).sorted(), ["A", "B", "C"], "\(f)")
            XCTAssertFalse(Self.hasCycle(g), "\(f)")
        }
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

    /// 400 random graphs, three filters, a held ref: no cycle, no task lost or doubled, no task that
    /// needs you hidden, every kept task is a box of its own, no empty column.
    func testRandomGraphsKeepEveryRule() throws {
        var drawnBoxes = 0
        for seed in 0..<400 {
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
        XCTAssertGreaterThan(drawnBoxes, 1000)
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
