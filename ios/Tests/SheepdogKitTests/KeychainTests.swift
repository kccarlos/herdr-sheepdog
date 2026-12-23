import Security
import XCTest
@testable import SheepdogKit

/// The token has to survive a round trip through the store.
final class KeychainTests: XCTestCase {
    private let service = "com.github.kccarlos.herdr-sheepdog-ios.tests.\(UUID().uuidString)"

    /// Against a fake, so it runs on a Mac reached over SSH too, where the login keychain is locked.
    func testRoundTripAndDelete() {
        let items = FakeSecItems()
        assertRoundTrip(KeychainSecretStore(service: service, calls: items))
        KeychainSecretStore(service: service, accessibleAfterFirstUnlock: true, calls: items).setSecret("t", for: "a")
        XCTAssertEqual(items.lastAdd?[kSecAttrAccessible as String] as? String,
                       kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly as String)
    }

    /// The real keychain: a missing entitlement shows up here rather than as "Connect does nothing".
    func testRoundTripThroughTheRealKeychain() throws {
        #if os(macOS)
        let probe: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: "probe",
        ]
        let status = SystemSecItemCalls().add(probe.merging([kSecValueData as String: Data("x".utf8)]) { $1 })
        _ = SystemSecItemCalls().delete(probe)
        // A locked keychain answers errSecInteractionNotAllowed, or errSecWrPerm over SSH.
        try XCTSkipIf(status == errSecInteractionNotAllowed || status == errSecWrPerm,
                      "no login keychain to write to here, as over SSH (status \(status))")
        #endif
        assertRoundTrip(KeychainSecretStore(service: service))
    }

    private func assertRoundTrip(_ store: KeychainSecretStore) {
        XCTAssertNil(store.secret(for: "daemon.token"))
        store.setSecret("devtoken", for: "daemon.token")
        XCTAssertEqual(store.secret(for: "daemon.token"), "devtoken")
        store.setSecret("another", for: "daemon.token")
        XCTAssertEqual(store.secret(for: "daemon.token"), "another")
        store.setSecret(nil, for: "daemon.token")
        XCTAssertNil(store.secret(for: "daemon.token"))
    }
}

/// Generic passwords in memory, one per service and account, answering as the Security calls do.
private final class FakeSecItems: SecItemCalls {
    private var items: [String: Data] = [:]
    private(set) var lastAdd: [String: Any]?

    private func key(_ query: [String: Any]) -> String {
        "\(query[kSecAttrService as String] ?? "")/\(query[kSecAttrAccount as String] ?? "")"
    }

    func copy(_ query: [String: Any]) -> (OSStatus, Data?) {
        guard let data = items[key(query)] else { return (errSecItemNotFound, nil) }
        return (errSecSuccess, query[kSecReturnData as String] as? Bool == true ? data : nil)
    }

    func update(_ query: [String: Any], _ attributes: [String: Any]) -> OSStatus {
        guard items[key(query)] != nil else { return errSecItemNotFound }
        items[key(query)] = attributes[kSecValueData as String] as? Data
        return errSecSuccess
    }

    func add(_ attributes: [String: Any]) -> OSStatus {
        guard items[key(attributes)] == nil else { return errSecDuplicateItem }
        lastAdd = attributes
        items[key(attributes)] = attributes[kSecValueData as String] as? Data
        return errSecSuccess
    }

    func delete(_ query: [String: Any]) -> OSStatus {
        items.removeValue(forKey: key(query)) == nil ? errSecItemNotFound : errSecSuccess
    }
}
