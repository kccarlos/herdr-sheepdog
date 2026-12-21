import Foundation

/// Places the boxes of a `FactoryGraph` and routes its lines. Pure: no SwiftUI.
public struct FactoryGraphLayout: Sendable {
    public struct Metrics: Equatable, Sendable {
        public var boxWidth: CGFloat
        public var boxHeight: CGFloat
        public var columnGap: CGFloat
        public var rowGap: CGFloat
        /// The width boxes with no line may fill.
        public var availableWidth: CGFloat

        public init(boxWidth: CGFloat = 132, boxHeight: CGFloat = 78, columnGap: CGFloat = 44,
                    rowGap: CGFloat = 14, availableWidth: CGFloat) {
            self.boxWidth = boxWidth
            self.boxHeight = boxHeight
            self.columnGap = columnGap
            self.rowGap = rowGap
            self.availableWidth = availableWidth
        }
    }

    /// One line as a polyline: it starts on the right edge of `from`, ends on the left edge of
    /// `to`. For every column it passes it has an entry point and an exit point of its own
    /// slot, so it has `2 * (columns apart)` points.
    public struct Route: Equatable, Sendable {
        public let from: String
        public let to: String
        public let points: [CGPoint]
    }

    /// Box id to frame.
    public let frames: [String: CGRect]
    public let lines: [Route]
    /// The right and bottom edge of the frames (no padding).
    public let contentSize: CGSize

    public init(graph: FactoryGraph, metrics: Metrics) {
        let stepX = metrics.boxWidth + metrics.columnGap, stepY = metrics.boxHeight + metrics.rowGap
        // A node is a box (its index) or a place a long line takes in a column it passes.
        let index = Dictionary(uniqueKeysWithValues: graph.boxes.enumerated().map { ($1.id, $0) })
        var columns = [[Int]](repeating: [], count: graph.columnCount)
        var parents = [[Int]](repeating: [], count: graph.boxes.count), children = parents
        for (i, box) in graph.boxes.enumerated() {
            if let c = box.column { columns[c].append(i) }
        }
        let paths = graph.lines.map { line -> [Int] in
            let from = index[line.from]!, to = index[line.to]!
            var path = [from]
            for c in graph.boxes[from].column! + 1 ..< graph.boxes[to].column! {
                path.append(parents.count)
                columns[c].append(parents.count)
                parents.append([])
                children.append([])
            }
            path.append(to)
            for (a, b) in zip(path, path.dropFirst()) {
                children[a].append(b)
                parents[b].append(a)
            }
            return path
        }

        // Order: each node at the average place of what it waits for, then of what waits for it.
        var place = [Int](repeating: 0, count: parents.count), row = place
        func average(_ nodes: [Int], _ value: [Int]) -> Double { Double(nodes.reduce(0) { $0 + value[$1] }) / Double(nodes.count) }
        func number(_ c: Int) { for (i, n) in columns[c].enumerated() { place[n] = i } }
        func order(_ c: Int, by near: [[Int]]) {
            let key = Dictionary(uniqueKeysWithValues: columns[c].map {
                ($0, near[$0].isEmpty ? Double(place[$0]) : average(near[$0], place))
            })
            columns[c].sort { (key[$0]!, place[$0]) < (key[$1]!, place[$1]) }
            number(c)
        }
        columns.indices.forEach(number)
        for _ in 0..<2 {
            columns.indices.dropFirst().forEach { order($0, by: parents) }
            columns.indices.dropLast().reversed().forEach { order($0, by: children) }
        }
        columns.indices.dropFirst().forEach { order($0, by: parents) }

        // Rows: at or just below what it waits for, then down towards what waits for it; empty rows close up.
        for column in columns {
            var free = 0
            for n in column {
                row[n] = max(free, parents[n].isEmpty ? 0 : Int(average(parents[n], row).rounded()))
                free = row[n] + 1
            }
        }
        for column in columns.dropLast().reversed() {
            var limit = Int.max
            for n in column.reversed() {
                let wanted = children[n].isEmpty ? row[n] : Int(average(children[n], row).rounded())
                row[n] = max(row[n], min(limit - 1, wanted))
                limit = row[n]
            }
        }
        let used = Set(columns.joined().map { row[$0] }).sorted()
        let closed = Dictionary(uniqueKeysWithValues: used.enumerated().map { ($1, $0) })

        // Every place, boxes and the ones of long lines alike, is a cell of the grid.
        func cell(_ column: Int, _ row: Int) -> CGRect {
            CGRect(x: CGFloat(column) * stepX, y: CGFloat(row) * stepY, width: metrics.boxWidth, height: metrics.boxHeight)
        }
        var cells: [Int: CGRect] = [:]
        for (c, column) in columns.enumerated() {
            for n in column { cells[n] = cell(c, closed[row[n]]!) }
        }
        let loose = graph.boxes.indices.filter { graph.boxes[$0].column == nil }
        let looseInOrder = loose.filter { graph.boxes[$0].kind == .task } + loose.filter { graph.boxes[$0].kind != .task }
        let fitting = Int(min((metrics.availableWidth + metrics.columnGap) / stepX, CGFloat(loose.count)))
        let perRow = max(fitting, graph.columnCount, 1)
        for (i, n) in looseInOrder.enumerated() { cells[n] = cell(i % perRow, used.count + i / perRow) }

        frames = index.mapValues { cells[$0]! }
        lines = zip(graph.lines, paths).map { line, path in
            let points = path.flatMap { n in
                [CGPoint(x: cells[n]!.minX, y: cells[n]!.midY), CGPoint(x: cells[n]!.maxX, y: cells[n]!.midY)]
            }
            return Route(from: line.from, to: line.to, points: Array(points.dropFirst().dropLast()))
        }
        contentSize = CGSize(width: frames.values.map(\.maxX).max() ?? 0, height: frames.values.map(\.maxY).max() ?? 0)
    }

    /// The scroll offset of the opening view: full size from the top left, moved only as far
    /// as it takes to show the first task that needs you, else the first working one. An axis
    /// where the content fits the viewport is centred (a negative offset).
    public func openingOffset(graph: FactoryGraph, viewport: CGSize) -> CGPoint {
        let target = (graph.boxes.contains(where: \.needsYou) ? graph.boxes.filter(\.needsYou) : graph.boxes.filter(\.isWorking))
            .compactMap { frames[$0.id] }
            .min { ($0.minY, $0.minX) < ($1.minY, $1.minX) } ?? .zero
        func offset(_ content: CGFloat, _ view: CGFloat, _ start: CGFloat, _ end: CGFloat) -> CGFloat {
            content <= view ? (content - view) / 2 : min(start, max(0, end - view))
        }
        return CGPoint(x: offset(contentSize.width, viewport.width, target.minX, target.maxX),
                       y: offset(contentSize.height, viewport.height, target.minY, target.maxY))
    }

    /// How far the scroll offset must move so one box keeps its place on the screen after a
    /// live update: `highlighted` if it is drawn in both, else the box of `old` nearest to
    /// `center` (a point in `old`'s content) that `new` still draws. nil when none is left.
    public static func anchorShift(from old: FactoryGraphLayout, to new: FactoryGraphLayout,
                                   highlighted: String?, center: CGPoint) -> CGSize? {
        let both = old.frames.filter { new.frames[$0.key] != nil }
        func distance(_ frame: CGRect) -> CGFloat { hypot(frame.midX - center.x, frame.midY - center.y) }
        let nearest = both.min { (distance($0.value), $0.key) < (distance($1.value), $1.key) }?.key
        guard let id = highlighted.flatMap({ both[$0] == nil ? nil : $0 }) ?? nearest,
              let from = old.frames[id], let to = new.frames[id] else { return nil }
        return CGSize(width: to.minX - from.minX, height: to.minY - from.minY)
    }
}
