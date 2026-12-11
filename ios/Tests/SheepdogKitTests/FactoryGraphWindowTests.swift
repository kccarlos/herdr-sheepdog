import CoreGraphics
import Foundation
import XCTest
@testable import SheepdogKit

/// Task graph PR 3 (docs/dev/design/task-graph.md section 5, "The full-screen window"): the pure
/// rules behind the window. Written to fail first. The rules that already exist and stay green
/// (`openingOffset`, `anchorShift` with nil when no box is left, `FactoryGraphSelection.refresh`,
/// `FactoryGraph.message`) are not tested again here.
final class FactoryGraphPlacementTests: XCTestCase {
    private func tasks(_ n: Int) -> [FactoryTask] { GraphFixtures.tasks((0..<n).map { GT("T\($0)") }) }

    func testRegularWidthWithTwoTasksDrawsTheCardAndNoButton() {
        XCTAssertEqual(FactoryGraphPlacement(tasks: tasks(2), regularWidth: true), .card)
        XCTAssertEqual(FactoryGraphPlacement(tasks: tasks(14), regularWidth: true), .card)
    }

    func testCompactWidthWithTwoTasksShowsTheGraphButtonAndNoCard() {
        XCTAssertEqual(FactoryGraphPlacement(tasks: tasks(2), regularWidth: false), .button)
        XCTAssertEqual(FactoryGraphPlacement(tasks: tasks(160), regularWidth: false), .button)
    }

    func testFewerThanTwoTasksHaveNeitherCardNorButton() {
        for regular in [true, false] {
            XCTAssertEqual(FactoryGraphPlacement(tasks: [], regularWidth: regular), .none)
            XCTAssertEqual(FactoryGraphPlacement(tasks: tasks(1), regularWidth: regular), .none)
        }
    }

    func testTwoTasksWithOneRefAreOneTaskSoThereIsNothingToDraw() {
        // The graph draws one box for a repeated ref (the last task's), so two of them are not a graph.
        let twins = GraphFixtures.tasks([GT("T1", "working"), GT("T1", "done")])
        XCTAssertEqual(FactoryGraphPlacement(tasks: twins, regularWidth: true), .none)
        XCTAssertEqual(FactoryGraphPlacement(tasks: twins, regularWidth: false), .none)
    }
}

final class FactoryGraphWindowContentTests: XCTestCase {
    private let nothingToDraw = "Nothing to draw yet. The graph needs two tasks."
    private let stale = "Can't reach Work Mac. This graph may be out of date."

    private func content(_ specs: [GT], _ filter: FactoryGraphFilter = .notDone, asks: [String] = [], held: String? = nil,
                         unreachable: String? = nil) -> FactoryGraphWindowContent {
        FactoryGraphWindowContent(
            tasks: GraphFixtures.tasks(specs), filter: filter,
            asks: asks.enumerated().map { GraphFixtures.ask(on: $1, id: "fask-\($0)") }, held: held, unreachableComputer: unreachable
        )
    }

    func testTheWindowShowsTheSameGraphAsTheCardForTheSameFilter() throws {
        for filter in FactoryGraphFilter.allCases {
            let shown = content(GraphFixtures.nine(), filter, asks: ["T8"], held: "T5")
            XCTAssertEqual(shown.graph, GraphFixtures.graph(GraphFixtures.nine(), filter, asks: ["T8"], held: "T5"), "\(filter)")
            XCTAssertNil(shown.notice, "\(filter): a graph with something to show has no line of words")
        }
    }

    func testOneTaskLeftIsNothingToDrawAndNoBoxesAreDrawn() {
        let one = content([GT("T1")], .all)
        XCTAssertNil(one.graph)
        XCTAssertEqual(one.notice, nothingToDraw)
        let none = content([], .notDone)
        XCTAssertNil(none.graph)
        XCTAssertEqual(none.notice, nothingToDraw)
    }

    func testEveryTaskDoneKeepsTheFoldAndSaysSo() throws {
        let done = content([GT("T1", "done"), GT("T2", "done", after: ["T1"]), GT("T3", "done", after: ["T2"])])
        let graph = try XCTUnwrap(done.graph)
        XCTAssertEqual(graph.ids, ["fold:done"])
        XCTAssertEqual(done.notice, "Every task is done.")
    }

    func testWorkingWithNothingWorkingKeepsTheFoldsAndSaysSo() throws {
        let queued = content([GT("T1", "done"), GT("T2", "queued", after: ["T1"]), GT("T3", "queued", after: ["T2"])], .working)
        XCTAssertNotNil(queued.graph)
        XCTAssertEqual(queued.notice, "Nothing is being worked on.")
    }

    func testAllNeverSaysNothingIsDone() {
        let all = content([GT("T1", "done"), GT("T2", "done", after: ["T1"])], .all)
        XCTAssertNil(all.notice)
        XCTAssertEqual(all.graph?.ids, ["T1", "T2"])
    }

    func testAComputerThatDoesNotAnswerPutsItsLineFirstAndKeepsTheGraph() throws {
        let reachable = content(GraphFixtures.nine())
        let down = content(GraphFixtures.nine(), unreachable: "Work Mac")
        XCTAssertEqual(down.graph, reachable.graph, "the graph stays, as the last answer drew it")
        XCTAssertEqual(down.notice, stale)
    }

    func testTheStaleLineComesBeforeTheOtherLines() {
        let allDone = content([GT("T1", "done"), GT("T2", "done", after: ["T1"])], .notDone, unreachable: "Work Mac")
        XCTAssertEqual(allDone.notice, "\(stale) Every task is done.")
        let few = content([GT("T1")], .notDone, unreachable: "Work Mac")
        XCTAssertEqual(few.notice, "\(stale) \(nothingToDraw)")
    }
}

final class FactoryGraphZoomTests: XCTestCase {
    private let phone = CGSize(width: 390, height: 700)

    func testAGraphThatFitsIsAtScaleOneNeverEnlarged() {
        XCTAssertEqual(FactoryGraphZoom.fit(content: CGSize(width: 300, height: 200), viewport: phone), 1)
        XCTAssertEqual(FactoryGraphZoom.fit(content: phone, viewport: phone), 1)
    }

    func testFitIsTheSmallerOfTheTwoAxes() {
        XCTAssertEqual(FactoryGraphZoom.fit(content: CGSize(width: 780, height: 700), viewport: phone), 0.5, accuracy: 0.0001)
        XCTAssertEqual(FactoryGraphZoom.fit(content: CGSize(width: 390, height: 1400), viewport: phone), 0.5, accuracy: 0.0001)
        XCTAssertEqual(FactoryGraphZoom.fit(content: CGSize(width: 780, height: 2800), viewport: phone), 0.25, accuracy: 0.0001)
    }

    func testAnEmptyContentOrViewportFitsAtOne() {
        XCTAssertEqual(FactoryGraphZoom.fit(content: .zero, viewport: phone), 1)
        XCTAssertEqual(FactoryGraphZoom.fit(content: phone, viewport: .zero), 1)
    }
}
