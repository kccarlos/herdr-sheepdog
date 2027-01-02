import Foundation

// Projects (dev/reference/ws-contract.md "Projects"): one conversation with a lead and its threads.
// The values here mirror `internal/projects/types.go`, and its samples in `internal/projects/testdata`
// are this file's tests. A newer daemon may send words this app does not know: they never cost an
// entry, and an entry that cannot be read never costs the list around it.

public enum Projects {
    /// The daemon feature behind it.
    public static let feature = "projects"
    /// A project can be made without a goal: its first message is the goal, and starts the lead.
    public static let optionalGoalFeature = "project-goal-optional"
    /// The most characters of a note, a goal and a name (`MaxNoteText`, `MaxWordsText`, `MaxName`).
    public static let noteLimit = 300, goalLimit = 4000, nameLimit = 40
    /// A list card shows the answers themselves up to this many.
    public static let answersInList = 3
}

extension KeyedDecodingContainer {
    /// The value, or nil when it is absent, null or not readable.
    func read<T: Decodable>(_ key: Key, as type: T.Type = T.self) -> T? {
        (try? decodeIfPresent(T.self, forKey: key)) ?? nil
    }

    func string(_ key: Key) -> String { read(key) ?? "" }

    func date(_ key: Key) -> Date? { read(key, as: String.self).flatMap(RFC3339Date.date(from:)) }

    /// Every entry of a list that can be read. A list that is absent or null is empty.
    func list<T: Decodable>(_ key: Key, of type: T.Type = T.self) -> [T] {
        (read(key, as: [ReadableEntry<T>].self) ?? []).compactMap(\.value)
    }
}

/// One entry of a list: nil when this app cannot read it.
struct ReadableEntry<T: Decodable>: Decodable {
    let value: T?
    init(from decoder: Decoder) throws { value = try? T(from: decoder) }
}

/// `project` of an agent in `/api/state`: it belongs to a project, which shows it.
public struct ProjectTag: Codable, Equatable, Sendable {
    public var id: String
    /// `lead` or `thread`.
    public var role: String
    public var thread: String?

    public init(id: String, role: String, thread: String? = nil) {
        self.id = id
        self.role = role
        self.thread = thread
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = c.string(.id)
        role = c.string(.role)
        thread = c.read(.thread)
    }
}

/// What the line of a project is about: the sign beside it.
public enum ProjectLineKind: String, Codable, Sendable {
    case needsYou = "needs_you"
    case stopped, held, gone, failed, working, ready

    public init(from decoder: Decoder) throws {
        self = ProjectLineKind(rawValue: try decoder.singleValueContainer().decode(String.self)) ?? .working
    }
}

/// Why no thread starts and nothing wakes the lead.
public enum ProjectHold: String, Codable, Sendable {
    case none = ""
    case stopped, restart, quota, unsure

    /// A hold this app does not know can still be lifted with Continue.
    public init(from decoder: Decoder) throws {
        self = ProjectHold(rawValue: try decoder.singleValueContainer().decode(String.self)) ?? .unsure
    }
}

/// A question of the lead for the owner.
public struct ProjectDecision: Codable, Equatable, Identifiable, Sendable {
    public var n: Int64
    public var at: Date?
    public var text: String
    public var options: [String]
    public var reason: String?
    /// Given, and on its way in the lead's held message.
    public var answer: String?

    public var id: Int64 { n }
    public var isAnswered: Bool { answer?.trimmed.isEmpty == false }

    enum CodingKeys: String, CodingKey { case n, at, text, options, reason, answer }

    public init(n: Int64, at: Date? = nil, text: String, options: [String] = [], reason: String? = nil, answer: String? = nil) {
        self.n = n
        self.at = at
        self.text = text
        self.options = options
        self.reason = reason
        self.answer = answer
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        n = try c.decode(Int64.self, forKey: .n)
        at = c.date(.at)
        text = c.string(.text)
        options = c.list(.options)
        reason = c.read(.reason)
        answer = c.read(.answer)
    }
}

/// Where a project stands in the list: it waits for the owner, it works, or all else.
public enum ProjectGroup: String, Codable, Sendable {
    case you, working, rest

    public init(from decoder: Decoder) throws {
        self = ProjectGroup(rawValue: try decoder.singleValueContainer().decode(String.self)) ?? .rest
    }
}

/// A project in a list and in `/api/state`.
public struct ProjectHead: Codable, Equatable, Identifiable, Sendable {
    public struct Lead: Codable, Equatable, Sendable {
        public enum State: String, Codable, Sendable {
            case starting, working, waiting, idle, gone
            case outOfQuota = "out_of_quota"

            public init(from decoder: Decoder) throws {
                self = State(rawValue: try decoder.singleValueContainer().decode(String.self)) ?? .working
            }
        }

        public var run: String
        /// Its last terminal, also when the lead is gone.
        public var paneID: String
        public var kind: String
        public var state: State
        public var number: Int

        enum CodingKeys: String, CodingKey {
            case run, kind, state, number
            case paneID = "pane_id"
        }

        public init(run: String = "l1", paneID: String = "", kind: String = "claude", state: State = .working, number: Int = 1) {
            self.run = run
            self.paneID = paneID
            self.kind = kind
            self.state = state
            self.number = number
        }

        public init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: CodingKeys.self)
            run = c.string(.run)
            paneID = c.string(.paneID)
            kind = c.string(.kind)
            state = c.read(.state) ?? .working
            number = c.read(.number) ?? 1
        }
    }

    /// Who asks the oldest thing that needs the owner. Without a question id it is the open decision.
    public struct Asks: Codable, Equatable, Sendable {
        public var run: String
        public var title: String
        public var role: String
        public var questionID: String?

        enum CodingKeys: String, CodingKey {
            case run, title, role
            case questionID = "question_id"
        }

        public init(run: String, title: String = "", role: String, questionID: String? = nil) {
            self.run = run
            self.title = title
            self.role = role
            self.questionID = questionID
        }

        public init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: CodingKeys.self)
            run = c.string(.run)
            title = c.string(.title)
            role = c.string(.role)
            questionID = c.read(.questionID)
        }
    }

    public struct Threads: Codable, Equatable, Sendable {
        public var working: Int
        public var waiting: Int
        public var returned: Int

        enum CodingKeys: String, CodingKey { case working, waiting, returned }

        public init(working: Int = 0, waiting: Int = 0, returned: Int = 0) {
            self.working = working
            self.waiting = waiting
            self.returned = returned
        }

        public init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: CodingKeys.self)
            working = c.read(.working) ?? 0
            waiting = c.read(.waiting) ?? 0
            returned = c.read(.returned) ?? 0
        }
    }

    public struct Steps: Codable, Equatable, Sendable {
        public var done: Int
        public var of: Int

        public init(done: Int, of: Int) {
            self.done = done
            self.of = of
        }

        /// How far, from 0 to 1.
        public var share: Double { of > 0 ? min(1, max(0, Double(done) / Double(of))) : 0 }
    }

    public var id: String
    public var name: String
    public var folder: String
    public var archived: Bool
    /// Its record could not be read: only `id`, `name` and `line` say something.
    public var unreadable: Bool
    public var lead: Lead
    public var hold: ProjectHold
    /// The status line, shown as it is.
    public var line: String
    public var lineKind: ProjectLineKind
    /// The one thread `line` names.
    public var lineRun: String?
    public var needsYou: Int
    public var questionIDs: [String]
    public var asks: Asks?
    public var threads: Threads
    /// Of the open threads together.
    public var steps: Steps?
    public var results: Int
    public var leftOut: Int
    public var lastAt: Date?
    /// The oldest open decision without an answer.
    public var openDecision: ProjectDecision?
    /// One sentence of the lead on where the project stands.
    public var say: String?
    public var readyAt: Date?
    /// The owner opened it since `readyAt`, on one of their devices. An older daemon never says so.
    public var opened: Bool
    public var holdUntil: Date?
    /// Made without a goal: no agent runs, and the first message starts the lead.
    public var notStarted = false
    /// Nil from an older daemon: `place(at:)` knows it for both.
    public var group: ProjectGroup?
    /// The threads it suggests, when that is what the line says.
    public var suggested = 0

    enum CodingKeys: String, CodingKey {
        case id, name, folder, archived, unreadable, lead, hold, line, asks, threads, steps, results, say, opened, group, suggested
        case lineKind = "line_kind"
        case lineRun = "line_run"
        case needsYou = "needs_you"
        case questionIDs = "question_ids"
        case leftOut = "left_out"
        case lastAt = "last_at"
        case openDecision = "open_decision"
        case readyAt = "ready_at"
        case holdUntil = "hold_until"
        case notStarted = "not_started"
    }

    public init(id: String, name: String, folder: String = "", archived: Bool = false, lead: Lead = Lead(), hold: ProjectHold = .none,
                line: String = "", lineKind: ProjectLineKind = .working, lineRun: String? = nil, needsYou: Int = 0, questionIDs: [String] = [],
                asks: Asks? = nil, threads: Threads = Threads(), steps: Steps? = nil, results: Int = 0, leftOut: Int = 0, lastAt: Date? = nil,
                openDecision: ProjectDecision? = nil, say: String? = nil, readyAt: Date? = nil, opened: Bool = false, holdUntil: Date? = nil) {
        self.id = id
        self.name = name
        self.folder = folder
        self.archived = archived
        unreadable = false
        self.lead = lead
        self.hold = hold
        self.line = line
        self.lineKind = lineKind
        self.lineRun = lineRun
        self.needsYou = needsYou
        self.questionIDs = questionIDs
        self.asks = asks
        self.threads = threads
        self.steps = steps
        self.results = results
        self.leftOut = leftOut
        self.lastAt = lastAt
        self.openDecision = openDecision
        self.say = say
        self.readyAt = readyAt
        self.opened = opened
        self.holdUntil = holdUntil
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decode(String.self, forKey: .id)
        name = c.string(.name).trimmed.nonEmpty ?? id
        folder = c.string(.folder)
        archived = c.read(.archived) ?? false
        unreadable = c.read(.unreadable) ?? false
        lead = c.read(.lead) ?? Lead()
        hold = c.read(.hold) ?? .none
        line = c.string(.line)
        lineKind = c.read(.lineKind) ?? .working
        lineRun = c.read(.lineRun)
        needsYou = c.read(.needsYou) ?? 0
        questionIDs = c.list(.questionIDs)
        asks = c.read(.asks)
        threads = c.read(.threads) ?? Threads()
        steps = c.read(.steps)
        results = c.read(.results) ?? 0
        leftOut = c.read(.leftOut) ?? 0
        lastAt = c.date(.lastAt)
        openDecision = c.read(.openDecision)
        say = c.read(.say)
        readyAt = c.date(.readyAt)
        opened = c.read(.opened) ?? false
        holdUntil = c.date(.holdUntil)
        notStarted = c.read(.notStarted) ?? false
        group = c.read(.group)
        suggested = c.read(.suggested) ?? 0
    }

    public var isReady: Bool { lineKind == .ready && !notStarted }
    public var asksYou: Bool { needsYou > 0 && !archived }
}

/// `GET /api/projects`.
public struct ProjectList: Decodable, Equatable, Sendable {
    public var projects: [ProjectHead]
    public var archived: [ProjectHead]

    enum CodingKeys: String, CodingKey { case projects, archived }

    public init(projects: [ProjectHead] = [], archived: [ProjectHead] = []) {
        self.projects = projects
        self.archived = archived
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        projects = c.list(.projects)
        archived = c.list(.archived)
    }
}

/// What a thread says it did; `facts` is what code found.
public struct ProjectResult: Decodable, Equatable, Sendable {
    public struct PathFact: Decodable, Equatable, Sendable {
        public var path: String
        public var found: Bool

        public init(path: String, found: Bool) {
            self.path = path
            self.found = found
        }
    }

    /// Of its own copy of the folder.
    public struct Git: Decodable, Equatable, Sendable {
        public var commits: Int
        public var uncommitted: Bool
        /// Changed files that were not among its files.
        public var outside: [String]

        enum CodingKeys: String, CodingKey { case commits, uncommitted, outside }

        public init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: CodingKeys.self)
            commits = c.read(.commits) ?? 0
            uncommitted = c.read(.uncommitted) ?? false
            outside = c.list(.outside)
        }
    }

    public var at: Date?
    public var text: String
    public var points: [String]
    public var paths: [String]
    public var links: [String]
    public var notDone: [String]
    public var question: String
    public var found: [PathFact]
    /// Nil when it was not looked at.
    public var git: Git?

    enum CodingKeys: String, CodingKey {
        case at, text, points, paths, links, question, facts
        case notDone = "not_done"
    }

    private enum FactKeys: String, CodingKey { case paths, git }

    public init(at: Date? = nil, text: String, points: [String] = [], paths: [String] = [], links: [String] = [], notDone: [String] = [], question: String = "", found: [PathFact] = []) {
        self.at = at
        self.text = text
        self.points = points
        self.paths = paths
        self.links = links
        self.notDone = notDone
        self.question = question
        self.found = found
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        at = c.date(.at)
        text = c.string(.text)
        points = c.list(.points)
        paths = c.list(.paths)
        links = c.list(.links)
        notDone = c.list(.notDone)
        question = c.string(.question)
        let facts = try? c.nestedContainer(keyedBy: FactKeys.self, forKey: .facts)
        found = facts?.list(.paths) ?? []
        git = facts?.read(.git)
    }

    /// A file it named that is not there. Nil in `found` means that nobody looked: nothing is said then.
    public func isMissing(_ path: String) -> Bool { found.first { $0.path == path }?.found == false }

    /// "the blog was left out", for the line under a result.
    public var leftOutWords: String? {
        let things = notDone.map { $0.trimmed.trimmingCharacters(in: CharacterSet(charactersIn: ".")) }.filter { !$0.isEmpty }
        switch things.count {
        case 0: return nil
        case 1: return "left out: \(things[0])"
        default: return "\(things.count) things left out"
        }
    }
}

/// A thread of a project.
public struct ProjectThread: Decodable, Equatable, Identifiable, Sendable {
    public enum Status: String, Decodable, Sendable {
        case starting, working, waiting, asked, blocked, returned, silent, stopped, failed, closed

        public init(from decoder: Decoder) throws {
            self = Status(rawValue: try decoder.singleValueContainer().decode(String.self)) ?? .working
        }

        /// Its work is not over.
        public var isOpen: Bool { [.starting, .working, .waiting, .asked, .blocked].contains(self) }
    }

    public struct Step: Decodable, Equatable, Sendable {
        public var text: String
        public var done: Bool

        enum CodingKeys: String, CodingKey { case text, done }

        public init(text: String, done: Bool) {
            self.text = text
            self.done = done
        }

        public init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: CodingKeys.self)
            text = c.string(.text)
            done = c.read(.done) ?? false
        }
    }

    /// The lead's word on the result.
    public struct Checked: Decodable, Equatable, Sendable {
        public var at: Date?
        public var by: String
        public var text: String

        enum CodingKeys: String, CodingKey { case at, by, text }

        public init(at: Date? = nil, by: String = "l1", text: String = "") {
            self.at = at
            self.by = by
            self.text = text
        }

        public init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: CodingKeys.self)
            at = c.date(.at)
            by = c.string(.by)
            text = c.string(.text)
        }
    }

    public var id: String
    public var title: String
    public var kind: String
    public var paneID: String
    public var status: Status
    public var write: Bool
    public var branch: String
    public var brief: String
    public var points: [String]
    public var files: [String]
    public var steps: [Step]
    public var done: Int
    public var of: Int
    /// The first step that is not done.
    public var now: String
    public var questionID: String
    /// What it asked, or why it is stuck or failed.
    public var why: String
    public var started: Date?
    public var ended: Date?
    public var result: ProjectResult?
    public var checked: Checked?
    /// The suggestion it was, and who ended it (`owner` or `lead`); empty where that is not known.
    public var suggestion = ""
    public var endedBy = ""

    enum CodingKeys: String, CodingKey {
        case id, title, kind, status, write, branch, brief, points, files, steps, done, of, now, why, started, ended, result, checked, suggestion
        case endedBy = "ended_by"
        case paneID = "pane_id"
        case questionID = "question_id"
    }

    public init(id: String, title: String, kind: String = "claude", paneID: String = "", status: Status = .working, steps: [Step] = [],
                now: String = "", questionID: String = "", why: String = "", started: Date? = nil, ended: Date? = nil,
                result: ProjectResult? = nil, checked: Checked? = nil) {
        self.id = id
        self.title = title
        self.kind = kind
        self.paneID = paneID
        self.status = status
        write = false
        branch = ""
        brief = ""
        points = []
        files = []
        self.steps = steps
        done = steps.filter(\.done).count
        of = steps.count
        self.now = now
        self.questionID = questionID
        self.why = why
        self.started = started
        self.ended = ended
        self.result = result
        self.checked = checked
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decode(String.self, forKey: .id)
        title = c.string(.title).trimmed.nonEmpty ?? id
        kind = c.string(.kind)
        paneID = c.string(.paneID)
        status = c.read(.status) ?? .working
        write = c.read(.write) ?? false
        branch = c.string(.branch)
        brief = c.string(.brief)
        points = c.list(.points)
        files = c.list(.files)
        steps = c.list(.steps)
        done = c.read(.done) ?? 0
        of = c.read(.of) ?? 0
        now = c.string(.now)
        questionID = c.string(.questionID)
        why = c.string(.why)
        started = c.date(.started)
        ended = c.date(.ended)
        result = c.read(.result)
        checked = c.read(.checked)
        suggestion = c.string(.suggestion)
        endedBy = c.string(.endedBy)
    }
}

/// A fact every thread gets.
public struct ProjectNote: Decodable, Equatable, Identifiable, Sendable {
    public var n: Int64
    public var at: Date?
    /// `owner`, or the id of a run.
    public var by: String
    public var text: String
    public var pinned: Bool

    public var id: Int64 { n }

    enum CodingKeys: String, CodingKey { case n, at, by, text, pinned }

    public init(n: Int64, at: Date? = nil, by: String = "owner", text: String, pinned: Bool = false) {
        self.n = n
        self.at = at
        self.by = by
        self.text = text
        self.pinned = pinned
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        n = try c.decode(Int64.self, forKey: .n)
        at = c.date(.at)
        by = c.string(.by)
        text = c.string(.text)
        pinned = c.read(.pinned) ?? false
    }
}

/// One thing that happened, in a sentence by the daemon.
public struct ProjectEvent: Decodable, Equatable, Identifiable, Sendable {
    /// One that is not here shows its `say`.
    public enum Kind: String, Sendable {
        case started, returned, checked, asked, told, blocked, failed, silent, stopped, closed, decision, decided, included, note, lead, hold, suggested, unstarted
    }

    public var n: Int64
    public var at: Date
    public var kind: Kind?
    public var run: String
    public var say: String
    /// The reports of `included`.
    public var count: Int
    // What follows is empty, or 0, in the events of an older daemon.
    /// What the lead wrote, of `told`.
    public var text: String
    /// The event `asked` that `told` answers; 0 for words nobody asked for.
    public var answers: Int64
    /// The number of the decision, of `decision` and `decided`.
    public var decision: Int64
    /// Who ended the thread, of `stopped` and `closed`: `owner`, the lead's run, or the thread's own when
    /// its agent ended.
    public var by: String
    /// The name of the device the owner answered on, of `decided`.
    public var device: String
    /// The card of `suggested`, and the suggestion that `started` and `unstarted` are about.
    public var card: Int64 = 0
    public var suggestion = ""

    public var id: Int64 { n }

    enum CodingKeys: String, CodingKey { case n, at, kind, run, say, count, text, answers, decision, by, device, card, suggestion }

    public init(n: Int64, at: Date, kind: Kind?, run: String = "", say: String = "", count: Int = 0,
                text: String = "", answers: Int64 = 0, decision: Int64 = 0, by: String = "", device: String = "", card: Int64 = 0, suggestion: String = "") {
        self.n = n
        self.at = at
        self.kind = kind
        self.run = run
        self.say = say
        self.count = count
        self.text = text
        self.answers = answers
        self.decision = decision
        self.by = by
        self.device = device
        self.card = card
        self.suggestion = suggestion
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        n = try c.decode(Int64.self, forKey: .n)
        guard let time = c.date(.at) else {
            throw DecodingError.dataCorruptedError(forKey: .at, in: c, debugDescription: "an event needs its time")
        }
        at = time
        kind = Kind(rawValue: c.string(.kind))
        run = c.string(.run)
        say = c.string(.say)
        count = c.read(.count) ?? 0
        text = c.string(.text)
        answers = c.read(.answers) ?? 0
        decision = c.read(.decision) ?? 0
        by = c.string(.by)
        device = c.string(.device)
        card = c.read(.card) ?? 0
        suggestion = c.string(.suggestion)
    }
}

/// How Stop all went, or goes: it still runs while `done` is below `of`.
public struct ProjectStop: Decodable, Equatable, Sendable {
    public struct NotStopped: Decodable, Equatable, Sendable {
        public var run: String
        public var say: String

        public init(run: String, say: String) {
            self.run = run
            self.say = say
        }
    }

    public var stopped: [String]
    public var notStopped: [NotStopped]
    public var roles: [String: String]
    public var done: Int
    public var of: Int

    public var isRunning: Bool { done < of }

    enum CodingKeys: String, CodingKey {
        case stopped, roles, done, of
        case notStopped = "not_stopped"
    }

    public init(stopped: [String] = [], notStopped: [NotStopped] = [], roles: [String: String] = [:], done: Int = 0, of: Int = 0) {
        self.stopped = stopped
        self.notStopped = notStopped
        self.roles = roles
        self.done = done
        self.of = of
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        stopped = c.list(.stopped)
        notStopped = c.list(.notStopped)
        roles = c.read(.roles) ?? [:]
        done = c.read(.done) ?? 0
        of = c.read(.of) ?? 0
    }
}

/// The whole project, for its page (`View` of the contract).
public struct ProjectDetail: Decodable, Equatable, Sendable {
    public struct Limits: Decodable, Equatable, Sendable {
        public var atOnceMax: Int
        public var perDay: Int
        public var today: Int

        enum CodingKeys: String, CodingKey {
            case today
            case atOnceMax = "at_once_max"
            case perDay = "per_day"
        }

        public init(atOnceMax: Int = 5, perDay: Int = 12, today: Int = 0) {
            self.atOnceMax = atOnceMax
            self.perDay = perDay
            self.today = today
        }

        public init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: CodingKeys.self)
            atOnceMax = c.read(.atOnceMax) ?? 5
            perDay = c.read(.perDay) ?? 12
            today = c.read(.today) ?? 0
        }
    }

    public struct StateNote: Decodable, Equatable, Sendable {
        public var at: Date?
        public var text: String

        enum CodingKeys: String, CodingKey { case at, text }

        public init(at: Date? = nil, text: String) {
            self.at = at
            self.text = text
        }

        public init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: CodingKeys.self)
            at = c.date(.at)
            text = c.string(.text)
        }
    }

    /// What has not reached the lead yet.
    public struct Waiting: Decodable, Equatable, Sendable {
        public var reports: Int
        /// `""`, `hold`, `lead_gone`, `hour`, `owner` or `message`.
        public var why: String

        enum CodingKeys: String, CodingKey { case reports, why }

        public init(reports: Int = 0, why: String = "") {
            self.reports = reports
            self.why = why
        }

        public init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: CodingKeys.self)
            reports = c.read(.reports) ?? 0
            why = c.string(.why)
        }
    }

    public var head: ProjectHead
    public var goal: String
    public var atOnce: Int
    public var limits: Limits
    public var stateNote: StateNote?
    /// The first started first, closed ones included.
    public var threads: [ProjectThread]
    public var decisions: [ProjectDecision]
    public var notes: [ProjectNote]
    /// Oldest first.
    public var events: [ProjectEvent]
    public var waiting: Waiting
    public var stop: ProjectStop?
    /// How many leads there were, the present one included.
    public var leads: Int
    /// The first message of a project that has not started, when its start failed or was cut off.
    public var draft = ""
    /// What the lead suggested, oldest first. Empty from an older daemon.
    public var suggestions: [ProjectSuggestions] = []

    enum CodingKeys: String, CodingKey {
        case goal, draft, suggestions, limits, runs, decisions, notes, events, waiting, stop, leads
        case atOnce = "at_once"
        case stateNote = "state_note"
    }

    private struct LeadView: Decodable {}

    public init(head: ProjectHead, goal: String = "", atOnce: Int = 3, limits: Limits = Limits(), stateNote: StateNote? = nil, threads: [ProjectThread] = [],
                decisions: [ProjectDecision] = [], notes: [ProjectNote] = [], events: [ProjectEvent] = [], waiting: Waiting = Waiting(),
                stop: ProjectStop? = nil, leads: Int = 1) {
        self.head = head
        self.goal = goal
        self.atOnce = atOnce
        self.limits = limits
        self.stateNote = stateNote
        self.threads = threads
        self.decisions = decisions
        self.notes = notes
        self.events = events
        self.waiting = waiting
        self.stop = stop
        self.leads = leads
    }

    public init(from decoder: Decoder) throws {
        head = try ProjectHead(from: decoder)
        let c = try decoder.container(keyedBy: CodingKeys.self)
        goal = c.string(.goal)
        atOnce = c.read(.atOnce) ?? 3
        limits = c.read(.limits) ?? Limits()
        stateNote = c.read(.stateNote)
        threads = c.list(.runs)
        decisions = c.list(.decisions)
        notes = c.list(.notes)
        events = c.list(.events)
        waiting = c.read(.waiting) ?? Waiting()
        stop = c.read(.stop)
        leads = c.list(.leads, of: LeadView.self).count
        draft = c.string(.draft)
        suggestions = c.list(.suggestions)
    }

    public func thread(_ id: String) -> ProjectThread? { threads.first { $0.id == id } }

    /// Who wrote a note, in a person's words.
    public func author(of by: String) -> String {
        if by == "owner" { return "You" }
        return thread(by)?.title ?? "The lead"
    }

    /// Newest result first.
    public var results: [ProjectThread] {
        threads.filter { $0.result != nil }.sorted { ($0.result?.at ?? .distantPast) > ($1.result?.at ?? .distantPast) }
    }

    /// The threads under the line: what runs first, then what came back last.
    public var listed: [ProjectThread] {
        let rest = threads.filter { $0.status != .closed }
        let back = rest.filter { !$0.status.isOpen }
        return rest.filter(\.status.isOpen) + back.sorted { ($0.result?.at ?? $0.ended ?? $0.started ?? .distantPast) > ($1.result?.at ?? $1.ended ?? $1.started ?? .distantPast) }
    }

    /// The button Continue has something to do.
    public var canContinue: Bool { head.hold != .none || waiting.why == "owner" }
}
