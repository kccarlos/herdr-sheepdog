import Foundation

// What a project's pages say, as values: the sign and the words of the line, the queue of what waits for
// the owner, the field's states and the one notice above it.

/// The small sign beside a project or a thread: the shape first, the colour second.
public enum ProjectSign: Equatable, Sendable {
    case needsYou
    /// How far, from 0 to 1; 0 where nobody knows. It stands still.
    case working(Double)
    /// It works, and nobody knows how far: the same, and it turns.
    case turning
    case starting
    /// A thread waits for the lead's answer.
    case lead
    /// It does not go on until the owner says so.
    case pause
    case returned
    case checked
    case failed
    case stopped
    /// Waits for a time, or went quiet.
    case quiet
    case gone
    case idle

    public init(_ head: ProjectHead, isNew: Bool, now: Date = Date()) {
        guard !head.notStarted else {
            self = .quiet
            return
        }
        switch head.lineKind {
        case .needsYou: self = .needsYou
        case .stopped: self = .stopped
        case .held: self = head.place(at: now) == .you ? .pause : .quiet
        case .gone: self = .gone
        case .failed: self = .failed
        case .working:
            let waits = head.threads.waiting > 0 && head.threads.working == 0 && ![.working, .starting].contains(head.lead.state)
            self = Self.works(head.steps?.done ?? 0, of: head.steps?.of ?? 0, turns: !waits)
        case .ready: self = isNew ? .checked : .idle
        }
    }

    public init(_ thread: ProjectThread) {
        switch thread.status {
        case .waiting: self = .needsYou
        case .starting: self = .starting
        case .working: self = Self.works(thread.done, of: thread.of, turns: true)
        case .asked, .blocked: self = .lead
        case .returned: self = thread.checked == nil ? .returned : .checked
        case .failed: self = .failed
        case .stopped: self = .stopped
        case .closed: self = thread.checked != nil ? .checked : thread.result == nil ? .stopped : .returned
        case .silent: self = .quiet
        }
    }

    /// With steps the arc says how far, and is there from the first one on.
    private static func works(_ done: Int, of: Int, turns: Bool) -> ProjectSign {
        guard of > 0 else { return turns ? .turning : .working(0) }
        return .working(min(1, max(0.06, Double(done) / Double(of))))
    }

    /// What VoiceOver says of it, where the words beside it do not.
    public var label: String {
        switch self {
        case .needsYou: "Needs you"
        case .working, .turning: "Working"
        case .starting: "Starting"
        case .lead: "Waits for the lead"
        case .pause: "Waits for you"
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
    /// Where it stands in the list. A limit that is over waits for the owner at once, the computer says it
    /// a little later; an older one says nothing at all.
    public func place(at now: Date = Date()) -> ProjectGroup {
        if hold == .quota, lineKind == .held, let holdUntil, holdUntil <= now { return .you }
        if let group { return group }
        switch lineKind {
        case .needsYou, .gone: return .you
        case .held: return hold == .quota ? .rest : .you
        case .working: return .working
        case .stopped, .failed, .ready: return .rest
        }
    }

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

    /// The last line in a list: one thing. For a ready project that was opened, since when.
    public func listLine(isNew: Bool, now: Date = Date(), calendar: Calendar = .current) -> String {
        let line = said(at: now)
        let first = line.range(of: " · ").map { String(line[..<$0.lowerBound]) } ?? line
        guard !notStarted else { return line }
        switch lineKind {
        case .working: return line
        case .ready:
            if suggested > 0 { return "Ready · \(suggested) suggested" }
            guard !isNew, let readyAt else { return line }
            return "Ready · \(Self.when(readyAt, now: now, calendar: calendar))"
        case .stopped:
            guard let lastAt, !archived, !calendar.isDate(lastAt, inSameDayAs: now) else { return first }
            return "\(first) · \(Self.when(lastAt, now: now, calendar: calendar))"
        case .needsYou, .held, .gone, .failed: return first
        }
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

    /// " by you", as far as Sheepdog knows who ended it.
    private var ender: String { ["owner": " by you", "lead": " by the lead"][endedBy] ?? "" }

    /// Where it is, in a few words.
    public var line: String {
        switch status {
        case .starting: return "Starting"
        case .working: return of > 0 ? "\(done) of \(of)" + (now.isEmpty ? "" : " · \(now)") : "Working"
        case .waiting: return "Needs you"
        case .asked, .blocked: return "Waits for the lead"
        case .silent: return "Quiet, no result"
        case .failed: return "Stopped with an error"
        case .stopped: return "Stopped" + ender
        case .returned, .closed:
            if checked != nil { return "Done" }
            return result == nil && status == .closed ? "Closed" + ender : ["Returned", Self.time(result?.at)].compactMap { $0 }.joined(separator: " ")
        }
    }

    /// The same in one or two words, at the end of its row.
    public var shortLine: String {
        switch status {
        case .working where of > 0: return "\(done) of \(of)"
        case .returned where checked == nil, .closed where checked == nil && result != nil: return "Returned"
        case .silent: return "Quiet"
        case .failed: return "Error"
        default: return line
        }
    }

    /// Under its name on its own page: what it does, and a fact beside it.
    public var headline: (strong: String, rest: String) {
        func lasted(_ word: String, _ end: Date?) -> String? {
            guard let started, let end else { return nil }
            let time = Agent.duration(end.timeIntervalSince(started))
            return time == "just now" ? nil : "\(word) \(time)"
        }
        func since(_ words: String, _ time: Date?) -> String { [words, Self.time(time)].compactMap { $0 }.joined(separator: " ") }
        let program = ProjectHead.program(kind)
        switch status {
        case .returned, .closed:
            guard let result else { return (since(line, ended), lasted("worked", ended) ?? program) }
            return (since(checked == nil ? "Returned" : "Done", result.at), lasted("took", result.at) ?? "")
        case .working:
            guard let from = Self.time(started) else { return (line, program) }
            return of > 0 ? ("\(done) of \(of)", "working since \(from)") : ("Working since \(from)", program)
        case .waiting: return (line, of > 0 ? "step \(min(done + 1, of)) of \(of)" : "")
        case .silent: return (ended == nil ? line : since("Quiet since", ended), lasted("worked", ended) ?? program)
        case .failed, .stopped: return (since(line, ended), lasted("worked", ended) ?? program)
        case .starting, .asked, .blocked: return (line, program)
        }
    }

    /// Over Chat and Terminal, when it is over: why nothing more stands here.
    public var endNote: String? {
        guard !status.isOpen, checked == nil else { return nil }
        if result != nil { return "The lead has not checked this yet." }
        return status == .silent ? "It ended its turn and said nothing." : "It has no result."
    }

    /// Under a result: what the lead says of it, and what is missing.
    public var resultFoot: String {
        guard let checked else { return ["Not checked yet", result?.leftOutWords].compactMap { $0 }.joined(separator: " · ") }
        let words = checked.text.trimmed
        return words.isEmpty ? "Checked by the lead" : "Checked by the lead: \(words.prefix(1).lowercased() + words.dropFirst())"
    }
}

/// A pull request among the links of a result. An agent wrote the address, so it is parsed, and a host
/// nobody expects is said. The cases are in `internal/projects/testdata/links.json`.
public struct ProjectPull: Equatable, Identifiable, Sendable {
    public let number: String
    /// "garden/site", with all its groups.
    public let repo: String
    /// With its port, if it has one.
    public let host: String
    public let address: URL

    public var id: String { "\(host) \(repo) \(number)" }
    private var place: String { ["github.com", "gitlab.com"].contains(host) ? "" : " · \(host)" }
    /// "PR #42", "PR #42 · git.example.com".
    public var words: String { "PR #\(number)\(place)" }
    /// Where it stands among others: "PR #8 in garden/forms".
    public var wordsInList: String { "PR #\(number) in \(repo)\(place)" }
    /// The host also where the words do not say it.
    public var spoken: String { "PR #\(number), \(repo), \(host)" }

    public init?(_ link: String) {
        guard let parts = URLComponents(string: link, encodingInvalidCharacters: false), let url = parts.url,
              parts.scheme?.lowercased() == "https", parts.user == nil, parts.password == nil,
              let name = parts.host?.lowercased(), !name.isEmpty else { return nil }
        let path = parts.percentEncodedPath.dropFirst().split(separator: "/", omittingEmptySubsequences: false).map(String.init)
        guard let at = path.indices.first(where: { $0 > 1 && ["pull", "merge_requests"].contains(path[$0]) && Self.isNumber($0 + 1 < path.count ? path[$0 + 1] : "") })
        else { return nil }
        let isPull = path[at] == "pull"
        let names = path[..<(!isPull && path[at - 1] == "-" ? at - 1 : at)]
        guard names.count >= 2, !isPull || names.count == 2, names.allSatisfy(Self.isName) else { return nil }
        number = path[at + 1]
        repo = names.joined(separator: "/")
        host = name + (parts.port.map { $0 == 443 ? "" : ":\($0)" } ?? "")
        address = url
    }

    private static func isNumber(_ text: String) -> Bool { !text.isEmpty && text.utf8.allSatisfy { (48 ... 57).contains($0) } }

    private static func isName(_ text: String) -> Bool {
        !["", ".", ".."].contains(text) && text.unicodeScalars.allSatisfy { $0.isASCII && ($0.properties.isAlphabetic || (48 ... 57).contains($0.value) || "_.-".unicodeScalars.contains($0)) }
    }

    /// The pull requests among these links, each once, and the links that are none.
    public static func among(_ links: [String]) -> (pulls: [ProjectPull], rest: [String]) {
        var pulls: [ProjectPull] = [], rest: [String] = []
        for link in links {
            guard let pull = ProjectPull(link) else {
                rest.append(link)
                continue
            }
            if !pulls.contains(where: { $0.id == pull.id }) { pulls.append(pull) }
        }
        return (pulls, rest)
    }
}

extension ProjectResult {
    /// Its files, each once.
    public var files: [String] {
        var seen = Set<String>()
        return paths.filter { seen.insert($0).inserted }
    }

    public var filesWords: String { files.count == 1 ? "1 file" : "\(files.count) files" }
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
            self.init(sign: .pause, title: "Waiting since a restart.",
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
                self.init(sign: .pause, title: isOver ? "The limit is over." : "\(program) is at its usage limit.",
                          text: isOver ? "You can let the project go on." : "Nothing is lost. Continue, or write to the lead, when the limit is over.", actions: [.goOn])
            }
        } else if head.hold == .unsure {
            self.init(sign: .pause, title: "A message may not have arrived.",
                      text: "Look at the lead's terminal. Continue when all is well there.", actions: [.terminal(head.lead.run), .goOn])
        } else if detail.waiting.why == "owner" {
            self.init(sign: .pause, title: "The project waits for you.",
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
