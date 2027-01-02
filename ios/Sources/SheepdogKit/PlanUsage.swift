import Foundation

/// What is left of the user's own subscriptions, for the page Usage and the line on New agent (the
/// daemon's dev/reference/ws-contract.md "Subscription left", features `plan-usage` and `usage-page`).
public struct PlanUsage: Codable, Equatable, Sendable {
    public struct Window: Codable, Equatable, Sendable {
        /// The window's length: 300 is 5 hours, 10080 a week.
        public var minutes: Int
        /// The one model it is for; nil for all.
        public var model: String?
        /// The group of models it is for (Antigravity); nil for all.
        public var group: String?
        /// Percent.
        public var left: Int
        /// Nil when it was not said.
        public var resetsAt: Date?
        /// When `left` was true; nil for now.
        public var asOf: Date?

        public init(minutes: Int, model: String? = nil, group: String? = nil, left: Int, resetsAt: Date?, asOf: Date? = nil) {
            self.minutes = minutes
            self.model = model
            self.group = group
            self.left = left
            self.resetsAt = resetsAt
            self.asOf = asOf
        }

        enum CodingKeys: String, CodingKey {
            case minutes, model, group, left
            case resetsAt = "resets_at"
            case asOf = "as_of"
        }

        /// "5 hours", "Week, Fable"; nil for a length without a word.
        public var name: String? {
            guard let length = [300: "5 hours", 10080: "Week"][minutes] else { return nil }
            return ([length] + [model, group].compactMap { $0 }.filter { !$0.isEmpty }).joined(separator: ", ")
        }
    }

    public var windows: [Window]
    /// The program was asked and did not say it.
    public var failed: Bool?

    public init(windows: [Window], failed: Bool? = nil) {
        self.windows = windows
        self.failed = failed
    }

    /// What one limit says. After its time there is no number: it is about a limit that is over.
    public struct Limit: Equatable, Sendable {
        public var name: String
        public var left: Int?
        /// Under 10 per cent: red.
        public var low: Bool
        public var text: String

        /// "62% left"; nil at 0 and after its time.
        public var number: String? { left.flatMap { $0 > 0 ? "\($0)% left" : nil } }
    }

    public func limits(_ clock: UsageClock) -> [Limit] {
        windows.compactMap { window -> Limit? in
            guard let name = window.name else { return nil }
            if let at = window.resetsAt, at <= clock.now {
                return Limit(name: name, left: nil, low: false, text: "Full again since \(clock.moment(at)), not read yet.")
            }
            if window.left <= 0 {
                return Limit(name: name, left: 0, low: true, text: window.resetsAt.map { "Nothing left until \(clock.moment($0))" } ?? "Nothing left")
            }
            let text = window.left >= 100 ? "Nothing used yet" : window.resetsAt.map { "Full again \(clock.again($0))" } ?? ""
            return Limit(name: name, left: window.left, low: window.left < 10, text: text)
        }
    }

    /// "11:20" when the numbers are an hour old or more. `read`: when this phone got them.
    public func asOf(_ clock: UsageClock, read: Date? = nil) -> String? {
        guard let at = windows.compactMap(\.asOf).first ?? read, clock.now.timeIntervalSince(at) >= 3600 else { return nil }
        return clock.moment(at)
    }

    /// "5 hours: 62% left, full again at 16:10 · as of 11:20", for New agent; nil when there is nothing
    /// to say. A limit of one model shows only when that model is picked, and one that is over never.
    public func line(model: String, now: Date, calendar: Calendar = .current, locale: Locale = .app()) -> String? {
        let clock = UsageClock(now: now, calendar: calendar, locale: locale)
        let picked = windows.filter { window in window.model.map { model.lowercased().contains($0.lowercased()) } ?? true }
        let parts = PlanUsage(windows: picked).limits(clock).compactMap { limit -> String? in
            guard let left = limit.left else { return nil }
            let text = limit.text.prefix(1).lowercased() + limit.text.dropFirst()
            guard left < 100, let number = limit.number else { return "\(limit.name): \(text)" }
            return "\(limit.name): " + [number, text].filter { !$0.isEmpty }.joined(separator: ", ")
        }
        guard !parts.isEmpty else { return nil }
        return (parts + [asOf(clock).map { "as of \($0)" }].compactMap { $0 }).joined(separator: " · ")
    }
}

/// Times as a person says them beside now, in the reader's own zone.
public struct UsageClock {
    public var now: Date
    public var calendar: Calendar
    public var locale: Locale

    public init(now: Date, calendar: Calendar = .current, locale: Locale = .app()) {
        self.now = now
        self.calendar = calendar
        self.locale = locale
    }

    private static let day: TimeInterval = 24 * 60 * 60

    /// "16:10" within a day, "Monday, 9:00" within a week, else "8 January".
    public func moment(_ date: Date) -> String {
        let away = abs(date.timeIntervalSince(now))
        if away < Self.day { return text(date, "jm") }
        return away < 7 * Self.day ? "\(text(date, "EEEE")), \(text(date, "jm"))" : text(date, "dMMMM")
    }

    /// "at 16:10", "on Monday, 9:00".
    public func again(_ date: Date) -> String {
        (date.timeIntervalSince(now) < Self.day ? "at " : "on ") + moment(date)
    }

    private func text(_ date: Date, _ template: String) -> String {
        let formatter = DateFormatter()
        formatter.locale = locale
        formatter.calendar = calendar
        formatter.timeZone = calendar.timeZone
        formatter.setLocalizedDateFormatFromTemplate(template)
        return formatter.string(from: date)
    }
}

/// A program of `GET /api/usage/kinds`.
public struct UsageProgram: Codable, Equatable, Identifiable, Sendable {
    public var kind: String
    public var name: String
    public var id: String { kind }

    public init(kind: String, name: String) {
        self.kind = kind
        self.name = name
    }
}

extension DaemonClient {
    /// `POST /api/usage/{kind}`: for Claude Code the daemon has the program
    /// itself ask, which takes some seconds, 15 at most.
    public func planUsage(kind: String) async throws -> PlanUsage {
        var request = try self.request(path: "/api/usage/\(kind)", method: "POST", body: Data("{}".utf8))
        request.timeoutInterval = 20
        let (data, response) = try await perform(request)
        guard let http = response as? HTTPURLResponse, http.statusCode == 200 else { throw DaemonError.malformed("no usage") }
        return try DaemonClient.decoder.decode(PlanUsage.self, from: data)
    }

    /// `GET /api/usage/kinds`: the programs found on the computer. It starts none.
    public func usagePrograms() async throws -> [UsageProgram] {
        struct Answer: Decodable { var kinds: [UsageProgram] }
        let (data, response) = try await perform(request(path: "/api/usage/kinds"))
        guard let http = response as? HTTPURLResponse, http.statusCode == 200 else { throw DaemonError.malformed("no usage") }
        return try DaemonClient.decoder.decode(Answer.self, from: data).kinds
    }
}
