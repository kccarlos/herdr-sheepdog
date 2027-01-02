import Foundation

/// A question that waits for an answer, on any computer.
public struct WaitingQuestion: Equatable, Sendable {
    /// Question ids are only unique within one daemon.
    public struct Key: Hashable, Sendable {
        public var computerID: String
        public var questionID: String

        public init(computerID: String, questionID: String) {
            self.computerID = computerID
            self.questionID = questionID
        }
    }

    public var key: Key
    public var paneID: String
    /// The agent's name.
    public var name: String
    public var computerName: String
}

extension QuestionOrder {
    /// The questions the line after an answer can name, oldest first over all computers: an agent's
    /// own, answered on its page. Left out: put off (`putsOff`), a factory's, those of a project's agents, and those
    /// on a computer that does not answer.
    public static func waiting(on computers: [ComputerSnapshot]) -> [WaitingQuestion] {
        let all = computers.filter(\.reachability.isOnline).flatMap { computer in
            computer.questions.compactMap { question -> (asked: Date?, waits: WaitingQuestion)? in
                guard question.isAnswerPrompt, question.factory == nil,
                      let agent = computer.agents.first(where: { $0.paneID == question.paneID }),
                      agent.project == nil, !agent.isFactoryAgent, !computer.agents.putsOff(question) else { return nil }
                let key = WaitingQuestion.Key(computerID: computer.id, questionID: question.id)
                return (asked: question.createdAt, waits: WaitingQuestion(key: key, paneID: agent.paneID, name: agent.displayName, computerName: computer.name))
            }
        }
        return oldestFirst(all) { $0.asked }.map { $0.waits }
    }
}

/// Where an open card stands among all the questions, and the one its arrow shows: "1 of 3 ›".
public struct QuestionQueue: Equatable, Sendable {
    public let place: String
    public let next: WaitingQuestion

    /// Nil when nobody else waits, or the agent's question is none of these (it was put off).
    public init?(_ waiting: [WaitingQuestion], at paneID: String, on computerID: String) {
        guard waiting.count > 1, let index = waiting.firstIndex(where: { $0.paneID == paneID && $0.key.computerID == computerID }),
              // Another question of the same agent is on the same page.
              let next = (waiting[(index + 1)...] + waiting[..<index]).first(where: { $0.paneID != paneID || $0.key.computerID != computerID }) else { return nil }
        place = "\(index + 1) of \(waiting.count)"
        self.next = next
    }
}

/// What stands in a card's place after an answer that was taken: what was chosen, and the next agent
/// that needs the user. It opens nothing by itself.
public struct AfterAnswer: Equatable, Sendable {
    /// Where the answer was given. Not the Agents list, which has the next one in view.
    public enum Place: Hashable, Sendable {
        case conversation
        case agent(paneID: String, computerID: String)
    }

    /// How long it stays when nobody waits.
    public static let lingerSeconds: TimeInterval = 4

    public let place: Place
    public let question: WaitingQuestion.Key
    /// "You chose Yes": the whole label.
    public let chosen: String
    public private(set) var next: WaitingQuestion?
    public private(set) var waiting = 0
    /// Why another one is next now: "Shop tests was answered on another device."
    public private(set) var note: String?
    /// What the agent of this page waited at when the user answered, and whether it has left it.
    private let block: Agent.Block?
    private var leftBlock = false

    public init(place: Place, question: WaitingQuestion.Key, option: PendingOption, block: Agent.Block? = nil) {
        self.place = place
        self.question = question
        self.block = block
        chosen = Self.words(option)
    }

    /// The label's words; more than one stand in quotes. The user's own words say that they were sent.
    static func words(_ option: PendingOption) -> String {
        let label = option.displayLabel.trimmingCharacters(in: .whitespacesAndNewlines)
        if option.index == ApprovalFlow.ownWordsIndex { return "Sent: \(label)" }
        return label.contains(where: \.isWhitespace) ? "You chose “\(label)”" : "You chose \(label)"
    }

    /// Who is next can change while the line stands. False when the agent of this page waits again:
    /// its card takes the place, or the page says that only the terminal can answer. `here` are the questions answered on this phone.
    public mutating func follow(_ computers: [ComputerSnapshot], answeredHere here: Set<WaitingQuestion.Key>) -> Bool {
        let all = QuestionOrder.waiting(on: computers).filter { !here.contains($0.key) }
        if case let .agent(pane, computer) = place, all.contains(where: { $0.paneID == pane && $0.key.computerID == computer }) { return false }
        if case let .agent(pane, computer) = place,
           let agent = computers.first(where: { $0.id == computer })?.agents.first(where: { $0.paneID == pane }), waitsAgain(agent) { return false }
        if let was = next, was.key != all.first?.key, Self.answeredElsewhere(was, computers, here) {
            note = "\(was.name) was answered on another device."
        }
        next = all.first
        waiting = all.count
        return true
    }

    /// At another block than the one just answered, which the computer can still show as open for a moment.
    private mutating func waitsAgain(_ agent: Agent) -> Bool {
        guard agent.shownState == .blocked, let now = agent.lastBlock, now.answered != true else {
            if agent.shownState != .blocked || agent.lastBlock?.answered == true { leftBlock = true }
            return false
        }
        guard !leftBlock else { return true }
        guard let block else { return false }
        return now.question != block.question || now.seenAt != block.seenAt || (now.unread ?? false) != (block.unread ?? false)
    }

    /// Only when its computer marks it answered: another question can have taken its place, or its
    /// prompt closed. Not when it is still open (put off), its agent ended, its computer is gone, or
    /// the user answered it here, by a tap or aloud.
    private static func answeredElsewhere(_ was: WaitingQuestion, _ computers: [ComputerSnapshot], _ here: Set<WaitingQuestion.Key>) -> Bool {
        guard !here.contains(was.key), let computer = computers.first(where: { $0.id == was.key.computerID }),
              let agent = computer.agents.first(where: { $0.paneID == was.paneID }) else { return false }
        // A screen nobody can read counts as answered too.
        guard let block = agent.lastBlock, block.answered == true, block.unread != true else { return false }
        return block.via != "voice" && !computer.questions.contains { $0.id == was.key.questionID }
    }

    /// "Next: Shop tests", "Next: blog · Home Mac": the computer only when it is another one than
    /// `current`, in the conversation, or than the page's own.
    public func nextWords(current: String) -> String? {
        guard let next else { return nil }
        var near = current
        if case let .agent(_, computer) = place { near = computer }
        return next.key.computerID == near ? "Next: \(next.name)" : "Next: \(next.name) · \(next.computerName)"
    }

    /// "2 waiting"; nothing when only the next one waits.
    public var waitingWords: String? { waiting > 1 ? "\(waiting) waiting" : nil }

    /// What stands there: another of it takes no touch for a moment.
    public var mark: SettleMark {
        SettleMark(id: [question.computerID, question.questionID, next?.key.computerID ?? "", next?.key.questionID ?? ""].joined(separator: "|"))
    }
}
