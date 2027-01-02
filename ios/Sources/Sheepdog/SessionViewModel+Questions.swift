import Foundation
import Observation
import SheepdogKit

/// The lines after answers, by the place where each was given, and which
/// questions were answered on this phone.
@MainActor
@Observable
final class AfterAnswerModel {
    private(set) var lines: [AfterAnswer.Place: AfterAnswer] = [:]
    /// Answered here: their cards are closed, also while the computer still lists them.
    private(set) var answered: Set<WaitingQuestion.Key> = []
    /// Where each answer was given that is on its way.
    @ObservationIgnored private var from: [WaitingQuestion.Key: (place: AfterAnswer.Place, block: Agent.Block?)] = [:]

    /// An answer is given to a card at `place`; it may not be taken. `block`: what the agent of that page waits at.
    func answering(_ question: WaitingQuestion.Key, at place: AfterAnswer.Place, block: Agent.Block? = nil) { from[question] = (place, block) }

    /// It was taken. `quiet`: a voice call is on, whose own line about the others has that place.
    func taken(_ question: WaitingQuestion.Key, _ option: PendingOption, quiet: Bool) {
        answered.insert(question)
        guard let given = from.removeValue(forKey: question), !quiet else { return }
        lines[given.place] = AfterAnswer(place: given.place, question: question, option: option, block: given.block)
    }

    func follow(_ place: AfterAnswer.Place, _ computers: [ComputerSnapshot]) {
        guard var line = lines[place] else { return }
        let stays = line.follow(computers, answeredHere: answered)
        if !stays { lines[place] = nil } else if line != lines[place] { lines[place] = line }
    }

    /// The page is not in front any more: an answer still on its way leaves no line there for later.
    func left(_ place: AfterAnswer.Place) {
        from = from.filter { $0.value.place != place }
        end(place)
    }

    /// The user went on or writes; or nobody waits.
    func end(_ place: AfterAnswer.Place) { if lines[place] != nil { lines[place] = nil } }
}

extension SessionViewModel {
    /// A card's question, whose id names its computer when that is another one.
    func questionKey(_ cardID: String) -> WaitingQuestion.Key {
        if let remote = RemoteQuestion.parse(cardID) { return .init(computerID: remote.computer, questionID: remote.question) }
        return .init(computerID: currentComputerID, questionID: cardID)
    }

    /// The daemon took the answer (`ComputerModel.onAnswerTaken`).
    func answerTaken(_ questionID: String, _ option: PendingOption, on computerID: String) {
        afterAnswer.taken(.init(computerID: computerID, questionID: questionID), option, quiet: calls.core.isActive)
    }

    /// Answered on this phone, by a tap: the card closes, and the line after the answer says what was
    /// chosen. In a voice call there is no line, so the card itself says it for a moment.
    func isClosed(_ card: ApprovalFlow.Card) -> Bool {
        guard case .answered = card.phase, !calls.core.isActive else { return false }
        return afterAnswer.answered.contains(questionKey(card.pending.id))
    }

    /// Every computer with its agents and questions, the current one first.
    var computersAsking: [ComputerSnapshot] {
        [ComputerSnapshot(id: currentComputerID, name: currentComputerName, isCurrent: true, reachability: Reachability(link),
                          agents: agentsModel.agents, questions: agentsModel.questions)] + otherSnapshots
    }

    /// Where an agent's question stands among all that wait, but those just answered on this phone.
    func questionQueue(at paneID: String, on computerID: String) -> QuestionQueue? {
        let waiting = QuestionOrder.waiting(on: computersAsking).filter { !afterAnswer.answered.contains($0.key) }
        return QuestionQueue(waiting, at: paneID, on: computerID)
    }

    /// The questions floating above the capsule on the Conversation: every
    /// open one over all computers, oldest first, each with its tap state, but
    /// not what was put off; the voice's own one through `approval`, kept in
    /// front while it shows how it ended.
    var floatingQuestions: [ApprovalFlow.Card] {
        // A settled question with a row in the conversation collapses into
        // that row at once (the motion pass); one without stays to say how
        // it ended.
        let settledVoice = approval.flatMap { card -> PendingAction? in
            guard card.isSettled, !conversationModel.rows.contains(where: { row in
                if case let .item(item) = row { return item.kind == .approval && item.pendingID == card.pending.id }
                return false
            }) else { return nil }
            return card.pending
        }
        let open = QuestionOrder.oldestFirst(agentsModel.waitingQuestions + remoteQuestions.map(\.namespaced)) { $0.createdAt }
        return QuestionOrder.floating(open: open, voice: settledVoice, voiceSettled: settledVoice != nil)
            .map { question in
                if let approval, approval.pending.id == question.id { return approval }
                if let remote = RemoteQuestion.parse(question.id) {
                    return ApprovalFlow.Card(pending: question, phase: session(remote.computer)?.phase(remote.question) ?? .open(error: nil))
                }
                return ApprovalFlow.Card(pending: question, phase: questionPhase(question.id))
            }
            .filter { !isClosed($0) }
    }
}
