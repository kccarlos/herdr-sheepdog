#if os(iOS)
import XCTest
@testable import Sheepdog

/// A route change rebuilds the capture chain in the middle of a session. The
/// rebuild resets the gate, and the session must hear when that moved it, or
/// audio flows while the app and the daemon think the microphone is silent.
@MainActor
final class MicRebuildGateTests: XCTestCase {
    func testARebuildReportsAGateItMoved() {
        let audio = AudioEngine()
        var reported: [Bool] = []
        audio.onGate = { closed, _ in reported.append(closed) }

        audio.resetGateMidSession()
        XCTAssertEqual(reported, [], "an open gate that stays open is no news")

        audio.setManualGate(false)
        audio.resetGateMidSession()
        XCTAssertEqual(reported, [true])

        // Closed, and the detector decides again: the reset opens the gate.
        audio.setManualGate(nil)
        XCTAssertTrue(audio.gateIsClosed)
        audio.resetGateMidSession()
        XCTAssertFalse(audio.gateIsClosed)
        XCTAssertEqual(reported, [true, false], "the reopened gate must be reported")
    }
}
#endif
