#if os(iOS)
import XCTest
@testable import Sheepdog

/// The chime of a new question (`NeedsYouChime`).
@MainActor
final class NeedsYouChimeTests: XCTestCase {
    /// On a cloud Mac's simulator `prepareToPlay` waited for the audio service
    /// on the main thread, and the app froze whenever a question arrived
    /// (samples of 2026-12-21).
    func testAStuckPlayerDoesNotHoldTheMainThreadAndItsLateChimeIsDropped() {
        let player = StuckPlayer()
        let queue = DispatchQueue(label: "NeedsYouChimeTests")
        var time = ContinuousClock.now
        let chime = NeedsYouChime(queue: queue, now: { time }, makePlayer: {
            player.touched()
            return player
        })

        // Both return while the preparation is stuck: it is released below.
        chime.play()
        chime.play()
        time += .seconds(2)
        player.release()
        queue.sync {}
        XCTAssertFalse(player.usedOnMainThread, "creating, preparing, playing and stopping can block: never on the main thread")
        XCTAssertFalse(player.gaveUp, "play() waited for the stuck player")
        XCTAssertEqual(player.plays, 0, "chimes two seconds late are dropped")
        XCTAssertFalse(player.holdsHardware, "a dropped chime gives the audio hardware back")

        // Stuck again: the older question is late when it ends, the newer not.
        player.stick()
        chime.play()
        time += .seconds(2)
        chime.play()
        player.release()
        queue.sync {}
        XCTAssertEqual(player.plays, 1, "only the question that is not late chimes")
    }
}

@MainActor
final class NeedsYouVibrationTests: XCTestCase {
    func testTheEngineIsMadeStartedAndPlayedOffTheMainThread() {
        let engine = RecordingEngine()
        let queue = DispatchQueue(label: "NeedsYouVibrationTests")
        let vibration = NeedsYouVibration(queue: queue, makeEngine: {
            engine.record("make")
            return engine
        })

        vibration.play()
        // `async` and a wait: `sync` could run the block on this thread.
        let done = expectation(description: "the queue is empty")
        queue.async { done.fulfill() }
        wait(for: [done], timeout: 10)
        XCTAssertEqual(engine.calls, ["make", "start", "play"])
        XCTAssertEqual(engine.onMainThread, [], "the engine can take long: never on the main thread")
    }
}

private final class RecordingEngine: CueEngine {
    private(set) var calls: [String] = [], onMainThread: [String] = []
    func record(_ call: String) {
        calls.append(call)
        if Thread.isMainThread { onMainThread.append(call) }
    }

    func start() throws { record("start") }
    func playCue() throws { record("play") }
}

/// A player whose preparation blocks until the test releases it.
private final class StuckPlayer: ChimePlayer {
    /// A turnstile: whoever passes lets the next one pass.
    private let gate = DispatchSemaphore(value: 0)
    private(set) var usedOnMainThread = false
    private(set) var gaveUp = false
    private(set) var holdsHardware = false
    private(set) var plays = 0
    var currentTime: TimeInterval = 0

    func release() { gate.signal() }
    /// Only after a `release()` and with nothing on the queue.
    func stick() { gate.wait() }

    func touched() {
        if Thread.isMainThread { usedOnMainThread = true }
    }

    func prepareToPlay() -> Bool {
        touched()
        holdsHardware = true
        // Nobody can release it while the main thread waits, here or for
        // another thread: record that and go on, so the test fails instead
        // of hanging. The limit is reached only in that case.
        if !Thread.isMainThread {
            if gate.wait(timeout: .now() + 30) == .timedOut { gaveUp = true } else { gate.signal() }
        }
        return true
    }

    func play() -> Bool {
        touched()
        plays += 1
        return true
    }

    func stop() {
        touched()
        holdsHardware = false
    }
}
#endif
