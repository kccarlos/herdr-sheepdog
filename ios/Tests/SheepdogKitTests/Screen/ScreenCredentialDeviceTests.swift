import Security
import XCTest
@testable import SheepdogKit

/// The real Keychain, opt-in: `TEST_RUNNER_SHEEPDOG_KEYCHAIN_DEVICE=1` on a
/// device or simulator. Needs no human: it never reads the password back,
/// because that shows Face ID. Without a passcode it checks that nothing is
/// saved; with one it saves, sees the item without a prompt and forgets it.
/// The Face ID read itself is a manual check (dev/archive/ios-status-2026-11-23.md).
final class ScreenCredentialDeviceTests: XCTestCase {
    private let service = "com.github.kccarlos.herdr-sheepdog-ios.tests.screen.\(UUID().uuidString)"
    private let mac = "computer-1"

    override func setUpWithError() throws {
        #if os(iOS)
        guard ProcessInfo.processInfo.environment["SHEEPDOG_KEYCHAIN_DEVICE"] == "1" else {
            throw XCTSkip("opt-in: TEST_RUNNER_SHEEPDOG_KEYCHAIN_DEVICE=1")
        }
        #else
        throw XCTSkip("the iOS Keychain only")
        #endif
    }

    func testSaveFindForgetOnTheRealKeychain() async {
        let store = KeychainScreenCredentialStore(service: service)
        defer { store.forget(computerID: mac) }
        let pair = ScreenCredential(account: "test-account", password: "not-a-password-\(UUID().uuidString)")
        XCTAssertFalse(store.hasCredential(for: mac))
        let save = store.save(pair, for: mac)
        print("screen-credential-device: passcode set \(store.canRemember), save \(save)")
        if store.canRemember {
            XCTAssertEqual(save, .saved)
            XCTAssertTrue(store.hasCredential(for: mac), "seen without Face ID")
        } else {
            XCTAssertEqual(save, .noPasscode)
            XCTAssertFalse(store.hasCredential(for: mac))
            let read = await store.credential(for: mac, reason: "Sign in to the test Mac")
            XCTAssertEqual(read, .none)
        }
        XCTAssertTrue(store.forget(computerID: mac))
        XCTAssertFalse(store.hasCredential(for: mac))
    }

    /// What the Keychain itself says to a Face ID item on a device with no
    /// passcode (the store checks first, so this is only recorded).
    func testRawAddStatusIsRecorded() {
        let calls = SystemKeychainCalls()
        let attributes: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: "probe",
            kSecValueData as String: Data("not-a-password".utf8),
        ]
        let status = calls.add(attributes, protection: kSecAttrAccessibleWhenUnlockedThisDeviceOnly, flags: .userPresence)
        print("screen-credential-device: passcode set \(calls.isPasscodeSet()), raw add status \(status)")
        _ = calls.delete([kSecClass as String: kSecClassGenericPassword, kSecAttrService as String: service])
        if calls.isPasscodeSet() { XCTAssertEqual(status, errSecSuccess) }
    }
}
