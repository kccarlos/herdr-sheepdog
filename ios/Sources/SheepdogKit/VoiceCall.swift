import Foundation

// Voice calls: the person's voice is put through to an agent that has a voice
// of its own (dev/reference/ws-contract.md "Voice calls", feature `voice-call`).
// The shapes are internal/voicecall/types.go's; VoiceCallTests decodes the
// samples in internal/voicecall/testdata/voicecall. Everything here is lenient: a state,
// a reason or a field of a newer daemon never makes a message unreadable.

/// The one call, as the daemon sends it: on `/ws` (`call`) and in the answer
/// to `POST /api/agents/{pane_id}/call`.
public struct VoiceCall: Codable, Equatable, Sendable {
    /// What the app lists in its `client-ready` and looks for in the daemon's.
    public static let feature = "voice-call"

    public enum State: String, Codable, Equatable, Sendable {
        /// Sheepdog has the voice. With an id, that call has ended.
        case desk
        case ringing
        case on
        /// On, and its client is away.
        case waiting
        /// No call: asked for by voice before the person agreed.
        case agree
        /// A newer daemon's state.
        case unknown

        public init(from decoder: Decoder) throws {
            let raw = try? decoder.singleValueContainer().decode(String.self)
            self = raw.flatMap(State.init(rawValue:)) ?? .unknown
        }
    }

    public var id: String
    public var paneID: String
    /// The agent's name as the person hears it.
    public var spoken: String
    public var state: State
    public var since: Date?
    /// The agent listens while it speaks.
    public var canInterrupt: Bool
    /// Why it ended; a newer daemon's reason reads as `.unknown`.
    public var reason: VoiceCallEndReason?
    /// The sentence of an end, shown as it is. Nil: nothing to show.
    public var text: String?

    enum CodingKeys: String, CodingKey {
        case id, spoken, state, since, reason, text
        case paneID = "pane_id"
        case canInterrupt = "can_interrupt"
    }

    public init(id: String = "", paneID: String = "", spoken: String = "", state: State, since: Date? = nil,
                canInterrupt: Bool = false, reason: VoiceCallEndReason? = nil, text: String? = nil) {
        self.id = id
        self.paneID = paneID
        self.spoken = spoken
        self.state = state
        self.since = since
        self.canInterrupt = canInterrupt
        self.reason = reason
        self.text = text
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = (try? c.decodeIfPresent(String.self, forKey: .id)) ?? ""
        paneID = (try? c.decodeIfPresent(String.self, forKey: .paneID)) ?? ""
        spoken = (try? c.decodeIfPresent(String.self, forKey: .spoken)) ?? ""
        state = (try? c.decodeIfPresent(State.self, forKey: .state)) ?? .unknown
        since = (try? c.decodeIfPresent(Date.self, forKey: .since)) ?? nil
        canInterrupt = (try? c.decodeIfPresent(Bool.self, forKey: .canInterrupt)) ?? false
        reason = (try? c.decodeIfPresent(VoiceCallEndReason.self, forKey: .reason)) ?? nil
        let said = (try? c.decodeIfPresent(String.self, forKey: .text)) ?? nil
        text = said?.trimmed.isEmpty == false ? said : nil
    }
}

/// Why a call ended. It chooses only the button under the daemon's sentence.
public enum VoiceCallEndReason: String, Codable, CaseIterable, Equatable, Sendable {
    /// Back to Sheepdog, or Cancel.
    case back
    case hungUp = "hung_up"
    case agentEnded = "agent_ended"
    case noAnswer = "no_answer"
    case changed
    case offline
    case replaced
    case idle
    case switchedOff = "switched_off"
    case restarted
    case failed
    case unknown

    public init(from decoder: Decoder) throws {
        let raw = try? decoder.singleValueContainer().decode(String.self)
        self = raw.flatMap(VoiceCallEndReason.init(rawValue:)) ?? .unknown
    }

    public enum Button: Equatable, Sendable { case tryAgain, useHere }

    public var button: Button? {
        switch self {
        case .noAnswer, .failed: return .tryAgain
        case .replaced: return .useHere
        case .back, .hungUp, .agentEnded, .changed, .offline, .idle, .switchedOff, .restarted, .unknown: return nil
        }
    }

    /// The sentences the app must say itself: nobody is there to send them.
    public static let restartedText = "The call ended because Sheepdog restarted."
    public static let offlineText = "The call ended while you were offline."
    public static let replacedText = "The voice is on another device now."
}

/// `call` of an agent in `/api/state`: whether it can be talked to. An agent
/// of a kind without a voice has none.
public struct VoiceCallOffer: Codable, Equatable, Sendable {
    public var can: Bool
    /// Whose voice it is: `own`, or a newer daemon's.
    public var voice: String?
    public var reason: VoiceCallRefusal.Reason?
    /// Why not, in the daemon's words.
    public var why: String?

    public init(can: Bool, voice: String? = nil, reason: VoiceCallRefusal.Reason? = nil, why: String? = nil) {
        self.can = can
        self.voice = voice
        self.reason = reason
        self.why = why
    }

    enum CodingKeys: String, CodingKey { case can, voice, reason, why }

    public init(from decoder: Decoder) throws {
        let c = try? decoder.container(keyedBy: CodingKeys.self)
        can = (try? c?.decodeIfPresent(Bool.self, forKey: .can)) ?? false
        voice = (try? c?.decodeIfPresent(String.self, forKey: .voice)) ?? nil
        reason = (try? c?.decodeIfPresent(VoiceCallRefusal.Reason.self, forKey: .reason)) ?? nil
        why = (try? c?.decodeIfPresent(String.self, forKey: .why)) ?? nil
    }

    /// What a tap on the crossed-out button says.
    public var refusal: VoiceCallRefusal { VoiceCallRefusal(reason: reason ?? .unknown, text: why ?? "") }
}

/// Why a call did not start: the body of a refused
/// `POST /api/agents/{pane_id}/call`, or an offer that cannot.
public struct VoiceCallRefusal: Error, Equatable, Sendable {
    public enum Reason: String, Codable, CaseIterable, Equatable, Sendable {
        case agreeFirst = "agree_first"
        case noLine = "no_line"
        case otherComputer = "other_computer"
        case inCall = "in_call"
        case questionOpen = "question_open"
        /// This device does not hold the voice.
        case noVoice = "no_voice"
        case notSupported = "not_supported"
        case typing
        case notReady = "not_ready"
        /// A newer daemon's reason: its sentence is shown, with OK.
        case unknown

        public init(from decoder: Decoder) throws {
            let raw = try? decoder.singleValueContainer().decode(String.self)
            self = raw.flatMap(Reason.init(rawValue:)) ?? .unknown
        }
    }

    public var reason: Reason
    /// The daemon's sentence, shown as it is.
    public var text: String

    public init(reason: Reason, text: String) {
        self.reason = reason
        self.text = text
    }

    /// From a refusal's body; nil when it is not one.
    public init?(body: Data) {
        guard let object = (try? JSONSerialization.jsonObject(with: body)) as? [String: Any],
              let reason = object["reason"] as? String else { return nil }
        self.init(reason: Reason(rawValue: reason) ?? .unknown, text: object["error"] as? String ?? "")
    }

    /// An agent of another computer than the voice's. That computer's own
    /// daemon says that it can be called, so the app says this itself, in the
    /// contract's words.
    public static let otherComputer = VoiceCallRefusal(
        reason: .otherComputer, text: "Voice calls work only for agents on the computer you are connected to.")
}

/// `voice_calls` in `/api/settings`: off, or on with who agreed and when.
public struct VoiceCallAgreement: Codable, Equatable, Sendable {
    public var on: Bool
    public var at: Date?
    /// The id of the device that agreed.
    public var device: String?

    public init(on: Bool, at: Date? = nil, device: String? = nil) {
        self.on = on
        self.at = at
        self.device = device
    }

    enum CodingKeys: String, CodingKey { case on, at, device }

    public init(from decoder: Decoder) throws {
        let c = try? decoder.container(keyedBy: CodingKeys.self)
        on = (try? c?.decodeIfPresent(Bool.self, forKey: .on)) ?? false
        at = (try? c?.decodeIfPresent(Date.self, forKey: .at)) ?? nil
        device = (try? c?.decodeIfPresent(String.self, forKey: .device)) ?? nil
    }
}

// MARK: - Routes

extension ActionRunner.Kind {
    /// `POST /api/agents/{pane_id}/call`: the daemon checks for at most 15 s.
    /// Not repeated: a second one would meet the first call.
    public static let call = ActionRunner.Kind(timeout: 20)
}

extension DaemonClient {
    /// `POST /api/agents/{pane_id}/call`: puts the voice through to the agent.
    /// Throws a `VoiceCallRefusal` with the daemon's sentence when it will not.
    public func startCall(paneID: String) async throws -> VoiceCall {
        let request = try request(encodedPath: DaemonClient.agentPath(paneID: paneID, suffix: "call"), method: "POST", body: Data("{}".utf8))
        let (data, response) = try await perform(request)
        if let http = response as? HTTPURLResponse, [403, 409].contains(http.statusCode), let refusal = VoiceCallRefusal(body: data) {
            throw refusal
        }
        return try decodeAgentReply(VoiceCall.self, data: data, response: response, what: "the call")
    }

    /// `POST /api/call/end`. Ending a call twice is fine.
    public func endCall(id: String) async throws {
        struct Reply: Decodable { let ok: Bool? }
        let body = try JSONSerialization.data(withJSONObject: ["id": id])
        let request = try request(path: "/api/call/end", method: "POST", body: body)
        let (data, response) = try await perform(request)
        _ = try decodeAgentReply(Reply.self, data: data, response: response, what: "the end of the call")
    }

    /// `PUT /api/settings {"voice_calls": on}`: on only after the person agreed
    /// on the screen; off ends a call.
    public func setVoiceCalls(_ on: Bool) async throws -> DaemonSettings {
        let body = try JSONSerialization.data(withJSONObject: ["voice_calls": on])
        let request = try request(path: "/api/settings", method: "PUT", body: body)
        let (data, response) = try await perform(request)
        return try decodeAgentReply(DaemonSettings.self, data: data, response: response, what: "the settings reply")
    }
}
