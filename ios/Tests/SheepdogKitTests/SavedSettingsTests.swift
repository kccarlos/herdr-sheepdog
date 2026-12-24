#if os(iOS)
@testable import Sheepdog
@testable import SheepdogKit
import XCTest

/// What the 0.2.26 and 0.2.27 apps saved, as they wrote it: a renamed key or a
/// changed format would lose a user's choice at the update. The other tests
/// write and read with the same code, so they cannot see that.
@MainActor
final class SavedSettingsTests: XCTestCase {
    func testChoicesSavedBy0226AreRead() throws {
        let suite = "sheepdog.tests.saved-settings"
        let defaults = try XCTUnwrap(UserDefaults(suiteName: suite))
        defaults.removePersistentDomain(forName: suite)
        defer { defaults.removePersistentDomain(forName: suite) }
        let saved: [String: Any] = [
            "computers.order": ["d1", "d2"],
            "computers.current": "d2",
            "computers.address.d2": "10.0.0.2:7777",
            "daemon.configured": true,
            "daemon.keepListeningLocked": false,
            "voice.talkMode": "holdToTalk",
            "push.waitingBanner": false,
            "privacy.aiConsentVersion": 1,
            "privacy.aiConsentWithdrawn": false,
            "agentWindow.snippets": ["run the tests", "git status"],
        ]
        for (key, value) in saved { defaults.set(value, forKey: key) }
        let secrets = InMemorySecretStore()
        for (id, name) in [("d1", "Work Mac"), ("d2", "Home Mac")] {
            secrets.setSecret(#"{"daemonID":"\#(id)","name":"\#(name)","addresses":["10.0.0.2:7777"],"pin":"pin-\#(id)","deviceID":"dev-\#(id)","pairedAt":800000000,"localName":"My \#(name)"}"#, for: "daemon.computer.\(id)")
        }

        let store = SettingsStore(defaults: defaults, computers: ComputerStore(defaults: defaults, secrets: secrets))
        XCTAssertEqual(store.computers.computers.map(\.displayName), ["My Work Mac", "My Home Mac"])
        XCTAssertEqual(store.computers.currentID, "d2")
        XCTAssertEqual(store.address, "10.0.0.2:7777")
        XCTAssertEqual(store.computers.credentials(for: "d2").pins, ["pin-d2"])
        XCTAssertTrue(store.hasBeenConfigured)
        XCTAssertFalse(store.keepListeningWhenLocked)
        XCTAssertEqual(store.talkMode, .holdToTalk)
        XCTAssertFalse(store.waitingBanner)
        XCTAssertEqual(AIConsent(defaults: defaults).decision, .allowed)
        XCTAssertEqual(SnippetStore.load(defaults).items, ["run the tests", "git status"])
        XCTAssertEqual(AgentWindowController.fontSizeKey, "agentWindow.fontSize")
        XCTAssertEqual(FactoryTaskGraphView.filterKey, "factoryGraphFilter")
        XCTAssertEqual(TechnicalEvents.key, "showTechnicalEvents")
        XCTAssertEqual(DeviceKey.tag(for: "d1"), "sheepdog.device.d1", "the paired key would not be found")
    }
}
#endif
