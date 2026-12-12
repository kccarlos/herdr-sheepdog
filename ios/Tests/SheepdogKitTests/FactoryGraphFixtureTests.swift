import CoreGraphics
import XCTest
@testable import SheepdogKit

/// Runs the task graph's shared cases (`ios/Tests/Fixtures/factory-graph.json`)
/// through `FactoryGraph` and `FactoryGraphLayout`. The herdr-app panel's
/// `model/graph.js` runs the same file under `node --test`, so the phone and the
/// panel draw the same graph for the same project (docs/dev/design/herdr-app.md,
/// section 7, PR 8).
final class FactoryGraphFixtureTests: XCTestCase {
    private final class BundleToken {}

    private struct Spec: Decodable {
        var ref: String
        var stage: String
        var after: [String]?
        var ended: String?
        var layer: Int?
        var title: String?
    }

    private struct BoxExpect: Decodable {
        var kind: String?
        var word: String?
        var needsYou: Bool?
        var working: Bool?
        var dashed: Bool?
    }

    private struct Expect: Decodable {
        var ids: [String]?
        var lines: [String]?
        var has_lines: [String]?
        var folds: [String: [String]]?
        var boxes: [String: BoxExpect]?
        var hasMessage = false
        var message: String?
        var shown: Int?
        var folded: Int?
        var columns: Int?
        var cells: [String: [Int]]?
        var points: [String: Int]?

        enum CodingKeys: String, CodingKey { case ids, lines, has_lines, folds, boxes, message, shown, folded, columns, cells, points }

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: CodingKeys.self)
            ids = try c.decodeIfPresent([String].self, forKey: .ids)
            lines = try c.decodeIfPresent([String].self, forKey: .lines)
            has_lines = try c.decodeIfPresent([String].self, forKey: .has_lines)
            folds = try c.decodeIfPresent([String: [String]].self, forKey: .folds)
            boxes = try c.decodeIfPresent([String: BoxExpect].self, forKey: .boxes)
            hasMessage = c.contains(.message)
            message = try c.decodeIfPresent(String.self, forKey: .message)
            shown = try c.decodeIfPresent(Int.self, forKey: .shown)
            folded = try c.decodeIfPresent(Int.self, forKey: .folded)
            columns = try c.decodeIfPresent(Int.self, forKey: .columns)
            cells = try c.decodeIfPresent([String: [Int]].self, forKey: .cells)
            points = try c.decodeIfPresent([String: Int].self, forKey: .points)
        }
    }

    private struct Case: Decodable {
        var name: String
        var filter: String
        var tasks: [Spec]
        var asks: [String]?
        var held: String?
        var width: Double?
        var expect: Expect
    }

    private struct Fixture: Decodable { var cases: [Case] }

    private func load() throws -> Fixture {
        let url = try XCTUnwrap(Bundle(for: BundleToken.self).url(forResource: "factory-graph", withExtension: "json"),
                                "missing fixture factory-graph.json in the test bundle")
        return try JSONDecoder().decode(Fixture.self, from: Data(contentsOf: url))
    }

    private static func kind(_ k: FactoryGraph.Kind) -> String {
        switch k {
        case .task: "task"
        case .doneFold: "doneFold"
        case .notStartedFold: "notStartedFold"
        }
    }

    func testEveryCaseDrawsAsTheFixtureSays() throws {
        let cases = try load().cases
        XCTAssertGreaterThan(cases.count, 40)
        for c in cases {
            let filter = try XCTUnwrap(FactoryGraphFilter(rawValue: c.filter), c.name)
            let specs = c.tasks.map { GT($0.ref, $0.stage, after: $0.after ?? [], ended: $0.ended, layer: $0.layer, title: $0.title) }
            let g = GraphFixtures.graph(specs, filter, asks: c.asks ?? [], held: c.held)
            let e = c.expect, why = c.name
            if let ids = e.ids { XCTAssertEqual(g.boxes.map(\.id), ids, why) }
            if let lines = e.lines { XCTAssertEqual(g.lineNames, Set(lines), why) }
            for l in e.has_lines ?? [] { XCTAssertTrue(g.lineNames.contains(l), "\(why): \(l)") }
            for (id, refs) in e.folds ?? [:] { XCTAssertEqual(g.box(id)?.taskRefs, refs, "\(why): \(id)") }
            for (id, want) in e.boxes ?? [:] {
                let b = try XCTUnwrap(g.box(id), "\(why): no box \(id)")
                if let k = want.kind { XCTAssertEqual(Self.kind(b.kind), k, "\(why): \(id)") }
                if let w = want.word { XCTAssertEqual(b.word, w, "\(why): \(id)") }
                if let v = want.needsYou { XCTAssertEqual(b.needsYou, v, "\(why): \(id) needsYou") }
                if let v = want.working { XCTAssertEqual(b.isWorking, v, "\(why): \(id) working") }
                if let v = want.dashed { XCTAssertEqual(b.isDashed, v, "\(why): \(id) dashed") }
            }
            if e.hasMessage {
                let words: String? = switch g.message {
                case .everyTaskDone: "everyTaskDone"
                case .nothingWorking: "nothingWorking"
                case nil: nil
                }
                XCTAssertEqual(words, e.message, why)
            }
            if let n = e.shown { XCTAssertEqual(g.shownCount, n, why) }
            if let n = e.folded { XCTAssertEqual(g.foldedCount, n, why) }
            if let n = e.columns { XCTAssertEqual(g.columnCount, n, why) }
            let l = FactoryGraphLayout(graph: g, metrics: .init(availableWidth: CGFloat(c.width ?? 1000)))
            for (id, cell) in e.cells ?? [:] {
                let f = try XCTUnwrap(l.frames[id], "\(why): no frame \(id)")
                XCTAssertEqual([Int((f.minX / 176).rounded()), Int((f.minY / 92).rounded())], cell, "\(why): \(id)")
            }
            for (line, n) in e.points ?? [:] {
                XCTAssertEqual(l.lines.first { "\($0.from)>\($0.to)" == line }?.points.count, n, "\(why): \(line)")
            }
        }
    }
}
