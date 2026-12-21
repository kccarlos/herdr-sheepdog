#if os(iOS)
import RemoteDesktopCore
import CoreVideo
import RemoteDesktopInteraction
import SwiftUI
import XCTest
@testable import Sheepdog
@testable import SheepdogKit

/// The screen session page (design PR 6): the toolbar's auto-hide, and the
/// model behind the Metal view, which feeds the sizer driver the pane without
/// the keyboard and the viewport the keyboard as an obstruction.
@MainActor
final class ScreenSessionViewTests: XCTestCase {
    // MARK: Toolbar

    /// A sleep that waits until the test lets it go, and records how long it was asked for.
    private final class Gate: @unchecked Sendable {
        var asked: [Duration] = []
        private var waiting: [CheckedContinuation<Void, Never>] = []
        var sleeping: Int { waiting.count }
        /// Sleeps that ended (see `makeChrome(_:)`).
        private(set) var woke = 0
        func sleep(_ duration: Duration) async {
            asked.append(duration)
            await withCheckedContinuation { waiting.append($0) }
        }
        @MainActor func sleepOnMain(_ duration: Duration) async {
            asked.append(duration)
            await withCheckedContinuation { waiting.append($0) }
            woke += 1
        }
        func releaseFirst() {
            if !waiting.isEmpty { waiting.removeFirst().resume() }
        }
        func release() {
            let all = waiting
            waiting = []
            all.forEach { $0.resume() }
        }
    }

    private func untilSleeping(_ gate: Gate, _ count: Int = 1) async {
        for _ in 0..<1000 where gate.sleeping < count { await Task.yield() }
    }

    /// A chrome whose timer sleeps on the gate and counts each wake on the
    /// main actor: the timer's task runs there too, so once `woke` counts a
    /// wake, the code after that sleep has run.
    private func makeChrome(_ gate: Gate) -> ScreenChrome {
        ScreenChrome(sleep: { @MainActor in await gate.sleepOnMain($0) })
    }

    /// Waits until `count` released timers have run to their end.
    private func untilWoke(_ gate: Gate, _ count: Int, file: StaticString = #filePath, line: UInt = #line) async {
        let deadline = ContinuousClock.now + .seconds(5)
        while gate.woke < count, ContinuousClock.now < deadline { await Task.yield() }
        XCTAssertEqual(gate.woke, count, "the released timer ran", file: file, line: line)
    }

    func testTheToolbarHidesFourSecondsAfterTheLastTouch() async {
        let gate = Gate()
        let chrome = ScreenChrome(sleep: { await gate.sleep($0) })
        XCTAssertTrue(chrome.toolbarShown)
        chrome.touched()
        await untilSleeping(gate)
        XCTAssertEqual(gate.asked, [.seconds(4)])
        XCTAssertTrue(chrome.toolbarShown, "still shown while the 4 s run")
        gate.release()
        await chrome.settle()
        XCTAssertFalse(chrome.toolbarShown)
    }

    func testATouchStartsTheFourSecondsAgain() async {
        let gate = Gate()
        let chrome = makeChrome(gate)
        chrome.touched()
        await untilSleeping(gate)
        chrome.touched()
        await untilSleeping(gate, 2)
        // The first wait ends, but it was replaced: the toolbar stays.
        gate.releaseFirst()
        await untilWoke(gate, 1)
        XCTAssertTrue(chrome.toolbarShown, "an old timer must not hide the toolbar after a newer touch")
        gate.release()
        await chrome.settle()
        XCTAssertFalse(chrome.toolbarShown)
    }

    func testVoiceOverKeepsTheToolbarShown() async {
        let gate = Gate()
        let chrome = makeChrome(gate)
        chrome.touched()
        await untilSleeping(gate)
        chrome.voiceOverRunning = true
        XCTAssertFalse(chrome.isTimerRunning, "VoiceOver on: nothing waits to hide")
        gate.release()
        XCTAssertTrue(chrome.toolbarShown)
        chrome.touched()
        XCTAssertFalse(chrome.isTimerRunning, "no timer runs while VoiceOver is on")
        await untilWoke(gate, 1)
        XCTAssertTrue(chrome.toolbarShown)
        XCTAssertEqual(gate.asked.count, 1, "no timer runs while VoiceOver is on")

        chrome.voiceOverRunning = false
        await untilSleeping(gate)
        gate.release()
        await chrome.settle()
        XCTAssertFalse(chrome.toolbarShown, "VoiceOver off: the 4 s start again")
    }

    func testTheDetailsCardFadesWithTheToolbarAndComesBackWithIt() async {
        let gate = Gate()
        let chrome = ScreenChrome(sleep: { await gate.sleep($0) })
        chrome.showDetails()
        XCTAssertTrue(chrome.detailsShown)
        await untilSleeping(gate)
        gate.release()
        await chrome.settle()
        XCTAssertFalse(chrome.detailsShown)
        XCTAssertFalse(chrome.toolbarShown)
        chrome.touched()
        XCTAssertTrue(chrome.toolbarShown)
        XCTAssertFalse(chrome.detailsShown, "a touch brings the toolbar back, not the card")
    }

    /// Must-fix 1 (review): the badge menu's Show/Hide session details is
    /// the way to close the card while VoiceOver runs.
    func testWithVoiceOverTheDetailsCardStaysUntilTheMenuClosesIt() async {
        let gate = Gate()
        let chrome = ScreenChrome(sleep: { await gate.sleep($0) })
        chrome.voiceOverRunning = true
        chrome.toggleDetails()
        XCTAssertTrue(chrome.detailsShown)
        XCTAssertFalse(chrome.isTimerRunning, "nothing fades while VoiceOver runs")
        chrome.toggleDetails()
        XCTAssertFalse(chrome.detailsShown, "Hide session details closes the card")
        XCTAssertTrue(chrome.toolbarShown)
        XCTAssertEqual(gate.asked, [])
    }

    func testTheHintGetsTheFullFourSecondsFromWhenItAppearsAndGoesWithTheToolbar() async {
        let gate = Gate()
        let chrome = makeChrome(gate)
        chrome.touched()
        await untilSleeping(gate)
        chrome.showHint()   // late in the toolbar's 4 s
        XCTAssertTrue(chrome.hintShown)
        await untilSleeping(gate, 2)
        gate.releaseFirst()
        await untilWoke(gate, 1)
        XCTAssertTrue(chrome.hintShown, "the toolbar's older wait must not take the hint")
        gate.release()
        await chrome.settle()
        XCTAssertFalse(chrome.hintShown)
        XCTAssertFalse(chrome.toolbarShown, "the hint goes with the toolbar")
    }

    /// Decision 4 and review r2 should-fix 4: with VoiceOver the hint is
    /// only announced, and a card shown just before VoiceOver started goes,
    /// since nothing would close it.
    func testWithVoiceOverNoHintCardIsLeftOpen() {
        let chrome = ScreenChrome(sleep: { _ in })
        chrome.showHint()
        XCTAssertTrue(chrome.hintShown)
        chrome.voiceOverRunning = true
        XCTAssertFalse(chrome.hintShown)
        chrome.showHint()
        XCTAssertFalse(chrome.hintShown)
    }

    /// Review r2 should-fix 3: the open badge menu holds the toolbar (its
    /// anchor) past the 4 s. A choice starts the 4 s again; a menu closed by
    /// a tap outside it says nothing (seen on a device), so the hold ends by itself.
    func testAnOpenMenuHoldsTheToolbarPastTheFourSecondsAndThenLetsItGo() async {
        let gate = Gate()
        let chrome = makeChrome(gate)
        chrome.touched()
        await untilSleeping(gate)
        chrome.hold()
        await untilSleeping(gate, 2)
        XCTAssertEqual(gate.asked, [.seconds(4), ScreenChrome.menuHold])
        gate.releaseFirst()   // the 4 s that ran when the menu opened
        await untilWoke(gate, 1)
        XCTAssertTrue(chrome.toolbarShown, "the menu is open")
        gate.release()
        await chrome.settle()
        XCTAssertFalse(chrome.toolbarShown, "closed by a tap outside: the hold ends")
        chrome.hold()
        await untilSleeping(gate)
        chrome.touched()   // a choice
        await untilSleeping(gate, 2)
        XCTAssertEqual(gate.asked.last, .seconds(4))
        gate.release()
        await chrome.settle()
    }

    // MARK: Session model

    private final class Recorder: DisplayConfiguration, @unchecked Sendable {
        var calls: [[VirtualDisplayRequest]] = []
        /// The Mac does not apply the change in time (the iPad rotation of 12-14).
        var timesOut = false
        /// Runs as each change reaches the Mac.
        var onCall: (() -> Void)?
        var limits: DisplayConfigurationLimits { ScreenConnector.highPerformanceLimits }
        func setVirtualDisplays(_ requests: [VirtualDisplayRequest]) async throws {
            calls.append(requests)
            onCall?()
            if timesOut { throw ConnectionFailure.timedOut(phase: .preparingDisplays) }
        }
        func selectPhysicalDisplays(_ selection: PhysicalDisplaySelection) async throws {}
    }

    /// iPhone 13 portrait: 390x844 points with a 47 pt notch and a 34 pt home indicator.
    private let portrait = CGSize(width: 390, height: 844)
    private let portraitInsets = ScreenSizerDriver.PaneInsets(top: 47, bottom: 34)
    private let landscape = CGSize(width: 844, height: 390)
    private let landscapeInsets = ScreenSizerDriver.PaneInsets(top: 0, leading: 47, bottom: 21, trailing: 47)

    /// A connected High Performance session, made here: the vendored
    /// simulator links its own copy of RemoteDesktopCore into this bundle,
    /// and the app's renderer cannot read that copy's frame mailbox.
    private final class FakeSession: RemoteSession, SessionStatisticsSource, @unchecked Sendable {
        final class Sink: InputSink, @unchecked Sendable {
            var events: [InputEvent] = []
            /// The Mac's side of an input event (a wake, here).
            var onSend: ((InputEvent) -> Void)?
            func send(_ event: InputEvent) {
                events.append(event)
                onSend?(event)
            }
        }
        let display = RemoteDisplay(id: DisplayID(1), name: "Virtual", kind: .virtual,
                                    frameInDesktop: PixelRect(x: 0, y: 0, width: 780, height: 1526), scale: 1)
        let sink = Sink()
        let mailbox = FrameMailbox()
        /// suspend, resume and disconnect, in the order they ran.
        var calls: [String] = []
        var eventsAsked = 0
        var eventsEnded = 0
        private var continuations: [AsyncStream<RemoteDesktopCore.SessionEvent>.Continuation] = []
        var mode = SessionMode.highPerformance
        var info: RemoteDesktopCore.SessionInfo {
            RemoteDesktopCore.SessionInfo(backendID: "fake", mode: mode, remoteName: "Mac", securityDescription: "SRP, AES-128",
                        isTunnelled: false, isEncrypted: true, isServerAuthenticated: true)
        }
        var state: RemoteDesktopCore.SessionState { .connected }
        var layout: DesktopLayout { DesktopLayout(generation: 1, displays: [display]) }
        let configuration: any DisplayConfiguration
        init(configuration: any DisplayConfiguration) { self.configuration = configuration }
        var audio: (any AudioOutput)?
        var capabilities: SessionCapabilities {
            var capabilities = SessionCapabilities()
            capabilities.displayConfiguration = .available(configuration)
            capabilities.statistics = .available(self)
            if let audio { capabilities.audio = .available(audio) }
            return capabilities
        }
        func events() -> AsyncStream<RemoteDesktopCore.SessionEvent> {
            eventsAsked += 1
            return AsyncStream { continuation in
                continuation.onTermination = { [weak self] _ in self?.eventsEnded += 1 }
                continuations.append(continuation)
            }
        }
        func send(_ event: RemoteDesktopCore.SessionEvent) { continuations.forEach { $0.yield(event) } }
        func frames(for display: DisplayID) -> FrameMailbox { mailbox }
        private var cursors: [AsyncStream<CursorState>.Continuation] = []
        private var cursorState: CursorState?
        func cursor() -> AsyncStream<CursorState> {
            AsyncStream { continuation in
                if let cursorState { continuation.yield(cursorState) }   // latest-wins, replayed
                cursors.append(continuation)
            }
        }
        /// The Mac's own mouse moved the pointer (desktop pixels).
        func moveCursor(_ position: PixelPoint) {
            var state = cursorState ?? CursorState()
            state.position = position
            state.remoteMoves += 1
            cursorState = state
            cursors.forEach { $0.yield(state) }
        }
        var input: any InputSink { sink }
        /// Slow, so a resume asked right after must wait for it.
        func suspend() async {
            // sleep-ok: fixture delay in a fake: a slow suspend is the case the order check is for
            try? await Task.sleep(for: .milliseconds(50))
            calls.append("suspend")
        }
        func resume() async { calls.append("resume") }
        func disconnect() async { calls.append("disconnect") }
        func statistics() -> AsyncStream<SessionStatistics> {
            AsyncStream { $0.yield(SessionStatistics(videoCodec: "HEVC 4:4:4")) }
        }
    }

    private func connect(_ recorder: Recorder = Recorder()) throws -> (FakeSession, VirtualDisplayRequest) {
        let request = try XCTUnwrap(ScreenSizerDriver.request(
            container: portrait, safeAreaInsets: portraitInsets, deviceScale: 3, limits: ScreenConnector.highPerformanceLimits))
        return (FakeSession(configuration: recorder), request)
    }

    /// A clock that jumps forward by each sleep.
    private final class Clock: @unchecked Sendable { var time = 0.0 }

    private func model(_ session: FakeSession, _ request: VirtualDisplayRequest, _ recorder: Recorder) -> ScreenSessionModel {
        let clock = Clock()
        // The model's own wrapping (logging, waking a sleeping Mac) around the recorder.
        return ScreenSessionModel(session: session, connectedWith: request, deviceScale: 3) { configuration in
            ScreenSizerDriver(configuration: configuration, deviceScale: 3, now: { clock.time }, sleep: { clock.time += $0 })
        }
    }

    private func suiteDefaults() throws -> (UserDefaults, () -> Void) {
        let suite = "ScreenSessionViewTests.\(UUID().uuidString)"
        let defaults = try XCTUnwrap(UserDefaults(suiteName: suite))
        return (defaults, { defaults.removePersistentDomain(forName: suite) })
    }

    /// Mac sound's rails in the model: a voice taking the audio session, the
    /// background and the end each stop the player; a release and the return
    /// start a fresh one.
    func testMacSoundStopsForTheVoiceTheBackgroundAndTheEnd() async throws {
        let (session, request) = try connect()
        session.audio = FakeSoundOutput()
        let (claim, voice) = (VoiceAudioClaim(), NSObject())
        claim.set(false, by: voice)
        var players: [FakeSoundPlayer] = []
        let model = ScreenSessionModel(session: session, connectedWith: request, deviceScale: 3, claim: claim,
                                       makePlayer: { let p = FakeSoundPlayer(); players.append(p); return p })
        model.start()
        model.setSound(true)
        XCTAssertEqual(players.map(\.stops), [0])
        claim.set(true, by: voice)
        await eventually("the voice stops it") { players.map(\.stops) == [1] }
        claim.set(false, by: voice)
        await eventually("a fresh player once the voice ends") { players.map(\.stops) == [1, 0] }
        model.setActive(false)
        XCTAssertEqual(players.map(\.stops), [1, 1], "no sound in the background")
        model.setActive(true)
        await model.stop()
        XCTAssertEqual(players.map(\.stops), [1, 1, 1], "the end stops it")

        // A quiet reconnect turns sound on before start: nothing plays until the claim is read.
        claim.set(true, by: voice)
        let next = ScreenSessionModel(session: session, connectedWith: request, deviceScale: 3, claim: claim,
                                      makePlayer: { let p = FakeSoundPlayer(); players.append(p); return p })
        next.setSound(true)
        next.start()
        XCTAssertEqual(players.count, 3, "no player under a live voice")
        claim.set(false, by: voice)
        await eventually("one player once the voice ends") { players.count == 4 }
        await next.stop()
    }

    /// Decision 3: a session starts in the mode last used on that Mac, and a
    /// switch is kept for it; the debug hook's session (no id) keeps nothing.
    func testTheInputModeIsReadAtTheStartAndKeptPerMac() async throws {
        let (defaults, clean) = try suiteDefaults()
        defer { clean() }
        let record = ScreenInputModeRecord(defaults: defaults)
        record.set(.trackpad, for: "studio")
        let (session, request) = try connect()
        let model = ScreenSessionModel(session: session, connectedWith: request, deviceScale: 3, computerID: "studio", defaults: defaults)
        XCTAssertEqual(model.inputMode, .trackpad)
        XCTAssertEqual(model.touch.mode, .trackpad)
        model.setInputMode(.touch)
        XCTAssertEqual(model.touch.mode, .touch)
        XCTAssertEqual(record.mode(for: "studio"), .touch)
        let debug = ScreenSessionModel(session: session, connectedWith: request, deviceScale: 3, computerID: nil, defaults: defaults)
        debug.setInputMode(.trackpad)
        XCTAssertEqual(debug.touch.mode, .trackpad)
        XCTAssertTrue(defaults.dictionaryRepresentation().keys.filter { $0.hasPrefix("screen.inputMode.") }.isEmpty)
        await model.stop()
        await debug.stop()
    }

    /// Decisions 5 and 6: the ring marks the pointer in Trackpad only, follows
    /// the pointer and the viewport, and the Mac's own pointer moves place it.
    func testTheRingMarksThePointerInTrackpadOnlyAndFollowsTheMacsPointer() async throws {
        let (session, request) = try connect()
        let model = model(session, request, Recorder())
        model.start()
        model.layout(container: portrait, safeAreaInsets: portraitInsets, keyboardHeight: 0)
        XCTAssertTrue(model.ring.isHidden, "Touch: the finger is the pointer")
        session.moveCursor(PixelPoint(x: 390, y: 763))
        for _ in 0..<300 where model.touch.context.pointer != PixelPoint(x: 390, y: 763) { try await Task.sleep(for: .milliseconds(10)) }
        XCTAssertEqual(model.touch.context.pointer, PixelPoint(x: 390, y: 763), "the Mac's own mouse moved the pointer")
        // Zoomed in Touch, then Trackpad: the ring is on the pointer.
        model.touch.handle([TouchSample(id: 0, phase: .began, location: ViewPoint(x: 150, y: 400), timestamp: 1),
                            TouchSample(id: 1, phase: .began, location: ViewPoint(x: 250, y: 400), timestamp: 1)])
        model.touch.handle([TouchSample(id: 0, phase: .moved, location: ViewPoint(x: 100, y: 400), timestamp: 1.05),
                            TouchSample(id: 1, phase: .moved, location: ViewPoint(x: 300, y: 400), timestamp: 1.05)])
        model.touch.handle([TouchSample(id: 0, phase: .ended, location: ViewPoint(x: 100, y: 400), timestamp: 1.1),
                            TouchSample(id: 1, phase: .ended, location: ViewPoint(x: 300, y: 400), timestamp: 1.1)])
        model.setInputMode(.trackpad)
        XCTAssertFalse(model.ring.isHidden)
        func spot() -> CGPoint {
            let point = model.viewport.viewPoint(for: model.touch.context.pointer)
            return CGPoint(x: point.x, y: point.y)
        }
        XCTAssertEqual(model.ring.position, spot())
        let zoomed = model.ring.position
        model.touch.fit()
        XCTAssertNotEqual(model.ring.position, zoomed)
        XCTAssertEqual(model.ring.position, spot(), "the ring follows the viewport")
        model.setInputMode(.touch)
        XCTAssertTrue(model.ring.isHidden)
        await model.stop()
    }

    /// Review must-fix 3: with the keyboard up the Mac key bar covers the
    /// picture too, so the pointer is kept above it, not under it.
    func testWithTheKeyboardUpTheKeyBarIsPartOfTheObstruction() async throws {
        let (session, request) = try connect()
        let model = model(session, request, Recorder())
        model.layout(container: portrait, safeAreaInsets: portraitInsets, keyboardHeight: 291, keyBarHeight: 45)
        XCTAssertEqual(model.viewport.obstructionInsets.bottom, 336)
        model.layout(container: portrait, safeAreaInsets: portraitInsets, keyboardHeight: 0, keyBarHeight: 45)
        XCTAssertEqual(model.viewport.obstructionInsets.bottom, 0, "the bar's last height does not count once the keyboard is down")
        await model.stop()
    }

    func testTheConnectTimeDisplayIsNotAskedForAgain() async throws {
        let recorder = Recorder()
        let (session, request) = try connect(recorder)
        let model = model(session, request, recorder)
        model.layout(container: portrait, safeAreaInsets: portraitInsets, keyboardHeight: 0)
        await model.sizer?.settle()
        XCTAssertEqual(recorder.calls, [])
        await model.stop()
    }

    func testTheKeyboardNeverResizesTheMacDisplayButMovesThePicture() async throws {
        let recorder = Recorder()
        let (session, request) = try connect(recorder)
        let model = model(session, request, recorder)
        model.layout(container: portrait, safeAreaInsets: portraitInsets, keyboardHeight: 0)
        await model.sizer?.settle()
        let before = model.viewport.availableRect
        // The iPhone keyboard with the Mac keys above it: 336 pt from the bottom.
        model.layout(container: portrait, safeAreaInsets: portraitInsets, keyboardHeight: 336)
        await model.sizer?.settle()
        XCTAssertEqual(recorder.calls, [], "the keyboard must not propose a display")
        XCTAssertEqual(model.viewport.obstructionInsets.bottom, 336)
        XCTAssertLessThan(model.viewport.availableRect.height, before.height, "the picture moves above the keyboard")
        model.layout(container: portrait, safeAreaInsets: portraitInsets, keyboardHeight: 0)
        await model.sizer?.settle()
        XCTAssertEqual(recorder.calls, [])
        await model.stop()
    }

    func testRotationAsksForTheLandscapeRetinaDisplayOnce() async throws {
        let recorder = Recorder()
        let (session, request) = try connect(recorder)
        let model = model(session, request, recorder)
        model.layout(container: portrait, safeAreaInsets: portraitInsets, keyboardHeight: 0)
        model.layout(container: landscape, safeAreaInsets: landscapeInsets, keyboardHeight: 0)
        await model.sizer?.settle()
        // Design finding 8: landscape 750x369 points gives 1220x600 at 2x.
        XCTAssertEqual(recorder.calls.map { $0.map(\.pointSize) }, [[PixelSize(width: 1220, height: 600)]])
        XCTAssertEqual(recorder.calls.first?.first?.scale, 2)
        await model.stop()
    }

    /// Fill sizes the Mac's display to the whole screen and draws the picture
    /// edge to edge; Fit, the default, keeps both inside the safe area.
    /// Read at the start for the Mac, and a switch asks for the new display.
    func testFillAsksForTheWholeScreenAndFitForTheSafeArea() async throws {
        let (defaults, clean) = try suiteDefaults()
        defer { clean() }
        ScreenInputModeRecord(defaults: defaults).set(.fill, for: "studio")
        let recorder = Recorder()
        let (session, fitted) = try connect(recorder)
        let filled = try XCTUnwrap(ScreenSizerDriver.request(
            container: portrait, safeAreaInsets: .init(), deviceScale: 3, limits: ScreenConnector.highPerformanceLimits))
        XCTAssertNotEqual(filled.pointSize, fitted.pointSize)
        let clock = Clock()
        let model = ScreenSessionModel(session: session, connectedWith: fitted, deviceScale: 3, computerID: "studio", defaults: defaults) {
            ScreenSizerDriver(configuration: $0, deviceScale: 3, now: { clock.time }, sleep: { clock.time += $0 })
        }
        XCTAssertEqual(model.fit, .fill)
        model.layout(container: portrait, safeAreaInsets: portraitInsets, keyboardHeight: 0)
        await model.sizer?.settle()
        XCTAssertEqual(recorder.calls, [[filled]], "Fill: the display has the whole screen's shape")
        XCTAssertEqual(model.viewport.safeAreaInsets, .zero, "Fill: the picture is drawn under the notch too")
        model.setFit(.fit)
        await model.sizer?.settle()
        XCTAssertEqual(recorder.calls, [[filled], [fitted]], "a switch asks the Mac once, as a rotation does")
        XCTAssertEqual(model.viewport.safeAreaInsets.top, portraitInsets.top)
        XCTAssertEqual(ScreenInputModeRecord(defaults: defaults).fit(for: "studio"), .fit, "kept for this Mac")
        // Turned (iPhone 13): Fill takes the whole 844x390, under the island and the
        // home indicator too (1298x600 at 2x; keeping the side insets would give 1154x600).
        // Fit's landscape (750x369, 1220x600) is testRotationAsksForTheLandscapeRetinaDisplayOnce.
        model.setFit(.fill)
        model.layout(container: landscape, safeAreaInsets: landscapeInsets, keyboardHeight: 0)
        await model.sizer?.settle()
        XCTAssertEqual(recorder.calls.last?.map(\.pointSize), [PixelSize(width: 1298, height: 600)], "Fill: edge to edge when turned too")
        XCTAssertEqual(model.viewport.safeAreaInsets, .zero)
        await model.stop()
    }

    /// iPhone: only a page showing a session turns, never upside down, and
    /// leaving it returns to portrait; the iPad turns every way (the delegate's
    /// answer replaces its Info.plist list too).
    func testOnlyAScreenSessionTurnsTheIPhone() {
        let (page, next) = (UUID(), UUID())
        defer { ScreenRotation.set(page, showing: false); ScreenRotation.set(next, showing: false) }
        XCTAssertEqual(ScreenRotation.orientations(phone: true), .portrait)
        ScreenRotation.set(page, showing: true)
        XCTAssertEqual(ScreenRotation.orientations(phone: true), .allButUpsideDown)
        ScreenRotation.set(next, showing: true)
        ScreenRotation.set(page, showing: false)
        XCTAssertEqual(ScreenRotation.orientations(phone: true), .allButUpsideDown, "a page that goes after the next one came keeps the turn")
        ScreenRotation.set(next, showing: false)
        XCTAssertEqual(ScreenRotation.orientations(phone: true), .portrait, "leaving the session returns to portrait")
        XCTAssertEqual(ScreenRotation.orientations(phone: false), .all)
    }

    /// A rotation the Mac does not apply ends this session as a recoverable
    /// drop, so PR 10 reconnects once, quietly, at the display wanted.
    func testADisplayChangeTheMacDoesNotApplyHandsOverToTheQuietReconnect() async throws {
        let recorder = Recorder()
        recorder.timesOut = true
        let (session, request) = try connect(recorder)
        let model = model(session, request, recorder)
        var ended: [DisconnectReason] = []
        var wanted: [VirtualDisplayRequest] = []
        model.onEnded = { ended.append($0) }
        model.onDisplay = { wanted.append($0) }
        model.start()
        model.layout(container: portrait, safeAreaInsets: portraitInsets, keyboardHeight: 0)
        model.layout(container: landscape, safeAreaInsets: landscapeInsets, keyboardHeight: 0)
        await model.sizer?.settle()
        XCTAssertEqual(wanted, recorder.calls.first)
        XCTAssertEqual(ended.count, 1)
        XCTAssertEqual(ended.first?.isRecoverable, true)
        for _ in 0..<200 where !session.calls.contains("disconnect") { await Task.yield() }
        XCTAssertEqual(session.calls.filter { $0 == "disconnect" }.count, 1)
        XCTAssertEqual(recorder.calls.count, 1, "no retry on the old session")
    }

    private func isShift(_ event: InputEvent, _ phase: KeyEvent.Phase) -> Bool {
        if case .key(let key) = event { key.key == .rightShift && key.phase == phase && key.characters == nil } else { false }
    }

    /// A Mac idle at its lock screen sleeps its displays after about 30 s
    /// and then ignores display changes (12-14): a rotation wakes it first
    /// with a Shift press, which types nothing, and asks once it is awake.
    func testARotationWakesASleepingMacBeforeAskingForTheDisplay() async throws {
        let recorder = Recorder()
        let (session, request) = try connect(recorder)
        let model = model(session, request, recorder)
        var eventsAtCall: [Int] = []
        var asleepAtCall: [Bool] = []
        recorder.onCall = {
            eventsAtCall.append(session.sink.events.count)
            asleepAtCall.append(model.displaysAsleep)
        }
        // Only the Mac's answer ends the wait here, never the limit.
        model.wake.limit = .seconds(30)
        model.start()
        session.send(.notice(.remoteDisplaysAsleep(true)))
        for _ in 0..<200 where !model.displaysAsleep { await Task.yield() }
        XCTAssertTrue(model.displaysAsleep, "the note shows while the displays sleep")
        model.layout(container: landscape, safeAreaInsets: landscapeInsets, keyboardHeight: 0)
        await pump("the Shift press") { session.sink.events.count == 2 }
        await pumpPastQueuedWork()
        XCTAssertEqual(recorder.calls.count, 0, "the change waits while the Mac sleeps")
        // The Mac wakes a little after the Shift comes up, as a real one does.
        session.send(.notice(.remoteDisplaysAsleep(false)))
        await model.sizer?.settle()
        XCTAssertEqual(recorder.calls.count, 1)
        XCTAssertEqual(session.sink.events.count, 2, "one Shift press")
        XCTAssertTrue(isShift(session.sink.events[0], .down) && isShift(session.sink.events[1], .up))
        XCTAssertEqual(eventsAtCall, [2], "the wake reaches the Mac before the display change")
        XCTAssertEqual(asleepAtCall, [false], "the change waited for the Mac to wake")
        await model.stop()
    }

    /// A Mac that never says it woke still gets the change, after the limit
    /// (1 s in the app, 300 ms here).
    func testAMacThatStaysAsleepGetsTheChangeAfterTheLimit() async throws {
        let recorder = Recorder()
        let (session, request) = try connect(recorder)
        let model = model(session, request, recorder)
        model.wake.limit = .milliseconds(300)
        model.start()
        session.send(.notice(.remoteDisplaysAsleep(true)))
        for _ in 0..<200 where !model.displaysAsleep { await Task.yield() }
        let before = ContinuousClock.now
        model.layout(container: landscape, safeAreaInsets: landscapeInsets, keyboardHeight: 0)
        await model.sizer?.settle()
        XCTAssertEqual(recorder.calls.count, 1)
        // A sleep never ends early, so only the lower bound is exact; the
        // upper one only catches a wait that never ends.
        XCTAssertGreaterThanOrEqual(ContinuousClock.now - before, .milliseconds(290), "waited for the wake")
        XCTAssertLessThan(ContinuousClock.now - before, .seconds(3), "waited too long")
        await model.stop()
    }

    /// An awake Mac gets the Shift too (its displays could fall asleep during
    /// the change) but no wait.
    func testAnAwakeMacGetsAShiftAndNoWaitBeforeADisplayChange() async throws {
        let recorder = Recorder()
        let (session, request) = try connect(recorder)
        let model = model(session, request, recorder)
        var eventsAtCall: [Int] = []
        recorder.onCall = { eventsAtCall.append(session.sink.events.count) }
        model.start()
        let before = ContinuousClock.now
        model.layout(container: landscape, safeAreaInsets: landscapeInsets, keyboardHeight: 0)
        await model.sizer?.settle()
        XCTAssertEqual(recorder.calls.count, 1)
        XCTAssertEqual(eventsAtCall, [2])
        XCTAssertLessThan(ContinuousClock.now - before, .milliseconds(500), "waited for an awake Mac")
        await model.stop()
    }

    /// The note's button: a Shift press, nothing typed.
    func testTapToWakeSendsAShiftPress() async throws {
        let recorder = Recorder()
        let (session, request) = try connect(recorder)
        let model = model(session, request, recorder)
        model.start()
        model.wakeDisplays()
        XCTAssertEqual(session.sink.events.count, 2)
        XCTAssertTrue(isShift(session.sink.events[0], .down) && isShift(session.sink.events[1], .up))
        await model.stop()
    }

    func testAnAppliedDisplayIsWhatAReconnectAsksFor() async throws {
        let recorder = Recorder()
        let (session, request) = try connect(recorder)
        let model = model(session, request, recorder)
        var wanted: [VirtualDisplayRequest] = []
        model.onDisplay = { wanted.append($0) }
        model.start()
        model.layout(container: landscape, safeAreaInsets: landscapeInsets, keyboardHeight: 0)
        await model.sizer?.settle()
        XCTAssertEqual(wanted, recorder.calls.first)
        XCTAssertNil(model.ended)
        await model.stop()
    }

    func testTheLockedMacIsANoticeAndTheCodecFillsTheDetails() async throws {
        let recorder = Recorder()
        let (session, request) = try connect(recorder)
        let model = model(session, request, recorder)
        model.start()
        session.send(.notice(.remoteScreenLocked(true)))
        for _ in 0..<300 where !(model.screenLocked && model.codec != nil) { try await Task.sleep(for: .milliseconds(10)) }
        XCTAssertTrue(model.screenLocked)
        XCTAssertEqual(model.codec, "HEVC 4:4:4")
        XCTAssertTrue(model.details.contains("High Performance"))
        XCTAssertTrue(model.details.contains("HEVC 4:4:4"))
        XCTAssertTrue(model.badgeAccessibilityLabel.hasPrefix("High Performance, HEVC 4:4:4,"))
        session.send(.notice(.remoteScreenLocked(false)))
        for _ in 0..<300 where model.screenLocked { try await Task.sleep(for: .milliseconds(10)) }
        XCTAssertFalse(model.screenLocked)
        await model.stop()
    }

    /// A session that fell back says so after the card fades: the badge, what
    /// VoiceOver reads and announces, and the card's note; no Mac sound.
    /// High Performance shows none of it.
    func testStandardIsNamedOnTheBadgeAndExplained() throws {
        let recorder = Recorder()
        let (session, request) = try connect(recorder)
        session.mode = .standard
        session.audio = FakeSoundOutput()   // even if a back end offered sound, Standard has none
        let standard = model(session, request, recorder)
        XCTAssertEqual(standard.badgeText, ScreenSessionView.name(standard.inputMode) + " · Standard")
        XCTAssertTrue(standard.badgeAccessibilityLabel.hasPrefix("Standard"), standard.badgeAccessibilityLabel)
        let note = try XCTUnwrap(standard.standardNote)
        // Privacy first: at the largest text the card scrolls, and only its first lines show.
        XCTAssertTrue(note.hasPrefix("People at the Mac can see this screen"), note)
        for fact in ["Standard", "no Mac sound", "show the screen again"] { XCTAssertTrue(note.contains(fact), fact) }
        XCTAssertEqual(standard.standardAnnouncement(mac: "Studio Mac"),
                       "Studio Mac in Standard: people at the Mac can see the screen, and there is no Mac sound.")
        XCTAssertFalse(standard.soundAvailable)

        let (fast, _) = try connect(recorder)
        fast.audio = FakeSoundOutput()
        let highPerformance = model(fast, request, recorder)
        XCTAssertTrue(highPerformance.soundAvailable)
        XCTAssertEqual(highPerformance.badgeText, ScreenSessionView.name(highPerformance.inputMode))
        XCTAssertNil(highPerformance.standardNote)
        XCTAssertNil(highPerformance.standardAnnouncement(mac: "Studio Mac"))
    }

    /// The real-Mac UI tests' sign-in: typed once, at once when the Mac asks
    /// for its password, else 2 s after the first picture (in High
    /// Performance the Mac never asks); a later notice types nothing more.
    func testTheTestSignInTypesOnceWhenTheMacAsksOrAfterTheFirstPicture() async throws {
        let recorder = Recorder()
        func typed(_ session: FakeSession) -> [String] { session.sink.events.compactMap { if case .text(let text) = $0 { text } else { nil } } }
        let (asking, request) = try connect(recorder)
        let first = model(asking, request, recorder)
        first.testPassword = "not-a-real-password"
        first.start()
        asking.send(.notice(.remoteSecureInput(true)))
        for _ in 0..<100 where typed(asking).isEmpty { try await Task.sleep(for: .milliseconds(10)) }
        XCTAssertEqual(typed(asking), ["not-a-real-password"], "at once when the Mac asks")
        await first.stop()

        let (silent, _) = try connect(recorder)
        let second = model(silent, request, recorder)
        second.testPassword = "not-a-real-password"
        second.testUnlockFallback = .milliseconds(100)
        second.start()
        for _ in 0..<500 where typed(silent).isEmpty { try await Task.sleep(for: .milliseconds(10)) }
        XCTAssertEqual(typed(silent), ["not-a-real-password"], "after the first picture when the Mac never asks")
        silent.send(.notice(.remoteSecureInput(true)))
        silent.send(.notice(.remoteScreenLocked(true)))
        for _ in 0..<300 where !second.screenLocked { try await Task.sleep(for: .milliseconds(10)) }
        XCTAssertEqual(typed(silent), ["not-a-real-password"], "once")
        await second.stop()
    }

    /// The run script's lock check is a one-time token: the password goes only
    /// to the first session of a process, within 60 s of the check.
    func testTheTestSignInTokenIsFreshAndForTheFirstSessionOnly() {
        let checked = 1_800_000_000.0
        func password(_ token: String?, after seconds: Double, firstSession: Bool = true) -> String? {
            var environment = ["SHEEPDOG_SCREEN_TEST_PASSWORD": "not-a-real-password"]
            environment["SHEEPDOG_SCREEN_TEST_UNLOCK"] = token
            return ScreenTestUnlock.password(environment: environment, now: Date(timeIntervalSince1970: checked + seconds),
                                             firstSession: firstSession)
        }
        XCTAssertEqual(password(String(Int(checked)), after: 30), "not-a-real-password", "a fresh check")
        XCTAssertNil(password(String(Int(checked)), after: 61), "a stale check types nothing")
        XCTAssertNil(password(String(Int(checked)), after: 30, firstSession: false), "a second session types nothing")
        XCTAssertNil(password(nil, after: 0), "no token types nothing")
        XCTAssertNil(password("1", after: 0), "the old flag is no token")
    }

    func testKeysReachTheMacAndMarkTheTouchToFrameInterval() async throws {
        let recorder = Recorder()
        let (session, request) = try connect(recorder)
        let model = model(session, request, recorder)
        model.start()
        model.keys.press(.escape)
        for _ in 0..<300 where session.sink.events.isEmpty { try await Task.sleep(for: .milliseconds(10)) }
        XCTAssertFalse(session.sink.events.isEmpty)
        XCTAssertGreaterThan(model.inputsMarked, 0)
        await model.stop()
    }

    func testATapOnThePictureClicksTheMac() async throws {
        let recorder = Recorder()
        let (session, request) = try connect(recorder)
        let model = model(session, request, recorder)
        model.start()
        model.layout(container: portrait, safeAreaInsets: portraitInsets, keyboardHeight: 0)
        XCTAssertGreaterThan(model.viewport.contentFrame.width, 0, "the touch input knows the display")
        let middle = ViewPoint(x: 195, y: 422)
        model.touch.handle([TouchSample(id: 0, phase: .began, location: middle, timestamp: 1)])
        model.touch.handle([TouchSample(id: 0, phase: .ended, location: middle, timestamp: 1.05)])
        await model.touch.settle()
        for _ in 0..<300 where session.sink.events.isEmpty { try await Task.sleep(for: .milliseconds(10)) }
        XCTAssertFalse(session.sink.events.isEmpty)
        await model.stop()
    }

    /// Board 6 note 4: closing the iPad window ends the session like Done. Done
    /// stops it and then closes the window, which stops it again: one disconnect,
    /// and no display change after it.
    func testClosingTheWindowAfterDoneEndsTheSessionOnce() async throws {
        let recorder = Recorder()
        let (session, request) = try connect(recorder)
        let model = model(session, request, recorder)
        model.start()
        await model.stop()
        await model.stop()
        XCTAssertEqual(session.calls.filter { $0 == "disconnect" }.count, 1)
        model.layout(container: landscape, safeAreaInsets: landscapeInsets, keyboardHeight: 0)
        await model.sizer?.settle()
        XCTAssertEqual(recorder.calls, [], "a closed window asks the Mac for nothing")
    }

    /// The picture fills the whole screen, under the notch and the home
    /// indicator; a touch must land on the Mac where that picture shows it.
    /// The touch surface once sat inside the safe area and laid the viewport
    /// out for its own smaller bounds: the picture was stretched and taps on
    /// an iPhone 13 landed about 21 pt off.
    func testATouchLandsOnThePixelThePictureShowsThere() async throws {
        let recorder = Recorder()
        let (session, request) = try connect(recorder)
        let model = model(session, request, recorder)
        let host = UIHostingController(rootView: ScreenSessionView(model: model, macName: "Mac", onDone: {}))
        host.additionalSafeAreaInsets = UIEdgeInsets(top: 47, left: 0, bottom: 34, right: 0)
        let window = UIWindow(windowScene: try XCTUnwrap(UIApplication.shared.connectedScenes.first as? UIWindowScene))
        window.frame = CGRect(origin: .zero, size: portrait)
        window.rootViewController = host
        window.isHidden = false
        defer { window.isHidden = true }
        // Laid out: both views are in, and the touch input has the display
        // for the surface's whole size.
        await pump("the session page laid out") {
            window.layoutIfNeeded()
            guard let surface = Self.find(ScreenTouchView.self, in: window), Self.find(ScreenDisplayView.self, in: window) != nil else { return false }
            let viewport = model.touch.context.viewport
            return viewport.contentFrame.width > 0
                && CGSize(width: viewport.viewSize.width, height: viewport.viewSize.height) == surface.bounds.size
        }
        let picture = try XCTUnwrap(Self.find(ScreenDisplayView.self, in: window))
        let surface = try XCTUnwrap(Self.find(ScreenTouchView.self, in: window))
        let viewport = model.touch.context.viewport
        XCTAssertGreaterThan(viewport.contentFrame.width, 0, "the touch input knows the display")
        XCTAssertEqual(model.viewport, viewport, "the picture is drawn with the viewport touches map through")

        let layer = picture.bounds.size
        for point in [CGPoint(x: 195, y: 200), CGPoint(x: 100, y: 422), CGPoint(x: 300, y: 650)] {
            let touched = surface.convert(point, from: window)
            let landed = viewport.remotePoint(for: ViewPoint(x: touched.x, y: touched.y))
            // The renderer draws contentFrame, in viewSize points, stretched over the layer.
            let drawn = picture.convert(point, from: window)
            let x = (drawn.x * viewport.viewSize.width / layer.width - viewport.contentFrame.x) / viewport.scale
            let y = (drawn.y * viewport.viewSize.height / layer.height - viewport.contentFrame.y) / viewport.scale
            XCTAssertEqual(landed.x, x, accuracy: 1, "x at \(point)")
            XCTAssertEqual(landed.y, y, accuracy: 1, "y at \(point)")
        }
        await model.stop()
    }

    private static func find<V: UIView>(_ type: V.Type, in view: UIView) -> V? {
        if let match = view as? V { return match }
        for child in view.subviews { if let match = find(type, in: child) { return match } }
        return nil
    }

    func testTheSessionEndingOnTheMacIsReported() async throws {
        let recorder = Recorder()
        let (session, request) = try connect(recorder)
        let model = model(session, request, recorder)
        model.start()
        session.send(.stateChanged(.disconnected(.remoteClosed(detail: nil))))
        for _ in 0..<300 where model.ended == nil { try await Task.sleep(for: .milliseconds(10)) }
        XCTAssertEqual(model.ended, .remoteClosed(detail: nil))
        XCTAssertFalse(model.keys.isConnected, "the Mac keys dim when the session ends")
        for _ in 0..<300 where session.eventsEnded == 0 { try await Task.sleep(for: .milliseconds(10)) }
        XCTAssertEqual(session.eventsEnded, 1, "an ended session is torn down, not left drawing")
        XCTAssertEqual(session.calls, ["disconnect"])
    }

    // MARK: Lifecycle

    func testStartingTwiceListensOnce() async throws {
        let recorder = Recorder()
        let (session, request) = try connect(recorder)
        let model = model(session, request, recorder)
        model.start()
        model.start()
        XCTAssertEqual(session.eventsAsked, 1, "a second onAppear must not handle every event twice")
        await model.stop()
    }

    func testTheBackgroundSuspendsDrawingAndTheSessionInOrder() async throws {
        let recorder = Recorder()
        let (session, request) = try connect(recorder)
        let model = model(session, request, recorder)
        model.start()
        model.setActive(false)
        XCTAssertTrue(model.renderer.isDrawingSuspended, "iOS ends an app that draws in the background")
        model.setActive(true)
        XCTAssertFalse(model.renderer.isDrawingSuspended)
        await model.stop()
        XCTAssertEqual(session.calls, ["suspend", "resume", "disconnect"], "a quick away and back must not end suspended")
    }

    func testStopEndsEverythingOnce() async throws {
        let recorder = Recorder()
        let (session, request) = try connect(recorder)
        let model = model(session, request, recorder)
        model.start()
        model.layout(container: portrait, safeAreaInsets: portraitInsets, keyboardHeight: 0)
        await model.sizer?.settle()
        session.mailbox.publish(try frame(4))
        for _ in 0..<300 where !model.renderer.hasFrame { try await Task.sleep(for: .milliseconds(10)) }
        XCTAssertEqual(model.renderer.lastFramePixelSize, PixelSize(width: 4, height: 4))

        await model.stop()
        await model.stop()
        XCTAssertEqual(session.calls, ["disconnect"], "disconnected once")
        for _ in 0..<300 where session.eventsEnded == 0 { try await Task.sleep(for: .milliseconds(10)) }
        XCTAssertEqual(session.eventsEnded, 1, "the event task is cancelled")
        model.layout(container: landscape, safeAreaInsets: landscapeInsets, keyboardHeight: 0)
        await model.sizer?.settle()
        XCTAssertEqual(recorder.calls, [], "a stopped sizer asks the Mac for nothing")
        session.mailbox.publish(try frame(8))
        // The frame is still in the mailbox: nothing takes frames any more.
        let left = await Self.next(session.mailbox)
        XCTAssertEqual(left?.pixelSize, PixelSize(width: 8, height: 8), "a stopped renderer takes no frames")
        XCTAssertEqual(model.renderer.lastFramePixelSize, PixelSize(width: 4, height: 4), "a stopped renderer takes no frames")
        model.setActive(false)
        XCTAssertFalse(model.renderer.isDrawingSuspended, "nothing to suspend once stopped")
    }

    /// The mailbox's next frame, or nil if none comes in 5 s (a deadline only
    /// bounds a failure: a frame left in the mailbox comes back at once).
    private static func next(_ mailbox: FrameMailbox) async -> DisplayFrame? {
        final class Box: @unchecked Sendable { var frame: DisplayFrame?; var done = false }
        let box = Box()
        let reading = Task { @MainActor in
            box.frame = await mailbox.next()
            box.done = true
        }
        let deadline = ContinuousClock.now + .seconds(5)
        while !box.done, ContinuousClock.now < deadline { try? await Task.sleep(for: .milliseconds(10)) }
        reading.cancel()
        await reading.value
        return box.frame
    }

    private func frame(_ side: Int) throws -> DisplayFrame {
        var buffer: CVPixelBuffer?
        let attributes = [kCVPixelBufferIOSurfacePropertiesKey: [:] as CFDictionary, kCVPixelBufferMetalCompatibilityKey: true] as CFDictionary
        CVPixelBufferCreate(nil, side, side, kCVPixelFormatType_32BGRA, attributes, &buffer)
        let size = PixelSize(width: side, height: side)
        return DisplayFrame(display: DisplayID(1), surface: .adopting(try XCTUnwrap(buffer)), pixelSize: size, damage: .full(size), layoutGeneration: 1)
    }

    func testACancelledConnectDisconnectsTheLateSession() async throws {
        let (session, _) = try connect()
        let late = Task { await ScreenConnectView.keep(session) }
        late.cancel()
        let kept = await late.value
        XCTAssertFalse(kept)
        XCTAssertEqual(session.calls, ["disconnect"], "the Mac must not keep a session nobody shows")
        let kept2 = await Task { await ScreenConnectView.keep(session) }.value
        XCTAssertTrue(kept2)
        XCTAssertEqual(session.calls, ["disconnect"])
    }

    /// A turned iPhone's keyboard guide lags at the old safe area (34 over 20):
    /// that is no keyboard, so no key bar and no obstruction.
    func testOnlyAKeyboardTypingToTheMacCounts() {
        XCTAssertEqual(ScreenDisplayView.keyboardHeight(covered: 34, safeBottom: 20, typing: false), 0)
        XCTAssertEqual(ScreenDisplayView.keyboardHeight(covered: 180, safeBottom: 20, typing: true), 180)
        XCTAssertEqual(ScreenDisplayView.keyboardHeight(covered: 20, safeBottom: 20, typing: true), 0, "the safe area alone")
    }

    /// Privacy 4: keys to the Mac learn nothing, and while the Mac's lock
    /// screen asks for its password they are secure entry: the system
    /// keyboard only, no dictation, no predictions.
    func testTheMacKeyboardLearnsNothingAndIsSecureWhileTheMacIsLocked() {
        let view = ScreenDisplayView()
        XCTAssertEqual(view.inlinePredictionType, .no)
        XCTAssertEqual(view.autocorrectionType, .no)
        XCTAssertFalse(view.isSecureTextEntry)
        view.follow(locked: true)
        XCTAssertTrue(view.isSecureTextEntry)
        view.follow(locked: false)
        XCTAssertFalse(view.isSecureTextEntry)
    }

    /// Pinyin, Japanese kana and other input methods compose with marked
    /// text: the word being spelt stays on the iPhone and only the chosen
    /// character goes to the Mac, once. The Mac types a key code for each
    /// character it is sent (中 and emoji came out as Latin letters), so
    /// anything beyond ASCII is pasted, a quick run as one paste; ASCII, ⏎ and
    /// ⌫ stay keys, in order. A password field gets nothing beyond ASCII.
    func testTypedTextGoesAsKeysOrOnePasteInOrder() async throws {
        let sink = RecordingInputSink()
        var pasted: [String] = []
        var refused = 0
        let view = ScreenDisplayView()
        view.keys = ScreenKeySender(sink: sink, hold: { _ in })
        view.paste = { pasted.append($0); sink.send(.text("<paste>")) }
        view.refuse = { refused += 1 }
        let input = try XCTUnwrap(view as UIResponder as? UITextInput, "the view takes marked text")
        // Picked from the candidate bar: the system ends the composition.
        input.setMarkedText("zh", selectedRange: NSRange(location: 2, length: 0))
        input.setMarkedText("zhong", selectedRange: NSRange(location: 5, length: 0))
        XCTAssertNotNil(input.markedTextRange)
        await view.sent()
        XCTAssertEqual(sink.events, [], "nothing goes out while composing")
        input.setMarkedText("中", selectedRange: NSRange(location: 1, length: 0))
        input.unmarkText()
        XCTAssertNil(input.markedTextRange)
        let caret = try XCTUnwrap(input.selectedTextRange)
        XCTAssertEqual(input.offset(from: input.endOfDocument, to: caret.start), 0, "the caret is not past the empty document")
        // Committed by inserting over the composition; ⌫ while composing edits it.
        input.setMarkedText("wen", selectedRange: NSRange(location: 3, length: 0))
        input.deleteBackward()
        XCTAssertEqual(input.text(in: try XCTUnwrap(input.markedTextRange)), "we")
        input.insertText("文")
        // A composition deleted to nothing sends nothing; keys typed behind a paste wait for it.
        input.setMarkedText("a", selectedRange: NSRange(location: 1, length: 0))
        input.deleteBackward()
        XCTAssertNil(input.markedTextRange)
        input.unmarkText()
        input.insertText("a")
        input.insertText("👍")
        input.insertText("😀")
        input.insertText("\n")
        input.deleteBackward()
        await view.sent()
        XCTAssertEqual(pasted, ["中文", "👍😀"], "a run typed before its paste starts is one paste")
        let keys = KeyTranslator()
        XCTAssertEqual(sink.events, [.text("<paste>"), .text("a"), .text("<paste>")]
                       + keys.events(forInsertedText: "\n", modifiers: []) + keys.eventsForDeleteBackward(modifiers: []))
        // A word left composing when the keyboard closes is dropped: ⌫ then reaches the Mac.
        input.setMarkedText("ni", selectedRange: NSRange(location: 2, length: 0))
        _ = view.resignFirstResponder()
        XCTAssertNil(input.markedTextRange)
        let before = sink.events.count
        input.deleteBackward()
        XCTAssertEqual(Array(sink.events.dropFirst(before)), keys.eventsForDeleteBackward(modifiers: []))
        // Typed for the field before and still queued when secure typing turns on: dropped, and said.
        input.insertText("😀")
        view.follow(locked: false, secureInput: true)
        await view.sent()
        XCTAssertEqual(pasted, ["中文", "👍😀"], "a queued paste went to the secure field")
        XCTAssertEqual(refused, 1)
        // A password field (secure input) or the lock screen: ASCII goes as keys, nothing else
        // is sent or pasted, and the app says so. A word being spelt is dropped.
        for (locked, secure) in [(false, true), (true, false)] {
            view.follow(locked: false, secureInput: false)
            input.setMarkedText("ni", selectedRange: NSRange(location: 2, length: 0))
            view.follow(locked: locked, secureInput: secure)
            XCTAssertNil(input.markedTextRange, "locked \(locked) secure \(secure)")
            input.insertText("é")
            input.insertText("x")
            await view.sent()
            XCTAssertEqual(pasted, ["中文", "👍😀"])
            XCTAssertEqual(sink.events.last, .text("x"))
        }
        XCTAssertEqual(refused, 3)
    }

    // MARK: The Show screen request

    func testRemovingAComputerForgetsItsInputMode() async throws {
        let (defaults, clean) = try suiteDefaults()
        let cacheDir = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
        defer { clean(); try? FileManager.default.removeItem(at: cacheDir) }
        let store = ComputerStore(defaults: defaults, secrets: InMemorySecretStore())
        let model = SessionViewModel(settings: SettingsStore(defaults: defaults, computers: store), cache: ConversationCache(directory: cacheDir))
        defer { model.fleet.set([]) }
        model.screenCredentials = MemoryScreenCredentialStore()
        // A closed port: the best-effort unpair fails at once.
        store.save(PairedComputer(daemonID: "d1", name: "Studio", addresses: ["127.0.0.1:1"], pin: "pin",
                                  deviceID: "dev", pairedAt: Date(timeIntervalSince1970: 0)), address: "127.0.0.1:1")
        let record = ScreenInputModeRecord(defaults: defaults)
        record.set(.trackpad, for: "d1")
        await model.removeComputer("d1")
        XCTAssertEqual(record.mode(for: "d1"), .touch, "paired again, it starts in Touch")
    }

    func testTheScreenRequestIsTakenAndClearedAtOnce() throws {
        let suite = "ScreenSessionViewTests.\(UUID().uuidString)"
        let defaults = try XCTUnwrap(UserDefaults(suiteName: suite))
        let cacheDir = FileManager.default.temporaryDirectory.appendingPathComponent(suite)
        defer {
            defaults.removePersistentDomain(forName: suite)
            try? FileManager.default.removeItem(at: cacheDir)
        }
        let store = ComputerStore(defaults: defaults, secrets: InMemorySecretStore())
        let model = SessionViewModel(settings: SettingsStore(defaults: defaults, computers: store), cache: ConversationCache(directory: cacheDir))
        let credential = ScreenCredential(account: "studio", password: "pw")

        model.screenHandoff.offer(credential, for: "gone")
        XCTAssertNil(ScreenOpen.take(from: model))
        XCTAssertNil(model.screenHandoff.computerID, "cleared even when the computer has gone")

        store.save(PairedComputer(daemonID: "d1", name: "Studio", addresses: ["192.0.2.10:7777"], pin: "pin",
                                  deviceID: "dev", pairedAt: Date(timeIntervalSince1970: 0)), address: "192.0.2.10:7777")
        model.screenHandoff.offer(credential, for: "d1")
        let open = try XCTUnwrap(ScreenOpen.take(from: model))
        XCTAssertEqual(model.screenHandoff, ScreenHandoff(), "the password does not linger on the model")
        XCTAssertEqual(open.credential, credential)
        XCTAssertEqual(open.hosts.first, "192.0.2.10")
        XCTAssertNil(ScreenOpen.take(from: model), "taken once")
    }
}
#endif
