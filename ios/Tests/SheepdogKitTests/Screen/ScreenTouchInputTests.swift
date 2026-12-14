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
        let input = make()
        two(input, .began, (150, 150), (250, 150), 0)
        two(input, .moved, (100, 150), (300, 150), 0.05)
        two(input, .ended, (100, 150), (300, 150), 0.1)
        two(input, .began, (100, 50), (200, 50), 1)
        two(input, .ended, (100, 50), (200, 50), 1.1)
        let afterFirst = sink.events.count
        two(input, .began, (100, 50), (200, 50), 1.2)
        two(input, .ended, (100, 50), (200, 50), 1.3)
        XCTAssertEqual(input.context.viewport.mode, .fit)
        XCTAssertEqual(viewports.last?.mode, .fit)
        XCTAssertEqual(sink.events.count, afterFirst, "the second tap is the zoom gesture, not a second right-click")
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

    func testTheSurfaceTakesManyFingersIsDirectForVoiceOverAndReportsItsSize() {
        let input = make()
        let view = ScreenTouchView(frame: CGRect(x: 0, y: 0, width: 300, height: 200))
        view.input = input
        XCTAssertTrue(view.isMultipleTouchEnabled)
        XCTAssertTrue(view.accessibilityTraits.contains(.allowsDirectInteraction))
        view.setNeedsLayout()
        view.layoutIfNeeded()
        XCTAssertEqual(input.context.viewport.viewSize, ViewSize(width: 300, height: 200))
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
}
