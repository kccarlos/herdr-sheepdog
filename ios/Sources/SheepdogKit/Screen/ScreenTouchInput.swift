import Foundation
import RemoteDesktopCore
import RemoteDesktopInteraction

/// Touch input for a screen session (board 5): touches → the vendored
/// `TouchInterpreter` → the session's `InputSink`, in order. Pinch and pan
/// stay in this view; a two-finger double tap while zoomed fits (ours).
/// Timers run on the samples' clock (`UITouch.timestamp`, system uptime).
@MainActor
public final class ScreenTouchInput {
    public var onViewportChanged: ((ViewportModel) -> Void)?
    public var onPointerMoved: ((PixelPoint) -> Void)?
    public var onFeedback: ((InteractionEffect.Feedback) -> Void)?

    public private(set) var context = InteractionContext()

    private let sink: any InputSink
    private let inputSent: () -> Void
    private let now: () -> Double
    private let sleep: (Double) async -> Void
    private var interpreter: TouchInterpreter
    private var timer: Task<Void, Never>?
    private var timerDeadline: Double?
    private var fingers = Set<Int>()
    private var mostFingers = 0
    private var gestureStart = 0.0
    private var lastTwoFingerTap: Double?

    /// `inputSent` runs after every event sent (`ScreenFrameMarks.inputSent()`).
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
        var configuration = configuration
        configuration.forwardsGestures = false   // a pinch must never reach the Mac
        interpreter = TouchInterpreter(configuration: configuration)
    }

    public func layout(viewSize: ViewSize, safeAreaInsets: ViewInsets, deviceScale: Double) {
        changeViewport {
            $0.viewSize = viewSize
            $0.safeAreaInsets = safeAreaInsets
            $0.deviceScale = deviceScale
        }
    }

    /// The keyboard: the picture moves out from under it, same scale.
    public func setObstruction(_ insets: ViewInsets) {
        changeViewport { $0.obstructionInsets = insets }
    }

    /// From `PointerTarget(display:layout:)`; `nil` sends nothing.
    public func show(_ target: PointerTarget?) {
        context.target = target
        if let target { changeViewport { $0.contentSize = target.pixelSize } }
    }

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
                // The first tap already right-clicked on the Mac; drop the second.
                effects = []
                lastTwoFingerTap = nil
                fit()
            } else {
                lastTwoFingerTap = time
            }
        }
        apply(effects)
    }

    /// Held buttons come up and a scroll ends.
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

    /// (Re)starts the timer when the interpreter wants it sooner.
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
            timerDeadline = interpreter.nextDeadline
            apply(effects)
            if Task.isCancelled { return }
        }
        timerDeadline = nil
        timer = nil
    }
}
