import Foundation

// Later and Put away (dev/reference/ws-contract.md "Later and Put away",
// feature `agent-later`).

/// `attention.later`: a question the user put off. It always has an end.
public struct LaterMark: Codable, Equatable, Sendable {
    public var pendingID: String
    public var until: Date

    enum CodingKeys: String, CodingKey {
        case until
        case pendingID = "pending_id"
    }

    public init(pendingID: String, until: Date) {
        self.pendingID = pendingID
        self.until = until
    }
}

/// The body of `POST /api/agents/{pane_id}/put-away`.
public struct PutAwayRequest: Codable, Equatable, Sendable {
    public static let feature = "agent-later"

    public var on: Bool
    /// The turn the app showed.
    public var turn: Int?

    public init(on: Bool, turn: Int? = nil) {
        self.on = on
        self.turn = turn
    }
}

/// The body of `POST /api/agents/{pane_id}/later`: until when, or `off`.
public struct LaterRequest: Codable, Equatable, Sendable {
    public var pendingID: String
    public var until: Date?
    public var off: Bool?

    enum CodingKeys: String, CodingKey {
        case until, off
        case pendingID = "pending_id"
    }

    public init(pendingID: String, until: Date? = nil, off: Bool? = nil) {
        self.pendingID = pendingID
        self.until = until
        self.off = off
    }
}

/// The answer of both routes. `undo` is the body that puts back what was there.
public struct RowMoved<Undo: Codable & Equatable & Sendable>: Codable, Equatable, Sendable {
    public var attention: AgentAttention
    public var undo: Undo

    public init(attention: AgentAttention, undo: Undo) {
        self.attention = attention
        self.undo = undo
    }
}

extension AgentAttention {
    /// Whether the user put the question `pendingID` off and its time has not
    /// come. Another question of the same agent is not put off. Every list, count
    /// and row asks this.
    public func putsOff(_ pendingID: String?, now: Date = Date()) -> Bool {
        guard let later, later.pendingID == pendingID else { return false }
        return now < later.until
    }
}

extension Sequence where Element == Agent {
    /// The same for a question of a list:
    /// such a question is not counted, not "1 of 3" and not "Next". `self` are
    /// the agents of the question's own computer. It can still be answered.
    public func putsOff(_ question: PendingAction, now: Date = Date()) -> Bool {
        first { $0.paneID == question.paneID }?.attention?.putsOff(question.id, now: now) ?? false
    }
}

extension Agent {
    /// Its question is put off: it is in no list and no count of those who wait.
    public var isPutOff: Bool { attention.map { $0.putsOff($0.later?.pendingID) } ?? false }
    /// Its row is on the page Later or Put away, not in the list.
    public var isMovedAway: Bool { isPutOff || attention?.putAway == true }

    /// In place of its state: where it is, or that it has come back.
    public var movedWord: String? {
        if isPutOff { return LaterWords.later }
        if attention?.putAway == true { return LaterWords.putAway }
        return attention?.backFromLater == true ? LaterWords.back : nil
    }

    /// What can be done with its row. An open question comes before the group: agy
    /// says done at its approval prompts. Nil while it works, for a session one can
    /// only look at, for a project's agents, and where it waits without a question
    /// Sheepdog can show. `questions` are its computer's.
    public func rowMove(questions: [PendingAction]) -> RowMove? {
        guard let attention, !isViewOnly, project == nil, !isFactoryAgent, !isMovedAway else { return nil }
        if let question = questions.first(where: { $0.paneID == paneID && $0.factory == nil }) { return .later(pendingID: question.id) }
        return attention.group == .done ? .putAway(turn: attention.turn ?? 0) : nil
    }
}

public enum RowMove: Equatable, Sendable {
    case putAway(turn: Int)
    case later(pendingID: String)

    public var title: String {
        if case .putAway = self { return LaterWords.putAway }
        return LaterWords.later
    }

    public var symbol: String {
        if case .putAway = self { return "tray" }
        return "clock"
    }
}

/// When a question comes back, as the menu offers it. The app sends the instant.
public struct LaterTime: Equatable, Identifiable, Sendable {
    public enum Kind: String, Sendable { case hour, evening, morning }

    public var kind: Kind
    public var title: String
    public var until: Date
    public var id: String { kind.rawValue }

    static let eveningHour = 18
    /// Later than this "this evening" is no longer offered.
    static let eveningEnds = 17

    /// In 1 hour, this evening, and the next 8:00, which after midnight is
    /// "This morning" (`MuteChoice.until`, the daemon's `UntilTomorrowMorning`).
    public static func choices(from now: Date, calendar: Calendar = .current) -> [LaterTime] {
        var times = [LaterTime(kind: .hour, title: "In 1 hour", until: now.addingTimeInterval(MuteChoice.hourLength))]
        if calendar.component(.hour, from: now) < eveningEnds,
           let evening = calendar.date(bySettingHour: eveningHour, minute: 0, second: 0, of: now) {
            times.append(LaterTime(kind: .evening, title: "This evening", until: evening))
        }
        if let morning = MuteChoice.tomorrowMorning.until(from: now, calendar: calendar) {
            let today = calendar.isDate(morning, inSameDayAs: now)
            times.append(LaterTime(kind: .morning, title: today ? "This morning" : "Tomorrow morning", until: morning))
        }
        return times
    }
}

/// The words of Later and Put away.
public enum LaterWords {
    public static let later = "Later"
    public static let putAway = "Put away"
    public static let back = "Back from Later"
    public static let bringBack = "Bring back"
    public static let laterFoot = "A row comes back at its time, or earlier when the agent goes on or asks something else. Tap a row to open the agent; you can answer there at any time."
    public static let putAwayFoot = "An agent comes back by itself when it works again or needs you. Put away does not close it."

    public static func keepsWaiting(_ name: String) -> String { "\(name) keeps waiting. Nothing is answered." }
    public static func isPutAway(_ name: String) -> String { "\(name) is put away" }

    /// "Shop tests is back at 18:00", "Shop tests is back tomorrow, 8:00".
    public static func isBack(_ name: String, _ until: Date, now: Date = Date(), calendar: Calendar = .current, locale: Locale = .app()) -> String {
        "\(name) is back \(calendar.isDate(until, inSameDayAs: now) ? "at " : "")\(at(until, now: now, calendar: calendar, locale: locale))"
    }

    /// "Back today, 18:00", on the page.
    public static func backLine(_ until: Date, now: Date = Date(), calendar: Calendar = .current, locale: Locale = .app()) -> String {
        "Back \(calendar.isDate(until, inSameDayAs: now) ? "today, " : "")\(at(until, now: now, calendar: calendar, locale: locale))"
    }

    /// Beside "Later (2)": "next at 18:00"; with only one its time, "18:00".
    public static func next(_ marks: [LaterMark], now: Date = Date(), calendar: Calendar = .current, locale: Locale = .app()) -> String? {
        guard let first = marks.map(\.until).min() else { return nil }
        let time = at(first, now: now, calendar: calendar, locale: locale)
        if marks.count < 2 { return time }
        return calendar.isDate(first, inSameDayAs: now) ? "next at \(time)" : "next \(time)"
    }

    /// "18:00", "tomorrow, 8:00" or "Monday, 8:00".
    static func at(_ date: Date, now: Date, calendar: Calendar, locale: Locale) -> String {
        func text(_ template: String) -> String {
            let formatter = DateFormatter()
            formatter.locale = locale
            formatter.calendar = calendar
            formatter.timeZone = calendar.timeZone
            formatter.setLocalizedDateFormatFromTemplate(template)
            return formatter.string(from: date)
        }
        if calendar.isDate(date, inSameDayAs: now) { return text("jm") }
        let tomorrow = calendar.date(byAdding: .day, value: 1, to: now).map { calendar.isDate(date, inSameDayAs: $0) } ?? false
        return "\(tomorrow ? "tomorrow" : text("EEEE")), \(text("jm"))"
    }

    /// Nothing was saved. Only a computer that gave no answer is worth another try.
    public static func failure(_ error: Error, computer: String) -> (text: String, again: Bool) {
        switch error as? DaemonError {
        case .rejected(409, _)?: return ("Not saved. The agent has gone on since.", false)
        case let .rejected(_, message)? where !message.isEmpty:
            return ("Not saved. \(message.prefix(1).uppercased())\(message.dropFirst())\(message.hasSuffix(".") ? "" : ".")", false)
        default: return ("Not saved. \(computer) did not answer.", true)
        }
    }
}

/// One change of a row, as it goes to the daemon.
public enum RowRequest: Equatable, Sendable {
    case putAway(PutAwayRequest)
    case later(LaterRequest)

    /// How the agent's attention looks once it is taken.
    public func applied(to attention: AgentAttention) -> AgentAttention {
        var next = attention
        switch self {
        case let .putAway(request):
            next.putAway = request.on
            if request.on {
                next.unread = false
                next.seen = request.turn ?? next.seen
            }
        case let .later(request):
            next.backFromLater = false
            next.later = request.off == true ? nil : request.until.map { LaterMark(pendingID: request.pendingID, until: $0) }
        }
        return next
    }

    /// Takes the change back where the computer's own `undo` never came.
    public var contrary: RowRequest {
        switch self {
        case let .putAway(request): return .putAway(PutAwayRequest(on: !request.on, turn: request.turn))
        case let .later(request): return .later(LaterRequest(pendingID: request.pendingID, off: true))
        }
    }

    /// Brings a moved row back from its page.
    public static func bringBack(_ agent: Agent) -> RowRequest? {
        if let later = agent.attention?.later { return .later(LaterRequest(pendingID: later.pendingID, off: true)) }
        return agent.attention?.putAway == true ? .putAway(PutAwayRequest(on: false)) : nil
    }
}

/// What the daemon says of a row it moved.
public struct MovedRow: Equatable, Sendable {
    public var attention: AgentAttention
    public var undo: RowRequest
}

extension ActionRunner.Kind {
    /// A row that was moved: after 4 s without an answer it comes back.
    public static let row = ActionRunner.Kind(timeout: 4)
}

extension DaemonClient {
    /// `POST /api/agents/{pane}/put-away` or `/later`: the agent's attention
    /// now, and the request that puts back what was there.
    public func moveRow(paneID: String, _ change: RowRequest) async throws -> MovedRow {
        switch change {
        case let .putAway(body):
            let moved: RowMoved<PutAwayRequest> = try await postRow(paneID, "put-away", body)
            return MovedRow(attention: moved.attention, undo: .putAway(moved.undo))
        case let .later(body):
            let moved: RowMoved<LaterRequest> = try await postRow(paneID, "later", body)
            return MovedRow(attention: moved.attention, undo: .later(moved.undo))
        }
    }

    private func postRow<Body: Encodable, Reply: Decodable>(_ paneID: String, _ suffix: String, _ body: Body) async throws -> Reply {
        let encoder = JSONEncoder()
        encoder.dateEncodingStrategy = .iso8601
        let request = try request(encodedPath: DaemonClient.agentPath(paneID: paneID, suffix: suffix), method: "POST", body: encoder.encode(body))
        let (reply, response) = try await perform(request)
        try checkSpace(data: reply, response: response)
        guard let moved = try? DaemonClient.decoder.decode(Reply.self, from: reply) else { throw DaemonError.malformed("the moved row did not decode") }
        return moved
    }
}
