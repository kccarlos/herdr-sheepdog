import Foundation
import Observation
import os
import RemoteDesktopCore
import RemoteDesktopInteraction
import RemoteDesktopRender
import SheepdogKit

/// The session page's toolbar and details card (boards 3 d, 4 c): both fade
/// 4 s after the last touch on the toolbar or its handle (a touch on the
/// picture goes to the Mac). While VoiceOver runs nothing fades (board 10);
/// the badge closes the card then.
@MainActor @Observable
final class ScreenChrome {
    static let hideAfter: Duration = .seconds(4)
    private(set) var toolbarShown = true
    private(set) var detailsShown = false
    var voiceOverRunning = false {
        didSet { if oldValue != voiceOverRunning { touched() } }
    }
    @ObservationIgnored private let sleep: (Duration) async -> Void
    @ObservationIgnored private var timer: Task<Void, Never>?

    init(sleep: @escaping (Duration) async -> Void = { try? await Task.sleep(for: $0) }) {
        self.sleep = sleep
    }

    /// Shows the toolbar and starts the 4 s again.
    func touched() {
        toolbarShown = true
        timer?.cancel()
        timer = nil
        guard !voiceOverRunning else { return }
        timer = Task { [weak self, sleep] in
            await sleep(Self.hideAfter)
            guard !Task.isCancelled, let self else { return }
            (toolbarShown, detailsShown) = (false, false)
        }
    }

    func showDetails() {
        detailsShown = true
        touched()
    }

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
    private(set) var ended: DisconnectReason?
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
    @ObservationIgnored private let marks = Signposts.marks()
    @ObservationIgnored private let deviceScale: Double
    @ObservationIgnored private var drawn: DisplayID?
    @ObservationIgnored private var paneLogged = ""
    @ObservationIgnored private var tasks: [Task<Void, Never>] = []
    @ObservationIgnored private var suspended = false
    @ObservationIgnored private var started = false
    @ObservationIgnored private var stopped = false
    /// Suspend and resume in the order asked, never overlapping.
    @ObservationIgnored private var lifecycle: Task<Void, Never>?

    /// `request`: the display the session was asked for at connect time, so
    /// the first layout pass does not ask for it again.
    init(session: any RemoteSession, connectedWith request: VirtualDisplayRequest?, deviceScale: Double,
         makeSizer: ((any DisplayConfiguration) -> ScreenSizerDriver)? = nil) {
        self.session = session
        self.deviceScale = deviceScale
        info = session.info
        sink = MarkingSink(inner: session.input, marks: marks)
        keys = ScreenKeySender(sink: sink)
        let marks = marks
        touch = ScreenTouchInput(sink: session.input, inputSent: { marks.inputSent() })
        viewport = touch.context.viewport
        if let value = session.capabilities.displayConfiguration.value {
            let configuration = ScreenLoggedDisplays(value)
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

    /// Once; again does nothing.
    func start() {
        guard !started, !stopped else { return }
        started = true
        Signposts.observe(renderer, into: marks)
        touch.onViewportChanged = { [weak self] in
            self?.viewport = $0
            self?.applyGeometry()
        }
        touch.onPointerMoved = { [weak self] in self?.renderer.setLocalPointer($0) }
        sizer?.onApplied = { [weak self] in self?.onDisplay?($0.request) }
        sizer?.onFailure = { [weak self] _, wanted in self?.displayNotApplied(wanted) }
        show(session.layout)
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
    func layout(container: CGSize, safeAreaInsets insets: ScreenSizerDriver.PaneInsets, keyboardHeight: Double) {
        touch.layout(viewSize: ViewSize(width: container.width, height: container.height),
                     safeAreaInsets: ViewInsets(top: insets.top, left: insets.leading, bottom: insets.bottom, right: insets.trailing),
                     deviceScale: deviceScale)
        touch.setObstruction(ViewInsets(bottom: keyboardHeight))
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

    /// Ends the session, once: Done, the view going away, or the Mac ending it.
    func stop() async {
        guard !stopped else { return }
        stopped = true
        tasks.forEach { $0.cancel() }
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
        case .notice(.remoteScreenLocked(let locked)): screenLocked = locked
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
        ScreenSessionLog.write(ScreenSessionLog.text(mode: info.mode, codec: codec, display: shown, failure: nil, phases: [], probe: nil))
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
