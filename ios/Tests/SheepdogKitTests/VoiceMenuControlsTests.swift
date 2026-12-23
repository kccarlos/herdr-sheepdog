#if os(iOS)
import XCTest
@testable import Sheepdog

/// The capsule's voice menu holds the voice session's controls (UI reach
/// pass, item C): New conversation, Stop and End while the session runs;
/// New conversation and Start once it has ended. The ⋯ menu no longer has
/// them, so a control missing here cannot be reached at all.
final class VoiceMenuControlsTests: XCTestCase {
    private func value(running: Bool, reset: Bool = true, noVoice: Bool = false, canAddVoice: Bool = false) -> SessionMenus.VoiceValue {
        SessionMenus.VoiceValue(
            connectionWord: "Connected", connectionSymbol: "checkmark",
            computers: [], wantsConnection: running, isConfigured: true,
            resetSupported: reset, voiceName: "Sheepdog", noVoice: noVoice, canAddVoice: canAddVoice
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

    /// Catches Start voice session being offered where there is no voice, and
    /// setup being advised for `--voice=off`, which setup cannot change.
    func testWithNoVoiceTheMenuOffersToAddOneInsteadOfStart() {
        XCTAssertEqual(value(running: false, noVoice: true, canAddVoice: true).controls, [.newConversation, .addVoice])
        XCTAssertEqual(value(running: false, noVoice: true).controls, [.newConversation])
    }

    /// A daemon without the reset route: no New conversation anywhere.
    func testNoNewConversationWithoutTheResetRoute() {
        XCTAssertEqual(value(running: true, reset: false).controls, [.stop, .end])
    }

    /// The UIKit menu says what the SwiftUI one did: sections, ids, the
    /// spoken connection, and a computer that does not answer is disabled.
    @MainActor
    func testTheMenuKeepsSectionsIdsStatesAndSpokenLabels() throws {
        var value = value(running: true)
        value.computers = [
            .init(id: "a", name: "Studio", isCurrent: true, offline: true, summary: "2 working"),
            .init(id: "b", name: "Mini", isCurrent: false, offline: true, summary: "Last seen 5m ago"),
            .init(id: "c", name: "Air", isCurrent: false, offline: false, summary: "Idle"),
        ]
        let sections = BarMenuButton<SessionMenus.VoiceItem>.elements(SessionMenus.voiceEntries(value)) { _ in }
            .map { ($0 as? UIMenu)?.children.compactMap { $0 as? UIAction } ?? [] }
        XCTAssertEqual(sections.map { $0.map(\.accessibilityIdentifier) }, [
            ["chip.connection"],
            ["voice.talkTo.a", "voice.talkTo.b", "voice.talkTo.c", "voice.manageComputers"],
            ["voice.newConversation", "voice.stop", "controls.end"],
        ])
        XCTAssertEqual(sections[0].first?.accessibilityLabel, "Connection: Connected")
        XCTAssertEqual(sections[1].map { $0.attributes.contains(.disabled) }, [false, true, false, false])
        XCTAssertEqual(sections[1].first?.accessibilityLabel, "Studio, talking here, 2 working")
        XCTAssertEqual(sections[1].dropFirst().first?.accessibilityLabel, "Talk to Mini, Last seen 5m ago")
        XCTAssertEqual(sections[2].map { $0.attributes.contains(.destructive) }, [false, false, true])
    }
}
#endif
