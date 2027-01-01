import Foundation

/// What iOS leaves a voice call of this device's sound.
public enum VoiceCallAudio: Equatable, Sendable {
    case runs
    /// Something else has it now; iOS may give it back by itself.
    case taken
    /// iOS did not give it back, or the audio engine stopped.
    case stopped
    /// The microphone would not start; the agent is still heard.
    case noMicrophone

    /// Only the person can bring it back.
    public var canResume: Bool { self == .stopped || self == .noMicrophone }
}

/// How a call looks now: the ring around the agent's square and the word under
/// its name. Connected and neither speaking nor muted is always listening, also
/// while the agent works in silence: the answer to "can I talk?".
public struct VoiceCallLook: Equatable, Hashable, Sendable {
    public enum Kind: Equatable, Hashable, Sendable {
        case ringing, listening, speaking, muted, paused, reconnecting
    }

    public var kind: Kind
    /// The blue rings: the agent is heard, also while nobody hears the person.
    public var speaks: Bool
    /// Resume, in place of Mute: the sound stopped, and a tap brings it back.
    public var canResume: Bool

    public init(_ kind: Kind, speaks: Bool = false, canResume: Bool = false) {
        self.kind = kind
        self.canResume = canResume
        self.speaks = speaks || kind == .speaking
    }

    /// - agentSpeaks: this device plays the agent's sound.
    /// - audio: without it nothing is heard, whatever the call says.
    public init(_ core: VoiceCallCore, muted: Bool, agentSpeaks: Bool, audio: VoiceCallAudio) {
        if core.isReconnecting {
            self.init(.reconnecting)
        } else if core.stage != .on {
            self.init(.ringing)
        } else if audio != .runs {
            self.init(.paused, speaks: agentSpeaks && audio == .noMicrophone, canResume: audio.canResume)
        } else if core.isPaused {
            self.init(.paused, speaks: agentSpeaks)
        } else if muted {
            self.init(.muted, speaks: agentSpeaks)
        } else {
            self.init(agentSpeaks ? .speaking : .listening)
        }
    }

    /// The agent hears the person, or will when it has finished.
    public var hearsYou: Bool { kind == .listening || kind == .speaking }
}

/// Every sentence of a voice call that is the app's own. The daemon's `text`,
/// `error` and `why` are shown as they come and are not here.
public enum VoiceCallWords {
    /// A name longer than this is "it" in a sentence right under it.
    public static let longName = 18

    /// "blog can’t hear you", "It can’t hear you".
    public static func subject(_ name: String) -> String { name.count > longName || name.isEmpty ? "It" : name }
    /// "Talk to blog", "Ask it".
    public static func object(_ name: String) -> String { name.count > longName || name.isEmpty ? "it" : name }

    /// The agent's square: the first letter of its name.
    public static func letter(_ name: String) -> String {
        name.trimmed.first.map { String($0).uppercased() } ?? "?"
    }

    /// "2:14", "1:02:14".
    public static func time(from start: Date, to now: Date) -> String {
        let s = max(0, Int(now.timeIntervalSince(start)))
        let minutes = s / 60 % 60, seconds = s % 60
        let tail = String(format: "%02d", seconds)
        return s >= 3600 ? "\(s / 3600):" + String(format: "%02d", minutes) + ":" + tail : "\(minutes):" + tail
    }

    // MARK: The state

    /// Under the name in the large call.
    public static func state(_ look: VoiceCallLook, name: String) -> String {
        let cannot = "\(subject(name)) can’t hear you"
        switch look.kind {
        case .ringing: return ""
        case .listening: return "Listening to you"
        case .speaking: return "Speaking"
        case .muted: return "Muted. \(cannot)"
        case .paused: return "Paused. \(cannot)"
        case .reconnecting: return "Reconnecting… \(cannot)"
        }
    }

    /// In the row, before the time.
    public static func rowState(_ look: VoiceCallLook) -> String {
        switch look.kind {
        case .ringing, .reconnecting: return "Reconnecting…"
        case .listening: return "Listening"
        case .speaking: return "Speaking"
        case .muted: return "Muted"
        case .paused: return "Paused"
        }
    }

    public static let turnHint = "It listens when it has finished speaking."
    public static let idleHint = "Ends in 1 minute if nobody speaks."
    public static let reconnectHint = "The call ends after 30 seconds."
    public static let sentenceHint = "Sheepdog finishes its sentence first."
    public static let notConnected = "Sheepdog’s voice did not connect, so the call could not start. Try again in a moment."
    public static let soundHint = "You will hear a short sound when it is on."
    public static let resume = "Resume"
    /// A banner's hint in a call, where the orb is not there.
    public static func bannerHint(_ hint: String) -> String {
        hint.replacingOccurrences(of: "Tap the orb", with: "Tap Resume").replacingOccurrences(of: "tap the orb", with: "tap Resume")
    }
    public static let onHold = "Sheepdog is on hold and hears nothing."
    public static let backToSheepdog = "Back to Sheepdog"
    /// On the called agent's card.
    public static let onACall = "On a call"

    // MARK: Questions

    /// Above the called agent's own question: what works at this moment.
    public static func ownQuestion(_ look: VoiceCallLook, name: String, canInterrupt: Bool) -> String {
        switch look.kind {
        case .listening: return "Say it, or tap"
        case .speaking: return canInterrupt ? "Say it, or tap" : "Tap to answer"
        case .ringing, .muted, .paused, .reconnecting: return "Tap. \(subject(name)) can’t hear you"
        }
    }

    /// The row's second line while the called agent asks.
    /// Never "say it" while it speaks and does not listen.
    public static func rowQuestion(_ look: VoiceCallLook, canInterrupt: Bool) -> String {
        look.kind == .listening || (look.kind == .speaking && canInterrupt) ? "Say it, or tap" : "Tap to answer"
    }

    /// On another agent's question while a call is on.
    public static func otherQuestion(name: String, paused: Bool) -> String {
        paused ? "Tap to answer. \(subject(name)) can’t hear you now." : "Tap to answer. What you say goes to \(object(name))."
    }

    /// After the name in the amber line: "needs you", "and 1 more need you".
    public static func waiting(count: Int) -> String {
        count > 1 ? "and \(count - 1) more need you" : "needs you"
    }

    // MARK: VoiceOver

    public static func onCall(name: String, program: String) -> String { "On a call with \(name), \(program)." }

    // MARK: Refusals

    /// Over the daemon's sentence. Nil: the sentence stands alone.
    public static func title(_ reason: VoiceCallRefusal.Reason, name: String) -> String? {
        switch reason {
        case .noLine: return "\(subject(name)) can’t take calls"
        case .otherComputer: return "\(subject(name)) is on another computer"
        case .questionOpen: return "\(subject(name)) needs an answer first"
        case .noVoice: return "The voice is on another device"
        case .agreeFirst, .inCall, .notSupported, .typing, .notReady, .unknown: return nil
        }
    }

    /// The daemon's "Connect the voice on this device first." is not shown:
    /// the app connects it by itself, unless another device has it.
    public static func sentence(_ refusal: VoiceCallRefusal) -> String {
        if refusal.reason == .noVoice { return "Use it here?" }
        return refusal.text.isEmpty ? "This agent can’t take a call now." : refusal.text
    }

    // MARK: Settings

    /// "Agreed on iPhone, 1 January". The daemon sends the id of the device
    /// that agreed, so another one has no name here.
    public static func agreed(_ agreement: VoiceCallAgreement, ownDevice: String?, ownName: String, format: (Date) -> String) -> String? {
        guard agreement.on else { return nil }
        let here = ownDevice?.isEmpty == false && agreement.device == ownDevice
        let place = here ? "Agreed on \(ownName)" : "Agreed on another device"
        return agreement.at.map { "\(place), \(format($0))" } ?? place
    }
}
