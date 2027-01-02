import Foundation

/// What Settings owns: the paired computers (`ComputerStore`) and the
/// phone's own switches. The session talks to the current computer through
/// `address`, `computer`, `credentials` and `endpoint`.
public final class SettingsStore {
    private enum Key {
        static let keepListening = "daemon.keepListeningLocked"
        static let hasBeenConfigured = "daemon.configured"
        static let talkMode = "voice.talkMode"
        static let waitingBanner = "push.waitingBanner"
        static let notifiesFinishes = "push.finishes"
        static let waitsAtComputer = "push.waitsAtComputer"
        /// Not "agentWindow.mode", of the time when the terminal was the default: who only looked at the
        /// chat and went back had "terminal" there.
        static let agentWindowMode = "agentWindow.view"
    }

    public let defaults: UserDefaults
    /// The paired computers: the shared keychain ones, or the demo's own
    /// (which must never touch the real ones).
    public let computers: ComputerStore

    public init(defaults: UserDefaults = .standard, computers: ComputerStore = .shared) {
        self.defaults = defaults
        self.computers = computers
    }

    /// The address the app talks to (`host:port`): the current computer's
    /// address in use, or a loopback fixture with no computer in the tests.
    /// Setting it changes the current computer's address in use.
    public var address: String {
        get {
            if let id = computers.currentID { return computers.address(for: id) }
            return computers.looseAddress
        }
        set {
            if let id = computers.currentID {
                computers.setAddress(newValue, for: id)
            } else {
                computers.looseAddress = newValue
            }
        }
    }

    /// The current computer, nil before pairing.
    public var computer: PairedComputer? { computers.current }

    /// The current computer's credentials, nil before pairing.
    public var credentials: DeviceCredentials? { computers.currentID.map(computers.credentials(for:)) }

    /// Keep the audio session alive with the screen locked.
    public var keepListeningWhenLocked: Bool {
        get { defaults.object(forKey: Key.keepListening) as? Bool ?? true }
        set { defaults.set(newValue, forKey: Key.keepListening) }
    }

    /// A banner on the Lock Screen when an agent waits and the app is
    /// closed (on by default).
    public var waitingBanner: Bool {
        get { defaults.object(forKey: Key.waitingBanner) as? Bool ?? true }
        set { defaults.set(newValue, forKey: Key.waitingBanner) }
    }

    /// A notification for every finish too, not only when an agent needs the
    /// user or fails (off by default). Every computer gets it with the push
    /// registration.
    public var notifiesFinishes: Bool {
        get { defaults.bool(forKey: Key.notifiesFinishes) }
        set { defaults.set(newValue, forKey: Key.notifiesFinishes) }
    }

    /// Notifications wait a little while the user is at the computer (off by
    /// default). Every computer gets it with the push registration.
    public var waitsAtComputer: Bool {
        get { defaults.bool(forKey: Key.waitsAtComputer) }
        set { defaults.set(newValue, forKey: Key.waitsAtComputer) }
    }

    /// Open mic (the default) or hold-to-talk.
    public var talkMode: TalkMode {
        get { defaults.string(forKey: Key.talkMode).flatMap(TalkMode.init(rawValue:)) ?? .openMic }
        set { defaults.set(newValue.rawValue, forKey: Key.talkMode) }
    }

    /// What an agent's window opens on: the last choice made in the ⋯ menu of any of them, the chat at first.
    public var agentWindowMode: AgentWindowMode {
        get { defaults.string(forKey: Key.agentWindowMode).flatMap(AgentWindowMode.init(rawValue:)) ?? .chat }
        set { defaults.set(newValue.rawValue, forKey: Key.agentWindowMode) }
    }

    public func forgetAgentWindowMode() { defaults.removeObject(forKey: Key.agentWindowMode) }

    /// False until the user has paired (or a test set an address); the
    /// first launch opens Settings on the strength of it.
    public var hasBeenConfigured: Bool {
        get { defaults.bool(forKey: Key.hasBeenConfigured) }
        set { defaults.set(newValue, forKey: Key.hasBeenConfigured) }
    }

    /// The current computer's endpoint, or the loose address's, nil while
    /// there is neither.
    public var endpoint: DaemonEndpoint? {
        if let id = computers.currentID { return computers.endpoint(for: id) }
        return DaemonEndpoint(text: computers.looseAddress)
    }
}
