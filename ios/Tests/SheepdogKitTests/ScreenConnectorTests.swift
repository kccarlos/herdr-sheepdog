#if os(iOS)
import AppleScreenSharing
import os
import RemoteDesktopCore
import XCTest
@testable import Sheepdog
@testable import SheepdogKit

/// How the app asks for a session (design PR 3): High Performance only,
/// named "Sheepdog" on the Mac, each address in turn, prompts answered from
/// memory once, and a log line with no secrets.
final class ScreenConnectorTests: XCTestCase {
    /// A back end that fails each attempt as scripted (nil: connects) and
    /// records requests, and the connector's log lines in the same order.
    private final class ScriptedBackend: RemoteDesktopBackend, @unchecked Sendable {
        let lock = OSAllocatedUnfairLock(initialState: (requests: [SessionOptions](), hosts: [String](), answers: [PromptResponse](), order: [String]()))
        var failures: [ConnectionFailure?]
        var prompts: [SessionPrompt] = []
        /// The first attempt's questions instead of `prompts` (a rejected password there).
        var firstPrompts: [SessionPrompt]?
        /// Cancels the connecting task as the attempt fails (Cancel pressed meanwhile).
        var cancelOnFailure = false
        init(failures: [ConnectionFailure?], prompts: [SessionPrompt] = []) {
            self.failures = failures
            self.prompts = prompts
        }
        var descriptor: BackendDescriptor { AppleScreenSharingBackend().descriptor }
        func connect(_ request: ConnectionRequest) async throws(ConnectionFailure) -> any RemoteSession {
            var answers: [PromptResponse] = []
            let first = lock.withLock { $0.hosts.isEmpty }
            for prompt in (first ? firstPrompts : nil) ?? prompts { answers.append(await request.prompts.resolve(prompt)) }
            let index = lock.withLock { state in
                state.requests.append(request.options)
                state.hosts.append(request.transport.peer.host)
                state.answers += answers
                state.order.append(request.options.mode == .automatic ? "connect automatic" : "connect \(request.options.mode == .require(.standard) ? "standard" : "other")")
                return state.hosts.count - 1
            }
            guard let failure = failures[min(index, failures.count - 1)] else { return StubSession() }
            if cancelOnFailure { withUnsafeCurrentTask { $0?.cancel() } }
            throw failure
        }
        func log(_ line: String) { lock.withLock { $0.order.append(line) } }
    }

    private final class StubSession: RemoteSession, @unchecked Sendable {
        final class Sink: InputSink, @unchecked Sendable { func send(_ event: InputEvent) {} }
        var info: RemoteDesktopCore.SessionInfo {
            RemoteDesktopCore.SessionInfo(backendID: "stub", mode: .standard, remoteName: "Mac", securityDescription: "SRP",
                                          isTunnelled: false, isEncrypted: true, isServerAuthenticated: true)
        }
        var state: RemoteDesktopCore.SessionState { .connected }
        var layout: DesktopLayout { DesktopLayout(generation: 1, displays: []) }
        var capabilities: SessionCapabilities { SessionCapabilities() }
        func events() -> AsyncStream<RemoteDesktopCore.SessionEvent> { AsyncStream { _ in } }
        func frames(for display: DisplayID) -> FrameMailbox { FrameMailbox() }
        func cursor() -> AsyncStream<CursorState> { AsyncStream { _ in } }
        var input: any InputSink { Sink() }
        func suspend() async {}
        func resume() async {}
        func disconnect() async {}
    }

    private let prompts = ScreenPrompts(account: "studio", password: "pw", ask: { _ in .cancel })

    private func run(_ backend: ScriptedBackend, hosts: [String]) async -> [ConnectionFailure] {
        let connector = ScreenConnector(backend: backend, log: backend.log)
        do {
            _ = try await connector.connect(hosts: hosts, displays: [], prompts: prompts)
            XCTFail("the scripted back end never connects")
            return []
        } catch let error as ScreenConnectFailure {
            return error.failures
        } catch {
            XCTFail("\(error)")
            return []
        }
    }

    /// High Performance where it works (`.automatic`, sized for the pane),
    /// else Standard on the Mac's own displays; SRP and encryption both times.
    func testHighPerformanceFirstThenStandardNamedSheepdog() {
        let display = VirtualDisplayRequest(pointSize: PixelSize(width: 780, height: 1526), scale: 1)
        let standard = ScreenConnector.options(start: .standard, displays: [display])
        XCTAssertEqual(standard.mode, .require(.standard))
        XCTAssertEqual(standard.displays, .physical(.all))
        XCTAssertTrue(standard.requiresServerAuthentication && standard.requiresEncryption)
        let options = ScreenConnector.options(start: .highPerformanceFirst, displays: [display])
        XCTAssertEqual(options.mode, .automatic)
        XCTAssertEqual(options.displays, .virtual([display]))
        XCTAssertEqual(options.clientName, "Sheepdog")
        XCTAssertFalse(options.wantsAudio)
        XCTAssertTrue(options.wantsClipboard, "the Mac says when its clipboard changes; content moves only on a tap")
        XCTAssertTrue(options.requiresServerAuthentication)
        XCTAssertTrue(options.requiresEncryption)
        XCTAssertEqual(ScreenConnector.options(displays: []).displays, .physical(.all))
        XCTAssertEqual(ScreenConnector.appleBackend.viewerName, "Sheepdog")
    }

    func testEveryAddressIsTriedWhileTheMacCannotBeReached() async {
        let backend = ScriptedBackend(failures: [.timedOut(phase: .reachingHost), .unreachable(host: "", detail: String(describing: POSIXErrorCode.EHOSTUNREACH))])
        let failures = await run(backend, hosts: ["192.0.2.20", "100.64.0.9"])
        XCTAssertEqual(failures.count, 2)
        XCTAssertEqual(backend.lock.withLock { $0.hosts }, ["192.0.2.20", "100.64.0.9"])
        // The request actually sent, SRP and encryption required included.
        let sent = ScreenConnector.options(displays: [])
        XCTAssertEqual(backend.lock.withLock { $0.requests }, [sent, sent])
    }

    /// Past reaching the Mac, another address would only repeat the answer
    /// (and a wrong password would count twice).
    func testAFailureAfterReachingTheMacStopsThere() async {
        let backend = ScriptedBackend(failures: [.permissionDenied(detail: nil)])
        let failures = await run(backend, hosts: ["192.0.2.20", "100.64.0.9"])
        XCTAssertEqual(failures, [.permissionDenied(detail: nil)])
        XCTAssertEqual(backend.lock.withLock { $0.hosts }, ["192.0.2.20"])
    }

    /// High Performance's picture blocked: Standard on the same address at
    /// once, answered from memory, with the cause logged before it. Catches:
    /// no fallback, a fallback on the next address, one that asks for the
    /// password, a log without the cause or after the Standard attempt.
    func testABlockedPictureIsShownInStandardOnTheSameAddressWithoutAskingAgain() async throws {
        let first = SessionPrompt.credentials(CredentialRequest(context: .remoteDesktop(host: "192.0.2.20")))
        let backend = ScriptedBackend(failures: [.modeUnavailable(mode: .highPerformance, reason: .mediaBlocked), nil], prompts: [first])
        let asked = OSAllocatedUnfairLock(initialState: 0)
        let fellBack = OSAllocatedUnfairLock(initialState: 0)
        let prompts = ScreenPrompts(account: "studio", password: "pw", ask: { _ in asked.withLock { $0 += 1 }; return .cancel })
        let session = try await ScreenConnector(backend: backend, log: backend.log)
            .connect(hosts: ["192.0.2.20", "100.64.0.9"], displays: [], prompts: prompts, onFallback: { fellBack.withLock { $0 += 1 } })
        XCTAssertEqual(session.info.mode, .standard)
        let state = backend.lock.withLock { $0 }
        XCTAssertEqual(state.requests.map(\.mode), [.automatic, .require(.standard)])
        XCTAssertEqual(state.hosts, ["192.0.2.20", "192.0.2.20"])
        XCTAssertEqual(state.order, ["connect automatic", "screen fallback standard after=modeUnavailable(mediaBlocked)", "connect standard"])
        XCTAssertEqual(state.answers, [.credentials(username: "studio", password: "pw"), .credentials(username: "studio", password: "pw")])
        XCTAssertEqual(asked.withLock { $0 }, 0)
        XCTAssertEqual(fellBack.withLock { $0 }, 1)

        // Standard failing too: both failures, and its own page decides.
        let both = ScriptedBackend(failures: [.busy(detail: "another viewer"), .timedOut(phase: .preparingDisplays)])
        let failures = await run(both, hosts: ["192.0.2.20", "100.64.0.9"])
        XCTAssertEqual(failures, [.busy(detail: "another viewer"), .timedOut(phase: .preparingDisplays)])
        XCTAssertEqual(both.lock.withLock { $0.order[1] }, "screen fallback standard after=busy")
        XCTAssertEqual(ScreenFailurePage(failures: failures, daemonReachable: true)?.detail, "timedOut(preparingDisplays)")
    }

    /// Catches: Cancel, pressed while High Performance was failing, starting a
    /// fresh Standard sign-in.
    func testCancelWhileHighPerformanceFailsTriesNoStandard() async {
        let backend = ScriptedBackend(failures: [.modeUnavailable(mode: .highPerformance, reason: .mediaBlocked), nil])
        backend.cancelOnFailure = true
        let failures = await run(backend, hosts: ["192.0.2.20"])
        XCTAssertEqual(failures, [.modeUnavailable(mode: .highPerformance, reason: .mediaBlocked)])
        XCTAssertEqual(backend.lock.withLock { $0.order }, ["connect automatic"])
    }

    /// The password typed again during the High Performance attempt (the
    /// first was rejected) is the one the Standard try sends, through the
    /// connector. Catches the old password sent, or the person asked twice.
    func testARetypedPasswordIsTheOneStandardSends() async throws {
        let host = CredentialRequest(context: .remoteDesktop(host: "192.0.2.20"))
        let backend = ScriptedBackend(failures: [.modeUnavailable(mode: .highPerformance, reason: .mediaBlocked), nil], prompts: [.credentials(host)])
        backend.firstPrompts = [.credentials(host), .credentials(CredentialRequest(context: .remoteDesktop(host: "192.0.2.20"), attempt: 2))]
        let asked = OSAllocatedUnfairLock(initialState: 0)
        let prompts = ScreenPrompts(account: "studio", password: "pw", ask: { _ in
            asked.withLock { $0 += 1 }
            return .credentials(username: "studio", password: "new")
        })
        _ = try await ScreenConnector(backend: backend, log: backend.log).connect(hosts: ["192.0.2.20"], displays: [], prompts: prompts)
        XCTAssertEqual(backend.lock.withLock { $0.answers }, [.credentials(username: "studio", password: "pw"), .credentials(username: "studio", password: "new"),
                                                              .credentials(username: "studio", password: "new")])
        XCTAssertEqual(asked.withLock { $0 }, 1, "asked once, during High Performance")
        XCTAssertFalse(String(describing: prompts).contains("new"))
    }

    /// A refusal is the Mac's answer (Screen Sharing off): another address
    /// would wait out its own timeout only to refuse again.
    func testARefusalStopsThere() async {
        let refused = ConnectionFailure.unreachable(host: "", detail: ScreenFailurePage.refusedDetail)
        let backend = ScriptedBackend(failures: [refused])
        let failures = await run(backend, hosts: ["192.0.2.20", "100.64.0.9"])
        XCTAssertEqual(failures, [refused])
        XCTAssertEqual(backend.lock.withLock { $0.hosts }, ["192.0.2.20"])
    }

    /// The first credential request is answered from memory, a second one
    /// (rejected) goes to the person, and nothing SSH-shaped is answered.
    func testPromptsAnswerOnceFromMemory() async {
        let asked = OSAllocatedUnfairLock(initialState: [SessionPrompt]())
        let handler = ScreenPrompts(account: "studio", password: "pw", ask: { prompt in
            asked.withLock { $0.append(prompt) }
            return .sessionChoice(.askToShareConsole)
        })
        let first = SessionPrompt.credentials(CredentialRequest(context: .remoteDesktop(host: "192.0.2.20")))
        let second = SessionPrompt.credentials(CredentialRequest(context: .remoteDesktop(host: "192.0.2.20"), attempt: 2))
        let select = SessionPrompt.sessionSelect(SessionSelectRequest(consoleUser: "someone"))
        let firstAnswer = await handler.resolve(first)
        XCTAssertEqual(firstAnswer, .credentials(username: "studio", password: "pw"))
        _ = await handler.resolve(second)
        _ = await handler.resolve(select)
        XCTAssertEqual(asked.withLock { $0 }, [second, select])
        let hostKey = await handler.resolve(.hostKey(HostKeyChallenge(host: "h", port: 22, algorithm: "a", fingerprint: "f", status: .unknown)))
        XCTAssertEqual(hostKey, .cancel)
        let passphrase = await handler.resolve(.keyPassphrase(KeyPassphraseRequest(keyName: "k")))
        XCTAssertEqual(passphrase, .cancel)
        XCTAssertFalse(String(describing: handler).contains("pw"))
        XCTAssertFalse(String(reflecting: handler).contains("pw"))
    }

    /// One line per attempt: mode, codec, display, failure and timings.
    /// Never the account, the password, an address or the console user.
    func testTheLogLineHasNoSecrets() {
        let line = ScreenSessionLog.text(
            mode: .highPerformance, codec: "HEVC 4:4:4", display: VirtualDisplayRequest(pointSize: PixelSize(width: 780, height: 1526), scale: 1),
            failure: .unreachable(host: "192.0.2.20", detail: "studio pw 192.0.2.20"),
            phases: [(.reachingHost, .milliseconds(120)), (.authenticating, .milliseconds(340))])
        XCTAssertEqual(line, "screen mode=highPerformance codec=HEVC 4:4:4 display=780x1526@1x failure=unreachable reachingHost=120ms authenticating=340ms")
        for secret in ["studio", "pw", "192.0.2.20"] { XCTAssertFalse(line.contains(secret), secret) }
        let empty = ScreenSessionLog.text(mode: nil, codec: nil, display: nil, failure: nil, phases: [])
        XCTAssertEqual(empty, "screen mode=- codec=- display=- failure=-")
    }

    /// Before a session there are no limits from the Mac yet: the connect-time
    /// request uses the vendored High Performance ones.
    func testTheConnectTimeLimitsAreTheMacsHighPerformanceOnes() {
        let limits = ScreenConnector.highPerformanceLimits
        XCTAssertEqual(limits.maximumVirtualDisplays, 1)
        XCTAssertEqual(limits.minimumPointSize, PixelSize(width: 200, height: 200))
        XCTAssertEqual(limits.minimumHiDPIPointSize, PixelSize(width: 800, height: 600))
        XCTAssertEqual(limits.maximumPixelSize, PixelSize(width: 3840, height: 2160))
        XCTAssertFalse(limits.canSelectPhysicalDisplays)
    }
}
#endif
