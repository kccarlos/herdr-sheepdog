import XCTest
@testable import SheepdogKit

/// When a waiting message goes, and that it never goes twice (`AgentOutboxes`).
@MainActor
final class AgentOutboxesTests: XCTestCase {
    /// A disk in memory that can be full, or locked.
    private final class FakeDisk {
        var data: Data?
        var isFull = false
        var isLocked = false
        struct Failed: Error {}

        var disk: AgentOutboxes.Disk {
            .init(read: { if self.isLocked { throw Failed() }; return self.data },
                  write: { if self.isFull || self.isLocked { throw Failed() }; self.data = $0 })
        }
    }

    private var time = Date(timeIntervalSince1970: 1_800_000_000)
    private var disk = FakeDisk()
    private var sent: [String] = []
    private var keys: [String] = []
    private var failure: Error?
    private var chatHasIt = false
    /// Happens while the chat is read, before the message goes.
    private var meanwhile: (@MainActor () -> Void)?
    /// What the disk said when the request went out.
    private var onDisk: [String] = []

    override func setUp() async throws {
        disk = FakeDisk()
        (sent, keys, onDisk, failure, chatHasIt, meanwhile) = ([], [], [], nil, false, nil)
        time = Date(timeIntervalSince1970: 1_800_000_000)
    }

    private func agent(_ pane: String = "p1", firstSeen: TimeInterval = 1, state: Agent.State = .idle, held: Bool = false) -> Agent {
        var agent = Agent(paneID: pane, alias: pane, state: state)
        agent.firstSeen = Date(timeIntervalSince1970: firstSeen)
        if held { agent.heldMessage = HeldMessage(id: "h", text: "first this", line: "Goes when the agent is done.") }
        return agent
    }

    private func place(_ agent: Agent, _ computer: String = "work") -> OutboxPlace { OutboxPlace(computer: computer, agent: agent) }

    private func make() -> AgentOutboxes {
        let boxes = AgentOutboxes(disk: disk.disk, now: { self.time })
        boxes.courier = OutboxCourier(
            lastLine: { _ in
                self.meanwhile?()
                return 7
            },
            send: { _, message in
                self.sent.append(message.text)
                self.keys.append(message.id)
                self.onDisk.append(String(decoding: self.disk.data ?? Data(), as: UTF8.self))
                if let failure = self.failure { throw failure }
            },
            hasArrived: { _, _, _ in self.chatHasIt }
        )
        return boxes
    }

    private func connect(_ boxes: AgentOutboxes, _ agents: [Agent], questions: [PendingAction] = [], _ computer: String = "work") async {
        boxes.answered(computer, agents: agents, questions: questions)
        boxes.link(computer, is: .online)
        await boxes.settled()
    }

    private func lines(_ boxes: AgentOutboxes, _ agent: Agent) -> [String?] {
        boxes.outbox(at: place(agent), computer: "Work Mac").waiting.map { $0.line?.text }
    }

    private let question = PendingAction(id: "q", paneID: "p1", kind: "answer_prompt", options: [PendingOption(index: 1, label: "Yes")])

    /// Catches messages lost, doubled or out of order.
    func testTwoWrittenOfflineGoOnceEachAndInOrder() async throws {
        let boxes = make(), api = agent()
        try boxes.add("one", to: place(api))
        try boxes.add("two", to: place(api))
        await boxes.settled()
        XCTAssertEqual(sent, [], "not connected")
        await connect(boxes, [api])
        XCTAssertEqual(sent, ["one", "two"])
        XCTAssertEqual(Set(keys).count, 2)
        XCTAssertTrue(boxes.isEmpty)
        XCTAssertNil(disk.data, "nothing of it stays on the phone")
        await connect(boxes, [api])
        XCTAssertEqual(sent, ["one", "two"])
    }

    /// Catches a message that is newer than the lines' own clock, and is said to be too old to go.
    func testAMessageWrittenSecondsAfterAnotherIsNotOld() async throws {
        let boxes = make(), api = agent(), goes = "2 messages go when Work Mac is connected. Keep Sheepdog open."
        try boxes.add("one", to: place(api))
        time += 3
        try boxes.add("two", to: place(api))
        XCTAssertEqual(lines(boxes, api), [nil, goes])
        time += 3
        let two = try XCTUnwrap(boxes.outbox(at: place(api), computer: "Work Mac").messages.last)
        XCTAssertEqual(boxes.edit(two.id), "two")
        try boxes.finishEdit("two, please", at: place(api))
        XCTAssertEqual(lines(boxes, api), [nil, goes])
    }

    /// Catches a message that goes on what the phone knew before the break.
    func testNothingGoesBeforeAFreshAnswer() async throws {
        let boxes = make(), api = agent()
        await connect(boxes, [api])
        boxes.link("work", is: .away)
        try boxes.add("one", to: place(api))
        boxes.link("work", is: .online)
        await boxes.settled()
        XCTAssertEqual(sent, [])
        boxes.answered("work", agents: [api], questions: [question])
        await boxes.settled()
        XCTAssertEqual(sent, [], "it asks something by now")
        XCTAssertEqual(lines(boxes, api), ["Goes after your answer."])
        boxes.answered("work", agents: [api], questions: [])
        await boxes.settled()
        XCTAssertEqual(sent, ["one"])
    }

    func testNothingGoesWhileTheAppIsClosed() async throws {
        let boxes = make(), api = agent()
        try boxes.add("one", to: place(api))
        boxes.open(false)
        await connect(boxes, [api])
        XCTAssertEqual(sent, [])
        // Back on the screen, what was heard meanwhile is not fresh.
        boxes.open(false)
        boxes.open(true)
        await boxes.settled()
        XCTAssertEqual(sent, [])
        await connect(boxes, [api])
        XCTAssertEqual(sent, ["one"])
    }

    /// Catches a message sent late without a tap, and one tap that sends two.
    func testAnOldMessageNeedsATapAndOneTapIsForOne() async throws {
        let boxes = make(), api = agent()
        try boxes.add("one", to: place(api))
        try boxes.add("two", to: place(api))
        time += 11 * 60
        await connect(boxes, [api])
        XCTAssertEqual(sent, [])
        let first = boxes.outbox(at: place(api), computer: "").messages[0].id
        boxes.send(first)
        await boxes.settled()
        XCTAssertEqual(sent, ["one"])
        XCTAssertEqual(keys, [first])
        XCTAssertEqual(lines(boxes, api), ["Written 11 min ago. Send it now?"])
    }

    /// It waited for an answer past its ten minutes.
    func testAMessageThatGetsTooOldBehindAQuestionAsks() async throws {
        let boxes = make(), api = agent()
        try boxes.add("one", to: place(api))
        await connect(boxes, [api], questions: [question])
        time += 11 * 60
        await connect(boxes, [api])
        XCTAssertEqual(sent, [])
        XCTAssertEqual(lines(boxes, api), ["Written 11 min ago. Send it now?"])
    }

    /// Catches a clock that is set back and makes an old message young again, also an app start later.
    func testAClockSetBackAsks() async throws {
        let api = agent()
        do {
            let boxes = make()
            try boxes.add("one", to: place(api))
            time += 8 * 60
            boxes.tick()
            time -= 5 * 60
            await connect(boxes, [api])
            XCTAssertEqual(sent, [], "three minutes by the clock, but it went back")
        }
        time += 60
        let again = make()
        await connect(again, [api])
        XCTAssertEqual(sent, [])
    }

    /// Catches the request that leaves before the disk knows, so that a start of the app sends it again.
    func testItIsGoingOnTheDiskBeforeTheRequest() async throws {
        let boxes = make(), api = agent()
        try boxes.add("one", to: place(api))
        await connect(boxes, [api])
        XCTAssertEqual(onDisk.count, 1)
        XCTAssertTrue(onDisk[0].contains("going"), onDisk[0])
    }

    /// The app ends between the request and the reply.
    func testAnAppThatEndedMeanwhileDoesNotSendAgain() async throws {
        let api = agent()
        let boxes = make()
        try boxes.add("one", to: place(api))
        let asleep = expectation(description: "the request is out")
        boxes.courier?.send = { _, message in
            self.sent.append(message.text)
            asleep.fulfill()
            // No reply ever comes.
            for await _ in AsyncStream(Void.self, { _ in }) {}
        }
        boxes.answered("work", agents: [api], questions: [])
        boxes.link("work", is: .online)
        await fulfillment(of: [asleep], timeout: 5)
        let next = make()
        await connect(next, [api])
        XCTAssertEqual(sent, ["one"])
        XCTAssertEqual(lines(next, api), ["This may have arrived. Look in the chat first."])
    }

    /// Catches a message that goes although the phone could not write that it goes.
    func testWhatCannotBeWrittenDoesNotGo() async throws {
        let boxes = make(), api = agent()
        try boxes.add("one", to: place(api))
        disk.isFull = true
        await connect(boxes, [api])
        XCTAssertEqual(sent, [])
        XCTAssertThrowsError(try boxes.add("two", to: place(api))) { XCTAssertEqual($0 as? AgentOutboxes.Refusal, .notKept) }
        XCTAssertEqual(boxes.outbox(at: place(api), computer: "").messages.map(\.text), ["one"])
        disk.isFull = false
        await connect(boxes, [api])
        XCTAssertEqual(sent, ["one"])
    }

    /// Catches a locked phone whose file is taken for empty and written over.
    func testALockedFileIsNotWrittenOver() async throws {
        let api = agent()
        try make().add("one", to: place(api))
        disk.isLocked = true
        let boxes = make()
        XCTAssertThrowsError(try boxes.add("two", to: place(api)))
        disk.isLocked = false
        boxes.open(true)
        XCTAssertEqual(boxes.outbox(at: place(api), computer: "").messages.map(\.text), ["one"])
    }

    /// Rule 1.9: no reply. The chat is read once; then the user decides, and the key stays.
    func testNoReplyIsNeverFollowedByASecondTry() async throws {
        let boxes = make(), api = agent()
        failure = DaemonError.timedOut(endpoint: "work")
        try boxes.add("one", to: place(api))
        try boxes.add("two", to: place(api))
        await connect(boxes, [api])
        boxes.link("work", is: .away)
        await connect(boxes, [api])
        XCTAssertEqual(sent, ["one"])
        XCTAssertEqual(lines(boxes, api), ["This may have arrived. Look in the chat first.", "Goes after the one above."])
        failure = nil
        let id = boxes.outbox(at: place(api), computer: "").messages[0].id
        boxes.send(id)
        await boxes.settled()
        XCTAssertEqual(sent, ["one", "one", "two"])
        XCTAssertEqual(Array(keys.prefix(2)), [id, id], "the same key for Send again")
    }

    func testWordsFoundInTheChatHaveArrived() async throws {
        let boxes = make(), api = agent()
        failure = DaemonError.unreachable(endpoint: "work", detail: "")
        chatHasIt = true
        try boxes.add("one", to: place(api))
        await connect(boxes, [api])
        XCTAssertEqual(sent, ["one"])
        XCTAssertTrue(boxes.isEmpty)
    }

    /// Catches a refusal that is tried again by itself, and Edit that keeps the old key.
    func testARefusedMessageWaitsForTheUserAndEditMakesItAnother() async throws {
        let boxes = make(), api = agent()
        failure = DaemonError.rejected(status: 409, message: "api is waiting at a prompt.")
        try boxes.add("one", to: place(api))
        await connect(boxes, [api])
        await connect(boxes, [api])
        XCTAssertEqual(sent, ["one"])
        XCTAssertEqual(lines(boxes, api), ["Not sent. api is waiting at a prompt."])
        let id = boxes.outbox(at: place(api), computer: "").messages[0].id
        boxes.send(id)
        await boxes.settled()
        XCTAssertEqual(keys.count, 2)
        XCTAssertNotEqual(keys[1], id, "the computer would only repeat its refusal")
        failure = nil
        XCTAssertEqual(boxes.edit(keys[1]), "one")
        try boxes.finishEdit("one, please", at: place(api))
        await boxes.settled()
        XCTAssertEqual(sent.last, "one, please")
        XCTAssertEqual(Set(keys).count, 3)
    }

    /// S1. Catches words typed to another agent, at a question or from a closed app: reading the chat before
    /// they go takes up to 3 s.
    func testWhatChangesWhileTheChatIsReadStopsTheMessage() async throws {
        let api = agent(), other = agent(firstSeen: 2)
        let changes: [(String, @MainActor (AgentOutboxes) -> Void)] = [
            ("another agent", { $0.answered("work", agents: [other], questions: []) }),
            ("a question", { [question] in $0.answered("work", agents: [api], questions: [question]) }),
            ("a held message", { [self] in $0.answered("work", agents: [agent(held: true)], questions: []) }),
            ("the connection", { $0.link("work", is: .away) }),
            ("the app", { $0.open(false) }),
        ]
        for (what, change) in changes {
            let boxes = make()
            meanwhile = { change(boxes) }
            try boxes.add("one", to: place(api))
            await connect(boxes, [api])
            XCTAssertEqual(sent, [], what)
            XCTAssertEqual(boxes.outbox(at: place(api), computer: "").messages.map(\.state), [.waits], what)
            disk.data = nil
        }
    }

    /// Catches a tapped message that goes to another agent, and one that may have arrived and then goes by
    /// itself because its tap came to nothing.
    func testATapThatCameToNothingLeavesTheMessageAsItWas() async throws {
        let boxes = make(), api = agent()
        failure = DaemonError.rejected(status: 502, message: "herdr: request written, no reply")
        try boxes.add("one", to: place(api))
        await connect(boxes, [api])
        XCTAssertEqual(lines(boxes, api), ["This may have arrived. Look in the chat first."], "a 5xx is no refusal")
        let id = boxes.outbox(at: place(api), computer: "").messages[0].id
        failure = nil
        meanwhile = { [self] in boxes.answered("work", agents: [agent(firstSeen: 2)], questions: []) }
        boxes.send(id)
        await boxes.settled()
        meanwhile = nil
        await connect(boxes, [api])
        XCTAssertEqual(sent, ["one"])
        XCTAssertEqual(boxes.outbox(at: place(api), computer: "").messages.map(\.state), [.unsure])
    }

    /// Catches a command that waits after all, by way of Edit, and words for whoever is in the pane.
    func testACommandAndAnAgentNobodyCanTellApartDoNotWait() throws {
        let boxes = make(), api = agent(), at = place(api)
        try boxes.add("one", to: at)
        let id = boxes.outbox(at: at, computer: "").messages[0].id
        XCTAssertEqual(boxes.edit(id), "one")
        for words in ["/compact", "look at /x/attachments/p/a.png"] {
            XCTAssertThrowsError(try boxes.finishEdit(words, at: at)) { XCTAssertEqual($0 as? AgentOutboxes.Refusal, OutboxNeeds(words).map { AgentOutboxes.Refusal.needs($0) }) }
        }
        XCTAssertTrue(boxes.isEditing(at: at))
        boxes.cancelEdit(at: at)
        XCTAssertThrowsError(try boxes.add("/compact", to: at))
        XCTAssertThrowsError(try boxes.add("two", to: OutboxPlace(computer: "work", paneID: "p1", firstSeen: nil)))
        XCTAssertEqual(boxes.outbox(at: at, computer: "").messages.map(\.text), ["one"])
    }

    /// Catches a phone that sends as fast as it can while every try ends before it leaves the phone.
    func testATryThatNeverLeftThePhoneWaitsForTheNextAnswer() async throws {
        let boxes = make(), api = agent()
        failure = DaemonError.untrusted(endpoint: "work")
        try boxes.add("one", to: place(api))
        await connect(boxes, [api])
        XCTAssertEqual(sent, ["one"])
        XCTAssertEqual(boxes.outbox(at: place(api), computer: "").messages.map(\.state), [.waits])
    }

    /// The first of three is changed: it keeps its place, its ten minutes start anew, and nobody overtakes it.
    func testEditOfTheFirstOfThree() async throws {
        let boxes = make(), api = agent()
        for words in ["one", "two", "three"] { try boxes.add(words, to: place(api)) }
        XCTAssertEqual(boxes.edit(boxes.outbox(at: place(api), computer: "").messages[0].id), "one")
        time += 9 * 60
        await connect(boxes, [api])
        XCTAssertEqual(sent, [])
        try boxes.finishEdit("ONE", at: place(api))
        time += 30
        await boxes.settled()
        XCTAssertEqual(sent, ["ONE", "two", "three"])
    }

    func testAnEditThatIsLeftChangesNothing() async throws {
        let boxes = make(), api = agent()
        try boxes.add("one", to: place(api))
        let before = boxes.outbox(at: place(api), computer: "").messages
        _ = boxes.edit(before[0].id)
        boxes.cancelEdit(at: place(api))
        XCTAssertEqual(boxes.outbox(at: place(api), computer: "").messages, before)
    }

    /// Catches a message that reaches the next agent in the same pane, and one removed silently.
    func testALaterAgentInThePaneDoesNotGetIt() async throws {
        let boxes = make(), first = agent(), later = agent(firstSeen: 2)
        try boxes.add("for the first", to: place(first))
        await connect(boxes, [later])
        XCTAssertEqual(sent, [])
        XCTAssertEqual(lines(boxes, later), ["This agent closed."])
        XCTAssertEqual(lines(boxes, first), ["This agent closed."])
        try boxes.add("for the later", to: place(later))
        await boxes.settled()
        XCTAssertEqual(sent, ["for the later"])
    }

    func testAHeldMessageGoesFirst() async throws {
        let boxes = make(), api = agent(state: .working, held: true)
        try boxes.add("one", to: place(api))
        await connect(boxes, [api])
        XCTAssertEqual(sent, [])
        XCTAssertEqual(lines(boxes, api), ["Goes when the agent is done."])
        await connect(boxes, [agent(state: .working)])
        XCTAssertEqual(sent, ["one"])
    }

    /// Agents do not wait for each other.
    func testOneAgentsQuestionDoesNotHoldTheOthers() async throws {
        let boxes = make(), one = agent(), two = agent("p2")
        try boxes.add("one", to: place(one))
        try boxes.add("two", to: place(two))
        await connect(boxes, [one, two], questions: [question])
        XCTAssertEqual(sent, ["two"])
    }

    func testARemovedComputerLeavesNothing() async throws {
        let boxes = make(), api = agent()
        try boxes.add("one", to: place(api))
        boxes.forget(computer: "work")
        XCTAssertNil(disk.data)
        XCTAssertTrue(boxes.isEmpty)
        // Removed while the file was locked.
        try boxes.add("two", to: place(api))
        disk.isLocked = true
        let locked = make()
        locked.forget(computer: "work")
        disk.isLocked = false
        locked.open(true)
        XCTAssertNil(disk.data)
    }

    func testTwentyWaitForOneAgentAtMost() throws {
        let boxes = make(), api = agent()
        for n in 1 ... 20 { try boxes.add("\(n)", to: place(api)) }
        XCTAssertTrue(boxes.outbox(at: place(api), computer: "").isFull)
        XCTAssertThrowsError(try boxes.add("21", to: place(api))) { XCTAssertEqual($0 as? AgentOutboxes.Refusal, .full) }
        XCTAssertNoThrow(try boxes.add("1", to: place(agent("p2"))))
    }

    /// Catches a deleted message that is back at the next start, and then goes.
    func testAMessageThatCannotBeDeletedOnTheDiskStays() throws {
        let boxes = make(), api = agent()
        try boxes.add("one", to: place(api))
        let id = boxes.outbox(at: place(api), computer: "").messages[0].id
        disk.isFull = true
        XCTAssertFalse(boxes.delete(id))
        XCTAssertFalse(boxes.isEmpty)
        disk.isFull = false
        XCTAssertTrue(boxes.delete(id))
        XCTAssertNil(disk.data)
    }
}

/// Rule 1.9 through the computer's own `ActionRunner`: one request, the message's id as the key.
@MainActor
final class AgentOutboxRunnerTests: XCTestCase {
    private var daemon: FakeActionDaemon!
    private var clock: ManualLinkClock!

    override func setUp() async throws {
        daemon = FakeActionDaemon()
        clock = ManualLinkClock()
    }

    private func make() -> (AgentOutboxes, ComputerModel) {
        let daemon = daemon!
        let connection = ComputerConnection(computerID: "work", address: "work", makeRequests: { daemon.makeRequests($0) })
        let model = ComputerModel(id: "work", name: "work", addresses: ["work"], certExpires: nil, connection: connection,
                                  scheduler: clock, demand: LinkDemand(isCurrent: true), random: LinkRandom(seed: 3))
        var hello = Hello(name: "sheepdog", version: "test", auth: "device", ws: "/ws", audio: .init(inHz: 16000, outHz: 24000, format: "pcm16le mono"))
        // It honours keys: the kind alone must keep the runner from trying again.
        hello.idempotencyKeys = true
        model.hello = hello
        let boxes = AgentOutboxes()
        boxes.courier = OutboxCourier(
            lastLine: { _ in nil },
            send: { place, message in
                let text = message.text
                _ = try await model.actions.run(ActionRunner.Key.waited(place.computer, place.paneID, message.id), .waited,
                                                as: FakeActionClient.self, idempotencyKey: message.id) { try await $0.say(text) }
            },
            hasArrived: { _, _, _ in false }
        )
        return (boxes, model)
    }

    /// The daemon types the message and is ended before its reply; it starts again and knows no keys.
    func testADaemonEndedBeforeItsReplyGetsExactlyOneRequest() async throws {
        let (boxes, model) = make()
        defer { model.stop() }
        let api = Agent(paneID: "p1", alias: "api", state: .idle, firstSeen: Date(timeIntervalSince1970: 1)), place = OutboxPlace(computer: "work", agent: api)
        boxes.answered("work", agents: [api], questions: [])
        boxes.link("work", is: .online)
        try boxes.add("one", to: place)
        let id = boxes.outbox(at: place, computer: "").messages[0].id
        await eventually("the request is out") { self.daemon.pending.count == 1 }
        // It is back at once: a second try would be answered, and seen here.
        daemon.hang = false
        daemon.resolve(with: .failure(DaemonError.unreachable(endpoint: "work", detail: "the connection was lost")))
        await boxes.settled()
        boxes.link("work", is: .away)
        boxes.answered("work", agents: [api], questions: [])
        boxes.link("work", is: .online)
        await boxes.settled()
        XCTAssertEqual(daemon.made.map(\.key), [id])
        XCTAssertEqual(daemon.effects, ["work:one"])
        XCTAssertEqual(model.actions.retries, 0)
        XCTAssertEqual(boxes.outbox(at: place, computer: "").messages.map(\.state), [.unsure])
    }

    /// No reply within 5 s: the same.
    func testNoReplyWithinFiveSecondsIsOneRequest() async throws {
        let (boxes, model) = make()
        defer { model.stop() }
        let api = Agent(paneID: "p1", alias: "api", state: .idle, firstSeen: Date(timeIntervalSince1970: 1)), place = OutboxPlace(computer: "work", agent: api)
        boxes.answered("work", agents: [api], questions: [])
        boxes.link("work", is: .online)
        try boxes.add("one", to: place)
        await eventually("the request is out") { self.daemon.pending.count == 1 }
        daemon.hang = false
        clock.advance(5)
        await boxes.settled()
        XCTAssertEqual(daemon.made.count, 1)
        XCTAssertEqual(boxes.outbox(at: place, computer: "").messages.map(\.state), [.unsure])
    }

    /// Catches a runner key without the message's id: the second would join the first and count as sent.
    func testTwoMessagesInARowBothArrive() async throws {
        daemon.hang = false
        let (boxes, model) = make()
        defer { model.stop() }
        let api = Agent(paneID: "p1", alias: "api", state: .idle, firstSeen: Date(timeIntervalSince1970: 1)), place = OutboxPlace(computer: "work", agent: api)
        try boxes.add("one", to: place)
        try boxes.add("two", to: place)
        boxes.answered("work", agents: [api], questions: [])
        boxes.link("work", is: .online)
        await boxes.settled()
        XCTAssertEqual(daemon.effects, ["work:one", "work:two"])
        XCTAssertNotEqual(ActionRunner.Key.waited("work", "p1", "a"), ActionRunner.Key.waited("work", "p1", "b"))
    }
}
