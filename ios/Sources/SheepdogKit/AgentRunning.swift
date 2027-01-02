import Foundation

// What an agent started that still runs, and the usage limit its turn stopped at
// (dev/reference/ws-contract.md "What still runs" and "Stopped at a usage limit").

/// `running` of an agent in `GET /api/state`, only while something runs, and `failed`.
public struct RunningCounts: Codable, Equatable, Sendable {
    /// The daemon feature behind it.
    public static let feature = "agent-running"

    public var commands: Int
    public var agents: Int

    public init(commands: Int = 0, agents: Int = 0) {
        self.commands = commands
        self.agents = agents
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        commands = try c.decodeIfPresent(Int.self, forKey: .commands) ?? 0
        agents = try c.decodeIfPresent(Int.self, forKey: .agents) ?? 0
    }

    public var total: Int { commands + agents }
}

/// `usage_limit` of an agent in `GET /api/state`. It goes when the agent works again, not when its time has come.
public struct UsageLimit: Codable, Equatable, Sendable {
    public enum Which: String, Codable, Equatable, Sendable {
        /// The one of five hours.
        case session
        case week, month
        /// Not a limit in time: nothing is left to pay with.
        case credit
        case unknown

        /// A limit from a newer daemon is one that is not known.
        public init(from decoder: Decoder) throws {
            self = Which(rawValue: try decoder.singleValueContainer().decode(String.self)) ?? .unknown
        }
    }

    public var which: Which?
    /// Nil when nobody knows it.
    public var resetsAt: Date?

    enum CodingKeys: String, CodingKey {
        case which
        case resetsAt = "resets_at"
    }

    public init(which: Which? = nil, resetsAt: Date? = nil) {
        self.which = which
        self.resetsAt = resetsAt
    }

    /// By the clock of this device.
    public func isOver(at now: Date) -> Bool { which != .credit && resetsAt.map { $0 <= now } ?? false }
}

/// One thing of `GET /api/agents/{pane_id}/running`.
public struct RunningItem: Codable, Equatable, Identifiable, Sendable {
    public enum Kind: String, Codable, Equatable, Sendable {
        case command, agent

        public init(from decoder: Decoder) throws {
            self = Kind(rawValue: try decoder.singleValueContainer().decode(String.self)) ?? .command
        }
    }

    public enum State: String, Codable, Equatable, Sendable {
        case running, done, failed, stopped
        /// It does not run any more as far as anyone can say, and nobody wrote how it ended.
        case unknown

        public init(from decoder: Decoder) throws {
            self = State(rawValue: try decoder.singleValueContainer().decode(String.self)) ?? .unknown
        }
    }

    public var id: String
    public var kind: Kind
    /// Can be empty.
    public var title: String
    public var state: State
    public var began: Date?
    public var ended: Date?
    /// The last lines of a command. In the list only some have them (`DaemonClient.agentRunning`).
    public var output: String?
    /// What a sub-agent that ended has said.
    public var answer: String?
    /// A command's own words, only when it was asked for alone.
    public var command: String?

    public init(id: String, kind: Kind, title: String, state: State, began: Date? = nil, ended: Date? = nil, output: String? = nil, answer: String? = nil, command: String? = nil) {
        self.id = id
        self.kind = kind
        self.title = title
        self.state = state
        self.began = began
        self.ended = ended
        self.output = output
        self.answer = answer
        self.command = command
    }
}

// MARK: - Where an agent stands

/// What the state's own place says of an agent, where it is not its state and for how long.
public enum AgentStanding: Equatable, Sendable {
    case plain
    /// Its turn is over, and something it started runs on.
    case stillRuns(RunningCounts)
    case limit(UsageLimit)
}

extension Agent {
    /// Its turn is over, and no question or error of it waits.
    private var rests: Bool {
        guard !isViewOnly, state == .done || state == .idle else { return false }
        return attention.map { $0.group == .done } ?? true
    }

    /// A limit comes before what still runs.
    public var standing: AgentStanding {
        guard rests else { return .plain }
        if let usageLimit { return .limit(usageLimit) }
        if let running, running.total > 0 { return .stillRuns(running) }
        return .plain
    }

    /// The list has it under Working then. The same as the daemon's `still_running`, but for an agent
    /// that was put away, which the daemon does not say.
    public var isStillRunning: Bool { if case .stillRuns = standing { true } else { false } }

    /// The limit that stands on its card and its page.
    public var shownLimit: UsageLimit? { if case let .limit(limit) = standing { limit } else { nil } }

    /// The state whose colour its dot has: no green "Done" while something runs on or a limit stopped it.
    public var dotState: State {
        switch standing {
        case .plain: shownState
        case .stillRuns: .working
        case .limit: .idle
        }
    }

    /// What its page says of what runs. A session one can only look at shows nothing of it.
    public var shownRunning: RunningCounts? {
        guard !isViewOnly, let running, running.total > 0 else { return nil }
        return running
    }

    /// What failed while nobody looked, once nothing runs any more. It goes with the agent's next turn.
    public var shownFailed: RunningCounts? {
        guard rests, shownRunning == nil, let failed, failed.total > 0 else { return nil }
        return failed
    }

    /// Its turn is over: what runs "still" runs.
    public var turnIsOver: Bool { state == .done || state == .idle }

    /// "Mark as unread" is for a finished turn, also when something of it runs on.
    public var canMarkUnread: Bool { attention?.group == .done && !isUnread }

    /// The line below the task, where the plan stands when there is one: what runs beside the work, or
    /// beside a limit.
    public var workLine: String? {
        guard let counts = shownRunning else { return nil }
        if group == .working, state == .working, shownPlan == nil { return counts.words(still: false) }
        return shownLimit == nil ? nil : counts.words(still: true)
    }
}

extension RunningItem {
    /// The computer does not name it any more: nobody can say that it runs.
    fileprivate var gone: RunningItem {
        var gone = self
        if gone.state == .running { gone.state = .unknown }
        return gone
    }
}

// MARK: - The list

/// What an agent started, in the order its list shows. While the list is open nothing changes its place:
/// `take` changes the words where they are, and only a new list is a new order.
public struct BackgroundList: Equatable, Sendable {
    /// What ran when the list was opened, then what began since.
    public private(set) var first: [RunningItem]
    /// What had ended when it was opened.
    public private(set) var ended: [RunningItem]

    public init(_ items: [RunningItem]) {
        // The longest first; what has no time counts as new.
        first = items.filter { $0.state == .running }.sorted { ($0.began ?? .distantFuture, $0.id) < ($1.began ?? .distantFuture, $1.id) }
        // The newest first, and what nobody knows the end of last.
        ended = items.filter { $0.state != .running }.sorted {
            if ($0.state == .unknown) != ($1.state == .unknown) { return $1.state == .unknown }
            let a = $0.ended ?? $0.began ?? .distantPast, b = $1.ended ?? $1.began ?? .distantPast
            return a == b ? $0.id < $1.id : a > b
        }
    }

    public var all: [RunningItem] { first + ended }
    public var isEmpty: Bool { first.isEmpty && ended.isEmpty }
    /// "Ended" stands only below something else.
    public var hasHeading: Bool { !first.isEmpty && !ended.isEmpty }

    public func item(_ id: String) -> RunningItem? { all.first { $0.id == id } }

    /// How many of it run.
    public var counts: RunningCounts {
        let running = all.filter { $0.state == .running }
        let agents = running.filter { $0.kind == .agent }.count
        return RunningCounts(commands: running.count - agents, agents: agents)
    }

    /// The answer of the computer, read again.
    public mutating func take(_ items: [RunningItem]) {
        let now = Dictionary(items.map { ($0.id, $0) }, uniquingKeysWith: { a, _ in a })
        let known = Set(all.map(\.id))
        // The list has no command's own words: what was read alone stays.
        func next(_ row: RunningItem) -> RunningItem {
            guard var item = now[row.id] else { return row.gone }
            item.command = item.command ?? row.command
            return item
        }
        first = first.map(next) + BackgroundList(items.filter { !known.contains($0.id) }).all
        ended = ended.map(next)
    }

    /// The answer about the thing `id` alone: none when the computer does not know it any more.
    public mutating func take(_ item: RunningItem?, for id: String) {
        func next(_ row: RunningItem) -> RunningItem {
            guard row.id == id else { return row }
            return item ?? row.gone
        }
        first = first.map(next)
        ended = ended.map(next)
    }

    /// How high the list is when there is room for `limit`: where the edge would fall between two rows it
    /// goes through the middle of the next one, so that one sees that there is more. `rows` are their
    /// upper and lower edges.
    public static func height(rows: [ClosedRange<Double>], content: Double, limit: Double) -> Double {
        guard content > limit else { return content }
        for row in rows {
            let room = (row.upperBound - row.lowerBound) / 4
            guard limit < row.upperBound - room else { continue }
            return limit > row.lowerBound + room ? limit : (row.lowerBound + row.upperBound) / 2
        }
        return limit
    }
}

extension DaemonClient {
    /// `GET /api/agents/{pane}/running`. Ask only a daemon that lists `RunningCounts.feature`. With `id` that
    /// thing alone, a command then with its output whatever its state.
    public func agentRunning(paneID: String, id: String? = nil) async throws -> [RunningItem] {
        struct Reply: Decodable { let items: [RunningItem] }
        let request = try filesRequest(encodedPath: DaemonClient.agentPath(paneID: paneID, suffix: "running"), query: id.map { [("id", $0)] } ?? [])
        let (data, response) = try await perform(request)
        guard let http = response as? HTTPURLResponse else { throw DaemonError.malformed("no HTTP response") }
        guard (200 ..< 300).contains(http.statusCode) else {
            throw http.statusCode == 401 ? DaemonError.unauthorized(endpoint: endpoint.display) : DaemonError.rejected(status: http.statusCode, message: "")
        }
        guard let reply = try? DaemonClient.decoder.decode(Reply.self, from: data) else { throw DaemonError.malformed("the list did not decode") }
        return reply.items
    }
}
