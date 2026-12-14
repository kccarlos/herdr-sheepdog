import Foundation

/// A step of connecting to a Mac's screen, as the connecting page shows it
/// (design board 3 a). The app maps the vendored `ConnectionPhase` to it.
public enum ScreenStep: Equatable, Sendable {
    case reaching, signingIn, waitingForMac, preparing, starting
}

/// What a Face ID read of the saved Mac password gave. The app maps the
/// credential store's answer to it: found → `.password`; cancelled →
/// `.cancelled`; none, no passcode or a failed read → `.nothing`.
public enum ScreenUnlock: Equatable, Sendable {
    case password, cancelled, nothing
}

/// A page shown when the screen does not connect or the session ends: the
/// title says what happened, the text says the fix (design "Failure
/// table", boards 7, 8, 13). High Performance only: no page offers Standard.
public struct ScreenFailurePage: Equatable, Sendable {
    public enum Kind: String, CaseIterable, Sendable {
        case wrongPassword, screenSharingOff, cantReach, asleep, highPerformanceOff, pictureBlocked, busy, notAMac
        case turnedAway, noSafeSignIn, notProven, localNetworkOff, stoppedHalfway, endedOnMac
    }

    public enum Help: Equatable, Sendable { case screenSharing, highPerformance }

    public enum Button: Equatable, Sendable {
        case tryAgain, connectAgain, showMeHow(Help), openSettings, done
    }

    public var kind: Kind
    /// The failure's case, for a bug report (13 e). Never its detail text.
    public var detail: String?

    public init(_ kind: Kind, detail: String? = nil) {
        self.kind = kind
        self.detail = detail
    }

    public var buttons: [Button] {
        switch kind {
        case .wrongPassword, .cantReach, .asleep: [.tryAgain]
        case .screenSharingOff, .turnedAway: [.tryAgain, .showMeHow(.screenSharing)]
        case .highPerformanceOff, .pictureBlocked: [.tryAgain, .showMeHow(.highPerformance)]
        case .busy, .stoppedHalfway: [.tryAgain, .done]
        case .notAMac, .noSafeSignIn, .notProven: [.done]
        case .localNetworkOff: [.openSettings]
        case .endedOnMac: [.connectAgain, .done]
        }
    }

    public func title(computer: String) -> String { text(computer).title }
    public func message(computer: String) -> String { text(computer).message }

    private func text(_ mac: String) -> (title: String, message: String) {
        switch kind {
        case .wrongPassword: ("Sign in to \(mac)", "\(mac) didn't accept that account name and password. Use the ones you sign in to the Mac with.")
        case .screenSharingOff: ("Screen Sharing is off on \(mac)", "\(mac) answered, but refused the screen sharing connection. On the Mac, open System Settings ▸ General ▸ Sharing and turn on Screen Sharing.")
        case .cantReach: ("Can't reach \(mac) directly", "Screen sharing goes straight from this device to the Mac: be on the same Wi-Fi, or turn on Tailscale on both. It can't go through sheepdog's own link yet.")
        case .asleep: ("\(mac) may be asleep", "Neither sheepdog nor Screen Sharing answers. Wake the Mac, or let it wake for the network: System Settings ▸ Energy ▸ Wake for network access.")
        case .highPerformanceOff: ("High Performance didn't start on \(mac)", "Sheepdog shows a Mac's screen only in High Performance. It needs a Mac with Apple silicon on macOS 14 or later. If it has both, UDP ports 5900–5902 must reach this device.")
        case .pictureBlocked: ("The picture can't reach this device", "\(mac) signed you in, but High Performance sends the picture over UDP ports 5900–5902, and too little arrived. On Wi-Fi, check the Mac's firewall. Over Tailscale the path must be direct: a relayed path is too slow.")
        case .busy: ("\(mac) is busy", "Someone else is sharing \(mac)'s screen in a way that can't be shared now. Try again when they are done.")
        case .notAMac: ("This isn't a Mac's Screen Sharing", "Something answers on port 5900, but it isn't macOS Screen Sharing. Sheepdog shows Mac screens only.")
        case .turnedAway: ("\(mac) turned the connection away", "Screen Sharing answered, then refused before sign-in. On the Mac, open System Settings ▸ General ▸ Sharing ▸ Screen Sharing and allow your account, or All users.")
        case .noSafeSignIn: ("\(mac) didn't offer a safe sign-in", "Sheepdog signs in only with Apple's SRP, so your password is never sent in a form someone could read. \(mac) offered only older sign-ins, so Sheepdog stopped and sent nothing.")
        case .notProven: ("This might not be \(mac)", "The computer couldn't prove it knows your Mac password. Sheepdog stopped and sent nothing more. Check you are on your own network.")
        case .localNetworkOff: ("Sheepdog can't use the local network", "iOS has Local Network turned off for Sheepdog, so it can't reach a Mac on this Wi-Fi. Settings ▸ Privacy & Security ▸ Local Network ▸ Sheepdog.")
        case .stoppedHalfway: ("Screen sharing stopped halfway", "\(mac) answered, but didn't finish setting up the screen in time. This is usually brief: try again. If it keeps happening, restart Screen Sharing on the Mac.")
        case .endedOnMac: ("\(mac) ended screen sharing", "Someone at the Mac stopped sharing, the account logged out, or the Mac restarted.")
        }
    }
}

/// The screen session's states and transitions (design board 11), as a
/// pure reducer: the app's model feeds it events and runs the effects it
/// returns. The password is never in here; the model holds it.
public struct ScreenSessionMachine: Equatable, Sendable {
    public enum State: Equatable, Sendable {
        case idle(faceIDCancelled: Bool)
        case unlocking, choosing, waitingForMac, suspended, reconnecting
        case signingIn(rejected: Bool)
        case connecting(ScreenStep)
        case connected(screenLocked: Bool)
        case failed(ScreenFailurePage)
    }

    public enum Event: Equatable, Sendable {
        case showScreen(passwordSaved: Bool)
        case unlock(ScreenUnlock)
        /// credentialsRejected: a credential request with attempt 2 or more;
        /// someoneAtTheMac: `.sessionSelect`, someone is signed in at the Mac.
        case signedIn, credentialsRejected, someoneAtTheMac, connected, background, done
        case step(ScreenStep)
        case chose(askToShare: Bool)
        /// The attempt failed; nil when it was cancelled.
        case failed(ScreenFailurePage?)
        case screenLocked(Bool)
        case foreground(away: TimeInterval)
        case dropped(ScreenFailurePage, recoverable: Bool)
    }

    public enum Effect: Equatable, Sendable {
        /// unlock: read the saved password behind Face ID; connect: with the
        /// password in memory, High Performance only; disconnect: cancel the
        /// attempt or end the session; forgetPassword: drop it from memory.
        case unlock, connect, suspend, resume, disconnect, forgetPassword
    }

    /// Back within this many seconds resumes the session (Q10).
    public static let resumeWindow: TimeInterval = 60

    public private(set) var state: State = .idle(faceIDCancelled: false)
    private var reconnected = false

    public init() {}

    private var isAttempting: Bool {
        switch state {
        case .connecting, .choosing, .waitingForMac, .reconnecting, .signingIn(rejected: true): true
        default: false
        }
    }

    public mutating func handle(_ event: Event) -> [Effect] {
        switch (state, event) {
        case (.idle, .showScreen(let saved)), (.failed, .showScreen(let saved)):
            reconnected = false
            state = saved ? .unlocking : .signingIn(rejected: false)
            return saved ? [.unlock] : []
        case (.unlocking, .unlock(let result)), (.reconnecting, .unlock(let result)):
            switch result {
            case .password:
                if state == .unlocking { state = .connecting(.reaching) }
                return [.connect]
            case .cancelled: state = .idle(faceIDCancelled: true)
            case .nothing: state = .signingIn(rejected: false)
            }
        case (.signingIn, .signedIn):
            state = .connecting(.reaching)
            return [.connect]
        case (.connecting, .step(let step)), (.waitingForMac, .step(let step)):
            state = step == .waitingForMac ? .waitingForMac : .connecting(step)
        case (.connecting, .credentialsRejected), (.reconnecting, .credentialsRejected):
            state = .signingIn(rejected: true)
        case (.connecting, .someoneAtTheMac):
            state = .choosing
        case (.choosing, .chose(let ask)):
            state = ask ? .waitingForMac : .connecting(.signingIn)
        case (.connecting, .connected), (.waitingForMac, .connected), (.reconnecting, .connected):
            let wasReconnecting = state == .reconnecting
            state = .connected(screenLocked: false)
            return wasReconnecting ? [.forgetPassword] : []
        case (.connected, .screenLocked(let locked)):
            state = .connected(screenLocked: locked)
        case (.connected, .background):
            state = .suspended
            return [.suspend]
        case (.suspended, .foreground(let away)):
            if away <= Self.resumeWindow {
                state = .connected(screenLocked: false)
                return [.resume]
            }
            state = .reconnecting
            return [.disconnect, .forgetPassword, .unlock]
        case (_, .failed(let page)) where isAttempting:
            if page?.kind == .wrongPassword {
                state = .signingIn(rejected: true)
                return []
            }
            state = page.map { .failed($0) } ?? .idle(faceIDCancelled: false)
            return [.forgetPassword]
        case (.connected, .dropped(let page, let recoverable)), (.suspended, .dropped(let page, let recoverable)):
            if recoverable && !reconnected {
                reconnected = true
                state = .reconnecting
                return [.connect]
            }
            state = .failed(page)
            return [.forgetPassword]
        case (.idle, .done):
            break
        case (_, .done):
            state = .idle(faceIDCancelled: false)
            return [.disconnect, .forgetPassword]
        default:
            break
        }
        return []
    }
}
