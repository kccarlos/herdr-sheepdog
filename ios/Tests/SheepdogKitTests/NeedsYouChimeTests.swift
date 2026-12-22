#if os(iOS)
import XCTest
@testable import Sheepdog

/// The chime of a new question (`NeedsYouChime`).
@MainActor
final class NeedsYouChimeTests: XCTestCase {
    /// On a cloud Mac's simulator `prepareToPlay` waited for the audio service
    /// for tens of seconds, on the main thread, and the app froze whenever a
    /// question arrived (samples of 2026-12-21).
    func testAStuckPlayerDoesNotHoldTheMainThreadAndItsLateChimeIsDropped() {
        let player = StuckPlayer()
        let queue = DispatchQueue(label: "NeedsYouChimeTests")
        var time = ContinuousClock.now
        let chime = NeedsYouChime(queue: queue, now: { time }, makePlayer: { player })

        // Both return while the preparation is stuck: it is released below.
        chime.play()
        chime.play()
        time += .seconds(2)
        player.release()
        queue.sync {}
        XCTAssertFalse(player.heldMainThread, "the player blocks: never on the main thread")
        XCTAssertEqual(player.plays, 0, "a chime two seconds late is dropped")
        XCTAssertEqual(player.preparations, 1, "the second question did not queue up behind the stuck call")

        // Stuck again, but the newest question is recent when it ends.
        chime.play()
        time += .seconds(2)
        chime.play()
        player.release()
        queue.sync {}
        XCTAssertEqual(player.plays, 1, "one chime, for the newest question")
    }
}

/// A player whose preparation blocks until the test releases it.
private final class StuckPlayer: ChimePlayer {
    private let gate = DispatchSemaphore(value: 0)
    private(set) var heldMainThread = false
    private(set) var preparations = 0
    private(set) var plays = 0
    var currentTime: TimeInterval = 0

    func release() { gate.signal() }

    func prepareToPlay() -> Bool {
        preparations += 1
        // On the main thread nobody could release it: record the freeze
        // instead of hanging the test run.
        if Thread.isMainThread { heldMainThread = true } else { gate.wait() }
        return true
    }

    func play() -> Bool {
        plays += 1
        return true
    }
}
#endif
