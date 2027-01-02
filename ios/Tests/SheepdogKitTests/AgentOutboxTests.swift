import XCTest
@testable import SheepdogKit

/// What stands under each waiting message (`AgentOutbox`), and when its buttons take a touch (`OutboxTouch`).
final class AgentOutboxTests: XCTestCase {
    private let now = Date(timeIntervalSince1970: 1_800_000_000)

    private func message(_ id: String, minutes: Double = 1, _ state: OutboxMessage.State = .waits) -> OutboxMessage {
        OutboxMessage(id: id, text: "words \(id)", written: now.addingTimeInterval(-minutes * 60), state: state)
    }

    private func box(_ messages: [OutboxMessage], _ situation: OutboxSituation, editing: String? = nil) -> AgentOutbox {
        AgentOutbox(messages, situation: situation, computer: "Work Mac", editing: editing, now: now)
    }

    private let online = OutboxSituation(link: .online)

    private func lines(_ box: AgentOutbox) -> [String?] { box.waiting.map { $0.line?.text } }

    // MARK: - The table

    /// Catches a wrong line, and one line under each message in place of one for all.
    func testWithoutAConnectionOneLineSpeaksForAll() {
        XCTAssertEqual(lines(box([message("a")], .away)), ["Goes when Work Mac is connected. Keep Sheepdog open."])
        let two = box([message("a"), message("b")], .away)
        XCTAssertEqual(lines(two), [nil, "2 messages go when Work Mac is connected. Keep Sheepdog open."])
        XCTAssertEqual(two.waiting.map(\.last), [[.edit, .delete], [.edit, .delete]])
        XCTAssertEqual(two.waiting.flatMap(\.above), [])
    }

    /// Catches a promise that an old message goes by itself.
    func testOneOldMessageOfflineChangesTheLineForAll() {
        XCTAssertEqual(lines(box([message("a", minutes: 11), message("b")], .away)),
                       [nil, "Not sent. Sheepdog asks you when Work Mac is connected."])
    }

    func testAComputerThatIsNotVerifiedOrTooOldPromisesNothing() {
        XCTAssertEqual(lines(box([message("a")], OutboxSituation(link: .shut))), ["Not sent."])
    }

    /// Catches a message typed into a question, or before the held one.
    func testItGoesAfterTheAnswerAndAfterTheHeldOne() {
        let asked = box([message("a")], OutboxSituation(link: .online, asks: true))
        XCTAssertEqual(lines(asked), ["Goes after your answer."])
        XCTAssertNil(asked.next)
        let held = box([message("a")], OutboxSituation(link: .online, holds: true))
        XCTAssertEqual(lines(held), ["Goes when the agent is done."])
        XCTAssertNil(held.next)
    }

    /// Catches an old message that goes without a tap, and two that ask at the same time.
    func testAnOldOneAsksAndTheNextWaitsForIt() {
        let two = box([message("a", minutes: 25), message("b", minutes: 12)], online)
        XCTAssertEqual(lines(two), ["Written 25 min ago. Send it now?", "Goes after the one above."])
        XCTAssertEqual(two.waiting.map(\.above), [[.send], []])
        XCTAssertEqual(two.waiting.map(\.last), [[.edit, .delete], [.edit, .delete]])
        XCTAssertNil(two.next)
    }

    func testNineMinutesGoElevenAsk() {
        XCTAssertEqual(box([message("a", minutes: 9)], online).next?.id, "a")
        XCTAssertNil(box([message("a", minutes: 11)], online).next)
    }

    /// Catches a clock set back that makes an old message look new.
    func testAMessageFromTheFutureAsks() {
        let box = box([message("a", minutes: -5)], online)
        XCTAssertNil(box.next)
        XCTAssertEqual(box.waiting.map(\.above), [[.send]])
    }

    /// Catches Edit on a message that may have arrived, and a later message that overtakes it.
    func testNoReplyOffersSendAgainAndDelete() {
        let box = box([message("a", .unsure), message("b")], online)
        XCTAssertEqual(lines(box), ["This may have arrived. Look in the chat first.", "Goes after the one above."])
        XCTAssertEqual(box.waiting[0].above, [.sendAgain])
        XCTAssertEqual(box.waiting[0].last, [.delete])
        XCTAssertNil(box.next)
    }

    /// Catches the way to the terminal where there is nothing to see, and the lost sentence of the computer.
    func testARefusalSaysWhyAndOffersTheTerminalOnlyAtAPromptNobodyCanReadHere() {
        let refused = message("a", .refused(why: "payments is waiting at a prompt.", status: 409))
        let there = box([refused], OutboxSituation(link: .online, atUnreadPrompt: true))
        XCTAssertEqual(lines(there), ["Not sent. payments is waiting at a prompt."])
        XCTAssertEqual(there.waiting[0].above, [.terminal, .tryAgain])
        XCTAssertEqual(box([refused], online).waiting[0].above, [.tryAgain])
        XCTAssertEqual(there.waiting[0].last, [.edit, .delete])
    }

    /// Catches a message for an agent that is gone sent to the one after it in its pane.
    func testAClosedAgentsMessagesCanOnlyBeCopiedOrDeleted() {
        let gone = box([message("a", minutes: 25)], OutboxSituation(link: .online, isHere: false))
        XCTAssertEqual(lines(gone), ["This agent closed."])
        XCTAssertEqual(gone.waiting[0].last, [.copy, .delete])
        XCTAssertEqual(gone.waiting[0].above, [])
        XCTAssertNil(gone.next)
        let replaced = AgentOutbox([message("b")], closed: [message("a")], situation: online, computer: "Work Mac", now: now)
        XCTAssertEqual(lines(replaced), ["This agent closed.", "Sending…"])
        XCTAssertEqual(replaced.next?.id, "b")
    }

    func testAMessageOnItsWayHasNoButtons() {
        let box = box([message("a", .going), message("b")], online)
        XCTAssertEqual(lines(box), [nil, "Sending…"])
        XCTAssertEqual(box.waiting.flatMap { $0.above + $0.last }, [])
        XCTAssertNil(box.next, "one at a time")
    }

    /// Catches later messages that go while an earlier one is changed: out of order.
    func testWhileTheFirstIsEditedTheOthersWait() {
        let box = box([message("a"), message("b"), message("c")], online, editing: "a")
        XCTAssertEqual(lines(box), [nil, nil, "Goes after the one above."])
        XCTAssertEqual(box.waiting[0].last, [], "no line and no buttons")
        XCTAssertNil(box.next)
    }

    /// Without a connection a tap could only fail.
    func testWhatSendsIsOffWithoutAConnection() {
        XCTAssertFalse(box([message("a", .unsure)], .away).waiting[0].canSend)
        XCTAssertTrue(box([message("a", .unsure)], online).waiting[0].canSend)
    }

    /// Rule 1.5: Delete is always the outermost, and nothing that sends is ever in its row.
    func testDeleteIsLastInEveryStateAndNothingInItsRowSends() {
        let states: [OutboxMessage.State] = [.waits, .unsure, .refused(why: "No.", status: 409)]
        let situations = [.away, online, OutboxSituation(link: .shut), OutboxSituation(link: .online, isHere: false),
                          OutboxSituation(link: .online, asks: true), OutboxSituation(link: .online, atUnreadPrompt: true),
                          OutboxSituation(link: .online, holds: true)]
        for state in states {
            for situation in situations {
                let row = box([message("a", minutes: 25, state)], situation).waiting[0]
                XCTAssertEqual(row.last.last, .delete, "\(state) \(situation)")
                XCTAssertTrue(Set(row.last.map(\.rawValue)).isSubset(of: ["edit", "copy", "delete"]), "\(state) \(situation)")
                XCTAssertFalse(row.above.contains(.delete) || row.above.contains(.edit), "\(state) \(situation)")
            }
        }
    }

    /// Catches a command or a picture that waits, and a path or a fraction taken for a command.
    func testCommandsAndPicturesCannotWait() {
        XCTAssertEqual(OutboxNeeds(" /compact"), .command)
        XCTAssertEqual(OutboxNeeds("/model opus"), .command)
        XCTAssertEqual(OutboxNeeds("Look at /data/attachments/w1/a.png please"), .picture)
        XCTAssertNil(OutboxNeeds("/Users/me/notes.txt is empty"))
        XCTAssertNil(OutboxNeeds("Use 1/2 of it"))
    }

    func testWhatIsRead() {
        XCTAssertEqual(box([message("a")], .away).waiting[0].spoken,
                       "You, not sent yet: words a Goes when Work Mac is connected. Keep Sheepdog open.")
    }

    /// As the daemon sends it: a question on the list, one that cannot be read, and an answer on its way.
    func testTheAgentAsAFreshAnswerDescribesIt() throws {
        func agent(_ more: String) throws -> Agent {
            try DaemonClient.decoder.decode(Agent.self, from: Data(#"{"pane_id":"p","alias":"a","first_seen":"2026-10-21T09:00:00.123456Z",\#(more)}"#.utf8))
        }
        let blocked = try agent(#""state":"blocked""#)
        let place = OutboxPlace(computer: "c", agent: blocked)
        let question = PendingAction(id: "q", paneID: "p", kind: "answer_prompt", options: [PendingOption(index: 1, label: "Yes")])
        XCTAssertTrue(OutboxSituation(place, agents: [blocked], questions: [question]).asks)
        let unread = OutboxSituation(place, agents: [blocked], questions: [])
        XCTAssertFalse(unread.asks)
        XCTAssertTrue(unread.atUnreadPrompt)
        XCTAssertTrue(OutboxSituation(place, agents: [try agent(#""state":"blocked","last_block":{"answered":true}"#)], questions: []).asks)
        // As the daemon sends it at a screen it cannot read, after an earlier answer: a message would wait for good.
        let screen = OutboxSituation(place, agents: [try agent(#""state":"blocked","last_block":{"question":"","answered":true,"unread":true}"#)], questions: [])
        XCTAssertFalse(screen.asks)
        XCTAssertTrue(screen.atUnreadPrompt)
        XCTAssertTrue(OutboxSituation(place, agents: [try agent(#""state":"working","held_message":{"id":"h","text":"t","line":"l"}"#)], questions: []).holds)
        XCTAssertFalse(OutboxSituation(place, agents: [], questions: []).isHere)
    }

    // MARK: - Rule 1.5: no button turns into another under a finger

    /// Offline, finger down on Delete; the connection comes back and the message is old; lift: nothing.
    func testAFingerThatWasDownWhenTheButtonsChangedDoesNothing() {
        var touch = OutboxTouch()
        let old = [message("a", minutes: 25)]
        let before = box(old, .away).mark, after = box(old, online).mark
        XCTAssertNotEqual(before, after)
        touch.change(to: before)
        touch.drew(before, at: now)
        touch.down(at: now.addingTimeInterval(5))
        touch.change(to: after)
        touch.drew(after, at: now.addingTimeInterval(5.1))
        touch.up(at: now.addingTimeInterval(9))
        XCTAssertFalse(touch.takes(at: now.addingTimeInterval(9)), "however long the finger stayed")
        XCTAssertFalse(touch.takes(at: now.addingTimeInterval(9.2)), "a button can tell after the finger left")
        // The next touch is a new one.
        touch.down(at: now.addingTimeInterval(10))
        touch.up(at: now.addingTimeInterval(10.1))
        XCTAssertTrue(touch.takes(at: now.addingTimeInterval(10.1)))
    }

    func testATapCountsOnlyHalfASecondAfterTheChangeIsDrawn() {
        let mark = SettleMark(id: "a")
        for (after, counts) in [(0.0, false), (0.1, false), (0.4, false), (0.6, true)] {
            var touch = OutboxTouch()
            touch.change(to: mark)
            touch.down(at: now)
            XCTAssertFalse(touch.takes(at: now.addingTimeInterval(3)), "not drawn yet")
            touch.drew(mark, at: now)
            touch.down(at: now.addingTimeInterval(after))
            touch.up(at: now.addingTimeInterval(after + 0.05))
            XCTAssertEqual(touch.takes(at: now.addingTimeInterval(after + 0.05)), counts, "\(after) s")
            // Pressed in the dead time and lifted long after it: still nothing.
            touch.down(at: now.addingTimeInterval(after))
            touch.up(at: now.addingTimeInterval(after + 2))
            XCTAssertEqual(touch.takes(at: now.addingTimeInterval(after + 2)), counts, "\(after) s, held")
        }
    }

    /// VoiceOver presses without a finger.
    func testAPressWithoutAFingerWaitsToo() {
        var touch = OutboxTouch()
        let mark = SettleMark(id: "a")
        touch.change(to: mark)
        touch.drew(mark, at: now)
        XCTAssertFalse(touch.takes(at: now.addingTimeInterval(0.4)))
        XCTAssertTrue(touch.takes(at: now.addingTimeInterval(0.6)))
    }

    /// Catches buttons that are dead once a minute, because a line counts the minutes.
    func testAMinuteThatPassesIsNoChange() {
        var box = box([message("a", minutes: 25)], online)
        let mark = box.mark
        box.now = now.addingTimeInterval(60)
        XCTAssertEqual(lines(box), ["Written 26 min ago. Send it now?"])
        XCTAssertEqual(box.mark, mark)
    }

    /// Every change of a state, a button or the number of messages starts the half second again.
    func testEachChangeIsAnotherMark() {
        let boxes = [box([message("a")], .away), box([message("a"), message("b")], .away), box([message("a")], online),
                     box([message("a", .unsure)], .away), box([message("a", .unsure)], online),
                     box([message("a")], .away, editing: "a"), box([], .away)]
        XCTAssertEqual(Set(boxes.map(\.mark)).count, boxes.count)
    }
}
