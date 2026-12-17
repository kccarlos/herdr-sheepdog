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
    /// Whether the last `onPointerMoved` came from our own input (a finger, a mouse), not a move
    /// made at the Mac (taken now or once quiet) or a resize: the ring shows after ours only.
    public private(set) var lastMoveWasOurs = false
    public var onFeedback: ((InteractionEffect.Feedback) -> Void)?

    public private(set) var context = InteractionContext()
    public private(set) var mode = ScreenInputMode.touch
    /// `context.pointer` is where the Mac's pointer is: set by any pointer
    /// event sent, by `placePointer`, and kept through a resize.
    public private(set) var pointerPlaced = false
    /// Input is quiet once nothing was sent for this long (review r2).
    public static let quietTime = 0.3

    private let sink: any InputSink
    private let inputSent: () -> Void
    private let now: () -> Double
    private let sleep: (Double) async -> Void
    private let configuration: GestureConfiguration
    private var interpreter: any GestureInterpreter
    /// An iPad's mouse or trackpad, in both modes; it shares `context`.
    private var pointer: PointerInterpreter
    private var lastSent: Double?
    private var recentlySent: [(time: Double, point: PixelPoint)] = []
    private var pendingMacPointer: PixelPoint?
    private var pendingTask: Task<Void, Never>?
    private var timer: Task<Void, Never>?
    private var timerDeadline: Double?
    private var fingers = Set<Int>()
    /// Fingers that touched down while the mouse held a button or scrolled: the mouse owns input
    /// until they lift (review S4).
    private var ignoredFingers = Set<Int>()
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
        pointer = PointerInterpreter(configuration: configuration)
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

    /// From `PointerTarget(display:layout:)`; `nil` sends nothing. A new display size (a rotation,
    /// a window resize) scales the pointer into it, sending nothing: the Mac moves its own then.
    public func show(_ target: PointerTarget?) {
        let old = context.target?.pixelSize
        context.target = target
        guard let target else { return }
        changeViewport { $0.contentSize = target.pixelSize }
        guard pointerPlaced, let old, old != target.pixelSize, old.width > 0, old.height > 0 else { return }
        movePointer(to: PixelPoint(x: context.pointer.x * Double(target.pixelSize.width) / Double(old.width),
                                   y: context.pointer.y * Double(target.pixelSize.height) / Double(old.height)))
    }

    /// Cancels what is in progress first, so nothing stays pressed and no timer or two-finger
    /// tap carries over. A Trackpad with no pointer yet starts in the display's middle.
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

    /// A move made at the Mac (display pixels): the pointer goes there, sending nothing. While
    /// input is not quiet (a gesture, a held mouse button or a scroll, or an event sent within
    /// `quietTime`) it waits (review S3), unless it is a position we sent (our own move reported
    /// late, review r2) or we send a pointer event first. Says whether it was taken now.
    @discardableResult public func placePointer(_ point: PixelPoint) -> Bool {
        guard context.target != nil else { return false }
        guard idle, lastSent.map({ now() - $0 >= Self.quietTime }) ?? true else {
            if !recentlySent.contains(where: { abs($0.point.x - point.x) <= 2 && abs($0.point.y - point.y) <= 2 }) {
                pendingMacPointer = point
                takePendingWhenQuiet()
            }
            return false
        }
        take(point)
        return true
    }

    /// No finger gesture, mouse button or scroll in progress.
    private var idle: Bool { interpreter.isIdle && pointer.isIdle }

    private func take(_ point: PixelPoint) {
        pendingMacPointer = nil
        let first = !pointerPlaced
        pointerPlaced = true
        if !movePointer(to: point), first { lastMoveWasOurs = false; onPointerMoved?(context.pointer) }   // place the ring
    }

    public func fit() {
        changeViewport { $0.setMode(.fit) }
    }

    /// Every sample of one platform event, in one call.
    public func handle(_ samples: [TouchSample]) {
        if !pointer.isIdle, fingers.isEmpty { ignoredFingers.formUnion(samples.filter { $0.phase == .began }.map(\.id)) }
        let ignored = ignoredFingers
        ignoredFingers.subtract(samples.filter { $0.phase == .ended || $0.phase == .cancelled }.map(\.id))
        let samples = samples.filter { !ignored.contains($0.id) }
        guard !samples.isEmpty else { return }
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

    /// Held buttons come up and a scroll ends, fingers' and the mouse's.
    public func cancel() {
        fingers = []
        ignoredFingers = []
        apply(interpreter.cancel(context: &context) + pointer.cancel(context: &context))
    }

    // MARK: An iPad's mouse or trackpad (board 17): absolute, as on a Mac

    /// While fingers touch, they own input and the mouse is ignored (review S4).
    public func pointerMoved(to location: ViewPoint) {
        guard fingers.isEmpty else { return }
        apply(pointer.move(to: location, context: &context))
    }

    /// Every mouse button now held.
    public func pointerButtons(_ buttons: PointerButtons, at location: ViewPoint) {
        guard fingers.isEmpty else { return }
        apply(pointer.setButtons(buttons, at: location, context: &context))
    }

    public func pointerScroll(by delta: ViewVector, at location: ViewPoint, phase: ScrollEvent.Phase, isPrecise: Bool) {
        guard fingers.isEmpty else { return }
        apply(pointer.scroll(by: delta, at: location, phase: phase, isPrecise: isPrecise, context: &context))
    }

    /// Zooms the view only; at the end a zoom near fit snaps to fit.
    public func pointerMagnify(by factor: Double, at location: ViewPoint, ended: Bool) {
        guard fingers.isEmpty else { return }
        apply(pointer.magnify(by: factor, at: location, context: &context))
        if ended { changeViewport { $0.settle() } }
    }

    public func pointerCancelled() {
        apply(pointer.cancel(context: &context))
    }

    /// Waits until no timer is left (tests).
    func settle() async {
        while let running = timer { await running.value; if timer == running { break } }
        while let waiting = pendingTask { await waiting.value; if pendingTask == waiting { break } }
    }

    @discardableResult private func movePointer(to point: PixelPoint) -> Bool {
        guard let target = context.target, target.clamp(point) != context.pointer else { return false }
        context.pointer = target.clamp(point)
        lastMoveWasOurs = false   // the Mac's own move or a resize; ours come through `apply`
        onPointerMoved?(context.pointer)
        return true
    }

    private func takePendingWhenQuiet() {
        guard pendingMacPointer != nil, idle, pendingTask == nil else { return }
        let wait = (lastSent ?? now()) + Self.quietTime - now()
        pendingTask = Task { [weak self, sleep = self.sleep] in
            await sleep(wait)
            guard let self, !Task.isCancelled else { return }   // cancelled by any pointer event sent
            pendingTask = nil
            if let point = pendingMacPointer, idle { take(point) }
        }
    }

    /// Trackpad, nothing placed yet: the middle, with one move so the Mac's pointer is under the ring.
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
                if case .pointer(let pointer) = event {
                    pointerPlaced = true
                    recentlySent = recentlySent.filter { now() - $0.time < Self.quietTime } + [(time: now(), point: pointer.position)]
                    pendingTask?.cancel()   // the Mac's pointer is on ours now
                    (pendingMacPointer, pendingTask) = (nil, nil)
                }
            case .viewportChanged: viewportChanged = true
            case .pointerMoved: pointerMoved = true
            case .feedback(let kind): onFeedback?(kind)
            case .pointerPushedPastEdge: break   // trackpad mode only
            }
        }
        if viewportChanged { onViewportChanged?(context.viewport) }
        if pointerMoved { lastMoveWasOurs = true; onPointerMoved?(context.pointer) }
        schedule()
        takePendingWhenQuiet()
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
