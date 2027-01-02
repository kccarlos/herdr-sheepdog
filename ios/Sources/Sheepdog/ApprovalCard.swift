import SheepdogKit
import SwiftUI

/// A worker's question: who is asking, the summary, the command (three
/// lines, tap for all) and the agent's options as full-width rows (label,
/// then its description; the agent's recommendation as a tag). Floating
/// above the capsule on the Conversation, in the question sheet, or inside
/// the agent's card on the Agents page (`embedded`).
///
/// No option is filled: all look the same until one is tapped, so none
/// reads as already chosen. A question that takes several answers
/// (`PendingAction.button`) has a box on each row and sends nothing before
/// its button. The screen's first question (`primary`) has
/// the amber border; the others a plain one.
struct ApprovalCardView: View {
    let card: ApprovalFlow.Card
    /// Inside an Agents card, which draws the frame and the name.
    var embedded = false
    var primary = true
    /// Identifier prefix: `approval` for the voice's question, else
    /// `question.<alias>`.
    var idPrefix = "approval"
    /// The header's right side: "4 min · 1 of 2".
    var meta: String?
    /// A question from another computer (several computers only): the
    /// card says where it is and that a tap answers there.
    var remote: RemoteQuestion?
    /// Talk to that computer.
    var talkTo: (() -> Void)?
    /// How many lines of the question show before a fade and "More"; nil
    /// for all of it (the sheet, the Agents page).
    var questionLines: Int?
    var coordinatorHint: String?
    /// The computer the asking agent runs on; nil for the current one.
    var computer: String?
    /// In a project: the name opens the thread, or the project, and the meta shows the next question
    /// without an answer to this one.
    var openAsker: (() -> Void)?
    /// What VoiceOver calls the name then: "Open the thread New header".
    var askerLabel: String?
    var showNext: (() -> Void)?
    /// Since when it has waited: the header says how long, before `meta`.
    var since: Date?
    /// Yes and No stand still under the question, which scrolls.
    var pinned: PinnedAnswers?
    /// Buttons at the end of the header's line (a question over a call).
    var accessory: AnyView?
    /// The index of the option tapped, or of every option ticked.
    let answer: ([Int]) -> Void

    /// What the user ticked here, by question: the next question of a form can
    /// take this card's place. Until then the terminal's own ticks show.
    @State private var ticks: [String: Set<Int>] = [:]
    @State private var commandExpanded = false
    @State private var questionExpanded = false
    /// The question's height cut to `questionLines`, and in full: "More"
    /// shows only when they differ.
    @State private var questionShown: CGFloat = 0
    @State private var questionFull: CGFloat = 0
    @State private var pinnedTop: CGFloat = 0
    @State private var pinnedFoot: CGFloat = 0
    /// The changed lines that do not stand in the card.
    @State private var linesLeft: Int?
    @ScaledMetric(relativeTo: .body) private var fadeHeight: CGFloat = 22
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Environment(\.ownWords) private var ownWords
    @Environment(\.answersWait) private var answersWait
    @Environment(\.cardIsKept) private var isKept
    @Environment(\.callCard) private var call
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    /// Whether what stands here has stood for half a second: a question can come
    /// up, or its change can, under a finger that was on its way to another button.
    @State private var settling = Settling()
    /// The whole change, when it is open, and what comes after it closed.
    @State private var full: EditPage?
    @State private var afterFull: (() -> Void)?
    @Environment(\.editActions) private var editActions

    private var pending: PendingAction { card.pending }
    private var factory: FactoryAskCardPresentation? { FactoryAskCardPresentation(pending) }
    private var usesParentSurface: Bool { embedded && coordinatorHint != nil }
    private var agent: String { factory?.name ?? (pending.agent?.isEmpty == false ? pending.agent! : "An agent") }
    private var questionCut: Bool { questionLines != nil && !questionExpanded && questionFull > questionShown + 1 }

    var body: some View {
        Group {
            if let pinned, !pinnedPair.isEmpty {
                pinnedParts(pinned)
            } else {
                VStack(alignment: .leading, spacing: 10) {
                    heading
                    question
                    notes
                    about
                    phaseView
                    foot
                }
            }
        }
        .padding(.horizontal, embedded ? 12 : 14)
        .padding(.top, usesParentSurface ? 0 : 12)
        .padding(.bottom, embedded ? 12 : 14)
        .background(
            RoundedRectangle(cornerRadius: embedded ? 12 : Theme.Radius.large, style: .continuous)
                .fill(usesParentSurface ? Color.clear : (embedded ? Theme.accentSoft : Theme.card))
                .shadow(color: .black.opacity(embedded ? 0 : 0.12), radius: 12, y: 8)
        )
        .overlay {
            if !embedded {
                RoundedRectangle(cornerRadius: Theme.Radius.large, style: .continuous)
                    .strokeBorder(borderTint, lineWidth: primary ? 1.5 : 1)
            }
        }
        .settles(SettleMark(pending), $settling)
        // It is about this change: another one, or an answer, closes it.
        .onChange(of: SettleMark(pending)) { _, _ in full = nil }
        .onChange(of: card.isSettled) { _, settled in if settled { full = nil } }
        .fullScreenCover(item: $full, onDismiss: { afterFull?(); afterFull = nil }) { page in
            EditFullView(
                card: card, page: page, load: editActions?.load, close: { full = nil },
                openTerminal: editActions.map { actions in
                    {
                        afterFull = { actions.terminal(pending.paneID, remote?.computerID ?? computer) }
                        full = nil
                    }
                },
                answer: answer
            )
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(Text(factory?.accessibilityLabel ?? ""), isEnabled: factory != nil)
        .accessibilityIdentifier("\(idPrefix).card")
    }

    // MARK: - The parts

    /// Where it is, who asks and since when.
    @ViewBuilder private var heading: some View {
        if let remote, !embedded {
            Label(remote.label, systemImage: "desktopcomputer")
                .font(.caption.weight(.semibold))
                .foregroundStyle(Theme.muted)
                .fixedSize(horizontal: false, vertical: true)
                .accessibilityLabel("On \(remote.label)")
                .accessibilityIdentifier("computerLabel.question.\(remote.computerID)")
        }
        if !embedded {
            HStack(spacing: 4) {
                if let factory {
                    // Re-evaluated twice a minute, so "4 min" keeps up on its own.
                    TimelineView(.periodic(from: .now, by: 30)) { context in
                        let age = pending.createdAt.map { Agent.duration(DemoClock.shifted(context.date).timeIntervalSince($0)) }
                        header([factory.about, meta ?? age].compactMap { $0 }.joined(separator: " · ").trimmedOrNil)
                    }
                } else if let since, !card.isSettled {
                    TimelineView(.periodic(from: .now, by: 30)) { context in
                        headerLine([Agent.duration(DemoClock.shifted(context.date).timeIntervalSince(since)), meta].compactMap { $0 }.joined(separator: " · "))
                    }
                } else {
                    headerLine(meta)
                }
                if let accessory { accessory }
            }
        }
    }

    private func headerLine(_ meta: String?) -> some View {
        Group {
            if openAsker != nil || showNext != nil {
                ProjectCardHeader(name: agent, meta: meta, open: openAsker, openLabel: askerLabel, next: showNext)
            } else {
                header(meta)
            }
        }
    }

    /// What is to be known before the answer: nothing was sent, or a call does not answer it.
    @ViewBuilder private var notes: some View {
        if isChanged {
            Text("\(Text("Nothing was sent.").fontWeight(.semibold)) \(EditWords.changedRest)")
                .font(.subheadline)
                .foregroundStyle(Theme.ink)
                .fixedSize(horizontal: false, vertical: true)
                .accessibilityIdentifier("\(idPrefix).notSent")
        }
        if let callLine, !card.isSettled {
            Text(callLine)
                .font(.subheadline)
                .foregroundStyle(Theme.ink)
                .fixedSize(horizontal: false, vertical: true)
                .accessibilityIdentifier("\(idPrefix).callLine")
        }
    }

    /// The change or the command it is about.
    @ViewBuilder private var about: some View {
        if let edit = pending.edit {
            EditPreview(question: pending, edit: edit, idPrefix: idPrefix, openTerminal: lookInTerminal, hidden: pinned == nil ? nil : { linesLeft = $0 }) { index in
                full = EditPage(file: index)
            }
        } else if let command = factory == nil ? pending.command?.trimmingCharacters(in: .whitespacesAndNewlines) : factory?.command,
           !command.isEmpty {
            // Up to three lines, never cut in the middle (where the
            // dangerous part of a command usually is); a tap shows all.
            Button {
                withAnimation(Theme.ease) { commandExpanded.toggle() }
            } label: {
                Text(command)
                    .font(.subheadline.monospaced())
                    .foregroundStyle(Theme.ink)
                    .multilineTextAlignment(.leading)
                    .lineLimit(commandExpanded || showsWholeCommand ? nil : 3)
                    .truncationMode(.tail)
                    .fixedSize(horizontal: false, vertical: true)
                    .padding(.horizontal, 10)
                    .padding(.vertical, 7)
                    .frame(maxWidth: .infinity, minHeight: 32, alignment: .leading)
                    .background(Theme.fill, in: RoundedRectangle(cornerRadius: Theme.Radius.small, style: .continuous))
            }
            .buttonStyle(.plain)
            .accessibilityLabel("Command: \(command)")
            .accessibilityHint(commandExpanded || showsWholeCommand ? "" : "Shows the whole command")
            .accessibilityIdentifier("\(idPrefix).command")
        }
    }

    @ViewBuilder private var foot: some View {
        if let footer = factory?.overrideFooter ?? coordinatorHint, !card.isSettled {
            Text(footer).font(.footnote).foregroundStyle(Theme.muted)
        }
        if let remote, !card.isSettled {
            remoteFooter(remote)
        }
        if factory == nil, !card.isSettled {
            MisreadButton(paneID: pending.paneID, computer: remote?.computerID ?? computer, identifier: "\(idPrefix).misread")
        }
    }

    // MARK: - Yes and No under a question that scrolls

    /// At the accessibility sizes on an agent's page (boards "LargeKeysAsk", "LargeEdit"): the page
    /// names the agent, so the card begins with the question. Yes and No stand still under it, and
    /// over them the way to the hidden lines of a change. A longer answer stands after what it is about.
    @ViewBuilder private func pinnedParts(_ pinned: PinnedAnswers) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            switch pinned {
            case .least:
                // What has to be in view with Yes and No.
                questionText(pinnedQuestion)
                notes
                if let edit = pending.edit {
                    // The lines and the other files scroll; why there is nothing to see does not.
                    if edit.files.count > 1, let first = edit.files.first {
                        EditFileHeader(path: first.path, file: first, opens: true)
                    } else if hiddenLines == nil {
                        EditPreview(question: pending, edit: edit, idPrefix: idPrefix, openTerminal: nil) { _ in }
                    }
                } else {
                    about
                }
            case let .room(room):
                // The card's own 12 and 14 points, and the 10 between the two.
                let most = max(room - pinnedFoot - 36, 0)
                ScrollView {
                    VStack(alignment: .leading, spacing: 10) {
                        questionText(pinnedQuestion).accessibilityIdentifier("\(idPrefix).summary")
                        notes
                        about
                        answers(besides: pinnedPair)
                        failure
                        foot
                    }
                    .onGeometryChange(for: CGFloat.self) { $0.size.height.rounded(.up) } action: { pinnedTop = $0 }
                }
                .scrollBounceBehavior(.basedOnSize)
                .frame(height: pinnedTop > 0 ? min(pinnedTop, most) : most)
            }
            VStack(spacing: 0) {
                if let hidden = hiddenLines, linesLeft != 0 {
                    EditMoreRow(file: hidden, left: linesLeft ?? hidden.added + hidden.deleted, idPrefix: idPrefix) { full = EditPage(file: 0) }
                        .padding(.horizontal, -12)
                }
                HStack(spacing: 8) { ForEach(pinnedPair, id: \.index) { optionRow($0, sending: sendingOption) } }
            }
            // Else the scrolling part, which has its height, presses the answers flat.
            .fixedSize(horizontal: false, vertical: true)
            .onGeometryChange(for: CGFloat.self) { $0.size.height.rounded(.up) } action: { pinnedFoot = $0 }
        }
    }

    /// The one file of a change whose lines are behind "changed lines".
    private var hiddenLines: PendingEdit.File? {
        guard let edit = pending.edit, edit.state == .shown, edit.files.count == 1, let file = edit.files.first, file.notShown == nil else { return nil }
        return file
    }

    /// "Make this edit to webhook.ts?": the shorter words of the whole change.
    private var pinnedQuestion: String {
        guard let edit = pending.edit else { return pending.cardQuestion }
        if !edit.files.isEmpty { return EditWords.ask(edit.files) }
        guard let question = pending.question, question.contains("this edit to "), let name = pending.editFileName else { return pending.cardQuestion }
        return "Make this edit to \(name)?"
    }

    private var sendingOption: PendingOption? {
        if case let .sending(option) = card.phase { return option }
        return nil
    }

    private var pinnedPair: [PendingOption] { card.isSettled ? [] : Self.yesAndNo(pending, least: 2) }

    /// A plain Yes and No among at least so many answers.
    static func yesAndNo(_ pending: PendingAction, least: Int) -> [PendingOption] {
        guard pending.button == nil, let options = pending.options, options.count >= least,
              let yes = options.first, let no = options.first(where: \.isNegative), yes.index != no.index,
              [yes, no].allSatisfy({ $0.displayLabel.count <= 4 && $0.displayDetail == nil && !$0.isRecommended }) else { return [] }
        return [yes, no]
    }

    /// The card has just come, or what it asks has just changed: its answers take
    /// no touch yet. A project says so for its cards too (`StandsStill`).
    private var arriving: Bool { answersWait || pending.edit?.state == .reading || settling.waits(for: SettleMark(pending)) }

    /// The answer to the change before this one was not sent.
    private var isChanged: Bool {
        if case let .open(error) = card.phase { return error == EditWords.changed }
        return false
    }

    private var lookInTerminal: (() -> Void)? {
        editActions.map { actions in { actions.terminal(pending.paneID, remote?.computerID ?? computer) } }
    }

    /// Over a call the card stands in full and scrolls: the end of a command is
    /// read on the way to Yes.
    private var showsWholeCommand: Bool { call != nil && questionLines == nil && !embedded }

    /// In a call, on the question of another agent than the called one: what
    /// is said aloud does not answer it.
    private var callLine: String? {
        call?.line(for: .agent(pending.paneID), elsewhere: remote != nil || computer != nil)
    }

    /// The question from its first word: cut to `questionLines` with a fade
    /// and "More" when it is longer, never clipped from the top.
    @ViewBuilder private var question: some View {
        VStack(alignment: .leading, spacing: 0) {
            questionText(pending.cardQuestion)
                .lineLimit(questionLines.map { questionExpanded ? nil : $0 } ?? nil)
                .onGeometryChange(for: CGFloat.self) { $0.size.height.rounded() } action: { questionShown = $0 }
                .background(alignment: .top) {
                    if questionLines != nil {
                        // The same text uncut, hidden: tells a cut question
                        // from one that just fits.
                        questionText(pending.cardQuestion)
                            .hidden()
                            .accessibilityHidden(true)
                            .onGeometryChange(for: CGFloat.self) { $0.size.height.rounded() } action: { questionFull = $0 }
                    }
                }
                .mask {
                    VStack(spacing: 0) {
                        Rectangle()
                        if questionCut {
                            LinearGradient(colors: [.black, .clear], startPoint: .top, endPoint: .bottom)
                                .frame(height: fadeHeight)
                        }
                    }
                }
                .accessibilityIdentifier("\(idPrefix).summary")
            if questionCut || questionExpanded {
                Button {
                    withAnimation(Theme.ease(reduceMotion: reduceMotion)) { questionExpanded.toggle() }
                } label: {
                    Text(questionExpanded ? "Less" : "More")
                        .font(.subheadline.weight(.semibold))
                        .foregroundStyle(Theme.blockedText)
                        .frame(minWidth: 44, minHeight: 44, alignment: .leading)
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityHint(questionExpanded ? "Shows less of the question" : "Shows the whole question")
                .accessibilityIdentifier("\(idPrefix).more")
            }
        }
    }

    private func questionText(_ words: String) -> some View {
        Text(words)
            .font(.body.weight(.semibold))
            .foregroundStyle(Theme.ink)
            .multilineTextAlignment(.leading)
            .frame(maxWidth: .infinity, alignment: .leading)
            .fixedSize(horizontal: false, vertical: true)
    }

    /// "Answers by tap go to Home Mac." and Talk to Home Mac: the voice
    /// answers only on the current computer.
    private func remoteFooter(_ remote: RemoteQuestion) -> some View {
        ViewThatFits(in: .horizontal) {
            HStack(spacing: 8) {
                remoteNote(remote)
                Spacer(minLength: 4)
                talkButton(remote)
            }
            VStack(alignment: .leading, spacing: 4) {
                remoteNote(remote)
                talkButton(remote)
            }
        }
    }

    private func remoteNote(_ remote: RemoteQuestion) -> some View {
        Text("Answers by tap go to \(remote.computerName).")
            .font(.footnote)
            .foregroundStyle(Theme.muted)
            .fixedSize(horizontal: false, vertical: true)
            .accessibilityIdentifier("computerLabel.answersGo.\(remote.computerID)")
    }

    @ViewBuilder private func talkButton(_ remote: RemoteQuestion) -> some View {
        if let talkTo {
            Button(action: talkTo) {
                Text("Talk to \(remote.computerName)")
                    .font(.footnote.weight(.semibold))
                    .foregroundStyle(Theme.ink)
                    .fixedSize(horizontal: false, vertical: true)
                    .frame(minHeight: 44)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityIdentifier("computerLabel.talkTo.\(remote.computerID)")
        }
    }

    private var borderTint: Color {
        switch card.phase {
        case .answered: return Theme.done
        case .gone: return Theme.line
        case .open, .sending: return primary && !isKept ? Theme.blocked : Theme.line
        }
    }

    /// The canvas header: a state dot, who asks, and how long ago (and
    /// "1 of 2" with several). It wraps at the accessibility sizes.
    private func header(_ meta: String?) -> some View {
        ViewThatFits(in: .horizontal) {
            HStack(spacing: 7) { headerName; Spacer(minLength: 8); headerMeta(meta) }
            VStack(alignment: .leading, spacing: 2) { headerName; headerMeta(meta) }
        }
        .font(.footnote)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(card.isSettled ? "\(agent) asked" : "\(agent) needs your answer" + (meta.map { ", \($0)" } ?? ""))
        .accessibilityAddTraits(.isHeader)
    }

    private var headerName: some View {
        HStack(spacing: 7) {
            if isKept, !card.isSettled {
                HollowDot()
            } else {
                Circle()
                    .fill(card.isSettled ? Theme.done : Theme.blocked)
                    .frame(width: 7, height: 7)
            }
            Text(agent)
                .fontWeight(.semibold)
                .foregroundStyle(Theme.ink)
                .fixedSize(horizontal: false, vertical: true)
        }
    }

    @ViewBuilder private func headerMeta(_ meta: String?) -> some View {
        if let meta {
            Text(meta)
                .foregroundStyle(Theme.muted)
                .monospacedDigit()
                .contentTransition(.numericText())
                .animation(Theme.ease, value: meta)
        }
    }

    @ViewBuilder
    private var phaseView: some View {
        switch card.phase {
        case .open:
            buttons(sending: nil)
            failure
        case let .sending(option):
            buttons(sending: option)
        case let .answered(outcome, spoken):
            VStack(alignment: .leading, spacing: 4) {
                Label(outcome, systemImage: "checkmark.circle.fill")
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(Theme.done)
                    .accessibilityIdentifier("\(idPrefix).answered")
                if let spoken {
                    Text(spoken)
                        .font(.footnote)
                        .foregroundStyle(Theme.muted)
                }
            }
            .transition(.opacity)
        case let .gone(message):
            Label(message, systemImage: "exclamationmark.circle")
                .font(.subheadline)
                .foregroundStyle(Theme.muted)
                .fixedSize(horizontal: false, vertical: true)
                .accessibilityIdentifier("\(idPrefix).gone")
        }
    }

    /// Why the answer was not taken. That the change is another one stands over it (`notes`).
    @ViewBuilder private var failure: some View {
        if case let .open(error?) = card.phase, error != EditWords.changed {
            Label(error, systemImage: "exclamationmark.triangle.fill")
                .font(.caption)
                .foregroundStyle(Theme.danger)
                .fixedSize(horizontal: false, vertical: true)
        }
    }

    /// The options as full-width rows, in the screen's order; none stands
    /// out until it is tapped.
    private func buttons(sending: PendingOption?) -> some View {
        VStack(spacing: 8) {
            let pair = shortPair
            if !pair.isEmpty {
                HStack(spacing: 8) {
                    ForEach(pair, id: \.index) { optionRow($0, sending: sending) }
                }
            }
            answers(besides: pair)
        }
    }

    private func answers(besides pair: [PendingOption]) -> some View {
        let sending = sendingOption
        return VStack(spacing: 8) {
            ForEach((pending.options ?? []).filter { option in !pair.contains { $0.index == option.index } }, id: \.index) {
                optionRow($0, sending: sending)
            }
            if let button = pending.button { goButton(button, sending: sending != nil) }
            if let way = pending.ownWords, let ownWords {
                OwnWordsField(question: pending.id, way: way, sender: ownWords, writes: callLine != nil, enabled: sending == nil, waits: arriving,
                              sending: sending?.index == ApprovalFlow.ownWordsIndex, idPrefix: idPrefix)
            }
        }
    }

    private func optionRow(_ option: PendingOption, sending: PendingOption?) -> some View {
        OptionRow(
            option: option,
            sending: sending?.index == option.index,
            enabled: sending == nil && !arriving,
            identifier: "\(idPrefix).option.\(option.index)",
            factory: factory,
            ticked: pending.button == nil ? nil : ticked.contains(option.index)
        ) {
            if pending.button == nil {
                answer([option.index])
            } else {
                ticks[pending.id] = ticked.symmetricDifference([option.index])
            }
        }
    }

    /// In a call at the largest text: a plain Yes and No stand side by side, so
    /// that both are in view without scrolling. Empty: all below each other.
    private var shortPair: [PendingOption] {
        guard call != nil || pending.edit != nil, dynamicTypeSize.isAccessibilitySize else { return [] }
        return Self.yesAndNo(pending, least: 3)
    }

    private var ticked: Set<Int> {
        ticks[pending.id] ?? Set((pending.options ?? []).filter(\.isTicked).map(\.index))
    }

    /// "Next" or "Submit", the terminal's word: sends every tick together.
    private func goButton(_ title: String, sending: Bool) -> some View {
        SteadyButton {
            answer(ticked.sorted())
        } label: {
            HStack(spacing: 10) {
                Text(title).fixedSize(horizontal: false, vertical: true)
                if sending { ProgressView().controlSize(.small).tint(Theme.onAccent) }
            }
        }
        .buttonStyle(PillButtonStyle(prominent: true)) // filled, so it does not look like one more option
        .disabled(sending || ticked.isEmpty || arriving)
        .accessibilityHint(sending ? "Sending" : ticked.isEmpty ? "Tick at least one option first" : "Sends what you ticked")
        .accessibilityIdentifier("\(idPrefix).go")
    }
}

/// A card whose Yes and No stand under its scrolling question.
enum PinnedAnswers: Equatable {
    /// Only what has to be in view together, to be measured.
    case least
    /// The whole card in this height at most.
    case room(CGFloat)
}

/// One option: a rounded row as wide as the card, at least 44 pt tall and
/// as tall as its text. The label in semibold, a "Recommended" tag after
/// it when the agent recommends it, and the description below in smaller,
/// muted text; nothing is cut. A "No…" option's label is red.
struct OptionRow: View {
    let option: PendingOption
    let sending: Bool
    let enabled: Bool
    let identifier: String
    let factory: FactoryAskCardPresentation?
    /// Whether its box has a tick; nil on a question with one answer.
    let ticked: Bool?
    let action: () -> Void

    var body: some View {
        SteadyButton(action: action) {
            HStack(alignment: .firstTextBaseline, spacing: 10) {
                if let ticked {
                    Image(systemName: ticked ? "checkmark.square.fill" : "square")
                        .foregroundStyle(ticked ? Theme.blockedText : Theme.muted)
                }
                VStack(alignment: .leading, spacing: 3) {
                    title
                    if let detail = option.displayDetail {
                        Text(detail)
                            .font(.subheadline)
                            .foregroundStyle(Theme.muted)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                }
                .multilineTextAlignment(.leading)
                .frame(maxWidth: .infinity, alignment: .leading)
                if sending { ProgressView().controlSize(.small).tint(Theme.ink) }
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 10)
            .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
            .contentShape(RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous))
        }
        .buttonStyle(OptionRowStyle(sending: sending, emphasized: factory != nil && option.isRecommended))
        .opacity(enabled || sending ? 1 : 0.5)
        .disabled(!enabled)
        .accessibilityLabel(factory?.optionAccessibilityLabel(option) ?? (ticked == nil ? option.accessibilityLabel : option.tickAccessibilityLabel))
        .accessibilityValue(ticked.map { $0 ? "Ticked" : "Not ticked" } ?? "")
        .accessibilityHint(sending ? "Sending" : "")
        .accessibilityIdentifier(identifier)
    }

    /// The label, and the tag after it on the same line when both fit,
    /// else under it.
    @ViewBuilder private var title: some View {
        if option.isRecommended {
            ViewThatFits(in: .horizontal) {
                HStack(alignment: .firstTextBaseline, spacing: 8) {
                    label.fixedSize()
                    RecommendedTag()
                }
                VStack(alignment: .leading, spacing: 4) {
                    label
                    RecommendedTag()
                }
            }
        } else {
            label
        }
    }

    private var label: some View {
        Text(option.displayLabel)
            .font(.body.weight(.semibold))
            .foregroundStyle(factory == nil && ticked == nil && option.isNegative ? Theme.danger : Theme.ink)
            .fixedSize(horizontal: false, vertical: true)
    }
}

/// "Recommended": a small tag, never a fill, so the option does not read
/// as chosen.
private struct RecommendedTag: View {
    var body: some View {
        Text("Recommended")
            .font(.caption.weight(.semibold))
            .foregroundStyle(Theme.blockedText)
            .padding(.horizontal, 7)
            .padding(.vertical, 2)
            .background(Capsule().fill(Theme.accentSoft))
            .fixedSize(horizontal: false, vertical: true)
            .accessibilityHidden(true)
    }
}

/// The row's frame: the card's fill with a hairline, a darker fill while
/// pressed, the amber line while its answer is sending.
private struct OptionRowStyle: ButtonStyle {
    var sending: Bool
    var emphasized: Bool

    func makeBody(configuration: Configuration) -> some View {
        let shape = RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous)
        configuration.label
            .background(shape.fill(configuration.isPressed ? Theme.fill : Theme.card))
            .overlay(shape.strokeBorder(sending || emphasized ? Theme.blocked : Theme.line))
    }
}

/// Marks a view that takes a whole row of an `OptionFlow`.
struct FullRow: LayoutValueKey {
    static let defaultValue = false
}

/// Options side by side while they fit, wrapping to the next row; a long
/// label (`FullRow`) takes a row of its own and stretches across it.
struct OptionFlow: Layout {
    var spacing: CGFloat = 8

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
        let width = proposal.width ?? 320
        let rows = arrange(width: width, subviews: subviews)
        let height = rows.reduce(0) { $0 + $1.height } + spacing * CGFloat(max(0, rows.count - 1))
        return CGSize(width: width, height: height)
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
        var y = bounds.minY
        for row in arrange(width: bounds.width, subviews: subviews) {
            var x = bounds.minX
            for item in row.items {
                subviews[item.index].place(at: CGPoint(x: x, y: y), proposal: ProposedViewSize(width: item.width, height: row.height))
                x += item.width + spacing
            }
            y += row.height + spacing
        }
    }

    private struct Row {
        var items: [(index: Int, width: CGFloat)] = []
        var height: CGFloat = 0
        var used: CGFloat = 0
    }

    private func arrange(width: CGFloat, subviews: Subviews) -> [Row] {
        var rows: [Row] = []
        var row = Row()
        for (index, subview) in subviews.enumerated() {
            if subview[FullRow.self] {
                if !row.items.isEmpty { rows.append(row); row = Row() }
                let h = subview.sizeThatFits(ProposedViewSize(width: width, height: nil)).height
                rows.append(Row(items: [(index, width)], height: h, used: width))
                continue
            }
            let ideal = subview.sizeThatFits(.unspecified)
            let w = min(ideal.width, width)
            if !row.items.isEmpty, row.used + spacing + w > width {
                rows.append(row)
                row = Row()
            }
            let h = subview.sizeThatFits(ProposedViewSize(width: w, height: nil)).height
            row.items.append((index, w))
            row.used += (row.items.count > 1 ? spacing : 0) + w
            row.height = max(row.height, h)
        }
        if !row.items.isEmpty { rows.append(row) }
        return rows
    }
}

extension EnvironmentValues {
    /// The card's computer is offline: nobody knows whether it still waits, so nothing of it is amber.
    @Entry var cardIsKept = false
}
