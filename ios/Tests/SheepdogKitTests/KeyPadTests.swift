#if os(iOS)
@testable import Sheepdog
@testable import SheepdogKit
import XCTest

/// The rule that keeps a key meant for the terminal from answering a question, through the real window
/// over a fake `/term`. The times are the web page's too (web/voice/keys.test.mjs), where settle is 700.
@MainActor
final class KeyPadTests: XCTestCase {
    private enum By: CaseIterable { case bar, keyboard }

    func testAQuestionComesAndReturnAnswersNothingBeforeTheBarHasStood() throws {
        for by in By.allCases {
            for (drawn, late) in [(0, 1), (400, 1), (1000, 0)] {
                let rig = try KeyRig()
                defer { rig.stop() }
                let press = { by == .bar ? rig.tap(.plain(.enter)) : rig.type([0x0d]) }
                rig.at(1000)
                rig.ask("q1")
                var isDrawn = false
                for ms in [0, 100, 400, 900] {
                    if !isDrawn, ms >= drawn {
                        rig.at(1000 + drawn)
                        rig.draw()
                        isDrawn = true
                    }
                    rig.at(1000 + ms)
                    press()
                    if ms < 900 { XCTAssertEqual(rig.typed, [], "\(by), drawn at \(drawn), pressed at \(ms)") }
                }
                XCTAssertEqual(rig.typed, Array(repeating: [0x0d], count: late), "\(by), drawn at \(drawn)")
            }
        }
    }

    func testAtAQuestionOnlyEscGoesAndOnce() throws {
        let rig = try KeyRig()
        defer { rig.stop() }
        rig.at(1000)
        rig.ask("q1")
        XCTAssertEqual(AgentKeys.bar(front: rig.pad.clock.front).map(\.id), ["esc", "tab", "up", "down", "enter"])
        XCTAssertTrue(rig.pad.isPale)
        for key in KeyEncoding.keys + KeyEncoding.navigation + KeyEncoding.answers + KeyEncoding.functions where key != .esc {
            XCTAssertFalse(rig.pad.can(.plain(key)))
            rig.tap(.plain(key))
        }
        for key in [FrontKey.background, .tasks, .details, .rewind] { rig.tap(.front(key)) }
        rig.tap(.ctrl)
        rig.window.sendText("1\r") // a snippet, or a paste
        rig.pad.still { _ in XCTFail("⌨ and ··· are dead too") }
        rig.window.send(key: .enter)
        rig.window.surface.onTap?(1, 1)
        XCTAssertEqual(rig.typed, [])
        XCTAssertTrue(rig.window.modifiers.isEmpty)
        XCTAssertFalse(rig.clicked)
        rig.tap(.plain(.esc))
        rig.type([0x1b])
        XCTAssertEqual(rig.typed, [[0x1b], [0x1b]])
    }

    /// Catches a key, esc and Stop too, that goes out or is kept for later while the computer cannot be
    /// reached, although the terminal's own line still stands.
    func testWithoutAConnectionNoKeyGoesNowOrLater() throws {
        let rig = try KeyRig()
        defer { rig.stop() }
        rig.at(1000)
        rig.away()
        XCTAssertTrue(rig.window.state.takesRawInput)
        for key in [BarKey.front(.stop), .plain(.esc), .plain(.enter), .front(.background), .ctrl] {
            XCTAssertFalse(rig.pad.can(key), key.id)
            rig.tap(key)
        }
        for bytes: [UInt8] in [[0x1b], [0x0d]] { rig.type(bytes) }
        rig.window.send(key: .enter)
        rig.window.setTyping(true)
        XCTAssertFalse(rig.window.typing)
        rig.pad.still { _ in XCTFail("⌨ and ··· are off too") }
        XCTAssertTrue(rig.window.modifiers.isEmpty)
        rig.back()
        rig.at(3000)
        XCTAssertEqual(rig.typed, [])
        XCTAssertTrue(rig.pad.can(.plain(.enter)))
        rig.tap(.plain(.enter))
        XCTAssertEqual(rig.typed, [[0x0d]])
    }

    func testAnotherQuestionStartsAgainAndAPressCountsByWhenItCameDown() throws {
        let rig = try KeyRig()
        defer { rig.stop() }
        rig.at(1000); rig.ask("q1"); rig.draw()
        rig.at(1400); rig.ask("q2"); rig.draw()
        rig.at(1600); rig.tap(.plain(.enter))
        rig.at(1899); rig.down()
        rig.at(2000); rig.pad.press(.plain(.enter))
        XCTAssertEqual(rig.typed, [], "down 1 ms too soon")
        rig.at(2100); rig.down()
        rig.at(2150); rig.ask(nil); rig.pad.press(.plain(.enter))
        XCTAssertEqual(rig.typed, [], "the question went before it was lifted")
    }

    func testCtrlThatStaysOnEndsAtAQuestion() throws {
        let rig = try KeyRig()
        defer { rig.stop() }
        rig.at(1000)
        rig.tap(.ctrl); rig.tap(.ctrl)
        XCTAssertEqual(rig.window.modifiers.ctrl, .locked)
        rig.ask("q1"); rig.draw()
        rig.at(1500); rig.type([0x63])
        XCTAssertEqual(rig.typed, [[0x63]])
    }

    func testAHeldArrowStopsAtAQuestionWithTheStateAndWhenLifted() throws {
        for (how, end) in [("question", { $0.ask("q1") }), ("state", { $0.state(.idle) }), ("lifted", { $0.pad.lift() }),
                           ("connection", { $0.lose() }), ("typing ends", { $0.window.setTyping(false) })] as [(String, (KeyRig) -> Void)] {
            let rig = try KeyRig()
            defer { rig.stop() }
            rig.at(1000); rig.down(); rig.pad.hold(.down)
            for ms in [1399, 1400, 1445, 1490] { rig.at(ms); rig.pad.beat() }
            XCTAssertEqual(rig.typed.count, 3, how)
            end(rig)
            for ms in [1535, 1580, 3000] { rig.at(ms); rig.pad.beat() }
            rig.pad.press(.plain(.down)) // the lift of the same touch
            XCTAssertEqual(rig.typed.count, 3, how)
        }
    }

    /// A keyboard repeats a held key and does not say so.
    func testAKeyHeldOnAKeyboardSinceBeforeTheQuestionNeverAnswersIt() throws {
        let rig = try KeyRig()
        defer { rig.stop() }
        rig.at(1000); rig.type([0x0d])
        rig.ask("q1"); rig.draw()
        for ms in stride(from: 1080, through: 2600, by: 80) { rig.at(ms); rig.type([0x0d]) }
        XCTAssertEqual(rig.typed.count, 1)
        rig.at(3000); rig.type([0x0d])
        XCTAssertEqual(rig.typed.count, 2, "pressed anew")
    }

    func testASlowLinePilesUpNoArrows() throws {
        let rig = try KeyRig()
        defer { rig.stop() }
        rig.transport.answers = false
        rig.at(1000); rig.down(); rig.pad.hold(.up)
        for ms in stride(from: 1400, through: 2400, by: 45) { rig.at(ms); rig.pad.beat() }
        XCTAssertEqual(rig.typed.count, 1)
    }

    func testALockEndsWithTypingTheTerminalTheConnectionAndTheApp() throws {
        for (how, end) in [("typing", { $0.window.setTyping(false) }), ("connection", { $0.lose() }),
                           ("background", { $0.window.enteredBackground() }), ("window", { $0.window.detach() })] as [(String, (KeyRig) -> Void)] {
            let rig = try KeyRig()
            defer { rig.stop() }
            rig.at(1000)
            rig.window.modifiers = KeyModifiers(ctrl: .locked, alt: .locked)
            end(rig)
            XCTAssertTrue(rig.window.modifiers.isEmpty, how)
        }
    }

    func testRewindNeedsAnEmptyLineAndASecondAfterStop() throws {
        let rig = try KeyRig(state: .idle)
        defer { rig.stop() }
        rig.at(1000)
        rig.line("my draft"); rig.tap(.front(.rewind))
        XCTAssertEqual(rig.typed, [], "esc twice would take the words")
        rig.line("")
        rig.tap(.front(.stop))
        rig.at(1900); rig.tap(.front(.rewind))
        XCTAssertEqual(rig.typed, [[0x1b]])
        rig.at(2100); rig.tap(.front(.rewind))
        XCTAssertEqual(rig.typed, [[0x1b], [0x1b, 0x1b]])
    }
}

/// An agent's window on another computer, live over a fake `/term`, with a clock of the test's own.
@MainActor
private final class KeyRig {
    let window = AgentWindowController(paneID: "p1", computer: "work-mac")
    let transport = KeyTransport()
    var pad: KeyPad { window.keys }
    private var time = 0
    private var seq: UInt32 = 0
    private var agentState: Agent.State
    private var question: String?
    private let suite = "sheepdog.tests.keys-\(UUID().uuidString)"
    private let session: SessionViewModel
    private let computer: ComputerModel
    private let hub: TermHub
    private let ch: Int

    init(state: Agent.State = .working) throws {
        agentState = state
        let defaults = try XCTUnwrap(UserDefaults(suiteName: suite))
        let settings = SettingsStore(defaults: defaults, computers: ComputerStore(defaults: defaults, secrets: InMemorySecretStore()))
        session = SessionViewModel(settings: settings, cache: ConversationCache(directory: FileManager.default.temporaryDirectory.appendingPathComponent(suite, isDirectory: true)))
        // Nothing listens on port 1: a request ends at once.
        let endpoint = DaemonEndpoint(host: "127.0.0.1", port: 1)
        computer = ComputerModel(id: "work-mac", name: "Work Mac", addresses: [endpoint.display], certExpires: nil,
                                 connection: ComputerConnection(computerID: "work-mac", address: endpoint.display) { _ in DaemonClient(endpoint: endpoint) },
                                 scheduler: ManualLinkClock(), demand: LinkDemand(isCurrent: false))
        computer.features = ["term"]
        session.fleet.set([computer])
        let transport = self.transport
        hub = TermHub(endpoint: endpoint) { _ in transport }
        session.remoteHubs["work-mac"] = hub
        window.surface.view.frame = CGRect(x: 0, y: 0, width: 390, height: 600)
        window.surface.view.layoutIfNeeded()
        window.surface.view.subviews.first?.layoutIfNeeded()
        window.attach(model: session)
        transport.onEvent?(.text(#"{"type":"term-ready","protocol":1,"limits":{"channels":4},"shell":false}"#))
        ch = try XCTUnwrap(hub.openChannels.first)
        transport.onEvent?(.text(#"{"type":"term-opened","ch":\#(ch),"pane_id":"p1","mode":"control","cols":58,"rows":30,"kind":"agent"}"#))
        pad.now = { [weak self] in self?.time ?? 0 }
        // The window is live from the first frame on.
        line("")
        try accept()
        pad.look()
        XCTAssertNotNil(window.agentNow(), "the window sees its agent")
    }

    func stop() {
        window.detach()
        hub.disconnect()
        computer.stop()
        session.fleet.set([])
        UserDefaults.standard.removePersistentDomain(forName: suite)
        try? FileManager.default.removeItem(at: FileManager.default.temporaryDirectory.appendingPathComponent(suite))
    }

    /// What the computer says. The window is not told: it has to look by itself.
    private func accept() throws {
        let questions = question.map { #"[{"id":"\#($0)","kind":"answer_prompt","pane_id":"p1","question":"Go?","options":[{"index":1,"label":"Yes"}]}]"# } ?? "[]"
        let state = #"{"agents":[{"pane_id":"p1","alias":"api","kind":"claude","state":"\#(agentState.rawValue)"}],"questions":\#(questions),"voice":{"mode":"off","status":"off","muted":false,"stalled":false,"client_connected":false},"herdr_backend":"herdr"}"#
        computer.accept(try DaemonClient.decoder.decode(DaemonState.self, from: Data(state.utf8)))
    }

    func at(_ ms: Int) { time = ms }
    func ask(_ id: String?) {
        question = id
        agentState = id == nil ? .working : .blocked
        XCTAssertNoThrow(try accept())
        pad.look()
    }
    func state(_ state: Agent.State) {
        agentState = state
        XCTAssertNoThrow(try accept())
    }
    func draw() { pad.drawn(pad.clock.picture) }
    func down() { pad.touchDown(at: Double(time) / 1000) }
    func tap(_ key: BarKey) { down(); pad.press(key); pad.touchUp() }
    func type(_ bytes: [UInt8]) { window.surface.onInput?(bytes) }
    /// The phone has no network, and the app knows it before the terminal's line ends.
    func away() {
        session.offline.watch(computer)
        computer.setPath(NetworkPath(satisfied: false))
        computer.start()
        XCTAssertFalse(window.isReachable)
    }
    func back() {
        computer.setPath(NetworkPath())
        XCTAssertTrue(window.isReachable)
    }
    func lose() { transport.onEvent?(.closed(nil)) }

    func line(_ words: String) {
        seq += 1
        let rule = String(repeating: "─", count: 30)
        let frame = TermFrame(ch: ch, seq: seq, cols: window.surface.cols, rows: window.surface.rows, full: true,
                              bytes: Array("\u{1b}[H\u{1b}[2J\(rule)\r\n❯ \(words)\r\n\(rule)".utf8))
        transport.onEvent?(.data(frame.encode()))
    }

    var typed: [[UInt8]] { transport.binary.compactMap { TermInput.decode($0)?.1 } }
    var clicked: Bool { transport.texts.contains { $0.contains("term-mouse") } }
}

@MainActor
private final class KeyTransport: TermTransport {
    var onEvent: ((TermTransportEvent) -> Void)?
    var texts: [String] = []
    var binary: [Data] = []
    /// False: the line is slow, and nothing comes back.
    var answers = true
    func start() {}
    func send(text: String) { texts.append(text) }
    func send(data: Data) { binary.append(data) }
    func ping(_ completion: @escaping (Bool) -> Void) { if answers { completion(true) } }
    func close() {}
}
#endif
