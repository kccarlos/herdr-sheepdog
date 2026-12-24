import XCTest
@testable import SheepdogKit

/// The protocol handshake against a real daemon, which must answer `bot-ready`.
/// Skipped unless `SHEEPDOG_LIVE_WS` names one (`127.0.0.1:7791`; pass it to
/// xcodebuild as `TEST_RUNNER_SHEEPDOG_LIVE_WS=…`; ios.yml points it at its
/// fixture daemon).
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
        // Two waits, so a slow start is told apart from a missing bot-ready.
        await fulfillment(of: [opened], timeout: 30)
        guard socket.life == .open else { return XCTFail("never connected: life \(socket.life)") }
        await fulfillment(of: [settled], timeout: 5)
        guard case let .ready(negotiated, version, features) = socket.handshake.state else {
            return XCTFail("a daemon must answer bot-ready; state \(socket.handshake.state)")
        }
        XCTAssertEqual(negotiated, min(try XCTUnwrap(hello.protocol), ProtocolHandshake.protocolVersion))
        XCTAssertEqual(version, hello.version)
        XCTAssertTrue(features.contains("playback"), "\(features)")
        XCTAssertEqual(errors, [], "nothing to show the user")
        XCTAssertEqual(socket.life, .open)
    }
}
