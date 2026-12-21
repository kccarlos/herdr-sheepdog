#if os(iOS)
import XCTest
@testable import Sheepdog

/// The offline demo's on-device voice (`DemoVoice`).
@MainActor
final class DemoVoiceTests: XCTestCase {
    /// The voice lookup is a synchronous call to the speech service. On a CI
    /// simulator it never answered, and made on the main thread (in `say`)
    /// it froze the app: every UI query of DemoUITests timed out (spindump of
    /// 2026-12-20). The lookup runs off the main thread, `say` returns while
    /// it still waits, and the lines said meanwhile are spoken once the voice
    /// is known, in order, except those Stop dropped.
    func testLinesWaitForTheVoiceOffTheMainThreadInOrderAndStopDropsThem() async {
        let gate = DispatchSemaphore(value: 0)
        let answered = Flag()
        var spoken: [String] = []
        let bothSpoken = expectation(description: "the waiting lines are spoken")
        let voice = DemoVoice(voice: {
            await DemoVoice.offMain {
                XCTAssertFalse(Thread.isMainThread, "the voice lookup blocks: never on the main thread")
                // Bounded, so a say that waited for the lookup fails below
                // instead of hanging the test.
                _ = gate.wait(timeout: .now() + 5)
                answered.set()
                return nil
            }
        }, speak: { utterance in
            spoken.append(utterance.speechString)
            if spoken.count == 2 { bothSpoken.fulfill() }
        })
        voice.say("Dropped by Stop.")
        voice.stopSpeaking()
        voice.say("One.")
        voice.say("Two.")
        XCTAssertFalse(answered.value, "say returned while the voice lookup was still waiting")
        XCTAssertEqual(spoken, [], "nothing is spoken before the voice is known")
        gate.signal()
        await fulfillment(of: [bothSpoken], timeout: 10)
        XCTAssertEqual(spoken, ["One.", "Two."], "the waiting lines, in order, without the one Stop dropped")
    }
}

private final class Flag: @unchecked Sendable {
    private let lock = NSLock()
    private var on = false
    func set() { lock.lock(); on = true; lock.unlock() }
    var value: Bool { lock.lock(); defer { lock.unlock() }; return on }
}
#endif
