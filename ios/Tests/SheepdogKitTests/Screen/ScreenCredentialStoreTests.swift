import LocalAuthentication
import Security
import XCTest
@testable import SheepdogKit

/// The Mac account behind Face ID (design PR 2): every outcome of a read is
/// told apart, nothing is read without a reason string, and the secret never
/// shows up in a description. Runs against a fake keychain; the real one is
/// in `ScreenCredentialDeviceTests` (opt-in).
final class ScreenCredentialStoreTests: XCTestCase {
    private let mac = "computer-1"
    private let reason = "Sign in to Studio Mac"
    private let pair = ScreenCredential(account: "studio", password: "pw-\(UUID().uuidString)")

    private func store(_ keychain: FakeKeychain) -> KeychainScreenCredentialStore {
        KeychainScreenCredentialStore(keychain: keychain, service: "tests.screen")
    }

    func testSaveUsesUserPresenceOnThisDeviceOnlyAndReadsBackBehindTheReason() async {
        let keychain = FakeKeychain()
        let store = store(keychain)
        XCTAssertEqual(store.save(pair, for: mac), .saved)
        XCTAssertEqual(keychain.lastProtection, kSecAttrAccessibleWhenUnlockedThisDeviceOnly as String)
        XCTAssertEqual(keychain.lastFlags, .userPresence)
        XCTAssertEqual(keychain.lastAdd?[kSecAttrSynchronizable as String] as? Bool, false, "never synced")
        XCTAssertEqual(keychain.lastAdd?[kSecAttrAccount as String] as? String, mac)

        let read = await store.credential(for: mac, reason: reason)
        XCTAssertEqual(read, .found(pair))
        let context = keychain.lastCopy?[kSecUseAuthenticationContext as String] as? LAContext
        XCTAssertEqual(context?.localizedReason, reason, "the read must carry the reason Face ID shows")
        XCTAssertEqual(context?.interactionNotAllowed, false)
        XCTAssertEqual(keychain.lastCopy?[kSecReturnData as String] as? Bool, true)
    }

    func testNothingSavedIsNotCancelledIsNotFailed() async {
        let keychain = FakeKeychain()
        let store = store(keychain)
        let none = await store.credential(for: mac, reason: reason)
        XCTAssertEqual(none, .none)

        _ = store.save(pair, for: mac)
        keychain.nextCopyStatus = errSecUserCanceled
        let cancelled = await store.credential(for: mac, reason: reason)
        XCTAssertEqual(cancelled, .cancelled)

        keychain.nextCopyStatus = errSecInteractionNotAllowed
        let failed = await store.credential(for: mac, reason: reason)
        XCTAssertEqual(failed, .failed(errSecInteractionNotAllowed))
    }

    func testAuthFailureWithNoPasscodeSaysSo() async {
        let keychain = FakeKeychain()
        let store = store(keychain)
        _ = store.save(pair, for: mac)
        keychain.passcodeSet = false
        keychain.nextCopyStatus = errSecAuthFailed
        let read = await store.credential(for: mac, reason: reason)
        XCTAssertEqual(read, .noPasscode)
    }

    /// -25293 with a passcode set is a real failure, not "set a passcode".
    func testAuthFailureWithAPasscodeFails() async {
        let keychain = FakeKeychain()
        let store = store(keychain)
        _ = store.save(pair, for: mac)
        keychain.nextCopyStatus = errSecAuthFailed
        let read = await store.credential(for: mac, reason: reason)
        XCTAssertEqual(read, .failed(errSecAuthFailed))
    }

    /// The Keychain call blocks while Face ID shows: never on the main thread.
    @MainActor
    func testReadRunsOffTheMainThread() async {
        let keychain = FakeKeychain()
        let store = store(keychain)
        _ = store.save(pair, for: mac)
        let read = await store.credential(for: mac, reason: reason)
        XCTAssertEqual(read, .found(pair))
        XCTAssertEqual(keychain.copyOnMainThread, false)
    }

    /// A failed save keeps the password saved before it.
    func testFailedSaveKeepsTheOldPassword() async {
        let keychain = FakeKeychain()
        let store = store(keychain)
        _ = store.save(pair, for: mac)
        keychain.nextAddStatus = errSecMissingEntitlement
        let second = ScreenCredential(account: "studio", password: "pw-\(UUID().uuidString)")
        XCTAssertEqual(store.save(second, for: mac), .failed(errSecMissingEntitlement))
        let read = await store.credential(for: mac, reason: reason)
        XCTAssertEqual(read, .found(pair))
    }

    /// If the final add fails after the old item is gone, the new password is
    /// still found (in its pending slot), and Forget removes it too.
    func testSaveInterruptedAfterTheDeleteStillFindsTheNewPassword() async {
        let keychain = FakeKeychain()
        let store = store(keychain)
        _ = store.save(pair, for: mac)
        let second = ScreenCredential(account: "studio", password: "pw-\(UUID().uuidString)")
        keychain.failAddCall = (keychain.addCalls + 2, errSecMissingEntitlement)
        XCTAssertEqual(store.save(second, for: mac), .saved)
        let read = await store.credential(for: mac, reason: reason)
        XCTAssertEqual(read, .found(second))
        XCTAssertTrue(store.hasCredential(for: mac))
        XCTAssertTrue(store.forget(computerID: mac))
        XCTAssertFalse(store.hasCredential(for: mac))
        XCTAssertTrue(keychain.items.isEmpty)
    }

    func testNoReadWithoutAReason() async {
        let keychain = FakeKeychain()
        let store = store(keychain)
        _ = store.save(pair, for: mac)
        keychain.copies = 0
        for blank in ["", "   "] {
            let read = await store.credential(for: mac, reason: blank)
            XCTAssertEqual(read, .failed(errSecParam))
        }
        XCTAssertEqual(keychain.copies, 0, "a read without a reason must not reach the keychain")
    }

    func testUnreadableItemFails() async {
        let keychain = FakeKeychain()
        let store = store(keychain)
        keychain.items[mac] = Data("not json".utf8)
        let read = await store.credential(for: mac, reason: reason)
        XCTAssertEqual(read, .failed(errSecDecode))
    }

    func testNoPasscodeMeansNothingIsSaved() async {
        let keychain = FakeKeychain()
        keychain.passcodeSet = false
        let store = store(keychain)
        XCTAssertFalse(store.canRemember)
        XCTAssertEqual(store.save(pair, for: mac), .noPasscode)
        XCTAssertNil(keychain.lastAdd, "no item without a passcode to guard it")
        XCTAssertFalse(store.hasCredential(for: mac))
    }

    func testAddFailuresAreReported() {
        let keychain = FakeKeychain()
        let store = store(keychain)
        XCTAssertTrue(store.canRemember)
        keychain.nextAddStatus = errSecMissingEntitlement
        XCTAssertEqual(store.save(pair, for: mac), .failed(errSecMissingEntitlement))
        XCTAssertEqual(store.save(ScreenCredential(account: "studio", password: ""), for: mac), .failed(errSecParam))
        XCTAssertEqual(store.save(ScreenCredential(account: " ", password: "x"), for: mac), .failed(errSecParam))
    }

    func testSavingAgainReplacesTheItem() async {
        let keychain = FakeKeychain()
        let store = store(keychain)
        _ = store.save(pair, for: mac)
        let second = ScreenCredential(account: "studio", password: "pw-\(UUID().uuidString)")
        XCTAssertEqual(store.save(second, for: mac), .saved)
        let read = await store.credential(for: mac, reason: reason)
        XCTAssertEqual(read, .found(second))
    }

    /// "Saved · Face ID" on the sign-in page: known without a prompt.
    func testHasCredentialNeverPrompts() {
        let keychain = FakeKeychain()
        let store = store(keychain)
        XCTAssertFalse(store.hasCredential(for: mac))
        _ = store.save(pair, for: mac)
        XCTAssertTrue(store.hasCredential(for: mac))
        let context = keychain.lastCopy?[kSecUseAuthenticationContext as String] as? LAContext
        XCTAssertEqual(context?.interactionNotAllowed, true)
        XCTAssertNil(keychain.lastCopy?[kSecReturnData as String])
        keychain.nextCopyStatus = errSecInteractionNotAllowed
        XCTAssertTrue(store.hasCredential(for: mac), "a locked item still exists")
    }

    func testForgetDeletesAndIsPerComputer() async {
        let keychain = FakeKeychain()
        let store = store(keychain)
        _ = store.save(pair, for: mac)
        _ = store.save(pair, for: "computer-2")
        XCTAssertTrue(store.forget(computerID: mac))
        let gone = await store.credential(for: mac, reason: reason)
        XCTAssertEqual(gone, .none)
        XCTAssertTrue(store.hasCredential(for: "computer-2"))
        XCTAssertTrue(store.forget(computerID: mac), "forgetting nothing is fine")
        keychain.nextDeleteStatus = errSecMissingEntitlement
        XCTAssertFalse(store.forget(computerID: "computer-2"))
    }

    func testTheSecretNeverPrints() async {
        let texts = [String(describing: pair), String(reflecting: pair), "\(pair)", dumped(pair),
                     String(describing: ScreenCredentialRead.found(pair)), dumped(ScreenCredentialRead.found(pair))]
        for text in texts {
            XCTAssertFalse(text.contains(pair.password), text)
            XCTAssertFalse(text.contains(pair.account), text)
        }
    }

    func testMemoryStoreForTheDemo() async {
        let store = MemoryScreenCredentialStore()
        XCTAssertTrue(store.canRemember)
        let none = await store.credential(for: mac, reason: reason)
        XCTAssertEqual(none, .none)
        XCTAssertEqual(store.save(pair, for: mac), .saved)
        XCTAssertTrue(store.hasCredential(for: mac))
        let found = await store.credential(for: mac, reason: reason)
        XCTAssertEqual(found, .found(pair))
        let blank = await store.credential(for: mac, reason: "")
        XCTAssertEqual(blank, .failed(errSecParam))
        XCTAssertTrue(store.forget(computerID: mac))
        XCTAssertFalse(store.hasCredential(for: mac))
    }

    private func dumped<T>(_ value: T) -> String {
        var out = ""
        dump(value, to: &out)
        return out
    }
}

/// The keychain calls, in memory. Items are keyed by account (the computer
/// id); a status set in `next…Status` is returned once instead.
final class FakeKeychain: KeychainCalls {
    var items: [String: Data] = [:]
    var passcodeSet = true
    var nextAddStatus: OSStatus?
    /// (call number, status): fail that one add call.
    var failAddCall: (Int, OSStatus)?
    private(set) var addCalls = 0
    private(set) var copyOnMainThread: Bool?
    var nextCopyStatus: OSStatus?
    var nextDeleteStatus: OSStatus?
    private(set) var lastAdd: [String: Any]?
    private(set) var lastProtection: String?
    private(set) var lastFlags: SecAccessControlCreateFlags?
    private(set) var lastCopy: [String: Any]?
    var copies = 0

    func add(_ attributes: [String: Any], protection: CFString, flags: SecAccessControlCreateFlags) -> OSStatus {
        addCalls += 1
        if let status = take(&nextAddStatus) { return status }
        if let fail = failAddCall, fail.0 == addCalls { return fail.1 }
        lastAdd = attributes
        lastProtection = protection as String
        lastFlags = flags
        guard let account = attributes[kSecAttrAccount as String] as? String,
              let data = attributes[kSecValueData as String] as? Data else { return errSecParam }
        if items[account] != nil { return errSecDuplicateItem }
        items[account] = data
        return errSecSuccess
    }

    func copy(_ query: [String: Any]) -> (OSStatus, Data?) {
        copies += 1
        copyOnMainThread = Thread.isMainThread
        lastCopy = query
        if let status = take(&nextCopyStatus) { return (status, nil) }
        guard let account = query[kSecAttrAccount as String] as? String, let data = items[account] else {
            return (errSecItemNotFound, nil)
        }
        return (errSecSuccess, query[kSecReturnData as String] as? Bool == true ? data : nil)
    }

    func delete(_ query: [String: Any]) -> OSStatus {
        if let status = take(&nextDeleteStatus) { return status }
        guard let account = query[kSecAttrAccount as String] as? String, items.removeValue(forKey: account) != nil else {
            return errSecItemNotFound
        }
        return errSecSuccess
    }

    func isPasscodeSet() -> Bool { passcodeSet }

    private func take(_ status: inout OSStatus?) -> OSStatus? {
        defer { status = nil }
        return status
    }
}
