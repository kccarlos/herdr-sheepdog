#if os(iOS)
import CryptoKit
@testable import SheepdogKit
import UserNotifications
import XCTest

/// The number on the app's icon, and alerts about a question that was answered
/// (Sources/SheepdogPush: NeedsYouStore, PushArrival, SettledPush).
final class NeedsYouNumberTests: XCTestCase {
    private var folder: URL!
    private var numbers: NeedsYouStore!
    private let now = Date(timeIntervalSince1970: 1_800_000_000)
    private var at: Int64 { NeedsYouStore.milliseconds(now) }

    override func setUp() {
        folder = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString, isDirectory: true)
        numbers = NeedsYouStore(folder: folder.appendingPathComponent("numbers", isDirectory: true))
    }

    override func tearDown() {
        try? FileManager.default.removeItem(at: folder)
    }

    func testTheNumberIsTheSumOfTheComputers() {
        XCTAssertEqual(numbers.total(now: now), 0)
        numbers.record(2, at: at, computer: "work")
        numbers.record(1, at: at, computer: "home/with a strange id")
        XCTAssertEqual(numbers.total(now: now), 3)
        numbers.keep(computers: ["work"])
        XCTAssertEqual(numbers.total(now: now), 2, "a removed computer counts zero")
        numbers.record(0, at: at + 1, computer: "work")
        XCTAssertEqual(numbers.total(now: now), 0)
    }

    func testAnOlderPushNeverBeatsANewerOne() {
        XCTAssertTrue(numbers.record(1, at: at, computer: "work"))
        XCTAssertFalse(numbers.record(5, at: at - 1, computer: "work"))
        XCTAssertEqual(numbers.total(now: now), 1)
    }

    func testWhatTheAppSeesWinsOverAClockThatIsAhead() {
        numbers.record(5, at: at + 3_600_000, computer: "work")
        XCTAssertTrue(numbers.see(1, computer: "work", now: now))
        XCTAssertEqual(numbers.total(now: now), 1)
        XCTAssertFalse(numbers.see(1, computer: "work", now: now), "nothing new, nothing written")
    }

    func testAComputerThatWasSilentForADayCountsZero() {
        numbers.record(2, at: at, computer: "work")
        XCTAssertEqual(numbers.total(now: now.addingTimeInterval(24 * 3600)), 2)
        XCTAssertEqual(numbers.total(now: now.addingTimeInterval(24 * 3600 + 1)), 0)
    }

    /// An alert comes while the phone is locked, and the file holds no name.
    func testTheFileIsReadableWhileLockedAndHoldsNoWords() throws {
        XCTAssertTrue(NeedsYouStore.writeOptions.contains(.completeFileProtectionUntilFirstUserAuthentication))
        numbers.record(2, at: at, computer: "work")
        let file = folder.appendingPathComponent("numbers/work")
        let object = try XCTUnwrap(JSONSerialization.jsonObject(with: Data(contentsOf: file)) as? [String: NSNumber])
        XCTAssertEqual(object, ["count": 2, "at": NSNumber(value: at)])
    }

    // MARK: - An alert arrives

    private func alert(pending: String = "q1", number: Int? = 2, computer: String = "work") -> UNMutableNotificationContent {
        let content = UNMutableNotificationContent()
        content.title = "payments"
        content.body = "payments asks to run npm test in shop"
        content.sound = .default
        content.categoryIdentifier = PushActions.approvalCategory
        var said: [String: Any] = ["kind": "approval", "pane_id": "w1:p1", "pending_id": pending, "computer": computer,
                                   "options": [["index": 1, "label": "Yes"]]]
        if let number {
            said["needs_you"] = number
            said["at"] = NSNumber(value: at)
        }
        content.userInfo = ["sheepdog": said]
        return content
    }

    private var settled: SettledQuestions { SettledQuestions(folder: folder.appendingPathComponent("settled", isDirectory: true)) }

    func testAnAlertSetsTheSum() {
        numbers.record(1, at: at, computer: "home")
        let shown = PushArrival.finish(alert(), numbers: numbers, settled: settled, silentPush: false, now: now)
        XCTAssertEqual(shown.badge, 3)
        XCTAssertEqual(shown.body, "payments asks to run npm test in shop")
        XCTAssertEqual(shown.categoryIdentifier, PushActions.approvalCategory)
        XCTAssertNotNil(shown.sound)
    }

    func testAnAlertOfAnOlderDaemonLeavesTheIconAlone() {
        XCTAssertNil(PushArrival.finish(alert(number: nil), numbers: numbers, settled: settled, silentPush: true, now: now).badge)
        XCTAssertNil(PushArrival.finish(PushE2E.fallback(alert()), numbers: numbers, settled: settled, silentPush: true, now: now).badge)
    }

    /// Only the same question of the same computer, and only with the switch on.
    func testALateAlertSaysAlreadyAnswered() {
        settled.add(SettledPush(pendingIDs: ["q1"], needsYou: 0, at: at, computer: "work"), now: now)
        let late = PushArrival.finish(alert(), numbers: numbers, settled: settled, silentPush: true, now: now)
        XCTAssertEqual(late.title, "payments")
        XCTAssertEqual(late.body, "Already answered.")
        XCTAssertNil(late.sound)
        XCTAssertEqual(late.categoryIdentifier, PushActions.agentCategory)
        let payload = PushPayload(userInfo: late.userInfo)
        XCTAssertEqual(payload?.isAnswerable, false)
        XCTAssertEqual(payload?.pendingID, "q1", "the app removes it by this id")
        for (content, isOn) in [(alert(pending: "q2"), true), (alert(computer: "home"), true), (alert(), false)] {
            XCTAssertNotEqual(PushArrival.finish(content, numbers: numbers, settled: settled, silentPush: isOn, now: now).body, "Already answered.")
        }
        settled.add(SettledPush(pendingIDs: ["q9"], needsYou: 0, at: at, computer: "work"), now: now.addingTimeInterval(25 * 3600))
        XCTAssertFalse(settled.contains(pendingID: "q1", computer: "work"), "forgotten after a day")
    }

    // MARK: - The silent push

    /// The gate (dev/reference/push.md): the daemon's `silentPushes` is off too.
    func testTheSwitchIsOff() {
        XCTAssertFalse(SilentPush.isOn)
    }

    func testReadsTheSilentPushSealedAndStraight() throws {
        let said: [String: Any] = ["kind": "settled", "pending_ids": ["q1", "q2"], "needs_you": 2, "at": NSNumber(value: at), "computer": "work"]
        let want = SettledPush(pendingIDs: ["q1", "q2"], needsYou: 2, at: at, computer: "work")
        XCTAssertEqual(SettledPush(userInfo: ["aps": ["content-available": 1], "sheepdog": said], keys: []), want)

        let key = SymmetricKey(size: .bits256)
        let box = try AES.GCM.seal(JSONSerialization.data(withJSONObject: said), using: key)
        let sealed: [AnyHashable: Any] = ["e2e": ["c": (box.ciphertext + box.tag).base64EncodedString(), "n": Data(box.nonce).base64EncodedString()]]
        XCTAssertEqual(SettledPush(userInfo: sealed, keys: [Data(repeating: 1, count: 32), key.withUnsafeBytes { Data($0) }]), want)
        XCTAssertNil(SettledPush(userInfo: sealed, keys: [Data(repeating: 1, count: 32)]))
        XCTAssertNil(SettledPush(userInfo: alert().userInfo, keys: []), "an alert is no silent push")

        XCTAssertTrue(want.settles(pendingID: "q1", computer: "work"))
        XCTAssertFalse(want.settles(pendingID: "q1", computer: "home"))
        XCTAssertFalse(want.settles(pendingID: nil, computer: "work"))
    }
}
#endif
