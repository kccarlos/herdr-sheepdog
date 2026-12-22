#if os(iOS)
import ActivityKit
@testable import Sheepdog
import SheepdogKit
import XCTest

/// The app takes over a banner the daemon started, on real Live Activities
/// of the simulator. The app under test observes from its launch on.
@MainActor
final class WaitingBannerTests: XCTestCase {
    private let banner = VoiceLiveActivity.shared

    /// A banner as a push would start it, out of date `stale` from now.
    private func start(stale: TimeInterval = 1800) throws -> Activity<VoiceSessionAttributes> {
        try Activity.request(attributes: VoiceSessionAttributes(voiceName: "Sheepdog"),
                             content: ActivityContent(state: LiveActivityContent(phase: .away, waiting: 1), staleDate: Date() + stale), pushType: nil)
    }

    private func isUp(_ activity: Activity<VoiceSessionAttributes>) -> Bool { activity.activityState == .active }

    func testKeepsTheNewestWaitingBannerUntilNobodyWaits() async throws {
        let first = try start()
        await pump("the app takes the banner") { banner.waitingOnly }
        let second = try start(stale: 3600)
        await pump("the newer one replaces it") { !isUp(first) }

        banner.sync(nil, voiceName: "")
        XCTAssertTrue(banner.waitingOnly, "no voice session is no reason to end it")
        banner.syncWaiting(LiveActivityContent(phase: .away, waiting: 2))
        await pump("the app updates the newer one") { second.content.state.waiting == 2 }
        XCTAssertTrue(isUp(second))

        banner.syncWaiting(LiveActivityContent(phase: .away))
        await pump("it goes when nobody waits") { !isUp(second) }
        XCTAssertFalse(banner.waitingOnly)
    }

    func testVoiceTakesTheBannerOverAndKeepsIt() async throws {
        let pushed = try start()
        await pump("the app takes the banner") { banner.waitingOnly }

        banner.sync(LiveActivityContent(phase: .listening), voiceName: "Sheepdog")
        XCTAssertFalse(banner.waitingOnly)
        await pump("the same banner shows the voice") { pushed.content.state.phase == .listening }

        let late = try start(stale: 3600)
        await pump("a pushed one that comes later goes") { !isUp(late) }
        XCTAssertTrue(isUp(pushed))

        banner.sync(nil, voiceName: "")
        await pump("it goes with the voice session") { !isUp(pushed) }
    }
}
#endif
