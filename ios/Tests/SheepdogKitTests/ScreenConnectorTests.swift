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

    func testTheSessionIsHighPerformanceOnlyAndNamedSheepdog() {
        let display = VirtualDisplayRequest(pointSize: PixelSize(width: 780, height: 1526), scale: 1)
        let options = ScreenConnector.options(displays: [display])
        XCTAssertEqual(options.mode, .require(.highPerformance))
        XCTAssertEqual(options.displays, .virtual([display]))
        XCTAssertEqual(options.clientName, "Sheepdog")
        XCTAssertFalse(options.wantsAudio)
        XCTAssertFalse(options.wantsClipboard)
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

    /// One line per session: mode, codec, display, failure, timings, probe.
    /// Never the account, the password, an address or the console user.
    func testTheLogLineHasNoSecrets() {
        let line = ScreenSessionLog.text(
            mode: .highPerformance, codec: "HEVC 4:4:4", display: VirtualDisplayRequest(pointSize: PixelSize(width: 780, height: 1526), scale: 1),
            failure: .unreachable(host: "192.0.2.20", detail: "studio pw 192.0.2.20"),
            phases: [(.reachingHost, .milliseconds(120)), (.authenticating, .milliseconds(340))], probe: "available")
        XCTAssertEqual(line, "screen mode=highPerformance codec=HEVC 4:4:4 display=780x1526@1x failure=unreachable reachingHost=120ms authenticating=340ms probe=available")
        for secret in ["studio", "pw", "192.0.2.20"] { XCTAssertFalse(line.contains(secret), secret) }
        let empty = ScreenSessionLog.text(mode: nil, codec: nil, display: nil, failure: nil, phases: [], probe: nil)
        XCTAssertEqual(empty, "screen mode=- codec=- display=- failure=- probe=-")
    }

    /// The paired computer's addresses become hosts, the one in use first
    /// and each once (PR 1), and the pane's display is the one requested
    /// (PR 4).
    func testAPairedComputerIsAskedOnItsHostsWithThePanesDisplay() async {
        let backend = ScriptedBackend(failures: [.timedOut(phase: .reachingHost)])
        let display = VirtualDisplayRequest(pointSize: PixelSize(width: 780, height: 1526), scale: 1)
        do {
            _ = try await ScreenConnector(backend: backend).connect(
                addresses: ["192.0.2.20:7777", "100.64.0.9:7777", "192.0.2.20:8443"], addressInUse: "100.64.0.9:7777",
                display: display, prompts: prompts)
            XCTFail("the scripted back end never connects")
        } catch {
            XCTAssertTrue(error is ScreenConnectFailure)
        }
        XCTAssertEqual(backend.lock.withLock { $0.hosts }, ["100.64.0.9", "192.0.2.20"])
        XCTAssertEqual(backend.lock.withLock { $0.requests.map(\.displays) }, [.virtual([display]), .virtual([display])])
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
