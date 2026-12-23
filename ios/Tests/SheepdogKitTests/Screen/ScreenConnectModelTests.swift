#if os(iOS)
import AppleScreenSharing
import os
import RemoteDesktopCore
import SwiftUI
import XCTest
@testable import Sheepdog
@testable import SheepdogKit

/// The screen session's effects run for real (design PR 10, boards 7, 8, 13,
/// 14): the failure pages, one quiet reconnect after a drop, the 60 s rule in
/// the background, Face ID cancelled, and a rejected password answered from
/// the sign-in page. A fake connection stands in for the Mac.
@MainActor
final class ScreenConnectModelTests: XCTestCase {
    private final class FakeSession: RemoteSession, @unchecked Sendable {
        final class Sink: InputSink, @unchecked Sendable { func send(_ event: InputEvent) {} }
        let sink = Sink()
        var disconnected = 0
        var suspended = 0
        var resumed = 0
        var mode = SessionMode.highPerformance
        private var continuations: [AsyncStream<RemoteDesktopCore.SessionEvent>.Continuation] = []
        /// The back end reports the end, as a real session does.
        func end(_ reason: DisconnectReason) { continuations.forEach { $0.yield(.stateChanged(.disconnected(reason))) } }
        var info: RemoteDesktopCore.SessionInfo {
            RemoteDesktopCore.SessionInfo(backendID: "fake", mode: mode, remoteName: "Mac", securityDescription: "SRP",
                                          isTunnelled: false, isEncrypted: true, isServerAuthenticated: true)
        }
        var state: RemoteDesktopCore.SessionState { .connected }
        var layout: DesktopLayout { DesktopLayout(generation: 1, displays: []) }
        var capabilities: SessionCapabilities { SessionCapabilities() }
        func events() -> AsyncStream<RemoteDesktopCore.SessionEvent> { AsyncStream { continuations.append($0) } }
        func frames(for display: DisplayID) -> FrameMailbox { FrameMailbox() }
        func cursor() -> AsyncStream<CursorState> { AsyncStream { _ in } }
        var input: any InputSink { sink }
        func suspend() async { suspended += 1 }
        func resume() async { resumed += 1 }
        func disconnect() async { disconnected += 1 }
    }

    /// The Mac's side: what each attempt gives, and what was asked of it.
    private final class Script {
        var results: [Result<FakeSession, ScreenConnectFailure>] = []
        var opens = 0
        var unlocks = 0
        var unlock: ScreenCredentialRead = .none
        var saved = false
        var daemonReachable = true
        var passwords: [String] = []
        var displays: [VirtualDisplayRequest?] = []
        /// The mode each attempt started with; the next attempts that fall back to Standard.
        var starts: [ScreenModeStart] = []
        var fallBack = 0
        var kept: [ScreenSignInAnswer] = []
        var keepResult = ScreenCredentialSave.saved
        /// The steps each attempt reports before its result, and the log lines written.
        var phases: [ConnectionPhase] = []
        var logs: [String] = []
        /// The sessions the attempts opened, in order.
        var sessions: [FakeSession] = []
        /// The model's clock; a test moves it on.
        var now = ContinuousClock.now
        /// Runs inside an attempt before its result, as the back end asks.
        var during: (@MainActor (ScreenPrompts) async -> Void)?
    }

    private func model(_ script: Script, password: String = "first", remember: Bool? = nil, display: VirtualDisplayRequest? = nil) -> ScreenConnectModel {
        let connection = ScreenConnection(
            open: { display, start, prompts, progress, onFallback in
                script.opens += 1
                script.displays.append(display)
                script.starts.append(start)
                if script.fallBack > 0 { script.fallBack -= 1; onFallback() }
                script.phases.forEach(progress)
                script.passwords.append(prompts.password)
                await script.during?(prompts)
                guard !script.results.isEmpty else { throw ScreenConnectFailure(failures: [.cancelled]) }
                let session = try script.results.removeFirst().get()
                script.sessions.append(session)
                return session
            },
            unlock: { script.unlocks += 1; return script.unlock },
            passwordSaved: { script.saved },
            keep: { script.kept.append($0); return script.keepResult },
            daemonReachable: { script.daemonReachable },
            makeSession: { ScreenSessionModel(session: $0, connectedWith: $1, deviceScale: 2) },
            log: { script.logs.append($0) })
        return ScreenConnectModel(credential: ScreenCredential(account: "studio", password: password), remember: remember, display: display,
                                  connection: connection, now: { script.now })
    }

    /// Waits on the state, not on a count of yields: an attempt leaves the
    /// main actor in `ScreenPrompts.resolve`, and a busy machine can take
    /// longer to run that than any number of yields lasts.
    private func until(_ what: String, file: StaticString = #filePath, line: UInt = #line, _ done: () -> Bool) async {
        await pump(what, file: file, line: line, until: done)
    }

    /// Lets every queued step run, before checking that something did not
    /// happen: the model and its script run on the main actor.
    private func settle(file: StaticString = #filePath, line: UInt = #line) async {
        await pumpPastQueuedWork(file: file, line: line)
    }

    private let refused = ScreenConnectFailure(failures: [.unreachable(host: "192.0.2.20", detail: ScreenFailurePage.refusedDetail)])

    /// Design 14: a failed attempt leaves one line with the failure and the
    /// steps' times, never the account, the password or the address.
    func testAFailedAttemptLogsItsFailureAndStepTimesOnly() async {
        let script = Script()
        script.phases = [.reachingHost, .authenticating]
        script.results = [.failure(refused)]
        let model = model(script)
        await until("the page") { if case .failed = model.state { true } else { false } }
        XCTAssertEqual(script.logs.count, 1)
        let line = script.logs.first ?? ""
        XCTAssertFalse(line.contains("failure=-"), line)
        XCTAssertTrue(line.contains(" reachingHost=") && line.contains(" authenticating="), line)
        for secret in ["studio", "first", "192.0.2.20"] { XCTAssertFalse(line.contains(secret), line) }
    }

    /// A connected session logs its mode and the steps' times once, in
    /// Standard too, which never sends the codec statistic the session's own
    /// line waits for. Catches: the mode logged only with a codec (the device
    /// rows never saw "screen mode=standard").
    func testAConnectedSessionLogsItsModeAndStepTimesOnce() async {
        let script = Script()
        let standard = FakeSession()
        standard.mode = .standard
        script.phases = [.reachingHost, .authenticating]
        script.results = [.success(standard)]
        let model = model(script)
        await until("connected") { model.state == .connected(screenLocked: false) }
        await settle()
        XCTAssertEqual(script.logs.count, 1, "\(script.logs)")
        let line = script.logs.first ?? ""
        XCTAssertTrue(line.hasPrefix("screen mode=standard ") && line.contains("failure=-"), line)
        XCTAssertTrue(line.contains(" reachingHost=") && line.contains(" authenticating="), line)
        for secret in ["studio", "first", "192.0.2.20"] { XCTAssertFalse(line.contains(secret), line) }
    }

    func testARefusedConnectionShowsScreenSharingIsOffAndForgetsThePassword() async {
        let script = Script()
        script.results = [.failure(refused)]
        let model = model(script)
        await until("the page") { model.state == .failed(ScreenFailurePage(.screenSharingOff)) }
        XCTAssertNil(model.session)
        XCTAssertFalse(model.holdsPassword, "dropped from memory")
        // Try again with nothing saved asks for the password again.
        model.press(.tryAgain)
        XCTAssertEqual(model.state, .signingIn(rejected: false))
        XCTAssertEqual(script.opens, 1)
    }

    func testOnlyTimeoutsWithSheepdogSilentToSayTheMacMayBeAsleep() async {
        let script = Script()
        script.daemonReachable = false
        script.results = [.failure(ScreenConnectFailure(failures: [.timedOut(phase: .reachingHost), .timedOut(phase: .reachingHost)]))]
        let model = model(script)
        await until("asleep") { model.state == .failed(ScreenFailurePage(.asleep)) }
    }

    func testTryAgainWithASavedPasswordGoesThroughFaceIDThenConnects() async {
        let script = Script()
        script.results = [.failure(refused), .success(FakeSession())]
        script.saved = true
        script.unlock = .found(ScreenCredential(account: "studio", password: "saved"))
        let model = model(script)
        await until("the page") { if case .failed = model.state { true } else { false } }
        model.press(.tryAgain)
        await until("connected") { model.state == .connected(screenLocked: false) }
        XCTAssertEqual(script.unlocks, 1)
        XCTAssertEqual(script.passwords, ["first", "saved"])
    }

    /// Board 8 c: a recoverable drop reconnects once, quietly: no Face ID,
    /// the password still in memory, the last picture kept meanwhile.
    func testADropReconnectsOnceQuietlyAndASecondDropShowsThePage() async {
        let script = Script()
        script.results = [.success(FakeSession()), .success(FakeSession())]
        let model = model(script)
        await until("connected") { model.state == .connected(screenLocked: false) }
        let first = model.session
        // Reconnecting lasts only while the attempt runs, and the fake attempt
        // returns at once: it is checked inside the attempt, where it holds,
        // not by polling for it afterwards (which misses it when the main actor
        // runs the attempt before the test's next check).
        var duringReconnect: [ScreenSessionMachine.State] = []
        script.during = { _ in
            XCTAssertNotNil(model.session, "the last picture stays while it reconnects")
            duringReconnect.append(model.state)
        }
        // The end arrives as the back end reports it, through the session.
        first?.start()
        first?.setSound(true)
        script.sessions[0].end(.connectionLost(detail: "x"))
        await until("connected again") { script.opens == 2 && model.state == .connected(screenLocked: false) }
        XCTAssertEqual(duringReconnect, [.reconnecting], "a quiet reconnect, not the page")
        XCTAssertEqual(script.opens, 2)
        XCTAssertEqual(script.unlocks, 0, "no Face ID for the quiet reconnect")
        XCTAssertEqual(script.passwords, ["first", "first"])
        XCTAssertFalse(model.session === first)
        XCTAssertEqual(model.session?.soundOn, true, "a quiet reconnect keeps Mac sound on")

        model.session?.start()
        script.sessions[1].end(.mediaStalled(.silent))
        await until("the page") { model.state == .failed(ScreenFailurePage(.pictureBlocked)) }
        XCTAssertNil(model.session, "the page replaces the picture")
        await until("ended") { script.sessions[1].disconnected == 1 }
        XCTAssertEqual(script.opens, 2, "only one reconnect per session")
    }

    /// C1: a picture too lossy for High Performance reconnects in Standard,
    /// and the visit stays there, Try again included; a silent stall tries
    /// High Performance again; a connect that fell back keeps Standard. The
    /// connecting page says Standard is being tried. Catches: the ladder not
    /// reaching the connector, Try again losing the visit's mode.
    func testALossyStallReconnectsInStandardAndTheVisitStaysThere() async {
        let script = Script()
        script.results = [.success(FakeSession()), .success(FakeSession())]
        script.saved = true
        script.unlock = .found(ScreenCredential(account: "studio", password: "first"))
        let model = model(script)
        await until("connected") { model.state == .connected(screenLocked: false) }
        model.dropped(.mediaStalled(.lossy))
        await until("connected again") { script.opens == 2 && model.state == .connected(screenLocked: false) }
        model.dropped(.mediaStalled(.silent))
        await until("the page") { model.state == .failed(ScreenFailurePage(.pictureBlocked)) }
        script.results = [.failure(refused)]
        model.press(.tryAgain)
        await until("tried again") { script.opens == 3 && model.state == .failed(ScreenFailurePage(.screenSharingOff)) }
        XCTAssertEqual(script.starts, [.highPerformanceFirst, .standard, .standard])
        XCTAssertEqual(script.passwords, ["first", "first", "first"])

        let silent = Script()
        silent.results = [.success(FakeSession()), .success(FakeSession())]
        let other = self.model(silent)
        await until("connected") { other.state == .connected(screenLocked: false) }
        other.dropped(.mediaStalled(.silent))
        await until("connected again") { silent.opens == 2 && other.state == .connected(screenLocked: false) }
        XCTAssertEqual(silent.starts, [.highPerformanceFirst, .highPerformanceFirst])

        let fell = Script()
        fell.results = [.success(FakeSession()), .success(FakeSession())]
        fell.fallBack = 1
        fell.phases = [.authenticating]
        var shown: ScreenSessionMachine.State?
        let third = self.model(fell)
        fell.during = { _ in
            await self.until("the Standard step") { third.state == .connecting(.standard) }
            shown = third.state
        }
        await until("connected") { third.state == .connected(screenLocked: false) }
        XCTAssertEqual(shown, .connecting(.standard))
        fell.during = nil
        third.dropped(.connectionLost(detail: "x"))
        await until("connected again") { fell.opens == 2 && third.state == .connected(screenLocked: false) }
        XCTAssertEqual(fell.starts, [.highPerformanceFirst, .standard])
    }

    /// A fallback whose Standard try fails still leaves the visit in Standard
    /// (Try again starts there), and someone at the Mac is still "Waiting for
    /// the Mac", not "Trying Standard". Catches: the mode set only on success,
    /// every phase mapped to the Standard step.
    func testAFailedStandardTryKeepsTheVisitInStandardAndWaitingForTheMacStays() async {
        let script = Script()
        script.fallBack = 1
        script.phases = [.waitingForRemoteUser]
        script.results = [.failure(ScreenConnectFailure(failures: [.busy(detail: "x"), .timedOut(phase: .preparingDisplays)]))]
        script.saved = true
        script.unlock = .found(ScreenCredential(account: "studio", password: "first"))
        var shown: ScreenSessionMachine.State?
        let model = model(script)
        script.during = { _ in
            await self.until("waiting for the Mac") { model.state == .waitingForMac }
            shown = model.state
        }
        await until("the page") { if case .failed = model.state { true } else { false } }
        XCTAssertEqual(shown, .waitingForMac)
        script.during = nil
        script.results = [.success(FakeSession())]
        model.press(.tryAgain)
        await until("connected") { model.state == .connected(screenLocked: false) }
        XCTAssertEqual(script.starts, [.highPerformanceFirst, .standard])
    }

    /// The iPhone turns only with the picture on screen: the sign-in page a
    /// quiet reconnect asks for stays portrait, though the last picture is kept.
    func testOnlyThePictureLetsTheIPhoneTurn() async {
        let script = Script()
        script.results = [.success(FakeSession()), .success(FakeSession())]
        let model = model(script)
        XCTAssertFalse(model.showsPicture, "connecting")
        await until("connected") { model.state == .connected(screenLocked: false) }
        XCTAssertTrue(model.showsPicture)
        var whileReconnecting: Bool?
        script.during = { prompts in
            whileReconnecting = model.showsPicture
            _ = await prompts.resolve(.credentials(CredentialRequest(context: .remoteDesktop(host: "192.0.2.20"), attempt: 2)))
        }
        model.dropped(.connectionLost(detail: "x"))
        await until("asked again") { model.state == .signingIn(rejected: true) }
        XCTAssertEqual(whileReconnecting, true, "the last picture turns while it reconnects")
        XCTAssertNotNil(model.session, "the last picture is kept behind the page")
        XCTAssertFalse(model.showsPicture, "the sign-in page stays portrait")
        model.press(.done)
    }

    /// An iPad turned while the Mac kept its old display: the quiet reconnect
    /// asks for the display the session wanted, not the one it opened with.
    func testAReconnectAsksForTheDisplayTheSessionLastWanted() async {
        let script = Script()
        script.results = [.success(FakeSession()), .success(FakeSession())]
        let landscape = VirtualDisplayRequest(pointSize: PixelSize(width: 1180, height: 796), scale: 2)
        let portrait = VirtualDisplayRequest(pointSize: PixelSize(width: 1534, height: 2160), scale: 1)
        let model = model(script, display: landscape)
        await until("connected") { model.state == .connected(screenLocked: false) }
        model.session?.onDisplay?(portrait)
        model.dropped(.connectionLost(detail: "the Mac did not apply the display change"))
        XCTAssertEqual(model.state, .reconnecting)
        await until("connected again") { model.state == .connected(screenLocked: false) }
        XCTAssertEqual(script.displays, [landscape, portrait])
    }

    func testTheSessionEndedOnTheMacIsAPageWithConnectAgain() async {
        let script = Script()
        script.results = [.success(FakeSession())]
        let model = model(script)
        await until("connected") { model.state == .connected(screenLocked: false) }
        model.dropped(.remoteClosed(detail: nil))
        XCTAssertEqual(model.state, .failed(ScreenFailurePage(.endedOnMac)))
        XCTAssertEqual(script.opens, 1)
        model.dropped(.userInitiated)
        XCTAssertEqual(model.state, .failed(ScreenFailurePage(.endedOnMac)))
    }

    /// Board 14 c and Q10: back within 60 s resumes the same session.
    func testBackWithinSixtySecondsResumes() async throws {
        let script = Script()
        let session = FakeSession()
        script.results = [.success(session)]
        let model = model(script)
        await until("connected") { model.state == .connected(screenLocked: false) }
        model.scene(active: false)
        XCTAssertEqual(model.state, .suspended)
        await until("suspended") { session.suspended == 1 }
        script.now += .seconds(59)
        model.scene(active: true)
        XCTAssertEqual(model.state, .connected(screenLocked: false))
        await until("resumed") { session.resumed == 1 }
        XCTAssertEqual(script.opens, 1)
        XCTAssertEqual(script.unlocks, 0)
    }

    /// Board 14 c: later than 60 s, the session ends and comes back behind
    /// Face ID; with nothing saved (no passcode) it asks for the password.
    func testBackAfterSixtySecondsReconnectsBehindFaceID() async {
        let script = Script()
        let session = FakeSession()
        script.results = [.success(session), .success(FakeSession())]
        script.saved = true
        script.unlock = .found(ScreenCredential(account: "studio", password: "saved"))
        let model = model(script)
        await until("connected") { model.state == .connected(screenLocked: false) }
        model.session?.setSound(true)
        model.scene(active: false)
        script.now += .seconds(180)
        model.scene(active: true)
        XCTAssertEqual(model.awayFor, 180)
        XCTAssertNil(model.session, "the old session is ended")
        XCTAssertFalse(model.showsPicture, "no picture while it comes back: the iPhone stays portrait")
        await until("disconnected") { session.disconnected == 1 }
        await until("connected again") { model.state == .connected(screenLocked: false) }
        XCTAssertEqual(script.unlocks, 1)
        XCTAssertEqual(script.passwords, ["first", "saved"], "the in-memory password was dropped")
        XCTAssertEqual(model.session?.soundOn, false, "back behind Face ID, maybe elsewhere: Mac sound starts off")

        let none = Script()
        none.results = [.success(FakeSession())]
        let asks = self.model(none)
        await until("connected") { asks.state == .connected(screenLocked: false) }
        asks.scene(active: false)
        none.now += .seconds(61)
        asks.scene(active: true)
        await until("sign in") { asks.state == .signingIn(rejected: false) }
        XCTAssertFalse(asks.holdsPassword, "the in-memory password was dropped")
    }

    /// The 60 s rule holds during a quiet reconnect too: one that connects
    /// while the app is away is suspended at once, and coming back late
    /// (before or after it connects) asks for Face ID.
    func testAwayDuringAQuietReconnectIsHeldToTheSixtySecondRule() async {
        for comesBackFirst in [false, true] {
            let script = Script()
            script.results = [.success(FakeSession()), .success(FakeSession()), .success(FakeSession())]
            script.saved = true
            script.unlock = .found(ScreenCredential(account: "studio", password: "saved"))
            let model = model(script)
            await until("connected") { model.state == .connected(screenLocked: false) }
            model.dropped(.connectionLost(detail: "x"))
            model.scene(active: false)
            if comesBackFirst {
                script.now += .seconds(90)
                model.scene(active: true)
            } else {
                await until("suspended when it connects") { model.state == .suspended }
                await until("suspended") { script.sessions[1].suspended == 1 }
                script.now += .seconds(90)
                model.scene(active: true)
            }
            await until("Face ID, then connected") { script.unlocks == 1 && model.state == .connected(screenLocked: false) }
            XCTAssertEqual(script.opens, 3, "\(comesBackFirst)")
            XCTAssertEqual(script.passwords.last, "saved")
        }
    }

    /// Back 90 s into a quiet reconnect, then away again while it connects:
    /// the 90 s are still owed, once. Back soon, the screen must not show
    /// without Face ID; back late, Face ID must not be asked twice.
    func testLeavingAgainDuringAQuietReconnectStillOwesOneFaceID() async {
        for awayAgain in [5.0, 205] {
            let script = Script()
            script.results = (0..<4).map { _ in .success(FakeSession()) }
            script.saved = true
            script.unlock = .found(ScreenCredential(account: "studio", password: "saved"))
            let model = model(script)
            await until("connected") { model.state == .connected(screenLocked: false) }
            model.dropped(.connectionLost(detail: "x"))
            model.scene(active: false)
            script.now += .seconds(90)
            model.scene(active: true)
            script.now += .seconds(5)
            model.scene(active: false)
            await until("suspended when it connects") { model.state == .suspended }
            script.now += .seconds(awayAgain)
            model.scene(active: true)
            await until("Face ID, then connected") { script.unlocks >= 1 && model.state == .connected(screenLocked: false) }
            await settle()
            XCTAssertEqual(script.unlocks, 1, "away again \(awayAgain) s")
            XCTAssertEqual(script.opens, 3, "away again \(awayAgain) s")
        }
    }

    /// Leaving while the first attempt connects counts too: the session that
    /// connects meanwhile is suspended, and back after 60 s asks for Face ID.
    func testAwayDuringTheFirstConnectIsHeldToTheSixtySecondRule() async {
        let script = Script()
        script.results = [.success(FakeSession()), .success(FakeSession())]
        script.saved = true
        script.unlock = .found(ScreenCredential(account: "studio", password: "saved"))
        let model = model(script)
        model.scene(active: false)
        await until("suspended when it connects") { model.state == .suspended }
        script.now += .seconds(600)
        model.scene(active: true)
        await until("Face ID, then connected") { script.unlocks == 1 && model.state == .connected(screenLocked: false) }
        XCTAssertEqual(script.opens, 2)
    }

    /// A password typed after a late return shows the person is there: the
    /// session it opens is not dropped at once for Face ID.
    func testAPasswordTypedAfterALateReturnIsNotFollowedByFaceID() async {
        let script = Script()
        script.results = [.success(FakeSession()), .success(FakeSession()), .success(FakeSession())]
        let model = model(script)
        await until("connected") { model.state == .connected(screenLocked: false) }
        script.during = { prompts in
            guard script.opens == 2 else { return }
            _ = await prompts.resolve(.credentials(CredentialRequest(context: .remoteDesktop(host: "192.0.2.20"), attempt: 2)))
        }
        model.dropped(.connectionLost(detail: "x"))
        model.scene(active: false)
        script.now += .seconds(90)
        model.scene(active: true)
        await until("asked again") { model.state == .signingIn(rejected: true) }
        model.signIn(ScreenSignInAnswer(credential: ScreenCredential(account: "studio", password: "new"), remember: false))
        await until("connected") { model.state == .connected(screenLocked: false) }
        await settle()
        XCTAssertEqual(model.state, .connected(screenLocked: false), "dropped right after the password was typed")
        XCTAssertEqual(script.opens, 2)
    }

    /// Board 7 a: the typed password is saved (or the old one forgotten)
    /// only once the Mac takes it; a rejected or failed one changes nothing.
    func testTheTypedPasswordIsKeptOnlyWhenTheMacTakesIt() async {
        let script = Script()
        script.results = [.success(FakeSession())]
        script.during = { prompts in
            _ = await prompts.resolve(.credentials(CredentialRequest(context: .remoteDesktop(host: "192.0.2.20"), attempt: 2)))
        }
        let model = model(script, password: "typo", remember: true)
        await until("asked again") { model.state == .signingIn(rejected: true) }
        XCTAssertEqual(model.account, "studio", "the account stays filled in")
        XCTAssertTrue(script.kept.isEmpty, "the typo is not saved")
        let second = ScreenSignInAnswer(credential: ScreenCredential(account: "studio", password: "second"), remember: true)
        model.signIn(second)
        await until("connected") { model.state == .connected(screenLocked: false) }
        XCTAssertEqual(script.kept, [second])

        for remember in [true, false] {
            let failing = Script()
            failing.results = [.failure(refused)]
            let page = self.model(failing, remember: remember)
            await until("the page") { if case .failed = page.state { true } else { false } }
            XCTAssertTrue(failing.kept.isEmpty, "a failed attempt neither saves nor forgets (remember \(remember))")
        }
    }

    /// A Remember the Keychain refused is said on the session; it was silent
    /// after the merge, and the next time the password was simply asked again.
    func testARememberTheKeychainRefusedIsSaidOnTheSession() async {
        for result in [ScreenCredentialSave.failed(-25_300), .noPasscode, .saved] {
            let script = Script()
            script.results = [.success(FakeSession())]
            script.keepResult = result
            let model = model(script, remember: true)
            await until("connected") { model.state == .connected(screenLocked: false) }
            let notice = model.notSaved?.notice(device: "iPad")
            if result == .saved {
                XCTAssertNil(notice)
            } else {
                XCTAssertTrue(notice?.contains("iPad") == true, "\(result): \(notice ?? "nothing said")")
            }
        }
    }

    func testFaceIDCancelledOnTheWayBackClosesThePage() async {
        let script = Script()
        script.results = [.success(FakeSession())]
        script.unlock = .cancelled
        let model = model(script)
        await until("connected") { model.state == .connected(screenLocked: false) }
        model.scene(active: false)
        script.now += .seconds(90)
        model.scene(active: true)
        await until("closed") { model.state == .idle(faceIDCancelled: true) }
    }

    /// Board 7 a: the Mac asks again; the sign-in page shows the error and
    /// its answer goes to the same attempt.
    func testARejectedPasswordIsAskedForAgainOnTheSignInPage() async {
        let script = Script()
        script.results = [.success(FakeSession())]
        var answer: PromptResponse?
        script.during = { prompts in
            answer = await prompts.resolve(.credentials(CredentialRequest(context: .remoteDesktop(host: "192.0.2.20"), attempt: 2)))
        }
        let model = model(script)
        await until("asked again") { model.state == .signingIn(rejected: true) }
        model.signIn(ScreenSignInAnswer(credential: ScreenCredential(account: "studio", password: "second"), remember: false))
        await until("connected") { model.state == .connected(screenLocked: false) }
        XCTAssertEqual(answer, .credentials(username: "studio", password: "second"))
        XCTAssertEqual(script.opens, 1)
    }

    /// Done while the Mac is asking: the pending question is answered with
    /// cancel, so the attempt ends.
    func testDoneWhileAskingCancelsThePendingQuestion() async {
        let script = Script()
        var answer: PromptResponse?
        script.during = { prompts in
            answer = await prompts.resolve(.credentials(CredentialRequest(context: .remoteDesktop(host: "192.0.2.20"), attempt: 2)))
        }
        let model = model(script)
        await until("asked again") { model.state == .signingIn(rejected: true) }
        model.press(.done)
        XCTAssertEqual(model.state, .idle(faceIDCancelled: false))
        await until("answered") { answer == .cancel }
    }

    private static func find<V: UIView>(_ type: V.Type, in view: UIView) -> V? {
        if let match = view as? V { return match }
        for child in view.subviews { if let match = find(type, in: child) { return match } }
        return nil
    }

    /// The Mac asks for the password again and waits for the answer.
    private final class AskingBackend: RemoteDesktopBackend, @unchecked Sendable {
        let asked = OSAllocatedUnfairLock(initialState: false)
        let answer = OSAllocatedUnfairLock<PromptResponse?>(initialState: nil)
        var descriptor: BackendDescriptor { AppleScreenSharingBackend().descriptor }
        func connect(_ request: ConnectionRequest) async throws(ConnectionFailure) -> any RemoteSession {
            asked.withLock { $0 = true }
            let response = await request.prompts.resolve(.credentials(CredentialRequest(context: .remoteDesktop(host: "192.0.2.20"), attempt: 2)))
            answer.withLock { $0 = response }
            throw .cancelled
        }
    }

    /// The page can go without Done: a pairing link presents instead, or a
    /// second offer replaces it. The attempt must end with it, or the Mac's
    /// question waits forever, holding the password and the connection.
    func testThePageGoingWithoutDoneEndsTheAttempt() async throws {
        let backend = AskingBackend()
        let open = ScreenOpen(name: "Mac", hosts: ["192.0.2.20"], credential: ScreenCredential(account: "studio", password: "first"),
                              store: MemoryScreenCredentialStore(), connector: ScreenConnector(backend: backend))
        var closed = 0
        let scene = UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }.first
        let window = scene.map { UIWindow(windowScene: $0) } ?? UIWindow(frame: .zero)
        window.frame = CGRect(x: 0, y: 0, width: 390, height: 844)
        window.rootViewController = UIHostingController(rootView: ScreenConnectView(open: open) { closed += 1 })
        window.makeKeyAndVisible()
        defer { window.isHidden = true }
        func wait(_ what: String, _ done: () -> Bool) async throws {
            for _ in 0..<500 where !done() { try await Task.sleep(for: .milliseconds(10)) }
            XCTAssertTrue(done(), what)
        }
        try await wait("the Mac asks") { backend.asked.withLock { $0 } }
        // Moving to the sign-in page is not the page going: once it shows,
        // and the work queued with it has run, the question still waits.
        await pump("the sign-in page") { window.layoutIfNeeded(); return Self.find(UITextField.self, in: window) != nil }
        await pumpPastQueuedWork { window.layoutIfNeeded() }
        XCTAssertNil(backend.answer.withLock { $0 })
        XCTAssertEqual(closed, 0)

        window.rootViewController = UIHostingController(rootView: EmptyView())
        try await wait("the question is answered") { backend.answer.withLock { $0 } != nil }
        XCTAssertEqual(backend.answer.withLock { $0 }, .cancel)
    }

    func testDoneEndsTheSession() async {
        let script = Script()
        let session = FakeSession()
        script.results = [.success(session)]
        let model = model(script)
        await until("connected") { model.state == .connected(screenLocked: false) }
        model.press(.done)
        XCTAssertEqual(model.state, .idle(faceIDCancelled: false))
        await until("disconnected") { session.disconnected == 1 }
    }
}
#endif
