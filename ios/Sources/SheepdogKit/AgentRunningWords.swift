import Foundation

// All words of background work and of the usage limit. Sheepdog never goes on by itself after a limit, and
// no word here says so.

/// The clock that words are said by. A list that is only kept is said by the time it was last live.
public struct WordClock: Sendable {
    public var now: Date
    public var calendar: Calendar
    public var locale: Locale

    public init(now: Date, calendar: Calendar = .current, locale: Locale = .app()) {
        self.now = now
        self.calendar = calendar
        self.locale = locale
    }

    private func text(_ date: Date, _ template: String) -> String {
        let formatter = DateFormatter()
        formatter.locale = locale
        formatter.calendar = calendar
        formatter.timeZone = calendar.timeZone
        formatter.setLocalizedDateFormatFromTemplate(template)
        return formatter.string(from: date)
    }

    /// A day of the week names one day only within the week.
    private func isNear(_ date: Date) -> Bool {
        let days = calendar.dateComponents([.day], from: calendar.startOfDay(for: now), to: calendar.startOfDay(for: date)).day ?? 0
        return abs(days) < 7
    }

    /// "16:10", "Mon 9:00".
    func short(_ date: Date) -> String {
        if calendar.isDate(date, inSameDayAs: now) { return text(date, "jm") }
        return "\(text(date, isNear(date) ? "EEE" : "dMMM")) \(text(date, "jm"))"
    }

    /// "16:10", "Monday, 9:00".
    func long(_ date: Date) -> String {
        if calendar.isDate(date, inSameDayAs: now) { return text(date, "jm") }
        return "\(text(date, isNear(date) ? "EEEE" : "dMMMM")), \(text(date, "jm"))"
    }

    /// "at 14:12", "on Monday, 9:00".
    func at(_ date: Date) -> String { (calendar.isDate(date, inSameDayAs: now) ? "at " : "on ") + long(date) }
}

/// Words that stand alone.
public enum BackgroundWords {
    /// The list, and its item in the ⋯ menu.
    public static let title = "Background work"
    public static let ended = "Ended"
    public static let reading = "Reading…"
    public static let failed = "Could not read this."
    public static let again = "Try again"
    public static let nothing = "Nothing runs."
    public static let lastOutput = "Last output"
    public static let noOutput = "No output to show."
    public static let answer = "Answer"

    public static func loads(_ computer: String) -> String { "Loads when \(computer) is connected." }
}

extension RunningCounts {
    /// "1 command", "2 sub-agents", "3 things".
    public var things: String {
        let noun = agents == 0 ? "command" : commands == 0 ? "sub-agent" : "thing"
        return "\(total) \(noun)\(total == 1 ? "" : "s")"
    }

    private func verb(_ still: Bool) -> String { (still ? "still " : "") + (total == 1 ? "runs" : "run") }

    /// "2 sub-agents run", and "1 command still runs" once the turn is over.
    public func words(still: Bool) -> String { "\(things) \(verb(still))" }

    /// "1 command failed".
    public var failedWords: String { "\(things) failed" }
    /// "1 failed", beside a plan and on the iPad's sidebar.
    public var failedShort: String { "\(total) failed" }

    /// "2 run", "1 still runs".
    public func short(still: Bool) -> String { "\(total) \(verb(still))" }
}

extension AgentStanding {
    /// In the place of the state; nil where the state and its time stand. `isLong` for the largest text,
    /// where nothing is cut.
    public func words(isLong: Bool = false, _ clock: WordClock) -> String? {
        switch self {
        case .plain: nil
        case let .stillRuns(counts): "Done, " + (isLong ? counts.words(still: true) : counts.short(still: true))
        case let .limit(limit): limit.words(isLong: isLong, clock)
        }
    }

    /// For VoiceOver, after the agent's name.
    public func spoken(_ clock: WordClock) -> String? {
        switch self {
        case .plain: nil
        case let .stillRuns(counts): "done, " + counts.words(still: true)
        case let .limit(limit):
            limit.isOver(at: clock.now) ? "its usage limit is over" : limit.words(isLong: true, clock).lowercasedFirst
        }
    }
}

extension UsageLimit {
    /// "Limit until 16:10", and long "Usage limit until Monday, 9:00". After its time no time is said.
    public func words(isLong: Bool, _ clock: WordClock) -> String {
        if which == .credit { return "Out of credit" }
        guard let resetsAt else { return "Usage limit" }
        if isOver(at: clock.now) { return "Limit is over" }
        return isLong ? "Usage limit until \(clock.long(resetsAt))" : "Limit until \(clock.short(resetsAt))"
    }
}

/// The card above the field of an agent that a usage limit stopped.
public struct UsageLimitNotice: Equatable, Sendable {
    public var title: String
    public var text: String
    /// What is left is worth a look, and the page Usage knows the program.
    public var offersUsage: Bool

    /// - Parameter name: the agent's.
    public init(_ limit: UsageLimit, name: String, kind: String?, _ clock: WordClock) {
        title = limit.words(isLong: true, clock)
        offersUsage = ["claude", "codex", "agy"].contains(kind)
        if limit.which == .credit {
            text = "Add credit to \(kind == "claude" ? "your Claude account" : "its account"), then write to \(name)."
        } else if limit.isOver(at: clock.now) {
            title = "The limit is over"
            text = "Write to \(name) to go on."
            offersUsage = false
        } else {
            let what = switch limit.which {
            case .session: "The 5-hour limit is used up."
            case .week: "The weekly limit is used up."
            default: "A limit is used up."
            }
            text = "\(what) \(name) will not go on by itself."
        }
    }
}

extension RunningItem {
    public var kindWord: String { kind == .agent ? "Sub-agent" : "Command" }

    /// Its title, else what it is.
    public var name: String { title.trimmed.nonEmpty ?? kindWord }

    private var isRunning: Bool { state == .running }

    /// "done", "failed", "stopped", with the time it ended.
    private func endLine(_ time: (Date) -> String) -> String { [state.rawValue, ended.map(time)].compactMap { $0 }.joined(separator: " ") }

    /// Under its name in the list. Without a connection nobody knows whether it still runs, and no time goes on.
    public func line(isOffline: Bool = false, _ clock: WordClock) -> String {
        switch state {
        case .running: isOffline ? kindWord : "\(kindWord) · \(began.map { Agent.duration(clock.now.timeIntervalSince($0)) } ?? "running")"
        case .unknown: "\(kindWord) · state not known"
        default: "\(kindWord) · \(endLine(clock.short))"
        }
    }

    /// "Run the browser tests, command, failed at 14:12."
    public func spoken(isOffline: Bool = false, _ clock: WordClock) -> String {
        let state: String? = switch self.state {
        case .running: isOffline ? nil : stateLine(clock).lowercasedFirst
        case .unknown: "state not known"
        default: endLine(clock.at)
        }
        return [name, kindWord.lowercased(), state].compactMap { $0 }.joined(separator: ", ") + "."
    }

    /// On its own page: "Running for 12 min", "Failed at 14:12, after 2 min".
    public func stateLine(_ clock: WordClock) -> String {
        switch state {
        case .running:
            let time = began.map { clock.now.timeIntervalSince($0) } ?? 0
            return time < 60 ? "Running" : "Running for \(Agent.duration(time))"
        case .unknown:
            return "State not known"
        default:
            let took = began.flatMap { from in ended.map { $0.timeIntervalSince(from) } } ?? 0
            return endLine(clock.at).capitalizedFirst + (took < 60 ? "" : ", after \(Agent.duration(took))")
        }
    }

    /// Of something whose end nobody wrote: "Started at 13:40. Its end was not recorded."
    public func startLine(_ clock: WordClock) -> String? {
        guard state == .unknown else { return nil }
        return (began.map { "Started \(clock.at($0)). " } ?? "") + "Its end was not recorded."
    }

    /// What stands where a command's output or a sub-agent's answer would.
    public var nothingLine: String {
        if kind == .command { return BackgroundWords.noOutput }
        return isRunning ? "No answer yet." : "Its answer is in the chat."
    }

    public var shownAnswer: String? { answer?.trimmed.nonEmpty }

    /// A command's own words, unless its title is the same. They can be copied, so nothing is put in between.
    public var shownCommand: String? {
        guard let text = command?.trimmed.nonEmpty, text != title.trimmed else { return nil }
        return text
    }

    public var shownOutput: String? { output?.trimmingCharacters(in: .newlines).nonEmpty }
}

extension String {
    /// For a sentence that goes on.
    fileprivate var lowercasedFirst: String { prefix(1).lowercased() + dropFirst() }
}
