import Foundation
import Observation
import RemoteDesktopCore
import SheepdogKit

/// How a screen session reaches the Mac and the saved password: the real
/// connector and Keychain in the app, a script in the tests.
struct ScreenConnection {
    /// Connects asking for this display (nil: the Mac's own).
    var open: @MainActor (VirtualDisplayRequest?, ScreenPrompts, @escaping @Sendable (ConnectionPhase) -> Void) async throws -> any RemoteSession
    var unlock: @MainActor () async -> ScreenCredentialRead
    var passwordSaved: @MainActor () -> Bool
    var daemonReachable: @MainActor () -> Bool
    var makeSession: @MainActor (any RemoteSession, VirtualDisplayRequest?) -> ScreenSessionModel
}

/// Runs the screen session machine's effects (design PR 10; board 11): the
/// failure pages, one quiet reconnect after a drop, the 60 s rule in the
/// background, a rejected password asked for again. The password lives here,
/// in memory, until the machine says to forget it.
@MainActor @Observable
final class ScreenConnectModel {
    private(set) var machine = ScreenSessionMachine()
    private(set) var session: ScreenSessionModel?
    /// How long the person was away when the session had to end (14 c).
    private(set) var awayFor: TimeInterval?
    @ObservationIgnored private let connection: ScreenConnection
    @ObservationIgnored private var credential: ScreenCredential?
    @ObservationIgnored private var pending: CheckedContinuation<PromptResponse, Never>?
    @ObservationIgnored private var attempt: Task<Void, Never>?
    @ObservationIgnored private var leftAt: Date?
    /// The display to connect with: the pane's at first, then whatever the
    /// session last had or asked for, so a reconnect fits the pane at once.
    @ObservationIgnored private var display: VirtualDisplayRequest?

    var state: ScreenSessionMachine.State { machine.state }

    init(credential: ScreenCredential, display: VirtualDisplayRequest?, connection: ScreenConnection) {
        self.connection = connection
        self.display = display
        send(.showScreen(passwordSaved: false))
        signIn(credential)
    }

    /// The sign-in page's answer: a new attempt, or the pending question's.
    func signIn(_ credential: ScreenCredential) {
        self.credential = credential
        send(.signedIn)
    }

    /// Try again, Connect again and Done; the view opens the links.
    func press(_ button: ScreenFailurePage.Button) {
        if button == .done { send(.done) }
        if button == .tryAgain || button == .connectAgain { send(.showScreen(passwordSaved: connection.passwordSaved())) }
    }

    /// The session ended by itself; nil page when the person ended it.
    func dropped(_ reason: DisconnectReason) {
        guard let page = ScreenFailurePage(reason) else { return }
        send(.dropped(page, recoverable: reason.isRecoverable))
    }

    /// The app went to the background or came back (not `.inactive`: Face ID
    /// makes the app inactive). Time away is measured on return, since no
    /// timer runs while iOS has the app suspended.
    func scene(active: Bool, now: Date = Date()) {
        if !active, case .connected = state {
            leftAt = now
            send(.background)
        } else if active, let left = leftAt {
            (leftAt, awayFor) = (nil, now.timeIntervalSince(left))
            send(.foreground(away: now.timeIntervalSince(left)))
        }
    }

    private func send(_ event: ScreenSessionMachine.Event) {
        for effect in machine.handle(event) { run(effect) }
        // A page replaces the picture: the ended session lets go of its renderer.
        if case .failed = machine.state { endSession() }
    }

    private func run(_ effect: ScreenSessionMachine.Effect) {
        switch effect {
        case .unlock:
            Task {
                let read = await connection.unlock()
                if case .found(let saved) = read { credential = saved }
                send(.unlock(ScreenUnlock(read)))
            }
        case .connect: attempt = Task { await open() }
        case .answer: answer(credential.map { .credentials(username: $0.account, password: $0.password) } ?? .cancel)
        case .suspend: session?.setActive(false)
        case .resume: session?.setActive(true)
        case .disconnect:
            attempt?.cancel()
            answer(.cancel)
            endSession()
        case .forgetPassword: credential = nil
        }
    }

    private func endSession() {
        let old = session
        session = nil
        Task { await old?.stop() }
    }

    private func answer(_ response: PromptResponse) {
        pending?.resume(returning: response)
        pending = nil
    }

    private func ask(_ prompt: SessionPrompt) async -> PromptResponse {
        // Someone at the Mac (board 3 b) gets a session of their own for now.
        if case .sessionSelect = prompt { return .sessionChoice(.logInAsSelf) }
        send(.credentialsRejected)
        return await withCheckedContinuation { pending = $0 }
    }

    private func open() async {
        guard let credential else { return }
        let prompts = ScreenPrompts(account: credential.account, password: credential.password) { [weak self] prompt in
            await self?.ask(prompt) ?? .cancel
        }
        do {
            let opened = try await connection.open(display, prompts) { phase in
                Task { @MainActor [weak self] in self?.send(.step(ScreenStep(phase))) }
            }
            guard await ScreenConnectView.keep(opened) else { return }
            // The old session (after a drop) stopped itself when it ended.
            session = connection.makeSession(opened, display)
            session?.onEnded = { [weak self] in self?.dropped($0) }
            session?.onDisplay = { [weak self] in self?.display = $0 }
            send(.connected)
        } catch {
            guard !Task.isCancelled else { return }
            let failures = (error as? ScreenConnectFailure)?.failures ?? [.protocolViolation(detail: "")]
            send(.failed(ScreenFailurePage(failures: failures, daemonReachable: connection.daemonReachable())))
        }
    }
}
