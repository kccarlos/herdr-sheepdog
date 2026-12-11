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

    func testAllDoneTasksStillGetAGraphBecauseTheFoldIsDrawn() {
        let done = GraphFixtures.tasks([GT("T1", "done"), GT("T2", "done", after: ["T1"])])
        XCTAssertEqual(FactoryGraphPlacement(tasks: done, regularWidth: false), .button)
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

    func testTheStaleLineNamesTheComputer() {
        XCTAssertEqual(content(GraphFixtures.nine(), unreachable: "Studio").notice, "Can't reach Studio. This graph may be out of date.")
    }

    func testAHeldTaskThatLeftIsForgottenSoItCannotKeepAFoldOpen() throws {
        // F9 through the window: T9 is not in the project any more, so the graph is the one without a held task.
        let gone = content(GraphFixtures.nine(), .notDone, held: "T-gone")
        XCTAssertEqual(gone.graph, GraphFixtures.graph(GraphFixtures.nine(), .notDone))
    }
}

final class FactoryGraphZoomTests: XCTestCase {
    private let phone = CGSize(width: 390, height: 700)
    private let pad = CGSize(width: 1024, height: 1000)

    func testTheLargestScaleIsTwo() { XCTAssertEqual(FactoryGraphZoom.maximum, 2) }

    func testAGraphThatFitsIsAtScaleOneNeverEnlarged() {
        XCTAssertEqual(FactoryGraphZoom.fit(content: CGSize(width: 300, height: 200), viewport: phone), 1)
        XCTAssertEqual(FactoryGraphZoom.fit(content: phone, viewport: phone), 1)
    }

    func testFitIsTheSmallerOfTheTwoAxes() {
        XCTAssertEqual(FactoryGraphZoom.fit(content: CGSize(width: 780, height: 700), viewport: phone), 0.5, accuracy: 0.0001)
        XCTAssertEqual(FactoryGraphZoom.fit(content: CGSize(width: 390, height: 1400), viewport: phone), 0.5, accuracy: 0.0001)
        XCTAssertEqual(FactoryGraphZoom.fit(content: CGSize(width: 780, height: 2800), viewport: phone), 0.25, accuracy: 0.0001)
    }

    func testFitShowsEverythingOnBothDevicesForTheRealShape() throws {
        for (seed, viewport) in [(UInt64(1), phone), (2, pad), (3, CGSize(width: 390, height: 420))] {
            let graph = GraphFixtures.graph(GraphFixtures.realShape(seed: seed), .all)
            let layout = FactoryGraphLayout(graph: graph, metrics: .init(availableWidth: viewport.width))
            let fit = FactoryGraphZoom.fit(content: layout.contentSize, viewport: viewport)
            XCTAssertGreaterThan(fit, 0, "seed \(seed)")
            XCTAssertLessThan(fit, 1, "160 tasks do not fit at full size")
            XCTAssertLessThanOrEqual(layout.contentSize.width * fit, viewport.width + 0.01)
            XCTAssertLessThanOrEqual(layout.contentSize.height * fit, viewport.height + 0.01)
            let one = layout.contentSize.width * fit >= viewport.width - 0.01 || layout.contentSize.height * fit >= viewport.height - 0.01
            XCTAssertTrue(one, "fit is the largest scale that shows everything")
        }
    }

    func testAnEmptyContentOrViewportFitsAtOne() {
        XCTAssertEqual(FactoryGraphZoom.fit(content: .zero, viewport: phone), 1)
        XCTAssertEqual(FactoryGraphZoom.fit(content: phone, viewport: .zero), 1)
    }

    func testAPinchStaysBetweenFitAndTwo() {
        let content = CGSize(width: 1560, height: 1400) // fit = 0.25 on the phone
        XCTAssertEqual(FactoryGraphZoom.clamp(0.1, content: content, viewport: phone), 0.25, accuracy: 0.0001)
        XCTAssertEqual(FactoryGraphZoom.clamp(0.6, content: content, viewport: phone), 0.6, accuracy: 0.0001)
        XCTAssertEqual(FactoryGraphZoom.clamp(1, content: content, viewport: phone), 1)
        XCTAssertEqual(FactoryGraphZoom.clamp(5, content: content, viewport: phone), 2)
        let small = CGSize(width: 300, height: 200) // fits: the lowest scale is 1, so no pinch makes it smaller
        XCTAssertEqual(FactoryGraphZoom.clamp(0.3, content: small, viewport: phone), 1)
    }

    func testFitCentresTheScaledContentOnTheAxisItDoesNotFill() {
        // 780 x 700 at 0.5 is 390 x 350 in a 390 x 700 viewport: full width, centred in height.
        let offset = FactoryGraphZoom.fitOffset(content: CGSize(width: 780, height: 700), viewport: phone)
        XCTAssertEqual(offset.x, 0, accuracy: 0.01)
        XCTAssertEqual(offset.y, (350 - 700) / 2, accuracy: 0.01)
        // A graph that fits at full size is centred on both axes, as the opening view centres it.
        let both = FactoryGraphZoom.fitOffset(content: CGSize(width: 300, height: 200), viewport: phone)
        XCTAssertEqual(both.x, (300 - 390) / 2, accuracy: 0.01)
        XCTAssertEqual(both.y, (200 - 700) / 2, accuracy: 0.01)
    }
}

/// Large All: the window never draws the whole graph at once. The PR 2 view already draws a view per
/// line because one drawing as large as a long graph stays blank; at scale 2 and more boxes that
/// is worse, so the window draws what meets the visible rectangle and nothing else.
final class FactoryGraphVisibleTests: XCTestCase {
    private func layout(seed: UInt64) -> (FactoryGraph, FactoryGraphLayout) {
        let graph = GraphFixtures.graph(GraphFixtures.realShape(seed: seed), .all)
        return (graph, FactoryGraphLayout(graph: graph, metrics: .init(availableWidth: 390)))
    }

    private func meets(_ route: FactoryGraphLayout.Route, _ rect: CGRect) -> Bool {
        zip(route.points, route.points.dropFirst()).contains { segment($0, $1, crosses: rect) }
    }

    func testEveryBoxAndLineThatMeetsTheRectangleIsDrawnWhereverYouScroll() {
        let viewport = CGSize(width: 390, height: 700)
        var missing: [String] = []
        for seed in [UInt64(1), 7, 21] {
            let (_, l) = layout(seed: seed)
            for y in stride(from: CGFloat(0), through: l.contentSize.height, by: 233) {
                for x in stride(from: CGFloat(0), through: l.contentSize.width, by: 211) {
                    let rect = CGRect(origin: CGPoint(x: x, y: y), size: viewport)
                    let seen = l.visible(in: rect)
                    for (id, frame) in l.frames where frame.intersects(rect) {
                        if !seen.boxes.contains(id) { missing.append("seed \(seed) at \(x),\(y): box \(id) (blank)") }
                    }
                    for route in l.lines where meets(route, rect) {
                        if !seen.lines.contains(route) { missing.append("seed \(seed) at \(x),\(y): line \(route.from) to \(route.to)") }
                    }
                }
            }
        }
        XCTAssertEqual(missing, [], "drawn things missing in some scroll positions")
    }

    func testALongLineWithBothEndsOffScreenIsStillDrawn() throws {
        let (_, l) = layout(seed: 7)
        // A rectangle in the middle of a line, away from both of its boxes.
        let candidates = l.lines.filter { $0.points.count >= 6 }
        let route = try XCTUnwrap(candidates.first, "the real shape has lines across several columns")
        let mid = route.points[route.points.count / 2]
        let rect = CGRect(x: mid.x - 20, y: mid.y - 20, width: 40, height: 40)
        XCTAssertFalse(try XCTUnwrap(l.frames[route.from]).intersects(rect))
        XCTAssertFalse(try XCTUnwrap(l.frames[route.to]).intersects(rect))
        XCTAssertTrue(l.visible(in: rect).lines.contains(route))
    }

    func testOnlyWhatIsOnScreenIsDrawnSoTheDrawingStaysSmall() {
        let (graph, l) = layout(seed: 7)
        XCTAssertGreaterThan(graph.boxes.count, 150)
        let rect = CGRect(x: 0, y: l.contentSize.height / 2, width: 390 + 2 * 132, height: 700 + 2 * 78) // a margin of one box
        let seen = l.visible(in: rect)
        XCTAssertFalse(seen.boxes.isEmpty)
        XCTAssertLessThan(seen.boxes.count, 40, "a phone screen of a 160-task All draws a few boxes, not \(graph.boxes.count)")
        XCTAssertLessThan(seen.lines.count, l.lines.count / 3)
    }

    func testARectangleOutsideTheGraphDrawsNothing() {
        let (_, l) = layout(seed: 7)
        let outside = CGRect(x: l.contentSize.width + 500, y: l.contentSize.height + 500, width: 390, height: 700)
        XCTAssertEqual(l.visible(in: outside), FactoryGraphLayout.Visible(boxes: [], lines: []))
    }

    func testTheWholeGraphAsTheRectangleDrawsEverything() {
        let (graph, l) = layout(seed: 3)
        let seen = l.visible(in: CGRect(x: -10, y: -10, width: l.contentSize.width + 20, height: l.contentSize.height + 20))
        XCTAssertEqual(seen.boxes, graph.ids)
        XCTAssertEqual(seen.lines, l.lines)
    }
}
