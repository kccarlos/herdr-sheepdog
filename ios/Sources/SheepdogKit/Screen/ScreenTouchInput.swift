import Foundation
import RemoteDesktopCore
import RemoteDesktopInteraction

/// Touch input for a screen session (board 5): the picture's touches go
/// through the vendored `TouchInterpreter` and what it sends goes to the
/// session's `InputSink`, in order. Tap clicks, touch and hold then lift
/// right-clicks, touch and hold then move drags, a two-finger tap right-clicks,
/// two fingers moving scroll (with momentum), a pinch zooms this view only and
/// one finger pans it while zoomed. A two-finger double tap while zoomed goes
/// back to fit; that one is ours, not the interpreter's.
///
/// Owns the `InteractionContext`: the session view reads `context.viewport`
/// for the renderer's geometry and `context.pointer` for the local pointer.
/// Timers (long press, momentum) run on `sleep`, on the clock of the
/// samples' timestamps (UIKit: `UITouch.timestamp`, system uptime).
@MainActor
public final class ScreenTouchInput {
    /// The viewport changed (zoom, pan, layout, a new display): redraw.
    public var onViewportChanged: ((ViewportModel) -> Void)?
    /// The pointer moved, in the display's pixels: draw it there now.
    public var onPointerMoved: ((PixelPoint) -> Void)?
    /// Long press, drag began, right-click: a haptic, where there are any.
    public var onFeedback: ((InteractionEffect.Feedback) -> Void)?

    public private(set) var context = InteractionContext()

    private let sink: any InputSink
    private let inputSent: () -> Void
    private let now: () -> Double
    private let sleep: (Double) async -> Void
    private var interpreter: TouchInterpreter
    private var timer: Task<Void, Never>?
    private var timerDeadline: Double?
    /// Fingers down now, and the most that were down at once since none were.
    private var fingers = Set<Int>()
    private var mostFingers = 0
    private var gestureStart = 0.0
    /// When the last two-finger tap lifted, for the double tap.
    private var lastTwoFingerTap: Double?

    /// `inputSent` runs after every event handed to `sink` (the
    /// measurement's `ScreenFrameMarks.inputSent()`); local zoom and pan send
    /// nothing, so they never call it.
    public init(
        sink: any InputSink, inputSent: @escaping () -> Void = {},
        configuration: GestureConfiguration = GestureConfiguration(),
        now: @escaping () -> Double = { ProcessInfo.processInfo.systemUptime },
        sleep: @escaping (Double) async -> Void = { try? await Task.sleep(nanoseconds: UInt64(max($0, 0) * 1e9)) }
    ) {
        self.sink = sink
        self.inputSent = inputSent
        self.now = now
        self.sleep = sleep
        interpreter = TouchInterpreter(configuration: configuration)
    }

    /// The touch view's size, the safe area the picture fits in, and the
    /// screen's pixels per point.
    public func layout(viewSize: ViewSize, safeAreaInsets: ViewInsets, deviceScale: Double) {
        changeViewport {
            $0.viewSize = viewSize
            $0.safeAreaInsets = safeAreaInsets
            $0.deviceScale = deviceScale
        }
    }

    /// What covers the picture for a while (the keyboard): the picture moves
    /// out from under it but keeps its scale.
    public func setObstruction(_ insets: ViewInsets) {
        changeViewport { $0.obstructionInsets = insets }
    }

    /// The display input goes to, from the session's layout
    /// (`PointerTarget(display:layout:)`); `nil` sends nothing.
    public func show(_ target: PointerTarget?) {
        context.target = target
        if let target { changeViewport { $0.contentSize = target.pixelSize } }
    }

    /// Back to the whole display, fitted.
    public func fit() {
        changeViewport { $0.setMode(.fit) }
    }

    /// Every sample of one platform event, in one call.
    public func handle(_ samples: [TouchSample]) {
        for sample in samples where sample.phase == .began {
            if fingers.isEmpty { mostFingers = 0; gestureStart = sample.timestamp }
            fingers.insert(sample.id)
            mostFingers = max(mostFingers, fingers.count)
        }
        var effects = interpreter.handle(samples, context: &context)
        for sample in samples where sample.phase == .ended || sample.phase == .cancelled {
            fingers.remove(sample.id)
        }
        if mostFingers == 2, fingers.isEmpty, effects.contains(.feedback(.secondaryClick)),
           let time = samples.last?.timestamp {
            if let last = lastTwoFingerTap, gestureStart - last <= interpreter.configuration.doubleTapInterval,
               context.viewport.mode != .fit {
                effects = []
                lastTwoFingerTap = nil
                fit()
            } else {
                lastTwoFingerTap = time
            }
        }
        apply(effects)
    }

    /// Lets go of everything: held buttons come up, a scroll ends. For lost
    /// touches, the app leaving the foreground, or the view going away.
    public func cancel() {
        fingers = []
        apply(interpreter.cancel(context: &context))
    }

    /// Waits until no timer is left (tests).
    func settle() async {
        while let running = timer { await running.value; if timer == running { break } }
    }

    private func changeViewport(_ change: (inout ViewportModel) -> Void) {
        let old = context.viewport
        change(&context.viewport)
        if context.viewport != old { onViewportChanged?(context.viewport) }
    }

    private func apply(_ effects: [InteractionEffect]) {
        var viewportChanged = false, pointerMoved = false
        for effect in effects {
            switch effect {
            case .input(let event):
                sink.send(event)
                inputSent()
            case .viewportChanged: viewportChanged = true
            case .pointerMoved: pointerMoved = true
            case .feedback(let kind): onFeedback?(kind)
            case .pointerPushedPastEdge: break   // trackpad mode only
            }
        }
        if viewportChanged { onViewportChanged?(context.viewport) }
        if pointerMoved { onPointerMoved?(context.pointer) }
        schedule()
    }

    /// Starts the timer, or restarts it when the interpreter now wants it
    /// sooner than it is waiting (momentum after a long-press wait).
    private func schedule() {
        guard let deadline = interpreter.nextDeadline else { return }
        if let waiting = timerDeadline, waiting <= deadline { return }
        timer?.cancel()
        timerDeadline = deadline
        timer = Task { [weak self] in await self?.runTimers() }
    }

    private func runTimers() async {
        while let deadline = interpreter.nextDeadline {
            timerDeadline = deadline
            let wait = deadline - now()
            if wait > 0 { await sleep(wait) }
            if Task.isCancelled { return }
            let effects = interpreter.advance(to: max(now(), deadline), context: &context)
            // Already waiting for the next deadline: apply must not restart this timer.
            timerDeadline = interpreter.nextDeadline
            apply(effects)
            if Task.isCancelled { return }
        }
        timerDeadline = nil
        timer = nil
    }
}
