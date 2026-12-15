import Foundation
import RemoteDesktopCore
import RemoteDesktopInteraction

/// Touch input for a screen session (boards 5, 15, 16): touches → the vendored
/// `TouchInterpreter` (Touch) or `TrackpadInterpreter` (Trackpad) → the
/// session's `InputSink`, in order. Pinch and pan stay in this view; a
/// two-finger double tap while zoomed fits (ours). Timers run on the
/// samples' clock (`UITouch.timestamp`, system uptime).
@MainActor
public final class ScreenTouchInput {
    public var onViewportChanged: ((ViewportModel) -> Void)?
    public var onPointerMoved: ((PixelPoint) -> Void)?
    public var onFeedback: ((InteractionEffect.Feedback) -> Void)?

    public private(set) var context = InteractionContext()
    public private(set) var mode = ScreenInputMode.touch
    /// `context.pointer` is where the Mac's pointer is: set by any pointer
    /// event sent, by `placePointer`, and kept through a resize.
    public private(set) var pointerPlaced = false
    /// The Mac reports our own moves late; its reports are taken only once
    /// nothing was sent for this long (review r2).
    public static let quietTime = 0.3

    private let sink: any InputSink
    private let inputSent: () -> Void
    private let now: () -> Double
    private let sleep: (Double) async -> Void
    private let configuration: GestureConfiguration
    private var interpreter: any GestureInterpreter
    private var lastSent: Double?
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
        self.configuration = configuration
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

    /// From `PointerTarget(display:layout:)`; `nil` sends nothing. A new
    /// display size (a rotation, a window resize) scales the pointer into it,
    /// sending nothing: the Mac moves its own pointer then.
    public func show(_ target: PointerTarget?) {
        let old = context.target?.pixelSize
        context.target = target
        guard let target else { return }
        changeViewport { $0.contentSize = target.pixelSize }
        guard pointerPlaced, let old, old != target.pixelSize, old.width > 0, old.height > 0 else { return }
        movePointer(to: PixelPoint(x: context.pointer.x * Double(target.pixelSize.width) / Double(old.width),
                                   y: context.pointer.y * Double(target.pixelSize.height) / Double(old.height)))
    }

    /// Cancels what is in progress first, so nothing stays pressed and no
    /// timer or two-finger tap carries over. A Trackpad with no pointer yet
    /// starts in the display's middle.
    public func setMode(_ mode: ScreenInputMode) {
        guard mode != self.mode else { return }
        apply(interpreter.cancel(context: &context))
        timer?.cancel()
        (timer, timerDeadline) = (nil, nil)
        (fingers, mostFingers, lastTwoFingerTap) = ([], 0, nil)
        self.mode = mode
        interpreter = mode == .trackpad ? TrackpadInterpreter(configuration: configuration, zoomAnchor: .pointer)
            : TouchInterpreter(configuration: configuration)
        placeIfNeeded()
    }

    /// The Mac's own pointer (`CursorState.position`, in this display's
    /// pixels): the pointer goes there, sending nothing. Not taken during a
    /// gesture or within `quietTime` of an event sent, when it may be one of
    /// our own moves from a round trip ago (review r2). Says whether it was taken.
    @discardableResult public func placePointer(_ point: PixelPoint) -> Bool {
        guard context.target != nil, interpreter.isIdle,
              lastSent.map({ now() - $0 >= Self.quietTime }) ?? true else { return false }
        pointerPlaced = true
        movePointer(to: point)
        return true
    }

    public func fit() {
        changeViewport { $0.setMode(.fit) }
    }

    /// Every sample of one platform event, in one call.
    public func handle(_ samples: [TouchSample]) {
        if samples.contains(where: { $0.phase == .began }) { placeIfNeeded() }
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
            if let last = lastTwoFingerTap, gestureStart - last <= configuration.doubleTapInterval,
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

    private func movePointer(to point: PixelPoint) {
        guard let target = context.target, target.clamp(point) != context.pointer else { return }
        context.pointer = target.clamp(point)
        onPointerMoved?(context.pointer)
    }

    /// Trackpad, nothing placed yet (no tap, no position from the Mac): the
    /// middle, with one move so the Mac's pointer is where the ring is.
    private func placeIfNeeded() {
        guard mode == .trackpad, !pointerPlaced, let target = context.target else { return }
        context.pointer = target.clamp(PixelPoint(x: Double(target.pixelSize.width) / 2, y: Double(target.pixelSize.height) / 2))
        apply([.input(.pointer(PointerEvent(display: target.display, position: context.pointer, buttons: [],
                                            layoutGeneration: target.layoutGeneration))), .pointerMoved])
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
                lastSent = now()
                if case .pointer = event { pointerPlaced = true }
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
