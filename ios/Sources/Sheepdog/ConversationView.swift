import SheepdogKit
import SwiftUI

/// The conversation: the user on the right and the voice on the left in
/// bubbles, what agents did as full-width ledger lines, the open question as
/// a one-line pointer to the card floating above the capsule, and quiet
/// dividers for days and restarts. The history loaded from the daemon (or
/// the cache) sits above this session's live bubbles; pulling down at the
/// top loads the page before it. How each row looks is in
/// ConversationRows.swift and ConversationRowStyle.swift.
struct ConversationView: View {
    let rows: [TimelineRow]
    let voiceName: String
    var canLoadOlder = false
    var loadingOlder = false
    /// The questions floating above the capsule, still open.
    var openPendingIDs: Set<String> = []
    /// Rows that fold to a one-line pointer while their question is
    /// pinned on the approval card (`QuestionFocus`).
    var pointerIDs: Set<String> = []
    var loadOlder: () async -> Void = {}
    /// Changes when the user typed something: follow the conversation
    /// to its end even if it was scrolled up (the keyboard shrinks it).
    var followToken = 0
    /// The empty conversation's example questions.
    var ask: ((String) -> Void)?
    /// The computer has no voice: the empty conversation invites no talking.
    var noVoice = false
    var canAddVoice = false
    /// A typed question gets an answer here.
    var canAsk = true
    /// Settings ▸ Health ▸ Show technical events: every row, ungrouped,
    /// with its exact time.
    var showTechnical = false
    /// Sends a tapped suggested reply; nil where nothing can be sent (the
    /// options are plain text then).
    var replySender: SuggestedReplySender?
    /// The computer whose conversation this is.
    var computer = ""
    /// A typed line is on its way: the options wait for it.
    var sendingTyped = false
    /// How long the list has to have messages and no row on screen before
    /// that counts as a blank page, not a layout on its way.
    var blankAfter: Duration = .seconds(3)
    var onBlank: () -> Void = { BlankConversationLog.record(version: Bundle.appVersion) }
    /// Asked when the wait ends, and of the app: a list hosted outside a
    /// SwiftUI scene is never told by `scenePhase` that it is active.
    var inFront: () -> Bool = { UIApplication.shared.applicationState == .active }

    @State private var onScreen = RowsOnScreen()
    @State private var noRowOnScreen = true
    @Environment(\.scenePhase) private var scenePhase

    @State private var atBottom = true
    /// The Conversation's semantic scroll position. Unlike an imperative
    /// `ScrollViewProxy` call in `onAppear`, SwiftUI applies this in the
    /// same layout pass as the lazy rows, so a returning pane cannot resolve
    /// "bottom" against a stale, not-yet-laid-out content size.
    @State private var scrollPosition = ScrollPosition(edge: .bottom)
    /// The list's own height on screen.
    @State private var visibleHeight: CGFloat = 1000
    @State private var lastSeenID: String?
    /// The rows there were when an earlier page came in, until the list is
    /// back at the first of them.
    @State private var rowsToKeep: Set<String> = []
    @State private var scrolling = false
    @State private var nearTop = false
    /// The "N agent updates" rows the user opened, by their id.
    @State private var openGroups: Set<String> = []
    /// When "Catch me up" was tapped, until the voice starts answering.
    @State private var catchingUp: Date?
    @Environment(\.horizontalSizeClass) private var sizeClass

    /// How long "Asking…" waits for the voice before it gives up.
    private static let catchUpTimeout: Duration = .seconds(20)

    /// The list as drawn: without the plumbing unless asked for, the
    /// neighbours' decisions applied, runs of updates folded. The technical
    /// view is every row, ungrouped.
    private var layout: ConversationLayout {
        ConversationTimeline.layout(rows, showTechnical: showTechnical, keepVisible: pointerIDs)
    }

    private func hasContent(_ display: [ConversationDisplayRow]) -> Bool {
        display.contains { if case .row(.day) = $0 { return false } else { return true } }
    }

    private func startsWithDay(_ display: [ConversationDisplayRow]) -> Bool {
        if case .row(.day)? = display.first { return true }
        return false
    }

    var body: some View {
        let layout = layout
        // One pointer per question: the push and the voice's restatement
        // fold into the approval's.
        let pointers = showTechnical ? [:] : QuestionFocus.pointerLines(rows: rows, pointerIDs: pointerIDs)
        let display = layout.rows.filter { row in
            guard !showTechnical, case let .row(r) = row, pointerIDs.contains(r.id) else { return true }
            return pointers[r.id] != nil
        }
        let positions = showTechnical ? [:] : ConversationTimeline.ledgerPositions(display, excluding: pointerIDs)
        let gaps = Self.gaps(display, positions: positions, technical: showTechnical)
        // A list at rest and tall enough to hold a row, with messages to
        // show and none of them on screen.
        let blank = noRowOnScreen && hasContent(display) && !scrolling && visibleHeight > 160
        ScrollViewReader { proxy in
            ScrollView {
                VStack(spacing: 0) {
                    if canLoadOlder {
                        OlderButton(loading: loadingOlder) {
                            Task { await loadKeepingPosition() }
                        }
                    }
                    // Not in the lazy stack: that one guesses the height of
                    // the rows it has not drawn from the views it has, and
                    // this one is several rows tall. The first history then
                    // got a list much taller than its rows, scrolled to an
                    // end where nothing is drawn.
                    if !hasContent(layout.rows) {
                        EmptyConversation(voiceName: voiceName, ask: canAsk ? ask : nil, noVoice: noVoice, canAddVoice: canAddVoice)
                            .padding(.top, 60)
                    }
                    LazyVStack(spacing: 0) {
                        // Runs of the agents' updates fold into one "N agent
                        // updates" row; what was said stays in the open.
                        // A day heading is one of the rows: with the rows in
                        // a list per day, a history over several days could
                        // end in a blank page, likely because the lazy stack
                        // guessed the height of the days it had not drawn wrong.
                        // Each row is one view (a stack, not a group), so the
                        // lazy stack need not look into the rows it does not
                        // draw: with 1000 rows it opens in half the time.
                        ForEach(display) { row in
                            VStack(spacing: 0) {
                                if case let .row(.day(date)) = row {
                                    DayDivider(date: date)
                                        .padding(.top, row.id == display.first?.id ? 0 : 8)
                                } else {
                                    rowView(row, layout: layout, pointers: pointers)
                                        .environment(\.ledgerPosition, positions[row.id] ?? .single)
                                        .padding(.top, gaps[row.id] ?? 0)
                                }
                            }
                            // A hundredth: a row far taller than the screen
                            // never shows much of itself.
                            .onScrollVisibilityChange(threshold: 0.01) { rowVisible(row.id, $0) }
                            .onDisappear { rowVisible(row.id, false) }
                        }
                        Color.clear
                            .frame(height: 1)
                            .id(Self.bottomAnchor)
                            // Folded into the sentinel rather than a separate
                            // `.onChange(of: atBottom)`: a relayout burst (a
                            // connect, or a sheet dismissing) can make this view
                            // appear and disappear within one frame, and a Bool
                            // `onChange` firing twice in that frame is a
                            // reproducible SwiftUI "action tried to update
                            // multiple times per frame" fault that hangs the
                            // main thread on this iOS build. The write is
                            // pushed to the next run-loop turn, not made
                            // in-line, because `onAppear`/`onDisappear` firing
                            // *during* the same relayout that triggered them
                            // (a taller, more-often-full-height conversation
                            // makes that common) re-enters SwiftUI's update
                            // while it is still settling and reproduced as an
                            // indefinite main-thread hang with a longer history.
                            .onAppear {
                                DispatchQueue.main.async {
                                    atBottom = true
                                    lastSeenID = layout.rows.last?.id
                                }
                            }
                            .onDisappear {
                                DispatchQueue.main.async { atBottom = false }
                            }
                    }
                }
                // The iPad reads in a column, not edge to edge.
                .frame(maxWidth: sizeClass == .regular ? 680 : .infinity)
                .frame(maxWidth: .infinity)
                .padding(.horizontal, 16)
                // The first day heading already includes the 12 pt top margin
                // via `DayDivider.topInset`, so only add top padding when the
                // list does not start with a day heading.
                .padding(.top, startsWithDay(display) ? 0 : 12)
                .padding(.bottom, 12)
            }
            // Which reply's options are live, from the whole timeline (a
            // reply folded into Details is not a drawn row).
            .environment(\.suggestedReplies, replySender.map { sender in
                SuggestedReplyContext(
                    replies: ConversationTimeline.suggestedReplies(rows), tap: sender.tap(on: computer),
                    busy: sendingTyped, computer: computer, sender: sender
                )
            })
            .onChange(of: "none \(noRowOnScreen) ids \(onScreen.count) content \(hasContent(display)) scrolling \(scrolling) height \(Int(visibleHeight)) blank \(blank) phase \(scenePhase)", initial: true) { _, s in
                print("BLANKDIAG rows \(rows.count) " + s)
            }
            // Cancelled when a row shows up or the list goes away, and the
            // wait starts over when the app comes back to the front.
            .task(id: [blank, scenePhase == .active]) {
                guard blank else { return }
                print("BLANKDIAG wait starts")
                try? await Task.sleep(for: blankAfter)
                print("BLANKDIAG wait ends cancelled \(Task.isCancelled) front \(inFront())")
                if !Task.isCancelled, inFront(), onScreen.takeBlank() { onBlank() }
            }
            .defaultScrollAnchor(.bottom)
            .scrollPosition($scrollPosition, anchor: .bottom)
            .onAppear {
                // A pane switch tears the lazy stack down and inserts it
                // again. Restore the latest row without relying on the
                // previous UIScrollView offset.
                scrollPosition.scrollTo(edge: .bottom)
            }
            .onGeometryChange(for: CGFloat.self) { $0.size.height } action: { h in
                let rounded = h.rounded()
                if rounded != visibleHeight { visibleHeight = rounded }
            }
            .refreshable {
                // Pulling down at the top is "show me what came before".
                guard canLoadOlder else { return }
                // In a task of its own: SwiftUI can cancel this one while the
                // page is on its way, and then nothing loads.
                await Task { await loadKeepingPosition() }.value
            }
            .overlay(alignment: .bottom) {
                // Not when the list is a sliver (keyboard and question up):
                // the pill would sit on the agent strip.
                if !atBottom, visibleHeight > 160, let newest = layout.rows.last?.id, newest != lastSeenID {
                    Button {
                        withAnimation { scrollPosition.scrollTo(edge: .bottom) }
                    } label: {
                        Label("Jump to latest", systemImage: "arrow.down")
                            .font(.footnote.weight(.semibold))
                            .foregroundStyle(Theme.ink)
                            .padding(.horizontal, 14)
                            .frame(minHeight: 36)
                            .floatingPill()
                            .frame(minHeight: 44)
                            .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .padding(.bottom, 6)
                    .transition(.move(edge: .bottom).combined(with: .opacity))
                }
            }
            .overlay(alignment: .top) {
                if showTechnical {
                    TechnicalEventsTag()
                        .padding(.top, 8)
                }
            }
            // One handler, not two:`layout.rows.last?.id` and `layout.rows.last` change
            // together on every new message, and two separate `onChange`s
            // each calling `proxy.scrollTo` inside the same SwiftUI
            // transaction — cheap on a short list — became a reliable
            // main-thread hang once the conversation was long enough (seen
            // while testing this bar with a pre-populated history).
            .onChange(of: layout.rows.last) { previous, newest in
                guard atBottom else { return }
                if let id = newest?.id, id != lastSeenID { lastSeenID = id }
                // Only for a row that joins the ones on screen: an animated
                // scroll that starts before a whole history is laid out
                // stops short of the end or past it.
                let joins = previous != nil && layout.rows.suffix(2).contains { $0.id == previous?.id }
                withAnimation(joins ? Theme.ease : nil) {
                    scrollPosition.scrollTo(edge: .bottom)
                }
            }
            // Not right after the page is loaded: the list does not have the
            // new rows yet. And not under a finger or while the pull springs
            // back, which would take the list to the top again.
            .onChange(of: rowsToKeep) { _, _ in keepPlace(in: layout, proxy) }
            .onScrollPhaseChange { _, phase in
                scrolling = phase != .idle
                keepPlace(in: layout, proxy)
            }
            // The button, a day heading and the start of the first row.
            .onScrollGeometryChange(for: Bool.self) { $0.contentOffset.y + $0.contentInsets.top < 120 } action: { _, near in
                nearTop = near
            }
            .onChange(of: followToken) { _, _ in
                atBottom = true
                withAnimation(Theme.ease) {
                    scrollPosition.scrollTo(edge: .bottom)
                }
            }
            .onChange(of: openPendingIDs) { _, _ in
                // The pinned card appearing or leaving resizes the list:
                // keep the newest message, the one it is about, in view.
                Task { @MainActor in
                    try? await Task.sleep(nanoseconds: 350_000_000)
                    withAnimation(Theme.ease) {
                        scrollPosition.scrollTo(edge: .bottom)
                    }
                }
            }
            // "Catch me up" is answered when the voice (or the
            // orchestrator) says something after the tap.
            .onChange(of: rows.last?.id) { _, _ in
                if let since = catchingUp, ConversationTimeline.voiceAnswered(rows, since: since) { catchingUp = nil }
            }
            .task(id: catchingUp) {
                guard let since = catchingUp else { return }
                try? await Task.sleep(for: Self.catchUpTimeout)
                if catchingUp == since { catchingUp = nil }
            }
        }
    }

    private func rowVisible(_ id: String, _ visible: Bool) {
        onScreen.set(id, visible: visible)
        if noRowOnScreen != onScreen.isEmpty { noRowOnScreen = onScreen.isEmpty }
    }

    /// One row, drawn by its kind.
    @ViewBuilder
    private func rowView(_ display: ConversationDisplayRow, layout: ConversationLayout, pointers: [String: String]) -> some View {
        switch display {
        case let .row(row):
            if showTechnical {
                TechnicalRow(row: row, voiceName: voiceName, openPendingIDs: openPendingIDs)
            } else if let agent = pointers[row.id] {
                QuestionPointer(agent: agent)
            } else {
                RowView(row: row, voiceName: voiceName, openPendingIDs: openPendingIDs, attached: layout.attached[row.id] ?? [])
            }
        case let .updates(id, members):
            UpdatesGroup(
                rows: members,
                isOpen: openGroups.contains(id),
                voiceName: voiceName,
                openPendingIDs: openPendingIDs,
                catchMeUp: ask.map { send in { text in startCatchUp(text, send: send) } },
                asking: catchingUp != nil
            ) {
                withAnimation(Theme.ease) {
                    if openGroups.contains(id) { openGroups.remove(id) } else { openGroups.insert(id) }
                }
            }
        }
    }

    /// The space above each row, by its id.
    private static func gaps(_ rows: [ConversationDisplayRow], positions: [String: LedgerPosition], technical: Bool) -> [String: CGFloat] {
        var out: [String: CGFloat] = [:]
        for (previous, row) in zip(rows, rows.dropFirst()) {
            let joined = positions[previous.id]?.joinsBelow == true && positions[row.id]?.joinsAbove == true
            out[row.id] = ConversationTimeline.gap(from: previous, to: row, joined: joined, technical: technical)
        }
        return out
    }

    private func startCatchUp(_ text: String, send: (String) -> Void) {
        guard catchingUp == nil else { return }
        catchingUp = Date()
        send(text)
    }

    /// Loads the older page and puts the row that was at the top back at
    /// the top, so the conversation does not jump under the thumb.
    private func loadKeepingPosition() async {
        let known = layout.timelineIDs
        await loadOlder()
        rowsToKeep = known
    }

    private func keepPlace(in layout: ConversationLayout, _ proxy: ScrollViewProxy) {
        guard !scrolling, !rowsToKeep.isEmpty else { return }
        // Not for a reader who has left the first row in the meantime.
        if nearTop, let row = layout.firstRow(holding: rowsToKeep) { proxy.scrollTo(row, anchor: .top) }
        rowsToKeep = []
    }

    private static let bottomAnchor = "conversation.bottom"
}

/// "Earlier conversation" at the top of the list: the tappable twin of
/// pull-to-load, for VoiceOver and for anyone who does not pull.
private struct OlderButton: View {
    let loading: Bool
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack(spacing: 6) {
                if loading {
                    ProgressView().controlSize(.small)
                } else {
                    Image(systemName: "arrow.up.circle")
                }
                Text(loading ? "Loading…" : "Earlier conversation")
            }
            .font(.footnote.weight(.medium))
            .foregroundStyle(Theme.muted)
            .frame(maxWidth: .infinity, minHeight: 44)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .disabled(loading)
        .accessibilityIdentifier("conversation.older")
    }
}

/// One row of the timeline.
struct RowView: View {
    let row: TimelineRow
    let voiceName: String
    let openPendingIDs: Set<String>
    /// The rows folded into this one (`ConversationLayout.attached`): the
    /// orchestrator's replies under the voice's bubble, the push and the
    /// voice's restatement under a settled question.
    var attached: [TimelineRow] = []
    /// The technical view: every row as the daemon sent it, nothing
    /// shortened.
    var technical = false

    var body: some View {
        switch row {
        case let .day(date):
            DayDivider(date: date, topInset: 0)
        case let .divider(item, title):
            NoticeDivider(title: title, symbol: DaemonNotice(item).symbol)
        case let .item(item):
            switch item.kind {
            case .shepherd:
                SpeechBubble(text: item.text, isShepherd: true, isFinal: true, voiceName: voiceName, typed: item.via == "typed", at: item.ts)
            case .dog:
                SpeechBubble(text: item.text, isShepherd: false, isFinal: true, voiceName: voiceName, written: item.isWritten, at: item.ts)
                    .detailsUnder(attached, voiceName: voiceName)
            case .push:
                SystemCard(text: item.text, kind: .push(needsUser: item.needsUser), voiceName: voiceName, at: item.ts)
            case .approval:
                if item.approvalOutcome != nil, !technical {
                    SettledQuestionLine(item: item, said: attached, voiceName: voiceName, openPendingIDs: openPendingIDs)
                } else {
                    ApprovalItemCard(item: item, isPinned: item.pendingID.map { openPendingIDs.contains($0) } ?? false)
                }
            case .card:
                CardRow(card: item.card, text: item.text, at: item.card?.at ?? item.ts)
            case .notice, .unknown:
                NoticeDivider(title: item.text, symbol: DaemonNotice(item).symbol)
            }
        case let .live(bubble):
            BubbleView(bubble: bubble, voiceName: voiceName, attached: attached, technical: technical)
        case let .brain(reply, compact):
            // The technical view never folds a reply into its bubble.
            BrainReplyCard(reply: reply, compact: compact && !technical, voiceName: voiceName)
        case let .held(push):
            if technical {
                HeldPushCard(push: push)
            } else {
                MissedPushRow(push: push)
            }
        case let .card(card):
            CardRow(card: card, text: card.displayTitle, at: card.at ?? Date())
        }
    }
}

/// The per-phone switch in Settings ▸ Health (`@AppStorage`).
enum TechnicalEvents {
    static let key = "showTechnicalEvents"
}

/// "Technical events shown": on top of the conversation while the switch
/// is on, so a screenshot explains itself.
private struct TechnicalEventsTag: View {
    var body: some View {
        Label("Technical events shown · long press copies JSON", systemImage: TimelineCategory.system.symbol)
            .font(.caption.weight(.semibold))
            .foregroundStyle(Theme.muted)
            .multilineTextAlignment(.leading)
            .padding(.horizontal, 11)
            .padding(.vertical, 5)
            .floatingPill()
            .padding(.horizontal, 16)
            .accessibilityElement(children: .combine)
            .accessibilityIdentifier("conversation.technicalTag")
    }
}

/// A row in the technical view: a 62 pt gutter with the exact time and the
/// category's code, then the row (plumbing monospaced and muted). A long
/// press copies the row's raw JSON.
struct TechnicalRow: View {
    let row: TimelineRow
    let voiceName: String
    let openPendingIDs: Set<String>

    @ScaledMetric(relativeTo: .caption2) private var gutter: CGFloat = 62

    private static let timeFormatter: DateFormatter = {
        let f = DateFormatter()
        f.dateFormat = "HH:mm:ss"
        return f
    }()

    /// A card this phone has no time for has none.
    private var time: String { row.date == .distantFuture ? "" : Self.timeFormatter.string(from: row.date) }

    @ViewBuilder
    private var content: some View {
        switch row {
        case .day:
            RowView(row: row, voiceName: voiceName, openPendingIDs: openPendingIDs, technical: true)
        case let .divider(item, _):
            // The daemon's own words, not the divider's tidied title.
            let notice = DaemonNotice(item)
            if row.category == .system {
                PlumbingLine(text: item.text, symbol: notice.symbol ?? "gearshape")
            } else {
                NoticeDivider(title: item.text, symbol: notice.symbol)
            }
        default:
            RowView(row: row, voiceName: voiceName, openPendingIDs: openPendingIDs, technical: true)
        }
    }

    private var gutterView: some View {
        VStack(alignment: .trailing, spacing: 2) {
            Text(time).font(.caption2.monospacedDigit())
            Text(row.category.code)
                .font(.system(size: 9.5, weight: .semibold, design: .monospaced))
                .padding(.horizontal, 4)
                .overlay(RoundedRectangle(cornerRadius: 4, style: .continuous).strokeBorder(Theme.line, lineWidth: 1))
        }
        .foregroundStyle(Theme.muted)
        .padding(.top, 3)
        .padding(.trailing, 8)
        .frame(width: gutter, alignment: .trailing)
        .overlay(alignment: .trailing) { Rectangle().fill(Theme.line).frame(width: 1) }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(time.isEmpty ? row.category.title : "\(time), \(row.category.title)")
    }

    var body: some View {
        Group {
            if case .day = row {
                content
            } else {
                HStack(alignment: .top, spacing: 8) {
                    gutterView
                    content.frame(maxWidth: .infinity, alignment: .leading)
                }
            }
        }
        .contentShape(Rectangle())
        .contextMenu {
            Button("Copy raw JSON", systemImage: "doc.on.doc") { copy() }
        }
        .accessibilityAction(named: "Copy raw JSON") { copy() }
    }

    private func copy() {
        UIPasteboard.general.string = row.rawJSON
    }
}
