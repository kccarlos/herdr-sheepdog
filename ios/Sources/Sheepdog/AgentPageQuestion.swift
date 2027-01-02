import SheepdogKit
import SwiftUI

/// The question on its agent's page, over the composer: the card with how long it has waited and
/// which of all open questions it is, oldest first. The arrow beside that shows the next one and
/// answers nothing.
struct AgentPageQuestion: View {
    let card: ApprovalFlow.Card
    let inputs: AgentWindowInputs
    /// This page, for the line after an answer given here.
    let place: AfterAnswer.Place
    /// The page's height, and what of it stands over and under the card.
    let area: CGFloat
    let taken: CGFloat
    /// Find is open: a line of the chat, the place it found, has to stay readable.
    let finds: Bool
    let computer: String?
    let model: SessionViewModel
    let openTerminal: () -> Void
    /// Before the page changes: a pane of two takes the focus, so the next agent opens there.
    let willOpen: () -> Void

    /// The space over the card, and so much of the chat or the terminal is left over that.
    private static let gap: CGFloat = 8
    private static let peek: CGFloat = 32
    @ScaledMetric(relativeTo: .body) private var line: CGFloat = 24
    @Environment(\.editActions) private var editActions
    @Environment(\.openAgentWindow) private var openWindow

    var body: some View {
        let ownerID = computer ?? model.currentComputerID
        let block = inputs.live.lastBlock
        let peek = finds ? max(Self.peek, line + 8) : Self.peek
        FloatingQuestions(
            cards: [card], voiceQuestionID: inputs.voiceQuestionID, area: area,
            room: max(area - taken - Self.gap - peek, 0), since: inputs.live.stateSince, place: inputs.queue?.place,
            showNext: inputs.queue.map { queue in { open(queue.next) } }, computer: computer
        ) { id, indexes in
            model.afterAnswer.answering(model.questionKey(id), at: place, block: block)
            model.answer(question: id, options: indexes, on: ownerID)
        }
        .environment(\.editActions, editActions.map { EditActions(load: $0.load) { _, _ in openTerminal() } })
        .modifier(OwnWordsAt(place: place, block: block))
        // Without a connection it can only be read. In the first seconds of an outage it is as always.
        .transformEnvironment(\.answersWait) { if inputs.offline != nil { $0 = true } }
        .environment(\.cardIsKept, inputs.offline != nil)
        .chatColumn()
        .padding(.horizontal, 12)
        .padding(.top, Self.gap)
        .id(card.pending.id)
    }

    private func open(_ next: WaitingQuestion) {
        willOpen()
        let route = AgentWindowRoute(paneID: next.paneID, computer: next.key.computerID == model.currentComputerID ? nil : next.key.computerID)
        // The next page takes no touch for a moment: a second tap here is not one there.
        model.navigation.opensNext = route
        openWindow(.next(route))
    }
}

extension View {
    /// Notes the height of a part of the page that leaves less room for the card.
    func takes(_ part: String, _ taken: Binding<[String: CGFloat]>) -> some View {
        onGeometryChange(for: CGFloat.self) { $0.size.height.rounded(.up) } action: { taken.wrappedValue[part] = $0 }
            .onDisappear { taken.wrappedValue[part] = nil }
    }

    /// As wide as the chat's own column, in its middle (iPad).
    func chatColumn() -> some View {
        frame(maxWidth: AgentChatListController.readable).frame(maxWidth: .infinity)
    }
}
