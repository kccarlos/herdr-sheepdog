import SheepdogKit
import SwiftUI

private let listSpace = "backgroundWork"

/// What an agent started, over the text of its chat as the steps of its plan are: first what runs, then what
/// ended. While it is open no row changes its place (`BackgroundList`).
struct BackgroundWorkList<Bar: View>: View {
    let source: BackgroundWorkSource
    /// How high it can be.
    let limit: CGFloat
    let close: () -> Void
    /// What scrolls with it above its rows, at the largest text.
    @ViewBuilder let bar: Bar

    @State private var contentHeight: CGFloat = 0
    /// The upper and lower edge of each row.
    @State private var edges: [String: ClosedRange<Double>] = [:]

    private var work: BackgroundWork { source.work }

    private var shownHeight: CGFloat {
        let rows = (work.list?.all ?? []).compactMap { edges[$0.id] }
        return max(44, BackgroundList.height(rows: rows, content: contentHeight, limit: limit))
    }

    var body: some View {
        ZStack(alignment: .top) {
            Color.black.opacity(0.001)
                .contentShape(Rectangle())
                .onTapGesture(perform: close)
                .accessibilityHidden(true)
            ScrollView {
                VStack(alignment: .leading, spacing: 0) {
                    bar
                    VStack(alignment: .leading, spacing: 0) { content }.padding(.vertical, 4)
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .coordinateSpace(.named(listSpace))
                .onGeometryChange(for: CGFloat.self) { $0.size.height.rounded(.up) } action: { contentHeight = $0 }
            }
            .scrollBounceBehavior(.basedOnSize)
            .frame(height: shownHeight)
            .background(Theme.surface.shadow(.drop(color: .black.opacity(0.14), radius: 12, y: 6)))
            .overlay(alignment: .bottom) { Rectangle().fill(Theme.line).frame(height: 1) }
            .accessibilityElement(children: .contain)
            .accessibilityIdentifier("backgroundWork.list")
        }
        // Escape on a keyboard.
        .background {
            Button("Close", action: close)
                .keyboardShortcut(.cancelAction)
                .opacity(0)
                .accessibilityHidden(true)
        }
    }

    @ViewBuilder private var content: some View {
        if let list = work.list {
            if list.isEmpty {
                message(BackgroundWords.nothing)
            } else {
                ForEach(list.first) { row($0) }
                if list.hasHeading {
                    Text(BackgroundWords.ended)
                        .font(.footnote.weight(.semibold))
                        .foregroundStyle(Theme.muted)
                        .padding(.horizontal, 16)
                        .padding(.top, 10)
                        .padding(.bottom, 2)
                        .accessibilityAddTraits(.isHeader)
                }
                ForEach(list.ended) { row($0) }
            }
        } else if source.isOffline {
            message(BackgroundWords.loads(source.computer))
        } else if work.hasFailed {
            failure
        } else {
            message(BackgroundWords.reading).opacity(work.isReading ? 1 : 0)
        }
    }

    private func message(_ words: String) -> some View {
        Text(words)
            .font(.subheadline)
            .foregroundStyle(Theme.muted)
            .fixedSize(horizontal: false, vertical: true)
            .padding(.horizontal, 16)
            .padding(.vertical, 8)
            .frame(maxWidth: .infinity, minHeight: 54, alignment: .leading)
            .accessibilityIdentifier("backgroundWork.message")
    }

    private var failure: some View {
        ViewThatFits(in: .horizontal) {
            HStack(spacing: 8) { failureWords.fixedSize(); Spacer(minLength: 8); tryAgain }
            VStack(alignment: .leading, spacing: 0) { failureWords.fixedSize(horizontal: false, vertical: true); tryAgain }
        }
        .padding(.horizontal, 16)
        .frame(maxWidth: .infinity, minHeight: 54, alignment: .leading)
    }

    private var failureWords: some View {
        Text(BackgroundWords.failed).font(.subheadline).foregroundStyle(Theme.ink).accessibilityIdentifier("backgroundWork.message")
    }

    private var tryAgain: some View {
        ProjectTextButton(BackgroundWords.again) { work.again() }.accessibilityIdentifier("backgroundWork.again")
    }

    private func row(_ item: RunningItem) -> some View {
        TimelineView(.minutes(since: item.began)) { context in
            let clock = source.clock(DemoClock.shifted(context.date))
            Button { work.entry = .init(id: item.id) } label: {
                HStack(spacing: 11) {
                    BackgroundSign(state: item.state, isOffline: source.isOffline)
                    VStack(alignment: .leading, spacing: 1) {
                        Text(item.name)
                            .font(.subheadline.weight(.medium))
                            .foregroundStyle(source.isOffline ? Theme.muted : Theme.ink)
                        Text(item.line(isOffline: source.isOffline, clock))
                            .font(.footnote)
                            .foregroundStyle(Theme.muted)
                            .contentTransition(.opacity)
                    }
                    .multilineTextAlignment(.leading)
                    .fixedSize(horizontal: false, vertical: true)
                    Spacer(minLength: 8)
                    Image(systemName: "chevron.right").font(.footnote.weight(.semibold)).foregroundStyle(Theme.chevron)
                }
                .animation(.linear(duration: 0.15), value: item.state)
                .padding(.horizontal, 16)
                .padding(.vertical, 7)
                .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
                .contentShape(Rectangle())
            }
            .buttonStyle(UndimmedButtonStyle())
            .accessibilityElement(children: .ignore)
            .accessibilityLabel(item.spoken(isOffline: source.isOffline, clock))
            .accessibilityAddTraits(.isButton)
            .accessibilityAction { work.entry = .init(id: item.id) }
            .accessibilityIdentifier("backgroundWork.row.\(item.id)")
        }
        .onGeometryChange(for: CGRect.self) { $0.frame(in: .named(listSpace)) } action: { frame in
            edges[item.id] = Double(frame.minY) ... Double(max(frame.minY, frame.maxY))
        }
    }
}

/// The sign of an entry. The words beside it say the same.
private struct BackgroundSign: View {
    let state: RunningItem.State
    let isOffline: Bool

    var body: some View {
        Group {
            switch state {
            // Nobody knows now whether it still runs.
            case .running: ProjectSignView(sign: isOffline ? .idle : .working(0))
            case .done: Image(systemName: "checkmark").font(.footnote.weight(.bold)).foregroundStyle(Theme.done)
            case .failed: ProjectSignView(sign: .failed)
            case .stopped: ProjectSignView(sign: .stopped)
            case .unknown: ProjectSignView(sign: .quiet)
            }
        }
        .frame(minWidth: 18)
        .transition(.opacity)
        .accessibilityHidden(true)
    }
}

/// One command or sub-agent: what it is, how it stands, and the one thing one comes for. While it is in view it
/// is read alone, and the list below it is not.
struct BackgroundEntryPage: View {
    let id: String
    let source: BackgroundWorkSource
    @Environment(\.dismiss) private var dismiss
    @Environment(\.dynamicTypeSize) private var textSize
    @Environment(\.verticalSizeClass) private var verticalSize
    @Environment(\.scenePhase) private var scenePhase
    @State private var outputHeight: CGFloat = 0
    @State private var reading = Reading.begins
    @State private var attempt = 0

    /// How far the first read is: the list does not have every output.
    private enum Reading { case begins, takesLong, failed, done }

    private struct Moment: Equatable {
        var attempt: Int
        var counts: RunningCounts?
        var isRead: Bool
    }

    private var item: RunningItem? { source.work.list?.item(id) }
    /// An answer, little room, or large words: one scroll for the whole page, else the output has its own.
    private var scrollsWhole: Bool { item?.kind == .agent || textSize.isAccessibilitySize || verticalSize == .compact }

    private func read() async {
        let slow = Task {
            try? await Task.sleep(for: .milliseconds(300))
            if !Task.isCancelled, reading == .begins { reading = .takesLong }
        }
        let arrived = await source.work.follow(id) {
            let items = await source.read(id)
            slow.cancel()
            if items != nil { reading = .done }
            return items
        }
        if !arrived, reading != .done { reading = .failed }
    }

    var body: some View {
        NavigationStack {
            Group {
                if let item {
                    if scrollsWhole { ScrollView { page(item) } } else { page(item) }
                }
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
            .background(Theme.surface)
            .navigationTitle(item?.kindWord ?? "")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .confirmationAction) {
                    Button("Done") { dismiss() }
                        .keyboardShortcut(.cancelAction)
                        .accessibilityIdentifier("backgroundWork.entry.done")
                }
            }
        }
        .tint(Theme.primaryText)
        .accessibilityIdentifier("backgroundWork.entry")
        .task(id: Moment(attempt: attempt, counts: source.counts, isRead: !source.isOffline && scenePhase == .active)) {
            guard !source.isOffline, scenePhase == .active else { return }
            await read()
        }
    }

    private func page(_ item: RunningItem) -> some View {
        VStack(alignment: .leading, spacing: 18) {
            VStack(alignment: .leading, spacing: 8) {
                Text(item.name)
                    .font(.title3.weight(.semibold))
                    .fontDesign(.rounded)
                    .foregroundStyle(source.isOffline ? Theme.muted : Theme.ink)
                    .textSelection(.enabled)
                    .fixedSize(horizontal: false, vertical: true)
                    .accessibilityAddTraits(.isHeader)
                TimelineView(.minutes(since: item.began)) { context in state(item, source.clock(DemoClock.shifted(context.date))) }
            }
            if let command = item.shownCommand {
                mono(command)
                    .background(Theme.fill, in: RoundedRectangle(cornerRadius: 10, style: .continuous))
                    .accessibilityIdentifier("backgroundWork.entry.command")
            }
            if let line = item.startLine(source.clock(DemoClock.now())) {
                Text(line).font(.subheadline).foregroundStyle(Theme.ink).fixedSize(horizontal: false, vertical: true)
                if item.shownOutput != nil { result(item) }
            } else {
                result(item)
            }
        }
        .padding(20)
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func state(_ item: RunningItem, _ clock: WordClock) -> some View {
        let isLost = source.isOffline && item.state == .running
        return HStack(spacing: 8) {
            BackgroundSign(state: item.state, isOffline: source.isOffline)
            Text(isLost ? BackgroundWords.loads(source.computer) : item.stateLine(clock))
                .font(.subheadline)
                .foregroundStyle(source.isOffline ? Theme.muted : Theme.ink)
                .fixedSize(horizontal: false, vertical: true)
                .accessibilityIdentifier("backgroundWork.entry.state")
        }
    }

    @ViewBuilder private func result(_ item: RunningItem) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(item.kind == .agent ? BackgroundWords.answer : BackgroundWords.lastOutput)
                .font(.footnote.weight(.semibold))
                .foregroundStyle(Theme.muted)
                .accessibilityHidden(item.shownOutput != nil) // the name of the lines
            if let output = item.shownOutput {
                lines(output)
            } else if let answer = item.shownAnswer {
                MarkdownText(answer)
                    .font(.body)
                    .foregroundStyle(source.isOffline ? Theme.muted : Theme.ink)
                    .textSelection(.enabled)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .accessibilityIdentifier("backgroundWork.entry.answer")
            } else if reading == .failed, !source.isOffline {
                Text(BackgroundWords.failed).font(.subheadline).foregroundStyle(Theme.ink).fixedSize(horizontal: false, vertical: true)
                ProjectTextButton(BackgroundWords.again) {
                    reading = .begins
                    attempt += 1
                }
                .accessibilityIdentifier("backgroundWork.entry.again")
            } else if reading != .done, !source.isOffline {
                Text(BackgroundWords.reading).font(.subheadline).foregroundStyle(Theme.muted).opacity(reading == .takesLong ? 1 : 0)
            } else {
                Text(item.nothingLine)
                    .font(.subheadline)
                    .foregroundStyle(Theme.muted)
                    .fixedSize(horizontal: false, vertical: true)
                    .accessibilityIdentifier("backgroundWork.entry.nothing")
            }
        }
    }

    private func mono(_ text: String) -> some View {
        CodeWords(text: text, color: source.isOffline ? Theme.mutedOnFill : Theme.ink)
            .fixedSize(horizontal: false, vertical: true)
            .accessibilityRepresentation { Text(verbatim: text) }
            .padding(12)
            .frame(maxWidth: .infinity, alignment: .leading)
    }

    /// Opens at its end and stays there while lines come, but not once the reader has scrolled up.
    private func lines(_ output: String) -> some View {
        let words = mono(output)
            .transaction { $0.animation = nil }
        return Group {
            if scrollsWhole {
                words
            } else {
                ScrollView {
                    words.onGeometryChange(for: CGFloat.self) { $0.size.height } action: { outputHeight = $0 }
                }
                .defaultScrollAnchor(.bottom, for: .initialOffset)
                .defaultScrollAnchor(.bottom, for: .sizeChanges)
                .scrollBounceBehavior(.basedOnSize)
                .frame(maxHeight: outputHeight > 0 ? outputHeight : nil)
            }
        }
        .background(Theme.fill, in: RoundedRectangle(cornerRadius: 10, style: .continuous))
        .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
        .accessibilityElement(children: .contain)
        .accessibilityLabel(BackgroundWords.lastOutput)
        .accessibilityIdentifier("backgroundWork.entry.output")
    }
}

/// Words of a program, to select and copy as they are. A line ends only at a space, and inside a word only when
/// the word is longer than the line: `Text` also breaks after "-" and "/".
struct CodeWords: UIViewRepresentable {
    let text: String
    let color: Color

    final class Coordinator: NSObject, NSLayoutManagerDelegate {
        func layoutManager(_ layoutManager: NSLayoutManager, shouldBreakLineByWordBeforeCharacterAt index: Int) -> Bool {
            guard index > 0, let text = layoutManager.textStorage?.string as NSString?, index <= text.length else { return true }
            return text.substring(with: NSRange(location: index - 1, length: 1)).allSatisfy(\.isWhitespace)
        }
    }

    func makeCoordinator() -> Coordinator { Coordinator() }

    func makeUIView(context: Context) -> UITextView {
        let view = UITextView(usingTextLayoutManager: false)
        view.layoutManager.delegate = context.coordinator
        view.isEditable = false
        view.isScrollEnabled = false
        view.backgroundColor = .clear
        view.textContainerInset = .zero
        view.textContainer.lineFragmentPadding = 0
        view.setContentCompressionResistancePriority(.defaultLow, for: .horizontal)
        return view
    }

    func updateUIView(_ view: UITextView, context: Context) {
        let size = UIFont.preferredFont(forTextStyle: .footnote, compatibleWith: UITraitCollection(preferredContentSizeCategory: UIContentSizeCategory(context.environment.dynamicTypeSize))).pointSize
        let font = UIFont.monospacedSystemFont(ofSize: size, weight: .regular)
        if view.font != font { view.font = font }
        if view.text != text { view.text = text }
        view.textColor = UIColor(color)
    }

    func sizeThatFits(_ proposal: ProposedViewSize, uiView: UITextView, context: Context) -> CGSize? {
        guard let width = proposal.width, width.isFinite, width > 0 else { return nil }
        return CGSize(width: width, height: uiView.sizeThatFits(CGSize(width: width, height: .greatestFiniteMagnitude)).height.rounded(.up))
    }
}
