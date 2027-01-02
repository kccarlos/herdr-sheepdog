import SheepdogKit
import XCTest

/// The line after an answer: who is next, over all computers.
final class AfterAnswerTests: XCTestCase {
    private func q(_ name: String, minute: Int?, factory: FactoryAskMeta? = nil) -> PendingAction {
        PendingAction(id: "q-" + name, paneID: "p-" + name, kind: "answer_prompt", options: [PendingOption(index: 1, label: "Yes")],
                      agent: name, createdAt: minute.map { Date(timeIntervalSince1970: Double($0) * 60) }, factory: factory)
    }

    private func agent(_ name: String) -> Agent { Agent(paneID: "p-" + name, alias: name, state: .blocked) }

    private func computer(_ id: String, current: Bool = false, reachability: Reachability = .online, agents: [Agent]? = nil, _ questions: [PendingAction]) -> ComputerSnapshot {
        ComputerSnapshot(id: id, name: id == "work" ? "Work Mac" : "Home Mac", isCurrent: current, reachability: reachability,
                         agents: agents ?? ["pay", "shop", "blog", "docs"].map { self.agent($0) }, questions: questions)
    }

    private func key(_ computer: String, _ name: String) -> WaitingQuestion.Key { .init(computerID: computer, questionID: "q-" + name) }

    private let onPay = AfterAnswer.Place.agent(paneID: "p-pay", computerID: "work")

    private func answered(at place: AfterAnswer.Place? = nil, label: String = "Yes") -> AfterAnswer {
        AfterAnswer(place: place ?? onPay, question: key("work", "pay"), option: PendingOption(index: 1, label: label))
    }

    /// The cards put the current computer's questions first; the next agent, the arrow and the voice
    /// went by age, so they named different agents.
    func testOneOrderOldestFirstOverTwoComputers() {
        let work = [q("shop", minute: 2), q("docs", minute: 5)], home = [q("blog", minute: 1)]
        let remote = home.map { RemoteQuestion(computerID: "home", computerName: "Home Mac", place: "", pending: $0).namespaced }
        let cards = QuestionOrder.oldestFirst(work + remote) { $0.createdAt }.compactMap(\.agent)
        let next = QuestionOrder.waiting(on: [computer("work", current: true, work), computer("home", home)]).map(\.name)
        XCTAssertEqual(next, ["blog", "shop", "docs"])
        XCTAssertEqual(cards, next, "the cards, their count and the next one name the same agent")
    }

    func testPutOffFactoryAndProjectQuestionsAreNotNext() throws {
        var off = agent("shop"), thread = agent("blog"), again = agent("docs")
        off.attention = AgentAttention(group: .needsYou, later: LaterMark(pendingID: "q-shop", until: .distantFuture))
        thread.project = ProjectTag(id: "p", role: "thread")
        again.attention = AgentAttention(group: .needsYou, later: LaterMark(pendingID: "q-before", until: .distantFuture))
        let ask = try DaemonClient.decoder.decode(PendingAction.self, from: Data(#"{"id":"fask-1","pane_id":"p-pay","kind":"answer_prompt","options":[{"index":1,"label":"Yes"}],"factory":{"project":"shop","ask_id":"1","kind":"release"}}"#.utf8))
        let list = [ask, q("shop", minute: 1), q("blog", minute: 2), q("docs", minute: 3)]
        XCTAssertEqual(QuestionOrder.waiting(on: [computer("work", agents: [agent("pay"), off, thread, again], list)]).map(\.name), ["docs"])
    }

    /// Regression: the card on an agent's page does not say that others wait, or its arrow leads to
    /// itself, to one that was put off, or stops at the last.
    func testTheCardSaysItsPlaceAndWhoIsNext() {
        var off = agent("docs")
        off.attention = AgentAttention(group: .needsYou, later: LaterMark(pendingID: "q-docs", until: .distantFuture))
        let work = computer("work", agents: [agent("pay"), agent("shop"), off], [q("pay", minute: 1), q("shop", minute: 3), q("docs", minute: 0)])
        let waiting = QuestionOrder.waiting(on: [work, computer("home", [q("blog", minute: 2)])])
        func queue(_ name: String, _ computer: String) -> [String]? {
            QuestionQueue(waiting, at: "p-" + name, on: computer).map { [$0.place, $0.next.name] }
        }
        XCTAssertEqual(queue("pay", "work"), ["1 of 3", "blog"])
        XCTAssertEqual(queue("blog", "home"), ["2 of 3", "shop"])
        XCTAssertEqual(queue("shop", "work"), ["3 of 3", "pay"], "after the last, the first")
        XCTAssertNil(queue("docs", "work"), "put off")
        XCTAssertNil(queue("pay", "home"), "the same pane on another computer")
        XCTAssertNil(QuestionQueue(Array(waiting.prefix(1)), at: "p-pay", on: "work"), "the only one")
    }

    func testTheLineNamesTheOldestAndHowManyWait() {
        var line = answered()
        XCTAssertTrue(line.follow([computer("work", [q("pay", minute: 0), q("shop", minute: 2)]), computer("home", [q("blog", minute: 1)])],
                                  answeredHere: [key("work", "pay")]))
        XCTAssertEqual(line.nextWords(current: "work"), "Next: blog · Home Mac", "another computer is named")
        XCTAssertEqual(line.waitingWords, "2 waiting")
        XCTAssertTrue(line.follow([computer("work", [q("shop", minute: 2)])], answeredHere: [key("work", "pay")]))
        XCTAssertEqual(line.nextWords(current: "home"), "Next: shop", "the page's own computer is not")
        XCTAssertNil(line.waitingWords, "only one waits")
    }

    func testTheWholeLabelStandsThere() {
        XCTAssertEqual(answered().chosen, "You chose Yes")
        XCTAssertEqual(answered(label: "Yes, and switch to accept edits").chosen, "You chose “Yes, and switch to accept edits”")
    }

    func testTheNextOneWasAnsweredElsewhere() {
        let all = [q("shop", minute: 1), q("blog", minute: 2)]
        func after(_ computers: [ComputerSnapshot], here: Set<WaitingQuestion.Key> = []) -> AfterAnswer {
            var line = answered()
            _ = line.follow([computer("work", all)], answeredHere: [])
            _ = line.follow(computers, answeredHere: here)
            return line
        }
        let left = [q("blog", minute: 2)]
        func shop(_ block: Agent.Block?) -> [Agent] { var a = agent("shop"); a.lastBlock = block; return [a, agent("blog")] }
        XCTAssertEqual(after([computer("work", agents: shop(.init(answered: true)), left)]).note, "shop was answered on another device.")
        XCTAssertNil(after([computer("work", agents: shop(.init(question: "Another?", answered: false)), left)]).note, "another question took its place")
        XCTAssertNil(after([computer("work", agents: shop(.init(answered: true, unread: true)), left)]).note, "a screen nobody can read")
        XCTAssertNil(after([computer("work", left)]).note, "not known")
        XCTAssertEqual(after([computer("work", left)]).next?.name, "blog", "it names the one after")
        XCTAssertNil(after([computer("work", agents: shop(.init(answered: true)), left)], here: [key("work", "shop")]).note, "answered on this phone")
        XCTAssertNil(after([computer("work", agents: [agent("blog")], left)]).note, "its agent ended")
        var spoken = agent("shop"), off = agent("shop")
        spoken.lastBlock = .init(answered: true, via: "voice")
        off.attention = AgentAttention(group: .needsYou, later: LaterMark(pendingID: "q-shop", until: .distantFuture))
        XCTAssertNil(after([computer("work", agents: [spoken, agent("blog")], left)]).note, "the user said it")
        XCTAssertNil(after([computer("work", agents: [off, agent("blog")], all)]).note, "put off")
    }

    func testTheAgentOfThePageAsksAgainAndItsCardTakesThePlace() {
        var page = answered(), conversation = answered(at: .conversation)
        var again = q("pay", minute: 9)
        again.id = "q-pay-2"
        let computers = [computer("work", [again])]
        XCTAssertFalse(page.follow(computers, answeredHere: [key("work", "pay")]))
        XCTAssertTrue(conversation.follow(computers, answeredHere: [key("work", "pay")]))
        XCTAssertEqual(conversation.next?.name, "pay")
    }

    /// The page said nothing while the line stood, though only the terminal could answer.
    func testTheAgentOfThePageStopsAtAScreenNobodyCanRead() {
        let t0 = Date(timeIntervalSince1970: 60)
        let asked = Agent.Block(question: "Edit?", seenAt: t0)
        func follows(_ blocks: [Agent.Block]) -> Bool {
            var line = AfterAnswer(place: onPay, question: key("work", "pay"), option: PendingOption(index: 1, label: "Yes"), block: asked)
            var stays = true
            for block in blocks {
                var pay = agent("pay")
                pay.lastBlock = block
                stays = line.follow([computer("work", agents: [pay, agent("shop")], [q("shop", minute: 1)])], answeredHere: [key("work", "pay")])
            }
            return stays
        }
        let done = Agent.Block(question: "Edit?", seenAt: t0, answered: true)
        XCTAssertTrue(follows([asked, done]), "the block just answered, also before the computer marks it")
        XCTAssertFalse(follows([Agent.Block(question: "Pick a file", seenAt: t0, unread: true)]))
        XCTAssertFalse(follows([done, asked]), "the same words again")
    }

    func testAComputerThatDoesNotAnswerIsNotNext() {
        let shop = [q("shop", minute: 2)], blog = [q("blog", minute: 1)]
        for lost in [Reachability.offline(since: nil), .connecting] {
            XCTAssertEqual(QuestionOrder.waiting(on: [computer("work", shop), computer("home", reachability: lost, blog)]).map(\.name), ["shop"])
        }
    }

    /// A tap meant for the agent that was named a moment ago must not open another one.
    func testAnotherNextOneSettlesAgain() {
        var line = answered()
        _ = line.follow([computer("work", [q("shop", minute: 1), q("blog", minute: 2)])], answeredHere: [])
        let first = line.mark
        _ = line.follow([computer("work", [q("blog", minute: 2)])], answeredHere: [])
        XCTAssertNotEqual(line.mark, first)
    }
}
