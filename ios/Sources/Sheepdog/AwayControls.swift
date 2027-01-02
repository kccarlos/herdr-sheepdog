import ActivityKit
import MediaPlayer
import SheepdogKit
import SwiftUI

/// Everything that lets the user run the voice session away from the
/// screen: the Live Activity (lock screen and Dynamic Island) and the
/// earbud remote with its Now Playing entry. Both follow one
/// `LiveActivityContent` (SheepdogKit), live exactly as long as the voice
/// session does, and are fed from `SessionViewModel.publish()` and the
/// daemon state. Their buttons come back as `AppRoute`s through `onRoute`.
@MainActor
final class AwayControls {
    var onRoute: (AppRoute) -> Void = { _ in }

    private let activity = VoiceLiveActivity.shared
    private let remote = EarbudRemote()

    init() {
        remote.onCommand = { [weak self] command in self?.onRoute(command.route) }
    }

    /// nil: no session, so both go away at once.
    func sync(_ state: LiveActivityContent?, voiceName: String) {
        activity.sync(state, voiceName: voiceName)
        remote.sync(state, voiceName: voiceName)
    }

    /// The banner up now came by push, because an agent waits.
    var showsWaitingBanner: Bool { activity.waitingOnly }

    /// The current computer's state came in and no voice runs.
    func syncWaiting(_ content: LiveActivityContent) { activity.syncWaiting(content) }

    /// The banner may show what the daemon pushed: the next sync writes
    /// it again.
    func forgetShownActivity() {
        activity.forgetShown()
    }

    /// The app is being terminated: leave no voice banner behind. One that
    /// shows who waits stays, the daemon's again.
    func tearDown() {
        activity.sync(nil, voiceName: "")
        remote.sync(nil, voiceName: "")
    }
}

/// What `VoiceLiveActivity` needs of ActivityKit's activity. The unit tests
/// have their own: real ones keep the simulator busy for minutes.
protocol BannerActivity: Sendable {
    var id: String { get }
    var content: ActivityContent<LiveActivityContent> { get }
    var activityState: ActivityState { get }
    var pushToken: Data? { get }
    func update(_ content: ActivityContent<LiveActivityContent>) async
    func end(_ content: ActivityContent<LiveActivityContent>?, dismissalPolicy: ActivityUIDismissalPolicy) async
    /// Returns once the user swiped it away or it ended.
    func untilGone() async
    func eachToken(_ got: @MainActor (Data) -> Void) async
}

extension Activity: BannerActivity where Attributes == VoiceSessionAttributes {
    func untilGone() async {
        for await state in activityStateUpdates where state == .dismissed || state == .ended { return }
    }

    func eachToken(_ got: @MainActor (Data) -> Void) async {
        for await token in pushTokenUpdates { await got(token) }
    }
}

/// The voice session's Live Activity: started when a session starts (the
/// app is in the foreground then), updated locally while the app runs —
/// the audio session keeps it running with the screen locked — and ended
/// with immediate dismissal when the session ends. It is requested with a
/// push token (`onPushToken`), which the app gives the daemon: once the
/// app has been away for a while, the daemon pushes the updates
/// (dev/reference/push.md "Live Activity updates").
///
/// Without a voice session the daemon can start the same banner by push,
/// when an agent waits and the app is closed. The app then takes it as its
/// own (`observe`, `waitingOnly`) rather than starting a second one.
@MainActor
final class VoiceLiveActivity {
    private typealias Content = LiveActivityContent

    /// One for the app: iOS may start it in the background only to hand
    /// over a banner, before any screen or `SessionViewModel` exists.
    static let shared = VoiceLiveActivity()

    /// The banner's push token (hex) and `waitingOnly`, nil when the banner
    /// is gone: the daemon keeps it current while the app is away.
    var onPushToken: ((token: String, waitingOnly: Bool)?) -> Void = { _ in }
    /// The banner held came by push and no voice session took it over.
    private(set) var waitingOnly = false
    /// The user wants a waiting banner and a computer is paired. A computer
    /// that was off when that changed may still start one.
    var mayWait: () -> Bool = { true }
    private var observeTask: Task<Void, Never>?

    private var activity: (any BannerActivity)?
    private var tokenTask: Task<Void, Never>?
    private var content: Content?
    private var refreshTask: Task<Void, Never>?
    /// The last update sent; the next waits for it (tests await it).
    private(set) var updating: Task<Void, Never>?
    private var watchTask: Task<Void, Never>?
    /// The user swiped the banner away during this session: leave it
    /// gone until the next one.
    private var dismissedByUser = false

    /// From launch on: takes the banner that shows who waits, and ends what
    /// a killed app could not end.
    func observe() {
        guard observeTask == nil else { return }
        claim(Activity<VoiceSessionAttributes>.activities)
        observeTask = Task { [weak self] in
            for await started in Activity<VoiceSessionAttributes>.activityUpdates { self?.claim([started]) }
        }
    }

    /// Only the voice's own banner beats a pushed one. Of several that show
    /// who waits the newest stays: the daemon starts another only when it
    /// has lost the one before.
    func claim(_ found: [any BannerActivity]) {
        var up = found.filter { $0.id != activity?.id && ($0.activityState == .active || $0.activityState == .stale) }
        if waitingOnly, let activity { up.insert(activity, at: 0) }
        let voice = activity != nil && !waitingOnly
        let kept = voice || !mayWait() ? nil : Content.bannerToKeep(up.map { ($0.content.state, $0.content.staleDate) }).map { up[$0] }
        for other in up where other.id != kept?.id {
            Task { await other.end(nil, dismissalPolicy: .immediate) }
        }
        guard let kept, kept.id != activity?.id else { return }
        watchTask?.cancel(); tokenTask?.cancel()
        activity = kept
        content = nil
        waitingOnly = true
        onPushToken(nil) // the last banner's
        watch(kept)
        watchToken(kept)
    }

    /// What a banner that only shows who waits shows now; it ends when
    /// nobody does.
    func syncWaiting(_ next: LiveActivityContent) {
        guard waitingOnly, let activity else { return }
        if next.waiting == 0 { end() } else { show(next, on: activity) }
    }

    /// No computer may show who waits any more.
    func endWaiting() {
        if waitingOnly { end() }
    }

    func sync(_ state: LiveActivityContent?, voiceName: String) {
        guard let next = state else {
            if !waitingOnly { end() }
            return
        }
        if let activity {
            if waitingOnly {
                // The voice takes the banner over.
                waitingOnly = false
                sendToken(of: activity)
                startRefreshing()
            }
            show(next, on: activity)
        } else if !dismissedByUser {
            start(next, voiceName: voiceName)
        }
    }

    private func show(_ next: Content, on activity: any BannerActivity) {
        guard next != content else { return }
        content = next
        let update = Self.activityContent(next)
        // One update at a time, in order: two unordered tasks could
        // land "Reconnecting…" after "Listening", and the banner kept
        // it until the next change.
        enqueueSyncUpdate {
            await activity.update(update)
        }
    }

    func enqueueSyncUpdate(_ operation: @escaping @MainActor () async -> Void) {
        let previous = updating
        updating = Task { @MainActor in
            await previous?.value
            await operation()
        }
    }

    func enqueueRefreshUpdate(_ operation: @escaping @MainActor () async -> Void) {
        enqueueSyncUpdate(operation)
    }

    private func start(_ next: Content, voiceName: String) {
        guard ActivityAuthorizationInfo().areActivitiesEnabled else { return }
        #if DEBUG
        if DebugLaunch.noLiveActivity { return }
        #endif
        do {
            let started = try Activity.request(
                attributes: VoiceSessionAttributes(voiceName: voiceName),
                content: Self.activityContent(next),
                pushType: .token
            )
            activity = started
            content = next
            watch(started)
            watchToken(started)
            startRefreshing()
        } catch {
            // Not allowed right now (in the background, or too many
            // activities): try again on the next change.
            SheepdogLog.session.info("live activity not started: \(error.localizedDescription, privacy: .public)")
        }
    }

    private func end() {
        dismissedByUser = false
        waitingOnly = false
        refreshTask?.cancel(); refreshTask = nil
        watchTask?.cancel(); watchTask = nil
        tokenTask?.cancel(); tokenTask = nil
        guard let ending = activity else { return }
        onPushToken(nil)
        let last = content.map { ActivityContent(state: $0, staleDate: nil) }
        activity = nil
        content = nil
        let previous = updating
        updating = nil
        Task {
            await previous?.value
            await ending.end(last, dismissalPolicy: .immediate)
        }
    }

    /// The system ends an activity on its own (the user swiped it
    /// away, or the eight-hour limit): forget it.
    private func watch(_ watched: any BannerActivity) {
        watchTask = Task { [weak self] in
            await watched.untilGone()
            guard !Task.isCancelled, let self, self.activity?.id == watched.id else { return }
            self.activity = nil
            self.content = nil
            self.dismissedByUser = !self.waitingOnly
            self.waitingOnly = false
            self.refreshTask?.cancel(); self.refreshTask = nil
            self.tokenTask?.cancel(); self.tokenTask = nil
            self.onPushToken(nil)
        }
    }

    /// Drops the cached content, so the next sync updates the banner.
    func forgetShown() {
        if activity != nil { content = nil }
    }

    /// Hands every push token iOS issues for the activity to the daemon.
    /// One it issued before this, when it woke the app for a banner, is not
    /// repeated, so it is read.
    private func watchToken(_ watched: any BannerActivity) {
        sendToken(of: watched)
        tokenTask = Task { [weak self] in
            await watched.eachToken { token in
                guard let self, self.activity?.id == watched.id else { return }
                self.onPushToken((PushToken.hex(token), self.waitingOnly))
            }
        }
    }

    private func sendToken(of activity: any BannerActivity) {
        if let token = activity.pushToken { onPushToken((PushToken.hex(token), waitingOnly)) }
    }

    /// Moves the stale date along while the session lasts, so only a
    /// banner orphaned by a killed app goes stale.
    private func startRefreshing() {
        refreshTask?.cancel()
        refreshTask = Task { [weak self] in
            while !Task.isCancelled {
                try? await Task.sleep(nanoseconds: UInt64(LiveActivityContent.refreshInterval * 1_000_000_000))
                guard !Task.isCancelled, let self, let activity = self.activity else { return }
                // No cached content (forgetShown): the next sync writes it.
                guard self.content != nil else { continue }
                self.enqueueRefreshUpdate { [weak self] in
                    guard let self, let current = self.activity, current.id == activity.id, let latest = self.content else { return }
                    await current.update(Self.activityContent(latest))
                }
            }
        }
    }

    private static func activityContent(_ state: Content) -> ActivityContent<Content> {
        ActivityContent(state: state, staleDate: Date().addingTimeInterval(LiveActivityContent.staleAfter))
    }
}

/// The earbud / AirPods remote and the Now Playing entry for the session.
/// Registered only while a session runs and cleared when it ends. It never
/// touches the audio session: the voice session's own `.playAndRecord`
/// category is what makes Sheepdog the Now Playing app, and this only
/// answers the remote while that holds.
@MainActor
final class EarbudRemote {
    var onCommand: (RemoteCommand) -> Void = { _ in }

    private var targets: [(MPRemoteCommand, Any)] = []
    private var info: [String: Any] = [:]

    func sync(_ state: LiveActivityContent?, voiceName: String) {
        guard let state else {
            deactivate()
            return
        }
        if targets.isEmpty { activate() }
        // In a voice call the agent is heard, not Sheepdog.
        let line: String = state.call == nil
            ? LiveActivityContent.waitingText(state.waiting).map { "\(state.title) · \($0)" } ?? state.title
            : VoiceCallWords.onACall
        var next: [String: Any] = [
            MPMediaItemPropertyTitle: state.call?.name ?? voiceName,
            MPMediaItemPropertyArtist: line,
            MPNowPlayingInfoPropertyIsLiveStream: true,
            MPNowPlayingInfoPropertyMediaType: MPNowPlayingInfoMediaType.audio.rawValue,
            MPNowPlayingInfoPropertyPlaybackRate: RemoteCommand.playbackRate(muted: state.muted),
        ]
        next[MPMediaItemPropertyAlbumTitle] = "Voice session"
        guard !NSDictionary(dictionary: next).isEqual(to: info) else { return }
        info = next
        let center = MPNowPlayingInfoCenter.default()
        center.nowPlayingInfo = next
        center.playbackState = state.muted ? .paused : .playing
    }

    private func activate() {
        let center = MPRemoteCommandCenter.shared()
        func add(_ command: MPRemoteCommand, _ mapped: RemoteCommand) {
            command.isEnabled = true
            let target = command.addTarget { [weak self] _ in
                self?.onCommand(mapped)
                return .success
            }
            targets.append((command, target))
        }
        add(center.togglePlayPauseCommand, .togglePlayPause)
        add(center.playCommand, .play)
        add(center.pauseCommand, .pause)
        add(center.nextTrackCommand, .nextTrack)
    }

    private func deactivate() {
        for (command, target) in targets {
            command.removeTarget(target)
            command.isEnabled = false
        }
        targets.removeAll()
        guard !info.isEmpty else { return }
        info = [:]
        let center = MPNowPlayingInfoCenter.default()
        center.nowPlayingInfo = nil
        center.playbackState = .stopped
    }
}
