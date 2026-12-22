#if os(iOS)
import AVFoundation
import XCTest
@testable import Sheepdog

/// A route change rebuilds the capture chain in the middle of a session. The
/// rebuild resets the gate, and the session must hear when that moved it, or
/// audio flows while the app and the daemon think the microphone is silent.
@MainActor
final class MicRebuildGateTests: XCTestCase {
    func testARebuildReportsAGateItMoved() throws {
        let format = try XCTUnwrap(AVAudioFormat(standardFormatWithSampleRate: 48_000, channels: 1))
        let audio = AudioEngine()
        var reported: [Bool] = []
        audio.onGate = { closed, _ in reported.append(closed) }

        try audio.resetCaptureForRebuild(format: format)
        XCTAssertEqual(reported, [], "an open gate that stays open is no news")

        audio.setManualGate(false)
        try audio.resetCaptureForRebuild(format: format)
        XCTAssertEqual(reported, [true])

        // Closed, and the detector decides again: the reset opens the gate.
        audio.setManualGate(nil)
        XCTAssertTrue(audio.gateIsClosed)
        try audio.resetCaptureForRebuild(format: format)
        XCTAssertFalse(audio.gateIsClosed)
        XCTAssertEqual(reported, [true, false], "the reopened gate must be reported")
    }
}
#endif
