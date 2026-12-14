import XCTest
@testable import SheepdogKit

/// The "Show screen" entry (design PR 5, boards 1, 2 and 14 a): which
/// computers get the row, which page a tap opens, the probe's once-a-minute
/// throttle, and the sign-in form going through the credential store.
final class ScreenEntryTests: XCTestCase {
    private func computer(_ result: ScreenSharingResult?, addresses: [String] = ["192.0.2.10:7777"]) -> PairedComputer {
        var computer = PairedComputer(daemonID: "d1", name: "Studio", addresses: addresses, pin: "pin",
                                      deviceID: "dev", pairedAt: Date(timeIntervalSince1970: 0))
        computer.screenSharing = result.map { ScreenSharingCheck(result: $0, checkedAt: Date(timeIntervalSince1970: 0)) }
        return computer
    }

    func testTheRowShowsOnlyForASavedMac() {
        XCTAssertTrue(ScreenEntry.showsRow(computer(.mac)))
        XCTAssertFalse(ScreenEntry.showsRow(computer(nil)), "never probed, or no banner yet: no row and no line (Q1)")
        XCTAssertFalse(ScreenEntry.showsRow(computer(.notFound)), "Linux or Screen Sharing off: no row")
        XCTAssertFalse(ScreenEntry.showsRow(computer(.otherServer)), "another VNC server: no row")
        XCTAssertFalse(ScreenEntry.showsRow(nil))
    }

    func testATapOpensTheFirstTimePageOnceThenFaceIDOrSignIn() {
        XCTAssertEqual(ScreenEntry.start(introSeen: false, passwordSaved: false), .firstTime)
        XCTAssertEqual(ScreenEntry.start(introSeen: true, passwordSaved: false), .signIn)
        XCTAssertEqual(ScreenEntry.start(introSeen: true, passwordSaved: true), .unlock)
        XCTAssertEqual(ScreenEntry.start(introSeen: false, passwordSaved: true), .unlock, "a saved password goes straight to Face ID")
    }

    func testTheProbeNeverDialsLoopback() {
        let addresses = ["127.0.0.1:7777", "localhost:7777", "[::1]:7777", "192.0.2.10:7777", "100.101.1.1:7777"]
        XCTAssertEqual(ScreenEntry.hosts(computer(nil, addresses: addresses), inUse: "100.101.1.1:7777"), ["100.101.1.1", "192.0.2.10"])
        XCTAssertEqual(ScreenEntry.hosts(computer(nil, addresses: ["127.0.0.1:7777"]), inUse: nil), [])
    }

    func testTheProbeRunsAtMostOnceAMinutePerComputer() {
        var throttle = ScreenProbeThrottle()
        let t0 = Date(timeIntervalSince1970: 10_000)
        XCTAssertTrue(throttle.shouldProbe("a", now: t0))
        XCTAssertFalse(throttle.shouldProbe("a", now: t0.addingTimeInterval(30)), "the page opened again within a minute")
        XCTAssertTrue(throttle.shouldProbe("b", now: t0.addingTimeInterval(30)), "each computer has its own minute")
        XCTAssertFalse(throttle.shouldProbe("a", now: t0.addingTimeInterval(59.9)))
        XCTAssertTrue(throttle.shouldProbe("a", now: t0.addingTimeInterval(60)))
        XCTAssertFalse(throttle.shouldProbe("a", now: t0.addingTimeInterval(61)), "counted from the last probe that started")
    }

    func testTheFirstTimePageIsSeenOncePerComputer() {
        let suite = "ScreenEntryTests.\(UUID().uuidString)"
        let defaults = UserDefaults(suiteName: suite)!
        defer { defaults.removePersistentDomain(forName: suite) }
        let record = ScreenIntroRecord(defaults: defaults)
        XCTAssertFalse(record.seen("a"))
        record.markSeen("a")
        XCTAssertTrue(record.seen("a"))
        XCTAssertFalse(record.seen("b"))
        XCTAssertTrue(ScreenIntroRecord(defaults: defaults).seen("a"), "kept across launches")
    }

    func testConnectNeedsBothFields() {
        var form = ScreenSignIn(canRemember: true)
        XCTAssertFalse(form.canConnect)
        form.account = "studio"
        XCTAssertFalse(form.canConnect)
        form.password = "pw"
        XCTAssertTrue(form.canConnect)
        form.account = "   "
        XCTAssertFalse(form.canConnect)
    }

    func testRememberIsOnByDefaultAndSavesThroughTheStore() {
        let store = FakeScreenCredentialStore()
        var form = ScreenSignIn(canRemember: true)
        XCTAssertTrue(form.remember, "Q3: Remember on by default")
        form.account = " studio "
        form.password = "secret-1"
        XCTAssertEqual(form.submit(to: store, computerID: "d1"), .connect(ScreenCredential(account: "studio", password: "secret-1")))
        XCTAssertEqual(store.saved["d1"], ScreenCredential(account: "studio", password: "secret-1"))
    }

    func testRememberOffSavesNothingAndForgetsTheOldOne() {
        let store = FakeScreenCredentialStore()
        store.saved["d1"] = ScreenCredential(account: "old", password: "old-pw")
        var form = ScreenSignIn(canRemember: true, account: "studio")
        form.password = "secret-1"
        form.remember = false
        XCTAssertEqual(form.submit(to: store, computerID: "d1"), .connect(ScreenCredential(account: "studio", password: "secret-1")))
        XCTAssertNil(store.saved["d1"])
    }

    func testNoPasscodeMeansRememberOffAndNothingSaved() {
        let store = FakeScreenCredentialStore()
        store.canRemember = false
        var form = ScreenSignIn(canRemember: store.canRemember, account: "studio")
        XCTAssertFalse(form.remember, "14 a: off and dimmed")
        form.password = "secret-1"
        form.remember = true
        XCTAssertEqual(form.submit(to: store, computerID: "d1"), .connect(ScreenCredential(account: "studio", password: "secret-1")))
        XCTAssertEqual(store.saveCalls, 0)
    }

    func testAFailedSaveStaysOnThePageAndSaysWhyWithoutThePassword() {
        let store = FakeScreenCredentialStore()
        var form = ScreenSignIn(canRemember: true, account: "studio", device: "iPad")
        form.password = "secret-1"
        for result in [ScreenCredentialSave.failed(-25_300), .noPasscode] {
            store.saveResult = result
            guard case .notSaved(let message) = form.submit(to: store, computerID: "d1") else {
                return XCTFail("\(result): expected a message")
            }
            XCTAssertFalse(message.isEmpty)
            XCTAssertFalse(message.contains("secret-1"))
            XCTAssertTrue(message.contains("iPad"), message)
        }
    }

    func testTheHandoffGivesTheAccountOnceAndDropForgetsIt() {
        let credential = ScreenCredential(account: "studio", password: "not-a-real-password")
        var handoff = ScreenHandoff()
        XCTAssertNil(handoff.take())
        handoff.offer(credential, for: "mac")
        XCTAssertEqual(handoff.computerID, "mac")
        let taken = handoff.take()
        XCTAssertEqual(taken?.computerID, "mac")
        XCTAssertEqual(taken?.credential, credential)
        XCTAssertNil(handoff.take(), "a second take finds nothing")
        XCTAssertEqual(handoff, ScreenHandoff(), "nothing of the account is left")
        handoff.offer(credential, for: "mac")
        handoff.drop()
        XCTAssertNil(handoff.take())
        XCTAssertNil(handoff.computerID)
    }

    func testTheFormNeverPrintsTheAccountOrPassword() {
        var form = ScreenSignIn(canRemember: true)
        form.account = "studio-account"
        form.password = "not-a-real-password"
        var dumped = ""
        dump(form, to: &dumped)
        for text in [String(describing: form), String(reflecting: form), dumped] {
            XCTAssertFalse(text.contains("not-a-real-password"), text)
            XCTAssertFalse(text.contains("studio-account"), text)
        }
    }
}

final class FakeScreenCredentialStore: ScreenCredentialStore {
    var canRemember = true
    var saved: [String: ScreenCredential] = [:]
    var saveResult = ScreenCredentialSave.saved
    var saveCalls = 0
    var read: ScreenCredentialRead?

    func hasCredential(for computerID: String) -> Bool { saved[computerID] != nil }
    func credential(for computerID: String, reason: String) async -> ScreenCredentialRead {
        read ?? saved[computerID].map { .found($0) } ?? .none
    }
    func save(_ credential: ScreenCredential, for computerID: String) -> ScreenCredentialSave {
        saveCalls += 1
        if saveResult == .saved { saved[computerID] = credential }
        return saveResult
    }
    @discardableResult func forget(computerID: String) -> Bool {
        saved[computerID] = nil
        return true
    }
}
