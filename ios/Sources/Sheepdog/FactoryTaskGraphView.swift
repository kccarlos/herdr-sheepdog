import SheepdogKit
import SwiftUI

/// The tallest box's own height, which all boxes get.
private struct TallestBoxKey: PreferenceKey {
    static let defaultValue: CGFloat = 0
    static func reduce(value: inout CGFloat, nextValue: () -> CGFloat) { value = max(value, nextValue()) }
}

/// The task graph card of the iPad factory board (docs/dev/design/task-graph.md,
/// `FactoryIPadBoard.dc.html`): the filter, the boxes and lines, and the highlighted task's bar.
struct FactoryTaskGraphView: View {
    static let filterKey = "factoryGraphFilter"
    private static let margin: CGFloat = 16

    let tasks: [FactoryTask]
    /// The open asks of this project.
    let asks: [PendingAction]
    let onSelect: (FactoryTask) -> Void

    @AppStorage(Self.filterKey) private var storedFilter: String?
    @ScaledMetric(relativeTo: .caption) private var scaledBoxWidth: CGFloat = 132
    @ScaledMetric(relativeTo: .caption) private var dotSize: CGFloat = 7
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Environment(\.accessibilityVoiceOverEnabled) private var voiceOver
    @State private var selection = FactoryGraphSelection()
    @State private var cardWidth: CGFloat = 0
    @State private var tallestBox: CGFloat = 0
    @State private var position = ScrollPosition()
    @FocusState private var focused: String?

    private var filter: FactoryGraphFilter { .init(stored: storedFilter) }
    private var largestText: Bool { dynamicTypeSize.isAccessibilitySize }
    private var graph: FactoryGraph {
        FactoryGraph(tasks: tasks, filter: filter, asks: asks, held: selection.highlighted)
    }

    private func layout(_ graph: FactoryGraph) -> FactoryGraphLayout {
        FactoryGraphLayout(graph: graph, metrics: .init(
            boxWidth: min(max(scaledBoxWidth, 132), 250), boxHeight: max(tallestBox, 78),
            availableWidth: max(cardWidth - 2 * Self.margin, 0)
        ))
    }

    var body: some View {
        let graph = graph
        let cardShape = RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous)
        VStack(alignment: .leading, spacing: 8) {
            Text("Graph")
                .font(.caption.weight(.semibold))
                .foregroundStyle(Theme.muted)
                .padding([.horizontal, .top], 14)
                .accessibilityHidden(true)
            filterControl.padding(.horizontal, 14)
            if let message = graph.message {
                Text(message == .everyTaskDone ? "Every task is done." : "Nothing is being worked on.")
                    .font(.subheadline)
                    .multilineTextAlignment(.center)
                    .frame(maxWidth: .infinity)
                    .padding(.horizontal, 14)
                    .accessibilityIdentifier("factoryProject.graph.message")
            }
            boxes(graph)
            if let task = task(selection.highlighted), let box = graph.boxes.first(where: { $0.id == task.ref }) {
                bar(task, word: box.word)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Theme.card, in: cardShape)
        .overlay(cardShape.strokeBorder(Theme.line))
        .onGeometryChange(for: CGFloat.self) { $0.size.width } action: { cardWidth = $0 }
        .onChange(of: graph) { selection.refresh(with: graph) }
        .onChange(of: cardWidth > 0) { showOpeningView() }
        .onChange(of: filter) {
            selection.filterChanged()
            showOpeningView()
        }
        .onChange(of: focused) { old, new in
            if let new { point(new, on: true) } else if let old { point(old, on: false) }
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(graph.accessibilityLabel)
        .accessibilityIdentifier("factoryProject.graph")
    }

    /// Three segments; a menu at the accessibility sizes, where three words do not fit.
    @ViewBuilder
    private var filterControl: some View {
        let picker = Picker("Show tasks", selection: Binding(get: { filter }, set: { storedFilter = $0.rawValue })) {
            Text("Not done").tag(FactoryGraphFilter.notDone)
            Text("Working").tag(FactoryGraphFilter.working)
            Text("All").tag(FactoryGraphFilter.all)
        }
        .accessibilityIdentifier("factoryProject.graph.filter")
        if largestText {
            picker.pickerStyle(.menu).tint(Theme.ink)
                .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
                .background(Theme.fill, in: .rect(cornerRadius: Theme.Radius.small))
        } else {
            picker.pickerStyle(.segmented).frame(maxWidth: 366).frame(maxWidth: .infinity)
        }
    }

    private func boxes(_ graph: FactoryGraph) -> some View {
        let layout = layout(graph), highlight = graph.highlight(of: selection.highlighted)
        let order = Dictionary(uniqueKeysWithValues: graph.accessibilityOrder.enumerated().map { ($1, -Double($0)) })
        return ScrollView(.horizontal) {
            ZStack(alignment: .topLeading) {
                // A view for each line: one drawing as large as a long graph at the largest text stays blank.
                ZStack {
                    ForEach(Array(zip(graph.lines, layout.lines)), id: \.0) { line, route in
                        let hot = highlight.lines.contains(line), path = Self.path(route.points)
                        let color = hot ? Theme.ink : Theme.chevron.opacity(highlight.dims(line) ? 0.35 : 1)
                        ZStack {
                            path.line.stroke(color, lineWidth: hot ? 2 : 1.5)
                            path.head.fill(color)
                        }
                        .zIndex(hot ? 1 : 0)
                    }
                }
                .allowsHitTesting(false)
                .accessibilityHidden(true)
                ForEach(graph.boxes) { box in
                    let frame = layout.frames[box.id] ?? .zero
                    boxButton(box, size: frame.size, dim: highlight.dims(box))
                        .offset(x: frame.minX, y: frame.minY)
                        .accessibilitySortPriority(order[box.id] ?? 0)
                }
            }
            .frame(width: layout.contentSize.width, height: layout.contentSize.height, alignment: .topLeading)
            .animation(reduceMotion ? nil : Theme.ease, value: graph)
            .accessibilityElement(children: .contain)
            .padding(Self.margin)
            .frame(minWidth: cardWidth)
            .background {
                Color.clear.contentShape(Rectangle())
                    .onTapGesture { selection.tapBackground() }
                    .accessibilityHidden(true)
            }
        }
        .scrollPosition($position)
        .scrollBounceBehavior(.basedOnSize)
        .onPreferenceChange(TallestBoxKey.self) { tallestBox = $0 }
    }

    private func boxButton(_ box: FactoryGraph.Box, size: CGSize, dim: Bool) -> some View {
        let shape = RoundedRectangle(cornerRadius: 10, style: .continuous)
        let task = task(box.id), isFold = box.kind != .task
        let dot = box.needsYou ? Theme.blocked : box.kind == .doneFold ? Theme.done
            : box.isDashed ? Theme.idle : FactoryTaskView.stageColor(task?.stage ?? "")
        return Button { tap(box) } label: {
            VStack(alignment: .leading, spacing: 2) {
                HStack(spacing: 5) {
                    Circle().fill(dot).frame(width: dotSize, height: dotSize)
                    Text(isFold ? "\(box.taskRefs.count) \(box.kind == .doneFold ? "done" : "not started")" : box.id)
                        .font(.caption.weight(.bold))
                }
                if let task {
                    // Two lines, then cut; at the largest text nothing is cut.
                    Text(task.title).font(.caption).lineLimit(largestText ? nil : 2)
                    Text(box.word).font(.caption).foregroundStyle(Theme.muted)
                }
            }
            .foregroundStyle(Theme.ink)
            .multilineTextAlignment(.leading)
            .padding(.horizontal, 8)
            .padding(.vertical, 6)
            .fixedSize(horizontal: false, vertical: true)
            .frame(width: size.width, alignment: .leading)
            .background(GeometryReader { Color.clear.preference(key: TallestBoxKey.self, value: $0.size.height) })
            .frame(height: size.height)
            .background(Theme.card, in: shape)
            .overlay {
                if box.needsYou {
                    shape.strokeBorder(Theme.blocked, lineWidth: 2)
                } else if box.isDashed {
                    shape.strokeBorder(Theme.dash, style: StrokeStyle(lineWidth: 1, dash: [4, 3]))
                } else {
                    shape.strokeBorder(isFold ? Theme.dash : Theme.line)
                }
            }
            .overlay {
                if selection.highlighted == box.id {
                    RoundedRectangle(cornerRadius: 13, style: .continuous).strokeBorder(Theme.working, lineWidth: 3).padding(-3)
                }
            }
            .background {
                if isFold { shape.fill(Theme.card).overlay(shape.strokeBorder(Theme.dash)).offset(x: 3, y: 3) }
            }
            .opacity(dim ? 0.45 : 1)
            .contentShape(shape)
            .hoverEffect(.highlight)
        }
        .buttonStyle(.plain)
        .focused($focused, equals: box.id)
        .onHover { point(box.id, on: $0) }
        .accessibilityLabel(box.accessibilityLabel)
        .accessibilityHint(!isFold ? "Opens the task" : box.kind == .doneFold ? "Shows all tasks" : "Shows the tasks that are not done")
        .accessibilityIdentifier("factoryProject.graph.node.\(box.id)")
    }

    private func bar(_ task: FactoryTask, word: String) -> some View {
        let shape = RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous)
        let stack = largestText ? AnyLayout(VStackLayout(alignment: .leading, spacing: 12)) : AnyLayout(HStackLayout(spacing: 12))
        return stack {
            VStack(alignment: .leading, spacing: 2) {
                Text("\(Text(task.ref).monospaced()) \(task.title)").font(.subheadline.weight(.semibold)).foregroundStyle(Theme.ink)
                Text(word).font(.caption).foregroundStyle(Theme.muted)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            Button("Open task") { onSelect(task) }
                .buttonStyle(PillButtonStyle(prominent: true, fullWidth: largestText))
                .accessibilityIdentifier("factoryProject.graph.open")
        }
        .padding(12)
        .background(Theme.surface, in: shape)
        .overlay(shape.strokeBorder(Theme.line))
        .frame(maxWidth: 480)
        .frame(maxWidth: .infinity)
        .padding([.horizontal, .bottom], 14)
        .accessibilityElement(children: .contain)
        .accessibilityLabel("\(task.ref), \(task.title), \(word)")
        .accessibilityIdentifier("factoryProject.graph.bar")
    }

    /// The task drawn in the box with this id; two tasks with one ref are one box, the last one's.
    private func task(_ ref: String?) -> FactoryTask? { tasks.last { $0.ref == ref } }

    private func tap(_ box: FactoryGraph.Box) {
        // Return on a focused box and VoiceOver open at once; a hovered box is highlighted already.
        switch selection.tap(box, input: voiceOver || focused == box.id ? .direct : .touch) {
        case .highlighted: break
        case let .open(ref): task(ref).map(onSelect)
        case let .setFilter(filter): storedFilter = filter.rawValue
        }
    }

    /// The pointer or the keyboard focus comes to a box or leaves it; a fold is never highlighted.
    private func point(_ id: String, on: Bool) {
        if on {
            selection.point(at: task(id)?.ref)
        } else if selection.highlighted == id {
            selection.point(at: nil)
        }
    }

    private func showOpeningView() {
        let graph = graph, layout = layout(graph)
        let viewport = CGSize(width: cardWidth - 2 * Self.margin, height: layout.contentSize.height)
        position.scrollTo(x: max(0, layout.openingOffset(graph: graph, viewport: viewport).x))
    }

    /// A curve in every gap, straight through the columns between, and an arrowhead at the end.
    private static func path(_ points: [CGPoint]) -> (line: Path, head: Path) {
        var line = Path(), head = Path()
        guard let start = points.first, let end = points.last else { return (line, head) }
        line.move(to: start)
        for (from, to) in stride(from: 0, to: points.count - 1, by: 2).map({ (points[$0], points[$0 + 1]) }) {
            line.addLine(to: from)
            let to = to == end ? CGPoint(x: end.x - 6, y: end.y) : to
            let midX = (from.x + to.x) / 2
            line.addCurve(to: to, control1: CGPoint(x: midX, y: from.y), control2: CGPoint(x: midX, y: to.y))
        }
        head.addLines([end, CGPoint(x: end.x - 8, y: end.y - 4.5), CGPoint(x: end.x - 8, y: end.y + 4.5)])
        return (line, head)
    }
}
