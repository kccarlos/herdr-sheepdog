#if os(iOS)
import ActivityKit
@testable import Sheepdog
@testable import SheepdogKit
import XCTest

/// A Live Activity that only remembers what the app does with it.
private final class FakeActivity: BannerActivity, @unchecked Sendable {
    let id = UUID().uuidString
    var content: ActivityContent<LiveActivityContent>
    var activityState = ActivityState.active
    let pushToken: Data?
    private let (gone, goes) = AsyncStream<Void>.makeStream()

    init(_ content: LiveActivityContent, stale: TimeInterval, token: Data?) {
        self.content = ActivityContent(state: content, staleDate: Date() + stale)
        pushToken = token
    }

    @MainActor func update(_ content: ActivityContent<LiveActivityContent>) async { self.content = content }
    @MainActor func end(_ content: ActivityContent<LiveActivityContent>?, dismissalPolicy: ActivityUIDismissalPolicy) async {
        activityState = .ended
        goes.finish()
    }
    func untilGone() async { for await _ in gone {} }
    func eachToken(_ got: @MainActor (Data) -> Void) async {}
}

/// The app takes over a banner the daemon started. That iOS reports one to
/// the app (`observe`) needs a phone.
@MainActor
final class WaitingBannerTests: XCTestCase {
    private let banner = VoiceLiveActivity.shared
    private let suite = "sheepdog.tests.waiting-banner"

    private var launched: (((token: String, waitingOnly: Bool)?) -> Void)!

    private var launchedMayWait: (() -> Bool)!

    /// What the app under test connected at its launch comes back after.
    override func setUp() async throws {
        launched = banner.onPushToken
        launchedMayWait = banner.mayWait
        banner.mayWait = { true } // the app under test has no computer
    }

    override func tearDown() async throws {
        banner.onPushToken = launched
        banner.mayWait = launchedMayWait
        banner.endWaiting()
        UserDefaults(suiteName: suite)?.removePersistentDomain(forName: suite)
    }

    private func waiting(_ count: Int) -> LiveActivityContent {
        var content = LiveActivityContent(phase: .away, waiting: count)
        content.waitingOnly = true
        return content
    }

    private func coordinator(_ store: ComputerStore, _ defaults: UserDefaults) -> PushCoordinator {
        PushCoordinator(defaults: defaults, store: store, makeSettings: { SettingsStore(defaults: defaults, computers: store) },
                        makeKeyStore: { _ in PushContentKeyStore(service: "sheepdog.tests.banner", account: "key", accessGroup: nil) },
                        namesSuite: suite, makeClient: { DaemonClient(endpoint: $0) })
    }

    /// iOS reports a banner that a push started, out of date `stale` from now.
    private func start(stale: TimeInterval = 1800, token: Data? = nil) -> FakeActivity {
        let started = FakeActivity(waiting(1), stale: stale, token: token)
        banner.claim([started])
        return started
    }

    private func isUp(_ activity: FakeActivity) -> Bool { activity.activityState == .active }

    func testKeepsTheNewestWaitingBannerUntilNobodyWaits() async {
        let first = start()
        XCTAssertTrue(banner.waitingOnly)
        let second = start(stale: 3600)
        await pump("the newer one replaces it") { !isUp(first) }

        banner.sync(nil, voiceName: "")
        XCTAssertTrue(banner.waitingOnly, "no voice session is no reason to end it")
        banner.syncWaiting(waiting(2))
        await pump("the app updates the newer one") { second.content.state.waiting == 2 }
        XCTAssertTrue(isUp(second))

        banner.syncWaiting(waiting(0))
        await pump("it goes when nobody waits") { !isUp(second) }
        XCTAssertFalse(banner.waitingOnly)
    }

    func testVoiceTakesTheBannerOverAndKeepsIt() async {
        let pushed = start()
        XCTAssertTrue(banner.waitingOnly)

        banner.sync(LiveActivityContent(phase: .listening), voiceName: "Sheepdog")
        XCTAssertFalse(banner.waitingOnly)
        await pump("the same banner shows the voice") { pushed.content.state.phase == .listening }

        let late = start(stale: 3600)
        await pump("a pushed one that comes later goes") { !isUp(late) }
        XCTAssertTrue(isUp(pushed))

        banner.sync(nil, voiceName: "")
        await pump("it goes with the voice session") { !isUp(pushed) }
    }

    /// iOS does not repeat a token it gave before the app looked.
    func testSendsTheTokenIssuedBeforeAndAgainWhenVoiceTakesOver() async {
        var told: [String] = []
        banner.onPushToken = { told.append($0.map { "\($0.token) \($0.waitingOnly)" } ?? "none") }
        let pushed = start(token: Data([0xAB]))
        XCTAssertTrue(banner.waitingOnly)
        XCTAssertEqual(told, ["none", "ab true"])
        banner.sync(LiveActivityContent(phase: .listening), voiceName: "Sheepdog")
        XCTAssertEqual(told.last, "ab false", "else the computer ends the voice's banner when nobody waits")
        banner.sync(nil, voiceName: "")
        await pump("it goes with the voice session") { !isUp(pushed) }
    }

    /// The app's launch connects both tokens to what the computer is told.
    func testTheTokensReachTheCoordinator() {
        VoiceLiveActivity.shared.onPushToken(("ab", true))
        XCTAssertEqual(PushCoordinator.shared.banner.banner?.token, "ab")
        VoiceLiveActivity.shared.onPushToken(nil)
        XCTAssertNil(PushCoordinator.shared.banner.banner)

        let defaults = UserDefaults(suiteName: suite)!
        let push = coordinator(ComputerStore(defaults: defaults, secrets: InMemorySecretStore()), defaults)
        push.watchStartToken(issued: Data([0xCD]))
        XCTAssertEqual(push.banner.startToken, "cd")
    }

    func testGoesWithTheSettingAndWithTheLastComputer() async {
        let defaults = UserDefaults(suiteName: suite)!
        let push = coordinator(ComputerStore(defaults: defaults, secrets: InMemorySecretStore()), defaults)
        for (what, happens) in [("the setting", { push.showsWaitingBanner = false }), ("the last computer", { push.endpointChanged(from: nil) })] {
            let up = start()
            XCTAssertTrue(banner.waitingOnly)
            happens()
            await pump("it goes with \(what)") { !isUp(up) }
        }
    }

    /// A computer that was off then does not know yet and starts another.
    func testEndsABannerThatComesAfterwards() async {
        // The app under test has no computer on a fresh simulator, but has one
        // after the pairing UI tests.
        XCTAssertEqual(launchedMayWait(), PushCoordinator.shared.mayShowWaiting, "connected at launch")
        let defaults = UserDefaults(suiteName: suite)!
        let store = ComputerStore(defaults: defaults, secrets: InMemorySecretStore())
        let push = coordinator(store, defaults)
        XCTAssertFalse(push.mayShowWaiting, "no computer")
        store.save(PairedComputer(daemonID: "work-id", name: "Work Mac", addresses: ["192.0.2.10:7777"], pin: "p", deviceID: "d", pairedAt: Date()), address: "192.0.2.10:7777")
        XCTAssertTrue(push.mayShowWaiting)
        push.showsWaitingBanner = false
        banner.mayWait = { push.mayShowWaiting }
        let late = start()
        await pump("it goes at once") { !isUp(late) }
        XCTAssertFalse(banner.waitingOnly)
    }

    /// Only a state just read ends the banner, not what the app knew before.
    func testOldKnowledgeDoesNotEndIt() async throws {
        let defaults = UserDefaults(suiteName: suite)!
        let store = ComputerStore(defaults: defaults, secrets: InMemorySecretStore())
        let cache = FileManager.default.temporaryDirectory.appendingPathComponent(suite, isDirectory: true)
        let model = SessionViewModel(settings: SettingsStore(defaults: defaults, computers: store), cache: ConversationCache(directory: cache))
        defer {
            model.fleet.set([])
            try? FileManager.default.removeItem(at: cache)
        }
        store.save(PairedComputer(daemonID: "work-id", name: "Work Mac", addresses: ["192.0.2.10:7777"], pin: "p", deviceID: "d", pairedAt: Date()), address: "192.0.2.10:7777")
        store.currentID = "work-id"
        model.computersChanged()
        model.attachCurrent()

        let up = start()
        XCTAssertTrue(banner.waitingOnly)
        model.voiceEngineDidPublish(model.voice)
        XCTAssertTrue(banner.waitingOnly)
        let current = try XCTUnwrap(model.fleet.current)
        current.accept(DaemonState(agents: [], pendingAction: nil, questions: [], voice: .init(mode: "gemini", status: "ready")))
        await pump("the state says nobody waits") { !isUp(up) }
    }
}
#endif
