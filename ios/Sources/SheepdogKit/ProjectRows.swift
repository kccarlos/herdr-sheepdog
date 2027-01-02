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

    /// Threads the lead started in a row, each with where it is now.
    case live(id: String, ProjectLive)
    /// What the lead suggests: threads that start with a tap.
    case suggested(ProjectCardRow)
    /// What a thread brought back: the only card in the text.
    case result(n: Int64, thread: ProjectThread)
    /// A thread asked the lead. `answer` is empty where an older daemon kept no words of it.
    case asked(n: Int64, title: String, question: String, answer: String = "", isAnswered: Bool, isOpen: Bool)
    case stuck(n: Int64, title: String, why: String, isOpen: Bool)
    /// It stopped with an error, or went quiet. `run` when its terminal can still be opened.
    case failed(n: Int64, title: String, why: String, run: String?)
    case quiet(n: Int64, title: String, run: String?)
    /// `device` is where the owner answered; empty when it is not known.
    case decided(n: Int64, question: String?, answer: Answer, device: String = "")
    case freshLead(n: Int64)
    /// Under the owner's own words.
    case included(n: Int64, count: Int)
    /// Small, in the middle.
    case aside(n: Int64, say: String)
    /// Words of the owner that wait on the computer.
    case held(HeldMessage)
    /// Words that did not reach the computer, or perhaps did.
    case unsent(ProjectUnsent)
    /// The first minute: nobody has to stay.
    case youCanLeave
    case leadWorks
    /// The end of a project that is ready.
    case foot(results: Int, notes: Int)
    /// With the largest text, what waits for the owner scrolls with the conversation: every answer can be
    /// reached.
    case ask

    public var id: String {
        switch self {
        case let .live(id, _): id
        case let .suggested(row): "card\(row.card.n)"
        case let .result(n, _), let .asked(n, _, _, _, _, _), let .stuck(n, _, _, _), let .failed(n, _, _, _),
             let .quiet(n, _, _), let .decided(n, _, _, _), let .freshLead(n), let .included(n, _), let .aside(n, _): "\(n)"
        case .held: "held"
        case let .unsent(words): "unsent.\(words.id)"
        case .youCanLeave: "leave"
        case .leadWorks: "works"
        case .foot: "foot"
        case .ask: "ask"
        }
    }

    /// Something happened, not a label around it.
    var isContent: Bool {
        switch self {
        case .youCanLeave, .leadWorks, .foot, .held, .ask: false
        default: true
        }
    }

    /// A quiet row in words.
    public var words: String {
        switch self {
        case let .live(_, live): live.folded?.words ?? live.threads.map { "\($0.title): \($0.shortLine)" }.joined(separator: ", ")
        case let .suggested(row): row.isFolded ? row.foldedWords : "Suggested threads"
        case let .result(_, thread): thread.title
        case let .asked(_, title, _, _, isAnswered, _): isAnswered ? "\(title) asked, the lead answered" : "\(title) asked the lead"
        case let .stuck(_, title, _, _): "\(title) is stuck and told the lead"
        case let .failed(_, title, _, _): "\(title) stopped with an error."
        case let .quiet(_, title, _): "\(title) went quiet without a result."
        case let .decided(_, _, answer, device):
            switch answer {
            case let .chose(option): "You chose \(option)\(Self.on(device))"
            case let .said(words): "You answered\(Self.on(device)): \(words)"
            case .dismissed: "You dismissed the question\(Self.on(device))"
            }
        case .freshLead: "A fresh lead from here"
        case let .included(_, count): count == 1 ? "1 result went with it" : "\(count) results went with it"
        case let .aside(_, say): say
        case let .held(message): message.line
        case let .unsent(words): words.isUnsure ? words.why : "Not sent. \(words.why)"
        case .youCanLeave: "You can leave."
        case .leadWorks: "The lead is working"
        case let .foot(results, notes): Self.footWords(results: results, notes: notes)
        case .ask: ""
        }
    }

    /// The second line: the lead's answer, or the question that was decided.
    public var under: String? {
        switch self {
        case let .asked(_, _, _, answer, _, _): answer.nonEmpty
        case let .decided(_, question, _, _): question
        default: nil
        }
    }

    /// ", on iPhone"
    public static func on(_ device: String) -> String { device.isEmpty ? "" : ", on \(device)" }

    static func footWords(results: Int, notes: Int) -> String {
        let parts = [(results, "result"), (notes, "note")].filter { $0.0 > 0 }.map { "\($0.0) \($0.1)\($0.0 == 1 ? "" : "s")" }
        return parts.isEmpty ? "Results and notes" : parts.joined(separator: ", ")
    }
}

/// What the rows need beside the chat.
public struct ProjectStory: Equatable, Sendable {
    public var detail: ProjectDetail
    public var held: HeldMessage?
    public var unsent: [ProjectUnsent]
    /// The largest text: the question is a row.
    public var hasAllInText: Bool
    /// The results and notes stand beside the conversation: no way to them at its end.
    public var hasColumn: Bool
    /// What this device did with the cards, by their number.
    public var cards: [Int64: ProjectCardState]
    /// Nothing can be sent from here now: the cards start nothing.
    public var isShut: Bool

    public init(detail: ProjectDetail, held: HeldMessage? = nil, unsent: [ProjectUnsent] = [], hasAllInText: Bool = false, hasColumn: Bool = false,
                cards: [Int64: ProjectCardState] = [:], isShut: Bool = false) {
        self.cards = cards
        self.isShut = isShut
        self.hasAllInText = hasAllInText
        self.hasColumn = hasColumn
        self.detail = detail
        self.held = held
        self.unsent = unsent
    }

    // MARK: - The order

    enum Entry: Equatable {
        case item(AgentChatItem)
        case event(ProjectEvent)
        case card(ProjectSuggestions)
    }

    /// The conversation with its cards. A card stands where the lead's turn ended, but before the first
    /// words of the owner that are newer than it: they can be on their way before the card is there. What a
    /// card shows is no row of its own.
    static func entries(_ items: [AgentChatItem], more: Bool, detail: ProjectDetail) -> [Entry] {
        let cards = detail.suggestions
        let known = Set(cards.map(\.n)), ids = Set(cards.flatMap { $0.items.map(\.id) })
        let events = detail.events.filter { event in
            switch event.kind {
            case .suggested: !known.contains(event.card)
            case .started, .unstarted: event.suggestion.isEmpty || !ids.contains(event.suggestion)
            default: true
            }
        }
        // An event where each card belongs, which keeps its place in the order.
        let mark = "a card"
        let places = cards.map { card in
            ProjectEvent(n: detail.events.first { $0.kind == .suggested && $0.card == card.n }?.n ?? .max, at: card.closed, kind: nil, run: mark, card: card.n)
        }
        var entries = merged(items, more: more, events: events + places).map { entry -> Entry in
            guard case let .event(event) = entry, event.kind == nil, event.run == mark, let card = cards.first(where: { $0.n == event.card }) else { return entry }
            return .card(card)
        }
        for card in cards {
            guard let now = entries.firstIndex(of: .card(card)) else { continue }
            let words = entries.firstIndex { entry in
                if case let .item(item) = entry, item.kind == .user, let at = item.at { at > card.at } else { false }
            }
            if let words, words < now { entries.insert(entries.remove(at: now), at: words) }
        }
        return entries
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

        /// Threads before the owner's last words: one line, when all of them are over.
        fileprivate mutating func fold() {
            guard let last = rows.lastIndex(where: { if case .user = $0 { true } else { false } }) else { return }
            for index in rows[..<last].indices {
                if case .project(.live(let id, var live)) = rows[index] {
                    live.wroteSince = true
                    rows[index] = .project(.live(id: id, live))
                }
            }
        }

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
            case .project(.result), .project(.suggested): return 20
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

        /// Where a project that is ready opens: the owner's words that the lead's last message answers, or
        /// that message, when it is not the first one after them.
        public var opening: String? {
            guard case let .prose(_, item, _, _, _)? = rows.last(where: { if case .prose = $0 { true } else { false } }),
                  let answer = rows.firstIndex(where: { if case let .prose(_, other, _, _, _) = $0 { other.id == item.id } else { false } }) else { return nil }
            let before = rows[..<answer].last { row in
                switch row {
                case .user, .prose: true
                default: false
                }
            }
            if case .user? = before { return before?.id }
            return rows[answer].id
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

        let entries = Self.entries(log.items, more: log.hasOlder, detail: detail)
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
            page.rows += made.takeStarted().map(AgentChatRow.project)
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
            case let .card(card):
                mark(card.closed, "card\(card.n)")
                flush()
                let row = ProjectCardRow(card, state: cards[card.n] ?? .init(), in: detail, isShut: isShut, isOpen: open.contains("project.card\(card.n)"))
                page.rows.append(.project(.suggested(row)))
                // Folded, it does not hide what still runs.
                let running = row.threads.filter(\.status.isOpen)
                if row.isFolded, !running.isEmpty {
                    let id = "card\(card.n).live"
                    page.rows.append(.project(.live(id: id, ProjectLive(threads: running, isOpen: open.contains("project.\(id)")))))
                }
            }
        }
        flush()
        page.fold()

        let head = detail.head
        // The first message is the goal at the top as soon as the lead starts, a little before the answer comes.
        let goal = detail.goal.trimmed
        page.rows += log.sent.filter { !isFirstMinute || goal.isEmpty || $0.text.trimmed != goal }.map(AgentChatRow.sent)
        // Unsure words that stand in the chat by now did arrive.
        page.rows += unsent.filter { !$0.isUnsure || !log.hasWords($0.text, after: $0.after) }.map { .project(.unsent($0)) }
        if let held { page.rows.append(.project(.held(held))) }
        if isFirstMinute, head.hold == .none, head.lead.state != .gone { page.rows.append(.project(.youCanLeave)) }
        if head.lead.state == .working, head.hold == .none, log.isLoaded, !isFirstMinute { page.rows.append(.project(.leadWorks)) }
        // Beside a card with its own button it would be a second one.
        let isCardOpen = page.rows.contains { if case let .project(.suggested(row)) = $0 { row.start != nil } else { false } }
        if head.isReady, !hasColumn, !isCardOpen, head.results > 0 || !detail.notes.isEmpty {
            page.rows.append(.project(.foot(results: head.results, notes: detail.notes.count)))
        }
        if hasAllInText { page.rows.append(.project(.ask)) }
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
    /// The questions of threads that the lead answered, with its words.
    private var answered: [Int64: String] = [:]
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
        var questions: Set<Int64> = []
        var waiting: [ProjectEvent] = []
        var isCertain = true
        for event in detail.events.sorted(by: { $0.n < $1.n }) {
            switch event.kind {
            case .returned: lastReturn[event.run] = event.n
            case .asked:
                asked[event.run] = event.n
                questions.insert(event.n)
            case .told:
                // An older daemon does not say which question it answers.
                let answers: Int64? = event.text.isEmpty ? asked[event.run] : event.answers
                if let n = answers, questions.contains(n) {
                    answered[n] = event.text
                    hidden.insert(event.n)
                    if asked[event.run] == n { asked[event.run] = nil }
                }
            case .lead where event.n == detail.events.map(\.n).min(): hidden.insert(event.n)
            case .checked, .decision: hidden.insert(event.n)
            default: break
            }
            // `decided` of an older daemon does not say which question it answers: two open at once are not told apart.
            if event.kind == .decision {
                decisions.append(event.say)
                waiting.append(event)
                if waiting.count > 1 { isCertain = false }
            } else if event.kind == .decided {
                if event.decision > 0, let index = waiting.firstIndex(where: { $0.decision == event.decision }) {
                    question[event.n] = waiting.remove(at: index).say
                } else if event.decision == 0 || waiting.first?.decision == 0 {
                    if isCertain, waiting.count == 1 { question[event.n] = waiting[0].say }
                    if !waiting.isEmpty { waiting.removeFirst() }
                }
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

    /// The threads in one row; one that is too old to be in the record is a sentence.
    mutating func takeStarted() -> [ProjectRow] {
        defer { started = [] }
        var rows: [ProjectRow] = []
        for event in started {
            guard let thread = detail.thread(event.run) else {
                rows.append(.aside(n: event.n, say: event.say))
                continue
            }
            // Its result is a card below, with the same name.
            if thread.result != nil, !thread.status.isOpen, lastReturn[event.run] != nil { continue }
            if case .live(let id, var live)? = rows.last {
                live.threads.append(thread)
                rows[rows.count - 1] = .live(id: id, live)
            } else {
                rows.append(.live(id: "\(event.n)", ProjectLive(threads: [thread], isOpen: open.contains("project.\(event.n)"))))
            }
        }
        return rows
    }

    private func title(_ event: ProjectEvent, before end: String) -> String {
        if let title = detail.thread(event.run)?.title { return title }
        return event.say.range(of: end).map { String(event.say[..<$0.lowerBound]) } ?? "A thread"
    }

    /// What stands behind "New header asked the lead: ".
    private func rest(_ event: ProjectEvent, after start: String) -> String {
        event.say.range(of: start).map { String(event.say[$0.upperBound...]).trimmed } ?? ""
    }

    /// "You stopped New header.", or the daemon's sentence where nobody knows who did.
    private func ended(_ event: ProjectEvent, _ did: String) -> String {
        let name = title(event, before: " was \(did).")
        switch event.by {
        case "": return event.say
        case "owner": return "You \(did) \(name)."
        case event.run: return "\(name) ended."
        default: return "The lead \(did) \(name)."
        }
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
                          answer: answered[n] ?? "", isAnswered: answered[n] != nil, isOpen: isOpen)
        case .blocked:
            return .stuck(n: n, title: title(event, before: " is blocked: "), why: rest(event, after: " is blocked: "), isOpen: isOpen)
        case .failed:
            return .failed(n: n, title: title(event, before: " failed: "), why: rest(event, after: " failed: "), run: thread?.status == .failed ? event.run : nil)
        case .silent:
            return .quiet(n: n, title: title(event, before: " ended its turn"), run: thread?.status == .silent ? event.run : nil)
        case .decided:
            if event.say.hasPrefix("You dismissed the question: ") {
                return .decided(n: n, question: rest(event, after: "You dismissed the question: "), answer: .dismissed, device: event.device)
            }
            if event.say.hasPrefix("You answered: ") { return .decided(n: n, question: question[n], answer: .said(rest(event, after: "You answered: ")), device: event.device) }
            if event.say.hasPrefix("You chose ") {
                var option = rest(event, after: "You chose ")
                if option.hasSuffix(".") { option.removeLast() }
                return .decided(n: n, question: question[n], answer: .chose(option), device: event.device)
            }
            return .aside(n: n, say: event.say)
        case .told where event.answers > 0 && !event.text.isEmpty:
            // The question is not among the events that are kept: the answer still has its words.
            return .aside(n: n, say: "The lead answered \(thread?.title ?? "a thread"): \(event.text)")
        case .stopped: return .aside(n: n, say: ended(event, "stopped"))
        case .closed: return .aside(n: n, say: ended(event, "closed"))
        case .lead: return .freshLead(n: n)
        case .included: return .included(n: n, count: max(1, event.count))
        default: return event.say.trimmed.isEmpty ? nil : .aside(n: n, say: event.say)
        }
    }
}
