import Foundation

// What a project's conversation draws: the lead's chat, and between its messages what happened to the
// threads. Pure, so each rule is tested without a screen. The order is the contract's
// (`internal/projects/testdata/rows.json`); which entries are shown, and how, is the app's.

/// One entry between the messages of a project's conversation.
public enum ProjectRow: Equatable, Identifiable, Sendable {
    /// What the owner did with a decision.
    public enum Answer: Equatable, Sendable {
        case chose(String)
        case said(String)
        case dismissed
    }

    /// Threads started in a row, without a live status: the line above has that.
    case started(n: Int64, titles: [String])
    /// What a thread brought back: the only card in the text.
    case result(n: Int64, thread: ProjectThread)
    /// A thread asked the lead. The lead's answer is in its own terminal: the contract has no words of it.
    case asked(n: Int64, title: String, question: String, isAnswered: Bool, isOpen: Bool)
    case stuck(n: Int64, title: String, why: String, isOpen: Bool)
    /// It stopped with an error, or went quiet. `run` when its terminal can still be opened.
    case failed(n: Int64, title: String, why: String, run: String?)
    case quiet(n: Int64, title: String, run: String?)
    case decided(n: Int64, question: String?, answer: Answer)
    case freshLead(n: Int64)
    /// Under the owner's own words.
    case included(n: Int64, count: Int)
    /// Small, in the middle.
    case aside(n: Int64, say: String)
    /// Words of the owner that wait on the computer.
    case held(HeldMessage)
    /// Words that did not reach the computer.
    case unsent(ProjectUnsent)
    /// The first minute: nobody has to stay.
    case youCanLeave
    case leadWorks
    /// The end of a project that is ready.
    case foot(results: Int, notes: Int)
    /// With the largest text, the line under the title and what waits for the owner scroll with the
    /// conversation: every answer can be reached.
    case line, ask

    public var id: String {
        switch self {
        case let .started(n, _), let .result(n, _), let .asked(n, _, _, _, _), let .stuck(n, _, _, _), let .failed(n, _, _, _),
             let .quiet(n, _, _), let .decided(n, _, _), let .freshLead(n), let .included(n, _), let .aside(n, _): "\(n)"
        case .held: "held"
        case let .unsent(words): "unsent.\(words.id)"
        case .youCanLeave: "leave"
        case .leadWorks: "works"
        case .foot: "foot"
        case .line: "line"
        case .ask: "ask"
        }
    }

    /// Something happened, not a label around it.
    var isContent: Bool {
        switch self {
        case .youCanLeave, .leadWorks, .foot, .held, .line, .ask: false
        default: true
        }
    }

    /// A quiet row in words.
    public var words: String {
        switch self {
        case let .started(_, titles): titles.count == 1 ? "Started \(titles[0])" : "Started \(titles.count) threads"
        case let .result(_, thread): thread.title
        case let .asked(_, title, _, isAnswered, _): isAnswered ? "\(title) asked, the lead answered" : "\(title) asked the lead"
        case let .stuck(_, title, _, _): "\(title) is stuck and told the lead"
        case let .failed(_, title, _, _): "\(title) stopped with an error."
        case let .quiet(_, title, _): "\(title) went quiet without a result."
        case let .decided(_, question, answer):
            switch answer {
            case let .chose(option): "You chose \(option)"
            case let .said(words): "You answered: \(words)"
            case .dismissed: question.map { "You dismissed “\($0)”" } ?? "You dismissed the question"
            }
        case .freshLead: "A fresh lead from here"
        case let .included(_, count): count == 1 ? "1 result went with it" : "\(count) results went with it"
        case let .aside(_, say): say
        case let .held(message): message.line
        case let .unsent(words): "Not sent. \(words.why)"
        case .youCanLeave: "You can leave."
        case .leadWorks: "The lead is working"
        case let .foot(results, notes): Self.footWords(results: results, notes: notes)
        case .line, .ask: ""
        }
    }

    static func footWords(results: Int, notes: Int) -> String {
        let parts = [(results, "result"), (notes, "note")].filter { $0.0 > 0 }.map { "\($0.0) \($0.1)\($0.0 == 1 ? "" : "s")" }
        return parts.isEmpty ? "Results and notes" : parts.joined(separator: ", ")
    }
}

/// Words that did not reach the computer: they stay under the text, with Try again.
public struct ProjectUnsent: Equatable, Identifiable, Sendable {
    public let id: Int
    public let text: String
    public let why: String

    public init(id: Int, text: String, why: String) {
        self.id = id
        self.text = text
        self.why = why
    }
}

/// What the rows need beside the chat.
public struct ProjectStory: Equatable, Sendable {
    public var detail: ProjectDetail
    public var held: HeldMessage?
    public var unsent: [ProjectUnsent]
    /// The largest text: the line and the question are rows.
    public var hasAllInText: Bool

    public init(detail: ProjectDetail, held: HeldMessage? = nil, unsent: [ProjectUnsent] = [], hasAllInText: Bool = false) {
        self.hasAllInText = hasAllInText
        self.detail = detail
        self.held = held
        self.unsent = unsent
    }

    // MARK: - The order

    enum Entry: Equatable {
        case item(AgentChatItem)
        case event(ProjectEvent)
    }

    /// The events between the chat's items. The chat keeps its order: an item without a time, or with
    /// an earlier one than the item before, has that one's. An event comes after every item of its own
    /// second. While there are older items, the events before the first time wait for them.
    static func merged(_ items: [AgentChatItem], more: Bool, events: [ProjectEvent]) -> [Entry] {
        func second(_ date: Date) -> TimeInterval { date.timeIntervalSince1970.rounded(.down) }
        var left = events.sorted { ($0.at, $0.n) < ($1.at, $1.n) }[...]
        if more, let first = items.lazy.compactMap(\.at).first { left = left.drop { second($0.at) < second(first) } }
        var out: [Entry] = []
        var clock = -TimeInterval.infinity
        for item in items {
            if let at = item.at { clock = max(clock, second(at)) }
            while let event = left.first, second(event.at) < clock {
                out.append(.event(event))
                left.removeFirst()
            }
            out.append(.item(item))
        }
        return out + left.map(Entry.event)
    }

    // MARK: - The rows

    public struct Page: Equatable, Sendable {
        public var rows: [AgentChatRow] = []
        /// The steps behind each folded line: it is open by any of them.
        var folds: [String: Set<String>] = [:]

        /// The space over each row: more where another one begins to speak.
        var gaps: [String: Double] = [:]

        public init() {}

        public func gap(over row: String) -> Double? { gaps[row] }

        fileprivate mutating func measure() {
            var before: AgentChatRow?
            for row in rows {
                gaps[row.id] = before.map { Self.gap(row, after: $0) } ?? 8
                before = row
            }
        }

        /// 28 over the owner's words, 20 over a result, 12 inside what one of them says, 16 otherwise.
        private static func gap(_ row: AgentChatRow, after before: AgentChatRow) -> Double {
            switch row {
            case .user, .sent, .project(.unsent), .project(.held): return 28
            case .project(.result): return 20
            case .project(.included): return 4
            case .prose: if case .prose = before { return 12 } else { return 16 }
            case .pictures: return 8
            default: return 16
            }
        }

        /// `open` after a tap on `row`.
        public func toggled(_ row: String, open: Set<String>) -> Set<String> {
            var open = open
            if let fold = folds[row], !fold.isDisjoint(with: open) {
                open.subtract(fold)
            } else if open.remove(row) == nil {
                open.insert(row)
            }
            return open
        }

        /// The first row of the lead's last message: a project that is ready opens there.
        public var lastMessage: String? {
            guard case let .prose(_, item, _, _, _)? = rows.last(where: { if case .prose = $0 { true } else { false } }) else { return nil }
            return rows.first { if case let .prose(_, other, _, _, _) = $0 { other.id == item.id } else { false } }?.id
        }
    }

    /// The daemon's own messages to the lead are events already.
    static let fromSheepdog = ["Sheepdog gave the lead ", "Sheepdog told the lead ", "Sheepdog sent the lead "]

    public func page(_ log: AgentChatLog, words: [String: AgentChatWords] = [:], open: Set<String> = [], calendar: Calendar = .current) -> Page {
        var page = Page()
        let isFirstMinute = detail.leads <= 1 && detail.threads.isEmpty && !log.hasOlder && !log.items.contains { $0.kind == .assistant }
            && detail.events.allSatisfy { [.lead, .hold, .note].contains($0.kind) }
        // An old project is not drawn from its start while its chat is on the way.
        guard log.isLoaded || isFirstMinute else { return page }

        if log.hasOlder {
            page.rows.append(.older)
        } else if !detail.goal.trimmed.isEmpty {
            let goal = AgentChatItem(id: "goal", line: 0, kind: .user, text: detail.goal)
            page.rows += AgentChatRow.message(goal, words[goal.id] ?? AgentChatWords(goal), open)
        }

        let entries = Self.merged(log.items, more: log.hasOlder, events: detail.events)
        var made = EventRows(detail: detail, open: open, entries: entries)
        var steps: [AgentChatItem] = []
        var day: Date?

        func flush() {
            if let first = steps.first {
                if steps.filter({ $0.tool != nil && $0.tool?.state != .running }).count > 1 {
                    page.folds[AgentChatRow.foldID(first)] = Set(steps.map(AgentChatRow.foldID))
                }
                page.rows += AgentChatRow.steps(steps[...], open)
                steps = []
            }
            if let started = made.takeStarted() { page.rows.append(.project(started)) }
        }
        /// A label where another day begins. None over the first entry: the line says how old it is.
        func mark(_ at: Date?, _ id: String) {
            guard let at else { return }
            if let day, !calendar.isDate(at, inSameDayAs: day) {
                flush()
                page.rows.append(.time(id: "time.\(id)", at: at))
            }
            day = at
        }

        for entry in entries {
            switch entry {
            case let .item(item):
                guard !made.hides(item) else { continue }
                mark(item.at, item.id)
                if item.isStep {
                    steps.append(item)
                } else {
                    flush()
                    page.rows += AgentChatRow.message(item, words[item.id] ?? AgentChatWords(item), open)
                }
            case let .event(event):
                guard made.shows(event) else { continue }
                mark(event.at, "event.\(event.n)")
                if event.kind == .started {
                    made.start(event)
                } else if let row = made.row(event) {
                    flush()
                    page.rows.append(.project(row))
                }
            }
        }
        flush()

        let head = detail.head
        page.rows += log.sent.map(AgentChatRow.sent)
        page.rows += unsent.map { .project(.unsent($0)) }
        if let held { page.rows.append(.project(.held(held))) }
        if isFirstMinute, head.hold == .none, head.lead.state != .gone { page.rows.append(.project(.youCanLeave)) }
        if head.lead.state == .working, head.hold == .none, log.isLoaded, !isFirstMinute { page.rows.append(.project(.leadWorks)) }
        if head.isReady, head.results > 0 || !detail.notes.isEmpty {
            page.rows.append(.project(.foot(results: head.results, notes: detail.notes.count)))
        }
        if hasAllInText {
            // Right over the last message, where the page opens.
            page.rows.insert(.project(.line), at: page.lastMessage.flatMap { id in page.rows.firstIndex { $0.id == id } } ?? page.rows.endIndex)
            page.rows.append(.project(.ask))
        }
        page.measure()
        return page
    }
}

/// Which events are shown, and as what.
private struct EventRows {
    let detail: ProjectDetail
    let open: Set<String>
    /// The last result of each thread: the card stands there.
    private var lastReturn: [String: Int64] = [:]
    /// The questions of threads that the lead answered.
    private var answered: Set<Int64> = []
    /// Answers that stand in the row of their question.
    private var hidden: Set<Int64> = []
    /// The decision each answer belongs to, where that is certain.
    private var question: [Int64: String] = [:]
    private var decisions: [String] = []
    private var started: [ProjectEvent] = []

    init(detail: ProjectDetail, open: Set<String>, entries: [ProjectStory.Entry]) {
        self.detail = detail
        self.open = open
        // Of all events, also those an older page will bring: an answer knows its question by them.
        var asked: [String: Int64] = [:]
        var waiting: [String] = []
        var isCertain = true
        for event in detail.events.sorted(by: { $0.n < $1.n }) {
            switch event.kind {
            case .returned: lastReturn[event.run] = event.n
            case .asked: asked[event.run] = event.n
            case .told:
                if let n = asked.removeValue(forKey: event.run) {
                    answered.insert(n)
                    hidden.insert(event.n)
                }
            case .lead where event.n == detail.events.map(\.n).min(): hidden.insert(event.n)
            case .checked, .decision: hidden.insert(event.n)
            default: break
            }
            // `decided` does not say which question it answers: two open at once are not told apart.
            if event.kind == .decision {
                decisions.append(event.say)
                waiting.append(event.say)
                if waiting.count > 1 { isCertain = false }
            } else if event.kind == .decided {
                if isCertain, waiting.count == 1 { question[event.n] = waiting[0] }
                if !waiting.isEmpty { waiting.removeFirst() }
                if waiting.isEmpty { isCertain = true }
            }
        }
    }

    /// The daemon's own messages are events, and so is the answer to a decision, which reaches the lead as words.
    func hides(_ item: AgentChatItem) -> Bool {
        let text = (item.text ?? "").trimmed
        switch item.kind {
        case .notice: return ProjectStory.fromSheepdog.contains { text.hasPrefix($0) }
        case .user: return decisions.contains { text.hasPrefix("About \"\($0.prefix(60))") }
        default: return false
        }
    }

    func shows(_ event: ProjectEvent) -> Bool { !hidden.contains(event.n) }

    mutating func start(_ event: ProjectEvent) { started.append(event) }

    mutating func takeStarted() -> ProjectRow? {
        guard let first = started.first else { return nil }
        defer { started = [] }
        return .started(n: first.n, titles: started.map { title($0, before: " started.") })
    }

    private func title(_ event: ProjectEvent, before end: String) -> String {
        if let title = detail.thread(event.run)?.title { return title }
        return event.say.range(of: end).map { String(event.say[..<$0.lowerBound]) } ?? "A thread"
    }

    /// What stands behind "New header asked the lead: ".
    private func rest(_ event: ProjectEvent, after start: String) -> String {
        event.say.range(of: start).map { String(event.say[$0.upperBound...]).trimmed } ?? ""
    }

    func row(_ event: ProjectEvent) -> ProjectRow? {
        let n = event.n
        let isOpen = open.contains("project.\(n)")
        let thread = detail.thread(event.run)
        switch event.kind {
        case .returned:
            if let thread, thread.result != nil, lastReturn[event.run] == n { return .result(n: n, thread: thread) }
            return .aside(n: n, say: event.say)
        case .asked:
            return .asked(n: n, title: title(event, before: " asked the lead: "), question: rest(event, after: " asked the lead: "),
                          isAnswered: answered.contains(n), isOpen: isOpen)
        case .blocked:
            return .stuck(n: n, title: title(event, before: " is blocked: "), why: rest(event, after: " is blocked: "), isOpen: isOpen)
        case .failed:
            return .failed(n: n, title: title(event, before: " failed: "), why: rest(event, after: " failed: "), run: thread?.status == .failed ? event.run : nil)
        case .silent:
            return .quiet(n: n, title: title(event, before: " ended its turn"), run: thread?.status == .silent ? event.run : nil)
        case .decided:
            if event.say.hasPrefix("You dismissed the question: ") {
                return .decided(n: n, question: rest(event, after: "You dismissed the question: "), answer: .dismissed)
            }
            if event.say.hasPrefix("You answered: ") { return .decided(n: n, question: question[n], answer: .said(rest(event, after: "You answered: "))) }
            if event.say.hasPrefix("You chose ") {
                var option = rest(event, after: "You chose ")
                if option.hasSuffix(".") { option.removeLast() }
                return .decided(n: n, question: question[n], answer: .chose(option))
            }
            return .aside(n: n, say: event.say)
        case .lead: return .freshLead(n: n)
        case .included: return .included(n: n, count: max(1, event.count))
        default: return event.say.trimmed.isEmpty ? nil : .aside(n: n, say: event.say)
        }
    }
}
