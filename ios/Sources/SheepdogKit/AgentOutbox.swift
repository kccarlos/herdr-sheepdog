import Foundation

/// One agent on one computer, as its messages know it: pane ids are used again, so a later agent in the
/// pane (`Agent.firstSeen`) is another place.
public struct OutboxPlace: Codable, Hashable, Sendable {
    public var computer: String
    public var paneID: String
    public var firstSeen: Date?

    public init(computer: String, paneID: String, firstSeen: Date?) {
        self.computer = computer
        self.paneID = paneID
        self.firstSeen = firstSeen
    }

    public init(computer: String, agent: Agent) {
        self.init(computer: computer, paneID: agent.paneID, firstSeen: agent.firstSeen)
    }

    private enum CodingKeys: String, CodingKey { case computer, paneID, firstSeen }

    /// The moment as a number: as text it is rounded, and is then another agent's.
    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        computer = try c.decode(String.self, forKey: .computer)
        paneID = try c.decode(String.self, forKey: .paneID)
        firstSeen = try c.decodeIfPresent(Double.self, forKey: .firstSeen).map(Date.init(timeIntervalSinceReferenceDate:))
    }

    public func encode(to encoder: Encoder) throws {
        var c = encoder.container(keyedBy: CodingKeys.self)
        try c.encode(computer, forKey: .computer)
        try c.encode(paneID, forKey: .paneID)
        try c.encodeIfPresent(firstSeen?.timeIntervalSinceReferenceDate, forKey: .firstSeen)
    }
}

/// Words written to an agent that its computer does not have yet.
public struct OutboxMessage: Codable, Equatable, Identifiable, Sendable {
    public enum State: Codable, Equatable, Sendable {
        case waits
        /// On the disk before the request goes out.
        case going
        /// No reply came: nobody knows whether the agent has it.
        case unsure
        /// The computer did not type it, and why in its own words.
        case refused(why: String, status: Int)
    }

    /// Also its `Idempotency-Key`, in every try.
    public internal(set) var id: String
    public internal(set) var text: String
    /// By the phone's clock.
    public internal(set) var written: Date
    public internal(set) var state: State
    /// It was once too old to go by itself. It stays so, also when the clock is set again.
    public internal(set) var isLate: Bool

    public init(id: String = UUID().uuidString, text: String, written: Date, state: State = .waits, isLate: Bool = false) {
        self.id = id
        self.text = text
        self.written = written
        self.state = state
        self.isLate = isLate
    }

    /// So long it may go by itself.
    public static let freshFor: TimeInterval = 10 * 60

    /// Ten minutes old, or written in the future: the clock went back.
    public func isOld(_ now: Date) -> Bool {
        let age = now.timeIntervalSince(written)
        return isLate || age < 0 || age >= Self.freshFor
    }
}

/// What decides about an agent's messages: its computer, and the agent as a fresh answer described it.
public struct OutboxSituation: Equatable, Sendable {
    public enum Link: Equatable, Sendable {
        /// Connected, and the computer's state arrived since.
        case online
        /// Not connected, or nothing fresh has arrived yet.
        case away
        /// Not verified, or an update is needed: no message goes until somebody does something.
        case shut
    }

    public var link: Link
    /// Only while `online`; kept data never decides.
    public var isHere: Bool
    /// It asks something Sheepdog can read.
    public var asks: Bool
    /// It waits at a prompt Sheepdog cannot read.
    public var atUnreadPrompt: Bool
    /// A message is held until the agent is done.
    public var holds: Bool

    public init(link: Link, isHere: Bool = true, asks: Bool = false, atUnreadPrompt: Bool = false, holds: Bool = false) {
        self.link = link
        self.isHere = isHere
        self.asks = asks
        self.atUnreadPrompt = atUnreadPrompt
        self.holds = holds
    }

    public static let away = OutboxSituation(link: .away)

    /// The agent at `place`, in an answer of its computer.
    public init(_ place: OutboxPlace, agents: [Agent], questions: [PendingAction]) {
        guard let agent = agents.first(where: { OutboxPlace(computer: place.computer, agent: $0) == place }), agent.state != .exited else {
            self.init(link: .online, isHere: false)
            return
        }
        let card = questions.contains { $0.paneID == place.paneID && $0.isAnswerPrompt }
        // The answer is on its way into the terminal: the agent goes on in a moment. At a screen nobody could
        // read, the daemon can still name the answer to the question before it.
        let answered = agent.state == .blocked && agent.lastBlock?.answered == true && agent.lastBlock?.unread != true
        self.init(link: .online, asks: card || answered, atUnreadPrompt: agent.state == .blocked && !card && !answered,
                  holds: agent.heldMessage != nil)
    }
}

/// Words that cannot wait: nobody would know what they do by then.
public enum OutboxNeeds: Equatable, Sendable {
    case command, picture

    public init?(_ text: String) {
        let text = text.trimmed
        let first = text.prefix { !$0.isWhitespace }
        if first.hasPrefix("/"), !first.dropFirst().contains("/") {
            self = .command
        } else if text.contains("/attachments/") {
            // The path of a file that was attached here (`Attachments`).
            self = .picture
        } else {
            return nil
        }
    }

    public var text: String {
        switch self {
        case .command: "Commands need a connection."
        case .picture: "Pictures need a connection."
        }
    }
}

/// A waiting message as the chat shows it.
public struct OutboxRow: Equatable, Identifiable, Sendable {
    public enum Button: String, Equatable, Sendable {
        case send, sendAgain, tryAgain, terminal
        case edit, copy, delete

        public var title: String {
            switch self {
            case .send: "Send"
            case .sendAgain: "Send again"
            case .tryAgain: "Try again"
            case .terminal: "Look in the terminal"
            case .edit: "Edit"
            case .copy: "Copy"
            case .delete: "Delete"
            }
        }
    }

    public enum Line: Equatable, Sendable {
        /// So many go when the computer is connected.
        case goes(Int, computer: String)
        case asksLater(computer: String)
        case notSent
        case sending
        case afterAnswer
        case whenDone
        case afterTheOneAbove
        case old(String)
        case unsure
        case refused(String)
        case closed

        public var text: String {
            switch self {
            case let .goes(count, computer):
                count == 1 ? "Goes when \(computer) is connected. Keep Sheepdog open."
                    : "\(count) messages go when \(computer) is connected. Keep Sheepdog open."
            case let .asksLater(computer): "Not sent. Sheepdog asks you when \(computer) is connected."
            case .notSent: "Not sent."
            case .sending: "Sending…"
            case .afterAnswer: "Goes after your answer."
            case .whenDone: "Goes when the agent is done."
            case .afterTheOneAbove: "Goes after the one above."
            case let .old(age): "Written \(age) ago. Send it now?"
            case .unsure: "This may have arrived. Look in the chat first."
            case let .refused(why): "\(Self.failed) \(why)"
            case .closed: "This agent closed."
            }
        }

        /// In red, before the computer's own sentence.
        public static let failed = "Not sent."

        /// It asks for a decision: in ink, not grey.
        public var asksYou: Bool {
            switch self {
            case .old, .unsure, .refused, .closed: true
            case .goes, .asksLater, .notSent, .sending, .afterAnswer, .whenDone, .afterTheOneAbove: false
            }
        }
    }

    public let id: String
    public let text: String
    /// Nil where the line under a later message speaks for it too, and while it is edited.
    public var line: Line?
    /// What sends, and the way to the terminal: a row of its own over `last`.
    public var above: [Button] = []
    /// False without a connection: a tap could only fail.
    public var canSend = true
    /// At the right edge, Delete outermost.
    public var last: [Button] = []

    /// The bubble and its line, read as one.
    public var spoken: String { ["You, not sent yet: \(text)", line?.text].compactMap { $0 }.joined(separator: " ") }

    /// What changes the buttons or their meaning. The minutes in a line do not.
    fileprivate var mark: String {
        let line = switch line {
        case .none: ""
        case .old: "old"
        case let .goes(count, _): "goes\(count)"
        case let .some(line): line.text
        }
        return [id, line, above.map(\.rawValue).joined(separator: "+"), String(canSend), last.map(\.rawValue).joined(separator: "+")]
            .joined(separator: "|")
    }
}

/// The messages to one agent that wait for its computer, and what becomes of each: a value, so that
/// every line of the table is tested without a screen.
public struct AgentOutbox: Equatable, Sendable {
    /// In the order they were written.
    public var messages: [OutboxMessage] = []
    /// Those to an earlier agent in the same pane.
    public var closed: [OutboxMessage] = []
    public var situation = OutboxSituation.away
    /// The computer's own name.
    public var computer = "your computer"
    /// The message whose words are in the field.
    public var editing: String?
    /// Rounded by the caller, so that it changes only when a line can.
    public var now = Date.distantPast

    public init() {}

    public init(_ messages: [OutboxMessage], closed: [OutboxMessage] = [], situation: OutboxSituation, computer: String, editing: String? = nil, now: Date) {
        self.messages = messages
        self.closed = closed
        self.situation = situation
        self.computer = computer
        self.editing = editing
        self.now = now
    }

    /// So many wait for one agent at most.
    public static let limit = 20
    public var isFull: Bool { messages.count >= Self.limit }

    /// The message that goes now, without anybody's tap.
    public var next: OutboxMessage? {
        guard situation.link == .online, situation.isHere, !situation.asks, !situation.holds, let first = messages.first,
              first.state == .waits, first.id != editing, !first.isOld(now) else { return nil }
        return first
    }

    /// Under the newest message of the chat.
    public var rows: [AgentChatRow] { waiting.map(AgentChatRow.waiting) }

    public var waiting: [OutboxRow] {
        var rows = closed.map { OutboxRow(id: $0.id, text: $0.text, line: .closed, last: [.copy, .delete]) }
        /// An earlier one asks, or is edited.
        var stopped = false
        var isGoing = false
        let offline = situation.link != .online
        let lateOffline = messages.contains { $0.state == .waits && $0.id != editing && $0.isOld(now) }
        for message in messages {
            var row = OutboxRow(id: message.id, text: message.text)
            row.canSend = !offline
            if message.id == editing {
                stopped = true
            } else if !offline, !situation.isHere, message.state != .going {
                row.line = .closed
                row.last = [.copy, .delete]
            } else {
                switch message.state {
                case .going:
                    row.line = .sending
                    isGoing = true
                case .unsure:
                    row.line = .unsure
                    row.above = [.sendAgain]
                    row.last = [.delete]
                    stopped = true
                case let .refused(why, status):
                    row.line = .refused(why)
                    row.above = status == 409 && situation.atUnreadPrompt ? [.terminal, .tryAgain] : [.tryAgain]
                    row.last = [.edit, .delete]
                    stopped = true
                case .waits:
                    row.last = [.edit, .delete]
                    switch situation.link {
                    case .shut: row.line = .notSent
                    case .away: row.line = lateOffline ? .asksLater(computer: computer) : .goes(1, computer: computer)
                    case .online:
                        if stopped {
                            row.line = .afterTheOneAbove
                        } else if situation.asks {
                            row.line = .afterAnswer
                        } else if situation.holds {
                            row.line = .whenDone
                        } else if !isGoing, message.isOld(now) {
                            row.line = .old(Self.age(now.timeIntervalSince(message.written)))
                            row.above = [.send]
                            stopped = true
                        } else {
                            // It is next, or right behind one on its way.
                            row.line = .sending
                            row.last = []
                        }
                    }
                }
            }
            rows.append(row)
        }
        return Self.oneLineForAll(rows)
    }

    /// The same quiet line stands once, under the last of them.
    private static func oneLineForAll(_ rows: [OutboxRow]) -> [OutboxRow] {
        var rows = rows
        var count = 1
        for i in rows.indices {
            guard let line = rows[i].line, !line.asksYou, i + 1 < rows.count, rows[i + 1].line == line else {
                if case let .goes(_, computer)? = rows[i].line { rows[i].line = .goes(count, computer: computer) }
                count = 1
                continue
            }
            rows[i].line = nil
            count += 1
        }
        return rows
    }

    /// Changes whenever a message comes, goes, or changes its state or its buttons: then none of their
    /// buttons takes a touch for a moment (`OutboxTouch`).
    public var mark: SettleMark { SettleMark(id: waiting.map(\.mark).joined(separator: "\n")) }

    /// "25 min", "3 h", "2 days". A clock that went back says 0 min.
    static func age(_ seconds: TimeInterval) -> String {
        let minutes = max(0, Int(seconds / 60))
        if minutes < 60 { return "\(minutes) min" }
        if minutes < 24 * 60 { return "\(minutes / 60) h" }
        let days = minutes / (24 * 60)
        return days == 1 ? "1 day" : "\(days) days"
    }
}

/// Whether a tap on a waiting message's button was meant for what it does now. It counts only if the
/// finger came down after the buttons had stood for `Settling.milliseconds`, and nothing changed since.
/// Nothing pressed before that is kept and done later.
public struct OutboxTouch: Equatable, Sendable {
    /// What the buttons are, and since when they are drawn so; nil while they are not drawn yet.
    private var mark = SettleMark(id: "")
    private var drawn: Date?
    private var counts: Bool?
    private var lifted: Date?

    public init() {}

    private static let settle = TimeInterval(Settling.milliseconds) / 1000

    /// The messages are others now; the screen does not show it yet.
    public mutating func change(to next: SettleMark) {
        guard next != mark else { return }
        mark = next
        drawn = nil
        if counts != nil { counts = false }
    }

    /// The screen shows them.
    public mutating func drew(_ shown: SettleMark, at now: Date) {
        if shown == mark, drawn == nil { drawn = now }
    }

    public mutating func down(at now: Date) {
        counts = stands(now)
        lifted = nil
    }

    public mutating func up(at now: Date) { lifted = now }

    /// A button says it was pressed. Without a finger (VoiceOver, a keyboard) the press itself is the moment.
    public func takes(at now: Date) -> Bool {
        if let counts, lifted.map({ now.timeIntervalSince($0) < Self.settle }) ?? true { return counts && drawn != nil }
        return stands(now)
    }

    private func stands(_ now: Date) -> Bool {
        guard let drawn else { return false }
        return now.timeIntervalSince(drawn) >= Self.settle
    }
}
