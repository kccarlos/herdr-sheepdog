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

    /// Catches the wrong Mac's screen: the target is the agent's own computer.
    func testShowScreenTargetsTheAgentsOwnComputer() {
        var a = computer(.mac), b = computer(.mac)
        (a.daemonID, b.daemonID) = ("A", "B")
        func target(_ agentComputer: String?) -> String? {
            ScreenEntry.showScreenTarget(agentComputer: agentComputer, currentID: "A", computers: [a, b], paneID: "w1:p1",
                                         isDemo: false, inMainWindow: true)
        }
        XCTAssertEqual(target("B"), "B", "another computer's agent shows that computer's screen")
        XCTAssertEqual(target(nil), "A", "the current computer's agent")
        XCTAssertNil(target("gone"), "a computer no longer paired")
    }

    /// Catches the item on Linux, in the demo, in a standalone agent window or
    /// for an agent on a machine added to herdr-core.
    func testShowScreenIsOfferedOnlyForAMacSeenWithScreenSharing() {
        func target(_ result: ScreenSharingResult?, pane: String = "w1:p1", demo: Bool = false, main: Bool = true) -> String? {
            ScreenEntry.showScreenTarget(agentComputer: nil, currentID: "d1", computers: [computer(result)], paneID: pane,
                                         isDemo: demo, inMainWindow: main)
        }
        XCTAssertEqual(target(.mac), "d1")
        let none: [(String, String?)] = [
            ("never probed", target(nil)),
            ("another VNC server", target(.otherServer)),
            ("the demo, with a paired Mac", target(.mac, demo: true)),
            ("an agent on an added hc machine (pane id)", target(.mac, pane: "devbox~t4")),
            ("an agent on an added hc machine (address)", target(.mac, pane: "devbox/t4")),
            ("no pane id", target(.mac, pane: "")),
            ("a standalone agent window", target(.mac, main: false)),
        ]
        for (why, id) in none { XCTAssertNil(id, why) }
    }

    func testATapOpensTheFirstTimePageOnceThenFaceIDOrSignIn() {
        XCTAssertEqual(ScreenEntry.start(introSeen: false, passwordSaved: false), .firstTime)
        XCTAssertEqual(ScreenEntry.start(introSeen: true, passwordSaved: false), .signIn)
        XCTAssertEqual(ScreenEntry.start(introSeen: true, passwordSaved: true), .unlock)
        XCTAssertEqual(ScreenEntry.start(introSeen: false, passwordSaved: true), .unlock, "a saved password goes straight to Face ID")
    }

    func testTheProbeNeverDialsLoopback() {
        let addresses = ["127.0.0.1:7777", "localhost:7777", "[::1]:7777", "0.0.0.0:7777", "[::]:7777", "[::ffff:127.0.0.1]:7777",
                         "192.0.2.10:7777", "100.101.1.1:7777"]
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

    /// Decision 3: the input mode and Fill are kept per computer on this device,
    /// and a session with no computer id (the debug hook) never writes one.
    func testTheInputModeIsKeptPerComputerAndNeverWithoutOne() {
        let suite = "ScreenEntryTests.\(UUID().uuidString)"
        let defaults = UserDefaults(suiteName: suite)!
        defer { defaults.removePersistentDomain(forName: suite) }
        let record = ScreenInputModeRecord(defaults: defaults)
        XCTAssertEqual(record.mode(for: "a"), .touch, "a new Mac starts in Touch")
        record.set(.trackpad, for: "a")
        XCTAssertEqual(ScreenInputModeRecord(defaults: defaults).mode(for: "a"), .trackpad, "kept across launches")
        XCTAssertEqual(record.fit(for: "a"), .fit, "a new Mac starts in Fit")
        record.set(.fill, for: "a")
        XCTAssertEqual(ScreenInputModeRecord(defaults: defaults).fit(for: "a"), .fill, "kept across launches")
        record.set(.touch, for: "a")
        record.set(.trackpad, for: "a")
        XCTAssertEqual(record.fit(for: "a"), .fill, "a switch to Touch keeps Fill")
        XCTAssertEqual(record.mode(for: "b"), .touch, "another Mac is not changed")
        XCTAssertEqual(record.fit(for: "b"), .fit)
        record.set(.trackpad, for: nil)
        record.set(.fill, for: nil)
        XCTAssertEqual(record.mode(for: nil), .touch)
        XCTAssertEqual(record.fit(for: nil), .fit)
        XCTAssertEqual(defaults.dictionaryRepresentation().keys.filter { $0.hasPrefix("screen.") }.sorted(), ["screen.fill.a", "screen.inputMode.a"])
        record.forget("a")
        XCTAssertEqual(record.mode(for: "a"), .touch)
        XCTAssertEqual(record.fit(for: "a"), .fit, "removing the computer forgets Fill too")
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

    /// The form saves nothing itself (board 7 a): its answer is kept once
    /// the Mac takes the password.
    func testRememberIsOnByDefaultAndTheAnswerSavesThroughTheStore() {
        let store = FakeScreenCredentialStore()
        var form = ScreenSignIn(canRemember: true)
        XCTAssertTrue(form.remember, "Q3: Remember on by default")
        form.account = " studio "
        form.password = "secret-1"
        let answer = form.answer
        XCTAssertEqual(answer, ScreenSignInAnswer(credential: ScreenCredential(account: "studio", password: "secret-1"), remember: true))
        XCTAssertEqual(store.saveCalls, 0, "nothing saved before the Mac takes it")
        XCTAssertEqual(answer.keep(in: store, computerID: "d1"), .saved)
        XCTAssertEqual(store.saved["d1"], ScreenCredential(account: "studio", password: "secret-1"))
    }

    func testRememberOffForgetsTheOldOneOnlyWhenKept() {
        let store = FakeScreenCredentialStore()
        store.saved["d1"] = ScreenCredential(account: "old", password: "old-pw")
        var form = ScreenSignIn(canRemember: true, account: "studio")
        form.password = "secret-1"
        form.remember = false
        let answer = form.answer
        XCTAssertNotNil(store.saved["d1"], "a typo never destroys the saved one")
        answer.keep(in: store, computerID: "d1")
        XCTAssertNil(store.saved["d1"])
    }

    func testNoPasscodeMeansRememberOffAndNothingSaved() {
        let store = FakeScreenCredentialStore()
        store.canRemember = false
        var form = ScreenSignIn(canRemember: store.canRemember, account: "studio")
        XCTAssertFalse(form.remember, "14 a: off and dimmed")
        form.password = "secret-1"
        form.remember = true
        XCTAssertFalse(form.answer.remember)
        form.answer.keep(in: store, computerID: "d1")
        XCTAssertEqual(store.saveCalls, 0)
    }

    func testTheHandoffGivesTheAccountOnceAndDropForgetsIt() {
        let credential = ScreenCredential(account: "studio", password: "not-a-real-password")
        var handoff = ScreenHandoff()
        XCTAssertNil(handoff.take())
        handoff.offer(credential, remember: false, for: "mac")
        XCTAssertEqual(handoff.computerID, "mac")
        let taken = handoff.take()
        XCTAssertEqual(taken?.computerID, "mac")
        XCTAssertEqual(taken?.credential, credential)
        XCTAssertEqual(taken?.remember, false, "the sign-in page's choice travels to the session")
        XCTAssertNil(handoff.take(), "a second take finds nothing")
        XCTAssertEqual(handoff, ScreenHandoff(), "nothing of the account is left")
        handoff.offer(credential, for: "mac")
        handoff.drop()
        XCTAssertNil(handoff.take())
        XCTAssertNil(handoff.computerID)
    }

    func testAnOfferAfterSettingsClosedIsNeverTaken() {
        let credential = ScreenCredential(account: "studio", password: "not-a-real-password")
        var handoff = ScreenHandoff()
        handoff.offer(credential, for: "mac")
        handoff.close()
        XCTAssertNil(handoff.take(), "closing Settings forgets an offer nobody took")
        // Face ID answered after Settings closed: the next Settings must not start a session.
        handoff.offer(credential, for: "mac")
        XCTAssertNil(handoff.computerID)
        XCTAssertNil(handoff.take())
        handoff.open()
        handoff.offer(credential, for: "mac")
        XCTAssertEqual(handoff.take()?.computerID, "mac")
    }

    func testTheFormAndWhatItHandsOnNeverPrintTheAccountOrPassword() {
        var form = ScreenSignIn(canRemember: true)
        form.account = "studio-account"
        form.password = "not-a-real-password"
        var handoff = ScreenHandoff()
        handoff.offer(form.answer.credential, remember: true, for: "mac")
        for value in [form, form.answer, handoff] as [Any] {
            var dumped = ""
            dump(value, to: &dumped)
            for text in [String(describing: value), String(reflecting: value), dumped] {
                XCTAssertFalse(text.contains("not-a-real-password"), text)
                XCTAssertFalse(text.contains("studio-account"), text)
            }
        }
    }

    func testTheUnlockIsNamedForThisDevice() {
        XCTAssertEqual(DeviceUnlock.name(.faceID), "Face ID")
        XCTAssertEqual(DeviceUnlock.name(.touchID), "Touch ID")
        XCTAssertEqual(DeviceUnlock.name(.none), "Passcode")
        let back = ScreenSessionMachine.backAfter(180, computer: "Studio Mac", unlock: "Touch ID").message
        XCTAssertTrue(back.contains("Touch ID first"), back)
        XCTAssertFalse(back.contains("Face ID"), back)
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
