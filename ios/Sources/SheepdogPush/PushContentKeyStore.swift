import Foundation
import Security

/// Where the content key lives: one keychain item in the app group's
/// keychain access group, so the Notification Service Extension can read
/// what the app stored. Readable after the first unlock since boot (a push
/// arrives while the phone is locked), never synced or migrated to another
/// device. The app writes it after every push registration with its daemon
/// and deletes it when the phone leaves that daemon; the extension only
/// reads.
public final class PushContentKeyStore {
    /// The app group both targets share (project.yml `SHEEPDOG_APP_GROUP`,
    /// read from the `SheepdogAppGroup` Info.plist key of the running
    /// bundle, which the app and the extension both carry).
    public static var appGroup: String {
        let value = Bundle.main.object(forInfoDictionaryKey: "SheepdogAppGroup") as? String
        guard let value, value.hasPrefix("group.") else { return "group.com.github.kccarlos.herdr-sheepdog-ios" }
        return value
    }

    private let service: String
    private let account: String
    private let accessGroup: String?
    private let copies: URL?

    /// `accessGroup` nil uses the target's default access group (tests).
    /// `copies` is where the banner's copy goes (`bannerCopies`).
    public init(service: String = "com.github.kccarlos.herdr-sheepdog-ios.push",
                account: String = "content-key",
                accessGroup: String? = PushContentKeyStore.appGroup,
                copies: URL? = nil) {
        self.service = service
        self.account = account
        self.accessGroup = accessGroup
        self.copies = copies ?? accessGroup.flatMap(Self.bannerCopies)
    }

    /// The 32-byte key, or nil when none is stored (or it is damaged).
    public func key() -> Data? {
        var query = baseQuery()
        query[kSecReturnData as String] = true
        query[kSecMatchLimit as String] = kSecMatchLimitOne
        var item: CFTypeRef?
        guard SecItemCopyMatching(query as CFDictionary, &item) == errSecSuccess,
              let data = item as? Data, data.count == 32 else { return nil }
        return data
    }

    /// Stores the daemon's `content_key` (standard base64 of 32 bytes).
    /// Returns false for a value that is not that, leaving the old key.
    @discardableResult
    public func store(base64 value: String) -> Bool {
        guard let data = Data(base64Encoded: value), data.count == 32 else { return false }
        return store(data)
    }

    @discardableResult
    public func store(_ data: Data) -> Bool {
        guard data.count == 32 else { return false }
        copy(data, account: account)
        if key() == data { return true }
        let query = baseQuery()
        let update: [String: Any] = [
            kSecValueData as String: data,
            kSecAttrAccessible as String: kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly,
        ]
        var status = SecItemUpdate(query as CFDictionary, update as CFDictionary)
        if status == errSecItemNotFound {
            var insert = query
            insert[kSecValueData as String] = data
            insert[kSecAttrAccessible as String] = kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly
            status = SecItemAdd(insert as CFDictionary, nil)
        }
        return status == errSecSuccess
    }

    public func remove() {
        SecItemDelete(baseQuery() as CFDictionary)
        if let copyURL = copyURL(account) { try? FileManager.default.removeItem(at: copyURL) }
    }

    // MARK: - The banner's copy

    /// In a development build on an iPhone (iOS 27) the widget extension got
    /// errSecNotAvailable from the keychain, with or without the access group,
    /// while its App Group container opened. So each key also lies in a file
    /// there, which only this app and its extensions can read: like the keychain
    /// item, readable after the first unlock since boot and not in a backup.
    static func bannerCopies(group: String) -> URL? {
        FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: group)?
            .appendingPathComponent("Library/Application Support/PushKeys", isDirectory: true)
    }

    static let copyOptions: Data.WritingOptions = [.atomic, .completeFileProtectionUntilFirstUserAuthentication]

    private func copyURL(_ account: String) -> URL? {
        account.addingPercentEncoding(withAllowedCharacters: .alphanumerics).flatMap { copies?.appendingPathComponent($0) }
    }

    private func copy(_ data: Data, account: String) {
        guard var folder = copies, let copyURL = copyURL(account) else { return }
        try? FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        var values = URLResourceValues()
        values.isExcludedFromBackup = true
        try? folder.setResourceValues(values)
        try? data.write(to: copyURL, options: Self.copyOptions)
    }

    /// At launch, with no network: copies the paired computers' keys (nil: the
    /// one from before several computers) and deletes any other file. Before the
    /// first unlock the keychain and the pairings cannot be read: no change.
    public func syncCopies(computers: [String?]) {
        var query = serviceQuery()
        query[kSecReturnAttributes as String] = true
        var items: CFTypeRef?
        let status = SecItemCopyMatching(query as CFDictionary, &items)
        guard let copies, status == errSecSuccess || status == errSecItemNotFound else { return }
        let accounts = Set(computers.map { $0.map(Self.account) ?? "content-key" })
        let kept = accounts.compactMap { copyURL($0)?.lastPathComponent }
        for file in (try? FileManager.default.contentsOfDirectory(at: copies, includingPropertiesForKeys: nil)) ?? []
            where !kept.contains(file.lastPathComponent) { try? FileManager.default.removeItem(at: file) }
        for item in items as? [[String: Any]] ?? [] {
            guard let account = item[kSecAttrAccount as String] as? String, accounts.contains(account),
                  let data = item[kSecValueData as String] as? Data, data.count == 32 else { continue }
            copy(data, account: account)
        }
    }

    /// Every key's copy (one per computer), for the banner.
    public func copiedKeys() -> [Data] {
        guard let copies, let files = try? FileManager.default.contentsOfDirectory(at: copies, includingPropertiesForKeys: nil) else { return [] }
        return files.compactMap { try? Data(contentsOf: $0) }.filter { $0.count == 32 }
    }

    // MARK: - Several computers

    /// The account of one computer's key: each paired computer issues its
    /// own content key, so each has its own item.
    public static func account(computer: String) -> String { "content-key.\(computer)" }

    /// The store for one computer's key.
    public static func forComputer(_ id: String, accessGroup: String? = PushContentKeyStore.appGroup) -> PushContentKeyStore {
        PushContentKeyStore(account: account(computer: id), accessGroup: accessGroup)
    }

    /// Every content key stored under this service (one per computer): the
    /// extension tries each, since a key that is not the sender's fails
    /// AES-GCM's check.
    public func allKeys() -> [Data] {
        var items: CFTypeRef?
        guard SecItemCopyMatching(serviceQuery() as CFDictionary, &items) == errSecSuccess else { return [] }
        let list = (items as? [Data]) ?? ((items as? Data).map { [$0] } ?? [])
        return list.filter { $0.count == 32 }
    }

    private func serviceQuery() -> [String: Any] {
        var query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecReturnData as String: true,
            kSecMatchLimit as String: kSecMatchLimitAll,
        ]
        if let accessGroup { query[kSecAttrAccessGroup as String] = accessGroup }
        return query
    }

    private func baseQuery() -> [String: Any] {
        var query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: account,
        ]
        if let accessGroup { query[kSecAttrAccessGroup as String] = accessGroup }
        return query
    }
}

/// The paired computers' names for the Notification Service Extension,
/// which adds the computer's name to an alert only when several are
/// paired: the app writes them to the App Group's defaults (an empty map
/// with one computer), the extension only reads.
public enum PushComputerNames {
    static let key = "push.computerNames"

    public static func write(_ names: [String: String], suite: String = PushContentKeyStore.appGroup) {
        let defaults = UserDefaults(suiteName: suite)
        if names.count > 1 {
            defaults?.set(names, forKey: key)
        } else {
            defaults?.removeObject(forKey: key)
        }
    }

    public static func read(suite: String = PushContentKeyStore.appGroup) -> [String: String] {
        UserDefaults(suiteName: suite)?.dictionary(forKey: key) as? [String: String] ?? [:]
    }
}
