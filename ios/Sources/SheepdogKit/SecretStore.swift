import Foundation
import Security

/// Somewhere to keep the daemon token. The protocol exists so the settings
/// logic can be tested without touching the real keychain.
public protocol SecretStore: AnyObject {
    func secret(for account: String) -> String?
    func setSecret(_ value: String?, for account: String)
}

/// The Security calls KeychainSecretStore makes, so its test needs no real
/// keychain (a Mac reached over SSH has its login keychain locked).
public protocol SecItemCalls: AnyObject {
    func copy(_ query: [String: Any]) -> (OSStatus, Data?)
    func update(_ query: [String: Any], _ attributes: [String: Any]) -> OSStatus
    func add(_ attributes: [String: Any]) -> OSStatus
    func delete(_ query: [String: Any]) -> OSStatus
}

public final class SystemSecItemCalls: SecItemCalls {
    public init() {}

    public func copy(_ query: [String: Any]) -> (OSStatus, Data?) {
        var item: CFTypeRef?
        let status = SecItemCopyMatching(query as CFDictionary, &item)
        return (status, item as? Data)
    }

    public func update(_ query: [String: Any], _ attributes: [String: Any]) -> OSStatus {
        SecItemUpdate(query as CFDictionary, attributes as CFDictionary)
    }

    public func add(_ attributes: [String: Any]) -> OSStatus { SecItemAdd(attributes as CFDictionary, nil) }

    public func delete(_ query: [String: Any]) -> OSStatus { SecItemDelete(query as CFDictionary) }
}

/// The real thing: a `kSecClassGenericPassword` item per account, never
/// synced to iCloud, readable while the device is unlocked, or after the
/// first unlock (the paired computer's record, so a notification's Approve
/// works on a locked phone).
public final class KeychainSecretStore: SecretStore {
    private let service: String
    private let accessible: CFString
    private let calls: SecItemCalls

    public init(service: String = "com.github.kccarlos.herdr-sheepdog-ios.daemon", accessibleAfterFirstUnlock: Bool = false,
                calls: SecItemCalls = SystemSecItemCalls()) {
        self.service = service
        self.calls = calls
        accessible = accessibleAfterFirstUnlock ? kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly : kSecAttrAccessibleWhenUnlockedThisDeviceOnly
    }

    public func secret(for account: String) -> String? {
        var query = baseQuery(account)
        query[kSecReturnData as String] = true
        query[kSecMatchLimit as String] = kSecMatchLimitOne
        let (status, item) = calls.copy(query)
        guard status == errSecSuccess, let data = item else { return nil }
        return String(data: data, encoding: .utf8)
    }

    public func setSecret(_ value: String?, for account: String) {
        let query = baseQuery(account)
        guard let value, !value.isEmpty else {
            _ = calls.delete(query)
            return
        }
        let data = Data(value.utf8)
        let update = [kSecValueData as String: data]
        let status = calls.update(query, update)
        if status == errSecItemNotFound {
            var insert = query
            insert[kSecValueData as String] = data
            insert[kSecAttrAccessible as String] = accessible
            _ = calls.add(insert)
        }
    }

    private func baseQuery(_ account: String) -> [String: Any] {
        [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: account,
        ]
    }
}

/// Secrets that live only as long as the process: the offline demo's
/// settings, which must never touch the real keychain.
public final class MemorySecretStore: SecretStore {
    private var values: [String: String] = [:]

    public init() {}

    public func secret(for account: String) -> String? { values[account] }

    public func setSecret(_ value: String?, for account: String) {
        values[account] = (value?.isEmpty ?? true) ? nil : value
    }
}
