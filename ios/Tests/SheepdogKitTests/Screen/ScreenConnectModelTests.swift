#if os(iOS)
import RemoteDesktopCore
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
        var info: RemoteDesktopCore.SessionInfo {
            RemoteDesktopCore.SessionInfo(backendID: "fake", mode: .highPerformance, remoteName: "Mac", securityDescription: "SRP",
                                          isTunnelled: false, isEncrypted: true, isServerAuthenticated: true)
        }
        var state: RemoteDesktopCore.SessionState { .connected }
        var layout: DesktopLayout { DesktopLayout(generation: 1, displays: []) }
        var capabilities: SessionCapabilities { SessionCapabilities() }
        func events() -> AsyncStream<RemoteDesktopCore.SessionEvent> { AsyncStream { _ in } }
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
        /// Runs inside an attempt before its result, as the back end asks.
        var during: (@MainActor (ScreenPrompts) async -> Void)?
    }

    private func model(_ script: Script, password: String = "first", display: VirtualDisplayRequest? = nil) -> ScreenConnectModel {
        let connection = ScreenConnection(
            open: { display, prompts, _ in
                script.opens += 1
                script.displays.append(display)
                script.passwords.append(prompts.password)
                await script.during?(prompts)
                guard !script.results.isEmpty else { throw ScreenConnectFailure(failures: [.cancelled]) }
                return try script.results.removeFirst().get()
            },
            unlock: { script.unlocks += 1; return script.unlock },
            passwordSaved: { script.saved },
            daemonReachable: { script.daemonReachable },
            makeSession: { ScreenSessionModel(session: $0, connectedWith: $1, deviceScale: 2) })
        return ScreenConnectModel(credential: ScreenCredential(account: "studio", password: password), display: display, connection: connection)
    }

    private func until(_ what: String, _ done: () -> Bool) async {
        for _ in 0..<2000 where !done() { await Task.yield() }
        XCTAssertTrue(done(), what)
    }

    private let refused = ScreenConnectFailure(failures: [.unreachable(host: "192.0.2.20", detail: ScreenFailurePage.refusedDetail)])

    func testARefusedConnectionShowsScreenSharingIsOffAndForgetsThePassword() async {
        let script = Script()
        script.results = [.failure(refused)]
        let model = model(script)
        await until("the page") { model.state == .failed(ScreenFailurePage(.screenSharingOff)) }
        XCTAssertNil(model.session)
        // Try again with nothing saved asks for the password again (it was dropped).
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
        script.during = { _ in XCTAssertNotNil(model.session, "the last picture stays while it reconnects") }
        model.dropped(.connectionLost(detail: "x"))
        XCTAssertEqual(model.state, .reconnecting)
        await until("connected again") { model.state == .connected(screenLocked: false) }
        XCTAssertEqual(script.opens, 2)
        XCTAssertEqual(script.unlocks, 0, "no Face ID for the quiet reconnect")
        XCTAssertEqual(script.passwords, ["first", "first"])
        XCTAssertFalse(model.session === first)

        model.dropped(.mediaStalled(.silent))
        XCTAssertEqual(model.state, .failed(ScreenFailurePage(.pictureBlocked)))
        XCTAssertEqual(script.opens, 2, "only one reconnect per session")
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
        let left = Date(timeIntervalSince1970: 1_800_000_000)
        model.scene(active: false, now: left)
        XCTAssertEqual(model.state, .suspended)
        await until("suspended") { session.suspended == 1 }
        model.scene(active: true, now: left.addingTimeInterval(59))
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
        let left = Date(timeIntervalSince1970: 1_800_000_000)
        model.scene(active: false, now: left)
        model.scene(active: true, now: left.addingTimeInterval(180))
        XCTAssertEqual(model.awayFor, 180)
        XCTAssertNil(model.session, "the old session is ended")
        await until("disconnected") { session.disconnected == 1 }
        await until("connected again") { model.state == .connected(screenLocked: false) }
        XCTAssertEqual(script.unlocks, 1)
        XCTAssertEqual(script.passwords, ["first", "saved"], "the in-memory password was dropped")

        let none = Script()
        none.results = [.success(FakeSession())]
        let asks = self.model(none)
        await until("connected") { asks.state == .connected(screenLocked: false) }
        asks.scene(active: false, now: left)
        asks.scene(active: true, now: left.addingTimeInterval(61))
        await until("sign in") { asks.state == .signingIn(rejected: false) }
    }

    func testFaceIDCancelledOnTheWayBackClosesThePage() async {
        let script = Script()
        script.results = [.success(FakeSession())]
        script.unlock = .cancelled
        let model = model(script)
        await until("connected") { model.state == .connected(screenLocked: false) }
        let left = Date(timeIntervalSince1970: 1_800_000_000)
        model.scene(active: false, now: left)
        model.scene(active: true, now: left.addingTimeInterval(90))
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
        model.signIn(ScreenCredential(account: "studio", password: "second"))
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
