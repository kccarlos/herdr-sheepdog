import Foundation

/// What the voice session's Live Activity shows on the lock screen: the
/// voice's phase, the current computer (only with several), up to three
/// agents waiting for an answer with their questions, and how many agents
/// are working and done. It is the activity's `ContentState` itself
/// (`Sources/SheepdogActivity`), so the widget decodes exactly this and
/// draws it with the words below. Pure: the mapping from the session and
/// the agents is tested here.
///
/// The encoded form is the wire format of a Live Activity update, local
/// or pushed, and ActivityKit drops any update over 4 KB: questions are
/// cut to `questionLimit` and names to `nameLimit`.
public struct LiveActivityContent: Codable, Hashable, Sendable {
    /// What the voice is doing. Raw values cross the process boundary.
    public enum Phase: String, Codable, CaseIterable, Sendable {
        case connecting
        case reconnecting
        case listening
        case speaking
        case thinking
        /// The microphone is off; the voice can still talk.
        case muted
        /// Keep listening with the screen locked is off and the app went to
        /// the background, so the audio stopped.
        case locked
        /// iOS paused the audio (a call, Siri).
        case paused
        case noMicrophone = "no_microphone"
        /// The daemon has no voice session.
        case voiceOff = "voice_off"
        /// The app has been away (suspended or closed) and the daemon
        /// pushed this update: the voice is not listening.
        case away
    }

    /// One agent waiting for an answer. Tapping it opens the agent's
    /// window (`url`).
    public struct Row: Codable, Hashable, Sendable, Identifiable {
        /// The agent's herdr pane id.
        public var pane: String
        /// The agent's name.
        public var agent: String
        /// Its question, in one line.
        public var question: String
        /// The computer it runs on, only when that is not the current one.
        public var computer: String?
        /// That computer's id, for the link.
        public var computerID: String?

        public init(pane: String, agent: String, question: String, computer: String? = nil, computerID: String? = nil) {
            self.pane = pane
            self.agent = agent
            self.question = question
            self.computer = computer
            self.computerID = computerID
        }

        public var id: String { (computerID ?? "") + "/" + pane }

        /// `sheepdog://window/<pane>`: the agent's window.
        public var url: URL { AppRoute.window(pane, computer: computerID).url }

        /// "auth-fix asks: Run npm test in webapp?" (", on Home Mac").
        public var accessibilityLabel: String {
            var label = "\(agent) asks: \(question)"
            if let computer { label += ", on \(computer)" }
            return label
        }

        enum CodingKeys: String, CodingKey {
            case pane, agent, question, computer
            case computerID = "computer_id"
        }
    }

    public var phase: Phase
    /// The microphone is muted (labels the Mute button; speaking and
    /// thinking outrank `muted` as the phase).
    public var muted: Bool
    /// Hold-to-talk is on: the lock screen's mic button is tap-to-talk
    /// (tap to open the gate, tap again to send), not Mute.
    public var holdToTalk: Bool
    /// Hold-to-talk with the gate open: the user is talking.
    public var talking: Bool
    /// The current computer's name, only when several are paired.
    public var computer: String?
    /// Up to `maxRows` waiting agents, the oldest question first over all
    /// computers.
    public var rows: [Row]
    /// Every agent waiting for an answer (at least `rows.count`).
    public var waiting: Int
    public var working: Int
    public var done: Int
    /// The rows of a pushed update, sealed with this phone's push content
    /// key (`opened(key:)`), so the relay and Apple see only the phase and
    /// the counts.
    public var sealed: Sealed?
    /// No voice session stands behind the banner: it only shows who waits.
    /// False from a daemon that does not say.
    public var waitingOnly = false

    /// The voice call that is on: the agent is heard, not Sheepdog, so it has
    /// the banner. Local only; no daemon pushes it.
    public var call: Call?

    /// A voice call to an agent, as the banner shows it. No ring: the banner
    /// cannot follow a voice.
    public struct Call: Codable, Hashable, Sendable {
        public var name: String
        public var program: String
        public var since: Date
        /// Nobody hears the person: muted, paused, or no connection.
        public var micOff: Bool

        public init(name: String, program: String, since: Date, micOff: Bool) {
            self.name = LiveActivityContent.clip(name, to: LiveActivityContent.nameLimit) ?? name
            self.program = program
            self.since = since
            self.micOff = micOff
        }

        public var letter: String { VoiceCallWords.letter(name) }
        /// "Paused. blog can’t hear you": the same for muted, since only the
        /// app opens the microphone again.
        public var pausedLine: String { "Paused. \(VoiceCallWords.subject(name)) can’t hear you" }
        public static let pausedHint = "Open Sheepdog to go on"
        public var islandTitle: String { "On a call with \(name)" }
        public var accessibilityLabel: String {
            micOff ? "\(pausedLine). \(Self.pausedHint)" : VoiceCallWords.onCall(name: name, program: program)
        }
    }

    /// The same banner while `call` is on.
    public func during(_ call: Call?) -> LiveActivityContent {
        var out = self
        out.call = call
        return out
    }

    /// AES-256-GCM output as the daemon seals notifications: `c` is the
    /// ciphertext with the tag appended, `n` the nonce, standard base64.
    public struct Sealed: Codable, Hashable, Sendable {
        public var c: String
        public var n: String
        public init(c: String, n: String) {
            self.c = c
            self.n = n
        }
    }

    public init(phase: Phase, muted: Bool = false, holdToTalk: Bool = false, talking: Bool = false, computer: String? = nil, rows: [Row] = [], waiting: Int? = nil, working: Int = 0, done: Int = 0, sealed: Sealed? = nil) {
        self.phase = phase
        self.muted = muted
        self.holdToTalk = holdToTalk
        self.talking = holdToTalk && talking
        self.computer = computer
        self.rows = Array(rows.prefix(Self.maxRows))
        self.waiting = max(waiting ?? rows.count, self.rows.count)
        self.working = max(0, working)
        self.done = max(0, done)
        self.sealed = sealed
    }

    /// The content with a pushed update's sealed rows opened under `key`
    /// (the push content key, from its copy in the App Group's container).
    /// Without a key, or with rows that do not open, it stays as it is:
    /// the counts still show.
    public func opened(key: Data?) -> LiveActivityContent {
        guard let sealed, let key,
              let object = try? PushE2E.open(ciphertext: sealed.c, nonce: sealed.n, key: key),
              let data = try? JSONSerialization.data(withJSONObject: object),
              let inner = try? JSONDecoder().decode(SealedRows.self, from: data)
        else { return self }
        var out = self
        out.rows = Array(inner.rows.prefix(Self.maxRows))
        out.waiting = max(out.waiting, out.rows.count)
        out.sealed = nil
        return out
    }

    private struct SealedRows: Decodable {
        var rows: [Row]
    }

    public static let maxRows = 3
    /// A question longer than this is cut, with an ellipsis.
    public static let questionLimit = 90
    public static let nameLimit = 32

    /// How long an update stays fresh before the system dims it as stale.
    /// The app refreshes well inside it (`refreshInterval`) while the
    /// session runs, so only an activity a killed app left goes stale.
    public static let staleAfter: TimeInterval = 15 * 60
    public static let refreshInterval: TimeInterval = 5 * 60
}

// MARK: - Building it

extension LiveActivityContent {
    /// The activity for the session as it is now, or nil when there is no
    /// session to show (not connected): the activity ends.
    ///
    /// - `agents`, `questions`: the current computer's agents and open
    ///   questions (`/api/state`, oldest question first).
    /// - `computer`: the current computer's name, only when several are
    ///   paired; nil with one, so one computer looks as simple as ever.
    /// - `suspendedInBackground`: Keep listening with the screen locked is
    ///   off and the app went to the background, so the audio stopped.
    public static func make(
        state: SessionState,
        muted: Bool,
        holdToTalk: Bool = false,
        talking: Bool = false,
        agents: [Agent] = [],
        questions: [PendingAction] = [],
        computer: String? = nil,
        others: [ComputerSnapshot] = [],
        suspendedInBackground: Bool = false
    ) -> LiveActivityContent? {
        guard let phase = phase(state: state, suspendedInBackground: suspendedInBackground) else { return nil }
        let running = agents.filter { $0.state.isRunning }
        // The oldest question first over all computers, as on every card;
        // another computer's row names it.
        var rows = waitingRows(agents: running, questions: questions)
        var waiting = running.filter { $0.state == .blocked && !$0.isPutOff }.count
        for other in others where other.reachability.isOnline {
            waiting += other.waitingCount
            let name = clip(other.name, to: nameLimit)
            rows += waitingRows(agents: other.running, questions: other.questions).map { waiting in
                var w = waiting
                w.row.computer = name
                w.row.computerID = other.id
                return w
            }
        }
        return LiveActivityContent(
            phase: phase,
            muted: muted,
            holdToTalk: holdToTalk,
            talking: talking,
            computer: computer.flatMap { clip($0, to: nameLimit) },
            rows: QuestionOrder.oldestFirst(rows) { $0.asked }.prefix(maxRows).map { $0.row },
            waiting: waiting,
            working: running.filter { $0.state == .working }.count,
            done: running.filter { $0.state == .done }.count
        )
    }

    /// The banner without a voice session, as the daemon pushes it: who
    /// waits on the current computer; nobody when only muted spaces do.
    public static func waitingBanner(agents: [Agent], questions: [PendingAction], computer: String? = nil) -> LiveActivityContent {
        var content = make(state: .listening, muted: false, agents: agents, questions: questions, computer: computer)!
        content.phase = .away
        content.waitingOnly = true
        if !agents.contains(where: { $0.state == .blocked && !$0.isMuted && !$0.isPutOff }) { content.waiting = 0 }
        return content
    }

    public var isWaitingBanner: Bool { waitingOnly && waiting > 0 }

    /// Which of the banners `found` the app keeps (its index) without a
    /// voice session: the newest of those that show who waits. The rest
    /// were left by a voice session that is gone.
    public static func bannerToKeep(_ found: [(content: LiveActivityContent, stale: Date?)]) -> Int? {
        found.indices.filter { found[$0].content.isWaitingBanner }
            .max { (found[$0].stale ?? .distantPast) < (found[$1].stale ?? .distantPast) }
    }

    public static func phase(state: SessionState, suspendedInBackground: Bool) -> Phase? {
        switch state {
        case .disconnected: return nil
        // Paused in the background, the link closes `/ws` on purpose
        // (Keep listening off): that is "paused", not "reconnecting".
        case _ where suspendedInBackground: return .locked
        case .connecting: return .connecting
        case .reconnecting: return .reconnecting
        case .voiceOff: return .voiceOff
        case .audioPaused: return .paused
        case .noMicrophone: return .noMicrophone
        case .speaking: return .speaking
        case .thinking, .stalled: return .thinking
        case .muted: return .muted
        case .listening, .silent, .idle: return .listening
        }
    }

    /// The blocked agents as rows: those with an open question in the
    /// questions' order (oldest first), then the rest by how long they
    /// have been blocked. What the user put off is not there.
    static func waitingRows(agents: [Agent], questions: [PendingAction]) -> [(asked: Date?, row: Row)] {
        let blocked = agents.filter { $0.state == .blocked && !$0.isPutOff }
        var order: [String: Int] = [:]
        for (i, q) in questions.enumerated() where order[q.paneID] == nil { order[q.paneID] = i }
        let sorted = blocked.sorted { a, b in
            switch (order[a.paneID], order[b.paneID]) {
            case let (x?, y?): return x < y
            case (_?, nil): return true
            case (nil, _?): return false
            case (nil, nil):
                let x = a.stateSince ?? .distantFuture, y = b.stateSince ?? .distantFuture
                return x != y ? x < y : a.alias < b.alias
            }
        }
        return sorted.prefix(maxRows).map { agent in
            let open = questions.first { $0.paneID == agent.paneID }
            let candidates = [open?.question, open?.spokenSummary, open?.summary, open?.command,
                              agent.lastBlock?.answered == true ? nil : agent.lastBlock?.question]
            let question = candidates.compactMap { $0.flatMap { clip($0, to: questionLimit) } }.first ?? "Needs you"
            return (asked: open?.createdAt, row: Row(pane: agent.paneID, agent: clip(agent.alias, to: nameLimit) ?? agent.paneID, question: question))
        }
    }

    /// One line, whitespace folded, cut to `limit` characters with an
    /// ellipsis; nil when nothing is left.
    static func clip(_ text: String, to limit: Int) -> String? {
        let line = text.split(whereSeparator: \.isWhitespace).joined(separator: " ")
        guard !line.isEmpty else { return nil }
        guard line.count > limit else { return line }
        let cut = line.prefix(limit - 1).trimmingCharacters(in: .whitespaces)
        return cut + "…"
    }
}

// MARK: - Words

extension LiveActivityContent {
    /// The headline: "Listening", "Muted", "Reconnecting…".
    public var title: String {
        if let line = holdToTalkLine { return line }
        switch phase {
        case .connecting: return "Connecting…"
        case .reconnecting: return "Reconnecting…"
        case .listening: return "Listening"
        case .speaking: return "Speaking"
        case .thinking: return "Thinking"
        case .muted: return "Muted"
        case .locked: return "Paused while locked"
        case .paused: return "Paused by iOS"
        case .noMicrophone: return "No microphone"
        case .voiceOff: return "Voice is off"
        case .away: return isWaitingBanner ? "Waiting for you" : "Not listening"
        }
    }

    /// Hold-to-talk's own headline: the lock screen cannot hold a button,
    /// so it says what a tap does. nil outside that mode and while the
    /// voice is not ready to listen.
    var holdToTalkLine: String? {
        guard holdToTalk else { return nil }
        switch phase {
        case .listening, .muted: return talking ? "Talking — tap to send" : "Tap to talk"
        case .speaking, .thinking: return talking ? "Talking — tap to send" : nil
        default: return nil
        }
    }

    /// "2 working · 1 done", or nil when neither is.
    public var countsText: String? {
        var parts: [String] = []
        if working > 0 { parts.append("\(working) working") }
        if done > 0 { parts.append("\(done) done") }
        return parts.isEmpty ? nil : parts.joined(separator: " · ")
    }

    /// The line under the headline: the computer (several only) and the
    /// counts, "Work Mac · 2 working · 1 done"; the voice's name when
    /// there is nothing else to say.
    public func subtitle(voiceName: String) -> String {
        let parts = [computer, countsText].compactMap { $0 }
        return parts.isEmpty ? voiceName : parts.joined(separator: " · ")
    }

    /// The rows that fit `slots` lines, and how many waiting agents are
    /// left over for the "N more waiting" line. When not every waiting
    /// agent fits, the last slot says how many more there are.
    public func visibleRows(slots: Int) -> (rows: [Row], more: Int) {
        let slots = max(1, slots)
        if waiting <= slots, rows.count >= waiting {
            return (Array(rows.prefix(slots)), 0)
        }
        let shown = Array(rows.prefix(slots - 1))
        return (shown, waiting - shown.count)
    }

    /// "3 more waiting", or "3 agents waiting" when no row is shown.
    public static func moreText(_ more: Int, afterRows: Bool) -> String {
        if afterRows { return "\(more) more waiting" }
        return more == 1 ? "1 agent waiting" : "\(more) agents waiting"
    }

    /// "1 agent waiting for an answer" / "3 agents waiting for an answer".
    public static func waitingText(_ count: Int) -> String? {
        switch count {
        case ..<1: return nil
        case 1: return "1 agent waiting for an answer"
        default: return "\(count) agents waiting for an answer"
        }
    }

    /// The headline's VoiceOver sentence: the phase, the computer, the
    /// mute state and the counts. Each row reads on its own.
    public func accessibilityLabel(voiceName: String) -> String {
        var sentence: String
        switch phase {
        case .connecting: sentence = "\(voiceName) is connecting"
        case .reconnecting: sentence = "\(voiceName) is reconnecting"
        case .listening: sentence = "\(voiceName) is listening"
        case .speaking: sentence = "\(voiceName) is speaking"
        case .thinking: sentence = "\(voiceName) is thinking"
        case .muted: sentence = "Microphone muted. \(voiceName) can still talk"
        case .locked: sentence = "Paused while the phone is locked. Open Sheepdog to talk again"
        case .paused: sentence = "iOS paused the audio. Open Sheepdog to resume"
        case .noMicrophone: sentence = "No microphone. \(voiceName) cannot hear you"
        case .voiceOff: sentence = "The computer has no voice session"
        case .away: sentence = isWaitingBanner ? voiceName : "\(voiceName) is not listening. Open Sheepdog to talk"
        }
        if holdToTalkLine != nil, phase == .listening || phase == .muted || talking {
            sentence = talking ? "Talking. Tap to send" : "Tap to talk to \(voiceName)"
        }
        if let computer { sentence += ", on \(computer)" }
        if muted, phase == .speaking || phase == .thinking { sentence += ". Microphone muted" }
        if let waitingText = Self.waitingText(waiting) { sentence += ". \(waitingText)" }
        if working > 0 || done > 0 { sentence += ". \(working) working, \(done) done" }
        return sentence
    }

    /// The short label for the compact and minimal Dynamic Island.
    public var compactAccessibilityLabel: String {
        var label = phase == .muted || !muted ? title : "\(title), muted"
        if waiting > 0 { label += ", \(waiting) waiting" }
        return label
    }

    public func islandCenterTitle(isStale: Bool) -> String {
        isStale ? staleHeadline : title
    }

    public func compactAccessibilityLabel(isStale: Bool) -> String {
        isStale ? staleLabel : compactAccessibilityLabel
    }

    public func islandWaitingCount(isStale: Bool) -> Int {
        isStale ? 0 : waiting
    }

    /// `staleTitle` for this banner: without a voice session none ended.
    public var staleHeadline: String { isWaitingBanner ? "May be out of date" : Self.staleTitle }
    public var staleLabel: String {
        isWaitingBanner ? "Who is waiting may have changed. Open Sheepdog to check." : Self.staleAccessibilityLabel
    }

    public static let staleTitle = "May have ended"
    public static func staleSubtitle(voiceName: String) -> String { "Open \(voiceName) to check" }
    public static let staleAccessibilityLabel = "The voice session may have ended. Open Sheepdog to check."
}

// MARK: - Decoding

extension LiveActivityContent {
    enum CodingKeys: String, CodingKey {
        case phase, muted, holdToTalk = "hold", talking, computer, rows, waiting, working, done, sealed, waitingOnly = "waiting_only", call
    }

    /// Lenient where it costs nothing: ActivityKit drops a whole update
    /// that fails to decode, so an unknown phase reads as listening and a
    /// missing list or count as empty.
    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        let raw = try c.decodeIfPresent(String.self, forKey: .phase) ?? ""
        self.init(
            phase: Phase(rawValue: raw) ?? .listening,
            muted: try c.decodeIfPresent(Bool.self, forKey: .muted) ?? false,
            holdToTalk: try c.decodeIfPresent(Bool.self, forKey: .holdToTalk) ?? false,
            talking: try c.decodeIfPresent(Bool.self, forKey: .talking) ?? false,
            computer: try c.decodeIfPresent(String.self, forKey: .computer),
            rows: try c.decodeIfPresent([Row].self, forKey: .rows) ?? [],
            waiting: try c.decodeIfPresent(Int.self, forKey: .waiting),
            working: try c.decodeIfPresent(Int.self, forKey: .working) ?? 0,
            done: try c.decodeIfPresent(Int.self, forKey: .done) ?? 0,
            sealed: try? c.decodeIfPresent(Sealed.self, forKey: .sealed)
        )
        waitingOnly = try c.decodeIfPresent(Bool.self, forKey: .waitingOnly) ?? false
        call = (try? c.decodeIfPresent(Call.self, forKey: .call)) ?? nil
    }
}
