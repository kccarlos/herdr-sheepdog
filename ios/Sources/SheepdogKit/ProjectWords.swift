import Foundation

// What a project's pages say, as values: the sign and the words of the line, the queue of what waits for
// the owner, the field's states and the one notice above it.

/// The small sign beside a project or a thread: the shape first, the colour second.
public enum ProjectSign: Equatable, Sendable {
    case needsYou
    /// How far, from 0 to 1.
    case working(Double)
    case returned
    case checked
    case failed
    case stopped
    /// Waits for a time, or went quiet.
    case quiet
    case gone
    case idle

    public init(_ head: ProjectHead, isNew: Bool) {
        guard !head.notStarted else {
            self = .quiet
            return
        }
        switch head.lineKind {
        case .needsYou: self = .needsYou
        case .stopped: self = .stopped
        case .held: self = head.hold == .quota ? .quiet : .stopped
        case .gone: self = .gone
        // The line names a thread that failed, or one that went quiet.
        case .failed: self = head.line.contains(" went quiet") ? .quiet : .failed
        case .working: self = .working(head.steps?.share ?? 0)
        case .ready: self = isNew ? .checked : .idle
        }
    }

    public init(_ thread: ProjectThread) {
        switch thread.status {
        case .waiting: self = .needsYou
        case .starting, .working, .asked, .blocked: self = .working(thread.of > 0 ? Double(thread.done) / Double(thread.of) : 0)
        case .returned: self = thread.checked == nil ? .returned : .checked
        case .failed: self = .failed
        case .stopped, .closed: self = thread.result == nil ? .stopped : thread.checked == nil ? .returned : .checked
        case .silent: self = .quiet
        }
    }

    /// What VoiceOver says of it, where the words beside it do not.
    public var label: String {
        switch self {
        case .needsYou: "Needs you"
        case .working: "Working"
        case .returned: "Returned"
        case .checked: "Done"
        case .failed: "Failed"
        case .stopped: "Stopped"
        case .quiet: "Waiting"
        case .gone: "Not running"
        case .idle: "Ready"
        }
    }
}

extension ProjectHead {
    /// The line; an older computer says "out of quota". Once the limit is over the card below says so at once,
    /// the computer a little later.
    private func said(at now: Date) -> String {
        guard hold == .quota else { return line }
        if lineKind == .held, let holdUntil, holdUntil <= now {
            return "The limit is over" + (line.range(of: " · ").map { String(line[$0.lowerBound...]) } ?? "")
        }
        return line.replacingOccurrences(of: " is out of quota", with: " is at its usage limit")
    }

    /// The line's first part, which is bold, and the rest. Nothing is bold while everything goes well.
    public var lineParts: (strong: String, rest: String) { lineParts(at: Date()) }

    func lineParts(at now: Date) -> (strong: String, rest: String) {
        let line = said(at: now)
        guard lineKind != .working else { return ("", line) }
        guard let dot = line.range(of: " · ") else { return (line, "") }
        return (String(line[..<dot.lowerBound]), String(line[dot.lowerBound...]))
    }

    /// The last line in a list: for a ready project that was opened, since when.
    public func listLine(isNew: Bool, now: Date = Date(), calendar: Calendar = .current) -> String {
        guard isReady, !isNew, let readyAt else { return said(at: now) }
        return "Ready · \(Self.when(readyAt, now: now, calendar: calendar))"
    }

    /// "14:10", "yesterday", "Saturday 2 January".
    public static func when(_ date: Date, now: Date = Date(), calendar: Calendar = .current) -> String {
        if calendar.isDate(date, inSameDayAs: now) { return date.appFormatted(date: .omitted, time: .shortened) }
        let day = ConversationTimeline.dayTitle(date, now: now, calendar: calendar)
        return day == "Yesterday" ? "yesterday" : day
    }

    /// Beside the name on a card that needs you: "2 working".
    public var workingWords: String? { threads.working > 0 ? "\(threads.working) working" : nil }

    /// The name of a program, for people.
    public static func program(_ kind: String) -> String {
        switch kind {
        case "", "claude": "Claude Code"
        case "codex": "Codex"
        default: kind.capitalizedFirst
        }
    }
}

extension ProjectThread {
    private static func time(_ date: Date?) -> String? { date?.appFormatted(date: .omitted, time: .shortened) }

    /// Under its name in a list.
    public func line(question: PendingAction? = nil) -> String {
        switch status {
        case .starting: return "Starting"
        case .working: return now.isEmpty ? "Working" : of > 0 ? "\(now) · \(done) of \(of)" : now
        case .waiting: return question?.command?.trimmed.isEmpty == false ? "Wants to run a command" : "Needs you"
        case .asked: return "Asked the lead"
        case .blocked: return "Stuck, and told the lead"
        case .returned:
            guard checked == nil else { return "Checked by the lead" }
            return ["Returned", Self.time(result?.at)].compactMap { $0 }.joined(separator: " ") + " · not checked yet"
        case .silent: return "Went quiet without a result"
        case .stopped: return "Stopped"
        case .failed: return "Stopped with an error"
        case .closed: return "Closed"
        }
    }

    /// Under its name on its own page: what it does, and a fact beside it.
    public var headline: (strong: String, rest: String) {
        switch status {
        case .returned:
            let took = started.flatMap { from in result?.at.map { Agent.duration($0.timeIntervalSince(from)) } }
            return (["Returned", Self.time(result?.at)].compactMap { $0 }.joined(separator: " "), took.map { $0 == "just now" ? "" : "took \($0)" } ?? "")
        case .starting, .working:
            return (Self.time(started).map { "Working since \($0)" } ?? "Working", ProjectHead.program(kind))
        default:
            return (line(), ProjectHead.program(kind))
        }
    }

    /// Under a result: what the lead says of it, and what is missing.
    public var resultFoot: String {
        guard let checked else { return ["Not checked yet", result?.leftOutWords].compactMap { $0 }.joined(separator: " · ") }
        let words = checked.text.trimmed
        return words.isEmpty ? "Checked by the lead" : "Checked by the lead: \(words.prefix(1).lowercased() + words.dropFirst())"
    }
}

/// One thing that waits for the owner.
public enum ProjectAsk: Equatable, Identifiable, Sendable {
    /// A question on an agent's screen: the approval card and its route answer it. `title` is the thread's,
    /// nil for the lead.
    case permission(PendingAction, run: String?, title: String?)
    case decision(ProjectDecision)

    public var id: String {
        switch self {
        case let .permission(question, _, _): "question.\(question.id)"
        case let .decision(decision): "decision.\(decision.n)"
        }
    }

    private var at: Date {
        switch self {
        case let .permission(question, _, _): question.createdAt ?? .distantPast
        case let .decision(decision): decision.at ?? .distantPast
        }
    }

    /// Permissions and decisions in one queue, the oldest first. `questions` are those of the computer.
    public static func queue(_ detail: ProjectDetail, questions: [PendingAction]) -> [ProjectAsk] {
        let open = Set(detail.head.questionIDs)
        let permissions = questions.filter { open.contains($0.id) }.map { question -> ProjectAsk in
            let thread = detail.threads.first { $0.questionID == question.id || (!question.paneID.isEmpty && $0.paneID == question.paneID) }
            return .permission(question, run: thread?.id, title: thread?.title)
        }
        let decisions = detail.decisions.filter { !$0.isAnswered }.map(ProjectAsk.decision)
        return (permissions + decisions).sorted { ($0.at, $0.id) < ($1.at, $1.id) }
    }

    /// The one a list card shows: what the daemon says is the oldest.
    public static func first(_ head: ProjectHead, questions: [PendingAction]) -> ProjectAsk? {
        if let id = head.asks?.questionID, let question = questions.first(where: { $0.id == id }) {
            let isThread = head.asks?.role == "thread"
            return .permission(question, run: isThread ? head.asks?.run : nil, title: isThread ? head.asks?.title : nil)
        }
        return head.openDecision.map(ProjectAsk.decision)
    }
}

/// The field under a project's conversation: it never offers what it cannot do.
public enum ProjectField: Equatable, Sendable {
    case open
    case closed(String)

    public static let placeholder = "Message the lead"

    /// - Parameter leadAsks: the lead itself waits at a question on its screen.
    public init(_ head: ProjectHead, leadAsks: Bool) {
        if head.archived {
            self = .closed("Take it out of the archive first, then write")
        } else if head.hold == .stopped {
            self = .closed("Continue first, then write")
        } else if head.lead.state == .gone {
            self = .closed("Open the lead first, then write")
        } else if leadAsks {
            self = .closed("Answer the question first")
        } else {
            self = .open
        }
    }
}

/// Why a project does not go on, and the one button that lets it: all of them have one shape.
public struct ProjectNotice: Equatable, Sendable {
    public enum Action: Equatable, Sendable {
        case goOn, reopen, fresh, unarchive
        /// The terminal of this run.
        case terminal(String)

        public var title: String {
            switch self {
            case .goOn: "Continue"
            case .reopen: "Open it again"
            case .fresh: "Start a fresh lead instead"
            case .unarchive: "Take it out of the archive"
            case .terminal: "Open its terminal"
            }
        }
    }

    public var sign: ProjectSign
    public var title: String
    public var text: String
    /// The first is a button, the others are words.
    public var actions: [Action]

    public init(sign: ProjectSign, title: String, text: String, actions: [Action]) {
        self.sign = sign
        self.title = title
        self.text = text
        self.actions = actions
    }

    /// - Parameter notifies: this device gets this computer's notifications.
    public init?(_ detail: ProjectDetail, notifies: Bool, now: Date = Date(), calendar: Calendar = .current) {
        let head = detail.head
        let reports = detail.waiting.reports
        let waits = reports > 0 ? (reports == 1 ? "1 result waits." : "\(reports) results wait.") : nil
        let open = detail.threads.filter(\.status.isOpen).count
        func said(_ parts: String?...) -> String { parts.compactMap { $0 }.joined(separator: " ") }

        if head.archived {
            self.init(sign: .stopped, title: "This project is archived.", text: "Everything is kept, and nothing runs.", actions: [.unarchive])
        } else if head.hold == .stopped {
            guard let stop = detail.stop, !stop.isRunning else { return nil }
            var actions = stop.notStopped.first.map { [Action.terminal($0.run)] } ?? []
            actions.append(.goOn)
            self.init(sign: .stopped, title: Self.stopped(stop), text: said(stop.notStopped.map(\.say).joined(separator: " ").nonEmpty ?? "Nothing starts again until you tap Continue."), actions: actions)
        } else if head.lead.state == .gone {
            self.init(sign: .gone, title: "The lead is not running.",
                      text: said(waits, open > 0 ? "The threads keep working." : "What it said stays here."), actions: [.reopen, .fresh])
        } else if head.hold == .restart {
            self.init(sign: .stopped, title: "Waiting since a restart.",
                      text: said("Nothing goes on by itself.", waits, "A message also continues it."), actions: [.goOn])
        } else if head.hold == .quota {
            let program = ProjectHead.program(head.lead.kind)
            if let until = head.holdUntil, until > now {
                let time = ProjectHead.when(until, now: now, calendar: calendar)
                self.init(sign: .quiet, title: "\(program) is at its usage limit until \(time).",
                          text: said("Nothing is lost.", notifies ? "You get a notification then, and Continue appears here." : "Continue appears here then.",
                                     "Writing to the lead then also continues it."), actions: [])
            } else {
                let isOver = head.holdUntil != nil
                self.init(sign: .quiet, title: isOver ? "The limit is over." : "\(program) is at its usage limit.",
                          text: isOver ? "You can let the project go on." : "Nothing is lost. Continue, or write to the lead, when the limit is over.", actions: [.goOn])
            }
        } else if head.hold == .unsure {
            self.init(sign: .stopped, title: "A message may not have arrived.",
                      text: "Look at the lead's terminal. Continue when all is well there.", actions: [.terminal(head.lead.run), .goOn])
        } else if detail.waiting.why == "owner" {
            self.init(sign: .stopped, title: "The project waits for you.",
                      text: said("It went on by itself for a while.", waits, "A message also continues it."), actions: [.goOn])
        } else {
            return nil
        }
    }

    /// "Stopped the lead and 1 thread."
    static func stopped(_ stop: ProjectStop) -> String {
        let threads = stop.stopped.filter { stop.roles[$0] != "lead" }.count
        let parts = [threads < stop.stopped.count ? "the lead" : nil, threads > 0 ? "\(threads) thread\(threads == 1 ? "" : "s")" : nil].compactMap { $0 }
        return parts.isEmpty ? "Stopped." : "Stopped \(parts.joined(separator: " and "))."
    }
}
