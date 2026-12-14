import CoreGraphics
import Foundation
import RemoteDesktopCore
import RemoteDesktopInteraction

/// Keeps a screen session's virtual display the shape of its pane.
///
/// The view reports its container size and the safe-area insets without the keyboard (it covers
/// the bottom and the view pans), so the keyboard cannot change the pane. This driver has no
/// keyboard input: the caller (the session view) must never pass keyboard height in. The vendored
/// `VirtualDisplaySizer` waits until the pane has been still for 0.35 s; this driver sleeps to
/// its deadline and makes the one `setVirtualDisplays` call, one at a time.
@MainActor
public final class ScreenSizerDriver {
    /// Safe-area insets in points, without the keyboard.
    public struct PaneInsets: Equatable {
        public var top, leading, bottom, trailing: Double
        public init(top: Double = 0, leading: Double = 0, bottom: Double = 0, trailing: Double = 0) {
            self.top = top; self.leading = leading; self.bottom = bottom; self.trailing = trailing
        }
    }

    /// Called when the Mac did not apply a display change, with the display that was asked for. The
    /// driver does not retry by itself: the old display stays until the pane next changes (even to
    /// the same size, a layout pass), when the same request is proposed again.
    public var onFailure: ((Error, VirtualDisplayRequest) -> Void)?
    /// Called after a display change went through, with the zoom that fits it into the pane.
    public var onApplied: ((VirtualDisplaySizer.Proposal) -> Void)?

    private let configuration: any DisplayConfiguration
    private let deviceScale: Double
    private let now: () -> Double
    private let sleep: (Double) async -> Void
    private var sizer: VirtualDisplaySizer
    private var task: Task<Void, Never>?
    private var stopped = false

    public init(
        configuration: any DisplayConfiguration, deviceScale: Double, debounce: Double = 0.35,
        now: @escaping () -> Double = { ProcessInfo.processInfo.systemUptime },
        sleep: @escaping (Double) async -> Void = { try? await Task.sleep(nanoseconds: UInt64($0 * 1e9)) }
    ) {
        self.configuration = configuration
        self.deviceScale = deviceScale
        self.now = now
        self.sleep = sleep
        sizer = VirtualDisplaySizer(limits: configuration.limits, debounceInterval: debounce)
    }

    /// The display the session was connected with, so the first layout pass does not ask for it again.
    /// Its residual zoom is not known here; the caller computes the zoom for that display itself.
    public func markApplied(_ request: VirtualDisplayRequest?) {
        sizer.markApplied(request.map { VirtualDisplaySizer.Proposal(request: $0, residualZoom: 1) })
    }

    /// The display to connect with: what this driver would ask for at once for the same pane.
    /// Hand the same value to `markApplied` once connected.
    public nonisolated static func request(
        container: CGSize, safeAreaInsets: PaneInsets, deviceScale: Double, limits: DisplayConfigurationLimits
    ) -> VirtualDisplayRequest? {
        VirtualDisplaySizer.proposal(forPane: pane(container, safeAreaInsets), deviceScale: deviceScale, limits: limits)?.request
    }

    public func paneChanged(container: CGSize, safeAreaInsets: PaneInsets) {
        guard !stopped else { return }
        sizer.paneChanged(to: Self.pane(container, safeAreaInsets), deviceScale: deviceScale, at: now())
        if task == nil { task = Task { [weak self] in await self?.run() } }
    }

    private nonisolated static func pane(_ container: CGSize, _ insets: PaneInsets) -> ViewSize {
        ViewSize(
            width: max(0, Double(container.width) - insets.leading - insets.trailing),
            height: max(0, Double(container.height) - insets.top - insets.bottom)
        )
    }

    public func stop() {
        stopped = true
        task?.cancel()
        sizer.reset()
    }

    /// Waits until nothing is pending (tests).
    func settle() async { await task?.value }

    private func run() async {
        while !stopped, let deadline = sizer.nextDeadline {
            let wait = deadline - now()
            if wait > 0 { await sleep(wait) }
            guard !stopped else { break }
            let previous = sizer.lastProposal
            if let proposal = sizer.poll(at: now()) { await apply(proposal, previous: previous) }
        }
        task = nil
    }

    private func apply(_ proposal: VirtualDisplaySizer.Proposal, previous: VirtualDisplaySizer.Proposal?) async {
        do {
            try await configuration.setVirtualDisplays([proposal.request])
            if !stopped { onApplied?(proposal) }
        } catch {
            guard !stopped else { return }
            sizer.markApplied(previous)
            onFailure?(error, proposal.request)
        }
    }
}
