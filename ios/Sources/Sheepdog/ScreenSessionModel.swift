import Foundation
import Observation
import QuartzCore
import UIKit
import os
import RemoteDesktopCore
import RemoteDesktopInteraction
import RemoteDesktopRender
import SheepdogKit

/// The session page's toolbar, details card and mode hint (boards 3 d, 4 c,
/// 15 c): all fade 4 s after the last touch on the toolbar or its handle (a
/// touch on the picture goes to the Mac). While VoiceOver runs nothing fades
/// (board 10); the badge menu closes the card then, and there is no hint card.
@MainActor @Observable
final class ScreenChrome {
    static let hideAfter: Duration = .seconds(4)
    /// How long the open badge menu holds the toolbar: SwiftUI says the menu
    /// closed after a choice, but not after a tap outside it (seen on a device).
    static let menuHold: Duration = .seconds(15)
    private(set) var toolbarShown = true
    private(set) var detailsShown = false
    private(set) var hintShown = false
    var voiceOverRunning = false {
        didSet {
            guard oldValue != voiceOverRunning else { return }
            if voiceOverRunning { hintShown = false }   // nothing would close it
            touched()
        }
    }
    @ObservationIgnored private let sleep: (Duration) async -> Void
    @ObservationIgnored private var timer: Task<Void, Never>?

    init(sleep: @escaping (Duration) async -> Void = { try? await Task.sleep(for: $0) }) {
        self.sleep = sleep
    }

    /// Shows the toolbar and starts the 4 s again.
    func touched(hidingAfter wait: Duration = hideAfter) {
        toolbarShown = true
        timer?.cancel()
        timer = nil
        guard !voiceOverRunning else { return }
        timer = Task { [weak self, sleep] in
            await sleep(wait)
            guard !Task.isCancelled, let self else { return }
            (toolbarShown, detailsShown, hintShown) = (false, false, false)
        }
    }

    func showDetails() {
        detailsShown = true
        touched()
    }

    /// After a mode switch, for the full 4 s; announced only under VoiceOver.
    func showHint() {
        guard !voiceOverRunning else { return }
        hintShown = true
        touched()
    }

    /// The badge menu is open: the toolbar, its anchor, stays until a choice
    /// starts the 4 s again, or for `menuHold` at most.
    func hold() { touched(hidingAfter: Self.menuHold) }

    /// The badge: opens the card, or closes it.
    func toggleDetails() {
        if detailsShown { detailsShown = false; touched() } else { showDetails() }
    }

    /// A hide is waiting (tests).
    var isTimerRunning: Bool { timer != nil }

    /// Waits for the running timer (tests).
    func settle() async { await timer?.value }
}

/// A connected Mac screen (design PR 6): draws the session's first display
/// with the vendored `DisplayRenderer`, keeps the Mac's virtual display the
/// shape of the pane through `ScreenSizerDriver` (never the keyboard: it is
/// only an obstruction the picture moves above), sends the Mac keys, and
/// feeds the measurement signposts (PR 8).
@MainActor @Observable
final class ScreenSessionModel {
    @ObservationIgnored let renderer = DisplayRenderer()
    let keys: ScreenKeySender
    let info: SessionInfo
    private(set) var codec: String?
    private(set) var display: RemoteDisplay?
    private(set) var screenLocked = false
    /// A password field has the Mac's secure input on: typing beyond ASCII is not pasted.
    private(set) var secureInput = false
    /// The Mac's displays sleep (about 30 s idle at its lock screen): no
    /// picture comes until something wakes them.
    private(set) var displaysAsleep = false
    private(set) var ended: DisconnectReason?
    private(set) var inputMode: ScreenInputMode
    /// Fit or Fill, kept per Mac like the input mode.
    private(set) var fit: ScreenFit
    private(set) var soundOn = false
    private(set) var voiceHeld = true
    @ObservationIgnored private let sound: ScreenSound
    @ObservationIgnored private let claim: VoiceAudioClaim
    /// Paste to Mac and Copy from Mac; nil without the capability.
    @ObservationIgnored let clipboard: ScreenClipboard?
    /// Trackpad mode's pointer ring (board 16): a layer above the picture,
    /// moved from the pointer callbacks, no per-sample observable state.
    @ObservationIgnored let ring = ScreenSessionModel.makeRing()
    /// Whether the ring shows: a hidden Mac cursor or a recent move.
    @ObservationIgnored private(set) var ringState = ScreenPointerRing()
    @ObservationIgnored private var ringFade: Task<Void, Never>?
    @ObservationIgnored private var ringFadeAt: Double?
    /// The session ended by itself or by the person (PR 10's reconnect).
    @ObservationIgnored var onEnded: ((DisconnectReason) -> Void)?
    /// The display this session now has, or last asked for and did not get:
    /// what a reconnect asks for at once.
    @ObservationIgnored var onDisplay: ((VirtualDisplayRequest) -> Void)?
    /// Touch input (PR 7); it owns the viewport the picture is drawn in.
    @ObservationIgnored let touch: ScreenTouchInput
    private(set) var viewport: ViewportModel
    @ObservationIgnored private(set) var sizer: ScreenSizerDriver?
    @ObservationIgnored private let session: any RemoteSession
    @ObservationIgnored private let sink: MarkingSink
    @ObservationIgnored let wake: ScreenDisplayWake
    @ObservationIgnored private let marks = Signposts.marks()
    @ObservationIgnored private let deviceScale: Double
    @ObservationIgnored private let computerID: String?
    @ObservationIgnored private let modes: ScreenInputModeRecord
    @ObservationIgnored private var drawn: DisplayID?
    @ObservationIgnored private var paneLogged = ""
    /// The last `layout` call, so a Fit or Fill switch lays out again.
    @ObservationIgnored private var lastLayout: (container: CGSize, insets: ScreenSizerDriver.PaneInsets, keyboard: Double, keyBar: Double)?
    @ObservationIgnored private var tasks: [Task<Void, Never>] = []
    @ObservationIgnored private var suspended = false
    @ObservationIgnored private var started = false
    @ObservationIgnored private var stopped = false
    /// Suspend and resume in the order asked, never overlapping.
    @ObservationIgnored private var lifecycle: Task<Void, Never>?

    /// `request`: the display the session was asked for at connect time, so
    /// the first layout pass does not ask for it again.
    init(session: any RemoteSession, connectedWith request: VirtualDisplayRequest?, deviceScale: Double,
         computerID: String? = nil, defaults: UserDefaults = .standard, claim: VoiceAudioClaim? = nil,
         makeSizer: ((any DisplayConfiguration) -> ScreenSizerDriver)? = nil,
         makePlayer: @escaping () -> any ScreenAudioPlaying = { AudioPlayer() }) {
        self.session = session
        self.claim = claim ?? .shared
        // Never in Standard, which has no sound stream (the note and the docs say so).
        sound = ScreenSound(output: session.info.mode == .standard ? nil : session.capabilities.audio.value, makePlayer: makePlayer)
        self.deviceScale = deviceScale
        self.computerID = computerID
        let modes = ScreenInputModeRecord(defaults: defaults)
        self.modes = modes
        let mode = modes.mode(for: computerID)
        inputMode = mode
        fit = modes.fit(for: computerID)
        info = session.info
        sink = MarkingSink(inner: session.input, marks: marks)
        let keys = ScreenKeySender(sink: sink)
        self.keys = keys
        clipboard = session.capabilities.clipboard.value.map { ScreenClipboard(clipboard: $0, pressPaste: ScreenClipboard.pressPaste(keys)) }
        let marks = marks
        touch = ScreenTouchInput(sink: session.input, inputSent: { marks.inputSent() })
        touch.setMode(mode)
        viewport = touch.context.viewport
        wake = ScreenDisplayWake(input: session.input)
        if let value = session.capabilities.displayConfiguration.value {
            let configuration = ScreenLoggedDisplays(ScreenWakingDisplays(value, wake: wake))
            let sizer = makeSizer?(configuration) ?? ScreenSizerDriver(configuration: configuration, deviceScale: deviceScale)
            sizer.markApplied(request)
            self.sizer = sizer
        }
    }

    /// Input events sent so far, each one marked for TouchToFrame.
    var inputsMarked: Int { sink.sent }

    var sizeText: String {
        guard let display else { return "" }
        let scale = max(display.scale, 1)
        return "\(Int(Double(display.pixelSize.width) / scale))×\(Int(Double(display.pixelSize.height) / scale))"
    }

    private var modeName: String { info.mode == .highPerformance ? "High Performance" : "Standard" }

    /// The details card's first line (board 3 d).
    var details: String { ([modeName, codec, sizeText.isEmpty ? nil : sizeText] as [String?]).compactMap { $0 }.joined(separator: " · ") }
    var security: String { info.isEncrypted ? "Encrypted (\(info.securityDescription))" : info.securityDescription }
    /// What VoiceOver reads for the mode badge (board 10).
    var badgeAccessibilityLabel: String {
        ([modeName, codec, sizeText.isEmpty ? nil : sizeText.replacingOccurrences(of: "×", with: " by ")] as [String?])
            .compactMap { $0 }.joined(separator: ", ")
    }

    /// The badge's words: the input, and Standard when High Performance couldn't be used.
    var badgeText: String { ScreenSessionView.name(inputMode) + (info.mode == .standard ? " · Standard" : "") }
    /// The details card's line in Standard: one note whatever the cause (that is in the log).
    var standardNote: String? {
        info.mode == .standard ? "People at the Mac can see this screen: High Performance isn't available here, so this is Standard, the Mac's own screen; "
            + "slower, and no Mac sound. To try High Performance again, leave and show the screen again." : nil
    }
    /// Said by VoiceOver once a session starts in Standard.
    func standardAnnouncement(mac: String) -> String? {
        info.mode == .standard ? "\(mac) in Standard: people at the Mac can see the screen, and there is no Mac sound." : nil
    }

    /// The badge menu's Touch or Trackpad, kept for this Mac.
    func setInputMode(_ mode: ScreenInputMode) {
        guard mode != inputMode else { return }
        inputMode = mode
        touch.setMode(mode)
        modes.set(mode, for: computerID)
        if mode == .trackpad { ringState.moved(at: ProcessInfo.processInfo.systemUptime) }   // shows where the pointer is
        placeRing()
    }

    /// The badge menu's Fill screen, kept for this Mac: asks the Mac for the
    /// new display as a rotation does.
    func setFit(_ fit: ScreenFit) {
        guard fit != self.fit else { return }
        self.fit = fit
        modes.set(fit, for: computerID)
        if let last = lastLayout { layout(container: last.container, safeAreaInsets: last.insets, keyboardHeight: last.keyboard, keyBarHeight: last.keyBar) }
    }

    var soundAvailable: Bool { sound.available }

    func setSound(_ on: Bool) { soundOn = on; updateSound() }

    private func updateSound() {
        if started, !stopped { sound.update(on: soundOn, suspended: suspended, voiceHeld: voiceHeld) }
    }

    /// Follows the voice's claim while the session runs; each change re-arms.
    private func watchVoice() {
        guard !stopped else { return }
        voiceHeld = withObservationTracking { claim.held } onChange: { [weak self] in
            Task { @MainActor in self?.watchVoice() }
        }
        updateSound()
    }

    /// Once; again does nothing.
    func start() {
        guard !started, !stopped else { return }
        started = true
        watchVoice()
        clipboard?.watch()
        Signposts.observe(renderer, into: marks)
        touch.onViewportChanged = { [weak self] in
            self?.viewport = $0
            self?.applyGeometry()
            self?.placeRing()
        }
        touch.onPointerMoved = { [weak self] in
            guard let self else { return }
            renderer.setLocalPointer($0)
            if touch.lastMoveWasOurs, inputMode == .trackpad { ringState.moved(at: ProcessInfo.processInfo.systemUptime) }   // the Mac's own moves show its cursor
            placeRing()
        }
        sizer?.onApplied = { [weak self] in self?.onDisplay?($0.request) }
        sizer?.onFailure = { [weak self] _, wanted in self?.displayNotApplied(wanted) }
        show(session.layout)
        #if DEBUG
        if testPassword == nil {
            testPassword = ScreenTestUnlock.password(environment: ProcessInfo.processInfo.environment, now: Date(),
                                                     firstSession: ScreenTestUnlock.sessionsStarted == 0)
        }
        ScreenTestUnlock.sessionsStarted += 1
        if testPassword != nil {
            ScreenSessionLog.write("screen test: sign-in armed")
            let fallback = testUnlockFallback
            tasks.append(Task { [weak self] in try? await Task.sleep(for: fallback); self?.unlockForTests() })
        }
        #endif
        // A second subscriber is fine: the stream replays the latest state.
        let cursor = session.cursor()
        tasks.append(Task { [weak self] in
            var moves: UInt64?
            for await state in cursor {
                if let self, self.ringState.cursorHidden == state.isVisible {
                    self.ringState.cursorHidden = !state.isVisible
                    self.placeRing()
                }
                // Each move made at the Mac (Cursor.swift). The position alone is
                // our own last move, so at a usual start nothing comes here and a
                // Trackpad starts in the middle.
                guard let position = state.position, state.remoteMoves != 0, moves != state.remoteMoves else { continue }
                moves = state.remoteMoves
                self?.macPointerMoved(position)
            }
        })
        let events = session.events()
        tasks.append(Task { [weak self] in
            for await event in events { self?.handle(event) }
        })
        if let statistics = session.capabilities.statistics.value?.statistics() {
            tasks.append(Task { [weak self] in
                for await value in statistics where value.videoCodec != nil && value.videoCodec != self?.codec {
                    self?.codec = value.videoCodec
                    self?.log()
                }
            })
        }
    }

    /// The view's size and safe area; the keyboard only moves the picture.
    func layout(container: CGSize, safeAreaInsets safeArea: ScreenSizerDriver.PaneInsets, keyboardHeight: Double, keyBarHeight: Double = 0) {
        lastLayout = (container, safeArea, keyboardHeight, keyBarHeight)
        let insets = fit.insets(safeArea)   // Fill: the picture and the display use the whole screen
        touch.layout(viewSize: ViewSize(width: container.width, height: container.height),
                     safeAreaInsets: ViewInsets(top: insets.top, left: insets.leading, bottom: insets.bottom, right: insets.trailing),
                     deviceScale: deviceScale)
        // The Mac key bar sits on the keyboard: the pointer is kept above both.
        touch.setObstruction(ViewInsets(bottom: keyboardHeight > 0 ? keyboardHeight + keyBarHeight : 0))
        viewport = touch.context.viewport
        applyGeometry()
        sizer?.paneChanged(container: container, safeAreaInsets: insets)
        let pane = ScreenSessionLog.pane("session", container: container, insets: insets)
        if pane != paneLogged {
            paneLogged = pane
            ScreenSessionLog.write(pane)
        }
    }

    /// iOS ends an app that draws with the GPU in the background.
    func setActive(_ active: Bool) {
        guard !stopped, active == suspended else { return }
        suspended = !active
        updateSound()   // before the session suspends: no sound in the background
        keys.connectionChanged(connected: active)
        if active {
            renderer.resumeDrawing()
        } else {
            touch.cancel()
            renderer.suspendDrawing()
        }
        let previous = lifecycle
        lifecycle = Task { [session] in
            await previous?.value
            if active { await session.resume() } else { await session.suspend() }
        }
    }

    /// The asleep note's button: wakes the Mac's displays.
    func wakeDisplays() { wake.send() }

    /// Ends the session, once: Done, the view going away, or the Mac ending it.
    func stop() async {
        guard !stopped else { return }
        stopped = true
        sound.stop()
        clipboard?.stop()
        tasks.forEach { $0.cancel() }
        ringFade?.cancel()
        ringFadeAt = nil
        touch.cancel()
        sizer?.stop()
        renderer.stop()
        keys.releaseAll()
        keys.connectionChanged(connected: false)
        await lifecycle?.value
        await session.disconnect()
    }

    private func handle(_ event: RemoteDesktopCore.SessionEvent) {
        switch event {
        case .layoutChanged(let layout): show(layout)
        case .notice(.remoteScreenLocked(let locked)):
            screenLocked = locked
            #if DEBUG
            if locked { unlockForTests() }
            #endif
        case .notice(.remoteSecureInput(let on)):
            secureInput = on
            #if DEBUG
            if on { unlockForTests() }   // the lock screen's password field
            #endif
        case .notice(.remoteDisplaysAsleep(let asleep)):
            displaysAsleep = asleep
            wake.changed(asleep: asleep)
            ScreenSessionLog.write("screen displays asleep=\(asleep)")
        case .stateChanged(.disconnected(let reason)): end(reason)
        default: break
        }
    }

    private func end(_ reason: DisconnectReason) {
        ended = reason
        keys.connectionChanged(connected: false)
        onEnded?(reason)
        Task { await stop() }
    }

    /// The Mac did not apply a display change (a rotation, a window resize)
    /// in time. Rather than a picture stuck at the old size, PR 10's one quiet
    /// reconnect, at the display wanted; never a page for a rotation.
    private func displayNotApplied(_ wanted: VirtualDisplayRequest) {
        guard !stopped, ended == nil else { return }
        ScreenSessionLog.write("screen display change not applied; reconnecting at \(ScreenSessionLog.size(wanted))")
        onDisplay?(wanted)
        end(.connectionLost(detail: "the Mac did not apply the display change"))
    }

    #if DEBUG
    /// Real-Mac UI tests sign in at the lock screen through the session, never through XCUITest
    /// (`ScreenTestUnlock`): once, when the Mac asks or 2 s after the first picture.
    @ObservationIgnored var testPassword: String?
    /// After the first picture; a unit test shortens it.
    @ObservationIgnored var testUnlockFallback: Duration = .seconds(2)
    @ObservationIgnored private var unlockedForTests = false
    private func unlockForTests() {
        guard !unlockedForTests, ended == nil, !stopped, let password = testPassword, !password.isEmpty else { return }
        unlockedForTests = true
        session.input.send(.text(password))
        session.input.send(.key(KeyEvent(key: .returnOrEnter, phase: .down)))
        session.input.send(.key(KeyEvent(key: .returnOrEnter, phase: .up)))
        ScreenSessionLog.write("screen test: signed in at the lock screen")
    }
    #endif

    private func show(_ layout: DesktopLayout) {
        guard let first = layout.displays.first else { return }
        if drawn != first.id {
            drawn = first.id
            renderer.start(frames: session.frames(for: first.id), cursor: session.cursor())
        }
        if display != first { ScreenSessionLog.write(ScreenSessionLog.shown(first)) }
        display = first
        touch.show(PointerTarget(display: first, layout: layout))
        viewport = touch.context.viewport
        applyGeometry()
        placeRing()
    }

    /// The Mac's pointer moved without us (its own mouse), in desktop pixels.
    private func macPointerMoved(_ position: PixelPoint) {
        guard let origin = display?.frameInDesktop else { return }
        let point = PixelPoint(x: position.x - Double(origin.x), y: position.y - Double(origin.y))
        #if DEBUG
        let ours = touch.context.pointer
        let taken = touch.placePointer(point)
        // The device checks read how far it was from ours.
        ScreenSessionLog.write("screen mac pointer \(taken ? "taken" : "not now") off=\(Int(point.x - ours.x)),\(Int(point.y - ours.y))")
        #else
        touch.placePointer(point)
        #endif
    }

    /// The ring on the pointer, in Trackpad only, once there is a pointer to mark.
    /// `isHidden` is Trackpad's rail; the opacity is `ringState`, faded out (not with Reduce Motion).
    private func placeRing() {
        let now = ProcessInfo.processInfo.systemUptime
        let shown = ringState.shows(at: now)
        CATransaction.begin()
        CATransaction.setDisableActions(true)
        ring.isHidden = !(inputMode == .trackpad && touch.pointerPlaced && touch.context.target != nil)
        let spot = touch.context.viewport.viewPoint(for: touch.context.pointer)
        ring.position = CGPoint(x: spot.x, y: spot.y)
        CATransaction.commit()
        CATransaction.begin()
        CATransaction.setDisableActions(shown || UIAccessibility.isReduceMotionEnabled)
        CATransaction.setAnimationDuration(0.3)
        ring.opacity = shown ? 1 : 0
        CATransaction.commit()
        let hidesAt = ring.isHidden ? nil : ringState.hidesAt(after: now)
        // A pending fade that is not later stays (the deadline only grows: the last move plus the
        // linger): when it wakes it schedules the later one. So a
        // drag does not make a new task for each pointer sample.
        if let at = hidesAt, let pending = ringFadeAt, pending <= at { return }
        if hidesAt == nil, ringFadeAt == nil { return }
        ringFade?.cancel()
        ringFadeAt = hidesAt
        ringFade = hidesAt.map { at in
            Task { [weak self] in
                try? await Task.sleep(for: .seconds(at - now))
                guard !Task.isCancelled else { return }
                self?.ringFadeAt = nil
                self?.placeRing()
            }
        }
    }

    /// 32 pt, a 2 pt white line with a thin dark edge: it reads on any picture.
    private static func makeRing() -> CAShapeLayer {
        let ring = CAShapeLayer()
        ring.bounds = CGRect(x: 0, y: 0, width: 32, height: 32)
        ring.path = CGPath(ellipseIn: ring.bounds.insetBy(dx: 2, dy: 2), transform: nil)
        ring.fillColor = nil
        ring.strokeColor = CGColor(gray: 1, alpha: 1)
        ring.lineWidth = 2
        ring.shadowColor = CGColor(gray: 0, alpha: 1)
        ring.shadowOpacity = 0.8
        ring.shadowRadius = 1
        ring.shadowOffset = .zero
        ring.isHidden = true
        ring.opacity = 0   // shown by `ringState` only
        return ring
    }

    private func applyGeometry() {
        guard let display else { return }
        let frame = viewport.contentFrame
        renderer.setGeometry(RenderGeometry(
            viewSize: CGSize(width: viewport.viewSize.width, height: viewport.viewSize.height), deviceScale: deviceScale,
            contentFrame: CGRect(x: frame.x, y: frame.y, width: frame.width, height: frame.height),
            remoteScale: display.scale, desktopOrigin: PixelPoint(x: Double(display.frameInDesktop.x), y: Double(display.frameInDesktop.y))))
    }

    private func log() {
        let shown = display.map { VirtualDisplayRequest(pointSize: PixelSize(width: Int(Double($0.pixelSize.width) / max($0.scale, 1)),
                                                                               height: Int(Double($0.pixelSize.height) / max($0.scale, 1))),
                                                        scale: Int($0.scale)) }
        ScreenSessionLog.write(ScreenSessionLog.text(mode: info.mode, codec: codec, display: shown, failure: nil, phases: []))
    }
}

/// Wakes the Mac's displays. Asleep, a Mac sends no picture and ignores
/// display changes (a rotation would time out and the stream stall), so a
/// display change waits for them to wake.
@MainActor
final class ScreenDisplayWake {
    private(set) var asleep = false
    /// The longest a display change waits for sleeping displays; a unit test shortens it.
    var limit: Duration = .seconds(1)
    private let input: any InputSink

    init(input: any InputSink) {
        self.input = input
    }

    func changed(asleep: Bool) { self.asleep = asleep }

    /// A right Shift press: it wakes a Mac and types nothing. The Mac keys
    /// latch the left modifiers, so it never lets go of a latched Shift.
    func send() {
        input.send(.key(KeyEvent(key: .rightShift, phase: .down)))
        input.send(.key(KeyEvent(key: .rightShift, phase: .up)))
    }

    /// Presses Shift before a display change, so the Mac's displays cannot
    /// fall asleep while it is applied (seen on 12-14), and waits until
    /// sleeping ones are awake, at most `limit` (a Mac wakes in about 0.1 s
    /// and takes a change asked right after a wake). One still asleep then
    /// gets the change anyway; if it does not apply it, the session's one
    /// quiet reconnect asks again.
    func awake() async {
        send()
        let deadline = ContinuousClock.now + limit
        while asleep, ContinuousClock.now < deadline {
            try? await Task.sleep(for: .milliseconds(20))
        }
    }
}

/// Wakes the Mac's displays before each display change.
final class ScreenWakingDisplays: DisplayConfiguration, @unchecked Sendable {
    private let inner: any DisplayConfiguration
    private let wake: ScreenDisplayWake

    init(_ inner: any DisplayConfiguration, wake: ScreenDisplayWake) {
        self.inner = inner
        self.wake = wake
    }

    var limits: DisplayConfigurationLimits { inner.limits }

    func setVirtualDisplays(_ requests: [VirtualDisplayRequest]) async throws {
        await wake.awake()
        try await inner.setVirtualDisplays(requests)
    }

    func selectPhysicalDisplays(_ selection: PhysicalDisplaySelection) async throws {
        try await inner.selectPhysicalDisplays(selection)
    }
}

/// Sends input to the Mac and starts the TouchToFrame interval for each event.
final class MarkingSink: InputSink, @unchecked Sendable {
    private let inner: any InputSink
    private let marks: ScreenFrameMarks<OSSignpostIntervalState>
    private let count = OSAllocatedUnfairLock(initialState: 0)

    init(inner: any InputSink, marks: ScreenFrameMarks<OSSignpostIntervalState>) {
        self.inner = inner
        self.marks = marks
    }

    var sent: Int { count.withLock { $0 } }

    func send(_ event: InputEvent) {
        inner.send(event)
        marks.inputSent()
        count.withLock { $0 += 1 }
    }
}

#if DEBUG
/// High Performance never reports the lock screen: the run script's lock check (its time, as
/// SHEEPDOG_SCREEN_TEST_UNLOCK) arms the first session of a process, for 60 s.
@MainActor enum ScreenTestUnlock {
    static var sessionsStarted = 0

    nonisolated static func password(environment: [String: String], now: Date, firstSession: Bool) -> String? {
        guard firstSession, let checked = environment["SHEEPDOG_SCREEN_TEST_UNLOCK"].flatMap(Double.init),
              let password = environment["SHEEPDOG_SCREEN_TEST_PASSWORD"], !password.isEmpty else { return nil }
        let age = now.timeIntervalSince1970 - checked
        return age >= -5 && age <= 60 ? password : nil   // -5: the device's clock may run a little behind
    }
}
#endif
