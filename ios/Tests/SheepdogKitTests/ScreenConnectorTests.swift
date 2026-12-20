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
    /// A back end that fails each attempt as scripted and records requests.
    private final class ScriptedBackend: RemoteDesktopBackend, @unchecked Sendable {
        let lock = OSAllocatedUnfairLock(initialState: (requests: [SessionOptions](), hosts: [String](), answers: [PromptResponse]()))
        var failures: [ConnectionFailure]
        var prompts: [SessionPrompt] = []
        init(failures: [ConnectionFailure], prompts: [SessionPrompt] = []) {
            self.failures = failures
            self.prompts = prompts
        }
        var descriptor: BackendDescriptor { AppleScreenSharingBackend().descriptor }
        func connect(_ request: ConnectionRequest) async throws(ConnectionFailure) -> any RemoteSession {
            var answers: [PromptResponse] = []
            for prompt in prompts { answers.append(await request.prompts.resolve(prompt)) }
            let index = lock.withLock { state in
                state.requests.append(request.options)
                state.hosts.append(request.transport.peer.host)
                state.answers += answers
                return state.hosts.count - 1
            }
            throw failures[min(index, failures.count - 1)]
        }
    }

    private let prompts = ScreenPrompts(account: "studio", password: "pw", ask: { _ in .cancel })

    private func run(_ backend: ScriptedBackend, hosts: [String]) async -> [ConnectionFailure] {
        let connector = ScreenConnector(backend: backend)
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
        let backend = ScriptedBackend(failures: [.modeUnavailable(mode: .highPerformance, reason: .mediaBlocked)])
        let failures = await run(backend, hosts: ["192.0.2.20", "100.64.0.9"])
        XCTAssertEqual(failures, [.modeUnavailable(mode: .highPerformance, reason: .mediaBlocked)])
        XCTAssertEqual(backend.lock.withLock { $0.hosts }, ["192.0.2.20"])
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
