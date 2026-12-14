import Foundation
import LocalAuthentication
import Security

/// The Mac account Screen Sharing signs in with. Its description never
/// shows the name or the password, so neither reaches a log by accident.
public struct ScreenCredential: Equatable, Sendable, Codable, CustomStringConvertible, CustomDebugStringConvertible, CustomReflectable {
    public let account: String
    public let password: String

    public init(account: String, password: String) {
        self.account = account
        self.password = password
    }

    public var description: String { "ScreenCredential(redacted)" }
    public var debugDescription: String { description }
    public var customMirror: Mirror { Mirror(self, children: [:]) }
}

/// What a read found. "Nothing saved", "Face ID cancelled" and "no passcode"
/// each lead somewhere different (sign-in page, a note, Remember dimmed).
public enum ScreenCredentialRead: Equatable, Sendable {
    case found(ScreenCredential)
    case none
    case cancelled
    case noPasscode
    case failed(OSStatus)
}

public enum ScreenCredentialSave: Equatable, Sendable {
    case saved
    case noPasscode
    case failed(OSStatus)
}

extension ScreenCredentialSave {
    /// Said on the session when Remember was on and the save failed.
    public func notice(device: String) -> String? {
        switch self {
        case .saved: nil
        case .noPasscode: "This \(device) has no passcode, so the password wasn't saved. Sheepdog will ask for it next time."
        case .failed(let status): "This \(device) couldn't save the password (error \(status)). Sheepdog will ask for it next time."
        }
    }
}

/// The Mac account per computer id, behind Face ID or the passcode.
public protocol ScreenCredentialStore: AnyObject {
    /// A passcode is set, so a saved password can be guarded ("Remember").
    var canRemember: Bool { get }
    /// Whether a password is saved, without showing Face ID.
    func hasCredential(for computerID: String) -> Bool
    /// Shows Face ID with `reason`; a blank reason reads nothing.
    func credential(for computerID: String, reason: String) async -> ScreenCredentialRead
    func save(_ credential: ScreenCredential, for computerID: String) -> ScreenCredentialSave
    /// Deletes the saved account; true when nothing is left.
    @discardableResult func forget(computerID: String) -> Bool
}

/// The Security calls the store makes, so tests can use a fake keychain.
public protocol KeychainCalls: AnyObject {
    func add(_ attributes: [String: Any], protection: CFString, flags: SecAccessControlCreateFlags) -> OSStatus
    func copy(_ query: [String: Any]) -> (OSStatus, Data?)
    func delete(_ query: [String: Any]) -> OSStatus
    func isPasscodeSet() -> Bool
}

public final class SystemKeychainCalls: KeychainCalls {
    public init() {}

    public func add(_ attributes: [String: Any], protection: CFString, flags: SecAccessControlCreateFlags) -> OSStatus {
        var error: Unmanaged<CFError>?
        guard let access = SecAccessControlCreateWithFlags(nil, protection, flags, &error) else {
            error?.release()
            return errSecParam
        }
        var insert = attributes
        insert[kSecAttrAccessControl as String] = access
        return SecItemAdd(insert as CFDictionary, nil)
    }

    public func copy(_ query: [String: Any]) -> (OSStatus, Data?) {
        var item: CFTypeRef?
        let status = SecItemCopyMatching(query as CFDictionary, &item)
        return (status, item as? Data)
    }

    public func delete(_ query: [String: Any]) -> OSStatus {
        SecItemDelete(query as CFDictionary)
    }

    public func isPasscodeSet() -> Bool {
        var error: NSError?
        if LAContext().canEvaluatePolicy(.deviceOwnerAuthentication, error: &error) { return true }
        return error?.code != LAError.passcodeNotSet.rawValue
    }
}

/// The real store: one generic password per computer id holding the account
/// and password together, readable only while unlocked, only on this device
/// (never synced), and only after user presence (Face ID, else the passcode).
public final class KeychainScreenCredentialStore: ScreenCredentialStore {
    private let keychain: KeychainCalls
    private let service: String

    public init(keychain: KeychainCalls = SystemKeychainCalls(), service: String = "com.github.kccarlos.herdr-sheepdog-ios.screen") {
        self.keychain = keychain
        self.service = service
    }

    public var canRemember: Bool { keychain.isPasscodeSet() }

    public func hasCredential(for computerID: String) -> Bool {
        let context = LAContext()
        context.interactionNotAllowed = true
        return slots(computerID).contains { slot in
            var query = baseQuery(slot)
            query[kSecUseAuthenticationContext as String] = context
            let status = keychain.copy(query).0
            return status == errSecSuccess || status == errSecInteractionNotAllowed
        }
    }

    public func credential(for computerID: String, reason: String) async -> ScreenCredentialRead {
        guard !reason.trimmingCharacters(in: .whitespaces).isEmpty else { return .failed(errSecParam) }
        // The call blocks while Face ID shows, so keep it off the caller's thread.
        return await withCheckedContinuation { done in
            DispatchQueue.global(qos: .userInitiated).async {
                done.resume(returning: self.read(computerID, reason: reason))
            }
        }
    }

    private func read(_ computerID: String, reason: String) -> ScreenCredentialRead {
        let context = LAContext()
        context.localizedReason = reason
        for slot in slots(computerID) {
            var query = baseQuery(slot)
            query[kSecUseAuthenticationContext as String] = context
            query[kSecReturnData as String] = true
            query[kSecMatchLimit as String] = kSecMatchLimitOne
            let (status, data) = keychain.copy(query)
            switch status {
            case errSecSuccess:
                guard let data, let pair = try? JSONDecoder().decode(ScreenCredential.self, from: data) else {
                    return .failed(errSecDecode)
                }
                return .found(pair)
            case errSecItemNotFound: continue
            case errSecUserCanceled: return .cancelled
            case errSecAuthFailed where !keychain.isPasscodeSet(): return .noPasscode
            default: return .failed(status)
            }
        }
        return .none
    }

    /// Adds the new item in a pending slot first, so a failed save keeps the
    /// old password; then replaces the main slot (updating a Face ID item
    /// would show Face ID). Reads fall back to the pending slot.
    public func save(_ credential: ScreenCredential, for computerID: String) -> ScreenCredentialSave {
        guard !credential.password.isEmpty, !credential.account.trimmingCharacters(in: .whitespaces).isEmpty,
              let data = try? JSONEncoder().encode(credential) else { return .failed(errSecParam) }
        guard keychain.isPasscodeSet() else { return .noPasscode }
        let (main, pending) = (computerID, slots(computerID)[1])
        _ = keychain.delete(baseQuery(pending))
        let staged = add(data, slot: pending)
        guard staged == errSecSuccess else { return .failed(staged) }
        _ = keychain.delete(baseQuery(main))
        if add(data, slot: main) == errSecSuccess { _ = keychain.delete(baseQuery(pending)) }
        return .saved
    }

    @discardableResult
    public func forget(computerID: String) -> Bool {
        slots(computerID).map { keychain.delete(baseQuery($0)) }.allSatisfy { $0 == errSecSuccess || $0 == errSecItemNotFound }
    }

    private func add(_ data: Data, slot: String) -> OSStatus {
        var attributes = baseQuery(slot)
        attributes[kSecValueData as String] = data
        return keychain.add(attributes, protection: kSecAttrAccessibleWhenUnlockedThisDeviceOnly, flags: .userPresence)
    }

    private func slots(_ computerID: String) -> [String] { [computerID, computerID + ".pending"] }

    private func baseQuery(_ account: String) -> [String: Any] {
        [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: account,
            kSecAttrSynchronizable as String: false,
        ]
    }
}

/// In memory, for the offline demo, which must never touch the Keychain.
public final class MemoryScreenCredentialStore: ScreenCredentialStore {
    private var values: [String: ScreenCredential] = [:]

    public init() {}

    public var canRemember: Bool { true }

    public func hasCredential(for computerID: String) -> Bool { values[computerID] != nil }

    public func credential(for computerID: String, reason: String) async -> ScreenCredentialRead {
        guard !reason.trimmingCharacters(in: .whitespaces).isEmpty else { return .failed(errSecParam) }
        return values[computerID].map { .found($0) } ?? .none
    }

    public func save(_ credential: ScreenCredential, for computerID: String) -> ScreenCredentialSave {
        values[computerID] = credential
        return .saved
    }

    @discardableResult
    public func forget(computerID: String) -> Bool {
        values[computerID] = nil
        return true
    }
}

/// What opens the saved password on this device, as the pages name it: an
/// iPad or an iPhone SE has Touch ID, and with neither it is the passcode.
public enum DeviceUnlock {
    public static func name(_ type: LABiometryType) -> String {
        switch type {
        case .faceID: "Face ID"
        case .touchID: "Touch ID"
        default: "Passcode"
        }
    }

    public static var current: String {
        let context = LAContext()
        _ = context.canEvaluatePolicy(.deviceOwnerAuthenticationWithBiometrics, error: nil)
        return name(context.biometryType)
    }
}
