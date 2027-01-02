import Foundation

// What becomes of the owner's words in a project when something goes wrong. Pure, so each rule is tested
// without a screen.

/// Words that did not reach the computer: they stay under the text, with Try again. Or words of which
/// nobody knows whether they arrived (`isUnsure`): never offered again, since the lead could read them twice.
public struct ProjectUnsent: Equatable, Identifiable, Sendable {
    public let id: Int
    public let text: String
    public let why: String
    /// The `Idempotency-Key` of a try that got no answer. The computer may have taken the words: with the
    /// same key it does not take them a second time.
    public let key: String?
    public let isUnsure: Bool
    /// The last line of the chat when they were sent.
    let after: Int64

    public init(id: Int, text: String, why: String, key: String? = nil, isUnsure: Bool = false, after: Int64 = .min) {
        self.id = id
        self.text = text
        self.why = why
        self.key = key
        self.isUnsure = isUnsure
        self.after = after
    }
}

/// The words to a lead that were sent and did not surely arrive.
public struct ProjectOutbox: Equatable, Sendable {
    public private(set) var unsent: [ProjectUnsent] = []
    /// Words that went back into the field, whose next try is the same try.
    private var returned: [ProjectUnsent] = []

    public init() {}

    /// The key to send `text` with: that of its last try, when that one got no answer.
    public mutating func key(for text: String) -> String {
        defer { returned = [] }
        return returned.first { $0.text == text }?.key ?? UUID().uuidString
    }

    /// Try again: the words leave the list, and keep their key.
    public mutating func again(_ words: ProjectUnsent) -> String {
        unsent.removeAll { $0.id == words.id }
        return words.key ?? UUID().uuidString
    }

    /// The computer did not take the words, did not answer, or does not know whether the lead has them.
    public mutating func failed(_ id: Int, _ text: String, key: String, after: Int64, error: Error, why: String) {
        unsent.append(ProjectUnsent(id: id, text: text, why: why, key: ActionRunner.isTransport(error) ? key : nil,
                                    isUnsure: Self.isUnsure(error), after: after))
    }

    /// Later words arrived: the owner has gone on, and what was unsure is settled.
    public mutating func delivered() { unsent.removeAll(where: \.isUnsure) }

    /// The page goes away: the words that go back into the field. Unsure ones never do; they stay here.
    public mutating func putBack() -> [String] {
        let back = unsent.filter { !$0.isUnsure }
        guard !back.isEmpty else { return [] }
        unsent.removeAll { !$0.isUnsure }
        returned = back
        return back.map(\.text)
    }

    /// "This may have reached the lead."
    public static func isUnsure(_ error: Error) -> Bool { (error as? ProjectRefusal)?.code == "unsure" }
}

/// The decision that the field answers in the owner's own words.
public struct ProjectOwnAnswer: Equatable, Sendable {
    public private(set) var decision: ProjectDecision?
    /// The one the words in the field were written for.
    private var writtenFor: Int64?

    public init() {}

    /// True when the words in the field are for another decision: they must go.
    public mutating func begin(_ next: ProjectDecision) -> Bool {
        defer {
            decision = next
            writtenFor = next.n
        }
        return writtenFor != nil && writtenFor != next.n
    }

    /// Back to the answers. The words stay for the same decision.
    public mutating func end() { decision = nil }

    /// It was answered elsewhere, also while the page was closed. Without the project nothing is known.
    public mutating func check(_ detail: ProjectDetail?) {
        guard let detail, let decision else { return }
        if !detail.decisions.contains(where: { $0.n == decision.n && !$0.isAnswered }) { self.decision = nil }
    }
}

/// What stands over the field of a project: one thing.
public enum ProjectFront: Equatable, Sendable {
    /// The owner writes an answer of their own.
    case writing(ProjectDecision)
    case ask(ProjectAsk, place: String?)
    case notice(ProjectNotice)
    case nothing

    public init(writing: ProjectDecision?, asked: (ask: ProjectAsk, place: String?)?, notice: @autoclosure () -> ProjectNotice?) {
        if let writing {
            self = .writing(writing)
        } else if let asked {
            self = .ask(asked.ask, place: asked.place)
        } else if let notice = notice() {
            self = .notice(notice)
        } else {
            self = .nothing
        }
    }

    /// Why an act of the menu or the notice failed stands in the notice. Over everything else it needs a
    /// row of its own, or nobody sees it.
    public var saysFailedActItself: Bool {
        if case .notice = self { return true }
        return false
    }
}
