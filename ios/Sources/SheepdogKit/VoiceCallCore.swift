import Foundation

/// Who is called.
public struct VoiceCallee: Equatable, Hashable, Sendable {
    public var paneID: String
    /// The agent's name as the person hears it.
    public var name: String
    /// The agent's program and who makes it.
    public var program: VoiceCallProgram

    public init(paneID: String, name: String, program: VoiceCallProgram = .antigravity) {
        self.paneID = paneID
        self.name = name
        self.program = program
    }
}

/// A program with a voice of its own. The daemon does not name it in a call, so
/// it comes from the agent's kind.
public struct VoiceCallProgram: Equatable, Hashable, Sendable {
    public var name: String
    public var maker: String

    public static let antigravity = VoiceCallProgram(name: "Antigravity", maker: "Google")

    /// Antigravity is the only program with `"voice":"own"`. Its sentences are
    /// in the contract too.
    public static func of(kind: String?) -> VoiceCallProgram { .antigravity }
}

/// The client's side of the one voice call, as a value: what the app shows, and
/// whether the microphone may send (dev/design/0027-voice-transfer.md). Every
/// callback becomes a `VoiceCallEvent`; `apply(_:now:)` returns what to do.
///
/// The rule it exists for: **nobody hears the person by mistake.** `micHeld`
/// keeps the microphone shut
/// - while another agent's question is opened over the call, or that agent's
///   page with its question is in front (a "yes" said aloud reaches nobody);
/// - after a lost connection, until the daemon has said what the call is now
///   (it puts a client that comes back straight into the call);
/// - after Back, until the daemon has let go of the call.
///
/// The person's own mute lives in `SessionCore` and is never touched here, so
/// it is as before when the hold ends.
public struct VoiceCallCore: Equatable, Sendable {
    public enum Stage: Equatable, Sendable {
        case none
        /// Tapped; the daemon has not answered yet (the voice may still connect).
        case asking
        case ringing
        case on
    }

    /// A call that ended by itself: one line that stays until it is read.
    public struct Ended: Equatable, Sendable {
        public var callee: VoiceCallee
        public var reason: VoiceCallEndReason
        public var text: String

        public init(callee: VoiceCallee, reason: VoiceCallEndReason, text: String) {
            self.callee = callee
            self.reason = reason
            self.text = text
        }
    }

    public private(set) var stage: Stage = .none
    public private(set) var callee: VoiceCallee?
    /// The daemon's id of the call; "" until it gave one.
    public private(set) var id = ""
    public private(set) var canInterrupt = false
    /// When the agent answered, on this device's clock.
    public private(set) var startedAt: Date?
    /// The connection was lost, and since when.
    public private(set) var lostAt: Date?
    public private(set) var ended: Ended?
    /// The large call is shown, not the row.
    public private(set) var large = false
    /// The other agent's question that is opened over the call.
    public private(set) var opened: String?
    /// Nobody has spoken since.
    public private(set) var quietSince: Date?
    /// "It listens when it has finished speaking": once in a call.
    public private(set) var showsTurnHint = false

    /// A page of another agent with an open question is in front.
    private var pageAsks = false
    /// The large call hides the page (not beside it, as on iPad).
    private var coversPage = true
    /// The call's state must be read before any sound goes out.
    private var unread = false
    /// Back was tapped: this call is over for the person, not yet for the daemon.
    private var leaving: String?
    /// Cancel was tapped before the daemon gave the call an id.
    private var cancelled: VoiceCallee?
    /// A call was asked for and the answer is not here.
    private var posting = false
    /// The last call that ended, so that its end is shown once.
    private var lastID = ""
    private var turnHintUsed = false
    private var agentSpeaks = false
    private var personSpeaks = false

    /// How long the daemon waits for a client that went away.
    public static let waitSeconds: TimeInterval = 30
    /// How long the voice may take to connect before the call is asked for.
    public static let connectSeconds = 20
    /// Nobody speaks for this long: the daemon ends the call.
    public static let idleSeconds: TimeInterval = 600
    /// From here on the screen says that it ends in a minute.
    public static let idleHintSeconds: TimeInterval = 540

    public init() {}

    // MARK: - Derived

    public var isActive: Bool { stage != .none }
    public var isOn: Bool { stage == .on }
    public var isReconnecting: Bool { isActive && lostAt != nil }

    /// The app paused the microphone for another agent's question.
    public var isPaused: Bool {
        stage == .on && (opened != nil || (pageAsks && !(large && coversPage)))
    }

    /// No sound may leave the microphone, whatever the person's mute says.
    public var micHeld: Bool { unread || leaving != nil || isPaused }

    /// The connection was lost, and the daemon has not said since what the call is.
    public var awaitsState: Bool { unread }

    /// This agent is the one in the call (or being reached).
    public func isWith(_ paneID: String) -> Bool { isActive && callee?.paneID == paneID }

    /// "Ends in 1 minute if nobody speaks."
    public func endsSoon(now: Date) -> Bool {
        guard stage == .on, lostAt == nil, !agentSpeaks, !personSpeaks, let quietSince else { return false }
        return now.timeIntervalSince(quietSince) >= Self.idleHintSeconds
    }

    // MARK: - Events

    public mutating func apply(_ event: VoiceCallEvent, now: Date) -> [VoiceCallEffect] {
        switch event {
        case let .asked(callee):
            // One request at a time: the answer to a cancelled one is still to come.
            guard stage == .none, !posting else { return [] }
            clearCall()
            ended = nil
            stage = .asking
            large = true
            self.callee = callee
            return []

        case .requested:
            guard stage == .asking else { return [] }
            posting = true
            return []

        case let .accepted(call):
            posting = false
            if let gone = cancelled, gone.paneID == call.paneID || call.paneID.isEmpty {
                cancelled = nil
                return leave(call.id)
            }
            // `/ws` may have brought it first, or its end.
            guard stage == .asking else { return [] }
            return adopt(call, now: now)

        case .refused:
            posting = false
            cancelled = nil
            guard stage == .asking else { return [] }
            clearCall()
            return []

        case .backTapped:
            guard isActive, let callee else { return [] }
            let id = self.id, wasOn = stage == .on
            clearCall()
            lastID = id
            guard !id.isEmpty else {
                // No id yet. If a request is out, its answer ends the call.
                if posting { cancelled = callee }
                return []
            }
            return leave(id) + (wasOn ? [.sound(.back), .said(.back)] : [])

        case let .endFailed(id):
            // The daemon still has the call: show it again, or the person
            // would talk to the agent and think it is Sheepdog.
            guard leaving == id, !unread else { return [] }
            leaving = nil
            unread = true
            return [.readAgain]

        case let .message(call):
            return receive(call, now: now)

        case .connectionLost:
            guard isActive || leaving != nil else { return [] }
            // While the voice connects for the first time nothing is lost.
            if stage == .asking, !posting { return [] }
            if isActive, lostAt == nil { lostAt = now }
            unread = true
            return []

        case .callsUnknown:
            // The computer came back with a daemon that knows no calls.
            let had = isActive
            unread = false
            leaving = nil
            guard had else { return [] }
            return finish(.restarted, VoiceCallEndReason.restartedText, desk: true)

        case .replaced:
            unread = false
            leaving = nil
            guard isActive else { return [] }
            return finish(.replaced, VoiceCallEndReason.replacedText, desk: false)

        case .voiceEnded:
            // The person ended the voice, or it failed with its own words.
            let id = self.id
            let had = isActive
            unread = false
            leaving = nil
            if posting, let callee, id.isEmpty { cancelled = callee }
            clearCall()
            guard had, !id.isEmpty else { return [] }
            lastID = id
            return [.end(id)]

        case let .large(on):
            guard isActive, on != large else { return [] }
            large = on
            return []

        case let .opened(question):
            guard stage == .on || question == nil else { return [] }
            opened = question
            return []

        case let .pages(asks, covers):
            pageAsks = asks
            coversPage = covers
            return []

        case let .heard(agent, person):
            if agent || person || agentSpeaks || personSpeaks { quietSince = now }
            if agent, !agentSpeaks, stage == .on, !canInterrupt, !turnHintUsed {
                turnHintUsed = true
                showsTurnHint = true
            } else if !agent {
                showsTurnHint = false
            }
            agentSpeaks = agent
            personSpeaks = person
            return []

        case .endRead:
            ended = nil
            return []

        case .tick:
            guard isActive, let lostAt, now.timeIntervalSince(lostAt) >= Self.waitSeconds else { return [] }
            // `unread` stays: the daemon may have noticed the loss later than
            // the app, and then the call is still on when it comes back.
            return finish(.offline, VoiceCallEndReason.offlineText, desk: false)
        }
    }

    // MARK: - The daemon's word

    private mutating func receive(_ call: VoiceCall, now: Date) -> [VoiceCallEffect] {
        switch call.state {
        case .unknown:
            return []

        case .agree:
            if stage == .asking { clearCall() }
            return [.askToAgree(VoiceCallee(paneID: call.paneID, name: call.spoken))]

        case .ringing, .on, .waiting:
            if let leaving, leaving == call.id || call.id.isEmpty {
                // Back was tapped while there was no connection: the end goes
                // first, and no sound before it.
                unread = false
                return [.end(leaving)]
            }
            if let gone = cancelled, gone.paneID == call.paneID {
                cancelled = nil
                unread = false
                return leave(call.id)
            }
            if stage != .none, !id.isEmpty, id != call.id { clearCall() }
            return adopt(call, now: now)

        case .desk:
            let wasUnread = unread
            unread = false
            leaving = nil
            if call.id.isEmpty {
                // Nothing to tell. After a loss it means that the daemon is a
                // new one, which knows of no call.
                if stage == .ringing || stage == .on {
                    return wasUnread ? finish(.restarted, VoiceCallEndReason.restartedText, desk: true) : finish(.back, nil, desk: true)
                }
                if wasUnread, let ended, ended.reason == .offline {
                    self.ended = Ended(callee: ended.callee, reason: .restarted, text: VoiceCallEndReason.restartedText)
                }
                return []
            }
            if stage == .ringing || stage == .on {
                guard id.isEmpty || id == call.id else { return [] }
                return finish(call.reason ?? .unknown, call.text, desk: true)
            }
            // Ended while this device did not show it: before the app was
            // opened, or after it had given up on the connection.
            if stage == .none, let text = call.text, call.id != lastID || ended?.reason == .offline {
                ended = Ended(callee: VoiceCallee(paneID: call.paneID, name: call.spoken), reason: call.reason ?? .unknown, text: text)
                lastID = call.id
            }
            return []
        }
    }

    /// The daemon's ringing or running call becomes the one shown.
    private mutating func adopt(_ call: VoiceCall, now: Date) -> [VoiceCallEffect] {
        let before = stage
        let same = before != .none && id == call.id
        posting = false
        ended = nil
        unread = false
        leaving = nil
        lostAt = nil
        id = call.id
        canInterrupt = call.canInterrupt
        if callee?.paneID != call.paneID || callee?.name != call.spoken {
            callee = VoiceCallee(paneID: call.paneID, name: call.spoken.isEmpty ? (callee?.name ?? "") : call.spoken)
        }
        // A call that comes to this device by itself is never only a row.
        if before == .none { large = true }
        guard call.state != .ringing else {
            stage = .ringing
            return []
        }
        stage = .on
        if same, before == .on { return [] }
        // The daemon's clock may differ from this device's.
        startedAt = before == .none ? min(call.since ?? now, now) : now
        quietSince = now
        return [.sound(.putThrough), .said(.on)]
    }

    private mutating func leave(_ id: String) -> [VoiceCallEffect] {
        leaving = id
        return [.end(id)]
    }

    private mutating func finish(_ reason: VoiceCallEndReason, _ text: String?, desk: Bool) -> [VoiceCallEffect] {
        let callee = self.callee
        let wasOn = stage == .on
        let id = self.id
        clearCall()
        lastID = id
        if reason != .back, let text, let callee { ended = Ended(callee: callee, reason: reason, text: text) }
        var effects: [VoiceCallEffect] = []
        if wasOn, desk { effects.append(.sound(.back)) }
        if let ended {
            effects.append(.said(.ended(ended.text, desk: desk)))
        } else if wasOn {
            effects.append(.said(.back))
        }
        return effects + [.over]
    }

    /// Nothing of a call stays; `unread` and `leaving` are the daemon's side.
    private mutating func clearCall() {
        stage = .none
        callee = nil
        id = ""
        canInterrupt = false
        startedAt = nil
        lostAt = nil
        large = false
        opened = nil
        quietSince = nil
        showsTurnHint = false
        turnHintUsed = false
        agentSpeaks = false
        personSpeaks = false
    }
}

public enum VoiceCallEvent: Equatable, Sendable {
    /// Talk to it, and every question before it is answered.
    case asked(VoiceCallee)
    /// The request left the app.
    case requested
    case accepted(VoiceCall)
    /// The daemon refused, or did not answer.
    case refused
    /// Back to Sheepdog, or Cancel.
    case backTapped
    /// The end did not reach the daemon.
    case endFailed(String)
    /// `call` on `/ws`.
    case message(VoiceCall)
    case connectionLost
    /// The daemon's handshake has no `voice-call`.
    case callsUnknown
    /// Another client took the voice.
    case replaced
    /// The voice session is over on this device.
    case voiceEnded
    case large(Bool)
    /// Another agent's question is opened over the call; nil: closed.
    case opened(String?)
    /// Whether another agent's page with an open question is in front, and
    /// whether the large call would hide it.
    case pages(ask: Bool, coveredByLarge: Bool)
    /// Who speaks now: the agent (this device's own playback) and the person.
    case heard(agent: Bool, person: Bool)
    /// The line about the end was read.
    case endRead
    case tick
}

public enum VoiceCallEffect: Equatable, Sendable {
    public enum Sound: Equatable, Sendable { case putThrough, back }

    public enum Said: Equatable, Sendable {
        case on
        case back
        /// `desk`: Sheepdog listens again.
        case ended(String, desk: Bool)
    }

    /// `POST /api/call/end`; report `endFailed` when it does not arrive.
    case end(String)
    /// Ask the daemon for the call's state again (a new `/ws`).
    case readAgain
    case askToAgree(VoiceCallee)
    case sound(Sound)
    /// VoiceOver, once at the start and once at the end.
    case said(Said)
    /// The call is over by itself: leave the page as after Back.
    case over
}
