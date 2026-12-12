import CoreGraphics
import Foundation
import XCTest
@testable import SheepdogKit

/// Task graph PR 1 (docs/dev/design/task-graph.md sections 3 and 4): columns, order, boxes with no
/// line, line routes, the opening view and the anchor. Metrics: 132 x 78 boxes, 44 and 14 gaps.
final class FactoryGraphLayoutTests: XCTestCase {
    typealias Fix = GraphFixtures
    let step: CGFloat = 132 + 44 // one column
    let rowStep: CGFloat = 78 + 14 // one row

    private func layout(_ specs: [GT], _ f: FactoryGraphFilter = .all, width: CGFloat = 1000, asks: [String] = [],
                        held: String? = nil) -> (FactoryGraph, FactoryGraphLayout) {
        let g = Fix.graph(specs, f, asks: asks, held: held)
        return (g, FactoryGraphLayout(graph: g, metrics: .init(availableWidth: width)))
    }

    private func frame(_ l: FactoryGraphLayout, _ id: String) throws -> CGRect {
        try XCTUnwrap(l.frames[id], "no frame for \(id)")
    }

    // MARK: columns, rows, order

    func testAFanOfTwoSitsInOneColumnAndTheParentStaysBetweenThem() throws {
        let (_, l) = layout([GT("A"), GT("B", after: ["A"]), GT("C", after: ["A"])])
        let a = try frame(l, "A"), b = try frame(l, "B"), c = try frame(l, "C")
        XCTAssertLessThan(b.minY, c.minY) // input order breaks the tie
        XCTAssertGreaterThanOrEqual(a.minY, b.minY) // the parent moves down towards its children, never past them
        XCTAssertLessThanOrEqual(a.minY, c.minY)
        XCTAssertEqual(b.minX, step)
        XCTAssertEqual(c.minX, step)
    }

    func testBoxesFollowTheAveragePlaceOfWhatTheyWaitFor() throws {
        // X waits for R2 only, Y for R1 only: whatever the order, children follow their parents,
        // so the two lines do not cross.
        let (_, l) = layout([GT("R1"), GT("R2"), GT("X", after: ["R2"]), GT("Y", after: ["R1"])])
        let r1 = try frame(l, "R1").minY, r2 = try frame(l, "R2").minY
        let x = try frame(l, "X").minY, y = try frame(l, "Y").minY
        XCTAssertNotEqual(r1, r2)
        XCTAssertNotEqual(x, y)
        XCTAssertEqual(r1 < r2, y < x)
    }

    private func rows(_ specs: [GT]) throws -> [CGFloat] {
        let l = layout(specs).1
        return try specs.map { try frame(l, $0.ref).minY / rowStep }
    }

    func testRowsSitOnTheGrid() throws {
        let (g, l) = layout(Fix.diamond(c: "queued"))
        XCTAssertEqual(l.frames.count, 4)
        for b in g.boxes {
            let f = try frame(l, b.id)
            XCTAssertEqual(f.minY.truncatingRemainder(dividingBy: rowStep), 0, b.id)
            XCTAssertEqual(f.minX.truncatingRemainder(dividingBy: step), 0, b.id)
        }
    }

    // MARK: no box on another

    func testNoTwoBoxesOverlapInTheRealShape() throws {
        for f in FactoryGraphFilter.allCases {
            let (g, l) = layout(Fix.realShape(seed: 7), f, width: 800)
            XCTAssertEqual(l.frames.count, g.boxes.count, "\(f)")
            XCTAssertFalse(g.boxes.isEmpty)
            let frames = g.boxes.compactMap { l.frames[$0.id] }
            for i in frames.indices {
                for j in frames.indices where j > i {
                    XCTAssertFalse(frames[i].insetBy(dx: 0.5, dy: 0.5).intersects(frames[j]), "\(f) \(i) \(j)")
                }
            }
        }
    }

    // MARK: line routes

    func testAnAdjacentLineIsOneStrokeInTheGap() throws {
        let (_, l) = layout([GT("A"), GT("B", after: ["A"])])
        let r = try XCTUnwrap(l.lines.first)
        XCTAssertEqual(l.lines.count, 1)
        XCTAssertEqual(r.from, "A")
        XCTAssertEqual(r.to, "B")
        XCTAssertEqual(r.points.count, 2)
        XCTAssertEqual(r.points.first?.x, try frame(l, "A").maxX)
        XCTAssertEqual(r.points.last?.x, try frame(l, "B").minX)
        XCTAssertTrue(try frame(l, "A").contains(CGPoint(x: try frame(l, "A").maxX - 1, y: r.points[0].y)))
    }

    func testNoLineRunsThroughABoxInSmallGraphs() throws {
        let (g, l) = layout([GT("A"), GT("B", after: ["A"]), GT("C", after: ["B"]), GT("D", after: ["C", "A"]),
                             GT("E", after: ["A", "B"]), GT("F", after: ["A"])])
        XCTAssertEqual(l.lines.count, g.lines.count)
        XCTAssertGreaterThan(l.lines.count, 0)
        try assertNoCrossing(g, l, "small")
    }

    func testNoLineCrossesABoxInTheRealShapeWith160Tasks() throws {
        for seed in [1, 42] as [UInt64] {
            let (g, l) = layout(Fix.realShape(seed: seed), .all, width: 800)
            XCTAssertEqual(g.boxes.count, 160)
            XCTAssertEqual(l.lines.count, 111)
            try assertNoCrossing(g, l, "all seed \(seed)")
            for f in [FactoryGraphFilter.notDone, .working] {
                let (g2, l2) = layout(Fix.realShape(seed: seed), f, width: 800)
                XCTAssertGreaterThan(l2.lines.count, 0)
                try assertNoCrossing(g2, l2, "\(f) seed \(seed)")
            }
        }
    }

    func testRandomGraphsLayOutEveryBoxWithoutOverlapOrCrossing() throws {
        var routes = 0
        for seed in 0..<100 {
            let (specs, asks, held) = Fix.random(seed: UInt64(seed))
            for f in FactoryGraphFilter.allCases {
                let (g, l) = layout(specs, f, width: 700, asks: asks, held: held)
                XCTAssertFalse(g.boxes.isEmpty, "seed \(seed) \(f)")
                XCTAssertEqual(l.frames.count, g.boxes.count, "seed \(seed) \(f)")
                XCTAssertEqual(l.lines.count, g.lines.count, "seed \(seed) \(f)")
                routes += l.lines.count
                try assertNoCrossing(g, l, "seed \(seed) \(f)")
                let columns = Set(g.boxes.compactMap(\.column))
                let xs = Set(g.boxes.filter { $0.column != nil }.compactMap { l.frames[$0.id]?.minX })
                XCTAssertEqual(xs.count, columns.count, "seed \(seed) \(f)")
            }
        }
        XCTAssertGreaterThan(routes, 100)
    }

    private func assertNoCrossing(_ g: FactoryGraph, _ l: FactoryGraphLayout, _ why: String) throws {
        let ends = Dictionary(l.lines.map { ("\($0.from)>\($0.to)", $0) }, uniquingKeysWith: { a, _ in a })
        XCTAssertEqual(Set(ends.keys), g.lineNames, why)
        for r in l.lines {
            let from = try frame(l, r.from), to = try frame(l, r.to)
            XCTAssertEqual(r.points.first?.x, from.maxX, why)
            XCTAssertEqual(r.points.last?.x, to.minX, why)
            XCTAssertTrue((from.minY...from.maxY).contains(r.points.first?.y ?? -1), why)
            XCTAssertTrue((to.minY...to.maxY).contains(r.points.last?.y ?? -1), why)
            XCTAssertEqual(r.points.count, 2 * Int(((to.minX - from.minX) / step).rounded()), "points of \(r.from)>\(r.to) \(why)")
            for (p, q) in zip(r.points, r.points.dropFirst()) {
                for (id, f) in l.frames where segment(p, q, crosses: f) {
                    XCTFail("line \(r.from)>\(r.to) runs through \(id) \(why)")
                }
            }
        }
    }

    /// It runs again on every live update. The best of five runs, so a busy machine does not fail it.
    func test160TasksFoldAndLayOutInUnder50Milliseconds() throws {
        let tasks = Fix.tasks(Fix.realShape(seed: 7))
        for f in FactoryGraphFilter.allCases {
            let best = try XCTUnwrap((0..<5).map { _ in
                ContinuousClock().measure {
                    _ = FactoryGraphLayout(graph: FactoryGraph(tasks: tasks, filter: f), metrics: .init(availableWidth: 800))
                }
            }.min())
            print("graph timing \(f): \(best)")
            XCTAssertLessThan(best, .milliseconds(50), "\(f)")
        }
    }

    // MARK: opening view

    func testAGraphThatFitsIsCentred() throws {
        let (g, l) = layout([GT("A"), GT("B", after: ["A"])])
        XCTAssertEqual(l.contentSize, CGSize(width: step + 132, height: 78))
        let o = l.openingOffset(graph: g, viewport: CGSize(width: 1000, height: 500))
        XCTAssertEqual(o.x, (step + 132 - 1000) / 2)
        XCTAssertEqual(o.y, (78 - 500) / 2)
    }

    private func tall() -> [GT] { (1...30).map { GT("T\($0)", "working") } } // 3 per row at 484, 10 rows

    func testTheOpeningViewStartsAtTheTopLeftWhenTheFirstNeedToSeeIsThere() throws {
        let (g, l) = layout(tall(), .all, width: 484, asks: ["T2"])
        XCTAssertEqual(l.contentSize.width, 484)
        XCTAssertEqual(l.contentSize.height, 10 * 78 + 9 * 14)
        let o = l.openingOffset(graph: g, viewport: CGSize(width: 484, height: 400))
        XCTAssertEqual(o, .zero)
    }

    func testTheOpeningViewMovesOnlyAsFarAsToShowTheFirstTaskThatNeedsYou() throws {
        let specs = tall().enumerated().map { i, t in i == 28 ? GT(t.ref, "owner_gate") : t } // T29, in the last row but one
        let (g, l) = layout(specs, .all, width: 484)
        let target = try frame(l, "T29")
        let o = l.openingOffset(graph: g, viewport: CGSize(width: 484, height: 400))
        XCTAssertGreaterThan(target.maxY, 400)
        XCTAssertEqual(o.x, 0)
        XCTAssertEqual(o.y, target.maxY - 400)
    }

    func testOfTwoTasksThatNeedYouTheFirstIsShown() throws {
        let specs = tall().enumerated().map { i, t in [19, 28].contains(i) ? GT(t.ref, "owner_gate") : t } // T20 and T29
        let (g, l) = layout(specs, .all, width: 484)
        let o = l.openingOffset(graph: g, viewport: CGSize(width: 484, height: 400))
        XCTAssertEqual(o.y, try frame(l, "T20").maxY - 400)
    }

    func testNeedsYouBeatsAnEarlierWorkingTaskAndWorkingBeatsNothing() throws {
        var specs = (1...30).map { GT("T\($0)", "queued") }
        specs[27] = GT("T28", "working")
        specs[29] = GT("T30", "owner_answer")
        let (g, l) = layout(specs, .all, width: 484)
        let o = l.openingOffset(graph: g, viewport: CGSize(width: 484, height: 400))
        XCTAssertEqual(o.y, try frame(l, "T30").maxY - 400)

        specs[29] = GT("T30", "queued")
        let (g2, l2) = layout(specs, .all, width: 484)
        let o2 = l2.openingOffset(graph: g2, viewport: CGSize(width: 484, height: 400))
        XCTAssertEqual(o2.y, try frame(l2, "T28").maxY - 400)

        let idle = (1...30).map { GT("T\($0)", "queued") }
        let (g3, l3) = layout(idle, .all, width: 484)
        XCTAssertEqual(l3.frames.count, 30)
        XCTAssertEqual(l3.openingOffset(graph: g3, viewport: CGSize(width: 484, height: 400)), .zero)
    }

    // MARK: anchor

    private func moved() -> (old: FactoryGraphLayout, new: FactoryGraphLayout) {
        // B and C sit side by side; then a new task A comes first and B waits for it.
        let old = layout([GT("B"), GT("C")], .all, width: 1000).1
        let new = layout([GT("A"), GT("B", after: ["A"]), GT("C")], .all, width: 1000).1
        return (old, new)
    }

    private func origin(_ l: FactoryGraphLayout, _ id: String) throws -> CGPoint { try frame(l, id).origin }

    func testTheHighlightedBoxKeepsItsPlaceOnTheScreen() throws {
        let (old, new) = moved()
        let shift = try XCTUnwrap(FactoryGraphLayout.anchorShift(from: old, to: new, highlighted: "B", center: try frame(old, "C").center))
        let b0 = try origin(old, "B"), b1 = try origin(new, "B")
        XCTAssertEqual(shift, CGSize(width: b1.x - b0.x, height: b1.y - b0.y))
        XCTAssertEqual(shift.width, step) // B moved one column right
    }

    func testWithNoHighlightTheBoxNearestTheMiddleIsTheAnchor() throws {
        let (old, new) = moved()
        let c0 = try origin(old, "C"), c1 = try origin(new, "C")
        let shift = try XCTUnwrap(FactoryGraphLayout.anchorShift(from: old, to: new, highlighted: nil, center: try frame(old, "C").center))
        XCTAssertEqual(shift, CGSize(width: c1.x - c0.x, height: c1.y - c0.y))
        let b0 = try origin(old, "B"), b1 = try origin(new, "B")
        let shiftB = try XCTUnwrap(FactoryGraphLayout.anchorShift(from: old, to: new, highlighted: nil, center: try frame(old, "B").center))
        XCTAssertEqual(shiftB, CGSize(width: b1.x - b0.x, height: b1.y - b0.y))
        XCTAssertNotEqual(shift, shiftB)
    }

    func testAHighlightThatIsNoLongerDrawnFallsBackToTheNearestBox() throws {
        let (old, new) = moved()
        let c0 = try origin(old, "C"), c1 = try origin(new, "C")
        let shift = try XCTUnwrap(FactoryGraphLayout.anchorShift(from: old, to: new, highlighted: "GONE", center: try frame(old, "C").center))
        XCTAssertEqual(shift, CGSize(width: c1.x - c0.x, height: c1.y - c0.y))
    }

    func testNoBoxLeftMeansNoAnchor() throws {
        let (old, _) = moved()
        let other = layout([GT("X"), GT("Y")], .all, width: 1000).1
        XCTAssertEqual(old.frames.count, 2)
        XCTAssertNil(FactoryGraphLayout.anchorShift(from: old, to: other, highlighted: "B", center: .zero))
    }
}

private extension CGRect {
    var center: CGPoint { CGPoint(x: midX, y: midY) }
}
