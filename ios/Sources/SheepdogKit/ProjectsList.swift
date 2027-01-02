import Foundation

/// A project in a list, with the computer it is on.
public struct ProjectListItem: Equatable, Identifiable, Sendable {
    public let computerID: String
    /// Nil with one computer.
    public let computerName: String?
    public let head: ProjectHead
    /// Ready, and not opened since.
    public let isNew: Bool
    /// Its computer does not answer: what the head says is from before.
    public let isOffline: Bool

    public var id: String { "\(computerID)|\(head.id)" }
    /// It waits for the owner, though nothing is asked: a tap lets it go on.
    public var waitsForYou: Bool { !isOffline && head.place() == .you }
    public var sign: ProjectSign { isOffline ? .idle : ProjectSign(head, isNew: isNew) }

    public init(computerID: String, computerName: String? = nil, head: ProjectHead, isNew: Bool = false, isOffline: Bool = false) {
        self.computerID = computerID
        self.computerName = computerName
        self.head = head
        self.isNew = isNew
        self.isOffline = isOffline
    }

    /// The last line: the computer, with several, then where it stands.
    public func line(now: Date = Date(), calendar: Calendar = .current) -> String {
        let line = isOffline ? "Can't be reached now" : head.listLine(isNew: isNew, now: now, calendar: calendar)
        return [computerName, line].compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: " · ")
    }
}

/// The projects of all computers, as one group: also when the agents are grouped by computer.
public struct ProjectsList: Equatable, Sendable {
    /// At least one computer has projects.
    public var isOffered = false
    /// These stand first, and only there.
    public var needsYou: [ProjectListItem] = []
    public var others: [ProjectListItem] = []
    public var archived: [ProjectListItem] = []

    public init() {}

    /// What waits for the owner first, then what works, then the rest, over all computers.
    @MainActor
    public init(_ computers: [ComputerModel], namesComputers: Bool, seen: ProjectsSeen) {
        for computer in computers where computer.projects.isOffered {
            isOffered = true
            let isOffline = if case .offline = computer.reachability { true } else { false }
            func item(_ head: ProjectHead) -> ProjectListItem {
                ProjectListItem(computerID: computer.id, computerName: namesComputers ? computer.name : nil, head: head,
                                isNew: seen.isNew(head, on: computer.id), isOffline: isOffline)
            }
            for head in computer.projects.heads {
                if head.asksYou, !isOffline { needsYou.append(item(head)) } else { others.append(item(head)) }
            }
            archived += computer.projects.archived.map(item)
        }
        needsYou = Self.sorted(needsYou)
        others = Self.sorted(others)
    }

    /// What works keeps its place: its last event is always a moment ago, and a list that is read at a
    /// glance must not move.
    static func sorted(_ items: [ProjectListItem], now: Date = Date()) -> [ProjectListItem] {
        func place(_ item: ProjectListItem) -> Int {
            if item.isOffline { return 3 }
            switch item.head.place(at: now) {
            case .you: return item.head.asksYou ? 0 : 1
            case .working: return 2
            case .rest: return 3
            }
        }
        return items.enumerated().map { (place: place($0.element), index: $0.offset, item: $0.element) }.sorted { a, b in
            if a.place != b.place { return a.place < b.place }
            let (first, second) = (a.item.head.lastAt ?? .distantPast, b.item.head.lastAt ?? .distantPast)
            return a.place == 2 || first == second ? a.index < b.index : first > second
        }.map { $0.item }
    }

    public var all: [ProjectListItem] { needsYou + others }
    public var isEmpty: Bool { needsYou.isEmpty && others.isEmpty }

    /// By name, while the user looks for something.
    public func matching(_ search: AgentSearch) -> [ProjectListItem] {
        search.isEmpty ? [] : all.filter { AgentSearch.oneSpace($0.head.name).range(of: search.words, options: .caseInsensitive) != nil }
    }
}
