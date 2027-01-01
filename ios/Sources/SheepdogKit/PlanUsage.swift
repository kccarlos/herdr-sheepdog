import Foundation

/// What is left of the user's own subscription with Claude Code or Codex, for
/// the line on New agent (the daemon's dev/reference/ws-contract.md "Subscription left",
/// feature `plan-usage`).
public struct PlanUsage: Codable, Equatable, Sendable {
    public struct Window: Codable, Equatable, Sendable {
        /// The window's length: 300 is 5 hours, 10080 a week.
        public var minutes: Int
        /// The one model it is for; nil for all.
        public var model: String?
        /// Percent.
        public var left: Int
        public var resetsAt: Date
        /// When `left` was true; nil for now.
        public var asOf: Date?

        enum CodingKeys: String, CodingKey {
            case minutes, model, left
            case resetsAt = "resets_at"
            case asOf = "as_of"
        }
    }

    public var windows: [Window]

    /// "5 hours: 62% left, resets 3:45 PM · Week: 81% left, resets Mon"; nil
    /// when there is nothing to say. A window of one model shows only when that
    /// model is picked, one that has started again never. Numbers of an hour ago
    /// or more end it with " · as of 3 hours ago".
    public func line(model: String, now: Date, calendar: Calendar = .current, locale: Locale = .app()) -> String? {
        let parts = windows.compactMap { window -> String? in
            let names = [300: "5 hours", 10080: "Week"]
            guard var name = names[window.minutes], window.resetsAt > now else { return nil }
            if let only = window.model {
                guard model.lowercased().contains(only.lowercased()) else { return nil }
                name += ", \(only)"
            }
            let formatter = DateFormatter()
            formatter.locale = locale
            formatter.calendar = calendar
            formatter.timeZone = calendar.timeZone
            formatter.setLocalizedDateFormatFromTemplate(window.resetsAt.timeIntervalSince(now) < 24 * 60 * 60 ? "jm" : "EEE")
            return "\(name): \(window.left)% left, resets \(formatter.string(from: window.resetsAt))"
        }
        guard !parts.isEmpty else { return nil }
        return (parts + [Self.age(windows.first?.asOf, now: now)].compactMap { $0 }).joined(separator: " · ")
    }

    private static func age(_ asOf: Date?, now: Date) -> String? {
        guard let asOf else { return nil }
        let hours = Int(now.timeIntervalSince(asOf) / 3600)
        guard hours > 0 else { return nil }
        let (count, unit) = hours < 24 ? (hours, "hour") : (hours / 24, "day")
        return "as of \(count) \(unit)\(count == 1 ? "" : "s") ago"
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
}
