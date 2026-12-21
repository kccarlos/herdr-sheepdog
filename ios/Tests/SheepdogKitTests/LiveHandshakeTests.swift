import XCTest
@testable import SheepdogKit

/// The protocol handshake against a real daemon, new or old. Skipped unless
/// `SHEEPDOG_LIVE_WS` names one (`127.0.0.1:7791`; pass it to xcodebuild as
/// `TEST_RUNNER_SHEEPDOG_LIVE_WS=…`; ios.yml points it at its fixture daemon). A
/// daemon whose `/api/hello` has `protocol` must answer `bot-ready`; one
/// without it (from before the handshake) must leave the app at protocol 1
/// with no error shown and the socket open.
@MainActor
final class LiveHandshakeTests: XCTestCase {
    func testHandshakeAgainstALiveDaemon() async throws {
        guard let address = ProcessInfo.processInfo.environment["SHEEPDOG_LIVE_WS"],
              let endpoint = DaemonEndpoint(text: address) else {
            throw XCTSkip("SHEEPDOG_LIVE_WS not set")
        }
        let hello = try await DaemonClient(endpoint: endpoint).hello()
        let socket = VoiceSocket(endpoint: endpoint)
        var errors: [String] = []
        let opened = expectation(description: "the socket opened")
        let settled = expectation(description: "the handshake settled")
        // A reconnect or a second transition is a harmless second event.
        opened.assertForOverFulfill = false
        settled.assertForOverFulfill = false
        socket.onEvent = { event in
            switch event {
            case .opened: opened.fulfill()
            case let .handshake(state) where state != .idle && state != .waiting: settled.fulfill()
            case let .control(message) where message.type == .error: errors.append(message.message ?? "")
            default: break
            }
        }
        socket.connect()
        defer { socket.disconnect() }
        // Two waits, so a slow start is told apart from a missing bot-ready:
        // the socket opening (an event; the slow part on a busy runner), then
        // the handshake, timed from the open. The bound is the app's own
        // handshake timeout (after which a daemon without it is protocol 1).
        await fulfillment(of: [opened], timeout: 30)
        guard socket.life == .open else { return XCTFail("never connected: life \(socket.life)") }
        await fulfillment(of: [settled], timeout: ProtocolHandshake.timeout + 3)
        if let p = hello.protocol {
            guard case let .ready(negotiated, version, features) = socket.handshake.state else {
                return XCTFail("a protocol-\(p) daemon must answer bot-ready; state \(socket.handshake.state)")
            }
            XCTAssertEqual(negotiated, min(p, ProtocolHandshake.protocolVersion))
            XCTAssertEqual(version, hello.version)
            XCTAssertTrue(features.contains("playback"), "\(features)")
        } else {
            XCTAssertEqual(socket.handshake.state, .legacy, "a daemon from before the handshake is protocol 1")
        }
        XCTAssertEqual(errors, [], "nothing to show the user")
        XCTAssertEqual(socket.life, .open)
    }
}
