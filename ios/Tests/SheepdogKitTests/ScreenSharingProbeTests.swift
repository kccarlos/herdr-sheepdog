#if os(iOS)
import AppleScreenSharing
import Network
import RemoteDesktopCore
import XCTest
@testable import Sheepdog
@testable import SheepdogKit

/// The probe that finds a Mac's Screen Sharing without the daemon
/// (`ScreenSharingProbe`): it connects to port 5900, reads the twelve bytes
/// the server opens with, never writes, and closes. Apple's server opens with
/// "RFB 003.889"; anything else is not a Mac's Screen Sharing.
final class ScreenSharingProbeTests: XCTestCase {
    private let probe = ScreenSharingProbe(timeout: .seconds(2))

    func testAppleBannerIsAMacWithScreenSharing() async throws {
        let server = try await FakeRFBServer(greeting: Data("RFB 003.889\n".utf8))
        let result = await probe.check(host: "127.0.0.1", port: server.port)
        XCTAssertEqual(result, .available)
        try await Task.sleep(for: .milliseconds(200))
        XCTAssertEqual(server.bytesReceived, 0, "the probe must write nothing to the Mac")
        XCTAssertEqual(server.connections, 1)
    }

    func testAnotherRFBServerIsNotAMac() async throws {
        let server = try await FakeRFBServer(greeting: Data("RFB 003.008\n".utf8))
        let result = await probe.check(host: "127.0.0.1", port: server.port)
        XCTAssertEqual(result, .notAMac)
        XCTAssertEqual(server.bytesReceived, 0)
    }

    func testGarbageIsNotAMac() async throws {
        let server = try await FakeRFBServer(greeting: Data("SSH-2.0-OpenSSH_9.6\r\n".utf8))
        let result = await probe.check(host: "127.0.0.1", port: server.port)
        XCTAssertEqual(result, .notAMac)
    }

    /// A server that answers short and hangs up is not a Mac either.
    func testAShortBannerThenCloseIsNotAMac() async throws {
        let server = try await FakeRFBServer(greeting: Data("RFB 003".utf8), closeAfterGreeting: true)
        let result = await probe.check(host: "127.0.0.1", port: server.port)
        XCTAssertEqual(result, .notAMac)
    }

    /// Something accepts on 5900 but never speaks: the read has its own
    /// timeout, and the stream is closed after it.
    func testASilentServerTimesOutAsNotAMac() async throws {
        let server = try await FakeRFBServer(greeting: nil)
        let start = ContinuousClock.now
        let result = await ScreenSharingProbe(timeout: .milliseconds(500)).check(host: "127.0.0.1", port: server.port)
        XCTAssertEqual(result, .notAMac)
        XCTAssertLessThan(ContinuousClock.now - start, .seconds(3))
    }

    /// Nothing listens (Screen Sharing off, or a computer that has none): the
    /// computer answered, with a refusal. This pins the vendored transport's
    /// `unreachable(detail:)` text for ECONNREFUSED.
    func testAClosedPortIsNotAMac() async throws {
        let server = try await FakeRFBServer(greeting: nil)
        let port = server.port
        server.listener.cancel()
        try await Task.sleep(for: .milliseconds(200))
        let result = await probe.check(host: "127.0.0.1", port: port)
        XCTAssertEqual(result, .notAMac)
    }

    /// Opt-in, against a real Mac: set SHEEPDOG_SCREEN_PROBE_HOST (as
    /// TEST_RUNNER_SHEEPDOG_SCREEN_PROBE_HOST for xcodebuild) to its LAN or
    /// Tailscale address. Skipped otherwise, and in CI. The host is never
    /// printed.
    func testARealMacAnswersWhenAsked() async throws {
        guard let host = ProcessInfo.processInfo.environment["SHEEPDOG_SCREEN_PROBE_HOST"], !host.isEmpty else {
            throw XCTSkip("set SHEEPDOG_SCREEN_PROBE_HOST to probe a real Mac")
        }
        let result = await ScreenSharingProbe().check(host: host)
        XCTAssertEqual(result, .available, "a real Mac with Screen Sharing on answered \(result)")
    }

    func testTransportFailuresMapToWhatTheUserCanFix() {
        XCTAssertEqual(ScreenSharingProbe.result(for: TransportError.localNetworkDenied), .localNetworkDenied)
        XCTAssertEqual(ScreenSharingProbe.result(for: TransportError.timedOut), .unreachable)
        XCTAssertEqual(ScreenSharingProbe.result(for: TransportError.unreachable(detail: String(describing: POSIXErrorCode.EHOSTUNREACH))), .unreachable)
        XCTAssertEqual(ScreenSharingProbe.result(for: TransportError.unreachable(detail: String(describing: POSIXErrorCode.ECONNREFUSED))), .notAMac)
        XCTAssertEqual(ScreenSharingProbe.result(for: ARDError.transport(.localNetworkDenied)), .localNetworkDenied)
        XCTAssertEqual(ScreenSharingProbe.result(for: ARDError.otherProtocol("RFB 003.008")), .notAMac)
    }

    /// Several addresses: the first that is a Mac wins; an answer from the
    /// computer beats "unreachable" on another address.
    func testOverSeveralHostsAMacAnswerWins() async throws {
        let mac = try await FakeRFBServer(greeting: Data("RFB 003.889\n".utf8))
        let results: [String: ScreenSharingResult] = ["a": .unreachable, "b": .notAMac, "c": .available]
        let pick = { (hosts: [String]) in ScreenSharingProbe.combine(hosts.map { results[$0]! }) }
        XCTAssertEqual(pick(["a", "b", "c"]), .available)
        XCTAssertEqual(pick(["a", "b"]), .notAMac)
        XCTAssertEqual(pick(["a"]), .unreachable)
        XCTAssertEqual(ScreenSharingProbe.combine([.unreachable, .localNetworkDenied]), .localNetworkDenied)
        XCTAssertEqual(ScreenSharingProbe.combine([]), .unreachable)
        let live = await probe.check(hosts: ["127.0.0.1"], port: mac.port)
        XCTAssertEqual(live, .available)
    }
}

/// A local TCP server that greets each connection the way an RFB server
/// speaks first, and counts what the client sends.
private final class FakeRFBServer: @unchecked Sendable {
    let listener: NWListener
    private(set) var port: UInt16 = 0
    private let lock = NSLock()
    private var received = 0
    private var accepted = 0
    var bytesReceived: Int { lock.withLock { received } }
    var connections: Int { lock.withLock { accepted } }

    init(greeting: Data?, closeAfterGreeting: Bool = false) async throws {
        let parameters = NWParameters.tcp
        parameters.requiredLocalEndpoint = .hostPort(host: "127.0.0.1", port: .any)
        listener = try NWListener(using: parameters)
        listener.newConnectionHandler = { [weak self] connection in
            self?.lock.withLock { self?.accepted += 1 }
            connection.start(queue: .global())
            self?.count(connection)
            guard let greeting else { return }
            connection.send(content: greeting, completion: .contentProcessed { _ in
                if closeAfterGreeting { connection.cancel() }
            })
        }
        port = try await withCheckedThrowingContinuation { continuation in
            let once = NSLock()
            var resumed = false
            listener.stateUpdateHandler = { [listener] state in
                let result: Result<UInt16, Error>? = switch state {
                case .ready: .success(listener.port?.rawValue ?? 0)
                case .failed(let error): .failure(error)
                default: nil
                }
                guard let result else { return }
                once.lock()
                defer { once.unlock() }
                if !resumed { resumed = true; continuation.resume(with: result) }
            }
            listener.start(queue: .global())
        }
    }

    private func count(_ connection: NWConnection) {
        connection.receive(minimumIncompleteLength: 1, maximumLength: 4096) { [weak self] data, _, done, error in
            if let data { self?.lock.withLock { self?.received += data.count } }
            if !done, error == nil { self?.count(connection) }
        }
    }

    deinit { listener.cancel() }
}
#endif
