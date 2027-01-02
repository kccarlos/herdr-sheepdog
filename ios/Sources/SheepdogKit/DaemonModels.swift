import Foundation

/// `GET /api/hello` — public, so the app can confirm it found a sheepdog
/// daemon and whether it needs a token before it opens anything else.
public struct Hello: Codable, Equatable, Sendable {
    public struct Audio: Codable, Equatable, Sendable {
        public var inHz: Int
        public var outHz: Int
        public var format: String

        enum CodingKeys: String, CodingKey {
            case inHz = "in_hz"
            case outHz = "out_hz"
            case format
        }

        public init(inHz: Int, outHz: Int, format: String) {
            self.inHz = inHz
            self.outHz = outHz
            self.format = format
        }
    }

    public var name: String
    public var version: String
    /// What the voice calls itself (the daemon's `voice.name`).
    public var voiceName: String?
    /// `"token"` or `"none"`.
    public var auth: String
    public var ws: String
    public var audio: Audio
    /// The live session's provider and model (`gemini`, `gemini-3.8-live`).
    public var voiceProvider: String?
    public var voiceModel: String?
    /// Optional contract features, available before `/ws` opens.
    public var features: [String]?
    /// The `/ws` protocol the daemon speaks and the oldest client protocol
    /// it serves (dev/ws-contract.md "Protocol version and handshake").
    public var `protocol`: Int?
    public var minProtocol: Int?
    /// This computer: its id (the daemon id the app keys everything by)
    /// and its name (the daemon's `computer.name`).
    public var computer: Computer?
    /// The daemon keeps the reply to a POST sent with an `Idempotency-Key`
    /// (dev/reference/ws-contract.md "Idempotency keys"), so a typed line or a
    /// New agent may be retried after a timeout.
    public var idempotencyKeys: Bool?
    /// Why the live terminal is unavailable, from this daemon (e.g. an old
    /// herdr or herdr-core without `terminal.attach`). Absent when the
    /// live terminal is available.
    public var termUnavailable: String?

    public struct Computer: Codable, Equatable, Sendable {
        public var id: String
        public var name: String

        public init(id: String, name: String) {
            self.id = id
            self.name = name
        }
    }

    enum CodingKeys: String, CodingKey {
        case name, version, auth, ws, audio, `protocol`, computer
        case minProtocol = "min_protocol"
        case voiceName = "voice_name"
        case voiceProvider = "voice_provider"
        case voiceModel = "voice_model"
        case features
        case idempotencyKeys = "idempotency_keys"
        case termUnavailable = "term_unavailable"
    }

    public var needsToken: Bool { auth == "token" }
    public var displayName: String { voiceName?.isEmpty == false ? voiceName! : "Sheepdog" }

    public init(name: String, version: String, voiceName: String? = nil, auth: String, ws: String, audio: Audio,
                voiceProvider: String? = nil, voiceModel: String? = nil, protocol p: Int? = nil,
                minProtocol: Int? = nil, termUnavailable: String? = nil, features: [String]? = nil) {
        self.name = name
        self.version = version
        self.voiceName = voiceName
        self.auth = auth
        self.ws = ws
        self.audio = audio
        self.voiceProvider = voiceProvider
        self.voiceModel = voiceModel
        self.features = features
        self.protocol = p
        self.minProtocol = minProtocol
        self.termUnavailable = termUnavailable
    }
}

/// One agent, from `GET /api/state` (the same list as
/// `GET /api/agents`).
///
/// A lenient mirror of the daemon's `state.Agent`: only the fields the app
/// shows are decoded, so a daemon that grows a field does not break us.
public struct Agent: Codable, Equatable, Identifiable, Sendable {
    /// `state.Block`: the last time the agent was blocked.
    public struct Block: Codable, Equatable, Sendable {
        public var question: String?
        public var seenAt: Date?
        /// The question was answered (by tap, voice or the orchestrator).
        public var answered: Bool?
        /// The option sheepdog sent, and how it came (`voice` or `tap`);
        /// absent when the agent left the question some other way.
        public var answer: String?
        public var via: String?
        /// The agent waits at a screen Sheepdog could not read.
        public var unread: Bool?

        enum CodingKeys: String, CodingKey {
            case question, answered, answer, via, unread
            case seenAt = "seen_at"
        }

        public init(question: String? = nil, seenAt: Date? = nil, answered: Bool? = nil, answer: String? = nil, via: String? = nil, unread: Bool? = nil) {
            self.question = question
            self.seenAt = seenAt
            self.answered = answered
            self.answer = answer
            self.via = via
            self.unread = unread
        }
    }

    /// `state.Result`: what the agent last finished, as the user heard
    /// it — the announcement (`spoken`) and the orchestrator's detail for it.
    public struct Result: Codable, Equatable, Sendable {
        public var spoken: String?
        public var detail: String?
        public var at: Date?

        public init(spoken: String? = nil, detail: String? = nil, at: Date? = nil) {
            self.spoken = spoken
            self.detail = detail
            self.at = at
        }
    }

    /// `state.JournalEntry`: one stop of the worker, read from its own
    /// transcript — what it wrote for a human, the instruction it was on,
    /// the files it touched and its tool counts.
    public struct JournalEntry: Codable, Equatable, Sendable {
        public var at: Date?
        /// `done`, `idle` or `blocked`.
        public var event: String?
        /// The worker's last message, at most 600 characters.
        public var lastAssistant: String?
        public var instruction: String?
        public var filesTouched: [String]?
        public var tools: [String: Int]?

        enum CodingKeys: String, CodingKey {
            case at, event, instruction, tools
            case lastAssistant = "last_assistant"
            case filesTouched = "files_touched"
        }

        public init(at: Date? = nil, event: String? = nil, lastAssistant: String? = nil, instruction: String? = nil, filesTouched: [String]? = nil, tools: [String: Int]? = nil) {
            self.at = at
            self.event = event
            self.lastAssistant = lastAssistant
            self.instruction = instruction
            self.filesTouched = filesTouched
            self.tools = tools
        }
    }

    /// The daemon's herdr states.
    public enum State: String, Codable, Equatable, Sendable {
        case idle, working, blocked, done, unknown, exited
        /// Only shown (`shownState`): the daemon does not send it.
        case running

        /// Lenient decode: an unrecognised state reads as `.unknown` rather
        /// than failing the whole `/api/state` response.
        public init(from decoder: Decoder) throws {
            let raw = try decoder.singleValueContainer().decode(String.self)
            self = State(rawValue: raw) ?? .unknown
        }
    }

    public var paneID: String
    public var alias: String
    public var kind: String?
    public var workspaceLabel: String?
    public var name: String?
    public var state: State
    public var stateSince: Date?
    /// When this agent appeared in its pane. A later agent in the same pane has its own.
    public var firstSeen: Date?
    public var currentTask: String?
    public var lastTask: String?
    public var lastBlock: Block?
    public var lastResult: Result?
    /// The work journal, oldest first (at most 20 entries).
    public var journal: [JournalEntry]?
    /// Injected by the debug page rather than seen through herdr.
    public var synthetic: Bool?
    /// The name the user hears (the daemon's spoken name).
    public var spoken: String?
    /// The pane's working folder on the computer (where "Open shell here"
    /// opens).
    public var cwd: String?
    /// The agent's own session title (Claude Code's, Codex's thread
    /// name), when it has one.
    public var title: String?
    /// Group, unread, pinned and muted (`attention`).
    public var attention: AgentAttention?
    public var labels: [String: String]?
    /// A session that another agent's terminal carries: the daemon shows it and takes nothing for it.
    public var viewOnly: Bool?
    /// The pane id of the agent whose terminal carries this session.
    public var terminal: String?
    /// How many sessions this agent's terminal carries. Each is an agent of its own beside it.
    public var sessions: Int?
    /// Where the code of a stopped agent stands ("3 files not committed"), in the daemon's words. Nil when it is not sure.
    public var codeState: String?
    /// The pull request of the branch it is on. Nil when there is none, or the daemon does not know.
    public var pullRequest: PullRequest?
    /// Waits on the computer until the agent is done. Nil when nothing does, or the daemon is older.
    public var heldMessage: HeldMessage?
    /// The project it is the lead or a thread of (feature `projects`). Nil for an agent on its own.
    public var project: ProjectTag?
    /// Whether it can be talked to by its own voice. Nil for an agent without one.
    public var call: VoiceCallOffer?
    /// The step it is at, while it works on its own list (feature `agent-plan`).
    public var plan: AgentPlan?
    /// What it started that still runs (feature `agent-running`). Nil when nothing does.
    public var running: RunningCounts?
    /// What of it failed after the agent's last turn had ended. Nil for none.
    public var failed: RunningCounts?
    /// Its last turn stopped at this limit of its plan (feature `usage-limit`).
    public var usageLimit: UsageLimit?

    public struct PullRequest: Codable, Equatable, Sendable {
        /// Its state in the daemon's words ("PR #12: checks running").
        public var line: String
        public var url: String

        public init(line: String, url: String) {
            self.line = line
            self.url = url
        }

        /// Its page, when that is an https address.
        public var link: URL? {
            guard let link = URL(string: url), link.scheme?.lowercased() == "https", link.host != nil else { return nil }
            return link
        }
    }

    public var isViewOnly: Bool { viewOnly == true }
    /// Its sessions stand for it in the lists, unless it needs the user itself.
    public var isListedBySessions: Bool { (sessions ?? 0) > 0 && group != .needsYou }

    public var isFactoryAgent: Bool { !(labels?["sheepdog.project"]?.trimmed.isEmpty ?? true) }

    public var id: String { paneID }

    /// The spoken name, else the alias.
    public var displayName: String {
        if let s = spoken?.trimmed, !s.isEmpty { return s }
        return alias
    }

    enum CodingKeys: String, CodingKey {
        case alias, kind, name, state, journal, synthetic, spoken, cwd, title, attention, labels, terminal, sessions, project, call, plan, running, failed
        case usageLimit = "usage_limit"
        case viewOnly = "view_only"
        case codeState = "code_state"
        case pullRequest = "pull_request"
        case heldMessage = "held_message"
        case paneID = "pane_id"
        case workspaceLabel = "workspace_label"
        case stateSince = "state_since"
        case firstSeen = "first_seen"
        case currentTask = "current_task"
        case lastTask = "last_task"
        case lastBlock = "last_block"
        case lastResult = "last_result"
    }

    public init(
        paneID: String,
        alias: String,
        kind: String? = nil,
        workspaceLabel: String? = nil,
        name: String? = nil,
        state: State,
        stateSince: Date? = nil,
        currentTask: String? = nil,
        lastTask: String? = nil,
        lastBlock: Block? = nil,
        lastResult: Result? = nil,
        journal: [JournalEntry]? = nil,
        synthetic: Bool? = nil,
        spoken: String? = nil,
        cwd: String? = nil,
        title: String? = nil,
        attention: AgentAttention? = nil,
        labels: [String: String]? = nil,
        firstSeen: Date? = nil,
        viewOnly: Bool? = nil,
        terminal: String? = nil,
        sessions: Int? = nil,
        codeState: String? = nil,
        pullRequest: PullRequest? = nil,
        heldMessage: HeldMessage? = nil,
        project: ProjectTag? = nil,
        call: VoiceCallOffer? = nil,
        plan: AgentPlan? = nil,
        running: RunningCounts? = nil,
        failed: RunningCounts? = nil,
        usageLimit: UsageLimit? = nil
    ) {
        self.paneID = paneID
        self.alias = alias
        self.kind = kind
        self.workspaceLabel = workspaceLabel
        self.name = name
        self.state = state
        self.stateSince = stateSince
        self.currentTask = currentTask
        self.lastTask = lastTask
        self.lastBlock = lastBlock
        self.lastResult = lastResult
        self.journal = journal
        self.synthetic = synthetic
        self.spoken = spoken
        self.cwd = cwd
        self.title = title
        self.attention = attention
        self.labels = labels
        self.firstSeen = firstSeen
        self.viewOnly = viewOnly
        self.terminal = terminal
        self.sessions = sessions
        self.codeState = codeState
        self.pullRequest = pullRequest
        self.heldMessage = heldMessage
        self.project = project
        self.call = call
        self.plan = plan
        self.running = running
        self.failed = failed
        self.usageLimit = usageLimit
    }

    /// The one-line subtitle on a chip: the pending question wins, then an
    /// unanswered block, then the last result, then the current task.
    public func subtitle(pendingQuestion: String?) -> String? {
        if let q = pendingQuestion?.trimmed, !q.isEmpty { return q }
        if state == .blocked, lastBlock?.answered != true, let q = lastBlock?.question?.trimmed, !q.isEmpty { return q }
        if let r = lastResult?.spoken?.trimmed, !r.isEmpty { return r }
        if let t = currentTask?.trimmed, !t.isEmpty { return t }
        return nil
    }

    /// An Agents card's second line: what it works on now, else its last
    /// task, else its own title (an agent started by hand has only that).
    public var cardLine: String? {
        if waitsElsewhere { return Agent.waitsElsewhereSays }
        for text in [currentTask, lastTask, title] {
            if let t = text?.trimmed, !t.isEmpty { return t }
        }
        return nil
    }

    /// A card's line on its code: where it stands, then its pull request.
    public var codeLine: String? { codeParts.isEmpty ? nil : codeParts.joined(separator: " · ") }

    public var codeParts: [String] {
        [codeState, pullRequest?.line].compactMap { $0?.trimmed }.filter { !$0.isEmpty }
    }

    /// The line under an open agent's name: where its code stands, then `place`. The code comes first, since the end is what a narrow header cuts.
    public func headerLine(place: String?) -> String? {
        let parts = [codeState, place].compactMap { $0?.trimmed }.filter { !$0.isEmpty }
        return parts.isEmpty ? nil : parts.joined(separator: " · ")
    }

    /// "Run the benchmark against staging? — Yes": the last question and
    /// the answer chosen, once it was answered.
    public var answeredQuestion: String? {
        guard let block = lastBlock, block.answered == true, let q = block.question?.trimmed, !q.isEmpty else { return nil }
        guard let answer = block.answer?.trimmed, !answer.isEmpty else { return q }
        return "\(q) — \(answer)"
    }

    /// The newest journal entry that carries what the worker wrote for a
    /// human, if the daemon has read one from its transcript.
    public var lastWorkerMessage: JournalEntry? {
        journal?.last { !($0.lastAssistant?.trimmed.isEmpty ?? true) }
    }

    /// The card has said nothing yet: no last result and no worker message.
    /// Only then does it promise that the first message shows when the
    /// agent stops; an agent that has stopped, with a result, has its say.
    public var awaitsFirstMessage: Bool {
        lastWorkerMessage == nil && (lastResult?.spoken?.trimmed.isEmpty ?? true)
    }

    /// "4 min", "2 h 5 min", "just now": how long the agent has been in its
    /// state at `now`. Nil without a `state_since`.
    public func timeInState(at now: Date) -> String? {
        guard let since = stateSince else { return nil }
        return Agent.duration(now.timeIntervalSince(since))
    }

    /// A short duration for people: under a minute is "just now".
    public static func duration(_ seconds: TimeInterval) -> String {
        let s = max(0, Int(seconds))
        if s < 60 { return "just now" }
        let minutes = s / 60
        if minutes < 60 { return "\(minutes) min" }
        let hours = minutes / 60
        if hours < 48 {
            let rest = minutes % 60
            return rest == 0 ? "\(hours) h" : "\(hours) h \(rest) min"
        }
        return "\(hours / 24) days"
    }
}

/// One choice of an approval prompt: `options[]` of `/api/state`'s pending
/// action, of the `pending.created` event and of an `approval` item.
/// `index` is 1-based and is what `POST /api/pending/answer` takes.
public struct PendingOption: Codable, Equatable, Hashable, Sendable {
    public var index: Int
    public var label: String
    public var keys: [String]
    /// The option the prompt's cursor is on (what enter selects).
    public var isDefault: Bool
    /// The text the prompt draws under the label (`description`: Claude
    /// Code's AskUserQuestion); nil for options without one.
    public var detail: String?
    /// The agent recommends this one (`recommended`): its label ended in
    /// "(Recommended)" on the screen.
    public var isRecommended: Bool
    /// The label without the recommendation marker (`title`, sent only
    /// with `recommended`).
    public var title: String?
    /// Its box has a tick in the terminal (`ticked`, only with the
    /// question's `button`).
    public var isTicked: Bool

    enum CodingKeys: String, CodingKey {
        case index, label, keys, title
        case isDefault = "default"
        case detail = "description"
        case isRecommended = "recommended"
        case isTicked = "ticked"
    }

    public init(index: Int, label: String, keys: [String] = [], isDefault: Bool = false, detail: String? = nil, isRecommended: Bool = false, title: String? = nil, isTicked: Bool = false) {
        self.index = index
        self.label = label
        self.keys = keys
        self.isDefault = isDefault
        self.detail = detail
        self.isRecommended = isRecommended
        self.title = title
        self.isTicked = isTicked
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        index = try c.decodeIfPresent(Int.self, forKey: .index) ?? 0
        label = try c.decodeIfPresent(String.self, forKey: .label) ?? ""
        keys = try c.decodeIfPresent([String].self, forKey: .keys) ?? []
        isDefault = try c.decodeIfPresent(Bool.self, forKey: .isDefault) ?? false
        detail = try c.decodeIfPresent(String.self, forKey: .detail)
        isRecommended = try c.decodeIfPresent(Bool.self, forKey: .isRecommended) ?? false
        title = try c.decodeIfPresent(String.self, forKey: .title)
        isTicked = try c.decodeIfPresent(Bool.self, forKey: .isTicked) ?? false
    }

    public func encode(to encoder: Encoder) throws {
        var c = encoder.container(keyedBy: CodingKeys.self)
        try c.encode(index, forKey: .index)
        try c.encode(label, forKey: .label)
        try c.encode(keys, forKey: .keys)
        try c.encode(isDefault, forKey: .isDefault)
        try c.encodeIfPresent(detail, forKey: .detail)
        if isRecommended { try c.encode(true, forKey: .isRecommended) }
        if isTicked { try c.encode(true, forKey: .isTicked) }
        try c.encodeIfPresent(title, forKey: .title)
    }

    /// The label to show: without the recommendation marker when the
    /// daemon split it off (the card shows a "Recommended" tag instead).
    public var displayLabel: String {
        if let title = title?.trimmed, !title.isEmpty { return title }
        return label
    }

    /// The description, when there is one worth showing.
    public var displayDetail: String? {
        guard let d = detail?.trimmed, !d.isEmpty else { return nil }
        return d
    }

    /// "No, and tell Codex what to do differently" — the one to style as
    /// destructive.
    public var isNegative: Bool {
        let l = label.trimmed.lowercased()
        return l == "no" || l.hasPrefix("no,") || l.hasPrefix("no ") || l.hasPrefix("no.") || l.hasPrefix("deny") || l.hasPrefix("reject")
    }

    /// What VoiceOver reads on the button: "Approve: Yes, proceed", then
    /// ", recommended" and the description when the option has them.
    public var accessibilityLabel: String {
        "\(isNegative ? "Decline" : "Approve"): \(tickAccessibilityLabel)"
    }

    /// The same on a row that is only ticked: nothing is approved yet.
    public var tickAccessibilityLabel: String {
        var text = displayLabel
        if isRecommended { text += ", recommended" }
        if let d = displayDetail { text += ". \(d)" }
        return text
    }

    /// Older daemons (and older log lines) send options without an index:
    /// number them by position, 1-based, the way the daemon does.
    static func normalised(_ options: [PendingOption]?) -> [PendingOption]? {
        guard let options else { return nil }
        return options.enumerated().map { offset, option in
            var o = option
            if o.index <= 0 { o.index = offset + 1 }
            return o
        }
    }
}

/// The single-slot pending action from `GET /api/state` (and the payload
/// of a `pending.created` event).
public struct PendingAction: Codable, Equatable, Sendable {
    public var id: String
    public var paneID: String
    public var kind: String
    public var spokenSummary: String?
    public var question: String?
    public var options: [PendingOption]?
    /// The agent's alias (`/api/state` and `pending.created` only).
    public var agent: String?
    /// The plain-words summary (`summary`; `/api/state` also sends it as
    /// `spoken_summary`).
    public var summary: String?
    /// The command the prompt is about, when it shows one.
    public var command: String?
    /// When the question opened (`created_at`): orders questions from several
    /// computers by age.
    public var createdAt: Date?
    /// Set on a factory ask card (`fask-…`): its project, task and kind.
    public var factory: FactoryAskMeta?
    /// Set on a question that takes several answers: the terminal's word for
    /// going on ("Next", "Submit"). Its options are ticked, then sent together.
    public var button: String?
    /// Set when the user's own words can answer it.
    public var ownWords: OwnWords?
    /// The change it is about (feature `pending-edit`). Nil when it is about none, or the daemon is older.
    public var edit: PendingEdit?

    public enum OwnWords: String, Codable, Sendable {
        /// Typed as the answer.
        case answer
        /// A No, and then the agent's next message.
        case decline
    }

    enum CodingKeys: String, CodingKey {
        case id, kind, question, options, agent, summary, command, factory, button, edit
        case ownWords = "own_words"
        case createdAt = "created_at"
        case paneID = "pane_id"
        case spokenSummary = "spoken_summary"
    }

    public init(
        id: String,
        paneID: String,
        kind: String,
        spokenSummary: String? = nil,
        question: String? = nil,
        options: [PendingOption]? = nil,
        agent: String? = nil,
        summary: String? = nil,
        command: String? = nil,
        createdAt: Date? = nil,
        factory: FactoryAskMeta? = nil,
        button: String? = nil,
        edit: PendingEdit? = nil
    ) {
        self.id = id
        self.paneID = paneID
        self.kind = kind
        self.spokenSummary = spokenSummary
        self.question = question
        self.options = PendingOption.normalised(options)
        self.agent = agent
        self.summary = summary
        self.command = command
        self.createdAt = createdAt
        self.factory = factory
        self.button = button
        self.edit = edit
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        factory = try? c.decodeIfPresent(FactoryAskMeta.self, forKey: .factory)
        id = try c.decode(String.self, forKey: .id)
        paneID = try c.decodeIfPresent(String.self, forKey: .paneID) ?? ""
        kind = try c.decodeIfPresent(String.self, forKey: .kind) ?? ""
        spokenSummary = try c.decodeIfPresent(String.self, forKey: .spokenSummary)
        question = try c.decodeIfPresent(String.self, forKey: .question)
        // Older lines carry a count here, not the options.
        options = PendingOption.normalised(try? c.decodeIfPresent([PendingOption].self, forKey: .options))
        agent = try c.decodeIfPresent(String.self, forKey: .agent)
        summary = try c.decodeIfPresent(String.self, forKey: .summary)
        createdAt = (try? c.decodeIfPresent(Date.self, forKey: .createdAt)) ?? nil
        command = try c.decodeIfPresent(String.self, forKey: .command)
        button = try c.decodeIfPresent(String.self, forKey: .button)
        // A way this app does not know is none.
        ownWords = try c.decodeIfPresent(String.self, forKey: .ownWords).flatMap(OwnWords.init(rawValue:))
        edit = (try? c.decodeIfPresent(PendingEdit.self, forKey: .edit)) ?? nil
    }

    /// A worker's approval prompt the user can answer by tap.
    public var isAnswerPrompt: Bool { kind == "answer_prompt" && !(options ?? []).isEmpty }

    /// What the card says, in plain words.
    public var displaySummary: String {
        for candidate in [summary, spokenSummary, question] {
            if let s = candidate?.trimmed, !s.isEmpty { return s }
        }
        return "An agent is waiting for your answer."
    }

    /// Builds the action from a `pending.created` event (its payload is the
    /// pending view; the pane comes from the event).
    public init?(event: DaemonEvent) {
        guard event.type == "pending.created",
              let data = try? JSONEncoder().encode(event.payload),
              var action = try? JSONDecoder().decode(PendingAction.self, from: data)
        else { return nil }
        if action.paneID.isEmpty { action.paneID = event.paneID ?? "" }
        // The event has counts only: until the state brings the change, nothing can be answered.
        if action.edit != nil { action.edit = PendingEdit(state: .reading) }
        self = action
    }
}

/// The orchestrator's model, from `/api/state`'s `brain`, when the daemon
/// sends one.
public struct BrainInfo: Codable, Equatable, Sendable {
    public var provider: String?
    public var model: String?

    public init(provider: String? = nil, model: String? = nil) {
        self.provider = provider
        self.model = model
    }

    /// "gemini · gemini-3.5-flash", or just whichever half is there.
    public var display: String? {
        let parts = [provider, model].compactMap { $0?.trimmed }.filter { !$0.isEmpty }
        return parts.isEmpty ? nil : parts.joined(separator: " · ")
    }
}

/// `POST /api/conversation/reset {"via": "app"}` — forgets the orchestrator's
/// and the voice model's short-term conversation; the roster, open
/// approvals, promises and notes, and the scrollback itself, are kept (see
/// dev/reference/roles.md "New conversation").
public struct ConversationReset: Codable, Equatable, Sendable {
    public var ok: Bool
    public var resetID: String
    public var at: Date

    enum CodingKeys: String, CodingKey {
        case ok
        case resetID = "reset_id"
        case at
    }

    public init(ok: Bool, resetID: String, at: Date) {
        self.ok = ok
        self.resetID = resetID
        self.at = at
    }
}

/// The reply to `POST /api/utterance`: `{"ok":true,"via":"voice"}`
/// with a voice session (the answer comes as speech), or the text router's
/// tool response (`tool`, `spoken`, `via: "text_router"`) with
/// `--voice=off`.
public struct UtteranceReply: Decodable, Equatable, Sendable {
    public var via: String?
    public var tool: String?
    public var spoken: String?

    public init(via: String? = nil, tool: String? = nil, spoken: String? = nil) {
        self.via = via
        self.tool = tool
        self.spoken = spoken
    }
}

/// The reply to `POST /api/turn`: the orchestrator answered the typed line
/// in text and recorded both sides as `dog`/`typed` conversation items.
public struct TypedTurnReply: Decodable, Equatable, Sendable {
    public var reply: String
    public var turnID: String
    public var acted: Bool

    enum CodingKeys: String, CodingKey {
        case reply, acted
        case turnID = "turn_id"
    }

    public init(reply: String, turnID: String, acted: Bool) {
        self.reply = reply
        self.turnID = turnID
        self.acted = acted
    }
}

/// The two refusals a typed turn must explain without daemon jargon.
public enum TypedTurnFailure: LocalizedError, Equatable, Sendable {
    /// 503: the orchestrator is off or not configured.
    case unavailable(reason: String)
    /// 409: a spoken turn claimed the words first.
    case alreadyAnswered

    public var errorDescription: String? {
        switch self {
        case let .unavailable(reason):
            let detail = reason.trimmingCharacters(in: .whitespacesAndNewlines)
            if detail.lowercased().contains("orchestrator is off") {
                return "The orchestrator is off. Turn it on, then try again."
            }
            guard !detail.isEmpty else {
                return "The orchestrator is unavailable. Turn it on, then try again."
            }
            let sentence = detail.prefix(1).uppercased() + detail.dropFirst()
            return "Typed messages need the orchestrator. \(sentence)"
        case .alreadyAnswered:
            return "The voice answered that first. Try again."
        }
    }
}

/// `GET /api/state`, trimmed to what the app shows.
public struct DaemonState: Codable, Equatable, Sendable {
    public struct VoiceInfo: Codable, Equatable, Sendable {
        /// The `/ws` holder (`voice.client`): who has the voice. Absent
        /// while no client is attached.
        public struct Client: Codable, Equatable, Sendable {
            public var name: String
            /// `ios`, `macos`, or whatever the client reported.
            public var platform: String
            public var since: Date?

            public init(name: String, platform: String, since: Date? = nil) {
                self.name = name
                self.platform = platform
                self.since = since
            }
        }

        /// `gemini` or `off`.
        public var mode: String
        /// "No voice for now" was chosen, so setup can add one (`no_voice`).
        public var noVoice = false
        public var name: String?
        public var status: String
        public var reason: String?
        public var muted: Bool
        public var stalled: Bool
        /// The model's speech is reaching the user. False on a daemon that
        /// does not report it.
        public var speaking: Bool
        public var clientConnected: Bool
        public var client: Client?

        enum CodingKeys: String, CodingKey {
            case mode, name, status, reason, muted, stalled, speaking, client
            case clientConnected = "client_connected"
            case noVoice = "no_voice"
        }

        public var isOff: Bool { mode == "off" }

        public init(mode: String, name: String? = nil, status: String, reason: String? = nil, muted: Bool = false, stalled: Bool = false, speaking: Bool = false, clientConnected: Bool = false, client: Client? = nil) {
            self.mode = mode
            self.name = name
            self.status = status
            self.reason = reason
            self.muted = muted
            self.stalled = stalled
            self.speaking = speaking
            self.clientConnected = clientConnected
            self.client = client
        }

        public init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: CodingKeys.self)
            mode = try c.decode(String.self, forKey: .mode)
            noVoice = try c.decodeIfPresent(Bool.self, forKey: .noVoice) ?? false
            name = try c.decodeIfPresent(String.self, forKey: .name)
            status = try c.decode(String.self, forKey: .status)
            reason = try c.decodeIfPresent(String.self, forKey: .reason)
            muted = try c.decode(Bool.self, forKey: .muted)
            stalled = try c.decode(Bool.self, forKey: .stalled)
            speaking = try c.decodeIfPresent(Bool.self, forKey: .speaking) ?? false
            clientConnected = try c.decode(Bool.self, forKey: .clientConnected)
            client = try c.decodeIfPresent(Client.self, forKey: .client)
        }
    }

    public var agents: [Agent]
    /// The question the voice is on.
    public var pendingAction: PendingAction?
    /// Every open question, oldest first: one per blocked agent whose
    /// prompt was read, `pendingAction` among them.
    public var questions: [PendingAction]?
    public var voice: VoiceInfo
    public var herdr: String?
    public var herdrBackend: String?
    public var herdrBackends: [String]?
    public var herdrBackendOverride: String?
    public var version: String?
    /// The orchestrator's current model, when the daemon reports one.
    public var brain: BrainInfo?
    /// The live voice session's provider and model, when the daemon can
    /// switch provider (`GET /api/voice/providers`).
    public var voiceProvider: String?
    public var voiceModel: String?
    /// When the current conversation started — the last reset, or the
    /// daemon's own start if there has not been one.
    public var conversationStartedAt: Date?
    /// The daemon's update notice; nil with `update.check` off.
    public var update: UpdateInfo?
    /// How many agents are in each group (feature `attention`).
    public var attentionCounts: AttentionCounts?
    /// The muted spaces (feature `space-mute`).
    public var spaceMutes: [SpaceMute]?
    /// The agents that can be opened again (feature `agent-reopen`).
    public var endedAgents: [EndedAgent]?
    /// One head per factory project; nil from a daemon with no projects
    /// (or without the factory), `[]` when the key is an empty list.
    public var factory: [FactoryProjectHead]?
    /// The projects that are not archived; nil from a daemon without the feature `projects`.
    public var projects: [ProjectHead]?

    enum CodingKeys: String, CodingKey {
        case agents, voice, herdr, version, brain, update, questions, factory, projects
        case herdrBackend = "herdr_backend"
        case herdrBackends = "herdr_backends"
        case herdrBackendOverride = "herdr_backend_override"
        case attentionCounts = "attention_counts"
        case spaceMutes = "space_mutes"
        case endedAgents = "ended_agents"
        case pendingAction = "pending_action"
        case voiceProvider = "voice_provider"
        case voiceModel = "voice_model"
        case conversationStartedAt = "conversation_started_at"
    }

    private enum TickKeys: String, CodingKey {
        case tickQuestions = "tick_questions"
    }

    public init(agents: [Agent], pendingAction: PendingAction? = nil, questions: [PendingAction]? = nil, voice: VoiceInfo, herdr: String? = nil, herdrBackend: String? = nil, herdrBackends: [String]? = nil, herdrBackendOverride: String? = nil, version: String? = nil, brain: BrainInfo? = nil, voiceProvider: String? = nil, voiceModel: String? = nil, conversationStartedAt: Date? = nil, update: UpdateInfo? = nil, attentionCounts: AttentionCounts? = nil, spaceMutes: [SpaceMute]? = nil, endedAgents: [EndedAgent]? = nil, factory: [FactoryProjectHead]? = nil, projects: [ProjectHead]? = nil) {
        self.projects = projects
        self.endedAgents = endedAgents
        self.factory = factory
        self.update = update
        self.attentionCounts = attentionCounts
        self.spaceMutes = spaceMutes
        self.agents = agents
        self.pendingAction = pendingAction
        self.questions = questions
        self.voice = voice
        self.herdr = herdr
        self.herdrBackend = herdrBackend
        self.herdrBackends = herdrBackends
        self.herdrBackendOverride = herdrBackendOverride
        self.version = version
        self.brain = brain
        self.voiceProvider = voiceProvider
        self.voiceModel = voiceModel
        self.conversationStartedAt = conversationStartedAt
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        agents = try c.decode([Agent].self, forKey: .agents)
        pendingAction = try c.decodeIfPresent(PendingAction.self, forKey: .pendingAction)
        questions = try c.decodeIfPresent([PendingAction].self, forKey: .questions)
        // The daemon lists the questions that take several answers apart: an
        // app that does not know them must not offer one choice.
        let apart = try decoder.container(keyedBy: TickKeys.self)
        if let ticks = try? apart.decodeIfPresent([PendingAction].self, forKey: .tickQuestions) {
            questions = (questions ?? []) + ticks
        }
        voice = try c.decode(VoiceInfo.self, forKey: .voice)
        herdr = try c.decodeIfPresent(String.self, forKey: .herdr)
        herdrBackend = try c.decodeIfPresent(String.self, forKey: .herdrBackend)
        herdrBackends = try c.decodeIfPresent([String].self, forKey: .herdrBackends)
        herdrBackendOverride = try c.decodeIfPresent(String.self, forKey: .herdrBackendOverride)
        version = try c.decodeIfPresent(String.self, forKey: .version)
        brain = try c.decodeIfPresent(BrainInfo.self, forKey: .brain)
        voiceProvider = try c.decodeIfPresent(String.self, forKey: .voiceProvider)
        voiceModel = try c.decodeIfPresent(String.self, forKey: .voiceModel)
        conversationStartedAt = try c.decodeIfPresent(Date.self, forKey: .conversationStartedAt)
        update = try c.decodeIfPresent(UpdateInfo.self, forKey: .update)
        attentionCounts = try c.decodeIfPresent(AttentionCounts.self, forKey: .attentionCounts)
        spaceMutes = try c.decodeIfPresent([SpaceMute].self, forKey: .spaceMutes)
        endedAgents = try? c.decodeIfPresent([EndedAgent].self, forKey: .endedAgents)
        if var heads = try? c.nestedUnkeyedContainer(forKey: .factory) {
            factory = []
            while !heads.isAtEnd {
                // Advance past this entry before trying to decode it.
                let entry = try heads.superDecoder()
                if let head = try? FactoryProjectHead(from: entry) { factory?.append(head) }
            }
        }
        projects = c.read(.projects, as: [ReadableEntry<ProjectHead>].self)?.compactMap(\.value)
    }

    /// The open question of a pane: from `questions`, else the pending
    /// action when it is that pane's.
    public func question(for paneID: String) -> PendingAction? {
        if let q = questions?.first(where: { $0.paneID == paneID }) { return q }
        guard let p = pendingAction, p.paneID == paneID else { return nil }
        return p
    }

    /// The question waiting on a given pane, if the pending action (the
    /// question the voice is on) is that pane's.
    public func pendingQuestion(for paneID: String) -> String? {
        guard let p = pendingAction, p.paneID == paneID else { return nil }
        return p.question ?? p.spokenSummary
    }
}

/// The herdr backend switch row in iOS Settings and the Mac menu bar,
/// derived from `/api/state`.
public struct HerdrBackendSwitch: Equatable, Sendable {
    public static let confirmMessage = "Switching disconnects the voice for a few seconds. Agents and open approval questions from the other herdr leave the list until you switch back."

    public enum Kind: String, CaseIterable, Equatable, Sendable {
        case tui = "herdr"
        case core = "hc"

        public var label: String { self == .tui ? "tui" : "core" }
        public var fullName: String { self == .tui ? "herdr-tui" : "herdr-core" }
    }

    public struct Option: Equatable, Identifiable, Sendable {
        public var id: String { kind.rawValue }
        public let kind: Kind
        public let running: Bool
        public let current: Bool

        public var title: String { running ? kind.label : "\(kind.label) (not running)" }
        public var canSelect: Bool { running && !current }
    }

    public let current: Kind?
    public let options: [Option]
    public let readOnlyReason: String?

    public var currentLabel: String { current?.label ?? "mock" }
    public var isReadOnly: Bool { readOnlyReason != nil }

    public init?(state: DaemonState) {
        let override = state.herdrBackendOverride?.trimmed
        let current = state.herdrBackend.flatMap(Kind.init(rawValue:))
        guard current != nil || (override != nil && override?.isEmpty == false) else { return nil }
        let running = Set(state.herdrBackends ?? [])
        self.current = current
        self.options = Kind.allCases.map { Option(kind: $0, running: running.contains($0.rawValue), current: $0 == current) }
        self.readOnlyReason = (override?.isEmpty == false) ? override : nil
    }
}

/// `/api/state`'s `update` (daemon dev/reference/update.md): whether a newer
/// daemon release exists, whether one is installed but not running yet, and
/// the progress of `POST /api/update`. The Go side omits the false and
/// empty fields.
public struct UpdateInfo: Codable, Equatable, Sendable {
    public var current: String?
    public var latest: String?
    public var available: Bool
    /// The upgrade command for the way the daemon was installed.
    public var how: String?
    /// The program on disk is newer than the one running.
    public var restartPending: Bool
    public var restartTo: String?
    /// The daemon restarts itself into an installed update when idle.
    public var autoRestart: Bool
    /// `POST /api/update` can install it (not a source checkout).
    public var canInstall: Bool
    /// "installing" or "failed" (with `error`) after `POST /api/update`.
    public var state: String?
    public var error: String?

    enum CodingKeys: String, CodingKey {
        case current, latest, available, how, state, error
        case restartPending = "restart_pending"
        case restartTo = "restart_to"
        case autoRestart = "auto_restart"
        case canInstall = "can_install"
    }

    public init(current: String? = nil, latest: String? = nil, available: Bool = false, how: String? = nil, restartPending: Bool = false, restartTo: String? = nil, autoRestart: Bool = false, canInstall: Bool = false, state: String? = nil, error: String? = nil) {
        self.canInstall = canInstall
        self.state = state
        self.error = error
        self.current = current
        self.latest = latest
        self.available = available
        self.how = how
        self.restartPending = restartPending
        self.restartTo = restartTo
        self.autoRestart = autoRestart
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        current = try c.decodeIfPresent(String.self, forKey: .current)
        latest = try c.decodeIfPresent(String.self, forKey: .latest)
        available = try c.decodeIfPresent(Bool.self, forKey: .available) ?? false
        how = try c.decodeIfPresent(String.self, forKey: .how)
        restartPending = try c.decodeIfPresent(Bool.self, forKey: .restartPending) ?? false
        restartTo = try c.decodeIfPresent(String.self, forKey: .restartTo)
        autoRestart = try c.decodeIfPresent(Bool.self, forKey: .autoRestart) ?? false
        canInstall = try c.decodeIfPresent(Bool.self, forKey: .canInstall) ?? false
        state = try c.decodeIfPresent(String.self, forKey: .state)
        error = try c.decodeIfPresent(String.self, forKey: .error)
    }

    /// The one line Settings and the banner show, or nil when there is
    /// nothing to say. `action` is the button that sends `POST /api/update`
    /// (what `sheepdog update` does); a source checkout gets the
    /// command instead.
    public var notice: UpdateNotice? {
        func trimmed(_ s: String?) -> String? {
            guard let t = s?.trimmingCharacters(in: .whitespacesAndNewlines), !t.isEmpty else { return nil }
            return t
        }
        let to = (trimmed(restartTo) ?? trimmed(latest)).map { "sheepdog \($0)" } ?? "A new sheepdog"
        switch state {
        case "installing":
            return UpdateNotice(text: "Installing \(to)… Sheepdog restarts when it is done.", command: nil)
        case "failed":
            return UpdateNotice(text: "The update to \(to) did not finish: \(trimmed(error) ?? "no reason given").", command: nil, action: "Try again")
        default:
            break
        }
        if restartPending {
            return UpdateNotice(text: "\(to) is installed.", command: nil, action: "Restart now")
        }
        guard available, let latest = trimmed(latest) else { return nil }
        if canInstall {
            return UpdateNotice(text: "sheepdog \(latest) is available.", command: nil, action: "Update")
        }
        let after = autoRestart ? "It then restarts itself when idle." : nil
        if let how = trimmed(how) {
            return UpdateNotice(text: "sheepdog \(latest) is available. To update, run this on your computer:", command: how, after: after)
        }
        return UpdateNotice(text: "sheepdog \(latest) is available. Update it on your computer.", command: nil, after: after)
    }
}

/// What Settings shows for an update: a sentence, an optional command in
/// monospace under it, and an optional sentence after the command.
public struct UpdateNotice: Equatable, Sendable {
    public var text: String
    public var command: String?
    public var after: String?
    /// The title of the button that starts the update, or nil for none.
    public var action: String?

    public init(text: String, command: String?, after: String? = nil, action: String? = nil) {
        self.text = text
        self.command = command
        self.after = after
        self.action = action
    }

    /// The whole notice as one sentence run, for VoiceOver.
    public var spoken: String {
        [text, command, after].compactMap { $0 }.joined(separator: " ")
    }
}

/// One line of the daemon's event log, streamed by `GET /events`.
public struct DaemonEvent: Equatable, Sendable {
    public var seq: UInt64
    public var ts: Date?
    public var source: String
    public var type: String
    public var paneID: String?
    /// The raw `payload` object, kept as JSON so the app can pick fields out
    /// without mirroring every event type.
    public var payload: [String: JSONValue]

    public init(seq: UInt64, ts: Date? = nil, source: String, type: String, paneID: String? = nil, payload: [String: JSONValue] = [:]) {
        self.seq = seq
        self.ts = ts
        self.source = source
        self.type = type
        self.paneID = paneID
        self.payload = payload
    }

    public func string(_ key: String) -> String? {
        if case let .string(s)? = payload[key] { return s }
        return nil
    }

    public func bool(_ key: String) -> Bool? {
        if case let .bool(b)? = payload[key] { return b }
        return nil
    }
}

/// A minimal JSON value, so event payloads survive without a type per event.
public enum JSONValue: Codable, Equatable, Sendable {
    case string(String)
    case number(Double)
    case bool(Bool)
    case object([String: JSONValue])
    case array([JSONValue])
    case null

    public init(from decoder: Decoder) throws {
        let c = try decoder.singleValueContainer()
        if c.decodeNil() { self = .null; return }
        if let b = try? c.decode(Bool.self) { self = .bool(b); return }
        if let d = try? c.decode(Double.self) { self = .number(d); return }
        if let s = try? c.decode(String.self) { self = .string(s); return }
        if let a = try? c.decode([JSONValue].self) { self = .array(a); return }
        if let o = try? c.decode([String: JSONValue].self) { self = .object(o); return }
        throw DecodingError.dataCorruptedError(in: c, debugDescription: "unsupported JSON value")
    }

    public func encode(to encoder: Encoder) throws {
        var c = encoder.singleValueContainer()
        switch self {
        case let .string(s): try c.encode(s)
        case let .number(d): try c.encode(d)
        case let .bool(b): try c.encode(b)
        case let .object(o): try c.encode(o)
        case let .array(a): try c.encode(a)
        case .null: try c.encodeNil()
        }
    }

}

extension String {
    var trimmed: String { trimmingCharacters(in: .whitespacesAndNewlines) }
}
