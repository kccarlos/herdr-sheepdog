import Foundation

/// A step of connecting to a Mac's screen, as the connecting page shows it
/// (design board 3 a). The app maps the vendored `ConnectionPhase` to it.
public enum ScreenStep: Equatable, Sendable {
    case reaching, signingIn, waitingForMac, preparing, starting
    /// High Performance couldn't be used: Standard is being tried.
    case standard
}

/// What a Face ID read of the saved Mac password gave. The app maps the
/// credential store's answer to it: found → `.password`; cancelled →
/// `.cancelled`; none, no passcode or a failed read → `.nothing`.
public enum ScreenUnlock: Equatable, Sendable {
    case password, cancelled, nothing

    public init(_ read: ScreenCredentialRead) {
        switch read {
        case .found: self = .password
        case .cancelled: self = .cancelled
        case .none, .noPasscode, .failed: self = .nothing
        }
    }
}

/// A page shown when the screen does not connect or the session ends, with
/// its buttons (design "Failure table", boards 7, 8, 13). A High Performance
/// failure falls back to Standard before any page (ScreenModeRule), so no
/// page is about High Performance not starting. Its title and fix text come
/// with the pages themselves (PR 10).
public struct ScreenFailurePage: Equatable, Sendable {
    public enum Kind: String, CaseIterable, Sendable {
        case wrongPassword, screenSharingOff, cantReach, asleep, pictureBlocked, notAMac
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
        case .pictureBlocked: [.tryAgain, .showMeHow(.highPerformance)]
        case .stoppedHalfway: [.tryAgain, .done]
        case .notAMac, .noSafeSignIn, .notProven: [.done]
        case .localNetworkOff: [.openSettings]
        case .endedOnMac: [.connectAgain, .done]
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
        /// password in memory, High Performance first; disconnect: cancel the
        /// attempt or end the session; forgetPassword: drop it from memory;
        /// answer: give the new password to the attempt's pending prompt.
        case unlock, connect, answer, suspend, resume, disconnect, forgetPassword
    }

    /// Back within this many seconds resumes the session (Q10).
    public static let resumeWindow: TimeInterval = 60

    public private(set) var state: State = .idle(faceIDCancelled: false)
    private var reconnected = false
    private var droppedWhileAway = false
    private var promptPending = false
    private var inReconnect = false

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
            (reconnected, droppedWhileAway, promptPending, inReconnect) = (false, false, false, false)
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
            defer { promptPending = false }
            state = .connecting(promptPending ? .signingIn : .reaching)
            return promptPending ? [.answer] : [.connect]
        case (.reconnecting, .step(.waitingForMac)):
            state = .waitingForMac
        case (.connecting, .step(let step)), (.waitingForMac, .step(let step)):
            state = step == .waitingForMac ? .waitingForMac : .connecting(step)
        case (.connecting, .credentialsRejected), (.reconnecting, .credentialsRejected):
            state = .signingIn(rejected: true)
            promptPending = true
        case (.connecting, .someoneAtTheMac), (.reconnecting, .someoneAtTheMac):
            state = .choosing
        case (.choosing, .chose(let ask)):
            state = ask ? .waitingForMac : inReconnect ? .reconnecting : .connecting(.signingIn)
        case (.connecting, .connected), (.waitingForMac, .connected), (.reconnecting, .connected):
            defer { inReconnect = false }
            state = .connected(screenLocked: false)
            return inReconnect ? [.forgetPassword] : []
        case (.connected, .screenLocked(let locked)):
            state = .connected(screenLocked: locked)
        case (.connected, .background):
            state = .suspended
            return [.suspend]
        case (.suspended, .dropped(let page, let recoverable)):
            if recoverable {
                droppedWhileAway = true
            } else {
                state = .failed(page)
                return [.forgetPassword]
            }
        case (.suspended, .foreground(let away)):
            if away <= Self.resumeWindow && !droppedWhileAway {
                state = .connected(screenLocked: false)
                return [.resume]
            }
            // The Face ID reconnect is the session's one reconnect.
            (state, reconnected, droppedWhileAway, inReconnect) = (.reconnecting, true, false, true)
            return [.disconnect, .forgetPassword, .unlock]
        case (_, .failed(let page)) where isAttempting:
            (promptPending, inReconnect) = (false, false)
            if page?.kind == .wrongPassword {
                state = .signingIn(rejected: true)
                return []
            }
            state = page.map { .failed($0) } ?? .idle(faceIDCancelled: false)
            return [.forgetPassword]
        case (.connected, .dropped(let page, let recoverable)):
            if recoverable && !reconnected {
                (reconnected, inReconnect) = (true, true)
                state = .reconnecting
                return [.connect]
            }
            state = .failed(page)
            return [.forgetPassword]
        case (.idle, .done):
            break
        case (_, .done):
            state = .idle(faceIDCancelled: false)
            (promptPending, inReconnect) = (false, false)
            return [.disconnect, .forgetPassword]
        default:
            break
        }
        return []
    }
}
