import Foundation

// Nothing in a list of agents moves under a finger. `StillList` stands between `AgentOrder`, which
// knows nothing of it, and the view: while it is held the list keeps every row's place and, with
// the views (`StillHeight`), its height; only the words inside the rows go on.

/// When a list stands still. Times are seconds of a clock that never goes back.
public struct StillHold: Equatable, Sendable {
    /// So long after the scrolling stands still.
    public static let rest: TimeInterval = 0.8
    /// Never longer than this after the last touch.
    public static let longest: TimeInterval = 10

    private var isOn = false
    private var isDown = false
    private var isMoving = false
    /// Since when no finger is on it and nothing scrolls.
    private var stood: TimeInterval = 0
    private var limit: TimeInterval = 0

    public init() {}

    public mutating func touch(at now: TimeInterval) {
        isOn = true
        isDown = true
    }

    public mutating func lift(at now: TimeInterval) {
        guard isDown else { return }
        isDown = false
        stood = now
        limit = now + Self.longest
    }

    /// `byUser`: a hand moves it, also a trackpad's, which touches nothing. What scrolls by itself
    /// never begins a hold.
    public mutating func scrolls(_ moving: Bool, byUser: Bool, at now: TimeInterval) {
        if moving, byUser {
            isOn = true
            limit = now + Self.longest
        }
        if isMoving, !moving { stood = now }
        isMoving = moving
    }

    /// VoiceOver went to another row. Its steps do not add up: 10 seconds from the first one.
    public mutating func focusMoved(at now: TimeInterval) {
        if !holds(at: now) {
            isOn = true
            limit = now + Self.longest
        }
        stood = now
    }

    public mutating func release() { isOn = false }

    /// When it ends if nothing else happens: never while a finger is on it. Nil when it does not hold.
    public var end: TimeInterval? {
        guard isOn else { return nil }
        if isDown { return .infinity }
        return isMoving ? limit : min(limit, stood + Self.rest)
    }

    public func holds(at now: TimeInterval) -> Bool { end.map { now < $0 } ?? false }
}

/// A list as it is drawn: live, or as it stood when the finger came down.
public struct StillList<Shown> {
    public private(set) var hold = StillHold()
    public private(set) var taken: Shown?

    public init() {}

    public var isHeld: Bool { taken != nil }

    /// What to draw. `live` is in the order of `AgentOrder`.
    public func shown(_ live: Shown) -> Shown { taken ?? live }

    /// `drawn` is what the finger sees, which can be older than what the computer said last.
    public mutating func touch(_ drawn: @autoclosure () -> Shown, at now: TimeInterval) {
        hold.touch(at: now)
        take({ drawn() }, at: now)
    }

    public mutating func lift(at now: TimeInterval) { hold.lift(at: now) }

    public mutating func scrolls(_ moving: Bool, byUser: Bool, _ drawn: @autoclosure () -> Shown, at now: TimeInterval) {
        hold.scrolls(moving, byUser: byUser, at: now)
        take({ drawn() }, at: now)
    }

    public mutating func focusMoved(_ drawn: @autoclosure () -> Shown, at now: TimeInterval) {
        hold.focusMoved(at: now)
        take({ drawn() }, at: now)
    }

    private mutating func take(_ drawn: () -> Shown, at now: TimeInterval) {
        if taken == nil, hold.holds(at: now) { taken = drawn() }
    }

    /// The user moved a row, or wants to go to one: it ends at once.
    public mutating func release() {
        hold.release()
        taken = nil
    }

    /// True when its time was up: everything moves now.
    public mutating func releaseIfOver(at now: TimeInterval) -> Bool {
        guard isHeld, !hold.holds(at: now) else { return false }
        release()
        return true
    }
}

/// A row of a list: the agent as it stood when the finger came down, and as it is now.
public struct StillRow: Equatable, Sendable {
    public let was: Agent
    public let now: Agent?

    /// A row that is not held.
    public init(_ agent: Agent) {
        was = agent
        now = agent
    }

    /// `now` is who is in its pane now, nil for nobody.
    public init(was: Agent, now: Agent?) {
        self.was = was
        self.now = now
    }

    /// Another agent has begun in its pane: what this row showed is gone.
    public var isReplaced: Bool {
        guard let now, let old = was.firstSeen, let new = now.firstSeen else { return false }
        return old != new
    }

    public var isClosed: Bool {
        if was.group == .notRunning { return isReplaced }
        return now == nil || now?.group == .notRunning || isReplaced
    }

    /// Whose words it shows.
    public var agent: Agent { isClosed ? was : now ?? was }

    // Its lines: the words go on, but no line comes that was not there.
    public var task: String? { was.cardLine == nil ? nil : agent.cardLine }
    public var plan: AgentPlan? { was.shownPlan == nil ? nil : agent.shownPlan }
    public var work: String? { was.workLine == nil ? nil : agent.workLine }
    public var failed: String? { was.shownFailed == nil ? nil : agent.shownFailed?.failedWords }
    public var codeParts: [String] { was.codeParts.isEmpty ? [] : agent.codeParts }
    /// "Sheepdog can't read this screen", with its button.
    public var saysUnreadScreen: Bool { was.lastBlock?.unread == true && agent.lastBlock?.unread == true }

    public static let closed = "Closed"
}

/// The questions on the rows of a held list. A row that had none never opens into a card, and a card
/// that was there stays until the rows move.
public struct StillQuestions: Equatable, Sendable {
    private var cards: [String: ApprovalFlow.Card]

    public init(_ cards: [String: ApprovalFlow.Card] = [:]) { self.cards = cards }

    /// The card of row `key`, and whether it is over: answered elsewhere, or the agent asks something
    /// else by now. Then it takes no touch. `now` is the agent's question now.
    public mutating func shown(_ key: String, now: ApprovalFlow.Card?) -> (card: ApprovalFlow.Card?, isOver: Bool) {
        guard let was = cards[key] else { return (nil, false) }
        guard let now, SettleMark(now.pending) == SettleMark(was.pending) else { return (was, true) }
        cards[key] = now // how the answer went, for when the computer has dropped the question
        return (now, false)
    }
}

/// The questions that came while the list was held: "1 needs you" is there for those whose row is
/// not in view.
public struct NewQuestions: Equatable, Sendable {
    /// How much of a row must be on the screen for it to be in view: a fifth, but never more than 120 pt,
    /// or a card many screens tall (the largest text) would never be.
    public static func inViewShare(height: Double) -> Double { min(0.2, 120 / max(height, 1)) }

    /// An agent that waits for the user.
    public struct Waiting: Equatable, Sendable {
        /// Its row's.
        public var key: String
        public var paneID: String
        /// Nil for the current computer.
        public var computer: String?
        /// Which question, as far as the computer says: the next one of the same agent is new.
        public var question: String?

        public init(key: String, paneID: String, computer: String? = nil, question: String? = nil) {
            self.key = key
            self.paneID = paneID
            self.computer = computer
            self.question = question
        }

        /// The agent can wait a moment before its question is there.
        func isSame(_ other: Waiting) -> Bool {
            key == other.key && (question == other.question || question == nil || other.question == nil)
        }
    }

    private var known: [Waiting] = []
    private var new: [Waiting] = []

    public init() {}

    /// All who wait now, in the order of the list. Who is not among them was answered.
    public mutating func take(_ waiting: [Waiting], isHeld: Bool) {
        new = waiting.filter { one in new.contains { $0.isSame(one) } || isHeld && !known.contains { $0.isSame(one) } }
        known = waiting
    }

    /// Those whose row is not in view.
    public func away(inView: Set<String>) -> [Waiting] { new.filter { !inView.contains($0.key) } }

    /// The rows stand where they belong, these in view: seen. Not while the list is held, where a row in
    /// view has no card yet and can leave the view with the rest.
    public mutating func see(_ inView: Set<String>) { new.removeAll { inView.contains($0.key) } }

    /// "1 needs you", "2 need you".
    public static func words(_ count: Int) -> String { count == 1 ? "1 needs you" : "\(count) need you" }

    /// Whether row `key` is further down than all that is in view. `order` holds the rows as they belong.
    public static func isBelow(_ key: String, order: [String], inView: Set<String>) -> Bool {
        guard let at = order.firstIndex(of: key), let last = order.lastIndex(where: inView.contains) else { return false }
        return at > last
    }
}

extension Agent {
    /// The last line of its chat: "Working…" in the first minute, then "Working for 3 min".
    public static func workingWords(since: Date?, now: Date) -> String {
        guard let since, now.timeIntervalSince(since) >= 60 else { return "Working…" }
        return "Working for \(duration(now.timeIntervalSince(since)))"
    }

    /// From when a clock has to tick each minute to turn with the minutes since `since`: the list and the
    /// chat then say another time at the same moment. Never later than `now`, also when the computer's
    /// clock is ahead.
    public static func minuteTicks(since: Date?, now: Date) -> Date {
        // A little after the minute: a date is not exact enough to hit it.
        guard let from = since?.addingTimeInterval(0.05) else { return now }
        let ahead = from.timeIntervalSince(now)
        return ahead > 0 ? from.addingTimeInterval(-60 * (ahead / 60).rounded(.up)) : from
    }
}
