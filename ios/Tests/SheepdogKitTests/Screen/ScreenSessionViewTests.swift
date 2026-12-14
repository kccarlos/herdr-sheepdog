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
        func sleep(_ duration: Duration) async {
            asked.append(duration)
            await withCheckedContinuation { waiting.append($0) }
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
        let chrome = ScreenChrome(sleep: { await gate.sleep($0) })
        chrome.touched()
        await untilSleeping(gate)
        chrome.touched()
        await untilSleeping(gate, 2)
        // The first wait ends, but it was replaced: the toolbar stays.
        gate.releaseFirst()
        for _ in 0..<100 { await Task.yield() }
        XCTAssertTrue(chrome.toolbarShown, "an old timer must not hide the toolbar after a newer touch")
        gate.release()
        await chrome.settle()
        XCTAssertFalse(chrome.toolbarShown)
    }

    func testVoiceOverKeepsTheToolbarShown() async {
        let gate = Gate()
        let chrome = ScreenChrome(sleep: { await gate.sleep($0) })
        chrome.touched()
        await untilSleeping(gate)
        chrome.voiceOverRunning = true
        XCTAssertFalse(chrome.isTimerRunning, "VoiceOver on: nothing waits to hide")
        gate.release()
        XCTAssertTrue(chrome.toolbarShown)
        chrome.touched()
        XCTAssertFalse(chrome.isTimerRunning, "no timer runs while VoiceOver is on")
        for _ in 0..<100 { await Task.yield() }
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

    func testWithVoiceOverTheDetailsCardStaysUntilTheBadgeClosesIt() async {
        let gate = Gate()
        let chrome = ScreenChrome(sleep: { await gate.sleep($0) })
        chrome.voiceOverRunning = true
        chrome.toggleDetails()
        XCTAssertTrue(chrome.detailsShown)
        XCTAssertFalse(chrome.isTimerRunning, "nothing fades while VoiceOver runs")
        chrome.toggleDetails()
        XCTAssertFalse(chrome.detailsShown, "the badge closes the card")
        XCTAssertTrue(chrome.toolbarShown)
        XCTAssertEqual(gate.asked, [])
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
        var info: RemoteDesktopCore.SessionInfo {
            RemoteDesktopCore.SessionInfo(backendID: "fake", mode: .highPerformance, remoteName: "Mac", securityDescription: "SRP, AES-128",
                        isTunnelled: false, isEncrypted: true, isServerAuthenticated: true)
        }
        var state: RemoteDesktopCore.SessionState { .connected }
        var layout: DesktopLayout { DesktopLayout(generation: 1, displays: [display]) }
        let configuration: any DisplayConfiguration
        init(configuration: any DisplayConfiguration) { self.configuration = configuration }
        var capabilities: SessionCapabilities {
            var capabilities = SessionCapabilities()
            capabilities.displayConfiguration = .available(configuration)
            capabilities.statistics = .available(self)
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
        func cursor() -> AsyncStream<CursorState> { AsyncStream { _ in } }
        var input: any InputSink { sink }
        /// Slow, so a resume asked right after must wait for it.
        func suspend() async {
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
        // The Mac wakes a little after the Shift comes up, as a real one does.
        session.sink.onSend = { [weak session, self] in
            guard isShift($0, .up) else { return }
            Task { @MainActor in
                try? await Task.sleep(for: .milliseconds(200))
                session?.send(.notice(.remoteDisplaysAsleep(false)))
            }
        }
        model.start()
        session.send(.notice(.remoteDisplaysAsleep(true)))
        for _ in 0..<200 where !model.displaysAsleep { await Task.yield() }
        XCTAssertTrue(model.displaysAsleep, "the note shows while the displays sleep")
        model.layout(container: landscape, safeAreaInsets: landscapeInsets, keyboardHeight: 0)
        await model.sizer?.settle()
        XCTAssertEqual(recorder.calls.count, 1)
        XCTAssertEqual(session.sink.events.count, 2, "one Shift press")
        XCTAssertTrue(isShift(session.sink.events[0], .down) && isShift(session.sink.events[1], .up))
        XCTAssertEqual(eventsAtCall, [2], "the wake reaches the Mac before the display change")
        XCTAssertEqual(asleepAtCall, [false], "the change waited for the Mac to wake")
        await model.stop()
    }

    /// A Mac that never says it woke still gets the change, after the 1 s limit.
    func testAMacThatStaysAsleepGetsTheChangeAfterTheLimit() async throws {
        let recorder = Recorder()
        let (session, request) = try connect(recorder)
        let model = model(session, request, recorder)
        model.start()
        session.send(.notice(.remoteDisplaysAsleep(true)))
        for _ in 0..<200 where !model.displaysAsleep { await Task.yield() }
        let before = ContinuousClock.now
        model.layout(container: landscape, safeAreaInsets: landscapeInsets, keyboardHeight: 0)
        await model.sizer?.settle()
        XCTAssertEqual(recorder.calls.count, 1)
        XCTAssertGreaterThanOrEqual(ContinuousClock.now - before, .milliseconds(900), "waited for the wake")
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
        for _ in 0..<50 {
            window.layoutIfNeeded()
            try await Task.sleep(for: .milliseconds(10))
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
        try await Task.sleep(for: .milliseconds(200))
        XCTAssertEqual(model.renderer.lastFramePixelSize, PixelSize(width: 4, height: 4), "a stopped renderer takes no frames")
        model.setActive(false)
        XCTAssertFalse(model.renderer.isDrawingSuspended, "nothing to suspend once stopped")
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

    // MARK: The Show screen request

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
