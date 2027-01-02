import XCTest
@testable import SheepdogKit

/// The line, the queue, the field and the notice of a project.
final class ProjectWordsTests: XCTestCase {
    private let now = Date(timeIntervalSince1970: 1_800_000_000)
    private var utc: Calendar {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = TimeZone(identifier: "UTC")!
        return calendar
    }

    private func detail(_ head: ProjectHead, stop: ProjectStop? = nil, waiting: ProjectDetail.Waiting = .init(), threads: [ProjectThread] = []) -> ProjectDetail {
        ProjectDetail(head: head, threads: threads, waiting: waiting, stop: stop)
    }

    func testTheLineSaysTheImportantPartFirst() throws {
        XCTAssertEqual(try ProjectSamples.head().lineParts.strong, "2 things need you")
        XCTAssertEqual(try ProjectSamples.head().lineParts.rest, " · 1 working")
        XCTAssertEqual(ProjectHead(id: "p", name: "P", line: "2 working · 1 returned").lineParts.strong, "", "nothing stands out while all goes well")
    }

    func testAReadyProjectThatWasOpenedSaysSinceWhen() {
        let head = ProjectHead(id: "p", name: "P", line: "Ready · 4 results", lineKind: .ready, readyAt: now.addingTimeInterval(-86_400))
        XCTAssertEqual(head.listLine(isNew: true, now: now, calendar: utc), "Ready · 4 results")
        XCTAssertEqual(head.listLine(isNew: false, now: now, calendar: utc), "Ready · yesterday")
        XCTAssertEqual(ProjectSign(head, isNew: true), .checked)
        XCTAssertEqual(ProjectSign(head, isNew: false), .idle)
    }

    /// Catches a newer question that pushes the older one away, and a question of an agent that is not in the project.
    func testOneQueueTheOldestFirst() throws {
        func question(_ id: String, _ text: String) -> PendingAction { PendingAction(id: id, paneID: "w6:p1", kind: "answer_prompt", createdAt: RFC3339Date.date(from: text)) }
        let view = try ProjectSamples.detail()
        let asks = ProjectAsk.queue(view, questions: [question("act-12", "2027-01-02T10:12:00Z"), question("other", "2027-01-02T08:00:00Z")])
        XCTAssertEqual(asks.map(\.id), ["decision.1", "question.act-12"])
        guard case let .permission(_, run, title) = asks[1] else { return XCTFail("a permission") }
        XCTAssertEqual(run, "t3")
        XCTAssertEqual(title, "New header")
    }

    func testAnAnsweredDecisionAsksNoMore() {
        var view = detail(ProjectHead(id: "p", name: "P"))
        view.decisions = [ProjectDecision(n: 1, text: "Keep?", answer: "Keep")]
        XCTAssertEqual(ProjectAsk.queue(view, questions: []), [])
    }

    func testTheFieldNeverOffersWhatItCannotDo() {
        func field(_ hold: ProjectHold = .none, _ lead: ProjectHead.Lead.State = .idle, asks: Bool = false, archived: Bool = false) -> ProjectField {
            ProjectField(ProjectHead(id: "p", name: "P", archived: archived, lead: .init(state: lead), hold: hold), leadAsks: asks)
        }
        XCTAssertEqual(field(), .open)
        XCTAssertEqual(field(.restart), .open, "a message continues it")
        XCTAssertEqual(field(.quota), .open)
        XCTAssertEqual(field(.stopped), .closed("Continue first, then write"))
        XCTAssertEqual(field(.none, .gone), .closed("Open the lead first, then write"))
        XCTAssertEqual(field(asks: true), .closed("Answer the question first"))
        XCTAssertEqual(field(archived: true), .closed("Take it out of the archive first, then write"))
    }

    func testWhatStopAllReallyStopped() throws {
        let notice = try XCTUnwrap(ProjectNotice(ProjectSamples.detail("view-stopped"), notifies: true))
        XCTAssertEqual(notice.title, "Stopped the lead and 2 threads.")
        XCTAssertEqual(notice.text, "New header is still working.")
        XCTAssertEqual(notice.actions, [.terminal("t3"), .goOn])
        let running = detail(ProjectHead(id: "p", name: "P", hold: .stopped), stop: ProjectStop(done: 1, of: 3))
        XCTAssertNil(ProjectNotice(running, notifies: true), "it says what stopped only when it is over")
    }

    /// Catches a Continue that the daemon would only answer with the same quota again, and a promise of a notification that never comes.
    func testTheLeadIsAtItsUsageLimit() throws {
        XCTAssertEqual(ProjectHead(id: "p", name: "P", hold: .quota, line: "The lead is out of quota until 3pm", lineKind: .held).lineParts.strong,
                       "The lead is at its usage limit until 3pm", "an older computer")
        let until = now.addingTimeInterval(3600)
        let held = detail(ProjectHead(id: "p", name: "P", hold: .quota, holdUntil: until))
        let notice = try XCTUnwrap(ProjectNotice(held, notifies: true, now: now))
        XCTAssertTrue(notice.title.hasPrefix("Claude Code is at its usage limit until "), notice.title)
        XCTAssertEqual(notice.actions, [])
        XCTAssertTrue(notice.text.contains("notification"))
        XCTAssertFalse(try XCTUnwrap(ProjectNotice(held, notifies: false, now: now)).text.contains("notification"))
        let over = try XCTUnwrap(ProjectNotice(held, notifies: true, now: until))
        XCTAssertEqual(over.title, "The limit is over.")
        XCTAssertEqual(over.text, "You can let the project go on.")
        XCTAssertEqual(over.actions, [.goOn])
    }

    /// Catches a line that says "until 3pm" above the card "The limit is over.": the computer says it a little later.
    func testTheLineKnowsThatTheLimitIsOver() {
        let until = now.addingTimeInterval(3600)
        var head = ProjectHead(id: "p", name: "P", hold: .quota, line: "The lead is at its usage limit until 3pm · a message of yours was not sent",
                               lineKind: .held, holdUntil: until)
        XCTAssertEqual(head.lineParts(at: now).strong, "The lead is at its usage limit until 3pm")
        XCTAssertEqual(head.lineParts(at: until).strong, "The limit is over")
        XCTAssertEqual(head.listLine(isNew: false, now: until, calendar: utc), "The limit is over")
        XCTAssertEqual([head.place(at: now), head.place(at: until)], [.rest, .you])
        XCTAssertEqual([ProjectSign(head, isNew: false, now: now), ProjectSign(head, isNew: false, now: until)], [.quiet, .pause])
        head.line = "The lead needs you"
        head.lineKind = .needsYou
        XCTAssertEqual(head.lineParts(at: until).strong, "The lead needs you")
    }

    func testTheOtherNotices() {
        let gone = detail(ProjectHead(id: "p", name: "P", lead: .init(state: .gone)), waiting: .init(reports: 1), threads: [ProjectThread(id: "t1", title: "T")])
        XCTAssertEqual(ProjectNotice(gone, notifies: true)?.text, "1 result waits. The threads keep working.")
        XCTAssertEqual(ProjectNotice(gone, notifies: true)?.actions, [.reopen, .fresh])
        XCTAssertEqual(ProjectNotice(detail(ProjectHead(id: "p", name: "P"), waiting: .init(reports: 2, why: "owner")), notifies: true)?.actions, [.goOn])
        XCTAssertNil(ProjectNotice(detail(ProjectHead(id: "p", name: "P"), waiting: .init(reports: 1, why: "hour")), notifies: true))
    }

    func testTheWordsOfAThread() throws {
        let view = try ProjectSamples.detail()
        let line = { (id: String) in view.thread(id)?.line }
        XCTAssertEqual(line("t1"), "Done")
        XCTAssertEqual(line("t3"), "Needs you")
        XCTAssertEqual(line("t4"), "1 of 2 · Measure them")
        XCTAssertEqual(view.thread("t4")?.shortLine, "1 of 2")
        XCTAssertEqual(line("t5"), "Waits for the lead")
        XCTAssertEqual(view.thread("t1")?.resultFoot, "Checked by the lead: opened both pages.")
        XCTAssertEqual(view.thread("t2")?.resultFoot, "Not checked yet · left out: The blog")
        XCTAssertEqual(view.listed.map(\.id).prefix(1), ["t3"], "what runs comes first")
    }

    /// Catches an ended thread whose page looks as if something were still to come.
    func testTheEndOfAThread() {
        func thread(_ status: ProjectThread.Status, by: String = "", result: Bool = false, checked: Bool = false, steps: Int = 0) -> ProjectThread {
            let ended = now.addingTimeInterval(29 * 60)
            var thread = ProjectThread(id: "t", title: "T", status: status, steps: (0 ..< steps).map { .init(text: "S", done: $0 < 2) }, started: now,
                                       ended: status.isOpen ? nil : ended, result: result ? ProjectResult(at: ended, text: "R") : nil, checked: checked ? .init() : nil)
            thread.endedBy = by
            return thread
        }
        let end = now.addingTimeInterval(29 * 60).appFormatted(date: .omitted, time: .shortened), start = now.appFormatted(date: .omitted, time: .shortened)
        func says(_ thread: ProjectThread, _ strong: String, _ rest: String, _ note: String?, line: UInt = #line) {
            XCTAssertEqual(thread.headline.strong, strong, line: line)
            XCTAssertEqual(thread.headline.rest, rest, line: line)
            XCTAssertEqual(thread.endNote, note, line: line)
        }
        says(thread(.returned, result: true), "Returned \(end)", "took 29 min", "The lead has not checked this yet.")
        says(thread(.closed, result: true, checked: true), "Done \(end)", "took 29 min", nil)
        says(thread(.silent), "Quiet since \(end)", "worked 29 min", "It ended its turn and said nothing.")
        says(thread(.stopped, by: "owner"), "Stopped by you \(end)", "worked 29 min", "It has no result.")
        says(thread(.failed), "Stopped with an error \(end)", "worked 29 min", "It has no result.")
        says(thread(.working), "Working since \(start)", "Claude Code", nil)
        says(thread(.working, steps: 4), "2 of 4", "working since \(start)", nil)
        says(thread(.waiting, steps: 4), "Needs you", "step 3 of 4", nil)
        XCTAssertEqual(thread(.closed, by: "lead").line, "Closed by the lead")
        XCTAssertEqual([thread(.silent), thread(.failed), thread(.returned, result: true)].map(\.shortLine), ["Quiet", "Error", "Returned"])
    }

    // MARK: - The states every surface shares

    private struct State: Decodable {
        var name: String
        var sign: String
        var head: ProjectHead
    }

    private func states() throws -> [State] { try DaemonClient.decoder.decode([State].self, from: ProjectSamples.data("states")) }
    private var morning: Date { RFC3339Date.date(from: "2027-01-02T11:00:00Z")! }

    /// Catches a sign that means one thing here and another on the web page.
    func testTheSignOfEveryState() throws {
        let cases = try states()
        XCTAssertGreaterThan(cases.count, 20)
        for one in cases {
            let sign = ProjectSign(one.head, isNew: true, now: morning)
            let name = switch sign {
            case .needsYou: "question"
            case .working where one.head.threads.working == 0 && one.head.lead.state == .idle: "still"
            case .working, .turning: "working"
            case .pause: "pause"
            case .quiet: "dashed"
            case .checked: "new"
            case .failed: "failed"
            case .stopped: "stopped"
            case .gone: "gone"
            default: "\(sign)"
            }
            XCTAssertEqual(name, one.sign, one.name)
        }
    }

    /// Catches an order that differs from what the daemon says, and an older daemon whose projects all land in one place.
    func testThePlaceOfEveryState() throws {
        for one in try states() {
            var older = one.head
            XCTAssertEqual(one.head.place(at: morning), one.head.group, one.name)
            older.group = nil
            // An older daemon does not say that a limit has no end, or that it stopped with words left.
            let isUnknown = one.head.hold == .quota || one.head.hold == .stopped || one.head.line.contains("waits until")
            if !isUnknown { XCTAssertEqual(older.place(at: morning), one.head.group, one.name) }
        }
    }

    func testTheLineInAListSaysOneThing() throws {
        let lines = Dictionary(uniqueKeysWithValues: try states().map { ($0.name, $0.head.listLine(isNew: true, now: morning, calendar: utc)) })
        XCTAssertEqual(lines["a question of a thread"], "New header needs you")
        XCTAssertEqual(lines["threads work"], "2 working · 1 waiting · 1 returned")
        XCTAssertEqual(lines["ready with suggestions"], "Ready · 2 suggested")
        XCTAssertEqual(lines["ready with new results"], "Ready · 1 result")
        XCTAssertEqual(lines["a message was not sent"], "A message of yours was not sent")
        var stopped = try XCTUnwrap(states().first { $0.name == "stopped" }).head
        XCTAssertEqual(stopped.listLine(isNew: false, now: morning, calendar: utc), "Stopped by you")
        stopped.lastAt = morning.addingTimeInterval(-86_400)
        XCTAssertEqual(stopped.listLine(isNew: false, now: morning, calendar: utc), "Stopped by you · yesterday")
    }

    /// Catches a finished project over one that waits for the owner, and one at work that jumps with each event.
    func testTheOrderOfTheList() {
        func item(_ id: String, _ kind: ProjectLineKind, _ group: ProjectGroup, _ minutes: Double, asks: Bool = false, offline: Bool = false) -> ProjectListItem {
            var head = ProjectHead(id: id, name: id, lineKind: kind, needsYou: asks ? 1 : 0, lastAt: now.addingTimeInterval(minutes * 60))
            head.group = group
            return ProjectListItem(computerID: "home", head: head, isOffline: offline)
        }
        let items = [item("ready", .ready, .rest, 9), item("works", .working, .working, 1), item("held", .held, .you, 2), item("newer", .working, .working, 8),
                     item("asks", .needsYou, .you, 0, asks: true), item("away", .gone, .you, 3, offline: true), item("old", .stopped, .rest, 1)]
        XCTAssertEqual(ProjectsList.sorted(items, now: now).map(\.head.id), ["asks", "held", "works", "newer", "ready", "away", "old"])
    }
}
