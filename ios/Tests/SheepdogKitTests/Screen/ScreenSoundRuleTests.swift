import XCTest
@testable import SheepdogKit

/// Mac sound plays only when on, in High Performance, in the foreground and
/// with no voice holding the audio session (design-sound-clipboard R6, R7).
final class ScreenSoundRuleTests: XCTestCase {
    func testMacSoundPlaysOnlyWhenOnAvailableInTheForegroundAndVoiceIsNotHeld() {
        let state = ScreenSoundRule.state
        XCTAssertEqual(state(true, true, false, false), .on)
        XCTAssertEqual(state(false, true, false, false), .off)
        XCTAssertEqual(state(true, false, false, false), .unavailable, "no sound stream: Standard or the tunnel")
        XCTAssertEqual(state(true, true, true, false), .heldBackground)
        XCTAssertEqual(state(true, true, false, true), .heldVoice, "the voice wins")
        XCTAssertEqual(state(true, true, true, true), .heldVoice, "the log names the voice first")
    }
}
