import SheepdogKit
import SwiftUI

/// The open questions floating above the capsule (canvas
/// "ConversationOne"), in `QuestionOrder`. Inline, the cards themselves,
/// each question cut to three lines with "More"; compact, one bar,
/// "codex asked · Answer", that opens every card in full in a sheet.
/// `QuestionPresentation.decide` picks between them from the cards'
/// measured height and the screen's (dev/design/0010-conversation-timeline.md,
/// "When a question goes compact"). Either way the timeline keeps its
/// amber pointer row, and an answer goes through the same `answer` (the
/// ActionRunner path) as anywhere else.
struct FloatingQuestions: View {
    let cards: [ApprovalFlow.Card]
    /// The question the voice is on: its buttons keep the `approval.*`
    /// identifiers, the others are `question.<alias>.*`.
    var voiceQuestionID: String?
    /// "4 min": how long its agent has waited.
    var time: (PendingAction) -> String? = { _ in nil }
    /// The height the host's screen gives the conversation and what floats
    /// over it (`QuestionPresentation.Input.area`): measured on the host's
    /// root view, so it shrinks with the keyboard and never with the cards.
    var area: CGFloat
    /// What an agent's page has left for the card (`QuestionPresentation.Input.room`).
    var room: CGFloat?
    /// Since when the agent of a page's card waits, its place ("1 of 3") and the way to the next one.
    var since: Date?
    var place: String?
    var showNext: (() -> Void)?
    /// A card from another computer: its label (by the card's id).
    var remote: (String) -> RemoteQuestion? = { _ in nil }
    /// Talk to a computer (by id).
    var talkTo: (String) -> Void = { _ in }
    /// The ⋯ of a card, where its question can be put off.
    var later: (PendingAction) -> AnyView? = { _ in nil }
    /// The computer of the cards that `remote` does not name; nil for the current one.
    var computer: String?
    let answer: (String, [Int]) -> Void

    /// Gap between stacked cards.
    private static let spacing: CGFloat = 8

    /// Each card's natural inline height, by question id.
    @State private var heights: [String: CGFloat] = [:]
    /// The same with no line of its change, and of a card with Yes and No pinned (`PinnedAnswers.least`).
    @State private var leastHeights: [String: CGFloat] = [:]
    @State private var pinnedHeight: CGFloat = 0
    @State private var presentation: QuestionPresentation?
    @State private var contentHeight: CGFloat = 0
    /// The full question sheet, opened from the bar.
    @State private var showSheet = false
    /// Opens the report asked for in the sheet, once the sheet has closed: one is up at a time.
    @State private var afterSheet: (() -> Void)?
    @Environment(\.cardIsKept) private var isKept
    @Environment(\.reportMisread) private var reportMisread
    @Environment(\.ownWords) private var ownWords
    @Environment(\.editActions) private var editActions
    /// One pulse of the border when a pointer in the conversation is tapped.
    @State private var pulsing = false
    /// Questions already announced to VoiceOver: a change of presentation
    /// does not announce them again.
    @State private var announced: Set<String> = []
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    private var input: QuestionPresentation.Input {
        QuestionPresentation.Input(
            cardHeights: cards.map { Double(heights[$0.pending.id] ?? 0) },
            spacing: Double(Self.spacing),
            area: Double(area),
            largestText: dynamicTypeSize >= .accessibility3,
            // The keyboard makes the area small: the field must not go from under it.
            held: showSheet || ownWords?.drafts.typing == true || cards.contains { !$0.acceptsTaps },
            showsEdit: cards.contains { $0.pending.edit != nil },
            leastHeights: cards.map { card in
                let id = card.pending.id
                return Double((card.pending.edit?.head == nil ? heights[id] : leastHeights[id]) ?? 0)
            },
            room: room.map(Double.init),
            pinnedHeight: measuresPinned ? Double(pinnedHeight) : 0
        )
    }

    private var measuresPinned: Bool {
        room != nil && cards.count == 1 && dynamicTypeSize.isAccessibilitySize && !ApprovalCardView.yesAndNo(cards[0].pending, least: 2).isEmpty
    }

    /// The lines of a change give way to its answers.
    private var give: CGFloat { shown == .inline ? CGFloat(input.give) : 0 }

    /// Which cards stand here and in which state: when one is answered or closes, another can come
    /// under the finger that is still tapping, so all of them settle again.
    private var standing: SettleMark {
        SettleMark(id: cards.map { $0.pending.id + ($0.isSettled ? " settled" : "") }.joined(separator: "|"))
    }

    /// The same, and how they stand: the answers can also move because the page has more or less room.
    private var laidOut: SettleMark {
        SettleMark(id: standing.id, state: "\(shown)", lines: String(Int(give)))
    }

    private var shown: QuestionPresentation { presentation ?? .inline }

    /// The inline stack's cap: the budget, so a card that fits never
    /// scrolls; "More" or an opened command may outgrow it, and then the
    /// stack scrolls from the top.
    private var cap: CGFloat {
        max(CGFloat(input.limit), 120)
    }

    var body: some View {
        Group {
            switch shown {
            case .compact: bar
            case .pinned: if let card = cards.first { cardView(card, index: 0, questionLines: nil, pinned: .room(room ?? area)) }
            case .inline:
                stack
                    .overlay {
                        RoundedRectangle(cornerRadius: Theme.Radius.large, style: .continuous)
                            .strokeBorder(Theme.blocked, lineWidth: 3)
                            .opacity(pulsing ? 1 : 0)
                            .allowsHitTesting(false)
                    }
            }
        }
        .modifier(StandsStill(mark: laidOut))
        .frame(maxWidth: .infinity)
        .background(alignment: .top) { measuring }
        // On the container, not the bar: a change of presentation never
        // pulls the sheet out from under the user (and none happens while
        // it is open: `held`).
        .sheet(isPresented: $showSheet, onDismiss: { afterSheet?(); afterSheet = nil }) {
            sheet.modifier(StandsStill(mark: standing)).environment(\.reportMisread, reportMisread.map { report in
                { pane, computer in
                    afterSheet = { report(pane, computer) }
                    showSheet = false
                }
            })
            .environment(\.editActions, editActions?.opening { terminal in
                afterSheet = terminal
                showSheet = false
            })
        }
        .onChange(of: input, initial: true) { _, input in
            let next = QuestionPresentation.decide(input, current: presentation)
            if next != presentation { presentation = next }
        }
        .onChange(of: cards.map(\.pending.id)) { _, ids in
            heights = heights.filter { ids.contains($0.key) }
            leastHeights = leastHeights.filter { ids.contains($0.key) }
            if ids.isEmpty { showSheet = false }
        }
        .onReceive(NotificationCenter.default.publisher(for: .pulseQuestion)) { _ in
            if shown == .compact {
                showSheet = true
            } else if !reduceMotion {
                withAnimation(.easeOut(duration: 0.2)) { pulsing = true }
                withAnimation(.easeIn(duration: 0.5).delay(0.3)) { pulsing = false }
            }
        }
    }

    // MARK: - Compact

    private var barTitle: String {
        cards.count > 1 ? "\(cards.count) questions" : "\(agent(cards.first)) asked"
    }

    /// The first line of the first question (with several, who asks it).
    private var barLine: String {
        guard let first = cards.first?.pending else { return "" }
        let line = first.displaySummary.split(whereSeparator: \.isNewline).first.map(String.init) ?? first.displaySummary
        return cards.count > 1 ? "\(agent(cards.first)): \(line)" : line
    }

    /// "codex asked", the question's first line and Answer: one button that
    /// opens the sheet. Side by side, or stacked at the accessibility sizes.
    private var bar: some View {
        Button { showSheet = true } label: {
            let layout = dynamicTypeSize.isAccessibilitySize
                ? AnyLayout(VStackLayout(alignment: .leading, spacing: 10))
                : AnyLayout(HStackLayout(alignment: .center, spacing: 12))
            layout {
                VStack(alignment: .leading, spacing: 2) {
                    HStack(spacing: 7) {
                        if isKept { HollowDot() } else { Circle().fill(Theme.blocked).frame(width: 7, height: 7) }
                        Text(barTitle)
                            .font(.body.weight(.semibold))
                            .foregroundStyle(Theme.ink)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                    Text(barLine)
                        .font(.subheadline)
                        .foregroundStyle(Theme.muted)
                        .lineLimit(dynamicTypeSize.isAccessibilitySize ? 2 : 1)
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                Text("Answer")
                    .font(.body.weight(.semibold))
                    .foregroundStyle(Theme.onAccent)
                    .padding(.horizontal, 18)
                    .frame(maxWidth: dynamicTypeSize.isAccessibilitySize ? .infinity : nil, minHeight: 44)
                    .background(Capsule().fill(Color.accentColor))
                    .fixedSize(horizontal: !dynamicTypeSize.isAccessibilitySize, vertical: true)
            }
            // As the prompt field: larger it would leave nothing of the chat. And a page that shares out
            // its height must not press it flat.
            .dynamicTypeSize(...DynamicTypeSize.accessibility2)
            .fixedSize(horizontal: false, vertical: true)
            .padding(.horizontal, 14)
            .padding(.vertical, 10)
            .background(RoundedRectangle(cornerRadius: Theme.Radius.large, style: .continuous).fill(Theme.card))
            .overlay(RoundedRectangle(cornerRadius: Theme.Radius.large, style: .continuous).strokeBorder(isKept ? Theme.line : Theme.blocked, lineWidth: 1.5))
            .contentShape(RoundedRectangle(cornerRadius: Theme.Radius.large, style: .continuous))
        }
        .buttonStyle(.plain)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("\(barTitle): \(barLine). Answer.")
        .accessibilityHint("Opens the full question")
        .accessibilityAddTraits(.isButton)
        .accessibilityIdentifier("questions.answer")
        .onAppear { announce(cards) }
        .onChange(of: cards.map(\.pending.id)) { _, _ in announce(cards) }
    }

    /// Every card in full, scrolling, under a system navigation bar with
    /// Done (the card sheet's pattern, `CardSheet`).
    private var sheet: some View {
        NavigationStack {
            ScrollView {
                cardList(questionLines: nil, inSheet: true)
                    .padding(.horizontal, 16)
                    .padding(.top, 8)
                    .padding(.bottom, 24)
            }
            .scrollBounceBehavior(.basedOnSize)
            .background(Theme.surface)
            .navigationBarTitleDisplayMode(.inline)
            .navigationTitle(cards.count > 1 ? "\(cards.count) questions" : "Question")
            .toolbar {
                ToolbarItem(placement: .confirmationAction) {
                    Button("Done") { showSheet = false }
                        .fontWeight(.semibold)
                        .accessibilityIdentifier("questions.sheet.close")
                }
            }
        }
        .presentationDetents([.large])
        .presentationDragIndicator(.visible)
        .presentationContentInteraction(.resizes)
        .presentationBackground(Theme.surface)
        .accessibilityIdentifier("questions.sheet")
        // The cards in the sheet do not fly to their conversation rows.
        .environment(\.motionNamespace, nil)
    }

    // MARK: - Inline

    private var stack: some View {
        ScrollView {
            cardList(questionLines: QuestionPresentation.questionLines, inSheet: false)
                .environment(\.editGive, give)
                .padding(.vertical, 4)
                .onGeometryChange(for: CGFloat.self) { $0.size.height } action: { height in
                    // Whole points only: a sub-point wobble must not relayout.
                    let rounded = height.rounded(.up)
                    if rounded != contentHeight { contentHeight = rounded }
                }
        }
        .scrollBounceBehavior(.basedOnSize)
        .scrollIndicators(contentHeight > cap ? .visible : .hidden)
        .frame(height: min(max(contentHeight, 1), cap))
        .accessibilityIdentifier("questions.floating")
    }

    private func cardList(questionLines: Int?, inSheet: Bool) -> some View {
        VStack(spacing: Self.spacing) {
            ForEach(Array(cards.enumerated()), id: \.element.pending.id) { index, card in
                cardView(card, index: index, questionLines: questionLines)
                    // Rises from the capsule; collapses into its settled
                    // row in the conversation when answered.
                    .matchedInMotion(id: card.pending.id)
                    .transition(reduceMotion ? .opacity : .move(edge: .bottom).combined(with: .opacity))
                    .onAppear { if !inSheet { announce([card]) } }
            }
        }
    }

    private func cardView(_ card: ApprovalFlow.Card, index: Int, questionLines: Int?, pinned: PinnedAnswers? = nil) -> ApprovalCardView {
        ApprovalCardView(
            card: card,
            primary: index == 0,
            idPrefix: idPrefix(card),
            meta: meta(card, index: index),
            remote: remote(card.pending.id),
            talkTo: remote(card.pending.id).map { r in { talkTo(r.computerID) } },
            questionLines: questionLines,
            computer: computer,
            showNext: card.isSettled ? nil : showNext,
            since: since,
            pinned: pinned,
            accessory: card.isSettled ? nil : later(card.pending),
            answer: { answer(card.pending.id, $0) }
        )
    }

    /// The inline cards, laid out off screen at this width and text size
    /// whatever is showing, so the decision has their natural height in
    /// both presentations. Hidden from VoiceOver, taps and UI tests.
    private var measuring: some View {
        VStack(spacing: Self.spacing) {
            ForEach(Array(cards.enumerated()), id: \.element.pending.id) { index, card in
                cardView(card, index: index, questionLines: QuestionPresentation.questionLines)
                    .onGeometryChange(for: CGFloat.self) { $0.size.height.rounded(.up) } action: { height in
                        if heights[card.pending.id] != height { heights[card.pending.id] = height }
                    }
                    .background(alignment: .top) { measuringLeast(card, index: index) }
            }
        }
        .fixedSize(horizontal: false, vertical: true)
        .hidden()
        .allowsHitTesting(false)
        .accessibilityHidden(true)
    }

    /// The card with the fewest lines of its change, and with Yes and No pinned, each only where it can come.
    private func measuringLeast(_ card: ApprovalFlow.Card, index: Int) -> some View {
        ZStack(alignment: .top) {
            if card.pending.edit?.head != nil {
                cardView(card, index: index, questionLines: QuestionPresentation.questionLines)
                    .environment(\.editGive, .infinity)
                    .fixedSize(horizontal: false, vertical: true)
                    .onGeometryChange(for: CGFloat.self) { $0.size.height.rounded(.up) } action: { leastHeights[card.pending.id] = $0 }
            }
            if measuresPinned {
                cardView(card, index: index, questionLines: nil, pinned: .least)
                    .fixedSize(horizontal: false, vertical: true)
                    .onGeometryChange(for: CGFloat.self) { $0.size.height.rounded(.up) } action: { pinnedHeight = $0 }
            }
        }
    }

    // MARK: - Helpers

    private func agent(_ card: ApprovalFlow.Card?) -> String {
        guard let name = card?.pending.agent, !name.isEmpty else { return "An agent" }
        return name
    }

    /// "codex needs your answer. <question>", once per question.
    private func announce(_ cards: [ApprovalFlow.Card]) {
        for card in cards where !announced.contains(card.pending.id) {
            announced.insert(card.pending.id)
            AccessibilityNotification.Announcement("\(agent(card)) needs your answer. \(card.pending.displaySummary)").post()
        }
    }

    private func idPrefix(_ card: ApprovalFlow.Card) -> String {
        if card.pending.id == voiceQuestionID { return "approval" }
        if let r = remote(card.pending.id) { return "question.\(r.computerID).\(r.pending.agent ?? r.pending.paneID)" }
        return "question.\(card.pending.agent ?? card.pending.paneID)"
    }

    /// "4 min · 1 of 2".
    private func meta(_ card: ApprovalFlow.Card, index: Int) -> String? {
        let parts = [time(card.pending), cards.count > 1 ? "\(index + 1) of \(cards.count)" : place].compactMap { $0 }
        return parts.isEmpty ? nil : parts.joined(separator: " · ")
    }
}
