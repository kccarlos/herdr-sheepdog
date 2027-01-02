import XCTest
@testable import SheepdogKit

/// What an agent still has running, and the usage limit it stopped at (`AgentRunning`).
final class AgentRunningTests: XCTestCase {
    /// The daemon's own samples, which its Go tests keep equal to what it sends: "agentrunning" in the bundle.
    private func sample(_ name: String) throws -> Data {
        try Data(contentsOf: XCTUnwrap(Bundle(for: Self.self).url(forResource: name, withExtension: "json", subdirectory: "agentrunning"), "run xcodegen"))
    }

    private struct Items: Decodable { var items: [RunningItem] }
    private struct State: Decodable { var agents: [Agent] }

    private var calendar: Calendar {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = TimeZone(identifier: "Europe/Vienna")!
        return calendar
    }

    /// Saturday 2 January 2027, 14:20, unless told otherwise.
    private func at(_ day: Int = 2, _ hour: Int = 14, _ minute: Int = 20) -> Date {
        calendar.date(from: DateComponents(year: 2027, month: 1, day: day, hour: hour, minute: minute))!
    }

    private func clock(_ now: Date? = nil) -> WordClock { WordClock(now: now ?? at(), calendar: calendar, locale: Locale(identifier: "de_AT")) }
    /// Names of days in English, with a clock of 24 hours.
    private var english: WordClock { WordClock(now: at(), calendar: calendar, locale: Locale(identifier: "en_GB")) }

    private func agent(_ state: Agent.State, _ group: AgentGroup, running: RunningCounts? = nil, limit: UsageLimit? = nil) -> Agent {
        Agent(paneID: "p", alias: "migrate", state: state, attention: AgentAttention(group: group), running: running, usageLimit: limit)
    }

    // MARK: - Where it stands

    /// Catches a list that disagrees with the daemon about who still runs: the app works it out, so that a row that
    /// is put away and brought back is right at once.
    func testTheAppAgreesWithTheDaemonAboutWhoStillRuns() throws {
        let data = try sample("state")
        let agents = try DaemonClient.decoder.decode(State.self, from: data).agents
        let raw = try XCTUnwrap(JSONSerialization.jsonObject(with: data) as? [String: Any])
        let said = try XCTUnwrap(raw["agents"] as? [[String: Any]]).map { ($0["attention"] as? [String: Any])?["still_running"] as? Bool ?? false }
        XCTAssertTrue(said.contains(true))
        XCTAssertEqual(agents.filter { !$0.isMovedAway }.map(\.isStillRunning), zip(agents, said).filter { !$0.0.isMovedAway }.map(\.1))

        let groups = Dictionary(uniqueKeysWithValues: agents.map { ($0.alias, $0.group) })
        XCTAssertEqual(groups["garden"], .working)
        XCTAssertEqual(groups["gate"], .needsYou, "a question comes first")
        XCTAssertEqual(groups["plums"], .done, "a limit comes before what still runs")
        let words = Dictionary(uniqueKeysWithValues: agents.map { ($0.alias, $0.standing.words(clock())) })
        XCTAssertEqual(words["garden"], "Done, 1 still runs")
        XCTAssertEqual(words["hedge"], "Done, 2 still run", "also on the page Put away")
        XCTAssertEqual(words["seeds"], "Usage limit", "no time is guessed")
        XCTAssertEqual(words["rain"], "Out of credit")
        XCTAssertEqual(words["birds"], .some(nil), "it works")
        XCTAssertEqual(agents.first { $0.alias == "path" }?.shownFailed?.failedWords, "1 command failed")
        XCTAssertEqual(agents.first { $0.alias == "birds" }?.workLine, "2 sub-agents run")
        XCTAssertNil(agents.first { $0.alias == "gate" }?.workLine, "nothing of it on the card of a question")
    }

    /// Catches a green "Done" while something runs on, and a limit that what runs hides.
    func testWhatAnAgentAtRestSays() {
        let runs = RunningCounts(commands: 1)
        let limit = UsageLimit(which: .session, resetsAt: at(2, 16, 10))
        let still = agent(.done, .done, running: runs)
        XCTAssertEqual(still.dotState, .working)
        XCTAssertTrue(still.canMarkUnread)
        XCTAssertEqual(still.rowMove(questions: []), .putAway(turn: 0), "it can be put away, or a server that never ends would stay for ever")
        XCTAssertNil(still.workLine)

        let both = agent(.done, .done, running: runs, limit: limit)
        XCTAssertEqual(both.group, .done)
        XCTAssertEqual(both.dotState, .idle)
        XCTAssertEqual(both.standing.words(clock()), "Limit until 16:10")
        XCTAssertEqual(both.workLine, "1 command still runs")

        XCTAssertEqual(agent(.working, .working, limit: limit).standing, .plain, "it works again")
        var looked = still
        looked.viewOnly = true
        XCTAssertEqual(looked.standing, .plain, "a session one can only look at shows nothing of it")
        XCTAssertNil(looked.shownRunning)
    }

    /// Catches what runs pushing the plan out of a card, and a held row that gets a line it did not have.
    func testTheLineOfACard() {
        var busy = agent(.working, .working, running: RunningCounts(agents: 2))
        let before = agent(.working, .working)
        XCTAssertNil(StillRow(was: before, now: busy).work)
        XCTAssertEqual(StillRow(busy).work, "2 sub-agents run")
        busy.plan = AgentPlan(step: 3, total: 7, text: "Write the tests")
        XCTAssertNil(busy.workLine)
    }

    /// Catches "1 command failed" beside something that still runs, or after the agent works again.
    func testWhatFailedIsSaidOnceNothingRuns() {
        var one = agent(.done, .done)
        one.failed = RunningCounts(commands: 1)
        XCTAssertEqual(StillRow(one).failed, "1 command failed")
        XCTAssertEqual(one.standing, .plain, "the agent is done")
        XCTAssertNil(StillRow(was: agent(.done, .done), now: one).failed, "a held row gets no line")
        one.running = RunningCounts(agents: 1)
        XCTAssertNil(one.shownFailed)
        one.running = nil
        one.state = .working
        one.attention = AgentAttention(group: .working)
        XCTAssertNil(one.shownFailed)
        XCTAssertEqual(RunningCounts(commands: 1, agents: 1).failedWords, "2 things failed")
    }

    // MARK: - Words

    func testHowManyRun() {
        for (counts, words, still, short) in [
            (RunningCounts(commands: 1), "1 command runs", "1 command still runs", "1 still runs"),
            (RunningCounts(agents: 2), "2 sub-agents run", "2 sub-agents still run", "2 still run"),
            (RunningCounts(commands: 1, agents: 2), "3 things run", "3 things still run", "3 still run"),
        ] {
            XCTAssertEqual(counts.words(still: false), words)
            XCTAssertEqual(counts.words(still: true), still)
            XCTAssertEqual(counts.short(still: true), short)
        }
        let standing = AgentStanding.stillRuns(RunningCounts(commands: 1))
        XCTAssertEqual(standing.words(isLong: true, clock()), "Done, 1 command still runs")
        XCTAssertEqual(standing.spoken(clock()), "done, 1 command still runs")
    }

    /// Catches a day that is left out, and a time that stands on after it has come.
    func testUntilWhen() {
        let today = UsageLimit(which: .session, resetsAt: at(2, 16, 10)), monday = UsageLimit(which: .week, resetsAt: at(4, 9, 0))
        XCTAssertEqual(today.words(isLong: false, english), "Limit until 16:10")
        XCTAssertEqual(today.words(isLong: true, english), "Usage limit until 16:10")
        XCTAssertEqual(monday.words(isLong: false, english), "Limit until Mon 09:00")
        XCTAssertEqual(monday.words(isLong: true, english), "Usage limit until Monday, 09:00")
        XCTAssertEqual(UsageLimit(which: .month, resetsAt: at(28, 9, 0)).words(isLong: false, english), "Limit until 28 Jan 09:00", "a day of the week would be the wrong one")
        XCTAssertEqual(AgentStanding.limit(today).spoken(english), "usage limit until 16:10")

        let after = clock(at(2, 16, 10))
        XCTAssertEqual(today.words(isLong: false, after), "Limit is over")
        XCTAssertEqual(today.words(isLong: true, after), "Limit is over")
        XCTAssertEqual(AgentStanding.limit(today).spoken(after), "its usage limit is over")
        XCTAssertEqual(UsageLimit(which: .credit, resetsAt: at(2, 1, 0)).words(isLong: false, after), "Out of credit")
    }

    /// Catches a card that promises that the agent goes on by itself.
    func testTheCardOfALimit() {
        func notice(_ limit: UsageLimit, _ clock: WordClock) -> UsageLimitNotice { UsageLimitNotice(limit, name: "payments", kind: "claude", clock) }
        let session = UsageLimit(which: .session, resetsAt: at(2, 16, 10))
        XCTAssertEqual(notice(session, english).title, "Usage limit until 16:10")
        XCTAssertEqual(notice(session, english).text, "The 5-hour limit is used up. payments will not go on by itself.")
        XCTAssertEqual(notice(UsageLimit(which: .week, resetsAt: at(4, 9, 0)), english).text, "The weekly limit is used up. payments will not go on by itself.")
        XCTAssertEqual(notice(UsageLimit(resetsAt: at(2, 16, 10)), english).text, "A limit is used up. payments will not go on by itself.")
        XCTAssertEqual(notice(UsageLimit(which: .week), english).title, "Usage limit")
        XCTAssertEqual(notice(UsageLimit(which: .week), english).text, "The weekly limit is used up. payments will not go on by itself.")

        let over = notice(session, clock(at(2, 17)))
        XCTAssertEqual(over.title, "The limit is over")
        XCTAssertEqual(over.text, "Write to payments to go on.")
        XCTAssertFalse(over.offersUsage)
        XCTAssertEqual(notice(UsageLimit(which: .credit), english).text, "Add credit to your Claude account, then write to payments.")
        XCTAssertEqual(UsageLimitNotice(UsageLimit(which: .credit), name: "payments", kind: "codex", english).text, "Add credit to its account, then write to payments.")
    }

    func testTheWordsOfAnEntry() {
        func item(_ state: RunningItem.State, _ kind: RunningItem.Kind = .command, began: Date?, ended: Date? = nil, title: String = "Run the browser tests") -> RunningItem {
            RunningItem(id: "a", kind: kind, title: title, state: state, began: began, ended: ended)
        }
        let running = item(.running, began: at(2, 14, 8))
        XCTAssertEqual(running.line(clock()), "Command · 12 min")
        XCTAssertEqual(running.stateLine(clock()), "Running for 12 min")
        XCTAssertEqual(running.spoken(clock()), "Run the browser tests, command, running for 12 min.")
        XCTAssertEqual(running.line(isOffline: true, clock()), "Command", "nobody knows whether it still runs")
        XCTAssertEqual(running.spoken(isOffline: true, clock()), "Run the browser tests, command.")
        XCTAssertEqual(item(.running, began: at(2, 14, 20)).stateLine(clock()), "Running")

        let failed = item(.failed, began: at(2, 14, 10), ended: at(2, 14, 12))
        XCTAssertEqual(failed.line(clock()), "Command · failed 14:12")
        XCTAssertEqual(failed.spoken(clock()), "Run the browser tests, command, failed at 14:12.")
        XCTAssertEqual(failed.stateLine(clock()), "Failed at 14:12, after 2 min")
        XCTAssertEqual(item(.done, .agent, began: nil, ended: at(1, 9, 0)).line(english), "Sub-agent · done Fri 09:00")

        let lost = item(.unknown, began: at(2, 13, 40), title: " ")
        XCTAssertEqual(lost.name, "Command")
        XCTAssertEqual(lost.line(clock()), "Command · state not known")
        XCTAssertEqual(lost.startLine(clock()), "Started at 13:40. Its end was not recorded.")
        XCTAssertNil(failed.startLine(clock()))
    }

    // MARK: - The list

    private func row(_ id: String, _ state: RunningItem.State, began: Int = 0, ended: Int? = nil) -> RunningItem {
        RunningItem(id: id, kind: .command, title: id, state: state, began: at(2, 13, began), ended: ended.map { at(2, 14, $0) })
    }

    func testTheOrderOfTheList() throws {
        let list = BackgroundList([row("young", .running, began: 30), row("old", .running, began: 5), row("lost", .unknown, began: 59), row("first", .done, ended: 1), row("last", .failed, ended: 12)])
        XCTAssertEqual(list.all.map(\.id), ["old", "young", "last", "first", "lost"])
        XCTAssertTrue(list.hasHeading)
        XCTAssertFalse(BackgroundList([row("last", .failed, ended: 12)]).hasHeading, "only below something that runs")

        let sent = try DaemonClient.decoder.decode(Items.self, from: sample("running")).items
        XCTAssertEqual(BackgroundList(sent).counts, RunningCounts(commands: 1, agents: 1))
        XCTAssertEqual(BackgroundList(sent).all, sent, "the computer sends it in the same order")
        XCTAssertEqual(sent.first { $0.kind == .agent && $0.state == .done }?.shownAnswer?.hasPrefix("12 seeds"), true)
        XCTAssertEqual(BackgroundList(sent).first.first?.shownOutput, "watering bed 1\nwatering bed 2")
    }

    /// Catches a row that moves under the finger when something ends, and one that runs for ever in the list
    /// because the computer no longer names it.
    func testNoRowMovesWhileTheListIsOpen() {
        var list = BackgroundList([row("a", .running, began: 1), row("b", .running, began: 2), row("c", .done, ended: 1)])
        list.take([row("new", .running, began: 50), row("b", .running, began: 2), row("a", .failed, began: 1, ended: 15), row("c", .done, ended: 1)])
        XCTAssertEqual(list.all.map(\.id), ["a", "b", "new", "c"])
        XCTAssertEqual(list.item("a")?.state, .failed)
        list.take([row("a", .failed, began: 1, ended: 15)])
        XCTAssertEqual(list.all.map(\.id), ["a", "b", "new", "c"])
        XCTAssertEqual(list.item("b")?.state, .unknown)
        XCTAssertEqual(list.item("c")?.state, .done)
        XCTAssertEqual(list.counts.total, 0)

        list.take(row("c", .failed, ended: 2), for: "c")
        XCTAssertEqual(list.all.map(\.state), [.failed, .unknown, .unknown, .failed], "one thing read alone changes no other")
        list.take(nil, for: "c")
        XCTAssertEqual(list.item("c")?.state, .failed)
    }

    /// Catches an edge that falls between two rows, where nobody sees that there is more.
    func testTheEdgeShowsThatThereIsMore() {
        let rows: [ClosedRange<Double>] = [0...50, 50...100, 120...170, 170...220]
        XCTAssertEqual(BackgroundList.height(rows: rows, content: 220, limit: 300), 220)
        XCTAssertEqual(BackgroundList.height(rows: rows, content: 220, limit: 75), 75)
        XCTAssertEqual(BackgroundList.height(rows: rows, content: 220, limit: 101), 145)
        XCTAssertEqual(BackgroundList.height(rows: rows, content: 220, limit: 165), 195)
    }

    /// Catches a command that does not run where it is pasted.
    func testWhatCanBeCopiedIsAsItWasWritten() {
        let item = RunningItem(id: "a", kind: .command, title: "Build", state: .running, output: "ok ./a-b/c\n", command: "make -j4 ./x")
        XCTAssertEqual(item.shownCommand, "make -j4 ./x")
        XCTAssertEqual(item.shownOutput, "ok ./a-b/c")
    }
}
