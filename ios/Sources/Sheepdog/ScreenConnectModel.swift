import Foundation
import Observation
import os
import RemoteDesktopCore
import SheepdogKit

/// How a screen session reaches the Mac and the saved password: the real
/// connector and Keychain in the app, a script in the tests.
struct ScreenConnection {
    /// Connects asking for this display (nil: the Mac's own), starting in
    /// this mode; the last closure runs if it falls back to Standard.
    var open: @MainActor (VirtualDisplayRequest?, ScreenModeStart, ScreenPrompts, @escaping @Sendable (ConnectionPhase) -> Void,
                          @escaping @Sendable () -> Void) async throws -> any RemoteSession
    var unlock: @MainActor () async -> ScreenCredentialRead
    var passwordSaved: @MainActor () -> Bool
    /// Saves or forgets the typed password, once the Mac has taken it.
    var keep: @MainActor (ScreenSignInAnswer) -> ScreenCredentialSave
    var daemonReachable: @MainActor () -> Bool
    var makeSession: @MainActor (any RemoteSession, VirtualDisplayRequest?) -> ScreenSessionModel
    /// The app log's line for a failed attempt (`ScreenSessionLog`).
    var log: @MainActor (String) -> Void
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
    /// Remember was on, but the Keychain did not take the password.
    private(set) var notSaved: ScreenCredentialSave?
    @ObservationIgnored private let connection: ScreenConnection
    @ObservationIgnored private var credential: ScreenCredential?
    /// The typed password's Remember choice, until the Mac takes it.
    @ObservationIgnored private var typed: ScreenSignInAnswer?
    @ObservationIgnored private var pending: CheckedContinuation<PromptResponse, Never>?
    @ObservationIgnored private var attempt: Task<Void, Never>?
    /// Monotonic, so setting the phone's clock back cannot shorten time away.
    @ObservationIgnored private let now: @MainActor () -> ContinuousClock.Instant
    @ObservationIgnored private var leftAt: ContinuousClock.Instant?
    /// The display to connect with: the pane's at first, then whatever the
    /// session last had or asked for, so a reconnect fits the pane at once.
    @ObservationIgnored private var display: VirtualDisplayRequest?
    /// Back after the window while a reconnect still ran: the rule waits for it.
    @ObservationIgnored private var lateReturn: TimeInterval?
    /// The mode this visit's next attempt starts with: once in Standard, it stays (ScreenModeRule).
    @ObservationIgnored private(set) var start = ScreenModeStart.highPerformanceFirst

    var state: ScreenSessionMachine.State { machine.state }
    /// The account the sign-in page starts with after a rejection (7 a).
    var account: String { credential?.account ?? "" }
    /// A password is held in memory (tests).
    var holdsPassword: Bool { credential != nil }

    /// `remember`: the sign-in page's choice; nil when the Keychain gave it.
    init(credential: ScreenCredential, remember: Bool?, display: VirtualDisplayRequest?, connection: ScreenConnection,
         now: @escaping @MainActor () -> ContinuousClock.Instant = { .now }) {
        (self.connection, self.now, self.display) = (connection, now, display)
        send(.showScreen(passwordSaved: false))
        self.credential = credential
        typed = remember.map { ScreenSignInAnswer(credential: credential, remember: $0) }
        send(.signedIn)
    }

    /// The sign-in page's answer: a new attempt, or the pending question's.
    func signIn(_ answer: ScreenSignInAnswer) {
        // Typing the password shows the person is back: no time away is owed.
        (credential, typed, lateReturn, leftAt) = (answer.credential, answer, nil, nil)
        send(.signedIn)
    }

    /// Try again, Connect again and Done; the view opens the links.
    func press(_ button: ScreenFailurePage.Button) {
        if button == .done { send(.done) }
        if button == .tryAgain || button == .connectAgain { send(.showScreen(passwordSaved: connection.passwordSaved())) }
    }

    /// The picture is on screen (also the last one, kept while a quiet
    /// reconnect runs): only then may the iPhone turn. As `page` shows them,
    /// the sign-in and failure pages stay portrait even with a picture kept
    /// behind them, and so does a status page with none.
    var showsPicture: Bool {
        switch state {
        case .failed, .signingIn: false
        default: session != nil
        }
    }

    /// The session ended by itself; nil page when the person ended it.
    func dropped(_ reason: DisconnectReason) {
        guard let page = ScreenFailurePage(reason) else { return }
        start = ScreenModeRule.next(after: reason, current: start)
        send(.dropped(page, recoverable: reason.isRecoverable))
    }

    /// The app went to the background or came back (not `.inactive`: Face ID
    /// makes the app inactive). Time away is measured on return, since no
    /// timer runs while iOS has the app suspended. An attempt (the first or a
    /// quiet reconnect) counts too: it is suspended if it connects while away,
    /// and held to the rule if the person came back while it still ran.
    func scene(active: Bool) {
        let now = self.now()
        if !active {
            switch state {
            case .connected: leftAt = now; send(.background)
            case .connecting, .waitingForMac, .reconnecting, .signingIn(rejected: true): leftAt = now
            default: break
            }
        } else if let left = leftAt {
            // A late return still owed by a reconnect counts, not only this time away.
            let away = max((now - left) / .seconds(1), lateReturn ?? 0)
            (leftAt, awayFor, lateReturn) = (nil, away, nil)
            if state == .suspended { send(.foreground(away: away)) } else { lateReturn = away }
        }
    }

    private func send(_ event: ScreenSessionMachine.Event) {
        for effect in machine.handle(event) { run(effect) }
        // A page replaces the picture: the ended session lets go of its renderer.
        if case .failed = machine.state { (lateReturn, leftAt) = (nil, nil); endSession() }
    }

    private func run(_ effect: ScreenSessionMachine.Effect) {
        switch effect {
        case .unlock:
            Task {
                let read = await connection.unlock()
                if case .found(let saved) = read { (credential, typed) = (saved, nil) }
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
        case .forgetPassword: (credential, typed) = (nil, nil)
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
        guard let credential else { return send(.failed(nil)) }
        let prompts = ScreenPrompts(account: credential.account, password: credential.password) { [weak self] prompt in
            await self?.ask(prompt) ?? .cancel
        }
        let started = ContinuousClock.now
        let steps = OSAllocatedUnfairLock(initialState: [(ConnectionPhase, Duration)]())
        let fellBack = OSAllocatedUnfairLock(initialState: false)
        defer { if fellBack.withLock({ $0 }) { start = .standard } }
        do {
            let opened = try await connection.open(display, start, prompts, { phase in
                steps.withLock { $0.append((phase, ContinuousClock.now - started)) }
                // After a fallback the page says Standard is being tried; waiting for the Mac stays as it is.
                let step = fellBack.withLock { $0 } && phase != .waitingForRemoteUser ? ScreenStep.standard : ScreenStep(phase)
                Task { @MainActor [weak self] in self?.send(.step(step)) }
            }, { fellBack.withLock { $0 = true } })
            guard await ScreenConnectView.keep(opened) else { return }
            // One line per session, in both modes: Standard sends no codec statistic for the later line.
            connection.log(ScreenSessionLog.text(mode: opened.info.mode, codec: nil, display: nil, failure: nil, phases: steps.withLock { $0 }))
            if let typed {
                let kept = connection.keep(typed)
                notSaved = kept == .saved ? nil : kept
            }
            typed = nil
            // The old session (after a drop) stopped itself when it ended. A quiet
            // reconnect keeps its Mac sound; the Face ID return has no old session.
            let soundOn = session?.soundOn == true
            session = connection.makeSession(opened, display)
            if soundOn { session?.setSound(true) }
            session?.onEnded = { [weak self] in self?.dropped($0) }
            session?.onDisplay = { [weak self] in self?.display = $0 }
            send(.connected)
            if leftAt != nil {
                send(.background)
            } else if let away = lateReturn {
                lateReturn = nil
                if away > ScreenSessionMachine.resumeWindow { send(.background); send(.foreground(away: away)) }
            }
        } catch {
            guard !Task.isCancelled else { return }
            let failures = (error as? ScreenConnectFailure)?.failures ?? [.protocolViolation(detail: "")]
            connection.log(ScreenSessionLog.text(mode: nil, codec: nil, display: nil, failure: failures.last, phases: steps.withLock { $0 }))
            send(.failed(ScreenFailurePage(failures: failures, daemonReachable: connection.daemonReachable())))
        }
    }
}
