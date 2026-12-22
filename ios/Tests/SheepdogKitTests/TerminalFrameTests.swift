#if os(iOS)
import Combine
import Observation
import XCTest
@testable import Sheepdog
@testable import SheepdogKit

/// Terminal frames reach the surface and nothing else: what an agent
/// window and the session announce stays quiet, so the header, the ⋯ menu
/// and the composer have no reason to re-render per frame.
@MainActor
final class TerminalFrameTests: XCTestCase {
    // slow: VoiceOver's text follows at most every 0.5 s (`AgentWindowController.textInterval`), and the test reads it twice.
    func testTerminalFramesChangeOnlyTheSurface() async throws {
        let suite = "sheepdog.tests.frames-\(UUID().uuidString)"
        let defaults = try XCTUnwrap(UserDefaults(suiteName: suite))
        let cache = FileManager.default.temporaryDirectory.appendingPathComponent(suite, isDirectory: true)
        defer {
            defaults.removePersistentDomain(forName: suite)
            try? FileManager.default.removeItem(at: cache)
        }
        let settings = SettingsStore(defaults: defaults, computers: ComputerStore(defaults: defaults, secrets: InMemorySecretStore()))
        let session = SessionViewModel(settings: settings, cache: ConversationCache(directory: cache))
        let transport = FrameTransport()
        let hub = TermHub(endpoint: DaemonEndpoint(host: "127.0.0.1", port: 7777)) { _ in transport }
        session.remoteHubs["work-mac"] = hub
        let window = AgentWindowController(paneID: "p1", computer: "work-mac")
        defer { window.detach(); hub.disconnect() }
        window.attach(model: session)
        window.surface.onSizeChange?(58, 30)
        transport.onEvent?(.text(#"{"type":"term-ready","protocol":1,"limits":{"channels":4},"shell":false}"#))
        let ch = try XCTUnwrap(hub.openChannels.first)
        transport.onEvent?(.text(#"{"type":"term-opened","ch":\#(ch),"pane_id":"p1","mode":"control","cols":58,"rows":30,"kind":"agent"}"#))
        func frame(_ seq: UInt32) {
            let bytes = Array("\u{1b}[H\u{1b}[2Kframe \(seq).".utf8)
            transport.onEvent?(.data(TermFrame(ch: ch, seq: seq, cols: 58, rows: 30, full: seq == 1, bytes: bytes).encode()))
        }
        func shows(_ text: String) async {
            await pump("VoiceOver's text \(text)") { window.surface.view.accessibilityValue?.contains(text) == true }
        }
        // Past the first frame: the window goes live and gets its first text.
        frame(1)
        await shows("frame 1.")
        XCTAssertEqual(window.state.phase, .live)

        let quiet = expectation(description: "a frame announced a change")
        quiet.isInverted = true
        quiet.assertForOverFulfill = false
        let announcements = session.objectWillChange.sink { quiet.fulfill() }
        withObservationTracking {
            _ = (window.shellPane, window.state, window.snapshot, window.snapshotUsable, window.screenText, window.hasScreen, window.fontSize)
            _ = (window.sending, window.inputError, window.lastReply, window.modifiers, window.typing)
        } onChange: { quiet.fulfill() }
        for seq in 2 ... 40 { frame(UInt32(seq)) }
        await shows("frame 40.")
        await fulfillment(of: [quiet], timeout: 0)
        announcements.cancel()
    }
}

@MainActor
private final class FrameTransport: TermTransport {
    var onEvent: ((TermTransportEvent) -> Void)?
    func start() {}
    func send(text: String) {}
    func send(data: Data) {}
    func ping(_ completion: @escaping (Bool) -> Void) { completion(true) }
    func close() {}
}
#endif
