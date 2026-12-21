#if os(iOS)
import AppleScreenSharing
import Network
import RemoteDesktopCore
import RemoteDesktopTransport
import XCTest
@testable import Sheepdog
@testable import SheepdogKit

/// The probe that finds a Mac's Screen Sharing without the daemon
/// (`ScreenSharingProbe`): it connects to port 5900, reads the twelve bytes
/// the server opens with, never writes, and closes. Apple's server opens with
/// "RFB 003.889"; another RFB version is another server, and a refusal,
/// silence or garbage is "not found".
final class ScreenSharingProbeTests: XCTestCase {
    private let probe = ScreenSharingProbe(budget: .seconds(2))

    func testAppleBannerIsAMacWithScreenSharing() async throws {
        let server = try await FakeRFBServer(greeting: Data("RFB 003.889\n".utf8))
        let result = await probe.check(host: "127.0.0.1", port: server.port)
        XCTAssertEqual(result, .mac)
        // Once the server has read the probe's end, it has read every byte written before it.
        await server.untilEnded(1)
        XCTAssertEqual(server.bytesReceived, 0, "the probe must write nothing to the Mac")
        XCTAssertEqual(server.connections, 1)
    }

    func testAnotherRFBServerIsAnotherServer() async throws {
        let server = try await FakeRFBServer(greeting: Data("RFB 003.008\n".utf8))
        let result = await probe.check(host: "127.0.0.1", port: server.port)
        XCTAssertEqual(result, .otherServer)
        XCTAssertEqual(server.bytesReceived, 0)
    }

    func testGarbageIsNotFound() async throws {
        let server = try await FakeRFBServer(greeting: Data("SSH-2.0-OpenSSH_9.6\r\n".utf8))
        let result = await probe.check(host: "127.0.0.1", port: server.port)
        XCTAssertEqual(result, .notFound)
    }

    /// A server that answers short and hangs up (a clean FIN after the
    /// bytes, so the client reads them before the end) is not found.
    func testAShortBannerThenCloseIsNotFound() async throws {
        let server = try await FakeRFBServer(greeting: Data("RFB 003".utf8), closeAfterGreeting: true)
        let result = await probe.check(host: "127.0.0.1", port: server.port)
        XCTAssertEqual(result, .notFound)
    }

    /// Something accepts on 5900 but never speaks: the one budget covers the
    /// read too, and the stream is closed after it.
    func testASilentServerRunsOutTheBudgetAsNotFound() async throws {
        let server = try await FakeRFBServer(greeting: nil)
        let start = ContinuousClock.now
        let result = await ScreenSharingProbe(budget: .milliseconds(500)).check(host: "127.0.0.1", port: server.port)
        XCTAssertEqual(result, .notFound)
        XCTAssertLessThan(ContinuousClock.now - start, .seconds(3))
    }

    /// Nothing listens (Screen Sharing off, or a computer that has none).
    /// This pins the vendored transport's
    /// `unreachable(detail:)` text for ECONNREFUSED.
    func testAClosedPortIsNotFound() async throws {
        let server = try await FakeRFBServer(greeting: nil)
        let port = server.port
        await server.stopListening()
        // Network.framework waits on a refusal and the probe reports it when
        // its budget runs out, so a short budget keeps the test short.
        let result = await ScreenSharingProbe(budget: .milliseconds(500)).check(host: "127.0.0.1", port: port)
        XCTAssertEqual(result, .notFound)
        XCTAssertEqual(server.connections, 0, "refused, not a silent server that ran out the budget")
    }

    /// What each failure means, without a socket: a refusal is "not found",
    /// a timeout or another error "can't reach".
    func testWhatAFailureMeans() {
        let refused = TransportError.unreachable(detail: String(describing: POSIXErrorCode.ECONNREFUSED))
        XCTAssertEqual(ScreenSharingProbe.result(for: refused), .notFound)
        XCTAssertEqual(ScreenSharingProbe.result(for: ARDError.transport(refused)), .notFound)
        XCTAssertEqual(ScreenSharingProbe.result(for: TransportError.unreachable(detail: String(describing: POSIXErrorCode.EHOSTUNREACH))), .unreachable)
        XCTAssertEqual(ScreenSharingProbe.result(for: TransportError.timedOut), .unreachable)
        XCTAssertEqual(ScreenSharingProbe.result(for: TransportError.localNetworkDenied), .localNetworkDenied)
    }

    /// The end of the stream can come with the last bytes (when the read
    /// starts after the server's FIN is already in). The read
    /// after them is the end, not an error: Network.framework answers a
    /// receive after that end with ENODATA, which the probe reported as
    /// "can't reach" (#952's smoke runs). Waiting until the server has sent
    /// the bytes and its end makes the read start after them, the order the
    /// bug needs; with the fix either order ends in nil.
    func testTheEndThatCameWithTheLastBytesIsReadAsTheEnd() async throws {
        let server = try await FakeRFBServer(greeting: Data("RFB 003".utf8), closeAfterGreeting: true)
        let stream = try await TCPByteStream.connect(to: Endpoint(host: "127.0.0.1", port: server.port), timeout: .seconds(5))
        await server.untilGreeted(1)
        let bytes = try await stream.read(upTo: 12)
        XCTAssertEqual(bytes, Data("RFB 003".utf8))
        let end = try await stream.read(upTo: 12)
        XCTAssertNil(end, "the end after the last bytes")
        await stream.close()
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
        XCTAssertEqual(result, .mac, "a real Mac with Screen Sharing on answered \(result)")
    }

    func testTransportFailuresMapToWhatTheUserCanFix() {
        XCTAssertEqual(ScreenSharingProbe.result(for: TransportError.localNetworkDenied), .localNetworkDenied)
        XCTAssertEqual(ScreenSharingProbe.result(for: TransportError.timedOut), .unreachable)
        XCTAssertEqual(ScreenSharingProbe.result(for: TransportError.closed), .notFound)
        XCTAssertEqual(ScreenSharingProbe.result(for: TransportError.unreachable(detail: String(describing: POSIXErrorCode.EHOSTUNREACH))), .unreachable)
        XCTAssertEqual(ScreenSharingProbe.result(for: TransportError.unreachable(detail: String(describing: POSIXErrorCode.ECONNREFUSED))), .notFound)
        XCTAssertEqual(ScreenSharingProbe.result(for: ARDError.transport(.localNetworkDenied)), .localNetworkDenied)
        XCTAssertEqual(ScreenSharingProbe.result(for: ARDError.transport(.closed)), .notFound)
        XCTAssertEqual(ScreenSharingProbe.result(for: ARDError.otherProtocol("RFB 003.008")), .otherServer)
        XCTAssertEqual(ScreenSharingProbe.result(for: ARDError.closedByPeer), .notFound)
    }

    /// Several addresses: probing stops at the first that is a Mac (later
    /// addresses are never opened); otherwise a banner beats a refusal,
    /// which beats Local Network off, which beats no answer.
    func testOverSeveralHostsTheFirstMacStopsTheProbe() async {
        let answers: [String: ScreenSharingResult] = ["a": .unreachable, "b": .notFound, "c": .mac, "d": .otherServer]
        var asked: [String] = []
        let result = await ScreenSharingProbe.firstMac(hosts: ["a", "b", "c", "d"]) { host in
            asked.append(host)
            return answers[host]!
        }
        XCTAssertEqual(result, .mac)
        XCTAssertEqual(asked, ["a", "b", "c"], "the host after the Mac is never probed")
        XCTAssertEqual(ScreenSharingProbe.combine([.unreachable, .notFound, .otherServer]), .otherServer)
        XCTAssertEqual(ScreenSharingProbe.combine([.localNetworkDenied, .notFound]), .notFound)
        XCTAssertEqual(ScreenSharingProbe.combine([.unreachable, .localNetworkDenied]), .localNetworkDenied)
        XCTAssertEqual(ScreenSharingProbe.combine([]), .unreachable)
    }

    func testTwoLiveHostsStopAtTheMac() async throws {
        let mac = try await FakeRFBServer(greeting: Data("RFB 003.889\n".utf8))
        // 192.0.2.1 (TEST-NET) never answers: probing it would use the whole budget.
        let start = ContinuousClock.now
        let result = await probe.check(hosts: ["127.0.0.1", "192.0.2.1"], port: mac.port)
        XCTAssertEqual(result, .mac)
        XCTAssertLessThan(ContinuousClock.now - start, .seconds(1), "the address after the Mac is never opened")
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
    private var ends = 0
    private var greeted = 0
    private var cancelled = false
    private var open: [NWConnection] = []
    var bytesReceived: Int { lock.withLock { received } }
    var connections: Int { lock.withLock { accepted } }

    init(greeting: Data?, closeAfterGreeting: Bool = false) async throws {
        let parameters = NWParameters.tcp
        parameters.requiredLocalEndpoint = .hostPort(host: "127.0.0.1", port: .any)
        listener = try NWListener(using: parameters)
        listener.newConnectionHandler = { [weak self] connection in
            self?.lock.withLock { self?.accepted += 1; self?.open.append(connection) }
            connection.start(queue: .global())
            self?.count(connection)
            guard let greeting else { return }
            // To close, the greeting goes out with a FIN after it (never a
            // reset), so the client reads every byte before the end.
            connection.send(content: greeting, contentContext: closeAfterGreeting ? .finalMessage : .defaultMessage,
                            isComplete: closeAfterGreeting, completion: .contentProcessed { [weak self] _ in
                                self?.lock.withLock { self?.greeted += 1 }
                            })
        }
        port = try await withCheckedThrowingContinuation { continuation in
            let once = NSLock()
            var resumed = false
            listener.stateUpdateHandler = { [listener, weak self] state in
                if case .cancelled = state { self?.lock.withLock { self?.cancelled = true } }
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
            if !done, error == nil { self?.count(connection) } else { self?.lock.withLock { self?.ends += 1 } }
        }
    }

    /// Waits until `count` connections have ended on the client's side.
    func untilEnded(_ count: Int, file: StaticString = #filePath, line: UInt = #line) async {
        await until("connections the client ended", count, file: file, line: line) { ends }
    }

    /// Waits until `count` greetings have gone out (with their end, if the server closes).
    func untilGreeted(_ count: Int, file: StaticString = #filePath, line: UInt = #line) async {
        await until("greetings sent", count, file: file, line: line) { greeted }
    }

    /// Stops listening and waits until the port is closed.
    func stopListening(file: StaticString = #filePath, line: UInt = #line) async {
        listener.cancel()
        await until("the listener closed", 1, file: file, line: line) { cancelled ? 1 : 0 }
    }

    /// A deadline only bounds a failure.
    private func until(_ what: String, _ count: Int, file: StaticString, line: UInt, _ value: () -> Int) async {
        let deadline = ContinuousClock.now + .seconds(5)
        while lock.withLock(value) < count, ContinuousClock.now < deadline { try? await Task.sleep(for: .milliseconds(10)) }
        XCTAssertEqual(lock.withLock(value), count, what, file: file, line: line)
    }

    deinit {
        listener.cancel()
        for connection in open { connection.cancel() }
    }
}
#endif
