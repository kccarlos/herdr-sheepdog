#if os(iOS)
import XCTest
@testable import Sheepdog

/// The capsule's voice menu holds the voice session's controls (UI reach
/// pass, item C): New conversation, Stop and End while the session runs;
/// New conversation and Start once it has ended. The ⋯ menu no longer has
/// them, so a control missing here cannot be reached at all.
final class VoiceMenuControlsTests: XCTestCase {
    private func value(running: Bool, reset: Bool = true) -> SessionMenus.VoiceValue {
        SessionMenus.VoiceValue(
            connectionWord: "Connected", endpoint: "Local network", connectionSymbol: "checkmark",
            computers: [], wantsConnection: running, isConfigured: true,
            resetSupported: reset, voiceName: "Sheepdog"
        )
    }

    /// Catches Stop or New conversation dropping out of the capsule while
    /// the session runs (they lived only in ⋯ before).
    func testARunningSessionOffersNewConversationStopAndEnd() {
        XCTAssertEqual(value(running: true).controls, [.newConversation, .stop, .end])
    }

    /// Catches Stop staying after End (it would do nothing) or New
    /// conversation going with the voice (it needs only the daemon).
    func testAnEndedSessionOffersNewConversationAndStart() {
        XCTAssertEqual(value(running: false).controls, [.newConversation, .start])
    }

    /// A daemon without the reset route: no New conversation anywhere.
    func testNoNewConversationWithoutTheResetRoute() {
        XCTAssertEqual(value(running: true, reset: false).controls, [.stop, .end])
    }
}
#endif
