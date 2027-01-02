import Foundation

// The threads a lead suggests (dev/reference/ws-contract.md "Projects"): what a card holds, which of its
// rows are ticked, and what it shows. Pure, as the web page's `web/projects/suggest.js`, which has the
// same rules.

/// One thread a lead suggests.
public struct ProjectSuggestion: Decodable, Equatable, Identifiable, Sendable {
    /// Its start did not work.
    public struct Failed: Decodable, Equatable, Sendable {
        public var at: Date?
        public var why: String

        enum CodingKeys: String, CodingKey { case at, why }

        public init(at: Date? = nil, why: String) {
            self.at = at
            self.why = why
        }

        public init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: CodingKeys.self)
            at = c.date(.at)
            why = c.string(.why)
        }
    }

    public var id: String
    public var title: String
    /// What the owner gets from it, in one line.
    public var line: String
    public var brief: String
    public var points: [String]
    public var files: [String]
    public var write: Bool
    /// It works in a copy of the folder.
    public var copy: Bool
    public var kind: String
    public var model: String
    /// The lead would begin with it.
    public var begin: Bool
    /// The thread it became; empty until then.
    public var run: String
    /// Who started it: `owner` or `lead`.
    public var by: String
    public var failed: Failed?
    /// Why it cannot start now, as a sentence.
    public var blocked: String

    enum CodingKeys: String, CodingKey { case id, title, line, brief, points, files, write, copy, kind, model, begin, run, by, failed, blocked }

    public init(id: String, title: String, line: String = "", brief: String = "", points: [String] = [], files: [String] = [], write: Bool = false,
                copy: Bool = false, kind: String = "claude", model: String = "", begin: Bool = false, run: String = "", by: String = "",
                failed: Failed? = nil, blocked: String = "") {
        self.id = id
        self.title = title
        self.line = line
        self.brief = brief
        self.points = points
        self.files = files
        self.write = write
        self.copy = copy
        self.kind = kind
        self.model = model
        self.begin = begin
        self.run = run
        self.by = by
        self.failed = failed
        self.blocked = blocked
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decode(String.self, forKey: .id)
        title = c.string(.title).trimmed.nonEmpty ?? id
        line = c.string(.line)
        brief = c.string(.brief)
        points = c.list(.points)
        files = c.list(.files)
        write = c.read(.write) ?? false
        copy = c.read(.copy) ?? false
        kind = c.string(.kind)
        model = c.string(.model)
        begin = c.read(.begin) ?? false
        run = c.string(.run)
        by = c.string(.by)
        failed = c.read(.failed)
        blocked = c.string(.blocked)
    }

    /// It can be ticked, if there is room.
    var isFree: Bool { run.isEmpty && blocked.isEmpty }

    /// "Did not start. The terminal did not open."
    public var failedWords: String? { failed.map { ["Did not start.", Self.sentence($0.why)].filter { !$0.isEmpty }.joined(separator: " ") } }

    /// Over its files: one that only reads changes none of them.
    public var filesTitle: String { write ? "Changes these files" : "Files to look at" }

    /// What the field begins with.
    public var aboutWords: String { "About “\(title)”: " }
    public var againWords: String { "Suggest “\(title)” again. " }

    private static func sentence(_ words: String) -> String {
        guard let words = words.trimmed.nonEmpty else { return "" }
        return words.prefix(1).uppercased() + words.dropFirst() + (words.last.map { ".!?。！？…".contains($0) } == true ? "" : ".")
    }
}

/// What a lead suggested at one time: a card in the conversation.
public struct ProjectSuggestions: Decodable, Equatable, Identifiable, Sendable {
    public var n: Int64
    public var at: Date
    /// The lead's turn was over: the card stands there.
    public var closed: Date
    /// There is a newer one: nothing starts from this card any more.
    public var isOld: Bool
    /// How many can start now.
    public var room: Int
    /// Why not all of them, as a sentence.
    public var roomSay: String
    /// Why none can start now, as a sentence.
    public var blocked: String
    public var items: [ProjectSuggestion]

    public var id: Int64 { n }

    enum CodingKeys: String, CodingKey {
        case n, at, closed, room, blocked, items
        case isOld = "old"
        case roomSay = "room_say"
    }

    public init(n: Int64, at: Date, closed: Date? = nil, isOld: Bool = false, room: Int = 3, roomSay: String = "", blocked: String = "", items: [ProjectSuggestion]) {
        self.n = n
        self.at = at
        self.closed = closed ?? at
        self.isOld = isOld
        self.room = room
        self.roomSay = roomSay
        self.blocked = blocked
        self.items = items
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        n = try c.decode(Int64.self, forKey: .n)
        guard let time = c.date(.at) else {
            throw DecodingError.dataCorruptedError(forKey: .at, in: c, debugDescription: "a card needs its time")
        }
        at = time
        closed = c.date(.closed) ?? time
        isOld = c.read(.isOld) ?? false
        room = max(0, c.read(.room) ?? 0)
        roomSay = c.string(.roomSay)
        blocked = c.string(.blocked)
        items = c.list(.items)
    }

    public func item(_ id: String) -> ProjectSuggestion? { items.first { $0.id == id } }

    // MARK: - Ticks

    /// The ticked rows, in the order they were ticked: never more than can start now.
    /// - Parameter kept: what was ticked here; nil is the lead's own choice.
    public func ticks(_ kept: [String]?) -> [String] {
        guard !isOld, blocked.isEmpty else { return [] }
        let free = items.filter(\.isFree)
        let ids = kept.map { $0.filter { id in free.contains { $0.id == id } } } ?? free.filter(\.begin).map(\.id)
        return Array(ids.prefix(room))
    }

    /// The ticks after a tap on a row's box. Where no more fit, the tick that was first moves here.
    public func tapped(_ id: String, _ kept: [String]?) -> [String] {
        let ticks = ticks(kept)
        if ticks.contains(id) { return ticks.filter { $0 != id } }
        guard !isOld, blocked.isEmpty, room > 0, item(id)?.isFree == true else { return ticks }
        return Array(ticks.dropFirst(ticks.count < room ? 0 : 1)) + [id]
    }

    /// What was ticked while the whole card can start nothing: to see, not to start.
    public func held(_ kept: [String]?) -> [String] {
        isOld || blocked.isEmpty ? [] : kept?.filter { item($0)?.run.isEmpty == true } ?? items.filter { $0.begin && $0.run.isEmpty }.map(\.id)
    }

    /// What changes where Start stands, or what it does. The ticks are not in it: who ticks a row may
    /// press Start at once.
    public func mark(_ state: ProjectCardState) -> SettleMark {
        SettleMark(id: "card\(n)", hash: state.going.isEmpty ? state.says : "on its way",
                   state: ([blocked, roomSay] + items.map { "\($0.run)|\($0.blocked)|\($0.failed?.why ?? "")" }).joined(separator: "\n"))
    }

    /// As the card has them: they start in this order.
    public func inOrder(_ ids: [String]) -> [String] { items.map(\.id).filter(ids.contains) }
}

extension Projects {
    /// The daemon feature behind it: the lead suggests threads, and the owner starts them with a tap.
    public static let suggestFeature = "project-suggest"
}

/// What this device did with a card, and has not heard back of.
public struct ProjectCardState: Equatable, Sendable {
    /// Nil until the first tap on a box.
    public var kept: [String]?
    /// On their way: no second start goes out until the computer said what became of these.
    public var going: [String] = []
    /// Why they did not start, or that there was no answer.
    public var says = ""

    public init(kept: [String]? = nil, going: [String] = [], says: String = "") {
        self.kept = kept
        self.going = going
        self.says = says
    }

    public static let noAnswer = "No answer. Looking again…"

    /// Of a start without an answer, when the computer answers again and says nothing of it.
    static func notStarted(_ silent: Int, of all: Int, computer: String) -> String {
        "\(silent < all ? "Not all of them started" : all == 1 ? "It did not start" : "They did not start"), as far as \(computer) says."
    }

    /// What becomes of a start that failed: with a refusal it did not happen. Else nobody knows yet, and
    /// only the project, read again, can say it. It is never sent again by itself.
    public static func isLost(_ error: Error) -> Bool {
        if error is ProjectRefusal { return false }
        switch error as? DaemonError {
        case let .rejected(status, _): return status >= 500
        case .unauthorized, .pairing, .untrusted: return false
        default: return true
        }
    }
}

/// A card as the conversation draws it: all that changes it is in here.
public struct ProjectCardRow: Equatable, Sendable {
    public var card: ProjectSuggestions
    public var state: ProjectCardState
    /// Those of its threads that the project still has.
    public var threads: [ProjectThread]
    /// Nothing can be sent from here now.
    public var isShut: Bool
    /// A notice over the field says why nothing starts.
    var isSaidBelow: Bool
    /// An earlier card is one line, until it is opened.
    public var isFolded: Bool
    public var isOpen: Bool

    public init(_ card: ProjectSuggestions, state: ProjectCardState = .init(), in detail: ProjectDetail, isShut: Bool = false, isOpen: Bool = false) {
        self.card = card
        self.state = state
        let runs = card.items.map(\.run)
        threads = detail.threads.filter { runs.contains($0.id) }
        self.isShut = isShut
        isSaidBelow = !detail.head.asksYou && ProjectNotice(detail, notifies: false) != nil
        isFolded = card.isOld || detail.head.archived
        self.isOpen = isOpen
    }

    public enum Line: Equatable, Sendable {
        /// It is a thread now.
        case thread(ProjectThread)
        /// A thread that is no longer in the record.
        case closed
        case starting
        case box(isOn: Bool, isFaint: Bool, canTap: Bool)
        /// Of an earlier card: to read.
        case words
    }

    public var isBusy: Bool { !state.going.isEmpty }
    public var ticks: [String] { isBusy ? state.going : card.blocked.isEmpty ? card.ticks(state.kept) : card.held(state.kept) }
    public var mark: SettleMark { card.mark(state) }

    public func line(_ item: ProjectSuggestion) -> Line {
        if let thread = threads.first(where: { $0.id == item.run }) { return .thread(thread) }
        if !item.run.isEmpty { return .closed }
        if isFolded { return .words }
        if state.going.contains(item.id) { return .starting }
        let cannot = !item.blocked.isEmpty || !card.blocked.isEmpty || card.room == 0
        let isOn = ticks.contains(item.id)
        return .box(isOn: isOn, isFaint: !isOn && (cannot || ticks.count >= card.room), canTap: !cannot && !isBusy && !isShut)
    }

    /// Start, under the rows. Nil when there is nothing to start any more.
    public var start: (title: String, isOn: Bool)? {
        let count = ticks.count
        guard !isFolded, card.items.contains(where: { $0.run.isEmpty }),
              count > 0 || card.items.allSatisfy(\.run.isEmpty) || !state.says.isEmpty else { return nil }
        return (count > 0 ? "Start \(count)" : "Start", count > 0 && !isBusy && !isShut && card.blocked.isEmpty)
    }

    /// Beside Start.
    public var note: String { state.says.nonEmpty ?? (card.blocked.isEmpty ? card.roomSay : isSaidBelow ? "" : card.blocked) }

    /// "3 threads suggested, 1 started", of an earlier card.
    public var foldedWords: String {
        let begun = card.items.filter { !$0.run.isEmpty }.count
        return Self.count(card.items.count) + " suggested" + (begun > 0 ? ", \(begun) started" : "")
    }

    static func count(_ n: Int) -> String { "\(n) thread\(n == 1 ? "" : "s")" }
}

/// Threads that the lead started in a row, under its words: each says where it is.
public struct ProjectLive: Equatable, Sendable {
    /// More of them than one over this stand behind "2 more".
    static let most = 3

    public var threads: [ProjectThread]
    /// The owner wrote since: threads that are all over become one line.
    public var wroteSince: Bool
    /// The line, or "2 more", was tapped.
    public var isOpen: Bool

    public init(threads: [ProjectThread], wroteSince: Bool = false, isOpen: Bool = false) {
        self.threads = threads
        self.wroteSince = wroteSince
        self.isOpen = isOpen
    }

    /// The one line of threads that are all over.
    public var folded: (sign: ProjectSign, words: String)? {
        guard wroteSince, threads.count > 1, !threads.contains(where: \.status.isOpen) else { return nil }
        let bad = threads.filter { $0.result == nil && [.silent, .failed, .stopped, .closed].contains($0.status) }.count
        let isChecked = threads.allSatisfy { $0.checked != nil }
        return (bad > 0 ? .failed : isChecked ? .checked : .returned,
                ProjectCardRow.count(threads.count) + ", " + (bad > 0 ? "\(bad) did not finish" : isChecked ? "all done" : "all returned"))
    }

    public var shown: [ProjectThread] {
        if folded != nil { return isOpen ? threads : [] }
        return isOpen || threads.count <= Self.most + 1 ? threads : Array(threads.prefix(Self.most))
    }

    /// Behind "2 more".
    public var more: Int { folded == nil ? threads.count - shown.count : 0 }
}

/// A suggestion's own page.
public enum ProjectBrief {
    /// The suggestion with this id, and its card.
    public static func find(_ id: String, in detail: ProjectDetail?) -> (card: ProjectSuggestions, item: ProjectSuggestion)? {
        for card in detail?.suggestions ?? [] {
            if let item = card.item(id) { return (card, item) }
        }
        return nil
    }

    /// "Suggested 10:56", "Suggested yesterday, 18:40".
    public static func suggested(_ at: Date, now: Date = Date(), calendar: Calendar = .current) -> String {
        let time = at.appFormatted(date: .omitted, time: .shortened)
        let day = ProjectHead.when(at, now: now, calendar: calendar)
        return calendar.isDate(at, inSameDayAs: now) ? "Suggested \(time)" : "Suggested \(day), \(time)"
    }

    /// Why it does not start now, or did not.
    public static func note(_ card: ProjectSuggestions, _ item: ProjectSuggestion, says: String) -> String? {
        guard !card.isOld else { return nil }
        return says.nonEmpty ?? card.blocked.nonEmpty ?? item.blocked.nonEmpty ?? (card.room == 0 ? card.roomSay.nonEmpty : nil) ?? item.failedWords
    }

    public static func canStart(_ card: ProjectSuggestions, _ item: ProjectSuggestion) -> Bool {
        !card.isOld && card.blocked.isEmpty && card.room > 0 && item.isFree
    }

    public static let copyWords = "In its own copy of the folder. The lead brings it together after a check. Changes that are not committed are not in it."
}
