import XCTest
@testable import Sheepdog

/// The offline demo's on-device voice (`DemoVoice`).
@MainActor
final class DemoVoiceTests: XCTestCase {
    /// The voice lookup is a synchronous call to the speech service. On a CI
    /// simulator it never answered, and made on the main thread (in `say`)
    /// it froze the app: every UI query of DemoUITests timed out (spindump of
    /// 2026-12-20). It must run off the main thread.
    func testTheVoiceLookupNeverRunsOnTheMainThread() async {
        let gate = DispatchSemaphore(value: 0)
        let looked = expectation(description: "the voice was looked up")
        let voice = DemoVoice(lookUpVoice: {
            defer { looked.fulfill() }
            // On the main thread, waiting would freeze the test as it froze the app.
            guard !Thread.isMainThread else {
                XCTFail("the voice lookup blocks: never on the main thread")
                return nil
            }
            gate.wait()
            return nil
        })
        // Returns at once, the lookup still waiting; Stop drops the line, so
        // the test host says nothing once the lookup answers.
        voice.say("Three agents are working.")
        voice.stopSpeaking()
        gate.signal()
        await fulfillment(of: [looked], timeout: 10)
    }
}
