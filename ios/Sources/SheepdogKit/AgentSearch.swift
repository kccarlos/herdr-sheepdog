import Foundation
import Observation

// The search over the lists of agents: by name on the device, and by what was said in their chats, which
// each computer looks for itself (dev/reference/ws-contract.md "Search in the chats").

/// What the user looks for.
public struct AgentSearch: Equatable, Sendable {
    /// The daemon feature behind the search in the chats.
    public static let feature = "search"

    /// As typed, with single spaces.
    public let words: String

    public init(_ typed: String) { words = Self.oneSpace(typed) }

    public var isEmpty: Bool { words.isEmpty }
    /// The daemon takes two characters or more, and at most 200.
    public var reachesChats: Bool { (2 ... 200).contains(words.unicodeScalars.count) }

    /// The words are in the agent's name, title, space or folder (its own name, not the path to it).
    public func matches(_ agent: Agent) -> Bool {
        let folder = agent.cwd.map { ($0 as NSString).lastPathComponent }
        let texts: [String?] = [agent.spoken, agent.alias, agent.title, agent.workspaceLabel, folder]
        return isEmpty || texts.compactMap { $0 }.contains { Self.oneSpace($0).range(of: words, options: .caseInsensitive) != nil }
    }

    static func oneSpace(_ text: String) -> String {
        text.split(whereSeparator: \.isWhitespace).joined(separator: " ")
    }
}

extension FactoryAgentsList {
    /// The list while the user looks for something: the agents it finds, and nothing else.
    public func matching(_ search: AgentSearch) -> FactoryAgentsList {
        search.isEmpty ? self : FactoryAgentsList(agents: agents.all.filter(search.matches), heads: [], questions: [])
    }
}

/// What the chats have, of every computer that was asked.
public struct ChatSearch: Equatable, Sendable {
    public struct Hit: Equatable, Hashable, Sendable {
        /// The other computer the agent is on; nil for the current one.
        public var computer: String?
        public var paneID: String
        /// A line of the chat around the words.
        public var text: String

        public init(computer: String? = nil, paneID: String, text: String) {
            self.computer = computer
            self.paneID = paneID
            self.text = text
        }
    }

    public var hits: [Hit]
    /// Not every chat was read, or not to its start.
    public var partial: Bool
    /// A computer gave no answer.
    public var failed: Bool

    public init(hits: [Hit] = [], partial: Bool = false, failed: Bool = false) {
        self.hits = hits
        self.partial = partial
        self.failed = failed
    }

    /// Several computers' answers as one, in their order.
    public init(joining all: [ChatSearch]) {
        self.init(hits: all.flatMap(\.hits), partial: all.contains(where: \.partial), failed: all.contains(where: \.failed))
    }

    /// What the page says besides the hits it shows, nil when they say it all.
    public func note(shown: Int) -> String? {
        if failed { return "Not every computer could be searched." }
        let none = shown == 0 ? "No chat has these words." : nil
        let part = partial ? "Not everything was searched: a chat is very long, or it took too long." : nil
        let both = [none, part].compactMap { $0 }
        return both.isEmpty ? nil : both.joined(separator: " ")
    }
}

extension ChatSearch.Hit {
    /// Its agent, if a list shows it: not a factory project's own, nor one on a computer that is away.
    public func agent(current: FactoryAgentsList, others: [ComputerSnapshot]) -> Agent? {
        let list: FactoryAgentsList? = computer == nil ? current : others.first { $0.id == computer && $0.reachability.isOnline }?.factoryList
        return list?.agents.all.first { $0.paneID == paneID }
    }
}

/// One list's search field and what it found.
@MainActor
@Observable
public final class AgentSearchModel {
    public enum Chats: Equatable, Sendable {
        /// Nothing to look for, or no computer that can look.
        case off
        case searching
        case found(ChatSearch)
    }

    /// A search to run: the field's words, and how often the user asked for them again.
    public struct Run: Equatable, Sendable {
        public var search: AgentSearch
        var again = 0
    }

    public var text = ""
    public private(set) var chats: Chats = .off
    private var again = 0
    /// The run that `chats` answers.
    @ObservationIgnored private var answered: Run?

    public init() {}

    public var search: AgentSearch { AgentSearch(text) }
    public var run: Run { Run(search: search, again: again) }

    public func clear() { if !text.isEmpty { text = "" } }
    public func retry() { again += 1 }

    /// Runs `run`, once the user has stopped typing. The caller cancels it when `run` changes, and may start
    /// the same one again (the list comes back into view): it is not asked twice.
    public func lookInChats(after pause: Duration = .milliseconds(300), offered: @MainActor () async -> Bool,
                            look: @MainActor (String) async -> ChatSearch) async {
        let mine = run
        guard mine != answered else { return }
        chats = .off
        answered = nil
        guard mine.search.reachesChats, await offered(), !Task.isCancelled else { return }
        chats = .searching
        try? await Task.sleep(for: pause)
        guard !Task.isCancelled else { return }
        let found = await look(mine.search.words)
        guard !Task.isCancelled, mine == run else { return }
        answered = mine
        chats = .found(found)
    }
}

extension DaemonClient {
    /// `POST /api/agents/search {"q": …}`: the agents of this computer whose chat has the words. In the
    /// body, so that no log of addresses has them.
    public func searchChats(_ words: String) async throws -> ChatSearch {
        struct Reply: Decodable {
            struct Hit: Decodable {
                var paneID: String
                var text: String

                enum CodingKeys: String, CodingKey {
                    case text
                    case paneID = "pane_id"
                }
            }
            var hits: [Hit]
            var partial: Bool?
        }
        let request = try request(path: "/api/agents/search", method: "POST", body: JSONSerialization.data(withJSONObject: ["q": words]))
        let (data, response) = try await perform(request)
        guard let http = response as? HTTPURLResponse else { throw DaemonError.malformed("no HTTP response") }
        guard (200 ..< 300).contains(http.statusCode) else {
            throw http.statusCode == 401 ? DaemonError.unauthorized(endpoint: endpoint.display) : DaemonError.rejected(status: http.statusCode, message: "")
        }
        guard let reply = try? DaemonClient.decoder.decode(Reply.self, from: data) else { throw DaemonError.malformed("the search did not decode") }
        return ChatSearch(hits: reply.hits.map { .init(paneID: $0.paneID, text: $0.text) }, partial: reply.partial == true)
    }
}
