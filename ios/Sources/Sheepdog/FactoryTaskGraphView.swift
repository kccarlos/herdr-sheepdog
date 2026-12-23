import SheepdogKit
import SwiftUI

/// The tallest box's own height, which all boxes get.
private struct TallestBoxKey: PreferenceKey {
    static let defaultValue: CGFloat = 0
    static func reduce(value: inout CGFloat, nextValue: () -> CGFloat) { value = max(value, nextValue()) }
}

/// The task graph (dev/design/0017-task-graph.md): the filter, the boxes and lines, and the
/// highlighted task's bar. It is the card of the iPad factory board (`FactoryIPadBoard.dc.html`),
/// and with `fullScreen` all of `FactoryGraphWindow`.
struct FactoryTaskGraphView: View {
    static let filterKey = "factoryGraphFilter"

    let tasks: [FactoryTask]
    /// The open asks of this project.
    let asks: [PendingAction]
    let paused: Bool
    var fullScreen = false
    /// How often Fit was tapped in the window.
    var fits = 0
    /// The window says the graph may be out of date while this computer does not answer.
    var unreachableComputer: String? = nil
    /// The colours may be out of date.
    var offline = false
    let onSelect: (FactoryTask) -> Void
    var onFullScreen: () -> Void = {}

    @AppStorage(Self.filterKey) private var storedFilter: String?
    @ScaledMetric(relativeTo: .caption) private var scaledBoxWidth: CGFloat = 132
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @Environment(\.accessibilityVoiceOverEnabled) private var voiceOver
    @State private var selection = FactoryGraphSelection()
    @State private var width: CGFloat = 0
    @State private var tallestBox: CGFloat = 0
    @State private var position = ScrollPosition()

    private var filter: FactoryGraphFilter { .init(stored: storedFilter) }
    private var largestText: Bool { dynamicTypeSize.isAccessibilitySize }
    private var id: String { fullScreen ? "factoryGraph" : "factoryProject.graph" }
    private var content: FactoryGraphWindowContent {
        .init(tasks: tasks, filter: filter, asks: asks, held: selection.highlighted, unreachableComputer: unreachableComputer, paused: paused)
    }

    private func layout(_ graph: FactoryGraph) -> FactoryGraphLayout {
        FactoryGraphLayout(graph: graph, metrics: .init(
            boxWidth: min(max(scaledBoxWidth, 132), 250), boxHeight: max(tallestBox, 78),
            availableWidth: max(width - 2 * FactoryGraphBoxes.margin, 0)
        ))
    }

    var body: some View {
        let content = content, graph = content.graph
        Group {
            if fullScreen { window(content) } else if let graph { card(graph, notice: content.notice) }
        }
        .onGeometryChange(for: CGFloat.self) { $0.size.width } action: { width = $0 }
        .onChange(of: graph) { if let graph { selection.refresh(with: graph) } }
        .onChange(of: filter) { selection.filterChanged() }
    }

    private func card(_ graph: FactoryGraph, notice: String?) -> some View {
        let shape = RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous)
        return VStack(alignment: .leading, spacing: 8) {
            HStack {
                Text("Graph")
                    .font(.caption.weight(.semibold))
                    .foregroundStyle(Theme.muted)
                    .accessibilityHidden(true)
                Spacer()
                Button("Full screen", systemImage: "arrow.up.left.and.arrow.down.right", action: onFullScreen)
                    .labelStyle(.iconOnly).font(.footnote.weight(.semibold)).foregroundStyle(Theme.ink)
                    .frame(width: 44, height: 44).contentShape(Rectangle())
                    .buttonStyle(.plain).hoverEffect(.highlight)
                    .accessibilityIdentifier("\(id).full")
            }
            .padding(.leading, 14)
            filterControl.padding(.horizontal, 14)
            notice.map(noticeLine)
            ScrollView(.horizontal) { boxes(graph, layout(graph)) }
                .scrollPosition($position)
                .scrollBounceBehavior(.basedOnSize)
            bar(graph).padding([.horizontal, .bottom], 14)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Theme.card, in: shape)
        .overlay(shape.strokeBorder(Theme.line))
        .onChange(of: width > 0) { showOpeningView(graph) }
        .onChange(of: filter) { showOpeningView(graph) }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(graph.accessibilityLabel)
        .accessibilityIdentifier(id)
    }

    private func window(_ content: FactoryGraphWindowContent) -> some View {
        VStack(spacing: 0) {
            filterControl.padding(.horizontal, 14).padding(.vertical, 8).background(Theme.surface)
            if let notice = content.notice { noticeLine(notice).padding(.vertical, 8).background(Theme.fill) }
            if let graph = content.graph {
                let layout = layout(graph)
                FactoryGraphScroll(graph: graph, layout: layout, filter: filter, highlighted: selection.highlighted, fits: fits,
                                   onBackground: { selection.tapBackground() }) {
                    boxes(graph, layout)
                        .accessibilityElement(children: .contain)
                        .accessibilityLabel(graph.accessibilityLabel)
                        .accessibilityIdentifier("\(id).graph")
                }
                bar(graph).padding(14)
            } else {
                Spacer()
            }
        }
        .background { Theme.card.ignoresSafeArea(edges: .bottom) }
    }

    private func noticeLine(_ words: String) -> some View {
        Text(words)
            .font(.subheadline)
            .multilineTextAlignment(.center)
            .frame(maxWidth: .infinity)
            .padding(.horizontal, 14)
            .accessibilityIdentifier("\(id).message")
    }

    /// Three segments; a menu at the accessibility sizes, where three words do not fit.
    @ViewBuilder
    private var filterControl: some View {
        let picker = Picker("Show tasks", selection: Binding(get: { filter }, set: { storedFilter = $0.rawValue })) {
            Text("Not done").tag(FactoryGraphFilter.notDone)
            Text("Working").tag(FactoryGraphFilter.working)
            Text("All").tag(FactoryGraphFilter.all)
        }
        .accessibilityIdentifier("\(id).filter")
        if largestText {
            picker.pickerStyle(.menu).tint(Theme.ink)
                .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
                .background(Theme.fill, in: .rect(cornerRadius: Theme.Radius.small))
        } else {
            picker.pickerStyle(.segmented).frame(maxWidth: 366).frame(maxWidth: .infinity)
        }
    }

    private func boxes(_ graph: FactoryGraph, _ layout: FactoryGraphLayout) -> some View {
        FactoryGraphBoxes(graph: graph, layout: layout, tasks: tasks, highlighted: selection.highlighted, offline: offline, id: id,
                          minWidth: fullScreen ? 0 : width, onTap: tap, onPoint: point,
                          onBackground: { selection.tapBackground() }, onTallest: { tallestBox = $0 })
    }

    @ViewBuilder private func bar(_ graph: FactoryGraph) -> some View {
        if let task = task(selection.highlighted), let box = graph.boxes.first(where: { $0.id == task.ref }) {
            bar(task, word: box.word)
        }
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
                .accessibilityIdentifier("\(id).open")
        }
        .padding(12)
        .background(Theme.surface, in: shape)
        .overlay(shape.strokeBorder(Theme.line))
        .frame(maxWidth: 480)
        .accessibilityElement(children: .contain)
        .accessibilityLabel("\(task.ref), \(task.title), \(word)")
        .accessibilityIdentifier("\(id).bar")
        .frame(maxWidth: .infinity)
    }

    /// The task drawn in the box with this id; two tasks with one ref are one box, the last one's.
    private func task(_ ref: String?) -> FactoryTask? { tasks.last { $0.ref == ref } }

    private func tap(_ box: FactoryGraph.Box, focused: Bool) {
        // Return on a focused box and VoiceOver open at once; a hovered box is highlighted already.
        switch selection.tap(box, input: voiceOver || focused ? .direct : .touch) {
        case .highlighted: break
        case let .open(ref): task(ref).map(onSelect)
        case let .setFilter(filter): storedFilter = filter.rawValue
        }
    }

    /// The pointer or the keyboard focus comes to a box or leaves it; a fold is never highlighted.
    /// The window keeps the highlight: its bar takes room from the graph, so a box could move away
    /// from under the pointer, and back.
    private func point(_ id: String, on: Bool) {
        if on {
            selection.point(at: task(id)?.ref)
        } else if !fullScreen, selection.highlighted == id {
            selection.point(at: nil)
        }
    }

    private func showOpeningView(_ graph: FactoryGraph) {
        let layout = layout(graph)
        let viewport = CGSize(width: width - 2 * FactoryGraphBoxes.margin, height: layout.contentSize.height)
        position.scrollTo(x: max(0, layout.openingOffset(graph: graph, viewport: viewport).x))
    }
}

/// The boxes and lines of the graph at full size, in the card's scroll view or the window's.
struct FactoryGraphBoxes: View {
    static let margin: CGFloat = 16

    let graph: FactoryGraph
    let layout: FactoryGraphLayout
    let tasks: [FactoryTask]
    let highlighted: String?
    let offline: Bool
    /// The prefix of the identifiers.
    let id: String
    let minWidth: CGFloat
    /// The box, and whether it has the keyboard focus.
    let onTap: (FactoryGraph.Box, Bool) -> Void
    let onPoint: (String, Bool) -> Void
    let onBackground: () -> Void
    let onTallest: (CGFloat) -> Void

    @ScaledMetric(relativeTo: .caption) private var dotSize: CGFloat = 7
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @FocusState private var focused: String?

    var body: some View {
        let highlight = graph.highlight(of: highlighted)
        let order = Dictionary(uniqueKeysWithValues: graph.accessibilityOrder.enumerated().map { ($1, -Double($0)) })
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
        .frame(minWidth: minWidth)
        .background {
            Color.clear.contentShape(Rectangle())
                .onTapGesture { onBackground() }
                .accessibilityHidden(true)
        }
        .onPreferenceChange(TallestBoxKey.self) { onTallest($0) }
        .onChange(of: focused) { old, new in
            if let new { onPoint(new, true) } else if let old { onPoint(old, false) }
        }
    }

    private func boxButton(_ box: FactoryGraph.Box, size: CGSize, dim: Bool) -> some View {
        let shape = RoundedRectangle(cornerRadius: 10, style: .continuous)
        let task = tasks.last { $0.ref == box.id }, isFold = box.kind != .task
        return Button { onTap(box, focused == box.id) } label: {
            VStack(alignment: .leading, spacing: 2) {
                HStack(spacing: 5) {
                    Circle().fill(offline ? Theme.dash : box.tone.color).frame(width: dotSize, height: dotSize)
                    Text(isFold ? "\(box.taskRefs.count) \(box.kind == .doneFold ? "done" : "not started")" : box.id)
                        .font(.caption.weight(.bold))
                }
                if let task {
                    // Two lines, then cut; at the largest text nothing is cut.
                    Text(task.title).font(.caption).lineLimit(dynamicTypeSize.isAccessibilitySize ? nil : 2)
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
                if highlighted == box.id {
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
        .onHover { onPoint(box.id, $0) }
        .accessibilityLabel(box.accessibilityLabel)
        .accessibilityHint(!isFold ? "Opens the task" : box.kind == .doneFold ? "Shows all tasks" : "Shows the tasks that are not done")
        .accessibilityIdentifier("\(id).node.\(box.id)")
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
