import Foundation

/// What another agent waits for while a voice call is on: a question on its screen, or a decision that a
/// project's lead put to the person. Only a tap answers either.
///
/// A decision is never the called agent's own question, also when its lead is the one in the call: the
/// daemon takes the answer on its own route only, so what is said aloud would leave it open.
public enum VoiceCallAsk: Equatable, Identifiable {
    case question(ApprovalFlow.Card)
    case decision(computerID: String, head: ProjectHead, ProjectDecision)

    public var id: String {
        switch self {
        case let .question(card): card.pending.id
        case let .decision(computerID, head, decision): Self.decisionID(computerID: computerID, projectID: head.id, decision.n)
        }
    }

    public static func decisionID(computerID: String, projectID: String, _ n: Int64) -> String { "decision:\(computerID)|\(projectID)|\(n)" }

    /// Who waits, for "Shop tests needs you": the agent, or the project.
    public var name: String {
        switch self {
        case let .question(card): FactoryAskCardPresentation(card.pending)?.name ?? card.pending.agent?.trimmed.nonEmpty ?? "An agent"
        case let .decision(_, head, _): head.name
        }
    }

    private var at: Date {
        switch self {
        case let .question(card): card.pending.createdAt ?? .distantFuture
        case let .decision(_, _, decision): decision.at ?? .distantFuture
        }
    }

    /// The open decisions of a computer's projects.
    public static func decisions(of heads: [ProjectHead], on computerID: String) -> [VoiceCallAsk] {
        heads.compactMap { head in
            guard !head.archived, let decision = head.openDecision, !decision.isAnswered else { return nil }
            return .decision(computerID: computerID, head: head, decision)
        }
    }

    /// Everything that waits besides the called agent's own question and what the page in front shows
    /// already (`besides`, by id), the oldest first.
    /// - Parameter questions: with the ids of other computers' ones namespaced (`RemoteQuestion`).
    public static func others(questions: [ApprovalFlow.Card], decisions: [VoiceCallAsk], called pane: String?, besides: Set<String> = []) -> [VoiceCallAsk] {
        let open = questions.filter { card in
            !card.isSettled && (RemoteQuestion.parse(card.pending.id) != nil || card.pending.paneID != pane)
        }
        let all = (open.map(VoiceCallAsk.question) + decisions).filter { !besides.contains($0.id) }
        // `sorted` may change the order of equals; the count in "1 of 2" must not jump.
        return all.enumerated().sorted { ($0.element.at, $0.offset) < ($1.element.at, $1.offset) }.map(\.element)
    }
}

/// A page on screen that can show a question: an agent's, or a project's.
public struct VoiceCallPage: Equatable, Sendable {
    /// Who waits for an answer there.
    public enum Asker: Equatable, Sendable {
        case agent(String)
        /// A decision (`VoiceCallAsk`).
        case project
    }

    /// The agent it is the page of; of a project, the lead.
    public var paneID: String
    /// Nil for the computer that has the voice.
    public var computer: String?
    public var asker: Asker?
    /// It has the call's row above its field.
    public var hosts: Bool

    public init(paneID: String, computer: String?, asker: Asker?, hosts: Bool) {
        self.paneID = paneID
        self.computer = computer
        self.asker = asker
        self.hosts = hosts
    }

    /// What asks there is not the agent in the call, so the microphone pauses while the page is in front:
    /// a "yes" said aloud would go to the wrong one.
    public func asksAnother(than called: String?) -> Bool {
        switch asker {
        case nil: false
        case .project?: true
        case let .agent(pane)?: computer != nil || pane != called
        }
    }

    public func isOf(_ pane: String) -> Bool { computer == nil && paneID == pane }
}

/// What a question says while a voice call is on.
public struct VoiceCallCardContext: Equatable, Sendable {
    /// The agent in the call.
    public var paneID: String
    public var name: String
    /// It does not hear the person now: muted, paused or no connection.
    public var paused: Bool

    public init(paneID: String, name: String, paused: Bool) {
        self.paneID = paneID
        self.name = name
        self.paused = paused
    }

    /// "Tap to answer. …". Nil on the called agent's own question, which it hears the answer to.
    public func line(for asker: VoiceCallPage.Asker, elsewhere: Bool) -> String? {
        if case let .agent(pane) = asker, !elsewhere, pane == paneID { return nil }
        return VoiceCallWords.otherQuestion(name: name, paused: paused)
    }
}
