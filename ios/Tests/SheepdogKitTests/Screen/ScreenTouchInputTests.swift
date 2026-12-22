import RemoteDesktopCore
import RemoteDesktopInteraction
import UIKit
import XCTest
@testable import Sheepdog
@testable import SheepdogKit

/// Touch input for the screen session (board 5's gesture table): touches go
/// through the vendored TouchInterpreter, and what it sends lands in the
/// session's InputSink in order, each send marked for the TouchToFrame
/// measurement. Timers run on a fake clock. The view is 400 × 300 points
/// showing an 800 × 600 display fitted, so remote pixels = view points × 2.
@MainActor
final class ScreenTouchInputTests: XCTestCase {
    private final class RecordingSink: InputSink, @unchecked Sendable {
        private(set) var events: [InputEvent] = []
        func send(_ event: InputEvent) { events.append(event) }
        var pointers: [PointerEvent] { events.compactMap { if case .pointer(let p) = $0 { p } else { nil } } }
        var scrolls: [ScrollEvent] { events.compactMap { if case .scroll(let s) = $0 { s } else { nil } } }
    }

    private final class Clock: @unchecked Sendable {
        var time = 0.0
        func sleep(_ seconds: Double) async { time += max(seconds, 0) }
    }

    private final class Marks: @unchecked Sendable {
        var begun: [ScreenFrameMarks<Int>.Name] = []
        lazy var marks = ScreenFrameMarks<Int>(begin: { [unowned self] in self.begun.append($0); return self.begun.count }, end: { _, _, _ in })
    }

    private let display = DisplayID(1)
    private var sink: RecordingSink!
    private var clock: Clock!
    private var marks: Marks!
    private var sent = 0
    private var viewports: [ViewportModel] = []
    private var feedback: [InteractionEffect.Feedback] = []
    private var pointerMoves: [PixelPoint] = []

    private func make(target: Bool = true) -> ScreenTouchInput {
        sink = RecordingSink()
        clock = Clock()
        marks = Marks()
        sent = 0
        viewports = []
        feedback = []
        pointerMoves = []
        let clock = clock!, marks = marks!
        let input = ScreenTouchInput(
            sink: sink,
            inputSent: { [unowned self] in self.sent += 1; marks.marks.inputSent() },
            now: { clock.time }, sleep: { await clock.sleep($0) }
        )
        input.onViewportChanged = { [unowned self] in self.viewports.append($0) }
        input.onFeedback = { [unowned self] in self.feedback.append($0) }
        input.onPointerMoved = { [unowned self] in self.pointerMoves.append($0) }
        input.layout(viewSize: ViewSize(width: 400, height: 300), safeAreaInsets: .zero, deviceScale: 2)
        if target {
            input.show(PointerTarget(display: display, pixelSize: PixelSize(width: 800, height: 600), layoutGeneration: 7))
        }
        return input
    }

    private func at(_ id: Int, _ phase: TouchSample.Phase, _ x: Double, _ y: Double, _ t: Double) -> TouchSample {
        TouchSample(id: id, phase: phase, location: ViewPoint(x: x, y: y), timestamp: t)
    }

    private func pointer(_ x: Double, _ y: Double, _ buttons: PointerButtons = []) -> PointerEvent {
        PointerEvent(display: display, position: PixelPoint(x: x, y: y), buttons: buttons, layoutGeneration: 7)
    }

    /// Both fingers in one platform event, as UIKit delivers them.
    private func two(_ input: ScreenTouchInput, _ phase: TouchSample.Phase, _ a: (Double, Double), _ b: (Double, Double), _ t: Double) {
        input.handle([at(0, phase, a.0, a.1, t), at(1, phase, b.0, b.1, t)])
    }

    func testTheMarksInitOpensTouchToFrameWhenInputIsSent() {
        let sink = RecordingSink(), marks = Marks()
        let input = ScreenTouchInput(sink: sink, inputSent: { marks.marks.inputSent() })
        input.layout(viewSize: ViewSize(width: 400, height: 300), safeAreaInsets: .zero, deviceScale: 2)
        input.show(PointerTarget(display: display, pixelSize: PixelSize(width: 800, height: 600), layoutGeneration: 7))
        input.handle([at(0, .began, 100, 50, 0)])
        XCTAssertTrue(marks.begun.isEmpty)
        input.handle([at(0, .ended, 100, 50, 0.1)])
        XCTAssertEqual(marks.begun, [.touchToFrame])
    }

    // MARK: tap, right-click, drag

    func testTapClicksWhereTheFingerIsAndMarksEachSend() {
        let input = make()
        input.handle([at(0, .began, 100, 50, 0)])
        XCTAssertTrue(sink.events.isEmpty, "nothing until the finger lifts")
        input.handle([at(0, .ended, 100, 50, 0.1)])
        XCTAssertEqual(sink.pointers, [pointer(200, 100), pointer(200, 100, .primary), pointer(200, 100)])
        XCTAssertEqual(sent, 3, "inputSent runs once per event sent")
        XCTAssertEqual(marks.begun, [.touchToFrame], "the first send opens one TouchToFrame interval")
    }

    func testTwoFingerTapIsARightClickAtTheMidpoint() {
        let input = make()
        two(input, .began, (100, 50), (200, 50), 0)
        two(input, .ended, (100, 50), (200, 50), 0.1)
        XCTAssertEqual(sink.pointers, [pointer(300, 100), pointer(300, 100, .secondary), pointer(300, 100)])
        XCTAssertEqual(feedback, [.secondaryClick])
    }

    func testTouchAndHoldThenMoveDragsWithTheButtonHeld() async {
        let input = make()
        input.handle([at(0, .began, 100, 50, 0)])
        await input.settle()   // the long-press timer fires by itself, no touch needed
        XCTAssertEqual(feedback, [.longPress])
        XCTAssertEqual(clock.time, 0.45, accuracy: 1e-9)
        input.handle([at(0, .moved, 150, 50, clock.time + 0.05)])
        input.handle([at(0, .moved, 160, 60, clock.time + 0.1)])
        input.handle([at(0, .ended, 160, 60, clock.time + 0.15)])
        XCTAssertTrue(feedback.contains(.dragBegan))
        let buttons = sink.pointers.map(\.buttons)
        XCTAssertTrue(buttons.contains(.primary), "the drag holds the primary button")
        XCTAssertEqual(buttons.last, [], "lifting releases it")
        XCTAssertEqual(sink.pointers.last?.position, PixelPoint(x: 320, y: 120))
    }

    func testCancelReleasesAHeldButton() async {
        let input = make()
        input.handle([at(0, .began, 100, 50, 0)])
        await input.settle()
        input.handle([at(0, .moved, 150, 50, 0.5)])
        XCTAssertEqual(sink.pointers.last?.buttons, .primary)
        input.cancel()
        XCTAssertEqual(sink.pointers.last?.buttons, [], "the Mac never keeps a stuck button")
    }

    // MARK: scroll

    func testTwoFingersMovingScroll() {
        let input = make()
        two(input, .began, (100, 100), (140, 100), 0)
        two(input, .moved, (100, 112), (140, 112), 0.032)
        two(input, .moved, (100, 140), (140, 140), 0.048)
        two(input, .ended, (100, 140), (140, 140), 0.4)
        XCTAssertEqual(sink.scrolls.map(\.phase), [.began, .changed, .ended])
        XCTAssertEqual(sink.scrolls.first?.deltaY, 24, "remote pixels, content follows the fingers")
        XCTAssertTrue(sink.pointers.allSatisfy { $0.buttons.isEmpty })
        XCTAssertEqual(sent, sink.events.count)
    }

    func testAFlickKeepsScrollingOnTheTimerAfterTheFingersLift() async {
        let input = make()
        two(input, .began, (100, 100), (140, 100), 0)
        two(input, .moved, (100, 120), (140, 120), 0.016)
        two(input, .moved, (100, 140), (140, 140), 0.032)
        two(input, .ended, (100, 140), (140, 140), 0.04)
        await input.settle()
        let momentum = sink.scrolls.map(\.momentumPhase).filter { $0 != .none }
        XCTAssertEqual(momentum.first, .began)
        XCTAssertEqual(momentum.last, .ended, "momentum runs to its end with no touch")
        XCTAssertGreaterThan(momentum.count, 2)
    }

    // MARK: pinch zoom (this view only)

    func testPinchZoomsThisViewAndSendsNothing() {
        let input = make()
        let fit = input.context.viewport.scale
        two(input, .began, (150, 150), (250, 150), 0)
        two(input, .moved, (100, 150), (300, 150), 0.05)
        two(input, .ended, (100, 150), (300, 150), 0.1)
        XCTAssertGreaterThan(input.context.viewport.scale, fit * 1.5)
        XCTAssertEqual(input.context.viewport.mode, .free)
        XCTAssertTrue(sink.events.isEmpty, "zoom is local: the Mac gets nothing")
        XCTAssertEqual(sent, 0, "a local gesture opens no TouchToFrame interval")
        XCTAssertTrue(marks.begun.isEmpty)
        XCTAssertEqual(viewports.last, input.context.viewport, "the renderer hears the new viewport")
    }

    func testOneFingerPansWhenZoomedAndSendsNothing() {
        let input = make()
        two(input, .began, (150, 150), (250, 150), 0)
        two(input, .moved, (100, 150), (300, 150), 0.05)
        two(input, .ended, (100, 150), (300, 150), 0.1)
        let origin = input.context.viewport.origin
        input.handle([at(0, .began, 200, 150, 1)])
        input.handle([at(0, .moved, 180, 150, 1.02)])
        input.handle([at(0, .moved, 160, 150, 1.04)])
        input.handle([at(0, .ended, 160, 150, 1.1)])
        XCTAssertNotEqual(input.context.viewport.origin, origin)
        XCTAssertTrue(sink.events.isEmpty)
    }

    func testTwoFingerDoubleTapWhenZoomedGoesBackToFit() {
        for mode in [ScreenInputMode.touch, .trackpad] {
            let input = make()
            input.setMode(mode)
            two(input, .began, (150, 150), (250, 150), 0)
            two(input, .moved, (100, 150), (300, 150), 0.05)
            two(input, .ended, (100, 150), (300, 150), 0.1)
            XCTAssertNotEqual(input.context.viewport.mode, .fit, "\(mode)")
            two(input, .began, (100, 50), (200, 50), 1)
            two(input, .ended, (100, 50), (200, 50), 1.1)
            let afterFirst = sink.events.count
            two(input, .began, (100, 50), (200, 50), 1.2)
            two(input, .ended, (100, 50), (200, 50), 1.3)
            XCTAssertEqual(input.context.viewport.mode, .fit, "\(mode)")
            XCTAssertEqual(viewports.last?.mode, .fit, "\(mode)")
            XCTAssertEqual(sink.events.count, afterFirst, "\(mode): the second tap is the zoom gesture, not a second right-click")
        }
    }

    func testTwoFingerTapsWhenFittedStayRightClicks() {
        let input = make()
        two(input, .began, (100, 50), (200, 50), 0)
        two(input, .ended, (100, 50), (200, 50), 0.1)
        two(input, .began, (100, 50), (200, 50), 0.2)
        two(input, .ended, (100, 50), (200, 50), 0.3)
        XCTAssertEqual(sink.pointers.filter { $0.buttons == .secondary }.count, 2)
    }

    // MARK: no target, layout

    func testNothingIsSentWithoutADisplay() {
        let input = make(target: false)
        input.handle([at(0, .began, 100, 50, 0)])
        input.handle([at(0, .ended, 100, 50, 0.1)])
        XCTAssertTrue(sink.events.isEmpty)
        XCTAssertEqual(sent, 0)
    }

    func testShowFitsTheDisplayInTheView() {
        let input = make()
        XCTAssertEqual(input.context.viewport.contentSize, PixelSize(width: 800, height: 600))
        XCTAssertEqual(input.context.viewport.scale, 0.5, accuracy: 1e-9)
        XCTAssertEqual(viewports.last, input.context.viewport)
        input.show(PointerTarget(display: display, pixelSize: PixelSize(width: 1600, height: 1200), layoutGeneration: 8))
        XCTAssertEqual(input.context.viewport.scale, 0.25, accuracy: 1e-9, "a new display size is fitted again")
    }

    func testTheKeyboardMovesThePictureButNeverRescalesIt() {
        let input = make()
        let scale = input.context.viewport.scale
        input.setObstruction(ViewInsets(bottom: 120))
        XCTAssertEqual(input.context.viewport.scale, scale)
        XCTAssertEqual(input.context.viewport.availableRect.height, 180)
    }

    func testFingersLandingApartStillFlickWithoutALongPress() async {
        let input = make()
        input.handle([at(0, .began, 100, 100, 0)])
        input.handle([at(1, .began, 140, 100, 0.04)])
        two(input, .moved, (100, 120), (140, 120), 0.056)
        two(input, .moved, (100, 140), (140, 140), 0.072)
        two(input, .ended, (100, 140), (140, 140), 0.08)
        await input.settle()
        let momentum = sink.scrolls.map(\.momentumPhase).filter { $0 != .none }
        XCTAssertEqual(momentum.first, .began)
        XCTAssertEqual(momentum.last, .ended)
        XCTAssertFalse(feedback.contains(.longPress), "the first finger's long-press wait never fires")
    }

    // MARK: the UIKit surface

    func testTheSurfaceTakesManyFingersAndIsDirectForVoiceOver() {
        let view = ScreenTouchView(frame: CGRect(x: 0, y: 0, width: 300, height: 200))
        XCTAssertTrue(view.isMultipleTouchEnabled)
        XCTAssertTrue(view.accessibilityTraits.contains(.allowsDirectInteraction))
    }

    func testLeavingTheAppReleasesAHeldButton() async {
        let input = make()
        let view = ScreenTouchView(frame: CGRect(x: 0, y: 0, width: 400, height: 300))
        view.input = input
        input.handle([at(0, .began, 100, 50, 0)])
        await input.settle()
        input.handle([at(0, .moved, 150, 50, 0.5)])
        XCTAssertEqual(sink.pointers.last?.buttons, .primary)
        NotificationCenter.default.post(name: UIApplication.willResignActiveNotification, object: nil)
        XCTAssertEqual(sink.pointers.last?.buttons, [])
        withExtendedLifetime(view) {}
    }

    // MARK: review additions

    private func zoomIn(_ input: ScreenTouchInput) {
        two(input, .began, (150, 150), (250, 150), 0)
        two(input, .moved, (100, 150), (300, 150), 0.05)
        two(input, .ended, (100, 150), (300, 150), 0.1)
        XCTAssertEqual(input.context.viewport.mode, .free)
    }

    func testForwardingGesturesIsForcedOffSoAPinchStaysLocal() {
        var configuration = GestureConfiguration()
        configuration.forwardsGestures = true
        let sink = RecordingSink()
        let input = ScreenTouchInput(sink: sink, configuration: configuration)
        input.layout(viewSize: ViewSize(width: 400, height: 300), safeAreaInsets: .zero, deviceScale: 2)
        input.show(PointerTarget(display: display, pixelSize: PixelSize(width: 800, height: 600), layoutGeneration: 7))
        two(input, .began, (150, 150), (250, 150), 0)
        two(input, .moved, (100, 150), (300, 150), 0.05)
        two(input, .ended, (100, 150), (300, 150), 0.1)
        XCTAssertTrue(sink.events.isEmpty, "no magnify event reaches the Mac")
        XCTAssertEqual(input.context.viewport.mode, .free)
    }

    func testAPinchWhoseFingersLiftOneAfterTheOtherSendsNothing() {
        let input = make()
        two(input, .began, (150, 150), (250, 150), 0)
        two(input, .moved, (100, 150), (300, 150), 0.05)
        input.handle([at(0, .ended, 100, 150, 0.1)])
        input.handle([at(1, .moved, 290, 160, 0.12)])
        input.handle([at(1, .ended, 290, 160, 0.15)])
        XCTAssertTrue(sink.events.isEmpty)
        XCTAssertEqual(sent, 0)
    }

    func testAPinchWithADriftingCentreSendsNothing() {
        let input = make()
        two(input, .began, (150, 150), (250, 150), 0)
        two(input, .moved, (110, 160), (310, 160), 0.05)
        two(input, .moved, (105, 165), (325, 165), 0.08)
        two(input, .ended, (105, 165), (325, 165), 0.12)
        XCTAssertTrue(sink.events.isEmpty)
        XCTAssertGreaterThan(input.context.viewport.scale, 0.75)
    }

    func testDoubleTapIsTwoClicksOnTheSamePixel() {
        let input = make()
        input.handle([at(0, .began, 100, 50, 0)])
        input.handle([at(0, .ended, 100, 50, 0.08)])
        input.handle([at(0, .began, 106, 53, 0.2)])
        input.handle([at(0, .ended, 107, 54, 0.28)])
        XCTAssertEqual(sink.pointers.map(\.buttons), [[], .primary, [], [], .primary, []])
        XCTAssertTrue(sink.pointers.allSatisfy { $0.position == PixelPoint(x: 200, y: 100) })
    }

    func testTouchAndHoldThenLiftIsARightClick() async {
        let input = make()
        input.handle([at(0, .began, 100, 50, 0)])
        await input.settle()
        input.handle([at(0, .ended, 100, 50, 0.6)])
        XCTAssertEqual(sink.pointers, [pointer(200, 100), pointer(200, 100, .secondary), pointer(200, 100)])
        XCTAssertEqual(feedback, [.longPress, .secondaryClick])
    }

    func testOneFingerMovingWhenFittedMovesThePointerWithNoButton() {
        let input = make()
        input.handle([at(0, .began, 100, 50, 0)])
        input.handle([at(0, .moved, 130, 50, 0.05)])
        input.handle([at(0, .moved, 140, 60, 0.07)])
        input.handle([at(0, .ended, 140, 60, 0.2)])
        XCTAssertEqual(sink.pointers, [pointer(260, 100), pointer(280, 120)])
        XCTAssertEqual(pointerMoves.last, PixelPoint(x: 280, y: 120), "the local pointer follows at once")
        XCTAssertEqual(input.context.viewport.mode, .fit)
    }

    func testASlowSecondTwoFingerTapWhileZoomedStaysARightClick() {
        let input = make()
        zoomIn(input)
        two(input, .began, (100, 50), (200, 50), 1)
        two(input, .ended, (100, 50), (200, 50), 1.1)
        two(input, .began, (100, 50), (200, 50), 2)
        two(input, .ended, (100, 50), (200, 50), 2.1)
        XCTAssertEqual(sink.pointers.filter { $0.buttons == .secondary }.count, 2)
        XCTAssertEqual(input.context.viewport.mode, .free, "too slow for a double tap: no fit")
    }

    // MARK: trackpad mode (design-trackpad.md)

    /// One finger, 25 pt to the right at no more than 100 pt/s (gain 1), in
    /// steps past the 4 pt slop: 50 remote pixels at the fitted scale of 0.5.
    private func stroke(_ input: ScreenTouchInput, from x: Double, _ y: Double, at t: Double) {
        for (i, dx) in [0.0, 5, 15, 25].enumerated() {
            clock.time = t + Double(i) * 0.1
            input.handle([at(0, i == 0 ? .began : .moved, x + dx, y, clock.time)])
        }
        clock.time = t + 0.4
        input.handle([at(0, .ended, x + 25, y, clock.time)])
    }

    private func tap(_ input: ScreenTouchInput, _ x: Double, _ y: Double, at t: Double) {
        clock.time = t
        input.handle([at(0, .began, x, y, t)])
        clock.time = t + 0.05
        input.handle([at(0, .ended, x, y, t + 0.05)])
    }

    func testTrackpadMovesThePointerByTheFingersTravelAndClicksAtThePointer() async {
        let input = make()
        input.placePointer(PixelPoint(x: 400, y: 300))
        input.setMode(.trackpad)
        stroke(input, from: 100, 50, at: 1)
        XCTAssertEqual(input.context.pointer, PixelPoint(x: 450, y: 300), "moved by the travel, not to the finger")
        stroke(input, from: 300, 200, at: 2)
        XCTAssertEqual(input.context.pointer, PixelPoint(x: 500, y: 300), "the same stroke elsewhere moves it the same")
        tap(input, 50, 250, at: 3)
        await input.settle()   // a trackpad tap clicks once the double-tap interval has passed
        XCTAssertEqual(sink.pointers.suffix(3), [pointer(500, 300), pointer(500, 300, .primary), pointer(500, 300)], "a tap clicks at the pointer")
        input.setMode(.touch)
        tap(input, 50, 250, at: 4)
        XCTAssertEqual(sink.pointers.suffix(3), [pointer(100, 500), pointer(100, 500, .primary), pointer(100, 500)], "back in Touch a tap clicks under the finger")
    }

    func testSwitchingModeReleasesAHeldDrag() async {
        let input = make()
        input.handle([at(0, .began, 100, 50, 0)])
        await input.settle()
        input.handle([at(0, .moved, 150, 50, 0.5)])
        XCTAssertEqual(sink.pointers.last?.buttons, .primary)
        input.setMode(.trackpad)
        XCTAssertEqual(sink.pointers.last?.buttons, [], "the Mac never keeps a button held across a switch")
        XCTAssertEqual(input.mode, .trackpad)
    }

    /// A switch drops the old interpreter's timer, and with it the deadline
    /// it waited for: a stale deadline would keep the next interpreter's timer
    /// from starting, so a long press after the switch would never fire.
    func testALongPressStillFiresAfterASwitchAndTheOldOneDoesNot() async {
        let input = make()
        input.handle([at(0, .began, 100, 50, 0)])
        input.setMode(.trackpad)
        input.setMode(.touch)
        clock.time = 1
        input.handle([at(1, .began, 100, 50, 1)])
        await input.settle()
        XCTAssertEqual(feedback.filter { $0 == .longPress }.count, 1, "the new long press, not the old one")
        XCTAssertGreaterThanOrEqual(clock.time, 1.4, "it fired at its own deadline")
    }

    func testATwoFingerTapBeforeASwitchDoesNotPairWithOneAfterIt() {
        let input = make()
        zoomIn(input)
        two(input, .began, (100, 50), (200, 50), 1)
        two(input, .ended, (100, 50), (200, 50), 1.1)
        input.setMode(.trackpad)
        two(input, .began, (100, 50), (200, 50), 1.2)
        two(input, .ended, (100, 50), (200, 50), 1.3)
        XCTAssertEqual(input.context.viewport.mode, .free, "no fit from taps on either side of the switch")
    }

    /// Review r2 must-fix: the Mac reports this viewer's own moves too, a
    /// round trip late, and the session core counts any report that is not
    /// its latest move as a remote move. Taking one mid-stroke pulled the
    /// pointer back; it is taken only with no gesture running and nothing
    /// sent for 0.3 s.
    func testTheMacsPointerIsTakenOnlyWhenNoGestureOrRecentMoveIsInFlight() {
        let input = make()
        input.placePointer(PixelPoint(x: 100, y: 100))
        XCTAssertEqual(input.context.pointer, PixelPoint(x: 100, y: 100))
        XCTAssertEqual(pointerMoves, [PixelPoint(x: 100, y: 100)], "the drawn cursor and the ring go there")
        XCTAssertTrue(sink.events.isEmpty, "the Mac's pointer is already there: nothing is sent")
        input.setMode(.trackpad)
        for (i, x) in [100.0, 105, 115].enumerated() {
            clock.time = 1 + Double(i) * 0.1
            input.handle([at(0, i == 0 ? .began : .moved, x, 50, clock.time)])
        }
        let moved = input.context.pointer
        XCTAssertEqual(moved, PixelPoint(x: 130, y: 100))
        let (events, moves) = (sink.events.count, pointerMoves.count)
        input.placePointer(PixelPoint(x: 110, y: 100))
        XCTAssertEqual(input.context.pointer, moved, "mid-stroke: an old report of our own move is not taken")
        clock.time = 1.3
        input.handle([at(0, .ended, 115, 50, clock.time)])
        clock.time = 1.45
        input.placePointer(PixelPoint(x: 120, y: 100))
        XCTAssertEqual(input.context.pointer, moved, "0.25 s after our last move: still ignored")
        XCTAssertEqual(pointerMoves.count, moves, "the ring and the drawn cursor never jump back")
        clock.time = 1.6
        input.placePointer(PixelPoint(x: 600, y: 400))
        XCTAssertEqual(input.context.pointer, PixelPoint(x: 600, y: 400), "quiet: someone moved the Mac's own mouse")
        XCTAssertEqual(pointerMoves.last, PixelPoint(x: 600, y: 400))
        XCTAssertEqual(sink.events.count, events)
    }

    /// A Trackpad stroke from the middle (400, 300): it sends 410 and 430.
    private func strokeFromTheMiddle(_ input: ScreenTouchInput, during: () -> Void = {}) {
        input.setMode(.trackpad)
        for (i, x) in [100.0, 105, 115].enumerated() {
            clock.time = 1 + Double(i) * 0.1
            input.handle([at(0, i == 0 ? .began : .moved, x, 50, clock.time)])
        }
        during()
        clock.time = 1.3
        input.handle([at(0, .ended, 115, 50, clock.time)])
    }

    /// Review S3: someone moved the Mac's own mouse while our finger was down.
    /// It waits for quiet input and is then taken, not dropped for good.
    func testAMacSideMoveDuringAStrokeIsTakenOnceInputIsQuiet() async {
        let input = make()
        strokeFromTheMiddle(input) {
            XCTAssertFalse(input.placePointer(PixelPoint(x: 700, y: 500)), "not mid-stroke")
        }
        let events = sink.events.count
        XCTAssertEqual(input.context.pointer, PixelPoint(x: 430, y: 300))
        XCTAssertTrue(input.lastMoveWasOurs, "our stroke: the ring shows")
        await input.settle()
        XCTAssertEqual(input.context.pointer, PixelPoint(x: 700, y: 500))
        XCTAssertFalse(input.lastMoveWasOurs, "the Mac's own move, even taken late, shows the Mac's cursor only")
        XCTAssertEqual(pointerMoves.last, PixelPoint(x: 700, y: 500), "the ring and the drawn cursor go there")
        XCTAssertGreaterThanOrEqual(clock.time, 1.5, "not before quietTime after our last move")
        XCTAssertEqual(sink.events.count, events, "the Mac's pointer is already there")
    }

    /// Review r2: our own moves reported late are never taken, even once quiet;
    /// and a Mac-side move we have since moved away from is dropped.
    func testOurOwnLateMovesAndAMoveWeOverrodeAreNotTakenLater() async {
        let input = make()
        strokeFromTheMiddle(input) {
            XCTAssertFalse(input.placePointer(PixelPoint(x: 410, y: 300)))
        }
        await input.settle()
        XCTAssertEqual(input.context.pointer, PixelPoint(x: 430, y: 300), "410 was ours")
        clock.time = 2
        input.handle([at(0, .began, 100, 50, 2)])
        XCTAssertFalse(input.placePointer(PixelPoint(x: 700, y: 500)))
        input.handle([at(0, .moved, 105, 50, 2.1)])
        input.handle([at(0, .ended, 105, 50, 2.2)])
        await input.settle()
        XCTAssertEqual(input.context.pointer, PixelPoint(x: 440, y: 300), "our move put the Mac's pointer back on ours")
    }

    /// The first Mac position can be where the pointer already is (the top
    /// left); the ring still shows.
    func testTheFirstMacPositionShowsTheRingEvenWithoutAMove() {
        let input = make()
        input.placePointer(PixelPoint(x: 0, y: 0))
        XCTAssertTrue(input.pointerPlaced)
        XCTAssertEqual(pointerMoves, [PixelPoint(x: 0, y: 0)])
    }

    func testAFreshSessionSwitchedToTrackpadPutsThePointerInTheMiddleWithOneMove() {
        let input = make()
        input.setMode(.trackpad)
        XCTAssertEqual(sink.pointers, [pointer(400, 300)])
        XCTAssertEqual(pointerMoves, [PixelPoint(x: 400, y: 300)])
    }

    /// Review r2 should-fix 1: a remembered Trackpad is set before there is a
    /// display. If someone moved the Mac's own mouse before the first touch,
    /// that position places the pointer and nothing jumps it to the middle.
    /// (At a usual start the Mac reports no move, and the middle is used.)
    func testARememberedTrackpadTakesTheMacsPositionBeforeTheFirstTouch() async {
        let input = make(target: false)
        input.setMode(.trackpad)
        input.show(PointerTarget(display: display, pixelSize: PixelSize(width: 800, height: 600), layoutGeneration: 7))
        XCTAssertTrue(sink.events.isEmpty, "nothing is sent at the start")
        input.placePointer(PixelPoint(x: 200, y: 100))
        tap(input, 300, 250, at: 1)
        await input.settle()
        XCTAssertEqual(sink.pointers, [pointer(200, 100), pointer(200, 100, .primary), pointer(200, 100)])
    }

    func testARememberedTrackpadWithNoMacPositionStartsInTheMiddleAtTheFirstTouch() async {
        let input = make(target: false)
        input.setMode(.trackpad)
        input.show(PointerTarget(display: display, pixelSize: PixelSize(width: 800, height: 600), layoutGeneration: 7))
        XCTAssertTrue(sink.events.isEmpty)
        tap(input, 300, 250, at: 1)
        await input.settle()
        XCTAssertEqual(sink.pointers, [pointer(400, 300), pointer(400, 300), pointer(400, 300, .primary), pointer(400, 300)])
    }

    /// Review must-fix 2: a rotation or window resize changes the Mac's
    /// display; the pointer is scaled into it, with no event.
    func testAResizeScalesThePointerIntoTheNewDisplay() {
        let input = make()
        input.show(PointerTarget(display: display, pixelSize: PixelSize(width: 1200, height: 600), layoutGeneration: 8))
        input.placePointer(PixelPoint(x: 600, y: 300))
        input.setMode(.trackpad)
        let events = sink.events.count
        pointerMoves = []
        input.show(PointerTarget(display: display, pixelSize: PixelSize(width: 600, height: 1200), layoutGeneration: 9))
        XCTAssertEqual(input.context.pointer, PixelPoint(x: 300, y: 600))
        XCTAssertEqual(pointerMoves, [PixelPoint(x: 300, y: 600)])
        XCTAssertEqual(sink.events.count, events, "the Mac moves its own pointer on a display change")
        stroke(input, from: 100, 50, at: 1)   // 25 pt at the new scale of 0.25: 100 pixels
        XCTAssertEqual(sink.pointers.last?.position, PixelPoint(x: 400, y: 600), "the next move goes on from the scaled point")
        XCTAssertTrue(input.lastMoveWasOurs)
        input.show(PointerTarget(display: display, pixelSize: PixelSize(width: 1200, height: 600), layoutGeneration: 10))
        XCTAssertFalse(input.lastMoveWasOurs, "a resize is not our move: no ring")
    }

    func testTrackpadPinchZoomsAroundThePointerAndSendsNothing() {
        let input = make()
        input.placePointer(PixelPoint(x: 400, y: 300))
        input.setMode(.trackpad)
        let before = input.context.viewport.viewPoint(for: input.context.pointer)
        two(input, .began, (50, 50), (150, 50), 1)
        two(input, .moved, (20, 50), (180, 50), 1.05)
        two(input, .ended, (20, 50), (180, 50), 1.1)
        XCTAssertGreaterThan(input.context.viewport.scale, 0.65)
        let after = input.context.viewport.viewPoint(for: input.context.pointer)
        XCTAssertEqual(after.x, before.x, accuracy: 0.5, "zoomed around the pointer, not the fingers")
        XCTAssertEqual(after.y, before.y, accuracy: 0.5)
        XCTAssertTrue(sink.events.isEmpty)
    }

    // MARK: An iPad's mouse or trackpad (board 17)

    func testAMouseRightClickPressesAndReleasesTheSecondaryButtonAtTheMousePointer() {
        let input = make()
        input.pointerButtons(.secondary, at: ViewPoint(x: 100, y: 100))
        input.pointerButtons([], at: ViewPoint(x: 100, y: 100))
        XCTAssertEqual(sink.pointers, [pointer(200, 200), pointer(200, 200, .secondary), pointer(200, 200)])
    }

    /// One pointer: fingers in Trackpad mode go on from where the mouse left it.
    func testAHoverMovesWithNoButtonAndATrackpadTapClicksWhereTheMouseLeftThePointer() async {
        let input = make()
        input.pointerMoved(to: ViewPoint(x: 50, y: 50))
        XCTAssertEqual(sink.pointers, [pointer(100, 100)])
        input.setMode(.trackpad)
        input.handle([at(0, .began, 300, 250, 1)])
        input.handle([at(0, .ended, 300, 250, 1.05)])
        await input.settle()
        XCTAssertTrue(sink.pointers.contains(pointer(100, 100, .primary)), "\(sink.pointers)")
        XCTAssertEqual(Set(sink.pointers.map(\.position)), [PixelPoint(x: 100, y: 100)], "the tap clicks where the mouse left it")
    }

    /// Review S4: whoever comes first owns input; the other is ignored until it lets go.
    func testFingersThatTouchWhileAMouseButtonIsHeldAreIgnoredUntilTheyLift() async {
        let input = make()
        input.pointerButtons(.primary, at: ViewPoint(x: 100, y: 100))
        input.handle([at(0, .began, 300, 250, 1)])
        input.pointerButtons([], at: ViewPoint(x: 100, y: 100))
        input.handle([at(0, .moved, 330, 250, 1.1)])
        input.handle([at(0, .ended, 330, 250, 1.2)])
        await input.settle()
        XCTAssertEqual(sink.pointers, [pointer(200, 200), pointer(200, 200, .primary), pointer(200, 200)], "the finger sent nothing")
        tap(input, 300, 250, at: 2)
        await input.settle()
        XCTAssertTrue(sink.pointers.contains(pointer(600, 500, .primary)), "the next touch is the fingers' again: \(sink.pointers)")
    }

    func testAMouseIsIgnoredWhileAFingerTouches() {
        let input = make()
        input.handle([at(0, .began, 300, 250, 1)])
        let sent = sink.pointers
        input.pointerMoved(to: ViewPoint(x: 50, y: 50))
        input.pointerButtons(.secondary, at: ViewPoint(x: 50, y: 50))
        input.pointerScroll(by: ViewVector(dx: 0, dy: 10), at: ViewPoint(x: 50, y: 50), phase: .began, isPrecise: true)
        XCTAssertEqual(sink.pointers, sent)
        XCTAssertTrue(sink.scrolls.isEmpty)
        input.cancel()
    }

    func testAMouseButtonHeldAcrossAModeSwitchStaysDownUntilCancel() {
        let input = make()
        input.pointerButtons(.primary, at: ViewPoint(x: 100, y: 100))
        input.setMode(.trackpad)
        XCTAssertEqual(sink.pointers.last?.buttons, .primary, "switching modes does not let go of the mouse")
        input.cancel()
        XCTAssertEqual(sink.pointers.last, pointer(200, 200))
    }

    func testPointerCancelledLetsGoOfTheButtonsAndEndsTheScroll() {
        let input = make()
        input.pointerButtons(.primary, at: ViewPoint(x: 100, y: 100))
        input.pointerScroll(by: ViewVector(dx: 0, dy: 10), at: ViewPoint(x: 100, y: 100), phase: .began, isPrecise: true)
        input.pointerCancelled()
        XCTAssertEqual(sink.pointers.last, pointer(200, 200))
        XCTAssertEqual(sink.scrolls.map(\.phase), [.began, .cancelled])
    }

    /// Review r2: a held mouse button or a running scroll is our input in
    /// flight, however long it is since the last event sent.
    func testTheMacsPointerIsNotTakenWhileAMouseButtonIsHeldOrAScrollRuns() {
        let input = make()
        input.pointerButtons(.primary, at: ViewPoint(x: 100, y: 100))
        clock.time = 5
        XCTAssertFalse(input.placePointer(PixelPoint(x: 600, y: 400)), "a window being dragged by the mouse")
        input.pointerButtons([], at: ViewPoint(x: 100, y: 100))
        input.pointerScroll(by: ViewVector(dx: 0, dy: 10), at: ViewPoint(x: 100, y: 100), phase: .began, isPrecise: true)
        clock.time = 10
        XCTAssertFalse(input.placePointer(PixelPoint(x: 600, y: 400)), "a scroll still running")
        input.pointerScroll(by: ViewVector(dx: 0, dy: 0), at: ViewPoint(x: 100, y: 100), phase: .ended, isPrecise: true)
        clock.time = 11
        XCTAssertTrue(input.placePointer(PixelPoint(x: 600, y: 400)))
        XCTAssertEqual(input.context.pointer, PixelPoint(x: 600, y: 400))
    }

    func testAMousesButtonsMapToTheMacsAndOthersAreDropped() {
        XCTAssertEqual(PointerButtons(UIEvent.ButtonMask.primary), .primary)
        XCTAssertEqual(PointerButtons(UIEvent.ButtonMask.secondary), .secondary)
        XCTAssertEqual(PointerButtons(UIEvent.ButtonMask.button(3)), .middle)
        XCTAssertEqual(PointerButtons([.primary, .button(3), .button(4)]), [.primary, .middle])
    }
}
