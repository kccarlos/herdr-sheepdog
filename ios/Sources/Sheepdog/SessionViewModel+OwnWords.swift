import Foundation
import SheepdogKit

extension SessionViewModel {
    /// Sends what is written on a question's card. The words stay there until they arrived; when
    /// the question has gone, they go on in the agent's message field.
    func sendOwnWords(question id: String) {
        let words = (ownWords.words[id] ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        guard !words.isEmpty else { return }
        let remote = RemoteQuestion.parse(id)
        let questionID = remote?.question ?? id
        let computer: ComputerModel?
        if let remote { computer = fleet.model(remote.computer) } else { computer = fleet.current }
        let voiceQuestion = approval.map(\.pending).flatMap { $0.id == id ? $0 : nil }
        guard let computer, let question = voiceQuestion ?? computer.questions.first(where: { $0.id == questionID }) else {
            show(Banner(tone: .warning, message: "That question is no longer here.", hint: "Your answer was not sent.", retryTitle: nil))
            return
        }
        guard let landed = computer.answer(question, words: words) else { return }
        Task { [weak self, weak computer] in
            await landed.value
            guard let self, let computer else { return }
            switch computer.phase(questionID) {
            case .answered:
                self.ownWords.words[id] = nil
            case .gone:
                guard let agent = computer.agents.first(where: { $0.paneID == question.paneID }) else { return }
                self.ownWords.words[id] = nil
                self.agentDrafts.draft(computer: computer.id, agent: agent).putBack(words)
            case .open, .sending:
                break
            }
        }
    }
}
