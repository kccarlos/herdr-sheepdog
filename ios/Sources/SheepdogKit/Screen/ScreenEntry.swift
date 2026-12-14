import Foundation

/// The "Show screen" entry on a computer page (design board 1) and the
/// first-time and sign-in pages behind it (board 2, 14 a and d).
public enum ScreenEntry {
    /// The page shows the row only for a computer once seen answering with
    /// Apple's banner (a saved `.mac`, PR 1's update rule).
    public static func showsRow(_ computer: PairedComputer?) -> Bool { computer?.screenSharing?.result == .mac }

    /// What a tap on "Show screen" opens.
    public enum Start: Equatable, Sendable {
        /// The first-time page (2 a), once per Mac.
        case firstTime
        /// Face ID over the computer page, then connect (2 c).
        case unlock
        /// The sign-in page (2 b).
        case signIn
    }

    public static func start(introSeen: Bool, passwordSaved: Bool) -> Start {
        passwordSaved ? .unlock : introSeen ? .signIn : .firstTime
    }

    /// The hosts to probe for a computer: never loopback, which on a phone
    /// is the phone itself (and in the UI tests a fixture daemon).
    public static func hosts(_ computer: PairedComputer, inUse: String?) -> [String] {
        ScreenSharingHosts.hosts(addresses: computer.addresses, inUse: inUse)
            .filter { !["127.0.0.1", "localhost", "::1"].contains($0.lowercased()) }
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
    private func key(_ id: String) -> String { "screen.introSeen.\(id)" }
}

/// The sign-in form (2 b, 14 a): Remember is on by default, and off and
/// dimmed on a device with no passcode.
public struct ScreenSignIn: Equatable, Sendable {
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

    private var trimmedAccount: String { account.trimmingCharacters(in: .whitespaces) }

    public var canConnect: Bool { !trimmedAccount.isEmpty && !password.isEmpty }

    public enum Outcome: Equatable, Sendable {
        /// Connect with this account; it is saved when Remember was on.
        case connect(ScreenCredential)
        /// Saving failed: stay on the page and say why.
        case notSaved(String)
    }

    /// Remember on saves the account behind Face ID; off forgets any saved
    /// one, so the password lives only in memory for this session.
    public func submit(to store: ScreenCredentialStore, computerID: String) -> Outcome {
        let credential = ScreenCredential(account: trimmedAccount, password: password)
        guard remember && canRemember else {
            store.forget(computerID: computerID)
            return .connect(credential)
        }
        switch store.save(credential, for: computerID) {
        case .saved: return .connect(credential)
        case .noPasscode: return .notSaved("Set a passcode on this \(device) to remember the password, or turn Remember off.")
        case .failed(let status):
            return .notSaved("This \(device) could not save the password (error \(status)). Turn Remember off to connect without saving it.")
        }
    }
}
