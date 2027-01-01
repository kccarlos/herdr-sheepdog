import SheepdogKit
import SwiftUI

/// After an answer that was taken, in the place of its card: what was chosen,
/// and the next agent that needs the user, one tap away. It stays until it is
/// tapped, the user writes, or the page is left (`AfterAnswer`).
struct NextLine: View {
    let place: AfterAnswer.Place
    /// What the user writes on this page: another letter, and the line goes.
    var words = ""
    /// Before the page changes: a pane of two takes the focus, so the next agent opens there.
    var willOpen: () -> Void = {}

    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.openAgentWindow) private var openWindow
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    /// The last answer stood here: a second tap on it is not a tap on this.
    @State private var settling = Settling()

    private var line: AfterAnswer? { model.calls.core.isActive ? nil : model.afterAnswer.lines[place] }

    var body: some View {
        if let line {
            VStack(alignment: .leading, spacing: 10) {
                if let note = line.note {
                    Text(note)
                        .foregroundStyle(Theme.muted)
                        .fixedSize(horizontal: false, vertical: true)
                        .accessibilityIdentifier("nextLine.note")
                } else {
                    Label {
                        Text(line.chosen).foregroundStyle(Theme.ink).lineLimit(2).truncationMode(.tail)
                    } icon: {
                        Image(systemName: "checkmark").foregroundStyle(Theme.done)
                    }
                    .accessibilityElement(children: .ignore)
                    .accessibilityLabel(line.chosen)
                    .accessibilityIdentifier("approval.answered")
                }
                if let next = line.next, let words = line.nextWords(current: model.currentComputerID) {
                    button(words, waiting: line.waitingWords) { open(next, after: line) }
                }
            }
            .font(.subheadline)
            .padding(.horizontal, 4)
            .frame(maxWidth: .infinity, alignment: .leading)
            .settles(line.mark, $settling)
            .onChange(of: model.computersAsking, initial: true) { _, computers in model.afterAnswer.follow(place, computers) }
            .onChange(of: words) { _, words in if !words.isEmpty { model.afterAnswer.end(place) } }
            .onChange(of: spoken(line), initial: true) { _, words in AccessibilityNotification.Announcement(words).post() }
            // Nobody waits: it only says what was chosen, for a moment.
            .task(id: line.next == nil ? line.mark : nil) {
                guard line.next == nil else { return }
                try? await Task.sleep(for: .seconds(AfterAnswer.lingerSeconds))
                if !Task.isCancelled { model.afterAnswer.end(place) }
            }
            .onDisappear { model.afterAnswer.end(place) }
            .transition(.opacity)
        }
    }

    private func spoken(_ line: AfterAnswer) -> String {
        [line.note ?? line.chosen, line.nextWords(current: model.currentComputerID), line.waitingWords].compactMap { $0 }.joined(separator: ". ")
    }

    private func open(_ next: WaitingQuestion, after line: AfterAnswer) {
        guard !settling.waits(for: line.mark) else { return }
        willOpen()
        model.afterAnswer.end(place)
        let computer = next.key.computerID == model.currentComputerID ? nil : next.key.computerID
        let route = AgentWindowRoute(paneID: next.paneID, computer: computer)
        model.navigation.opensNext = route
        openWindow(.next(route))
    }

    /// The look of a voice call's line about the others (`CallOthersLine`).
    private func button(_ words: String, waiting: String?, action: @escaping () -> Void) -> some View {
        SteadyButton(action: action) {
            HStack(spacing: 9) {
                Image(systemName: "questionmark.circle.fill").foregroundStyle(Theme.blocked)
                ViewThatFits(in: .horizontal) {
                    HStack(spacing: 8) {
                        Text(words).fixedSize()
                        Spacer(minLength: 0)
                        count(waiting)
                    }
                    VStack(alignment: .leading, spacing: 2) {
                        Text(words).multilineTextAlignment(.leading).fixedSize(horizontal: false, vertical: true)
                        count(waiting)
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                }
                Image(systemName: "chevron.right").font(.footnote.weight(.semibold)).foregroundStyle(Theme.blockedText)
            }
            .font(.subheadline.weight(.semibold))
            .foregroundStyle(Theme.ink)
            .padding(.horizontal, 14)
            .padding(.vertical, 8)
            .frame(maxWidth: .infinity, minHeight: 48)
            .background(shape.fill(Theme.accentSoft))
            .overlay(shape.strokeBorder(Theme.blocked, lineWidth: 1.5))
            .contentShape(shape)
        }
        .buttonStyle(.plain)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel([words, waiting].compactMap { $0 }.joined(separator: ", "))
        .accessibilityHint("Opens this agent with its question")
        .accessibilityAddTraits(.isButton)
        .accessibilityIdentifier("nextLine.open")
    }

    private var shape: RoundedRectangle { RoundedRectangle(cornerRadius: 24, style: .continuous) }

    @ViewBuilder private func count(_ waiting: String?) -> some View {
        if let waiting { Text(waiting).foregroundStyle(Theme.blockedText).fixedSize() }
    }
}

/// The user's own words on a card at `place` are an answer given there.
struct OwnWordsAt: ViewModifier {
    let place: AfterAnswer.Place
    /// What the agent of that page waits at.
    var block: Agent.Block?
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.ownWords) private var ownWords

    func body(content: Content) -> some View {
        content.environment(\.ownWords, ownWords.map { sender in
            OwnWordsSender(drafts: sender.drafts) { id in
                model.afterAnswer.answering(model.questionKey(id), at: place, block: block)
                sender.send(id)
            }
        })
    }
}
