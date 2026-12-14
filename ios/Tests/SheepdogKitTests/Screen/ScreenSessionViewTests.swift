#if os(iOS)
import RemoteDesktopCore
import RemoteDesktopInteraction
import RemoteDesktopSimulated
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

    private func connect() async throws -> (SimulatedSession, VirtualDisplayRequest) {
        let request = try XCTUnwrap(ScreenSizerDriver.request(
            container: portrait, safeAreaInsets: portraitInsets, deviceScale: 3, limits: ScreenConnector.highPerformanceLimits))
        let prompts = ScreenPrompts(account: "demo", password: "demo", ask: { _ in .cancel })
        let session = try await SimulatedBackend().connectSimulated(ConnectionRequest(
            options: ScreenConnector.options(displays: [request]), transport: SimulatedTransport(), prompts: prompts))
        return (session, request)
    }

    /// A clock that jumps forward by each sleep.
    private final class Clock: @unchecked Sendable { var time = 0.0 }

    private func model(_ session: SimulatedSession, _ request: VirtualDisplayRequest, _ recorder: Recorder) -> ScreenSessionModel {
        let clock = Clock()
        return ScreenSessionModel(session: session, connectedWith: request, deviceScale: 3) { _ in
            ScreenSizerDriver(configuration: recorder, deviceScale: 3, now: { clock.time }, sleep: { clock.time += $0 })
        }
    }

    func testTheConnectTimeDisplayIsNotAskedForAgain() async throws {
        let (session, request) = try await connect()
        let recorder = Recorder()
        let model = model(session, request, recorder)
        model.layout(container: portrait, safeAreaInsets: portraitInsets, keyboardHeight: 0)
        await model.sizer?.settle()
        XCTAssertEqual(recorder.calls, [])
        await model.stop()
    }

    func testTheKeyboardNeverResizesTheMacDisplayButMovesThePicture() async throws {
        let (session, request) = try await connect()
        let recorder = Recorder()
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
        let (session, request) = try await connect()
        let recorder = Recorder()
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
        let (session, request) = try await connect()
        let model = model(session, request, Recorder())
        model.start()
        session.simulateNotice(.remoteScreenLocked(true))
        for _ in 0..<300 where !(model.screenLocked && model.codec != nil) { try await Task.sleep(for: .milliseconds(10)) }
        XCTAssertTrue(model.screenLocked)
        XCTAssertEqual(model.codec, "HEVC 4:4:4")
        XCTAssertTrue(model.details.contains("High Performance"))
        XCTAssertTrue(model.details.contains("HEVC 4:4:4"))
        XCTAssertTrue(model.badgeAccessibilityLabel.hasPrefix("High Performance, HEVC 4:4:4,"))
        session.simulateNotice(.remoteScreenLocked(false))
        for _ in 0..<300 where model.screenLocked { try await Task.sleep(for: .milliseconds(10)) }
        XCTAssertFalse(model.screenLocked)
        await model.stop()
    }

    func testKeysReachTheMacAndMarkTheTouchToFrameInterval() async throws {
        let (session, request) = try await connect()
        let model = model(session, request, Recorder())
        model.start()
        model.keys.press(.escape)
        for _ in 0..<300 where session.receivedInput.isEmpty { try await Task.sleep(for: .milliseconds(10)) }
        XCTAssertFalse(session.receivedInput.isEmpty)
        XCTAssertGreaterThan(model.inputsMarked, 0)
        await model.stop()
    }

    func testTheSessionEndingOnTheMacIsReported() async throws {
        let (session, request) = try await connect()
        let model = model(session, request, Recorder())
        model.start()
        session.simulateDisconnect(.remoteClosed(detail: nil))
        for _ in 0..<300 where model.ended == nil { try await Task.sleep(for: .milliseconds(10)) }
        XCTAssertEqual(model.ended, .remoteClosed(detail: nil))
    }
}
#endif
