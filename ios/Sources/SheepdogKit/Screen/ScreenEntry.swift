import Foundation

/// The "Show screen" entry on a computer page (design board 1) and the
/// first-time and sign-in pages behind it (board 2, 14 a and d).
public enum ScreenEntry {
    /// The page shows the row only for a computer once seen answering with
    /// Apple's banner (a saved `.mac`, PR 1's update rule).
    public static func showsRow(_ computer: PairedComputer?) -> Bool { computer?.screenSharing?.result == .mac }

    /// An agent page's ⋯ ▸ Show screen: the computer the agent runs on, when
    /// the row would show for it, in a main window, outside the demo. A pane
    /// id with "~" or "/" is a terminal on a machine added to herdr-core
    /// (dev/reference/ws-contract.md), not on the paired Mac: no item.
    public static func showScreenTarget(agentComputer: String?, currentID: String, computers: [PairedComputer],
                                        paneID: String, isDemo: Bool, inMainWindow: Bool) -> String? {
        let id = agentComputer ?? currentID
        guard !isDemo, inMainWindow, !paneID.isEmpty, !paneID.contains(where: { $0 == "~" || $0 == "/" }),
              showsRow(computers.first { $0.daemonID == id }) else { return nil }
        return id
    }

    /// What a tap on "Show screen" opens: the first-time page (2 a, once per
    /// Mac), Face ID then connect (2 c), or the sign-in page (2 b).
    public enum Start: Equatable, Sendable { case firstTime, unlock, signIn }

    public static func start(introSeen: Bool, passwordSaved: Bool) -> Start {
        passwordSaved ? .unlock : introSeen ? .signIn : .firstTime
    }

    /// The hosts to probe for a computer: never loopback, which on a phone
    /// is the phone itself (and in the UI tests a fixture daemon).
    public static func hosts(_ computer: PairedComputer, inUse: String?) -> [String] {
        ScreenSharingHosts.hosts(addresses: computer.addresses, inUse: inUse).filter { !reachesThisDevice($0) }
    }

    /// The address to probe when a computer connects: the one it answers
    /// on, when that is local; none in the demo or once a Mac was found.
    public static func probeOnConnect(onlineAddress: String?, saved: ScreenSharingResult?, isDemo: Bool) -> String? {
        guard !isDemo, saved != .mac, probesOnConnect(address: onlineAddress) else { return nil }
        return onlineAddress
    }

    /// The header probes on connect only over a local address, which proves
    /// the Local Network prompt was answered: private IPv4, link-local or a
    /// `.local` name. A tailnet (100.64/10, fd7a::/48) or relay address
    /// waits for the computer's Settings page (UI reach pass A).
    static func probesOnConnect(address: String?) -> Bool {
        guard let address, let host = DaemonEndpoint(text: address)?.host.lowercased() else { return false }
        let name = host.hasSuffix(".") ? String(host.dropLast()) : host
        if name.hasSuffix(".local") || name.hasPrefix("fe80:") { return true }
        let parts = name.split(separator: ".", omittingEmptySubsequences: false)
        let octets = parts.compactMap { UInt8($0) }
        guard parts.count == 4, octets.count == 4 else { return false }
        switch (octets[0], octets[1]) {
        case (10, _), (192, 168), (169, 254): return true
        case (172, let b): return (16 ... 31).contains(b)
        default: return false
        }
    }

    /// Loopback, plus what Darwin also routes to the device itself: the
    /// unspecified addresses and IPv4-mapped loopback.
    static func reachesThisDevice(_ host: String) -> Bool {
        let bare = host.lowercased().trimmingCharacters(in: CharacterSet(charactersIn: "[]"))
        return DaemonEndpoint.isLoopback(bare) || ["0.0.0.0", "::"].contains(bare)
            || (bare.hasPrefix("::ffff:") && DaemonEndpoint.isLoopback(String(bare.dropFirst(7))))
    }
}

/// At most one probe a minute per computer (design risk 4), counted from
/// when a probe starts, whatever it finds.
public struct ScreenProbeThrottle: Sendable {
    public static let interval: TimeInterval = 60
    private var started: [String: Date] = [:]

    public init() {}

    public mutating func shouldProbe(_ computerID: String, now: Date) -> Bool {
        if let last = started[computerID], now.timeIntervalSince(last) < Self.interval { return false }
        started[computerID] = now
        return true
    }
}

/// Whether the first-time page was shown for a computer, on this device.
public struct ScreenIntroRecord {
    private let defaults: UserDefaults

    public init(defaults: UserDefaults) { self.defaults = defaults }

    public func seen(_ computerID: String) -> Bool { defaults.bool(forKey: key(computerID)) }
    public func markSeen(_ computerID: String) { defaults.set(true, forKey: key(computerID)) }
    public func forget(_ computerID: String) { defaults.removeObject(forKey: key(computerID)) }
    private func key(_ id: String) -> String { "screen.introSeen.\(id)" }
}

/// The sign-in form (2 b, 14 a): Remember is on by default, and off and
/// dimmed on a device with no passcode. It never prints the account or password.
public struct ScreenSignIn: Equatable, Sendable, CustomStringConvertible, CustomDebugStringConvertible, CustomReflectable {
    public var account: String
    public var password = ""
    public var remember: Bool
    public let canRemember: Bool
    public let device: String

    public init(canRemember: Bool, account: String = "", device: String = "iPhone") {
        self.canRemember = canRemember
        self.account = account
        self.remember = canRemember
        self.device = device
    }

    public var description: String { "ScreenSignIn(redacted)" }
    public var debugDescription: String { description }
    public var customMirror: Mirror { Mirror(self, children: [:]) }

    private var trimmedAccount: String { account.trimmingCharacters(in: .whitespaces) }

    public var canConnect: Bool { !trimmedAccount.isEmpty && !password.isEmpty }

    /// The account to connect with. Nothing is saved yet (board 7 a).
    public var answer: ScreenSignInAnswer {
        ScreenSignInAnswer(credential: ScreenCredential(account: trimmedAccount, password: password), remember: remember && canRemember)
    }
}

/// What the sign-in page hands back: the account and the Remember choice,
/// kept only once the Mac has taken the password (board 7 a: "The saved
/// password is replaced only when this one works").
public struct ScreenSignInAnswer: Equatable, Sendable {
    public let credential: ScreenCredential
    public let remember: Bool

    public init(credential: ScreenCredential, remember: Bool) {
        (self.credential, self.remember) = (credential, remember)
    }

    /// After the Mac took it: Remember on saves the account behind Face ID;
    /// off forgets any saved one, so the password lives only in memory.
    @discardableResult
    public func keep(in store: ScreenCredentialStore, computerID: String) -> ScreenCredentialSave {
        guard remember else {
            store.forget(computerID: computerID)
            return .saved
        }
        return store.save(credential, for: computerID)
    }
}

/// Hands the Mac account from Connect to the screen session once (design
/// decision 4): `take()` returns it and forgets it, `drop()` forgets an
/// offer nobody took. Only the computer id is readable before the take.
/// `remember` is the sign-in page's choice, kept once the Mac takes the
/// password; nil when the Keychain gave the account. While Settings is
/// closed nothing is offered, so a Face ID answer that comes after it closed
/// never starts a session the next time it opens.
public struct ScreenHandoff: Equatable, Sendable {
    public private(set) var computerID: String?
    private var credential: ScreenCredential?
    private var remember: Bool?
    private var closed = false

    public init() {}

    public mutating func offer(_ credential: ScreenCredential, remember: Bool? = nil, for computerID: String) {
        guard !closed else { return }
        (self.credential, self.remember, self.computerID) = (credential, remember, computerID)
    }

    public mutating func take() -> (computerID: String, credential: ScreenCredential, remember: Bool?)? {
        defer { drop() }
        guard let computerID, let credential else { return nil }
        return (computerID, credential, remember)
    }

    public mutating func drop() { (computerID, credential, remember) = (nil, nil, nil) }

    public mutating func open() { closed = false }

    public mutating func close() {
        drop()
        closed = true
    }
}
