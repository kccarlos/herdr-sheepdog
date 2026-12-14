#if os(iOS)
import RemoteDesktopCore
import RemoteDesktopInteraction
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
        gate.release()
        await chrome.settle()
        XCTAssertTrue(chrome.toolbarShown)
        chrome.touched()
        await chrome.settle()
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

    // MARK: Session model

    private final class Recorder: DisplayConfiguration, @unchecked Sendable {
        var calls: [[VirtualDisplayRequest]] = []
        var limits: DisplayConfigurationLimits { ScreenConnector.highPerformanceLimits }
        func setVirtualDisplays(_ requests: [VirtualDisplayRequest]) async throws { calls.append(requests) }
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
            func send(_ event: InputEvent) { events.append(event) }
        }
        let display = RemoteDisplay(id: DisplayID(1), name: "Virtual", kind: .virtual,
                                    frameInDesktop: PixelRect(x: 0, y: 0, width: 780, height: 1526), scale: 1)
        let sink = Sink()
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
            AsyncStream { continuations.append($0) }
        }
        func send(_ event: RemoteDesktopCore.SessionEvent) { continuations.forEach { $0.yield(event) } }
        func frames(for display: DisplayID) -> FrameMailbox { FrameMailbox() }
        func cursor() -> AsyncStream<CursorState> { AsyncStream { _ in } }
        var input: any InputSink { sink }
        func suspend() async {}
        func resume() async {}
        var disconnects = 0
        func disconnect() async { disconnects += 1 }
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
        return ScreenSessionModel(session: session, connectedWith: request, deviceScale: 3) { _ in
            ScreenSizerDriver(configuration: recorder, deviceScale: 3, now: { clock.time }, sleep: { clock.time += $0 })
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
        XCTAssertEqual(session.disconnects, 1)
        model.layout(container: landscape, safeAreaInsets: landscapeInsets, keyboardHeight: 0)
        await model.sizer?.settle()
        XCTAssertEqual(recorder.calls, [], "a closed window asks the Mac for nothing")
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
    }
}
#endif
