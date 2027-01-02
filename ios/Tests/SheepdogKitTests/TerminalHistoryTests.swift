#if os(iOS)
import XCTest
@testable import Sheepdog
@testable import SheepdogKit

/// Scrolling back in an agent's window. herdr-tui scrolls on the computer;
/// herdr-core cannot, so there the app shows its own history unless the
/// program takes the mouse (dev/reference/term-contract.md#on-herdr-core).
@MainActor
final class TerminalHistoryTests: XCTestCase {
    private static let mouse = "\u{1b}[?1000h\u{1b}[?1006h"

    /// The same output, from each herdr, with and without the mouse.
    func testADragGoesToTheProgramOrThroughTheAppsHistory() throws {
        for (backend, prefix, here) in [("hc", "", true), ("hc", Self.mouse, false), ("hc", "\u{1b}[?1049h", false),
                                        ("herdr", "", false), ("herdr", Self.mouse, false)] {
            let what = "\(backend) \(prefix.debugDescription)"
            let rig = try Rig(backend: backend)
            defer { rig.stop() }
            rig.frame(prefix + Self.lines(1 ... 200), full: true)
            let newest = rig.text
            XCTAssertTrue(newest.hasSuffix("line 200"), what)

            rig.window.surface.onScroll?(100)
            XCTAssertEqual(rig.scrolls, here ? [] : [.scroll(ch: rig.ch, .up, lines: 100)], what)
            XCTAssertTrue(rig.window.state.showsLatest, what)
            XCTAssertEqual(rig.text.hasSuffix("line 100"), here, what)
            if !here { XCTAssertEqual(rig.text, newest, "\(what): the computer sends what the drag shows") }

            rig.window.latest()
            XCTAssertEqual(rig.scrolls.count, here ? 0 : 2, what)
            XCTAssertEqual(rig.text, newest, what)
            XCTAssertFalse(rig.window.state.showsLatest, what)
        }
    }

    func testNewOutputLeavesEarlierLinesOnScreenAndTypingReturns() async throws {
        let rig = try Rig(backend: "hc")
        defer { rig.stop() }
        rig.frame(Self.lines(1 ... 200), full: true)
        // SwiftTerm shows the bottom once more when it has heard of the reset at opening.
        await pumpPastQueuedWork()
        rig.window.surface.onScroll?(100)
        let earlier = rig.text
        rig.frame("\r\n" + Self.lines(201 ... 260))
        XCTAssertEqual(rig.text, earlier)

        // The program asks what the terminal is. The app answers; nobody typed.
        rig.frame("\u{1b}[c")
        await pump("the terminal's answer") { !rig.transport.binary.isEmpty }
        XCTAssertEqual(rig.text, earlier)
        XCTAssertTrue(rig.window.state.showsLatest)

        rig.window.sendRaw([0x78])
        XCTAssertTrue(rig.text.hasSuffix("line 260"))
        rig.frame("\r\nline 261")
        XCTAssertTrue(rig.text.hasSuffix("line 261"), "it follows new output again")
    }

    /// Dragged back down, or the program cleared the history: no Latest, and
    /// new output shows.
    func testTheBottomFollowsNewOutputAgain() throws {
        let rig = try Rig(backend: "hc")
        defer { rig.stop() }
        rig.frame(Self.lines(1 ... 200), full: true)
        rig.window.surface.onScroll?(10)
        rig.window.surface.onScroll?(-10)
        XCTAssertFalse(rig.window.state.showsLatest)
        rig.frame("\r\nline 201")
        XCTAssertTrue(rig.text.hasSuffix("line 201"))

        rig.window.surface.onScroll?(10)
        rig.frame("\u{1b}[2J\u{1b}[3J\u{1b}[H")
        XCTAssertFalse(rig.window.state.showsLatest)
        rig.frame(Self.lines(301 ... 400))
        XCTAssertTrue(rig.text.hasSuffix("line 400"))
    }

    func testAWindowThatOnlyWatchesScrollsBack() throws {
        let rig = try Rig(backend: "hc", mode: "observe")
        defer { rig.stop() }
        rig.frame(Self.lines(1 ... 200), full: true)
        XCTAssertEqual(rig.window.state.phase, .observing)
        rig.window.surface.onScroll?(100)
        XCTAssertTrue(rig.text.hasSuffix("line 100"))
        XCTAssertTrue(rig.window.state.showsLatest)
        XCTAssertEqual(rig.scrolls, [])
    }

    /// Lines from before the window opened come with herdr-core's first paint.
    /// Then the keyboard comes and goes: each height is painted again, without
    /// them, and every line stays in the history once.
    func testEarlierOutputComesOnceAndResizesDoNotRepeatIt() throws {
        let rig = try Rig(backend: "hc")
        defer { rig.stop() }
        let all = (1 ... 120).map { "line \($0)" } + [""] // the cursor's row
        rig.frame(Self.paint(120, rows: rig.window.surface.rows, history: true), full: true)
        XCTAssertEqual(rig.everything(), all)
        XCTAssertFalse(rig.window.state.showsLatest)
        for height in [300.0, 600, 400, 600] {
            rig.layout(height: height)
            rig.frame(Self.clear + Self.paint(120, rows: rig.window.surface.rows, history: false), full: true)
            XCTAssertFalse(rig.window.state.showsLatest, "at \(height)")
            XCTAssertEqual(rig.everything(), all, "at \(height)")
        }
    }

    /// The phone was turned while earlier lines were on screen: the history is
    /// replaced by the one herdr-core wrapped anew, and the newest line shows.
    func testAnotherWidthReplacesTheHistory() throws {
        let rig = try Rig(backend: "hc")
        defer { rig.stop() }
        rig.frame(Self.paint(120, rows: rig.window.surface.rows, history: true), full: true)
        rig.window.surface.onScroll?(50)
        XCTAssertTrue(rig.window.state.showsLatest)
        rig.layout(width: 800, height: 300)
        XCTAssertFalse(rig.window.state.showsLatest)
        rig.frame(Self.clear + "\u{1b}[3J" + Self.paint(120, rows: rig.window.surface.rows, history: true), full: true)
        XCTAssertFalse(rig.window.state.showsLatest)
        XCTAssertTrue(rig.text.hasSuffix("line 120"))
        XCTAssertEqual(rig.everything(), (1 ... 120).map { "line \($0)" } + [""])
    }

    /// A channel that opens again (the app was away) starts from what the
    /// computer sends now, not on top of the old lines and modes.
    func testAReopenedChannelStartsEmpty() throws {
        let rig = try Rig(backend: "hc")
        defer { rig.stop() }
        rig.frame(Self.mouse + Self.lines(1 ... 120), full: true)
        rig.open()
        rig.frame(Self.lines(500 ... 700), full: true)
        rig.window.surface.onScroll?(1)
        XCTAssertEqual(rig.scrolls, [], "the mouse was the earlier program's")
        XCTAssertEqual(rig.everything().first, "line 500")
    }

    /// Back from the background, `/term` does not answer: the snapshot is drawn
    /// where the window looks, and nothing scrolls away from it.
    func testTheSnapshotIsNotHiddenBehindEarlierOutput() async throws {
        let rig = try Rig(backend: "hc")
        defer { rig.stop() }
        rig.frame(Self.lines(1 ... 200), full: true)
        await pumpPastQueuedWork()
        rig.window.surface.onScroll?(100)
        rig.window.enteredBackground()
        XCTAssertTrue(rig.text.hasSuffix("line 200"), "the app closed the channel")
        rig.window.becameActive()
        rig.transport.onEvent?(.closed(nil))
        XCTAssertEqual(rig.window.state.phase, .snapshot)
        rig.pageUp()
        XCTAssertTrue(rig.text.hasSuffix("line 200"))
        XCTAssertFalse(rig.window.state.readsBack)
    }

    /// Page Up on a hardware keyboard: SwiftTerm scrolls by itself.
    func testPageUpIsScrollingBackToo() async throws {
        let rig = try Rig(backend: "hc")
        defer { rig.stop() }
        rig.frame(Self.lines(1 ... 200), full: true)
        await pumpPastQueuedWork()
        rig.pageUp()
        XCTAssertTrue(rig.window.state.showsLatest)
        let earlier = rig.text
        XCTAssertFalse(earlier.hasSuffix("line 200"))
        rig.frame("\r\nline 201")
        XCTAssertEqual(rig.text, earlier)
        rig.window.sendRaw([0x1b])
        XCTAssertTrue(rig.text.hasSuffix("line 201"))
        XCTAssertFalse(rig.window.state.showsLatest)
    }

    /// The program takes the mouse while earlier output shows: the drag still
    /// moves what is on screen, and reaches the program from the bottom on.
    func testADragLeavesTheHistoryBeforeItReachesTheProgram() async throws {
        let rig = try Rig(backend: "hc")
        defer { rig.stop() }
        rig.frame(Self.lines(1 ... 200), full: true)
        await pumpPastQueuedWork()
        rig.window.surface.onScroll?(100)
        rig.frame(Self.mouse)
        rig.window.surface.onScroll?(-100)
        XCTAssertTrue(rig.text.hasSuffix("line 200"))
        XCTAssertEqual(rig.scrolls, [])
        XCTAssertFalse(rig.window.state.showsLatest)
        rig.window.surface.onScroll?(3)
        XCTAssertEqual(rig.scrolls, [.scroll(ch: rig.ch, .up, lines: 3)])
    }

    /// The line under the finger is not on the program's screen.
    func testATapWhileReadingBackIsNotAClick() async throws {
        let rig = try Rig(backend: "hc")
        defer { rig.stop() }
        rig.frame(Self.lines(1 ... 200), full: true)
        await pumpPastQueuedWork()
        rig.window.surface.onScroll?(100)
        rig.window.surface.onTap?(2, 3)
        XCTAssertEqual(rig.sent(.mouse), [])
        rig.window.latest()
        rig.window.surface.onTap?(2, 3)
        XCTAssertFalse(rig.sent(.mouse).isEmpty)
    }

    /// VoiceOver's three-finger scroll reaches the history and says where it
    /// ends; herdr-tui's is on the computer, as before.
    func testVoiceOverScrollsThroughTheHistory() async throws {
        let rig = try Rig(backend: "hc")
        defer { rig.stop() }
        rig.frame(Self.lines(1 ... 100), full: true)
        await pumpPastQueuedWork()
        let view = rig.window.surface.view
        XCTAssertFalse(view.accessibilityScroll(.down), "already at the bottom")
        XCTAssertTrue(view.accessibilityScroll(.up))
        XCTAssertTrue(rig.window.state.showsLatest)
        var pages = 1
        while pages < 20, view.accessibilityScroll(.up) { pages += 1 }
        XCTAssertTrue(rig.text.hasPrefix("line 1\n"))
        XCTAssertLessThan(pages, 20, "it ends at the oldest line")
        while pages > 0, view.accessibilityScroll(.next) { pages -= 1 }
        XCTAssertTrue(rig.text.hasSuffix("line 100"))
        XCTAssertFalse(rig.window.state.showsLatest)

        let tui = try Rig(backend: "herdr")
        defer { tui.stop() }
        tui.frame(Self.lines(1 ... 100), full: true)
        XCTAssertFalse(tui.window.surface.view.accessibilityScroll(.up))
        XCTAssertEqual(tui.scrolls, [])
    }

    /// The view's own coordinates begin at the oldest line; a tap means the screen.
    func testATapLandsOnTheScreenBelowTheHistory() throws {
        let rig = try Rig(backend: "hc")
        defer { rig.stop() }
        rig.frame(Self.lines(1 ... 200), full: true)
        let surface = rig.window.surface
        // Without a display the view follows only a scroll.
        surface.scroll(lines: 5)
        surface.scroll(lines: -5)
        let bounds = try XCTUnwrap(surface.view.subviews.first).bounds
        XCTAssertGreaterThan(bounds.minY, 0)
        XCTAssertEqual(surface.cell(at: CGPoint(x: 1, y: bounds.maxY - 1)).row, surface.rows - 1)
        let cell = bounds.height / CGFloat(surface.rows)
        XCTAssertEqual(surface.cell(at: CGPoint(x: 1, y: bounds.maxY - 1 - 5 * cell)).row, surface.rows - 6)
    }

    /// What the daemon puts before a repaint.
    private static let clear = "\u{1b}[0m\u{1b}[H\u{1b}[2J"

    /// A first paint as recorded from hc 0.1.23 for a program that printed
    /// `count` lines, less the line feed the daemon takes out.
    private static func paint(_ count: Int, rows: Int, history: Bool) -> String {
        let modes = ["[!p", "[?2026l", "[?9l", "[?1000l", "[?1001l", "[?1002l", "[?1003l", "[?1004l", "[?1005l", "[?1006l", "[?1015l", "[?1016l",
                     "[?2004l", "[?1l", "[?66l", "[?2031l", "[?2048l", "[=0;1u", "[?1049l", "[?1047l", "[?47l", "[H", "[2J"]
        let tabs = ["[3g"] + [9, 17, 25, 33, 41, 49, 57].flatMap { ["[\($0)G", "H"] } + ["[H"]
        func codes(_ all: [String]) -> String { all.map { "\u{1b}" + $0 }.joined() }
        let top = count + 2 - rows // the cursor's empty row is the last one
        let earlier = history ? lines(1 ... top - 1) + "\u{1b}[0m\r\n" + String(repeating: "\n", count: rows - 1) + codes(["[H", "[2J"]) : ""
        return "\u{18}" + codes(modes) + earlier + codes(tabs) + lines(top ... count) + codes(["[\(rows);1H", "[0m", "[?9001l"])
    }

    private static func lines(_ range: ClosedRange<Int>) -> String {
        range.map { "line \($0)" }.joined(separator: "\r\n")
    }
}

/// An agent's window on a computer with this herdr, opened over a fake `/term`.
@MainActor
private final class Rig {
    let window = AgentWindowController(paneID: "p1", computer: "work-mac")
    let transport = HistoryTransport()
    private(set) var ch = 0
    private let mode: String
    private let suite = "sheepdog.tests.history-\(UUID().uuidString)"
    private let session: SessionViewModel
    private let computer: ComputerModel
    private let hub: TermHub
    private var seq: UInt32 = 0

    init(backend: String, mode: String = "control") throws {
        self.mode = mode
        let defaults = try XCTUnwrap(UserDefaults(suiteName: suite))
        let settings = SettingsStore(defaults: defaults, computers: ComputerStore(defaults: defaults, secrets: InMemorySecretStore()))
        let cache = FileManager.default.temporaryDirectory.appendingPathComponent(suite, isDirectory: true)
        session = SessionViewModel(settings: settings, cache: ConversationCache(directory: cache))
        // Nothing listens on port 1: a request ends at once.
        let endpoint = DaemonEndpoint(host: "127.0.0.1", port: 1)
        computer = ComputerModel(id: "work-mac", name: "Work Mac", addresses: [endpoint.display], certExpires: nil,
                                 connection: ComputerConnection(computerID: "work-mac", address: endpoint.display) { _ in DaemonClient(endpoint: endpoint) },
                                 scheduler: ManualLinkClock(), demand: LinkDemand(isCurrent: false))
        let state = #"{"agents":[],"voice":{"mode":"off","status":"off","muted":false,"stalled":false,"client_connected":false},"herdr_backend":"\#(backend)"}"#
        // As in the app: a computer that has not answered yet takes no keys.
        session.offline.watch(computer)
        computer.accept(try DaemonClient.decoder.decode(DaemonState.self, from: Data(state.utf8)))
        computer.features = ["term"]
        session.fleet.set([computer])
        let transport = self.transport
        hub = TermHub(endpoint: endpoint) { _ in transport }
        session.remoteHubs["work-mac"] = hub
        layout(height: 600)
        window.attach(model: session)
        transport.onEvent?(.text(#"{"type":"term-ready","protocol":1,"limits":{"channels":4},"shell":false}"#))
        ch = try XCTUnwrap(hub.openChannels.first)
        open()
    }

    func stop() {
        window.detach()
        hub.disconnect()
        computer.stop()
        session.fleet.set([])
        UserDefaults.standard.removePersistentDomain(forName: suite)
        try? FileManager.default.removeItem(at: FileManager.default.temporaryDirectory.appendingPathComponent(suite))
    }

    func open() {
        seq = 0
        transport.onEvent?(.text(#"{"type":"term-opened","ch":\#(ch),"pane_id":"p1","mode":"\#(mode)","cols":58,"rows":30,"kind":"agent"}"#))
    }

    func layout(width: CGFloat = 390, height: CGFloat) {
        let view = window.surface.view
        view.frame = CGRect(x: 0, y: 0, width: width, height: height)
        view.layoutIfNeeded()
        view.subviews.first?.layoutIfNeeded()
    }

    func frame(_ text: String, full: Bool = false) {
        seq += 1
        let frame = TermFrame(ch: ch, seq: seq, cols: window.surface.cols, rows: window.surface.rows, full: full, bytes: Array(text.utf8))
        transport.onEvent?(.data(frame.encode()))
    }

    var text: String { window.surface.snapshotText() }
    var scrolls: [TermMessage] { sent(.scroll) }
    func sent(_ type: TermMessage.Kind) -> [TermMessage] {
        transport.texts.compactMap { try? TermMessage.decode(Data($0.utf8)) }.filter { $0.type == type }
    }

    /// What SwiftTerm does for the key.
    func pageUp() { (window.surface.view.subviews.first as? GatedTerminalView)?.pageUp() }

    /// Every line, oldest first, read by scrolling through them.
    func everything() -> [String] {
        let surface = window.surface
        surface.scroll(lines: 10_000)
        var lines: [String] = []
        while surface.readsBack {
            lines.append(surface.accessibilityLines.first ?? "")
            surface.scroll(lines: -1)
        }
        return lines + surface.accessibilityLines
    }
}

@MainActor
private final class HistoryTransport: TermTransport {
    var onEvent: ((TermTransportEvent) -> Void)?
    var texts: [String] = []
    var binary: [Data] = []
    func start() {}
    func send(text: String) { texts.append(text) }
    func send(data: Data) { binary.append(data) }
    func ping(_ completion: @escaping (Bool) -> Void) { completion(true) }
    func close() {}
}
#endif
