import SheepdogKit
import SwiftUI

// What the lead suggests, and what became of it: the card with its ticks, the live rows of threads, and
// the page of one suggestion. The rules are in `ProjectSuggestions.swift`; all a row shows is in its value,
// because the conversation draws it in a cell.

/// A card of suggested threads: a tick for each, and one button that starts what is ticked.
struct ProjectSuggestionCard: View {
    let row: ProjectCardRow
    let actions: ProjectRowActions
    /// It can rise under a finger that was on its way to something else, with its ticks already set, and Start
    /// can come back under the second tap of two.
    @State private var settling = Settling()
    @Environment(\.dynamicTypeSize) private var textSize

    private var card: ProjectSuggestions { row.card }
    private var isLarge: Bool { textSize.isAccessibilitySize }

    var body: some View {
        let shape = RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous)
        VStack(alignment: .leading, spacing: 0) {
            if !row.isFolded {
                Text("Suggested threads")
                    .font(.footnote.weight(.semibold))
                    .foregroundStyle(Theme.muted)
                    .padding(.horizontal, 14)
                    .padding(.vertical, 10)
                    .accessibilityAddTraits(.isHeader)
                divider
            }
            ForEach(card.items) { item in
                if item.id != card.items.first?.id { divider }
                line(item)
            }
            if let start = row.start {
                divider
                foot(start)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Theme.card, in: shape)
        .clipShape(shape)
        .overlay(shape.strokeBorder(Theme.line))
        // All of it: when a reason comes or goes, a row stands where Start was.
        .allowsHitTesting(!settling.waits(for: row.mark))
        .settles(row.mark, $settling)
        .accessibilityElement(children: .contain)
        .accessibilityLabel("Suggested threads")
        .accessibilityIdentifier("project.card.\(card.n)")
    }

    private var divider: some View { Rectangle().fill(Theme.line).frame(height: 1) }

    // MARK: - A row

    @ViewBuilder private func line(_ item: ProjectSuggestion) -> some View {
        switch row.line(item) {
        case let .thread(thread):
            words(item, sign: ProjectSign(thread), under: thread.line, needsYou: thread.status == .waiting) { actions.openThread(thread.id) }
        case .closed:
            words(item, sign: .stopped, under: "Closed", open: nil)
        case .starting:
            words(item, sign: .starting, under: "Starting") { actions.openSuggestion(item.id) }
        case .words:
            words(item, sign: nil, under: item.line) { actions.openSuggestion(item.id) }
        case let .box(isOn, isFaint, canTap):
            let box = ProjectTickBox(title: item.title, isOn: isOn, isFaint: isFaint) { actions.tick(card, item.id) }
                .disabled(!canTap)
                .opacity(isOn && !canTap ? 0.45 : 1)
                .accessibilityIdentifier("project.tick.\(item.id)")
            if isLarge {
                ZStack(alignment: .topLeading) {
                    words(item, sign: .idle, under: item.line, notes: true, hidesSign: true) { actions.openSuggestion(item.id) }
                    box.padding(.leading, 10).padding(.top, 8)
                }
            } else {
                HStack(alignment: .top, spacing: 0) {
                    box.padding(.leading, 3)
                    words(item, sign: nil, under: item.line, notes: true, lead: 1) { actions.openSuggestion(item.id) }
                }
            }
        }
    }

    /// The title and what stands under it; a tap opens what the lead wrote, or the thread.
    private func words(_ item: ProjectSuggestion, sign: ProjectSign?, under: String, needsYou: Bool = false, notes: Bool = false,
                       hidesSign: Bool = false, lead: CGFloat = 14, open: (() -> Void)?) -> some View {
        let failed = notes ? item.failedWords : nil
        let blocked = notes ? item.blocked.trimmedOrNil : nil
        let chevron = Image(systemName: "chevron.right").font(.footnote.weight(.semibold)).foregroundStyle(Theme.chevron).opacity(open == nil ? 0 : 1)
        return Button { open?() } label: {
            HStack(alignment: notes || sign == nil ? .top : .center, spacing: 12) {
                if let sign, !isLarge { ProjectSignView(sign: sign).frame(minWidth: 22) }
                VStack(alignment: .leading, spacing: 2) {
                    if isLarge, let sign {
                        HStack {
                            ProjectSignView(sign: sign).opacity(hidesSign ? 0 : 1)
                            Spacer(minLength: 8)
                            chevron
                        }
                        .frame(minHeight: hidesSign ? 40 : nil)
                    }
                    Text(item.title).font(.callout.weight(.semibold)).foregroundStyle(Theme.ink)
                    if !under.isEmpty {
                        Text(under)
                            .font(sign == nil || hidesSign ? .subheadline : .footnote.weight(needsYou ? .semibold : .regular))
                            .foregroundStyle(needsYou ? Theme.blockedText : Theme.muted)
                    }
                    if let blocked { Text(blocked).font(.footnote).foregroundStyle(Theme.muted) }
                    if blocked == nil, let failed { Text(failed).font(.footnote).foregroundStyle(Theme.danger) }
                }
                .multilineTextAlignment(.leading)
                .fixedSize(horizontal: false, vertical: true)
                .frame(maxWidth: .infinity, alignment: .leading)
                if !isLarge || sign == nil { chevron.padding(.top, notes || sign == nil ? 3 : 0) }
            }
            .padding(.leading, lead)
            .padding(.trailing, 14)
            .padding(.vertical, 12)
            .frame(minHeight: 44)
            .contentShape(Rectangle())
        }
        .buttonStyle(UndimmedButtonStyle())
        .disabled(open == nil)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel([item.title, under, blocked ?? failed].compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: ". "))
        .accessibilityHint(open == nil ? "" : row.threads.contains { $0.id == item.run } ? "Opens the thread" : "Opens what the lead wrote")
        .accessibilityAddTraits(open == nil ? [] : .isButton)
        .accessibilityIdentifier("project.suggestion.\(item.id)")
    }

    // MARK: - Start

    private func foot(_ start: (title: String, isOn: Bool)) -> some View {
        let layout = isLarge ? AnyLayout(VStackLayout(alignment: .leading, spacing: 8)) : AnyLayout(HStackLayout(spacing: 14))
        return layout {
            Button(row.isBusy ? "Starting…" : start.title) { actions.start(card) }
                .buttonStyle(ProjectStartStyle(isWide: isLarge))
                .disabled(!start.isOn)
                .accessibilityLabel(row.isBusy ? "Starting" : row.ticks.count == 1 ? "Start 1 thread" : row.ticks.isEmpty ? "Start" : "Start \(row.ticks.count) threads")
                .accessibilityIdentifier("project.card.start")
            if !row.note.isEmpty {
                Text(row.note)
                    .font(.footnote)
                    .foregroundStyle(Theme.muted)
                    .fixedSize(horizontal: false, vertical: true)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .accessibilityIdentifier("project.card.note")
            }
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 10)
    }
}

/// A box with a tick, 44 points for the finger.
private struct ProjectTickBox: View {
    let title: String
    let isOn: Bool
    /// It cannot be ticked now, or only in place of another.
    let isFaint: Bool
    let toggle: () -> Void
    @ScaledMetric(relativeTo: .body) private var scaled: CGFloat = 22
    /// It stays within the 44 points of its touch.
    private var side: CGFloat { min(scaled, 36) }

    var body: some View {
        let shape = RoundedRectangle(cornerRadius: 6, style: .continuous)
        Button(action: toggle) {
            ZStack {
                shape.fill(isOn ? Theme.ink : isFaint ? Theme.fill : .clear)
                shape.strokeBorder(isOn ? Theme.ink : isFaint ? Theme.outline : Theme.muted, lineWidth: 1.5)
                if isOn { Image(systemName: "checkmark").font(.system(size: side * 0.55, weight: .bold)).foregroundStyle(Theme.surface) }
            }
            .frame(width: side, height: side)
            .frame(minWidth: 44, minHeight: 44)
            .contentShape(Rectangle())
        }
        .buttonStyle(UndimmedButtonStyle())
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(title)
        .accessibilityValue(isOn ? "Ticked" : "Not ticked")
        .accessibilityHint(isOn ? "Leaves it out" : "Starts it with the others")
        .accessibilityAddTraits(isOn ? [.isButton, .isSelected] : .isButton)
    }
}

// MARK: - Live rows

/// The threads the lead started, under its words: where each of them is, now.
struct ProjectLiveRows: View {
    let live: ProjectLive
    let open: (String) -> Void
    let toggle: () -> Void
    @Environment(\.dynamicTypeSize) private var textSize

    private var isLarge: Bool { textSize.isAccessibilitySize }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            if let folded = live.folded {
                ProjectQuietLine(words: folded.words, isOpen: live.isOpen, action: toggle) { ProjectSignView(sign: folded.sign) }
                    .padding(.vertical, isLarge ? 0 : 10)
            }
            ForEach(live.shown) { row($0) }
            if live.more > 0 {
                Button(action: toggle) {
                    HStack(spacing: 10) {
                        Text("\(live.more) more").font(.subheadline).foregroundStyle(Theme.muted).padding(.leading, isLarge ? 0 : 28)
                        Spacer(minLength: 8)
                        Image(systemName: "chevron.down").font(.footnote.weight(.semibold)).foregroundStyle(Theme.chevron)
                    }
                    .frame(minHeight: 44)
                    .contentShape(Rectangle())
                }
                .buttonStyle(UndimmedButtonStyle())
                .accessibilityLabel("Show \(live.more) more threads")
                .accessibilityIdentifier("project.live.more")
            }
        }
        // The rows are 44 high for a finger; the words of the first and the last stand nearer to the text.
        .padding(.vertical, isLarge ? 0 : -10)
    }

    private func row(_ thread: ProjectThread) -> some View {
        let needsYou = thread.status == .waiting
        let state = Text(thread.shortLine).font(.footnote.weight(needsYou ? .semibold : .regular)).foregroundStyle(needsYou ? Theme.blockedText : Theme.muted)
        let chevron = Image(systemName: "chevron.right").font(.footnote.weight(.semibold)).foregroundStyle(Theme.chevron)
        return Button { open(thread.id) } label: {
            Group {
                if isLarge {
                    VStack(alignment: .leading, spacing: 4) {
                        HStack { ProjectSignView(sign: ProjectSign(thread)); Spacer(minLength: 8); chevron }
                        Text(thread.title).font(.callout.weight(.medium)).foregroundStyle(Theme.ink).fixedSize(horizontal: false, vertical: true)
                        state.fixedSize(horizontal: false, vertical: true)
                    }
                    .padding(.vertical, 8)
                } else {
                    HStack(spacing: 10) {
                        ProjectSignView(sign: ProjectSign(thread))
                        Text(thread.title).font(.callout.weight(.medium)).foregroundStyle(Theme.ink).lineLimit(1)
                            .frame(maxWidth: .infinity, alignment: .leading)
                        state.fixedSize()
                        chevron
                    }
                }
            }
            .multilineTextAlignment(.leading)
            .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
            .contentShape(Rectangle())
        }
        .buttonStyle(UndimmedButtonStyle())
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("The thread \(thread.title)")
        .accessibilityValue(thread.line)
        .accessibilityAddTraits(.isButton)
        .accessibilityIdentifier("project.live.\(thread.id)")
    }
}

// MARK: - The page of one suggestion

/// What the lead would ask of a thread, before it is one.
struct ProjectBriefSheet: View {
    let page: ProjectPageModel
    let itemID: String
    /// Closes the sheet and begins a message with these words.
    let write: (String) -> Void
    let openThread: (String) -> Void
    /// Start comes back when a start was refused.
    @State private var settling = Settling()
    @Environment(\.dynamicTypeSize) private var textSize

    var body: some View {
        let found = ProjectBrief.find(itemID, in: page.detail)
        ProjectSheetFrame(title: found?.item.title ?? "Suggested thread", id: "project.brief.\(itemID)") {
            if let (card, item) = found {
                text(card, item)
            } else {
                Text("This suggestion is not here any more.").font(.subheadline).foregroundStyle(Theme.muted)
            }
        } foot: {
            if let (card, item) = found { foot(card, item) }
        }
    }

    @ViewBuilder private func text(_ card: ProjectSuggestions, _ item: ProjectSuggestion) -> some View {
        let program = [ProjectHead.program(item.kind), item.model.trimmedOrNil].compactMap { $0 }.joined(separator: " · ")
        HStack(alignment: .firstTextBaseline, spacing: 10) {
            ProjectSignView(sign: .idle).alignmentGuide(.firstTextBaseline) { $0[.bottom] - 3 }
            (Text(ProjectBrief.suggested(card.at)).fontWeight(.medium).foregroundStyle(Theme.ink) + Text(" · \(program)").foregroundStyle(Theme.muted))
                .font(.subheadline)
        }
        .padding(.top, -18)
        .accessibilityElement(children: .combine)
        ProjectSection(title: "What the lead asks for") {
            VStack(alignment: .leading, spacing: 10) {
                ForEach(Array(item.brief.split(separator: "\n").enumerated()), id: \.offset) { Text($0.element).font(.body).foregroundStyle(Theme.ink) }
            }
            .fixedSize(horizontal: false, vertical: true)
            .textSelection(.enabled)
            .accessibilityIdentifier("project.brief.text")
        }
        if !item.points.isEmpty { ProjectSection(title: "Keep in mind") { ProjectPoints(points: item.points) } }
        if !item.files.isEmpty {
            ProjectSection(title: item.filesTitle) {
                ForEach(item.files, id: \.self) { file in
                    Label(file, systemImage: "doc").font(.footnote.monospaced()).foregroundStyle(Theme.ink)
                }
                if item.write, item.copy { copyNote }
            }
        } else if item.write, item.copy {
            copyNote
        }
    }

    private var copyNote: some View {
        Text(ProjectBrief.copyWords).font(.footnote).foregroundStyle(Theme.muted).fixedSize(horizontal: false, vertical: true)
    }

    private func foot(_ card: ProjectSuggestions, _ item: ProjectSuggestion) -> some View {
        let state = page.starts.cards[card.n] ?? .init()
        let isBusy = !state.going.isEmpty
        let closed: String? = if case let .closed(words) = page.field { words } else { nil }
        let note = item.run.isEmpty
            ? page.isShut ? "\(page.computer?.name ?? "The computer") can't be reached now." : ProjectBrief.note(card, item, says: state.says) ?? closed
            : item.by == "lead" ? "The lead started it a moment ago." : "It was started on another device a moment ago."
        let isLarge = textSize.isAccessibilitySize
        let layout = isLarge ? AnyLayout(VStackLayout(spacing: 8)) : AnyLayout(HStackLayout(spacing: 8))
        let mark = card.mark(state)
        return ProjectSheetFoot(note: note, isBad: note != nil && note == item.failedWords) {
            if !item.run.isEmpty {
                Button("Open the thread") { openThread(item.run) }
                    .buttonStyle(ProjectStartStyle())
                    .accessibilityIdentifier("project.brief.thread")
            } else if card.isOld || page.head?.archived == true {
                Button("Ask for it again") { write(item.againWords) }
                    .buttonStyle(ProjectPillStyle())
                    .disabled(closed != nil)
                    .accessibilityIdentifier("project.brief.again")
            } else {
                layout {
                    // In one column the button the page is about is on top.
                    if isLarge { start(card, item, isBusy) }
                    Button("Ask for a change") { write(item.aboutWords) }
                        .buttonStyle(ProjectPillStyle())
                        .disabled(closed != nil)
                        .accessibilityIdentifier("project.brief.change")
                    if !isLarge { start(card, item, isBusy) }
                }
            }
        }
        .allowsHitTesting(!settling.waits(for: mark))
        .settles(mark, $settling)
    }

    private func start(_ card: ProjectSuggestions, _ item: ProjectSuggestion, _ isBusy: Bool) -> some View {
        Button(isBusy ? "Starting…" : "Start this one") { page.start(card, [item.id]) }
            .buttonStyle(ProjectStartStyle())
            .disabled(isBusy || page.isShut || !ProjectBrief.canStart(card, item))
            .accessibilityIdentifier("project.brief.start")
    }
}

/// Points of a brief or a result.
struct ProjectPoints: View {
    let points: [String]
    var color = Theme.ink

    var body: some View {
        ForEach(Array(points.enumerated()), id: \.offset) { _, point in
            HStack(alignment: .firstTextBaseline, spacing: 10) {
                Text("•").accessibilityHidden(true)
                Text(point).fixedSize(horizontal: false, vertical: true).textSelection(.enabled)
            }
            .font(.subheadline)
            .foregroundStyle(color)
        }
    }
}
