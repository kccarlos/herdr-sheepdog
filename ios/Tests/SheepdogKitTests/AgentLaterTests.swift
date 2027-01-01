import XCTest
@testable import SheepdogKit

/// Later and Put away (feature `agent-later`).
final class AgentLaterTests: XCTestCase {
    private let now = Date(timeIntervalSince1970: 1_800_000_000)

    private func agent(_ pane: String, later: LaterMark? = nil) -> Agent {
        var agent = Agent(paneID: pane, alias: pane, state: .blocked)
        agent.attention = AgentAttention(group: .needsYou, later: later)
        return agent
    }

    private func question(_ id: String, _ pane: String) -> PendingAction {
        PendingAction(id: id, paneID: pane, kind: "answer_prompt", options: [PendingOption(index: 1, label: "Yes", keys: ["1"]), PendingOption(index: 2, label: "No", keys: ["2"])])
    }

    /// The same agent's next question, or the time itself, ends it: a question
    /// must never stay out of sight because an older one was put off.
    func testLaterBelongsToOneQuestionAndHasAnEnd() {
        let agents = [agent("p1", later: LaterMark(pendingID: "q1", until: now.addingTimeInterval(60))), agent("p2")]
        XCTAssertTrue(agents.putsOff(question("q1", "p1"), now: now))
        XCTAssertFalse(agents.putsOff(question("q2", "p1"), now: now), "a new question is not put off")
        XCTAssertFalse(agents.putsOff(question("q1", "p1"), now: now.addingTimeInterval(60)), "its time came")
        XCTAssertFalse(agents.putsOff(question("q3", "p2"), now: now))
        XCTAssertFalse(agents.putsOff(question("q4", "gone"), now: now))
    }

    /// Catches: the row and its question by two rules. When the time has come and the computer has
    /// not said so yet, the row was still hidden while the question was counted.
    func testTheRowIsPutOffAsLongAsItsQuestion() {
        for (until, off) in [(Date.distantFuture, true), (.distantPast, false)] {
            let one = agent("p1", later: LaterMark(pendingID: "q1", until: until))
            let asks = question("q1", "p1")
            XCTAssertEqual(one.isPutOff, off)
            XCTAssertEqual(one.isMovedAway, off)
            XCTAssertEqual([one].putsOff(asks), off)
            let computer = ComputerSnapshot(id: "c", name: "Work", isCurrent: true, reachability: .online, agents: [one], questions: [asks])
            XCTAssertEqual(QuestionOrder.waiting(on: [computer]).isEmpty, off)
        }
    }

    /// Catches: "3 of 7" on a row that was put off or put away.
    func testAMovedRowShowsNoPlan() {
        var off = agent("off", later: LaterMark(pendingID: "q1", until: .distantFuture))
        var away = Agent(paneID: "away", alias: "away", state: .done, attention: AgentAttention(group: .done, putAway: true))
        off.plan = AgentPlan(step: 3, total: 7, text: "Write the tests")
        away.plan = off.plan
        XCTAssertNil(off.shownPlan)
        XCTAssertNil(away.shownPlan)
    }

    private var calendar: Calendar {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = TimeZone(identifier: "Europe/Vienna")!
        return calendar
    }

    private func at(_ day: Int, _ hour: Int, _ minute: Int = 0) -> Date {
        calendar.date(from: DateComponents(year: 2027, month: 1, day: day, hour: hour, minute: minute))!
    }

    /// Catches: "Tomorrow morning" for an 8:00 that is today, and an evening that
    /// is over or nearly so.
    func testTheTimes() {
        func titles(_ now: Date) -> [String] { LaterTime.choices(from: now, calendar: calendar).map(\.title) }
        XCTAssertEqual(titles(at(1, 10, 4)), ["In 1 hour", "This evening", "Tomorrow morning"])
        XCTAssertEqual(titles(at(1, 17)), ["In 1 hour", "Tomorrow morning"])
        XCTAssertEqual(titles(at(1, 0, 30)), ["In 1 hour", "This evening", "This morning"])
        XCTAssertEqual(LaterTime.choices(from: at(1, 10), calendar: calendar).map(\.until), [at(1, 11), at(1, 18), at(2, 8)])
        XCTAssertEqual(LaterTime.choices(from: at(1, 0, 30), calendar: calendar).last?.until, at(1, 8))
    }

    func testTheWords() {
        let locale = Locale(identifier: "de_AT"), now = at(1, 10)
        XCTAssertEqual(LaterWords.isBack("shop", at(1, 18), now: now, calendar: calendar, locale: locale), "shop is back at 18:00")
        XCTAssertEqual(LaterWords.isBack("shop", at(2, 8), now: now, calendar: calendar, locale: locale), "shop is back tomorrow, 08:00")
        XCTAssertEqual(LaterWords.backLine(at(1, 18), now: now, calendar: calendar, locale: locale), "Back today, 18:00")
        let marks = [LaterMark(pendingID: "a", until: at(2, 8)), LaterMark(pendingID: "b", until: at(1, 18))]
        XCTAssertEqual(LaterWords.next(marks, now: now, calendar: calendar, locale: locale), "next at 18:00")
        XCTAssertEqual(LaterWords.next([marks[0]], now: now, calendar: calendar, locale: locale), "tomorrow, 08:00")
        XCTAssertNil(LaterWords.next([]))
    }

    /// Catches: a swipe on a row that has no question to put off, or that works,
    /// or that is not the user's to move.
    func testWhatCanBeMoved() {
        let asks = [question("q1", "p1")]
        XCTAssertEqual(agent("p1").rowMove(questions: asks), .later(pendingID: "q1"))
        XCTAssertNil(agent("p2").rowMove(questions: asks), "a screen no parser knows")
        XCTAssertNil(agent("p1", later: LaterMark(pendingID: "q1", until: .distantFuture)).rowMove(questions: asks), "moved already")
        var done = Agent(paneID: "p3", alias: "p3", state: .done, attention: AgentAttention(group: .done, turn: 4))
        XCTAssertEqual(done.rowMove(questions: []), .putAway(turn: 4))
        XCTAssertEqual(done.rowMove(questions: [question("q3", "p3")]), .later(pendingID: "q3"), "agy says done at its approval prompts")
        done.attention?.group = .working
        XCTAssertNil(done.rowMove(questions: []))
        XCTAssertNil(Agent(paneID: "p3", alias: "p3", state: .done, attention: AgentAttention(group: .done), viewOnly: true).rowMove(questions: []))
        XCTAssertNil(Agent(paneID: "p3", alias: "p3", state: .done, attention: AgentAttention(group: .done), labels: ["sheepdog.project": "f"]).rowMove(questions: []))
    }

    /// Catches: what was moved still counted somewhere: the tab, the sections, the
    /// other computers' summary, the Lock Screen.
    func testMovedRowsAreInNoCountAndAreFound() {
        let off = agent("off", later: LaterMark(pendingID: "q1", until: .distantFuture))
        let away = Agent(paneID: "away", alias: "away", state: .done, attention: AgentAttention(group: .done, putAway: true))
        let asks = [question("q1", "off"), question("q2", "asks")]
        let agents = [off, away, agent("asks")]
        let list = FactoryAgentsList(agents: agents, heads: [], questions: asks)
        XCTAssertEqual(list.agents.sections.flatMap(\.agents).map(\.paneID), ["asks"])
        XCTAssertEqual(list.waitingCount, 1)
        XCTAssertEqual(list.agents.moved.map(\.paneID), ["off", "away"])
        XCTAssertEqual(list.matching(AgentSearch("away")).agents.moved.map(\.paneID), ["away"])
        XCTAssertFalse(FactoryAgentsList(agents: [off], heads: [], questions: []).isEmpty, "the foot of the list leads to it")
        let other = ComputerSnapshot(id: "c", name: "Home", isCurrent: false, reachability: .online, agents: agents, questions: asks)
        XCTAssertEqual(other.waitingCount, 1)
        let activity = LiveActivityContent.waitingBanner(agents: agents, questions: asks)
        XCTAssertEqual(activity.waiting, 1)
        XCTAssertEqual(activity.rows.map(\.pane), ["asks"])
        XCTAssertFalse(LiveActivityContent.waitingBanner(agents: [off], questions: asks).isWaitingBanner)
    }

    /// Catches: a row that stays until the daemon answers, one that does not come
    /// back when it refuses, and an old move over an agent that has gone on.
    func testTheOverlayMovesAtOnceAndBack() {
        var agents = [Agent(paneID: "p", alias: "p", state: .done, attention: AgentAttention(group: .done, unread: true, turn: 4, seen: 3))]
        var overlay = AttentionOverlay()
        overlay.move("p", to: RowRequest.putAway(PutAwayRequest(on: true, turn: 4)).applied(to: agents[0].attention!), at: now)
        XCTAssertTrue(overlay.applying(to: agents, now: now)[0].isMovedAway)
        XCTAssertFalse(overlay.applying(to: agents, now: now)[0].isUnread)
        var refused = overlay
        refused.rollback("p", .moved)
        XCTAssertEqual(refused.applying(to: agents, now: now), agents)
        agents[0].attention?.turn = 5
        XCTAssertFalse(overlay.applying(to: agents, now: now)[0].isMovedAway, "it finished another turn")
    }

    /// Catches: a request the daemon refuses: no turn, no time, or a time with fractions
    /// of a second that Go reads and a strict reader would not.
    func testTheRequests() async throws {
        StubProtocol.handler = { request in
            let away = request.url!.path.hasSuffix("/put-away")
            return (200, Data((away ? #"{"ok":true,"attention":{"group":"done","put_away":true},"undo":{"on":false,"turn":4}}"#
                : #"{"ok":true,"attention":{"group":"needs_you","later":{"pending_id":"q1","until":"2027-01-02T07:00:00Z"}},"undo":{"pending_id":"q1","off":true}}"#).utf8))
        }
        let away = try await StubProtocol.client().moveRow(paneID: "w1:p1", .putAway(PutAwayRequest(on: true, turn: 4)))
        XCTAssertEqual(away.undo, .putAway(PutAwayRequest(on: false, turn: 4)))
        XCTAssertTrue(StubProtocol.seen.contains { $0.url?.path == "/api/agents/w1:p1/put-away" }, "another test's late request may be there too")
        let later = try await StubProtocol.client().moveRow(paneID: "w1:p1", .later(LaterRequest(pendingID: "q1", until: at(2, 8))))
        XCTAssertEqual(later.undo, .later(LaterRequest(pendingID: "q1", off: true)))
        let sent = StubProtocol.seen.last { $0.url?.path == "/api/agents/w1:p1/later" }
        let body = try XCTUnwrap(JSONSerialization.jsonObject(with: XCTUnwrap(sent?.httpBody)) as? [String: Any])
        XCTAssertEqual(body["until"] as? String, "2027-01-02T07:00:00Z")
        XCTAssertNil(body["off"])
    }

    func testOnlySilenceIsWorthAnotherTry() {
        XCTAssertEqual(LaterWords.failure(DaemonError.timedOut(endpoint: ""), computer: "Work Mac").text, "Not saved. Work Mac did not answer.")
        XCTAssertFalse(LaterWords.failure(DaemonError.rejected(status: 409, message: "x"), computer: "Work Mac").again)
        XCTAssertEqual(LaterWords.failure(DaemonError.rejected(status: 400, message: "until is in the past"), computer: "").text, "Not saved. Until is in the past.")
    }

    /// Catches: an Undo after no answer that leaves a change the computer took all the same.
    func testTheContraryTakesAChangeBackWithoutTheComputersUndo() {
        XCTAssertEqual(RowRequest.putAway(PutAwayRequest(on: true, turn: 4)).contrary, .putAway(PutAwayRequest(on: false, turn: 4)))
        XCTAssertEqual(RowRequest.later(LaterRequest(pendingID: "q1", until: now)).contrary, .later(LaterRequest(pendingID: "q1", off: true)))
    }
}
