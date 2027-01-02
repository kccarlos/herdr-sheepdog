import Foundation

// An agent's conversation as a chat ("View as chat"), read from its own session record by the daemon:
// `GET /api/agents/{pane_id}/chat` (dev/reference/ws-contract.md). Read only: what the person sends
// goes through the routes the terminal's composer uses.

/// What an agent's window shows. The chat is the default, where there is one.
public enum AgentWindowMode: String, Hashable, Sendable {
    case terminal, chat
}

/// The view of one open window. It starts on the remembered one, or on the terminal when the agent
/// waits there for something the chat cannot answer. Without a chat to show it moves to the terminal
/// by itself, but never away from what was chosen in this window. A view-only session has nothing but
/// its chat.
public struct AgentWindowChoice: Equatable, Sendable {
    public private(set) var mode: AgentWindowMode
    private var isChosen = false
    private let viewOnly: Bool

    public init(remembered: AgentWindowMode, needsTerminal: Bool, viewOnly: Bool = false) {
        mode = viewOnly ? .chat : needsTerminal ? .terminal : remembered
        self.viewOnly = viewOnly
    }

    public mutating func choose(_ next: AgentWindowMode) {
        guard !viewOnly else { return }
        mode = next
        isChosen = true
    }

    public mutating func noChat() {
        if !isChosen, !viewOnly { mode = .terminal }
    }
}

public enum AgentChat {
    /// The daemon feature behind it.
    public static let feature = "chat"
}

/// One entry of the conversation. A `kind`, `what` or `state` this app does not know reads as a
/// notice, another tool, done.
public struct AgentChatItem: Codable, Equatable, Identifiable, Sendable {
    public enum Kind: String, Codable, Sendable {
        case user, assistant, thinking, tool, notice

        public init(from decoder: Decoder) throws {
            self = Kind(rawValue: try decoder.singleValueContainer().decode(String.self)) ?? .notice
        }
    }

    public struct Picture: Codable, Equatable, Hashable, Identifiable, Sendable {
        public var ref: String
        public var name: String
        public var id: String { ref }

        enum CodingKeys: String, CodingKey { case ref, name }

        public init(ref: String, name: String) {
            self.ref = ref
            self.name = name
        }

        public init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: CodingKeys.self)
            ref = try c.decode(String.self, forKey: .ref)
            name = try c.decodeIfPresent(String.self, forKey: .name) ?? ""
        }
    }

    public struct Tool: Codable, Equatable, Sendable {
        public enum What: String, Codable, Sendable {
            case run, read, edit, search, web, agent, ask, other

            public init(from decoder: Decoder) throws {
                self = What(rawValue: try decoder.singleValueContainer().decode(String.self)) ?? .other
            }
        }

        public enum State: String, Codable, Sendable {
            case running, done, failed

            public init(from decoder: Decoder) throws {
                self = State(rawValue: try decoder.singleValueContainer().decode(String.self)) ?? .done
            }
        }

        /// The agent's own name for it.
        public var name: String
        public var what: What
        /// One line: the command, the file, the query.
        public var title: String
        public var input: String?
        public var output: String?
        public var state: State

        enum CodingKeys: String, CodingKey { case name, what, title, input, output, state }

        public init(name: String, what: What, title: String, input: String? = nil, output: String? = nil, state: State = .done) {
            self.name = name
            self.what = what
            self.title = title
            self.input = input
            self.output = output
            self.state = state
        }

        public init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: CodingKeys.self)
            name = try c.decodeIfPresent(String.self, forKey: .name) ?? ""
            what = try c.decodeIfPresent(What.self, forKey: .what) ?? .other
            title = try c.decodeIfPresent(String.self, forKey: .title) ?? ""
            input = try c.decodeIfPresent(String.self, forKey: .input)
            output = try c.decodeIfPresent(String.self, forKey: .output)
            state = try c.decodeIfPresent(State.self, forKey: .state) ?? .done
        }
    }

    public var id: String
    /// Its place in the record; several items can share one.
    public var line: Int64
    public var kind: Kind
    public var at: Date?
    /// Markdown from the assistant, plain text from anyone else.
    public var text: String?
    /// `text` is not all of it.
    public var cut: Bool
    public var images: [Picture]
    public var tool: Tool?

    enum CodingKeys: String, CodingKey { case id, line, kind, at, text, cut, images, tool }

    public init(id: String, line: Int64, kind: Kind, at: Date? = nil, text: String? = nil, cut: Bool = false, images: [Picture] = [], tool: Tool? = nil) {
        self.id = id
        self.line = line
        self.kind = kind
        self.at = at
        self.text = text
        self.cut = cut
        self.images = images
        self.tool = tool
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decode(String.self, forKey: .id)
        line = try c.decode(Int64.self, forKey: .line)
        kind = try c.decode(Kind.self, forKey: .kind)
        // A time that cannot be read costs the time, not the message.
        let time = try? c.decodeIfPresent(String.self, forKey: .at)
        at = time.flatMap { RFC3339Date.date(from: $0) }
        text = try c.decodeIfPresent(String.self, forKey: .text)
        cut = try c.decodeIfPresent(Bool.self, forKey: .cut) ?? false
        images = try c.decodeIfPresent([Picture].self, forKey: .images) ?? []
        tool = try c.decodeIfPresent(Tool.self, forKey: .tool)
    }
}

/// The reply to `GET /api/agents/{pane_id}/chat`.
public struct AgentChatPage: Codable, Equatable, Sendable {
    /// Opaque: sent back with the next question.
    public var rev: String
    /// Oldest first.
    public var items: [AgentChatItem]
    /// There are items before the first one (the newest page, a reset, an older page).
    public var more: Bool
    public var unchanged: Bool
    /// The conversation is another one now: drop every item held.
    public var reset: Bool
    /// The line the news starts at, when the one asked for was too far back.
    public var from: Int64?
    /// How full the agent's context is, in percent; nil when this answer does not say.
    public var contextUsed: Int?

    enum CodingKeys: String, CodingKey {
        case rev, items, more, unchanged, reset, from
        case contextUsed = "context_used"
    }

    /// An item this app cannot read is left out; it does not cost the page.
    private struct Readable: Decodable {
        let item: AgentChatItem?
        init(from decoder: Decoder) throws { item = try? AgentChatItem(from: decoder) }
    }

    public init(rev: String, items: [AgentChatItem] = [], more: Bool = false, unchanged: Bool = false, reset: Bool = false, from: Int64? = nil, contextUsed: Int? = nil) {
        self.rev = rev
        self.items = items
        self.more = more
        self.unchanged = unchanged
        self.reset = reset
        self.from = from
        self.contextUsed = contextUsed
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        rev = try c.decodeIfPresent(String.self, forKey: .rev) ?? ""
        let read = try c.decodeIfPresent([Readable].self, forKey: .items) ?? []
        items = read.compactMap { $0.item }
        more = try c.decodeIfPresent(Bool.self, forKey: .more) ?? false
        unchanged = try c.decodeIfPresent(Bool.self, forKey: .unchanged) ?? false
        reset = try c.decodeIfPresent(Bool.self, forKey: .reset) ?? false
        from = try c.decodeIfPresent(Int64.self, forKey: .from)
        contextUsed = try c.decodeIfPresent(Int.self, forKey: .contextUsed)
    }
}

/// The daemon answered, and there is no chat (or no picture) to give.
public enum AgentChatProblem: Error, Equatable, Sendable {
    /// Its Sheepdog has no such route.
    case tooOld
    /// The daemon's reason, and its sentence for the person.
    case refused(reason: String, sentence: String)

    public static let tooOldSentence = "This computer's Sheepdog is too old for the chat. Update it to use View as chat."

    /// The line in a picture's place.
    public static func pictureWords(_ error: Error, name: String) -> String {
        let name = name.isEmpty ? "The picture" : name
        guard case let .refused(reason, sentence)? = error as? AgentChatProblem else { return "\(name) could not be loaded." }
        switch reason {
        case "gone": return "\(name) is no longer there."
        case "too_large": return "\(name) is too big to show here."
        case "not_image": return "\(name) is not a picture this app can show."
        default: return sentence.isEmpty ? "\(name) could not be shown." : sentence
        }
    }
}

// MARK: - The conversation held

/// The items the app holds, and the words sent that are not among them yet: a value, so the update
/// rule is tested without a daemon.
public struct AgentChatLog: Equatable, Sendable {
    public enum Ask: Equatable, Sendable {
        /// The newest page.
        case newest
        /// Every item from this line on, unless nothing changed since `rev`.
        case news(rev: String, from: Int64)
        /// The page before this line.
        case older(rev: String, before: Int64)
    }

    /// Words sent from here, shown until the record has them.
    public struct Sent: Equatable, Identifiable, Sendable {
        public let id: Int
        public let text: String
        let at: Date
        /// The record's last line when they were sent: only an item after it can be these words.
        var after: Int64
        /// The daemon took them.
        var delivered = false
        /// The agent has worked since.
        var worked: Bool
        /// Its turn is over, and so many more answers may still bring them.
        var grace: Int?
    }

    /// How far back a running tool is still followed.
    static let watched = 150
    /// A command such as /compact never comes back as a message.
    static let patience: TimeInterval = 60
    /// Beyond `most`, only the newest `kept` stay (`trim`).
    static let most = 600, kept = 400

    public private(set) var items: [AgentChatItem] = []
    /// There is more before the first item.
    public private(set) var hasOlder = false
    /// A page has arrived; it can be empty.
    public private(set) var isLoaded = false
    /// How full the agent's context is, in percent, as last said; nil when not known.
    public private(set) var contextUsed: Int?
    public private(set) var sent: [Sent] = []
    /// The items are what the phone kept; the computer has not answered yet.
    public private(set) var isKept = false
    private var rev = ""
    /// The user items that already stood for sent words.
    private var claimed: Set<String> = []
    private var sentCount = 0
    private var isWorking = false

    public init() {}

    // MARK: Asking

    public var nextAsk: Ask {
        guard !rev.isEmpty, let last = items.last else { return .newest }
        let running = items.suffix(Self.watched).first { $0.kind == .tool && $0.tool?.state == .running }
        return .news(rev: rev, from: (running ?? last).line)
    }

    public var olderAsk: Ask? {
        guard hasOlder, let first = items.first else { return nil }
        return .older(rev: rev, before: first.line)
    }

    /// The page before a line that find in the chat has come to.
    public func ask(before line: Int64) -> Ask { .older(rev: rev, before: line) }

    /// Seconds until the next question.
    public func pause(working: Bool) -> TimeInterval { working || !sent.isEmpty ? 1.5 : 4 }

    // MARK: Folding answers in

    /// What the phone kept of this chat, until the computer answers.
    public mutating func restore(_ kept: [AgentChatItem]) {
        guard !isLoaded, items.isEmpty, !kept.isEmpty else { return }
        items = Self.unique(kept)
        isKept = true
    }

    /// - Parameter keepsAbove: the reader is further up in what the phone kept: the lines over the first
    ///   new page stay, when it follows on them, so that the one being read does not go.
    public mutating func apply(_ page: AgentChatPage, to ask: Ask, keepsAbove: Bool = false, now: Date = Date()) {
        isLoaded = true
        let kept = isKept && keepsAbove && !page.reset ? items : []
        isKept = false
        if page.reset || ask == .newest {
            rev = page.rev
            items = Self.unique(Self.above(page.items, in: kept) + page.items)
            hasOlder = page.more && !items.isEmpty
            contextUsed = page.contextUsed
        } else if case let .news(_, from) = ask {
            rev = page.rev
            contextUsed = page.contextUsed ?? contextUsed
            if !page.unchanged { items = Self.unique(items.filter { $0.line < page.from ?? from } + page.items) }
        } else if case let .older(_, before) = ask {
            // Not its `rev`: news that came with it would then never be asked for.
            guard before == items.first?.line else { return }
            items = Self.unique(page.items.filter { $0.line < before } + items)
            hasOlder = page.more && !page.items.isEmpty
            return
        }
        settleSent(reset: page.reset, now: now)
    }

    /// Lets the oldest items go, in whole lines. Only for a reader at the end.
    public mutating func trim() {
        guard items.count > Self.most else { return }
        let first = items[items.count - Self.kept].line
        let rest = items.filter { $0.line >= first }
        guard rest.count < items.count else { return }
        items = rest
        hasOlder = true
    }

    /// Those before the page, if it holds the same conversation.
    private static func above(_ page: [AgentChatItem], in kept: [AgentChatItem]) -> [AgentChatItem] {
        guard let first = page.first, kept.contains(where: { $0.id == first.id && $0.line == first.line && $0.text == first.text }) else { return [] }
        return kept.filter { $0.line < first.line }
    }

    private static func unique(_ items: [AgentChatItem]) -> [AgentChatItem] {
        var seen = Set<String>()
        return items.filter { seen.insert($0.id).inserted }
    }

    // MARK: Words sent

    /// The words go out: shown at once. Returns their id for `delivered` or `failed`.
    public mutating func send(_ text: String, working: Bool, now: Date = Date()) -> Int {
        sentCount += 1
        isWorking = working
        sent.append(Sent(id: sentCount, text: text.trimmed, at: now, after: items.last?.line ?? .min, worked: working))
        return sentCount
    }

    public mutating func delivered(_ id: Int) {
        guard let i = sent.firstIndex(where: { $0.id == id }) else { return }
        sent[i].delivered = true
    }

    public mutating func failed(_ id: Int) { sent.removeAll { $0.id == id } }

    /// The agent started or stopped working. When a turn ends and the words still did not come, they
    /// were a command: they go after the next answers.
    public mutating func agentWorks(_ working: Bool) {
        isWorking = working
        for i in sent.indices {
            if working {
                sent[i].worked = true
            } else if sent[i].worked, sent[i].delivered, sent[i].grace == nil {
                sent[i].grace = 2
            }
        }
    }

    private mutating func settleSent(reset: Bool, now: Date) {
        guard !sent.isEmpty else {
            claimed = []
            return
        }
        if reset {
            // Another record: its lines count anew, and /clear is what made it.
            sent.removeAll { $0.text.hasPrefix("/") }
            for i in sent.indices { sent[i].after = .min }
            claimed = []
        }
        var waiting: [Sent] = []
        for var words in sent {
            let wanted = Self.flat(words.text)
            if let item = items.first(where: { $0.kind == .user && $0.line > words.after && !claimed.contains($0.id) && Self.item($0, says: wanted) }) {
                // The same words sent twice are two messages; several queued ones can be one.
                if Self.flat(item.text ?? "") == wanted { claimed.insert(item.id) }
                continue
            }
            // While the agent works they can wait in its queue, and after its turn `grace` counts.
            if words.delivered, !isWorking, words.grace == nil, now.timeIntervalSince(words.at) > Self.patience { continue }
            if let grace = words.grace {
                if grace <= 1 { continue }
                words.grace = grace - 1
            }
            waiting.append(words)
        }
        sent = waiting
    }

    /// The line of the last item: what comes later stands after it.
    public var lastLine: Int64 { items.last?.line ?? .min }

    /// The user's words stand in the record, after this line.
    public func hasWords(_ text: String, after line: Int64) -> Bool {
        let wanted = Self.flat(text)
        return items.contains { $0.kind == .user && $0.line > line && Self.item($0, says: wanted) }
    }

    private static func item(_ item: AgentChatItem, says wanted: String) -> Bool {
        let said = flat(item.text ?? "")
        if said == wanted || said.contains(wanted) || isMasked(said, wanted) { return true }
        guard item.cut else { return false }
        let start = said.hasSuffix("…") ? String(said.dropLast()) : said
        return !start.isEmpty && wanted.hasPrefix(start)
    }

    /// The record's words are these, with a secret in them masked.
    private static func isMasked(_ said: String, _ wanted: String) -> Bool {
        let parts = said.components(separatedBy: "[REDACTED]")
        guard parts.count > 1, wanted.hasPrefix(parts[0]), wanted.hasSuffix(parts[parts.count - 1]) else { return false }
        var rest = wanted[...]
        for part in parts where !part.isEmpty {
            guard let found = rest.range(of: part) else { return false }
            rest = rest[found.upperBound...]
        }
        return true
    }

    /// Words with every run of white space as one space.
    static func flat(_ text: String) -> String {
        text.split(whereSeparator: { $0.isWhitespace }).joined(separator: " ")
    }
}

// MARK: - The client

extension DaemonClient {
    /// `GET /api/agents/{pane_id}/chat`. Without a chat to give it throws an `AgentChatProblem`.
    public func agentChat(paneID: String, _ ask: AgentChatLog.Ask = .newest) async throws -> AgentChatPage {
        try await chatPage(encodedPath: DaemonClient.agentPath(paneID: paneID, suffix: "chat"), ask)
    }

    /// `GET /api/agents/{pane_id}/chat/image?ref=`: a picture's bytes. Never decoded here.
    public func agentChatImage(paneID: String, ref: String) async throws -> Data {
        try await chatPicture(encodedPath: DaemonClient.agentPath(paneID: paneID, suffix: "chat/image"), ref: ref)
    }

    /// A page of a chat, an agent's or a project's.
    func chatPage(encodedPath: String, _ ask: AgentChatLog.Ask) async throws -> AgentChatPage {
        let query: [(String, String)] = switch ask {
        case .newest: []
        case let .news(rev, from): [("rev", rev), ("from", String(from))]
        case let .older(rev, before): [("rev", rev), ("before", String(before))]
        }
        let request = try filesRequest(encodedPath: encodedPath, query: query)
        let (data, response) = try await perform(request)
        if let refusal = chatRefusal(data: data, response: response) { throw refusal }
        do {
            return try DaemonClient.decoder.decode(AgentChatPage.self, from: data)
        } catch {
            throw DaemonError.malformed("the chat did not decode")
        }
    }

    func chatPicture(encodedPath: String, ref: String) async throws -> Data {
        var request = try filesRequest(encodedPath: encodedPath, query: [("ref", ref)])
        // Up to 16 MiB over a slow link: the timeout is for silence, not the total.
        request.timeoutInterval = 60
        let (data, response) = try await perform(request)
        if let refusal = chatRefusal(data: data, response: response) { throw refusal }
        return data
    }

    /// The error for a non-2xx answer. A 404 without a reason is a daemon without the route.
    private func chatRefusal(data: Data, response: URLResponse) -> Error? {
        guard let http = response as? HTTPURLResponse else { return DaemonError.malformed("no HTTP response") }
        if (200 ..< 300).contains(http.statusCode) { return nil }
        if http.statusCode == 401 { return DaemonError.unauthorized(endpoint: endpoint.display) }
        let object = (try? JSONSerialization.jsonObject(with: data)) as? [String: Any]
        let sentence = object?["error"] as? String ?? ""
        if let reason = object?["reason"] as? String { return AgentChatProblem.refused(reason: reason, sentence: sentence) }
        // A project's own refusal: the project is gone, or its record could not be read.
        if let refusal = ProjectRefusal(data: data, status: http.statusCode) { return AgentChatProblem.refused(reason: refusal.code, sentence: refusal.sentence) }
        if http.statusCode == 404 { return AgentChatProblem.tooOld }
        return DaemonError.rejected(status: http.statusCode, message: sentence)
    }
}
