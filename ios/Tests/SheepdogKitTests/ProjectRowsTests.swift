import XCTest
@testable import SheepdogKit

/// What the conversation of a project draws: the order of the contract, and which events are rows.
final class ProjectRowsTests: XCTestCase {
    private let utc: Calendar = {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = TimeZone(identifier: "UTC")!
        return calendar
    }()

    private func at(_ minute: Int, day: Int = 2) -> Date {
        utc.date(from: DateComponents(year: 2027, month: 1, day: day, hour: 9, minute: minute))!
    }

    private func said(_ id: Int, _ text: String, _ minute: Int, day: Int = 2, by kind: AgentChatItem.Kind = .assistant) -> AgentChatItem {
        AgentChatItem(id: "\(id)", line: Int64(id), kind: kind, at: at(minute, day: day), text: text)
    }

    private func step(_ id: Int, _ minute: Int) -> AgentChatItem {
        AgentChatItem(id: "\(id)", line: Int64(id), kind: .tool, at: at(minute), tool: .init(name: "Bash", what: .run, title: "ls"))
    }

    private func rows(_ items: [AgentChatItem] = [], more: Bool = false, _ events: [ProjectEvent] = [], threads: [ProjectThread] = [],
                      open: Set<String> = [], change: (inout ProjectStory) -> Void = { _ in }) -> [AgentChatRow] {
        var story = ProjectStory(detail: ProjectDetail(head: ProjectHead(id: "p", name: "P", lead: .init(state: .idle)), threads: threads, events: events))
        change(&story)
        return story.page(ProjectSamples.log(AgentChatPage(rev: "r", items: items, more: more)), open: open, calendar: utc).rows
    }

    private func projectRows(_ rows: [AgentChatRow]) -> [ProjectRow] {
        rows.compactMap { if case let .project(row) = $0 { row } else { nil } }
    }

    /// Catches an event that stands before the words it followed, and one that jumps when older pages come.
    func testTheOrderOfTheContract() throws {
        struct Case: Decodable {
            struct Row: Decodable { var chat: String?; var event: Int64? }
            var name: String
            var chat: [AgentChatItem]
            var more: Bool
            var events: [ProjectEvent]
            var rows: [Row]
        }
        let cases = try DaemonClient.decoder.decode([Case].self, from: ProjectSamples.data("rows"))
        XCTAssertFalse(cases.isEmpty)
        for one in cases {
            let made = ProjectStory.merged(one.chat, more: one.more, events: one.events).map { entry -> String in
                switch entry {
                case let .item(item): "chat \(item.id)"
                case let .event(event): "event \(event.n)"
                case let .card(card): "card \(card.n)"
                }
            }
            XCTAssertEqual(made, one.rows.map { $0.chat.map { "chat \($0)" } ?? "event \($0.event ?? 0)" }, one.name)
        }
    }

    /// The whole sample: what was said, one row for each thing that happened, and no message twice.
    func testTheSampleProject() throws {
        let story = ProjectStory(detail: try ProjectSamples.detail())
        let page = story.page(try ProjectSamples.chat(), calendar: utc)
        XCTAssertEqual(page.rows.first, .user(AgentChatItem(id: "goal", line: 0, kind: .user, text: story.detail.goal), text: story.detail.goal, isOpen: nil))
        XCTAssertFalse(page.rows.contains { if case .notice = $0 { true } else { false } }, "what Sheepdog tells the lead is an event already")
        XCTAssertEqual(projectRows(page.rows).map(\.words), [
            "Build the new theme", "New header: Needs you", "Check the links", "1 result went with it",
            "A fresh lead from here", "Check the pictures: 1 of 2, Try the contact form: Waits for the lead", "You added a note.", "Try the contact form asked the lead", "The lead is working",
        ])
    }

    /// Catches three rows for three starts when the lead's own commands stand between them.
    func testStartsInARowAreOneRow() {
        let starts = (1 ... 3).map { ProjectEvent(n: Int64($0), at: at($0), kind: .started, run: "t\($0)", say: "T\($0) started.") }
        let threads = (1 ... 3).map { ProjectThread(id: "t\($0)", title: "T\($0)") }
        let made = rows([said(1, "Three threads.", 0), step(2, 1), step(3, 2), step(4, 3), said(5, "Done.", 5)], starts, threads: threads)
        XCTAssertEqual(made.map(\.id), ["prose.1.0", "steps.2", "project.1", "prose.5.0"])
        XCTAssertEqual(projectRows(made), [.live(id: "1", ProjectLive(threads: threads))])
    }

    /// Catches a thread that is too old to be in the record and is lost, or a row of it that opens nothing.
    func testAStartOfAThreadNobodyKnowsIsASentence() {
        let starts = (1 ... 3).map { ProjectEvent(n: Int64($0), at: at($0), kind: .started, run: "t\($0)", say: "T\($0) started.") }
        let known = [ProjectThread(id: "t1", title: "T1"), ProjectThread(id: "t3", title: "T3")]
        XCTAssertEqual(projectRows(rows([], starts, threads: known)),
                       [.live(id: "1", ProjectLive(threads: [known[0]])), .aside(n: 2, say: "T2 started."), .live(id: "3", ProjectLive(threads: [known[1]]))])
    }

    /// Catches a name that stands twice: in the row of its start and on the card of its result. One that works
    /// again after a result has both.
    func testAThreadWithAResultCardHasNoRow() {
        func made(_ status: ProjectThread.Status) -> [String] {
            let threads = [ProjectThread(id: "t1", title: "T1", status: status, result: ProjectResult(text: "Done.")), ProjectThread(id: "t2", title: "T2")]
            let events = [ProjectEvent(n: 1, at: at(1), kind: .started, run: "t1"), ProjectEvent(n: 2, at: at(1), kind: .started, run: "t2"),
                          ProjectEvent(n: 3, at: at(2), kind: .returned, run: "t1")]
            return projectRows(rows([said(1, "Two.", 0)], events, threads: threads)).map { row in
                if case let .live(_, live) = row { live.threads.map(\.id).joined(separator: " ") } else { row.id }
            }
        }
        XCTAssertEqual(made(.returned), ["t2", "3"])
        XCTAssertEqual(made(.working), ["t1 t2", "3"])
    }

    /// Catches rows of old work that fill the page after the owner went on, and a line that hides what still runs.
    func testThreadsThatAreOverFoldOnceTheOwnerWrote() {
        func thread(_ id: String, _ status: ProjectThread.Status, checked: Bool = false, result: Bool = true) -> ProjectThread {
            ProjectThread(id: id, title: id, status: status, result: result ? ProjectResult(text: "Done.") : nil, checked: checked ? .init() : nil)
        }
        func live(_ threads: [ProjectThread], wrote: Bool = true, open: Set<String> = []) -> ProjectLive? {
            let starts = threads.enumerated().map { ProjectEvent(n: Int64($0.offset + 1), at: at(1), kind: .started, run: $0.element.id) }
            let made = rows([said(1, "Two.", 0)] + (wrote ? [said(2, "Thanks.", 9, by: .user)] : []), starts, threads: threads, open: open)
            for case let .live(_, live) in projectRows(made) { return live }
            return nil
        }
        let done = [thread("a", .returned, checked: true), thread("b", .closed, checked: true)]
        XCTAssertNil(live(done, wrote: false)?.folded)
        XCTAssertEqual(live(done)?.folded?.words, "2 threads, all done")
        XCTAssertEqual(live(done)?.shown, [])
        XCTAssertEqual(live(done, open: ["project.1"])?.shown, done)
        XCTAssertEqual(live([done[0], thread("c", .returned)])?.folded?.words, "2 threads, all returned")
        let bad = live([done[0], thread("c", .silent, result: false)])?.folded
        XCTAssertEqual(bad?.words, "2 threads, 1 did not finish")
        XCTAssertEqual(bad?.sign, .failed)
        XCTAssertNil(live([done[0], thread("c", .working, result: false)])?.folded, "one still runs")
        XCTAssertNil(live([done[0]])?.folded, "one row is as short as the line")
    }

    /// Catches "1 more" in place of the one row it hides.
    func testManyThreadsShowThreeAndTheRestOnATap() {
        func live(_ count: Int, isOpen: Bool = false) -> ProjectLive { ProjectLive(threads: (0 ..< count).map { ProjectThread(id: "\($0)", title: "T") }, isOpen: isOpen) }
        XCTAssertEqual([live(4).shown.count, live(4).more], [4, 0])
        XCTAssertEqual([live(5).shown.count, live(5).more], [3, 2])
        XCTAssertEqual([live(5, isOpen: true).shown.count, live(5, isOpen: true).more], [5, 0])
    }

    func testAnAnsweredQuestionIsOneRow() {
        let events = [ProjectEvent(n: 1, at: at(1), kind: .asked, run: "t1", say: "New header asked the lead: Is the logo the old one?"),
                      ProjectEvent(n: 2, at: at(2), kind: .told, run: "t1", say: "The lead answered New header.")]
        XCTAssertEqual(projectRows(rows([], events, open: ["project.1"])),
                       [.asked(n: 1, title: "New header", question: "Is the logo the old one?", isAnswered: true, isOpen: true)])
        XCTAssertEqual(projectRows(rows([], Array(events.prefix(1)))).first?.words, "New header asked the lead")
    }

    /// Catches an answer whose words are lost, because its question is no longer kept.
    func testAnAnswerWithoutItsQuestionHasItsWords() {
        let thread = ProjectThread(id: "t1", title: "New header", status: .working)
        let told = ProjectEvent(n: 9, at: at(2), kind: .told, run: "t1", say: "The lead answered New header.", text: "Yes, the old one.", answers: 4)
        XCTAssertEqual(projectRows(rows([], [told], threads: [thread])), [.aside(n: 9, say: "The lead answered New header: Yes, the old one.")])
    }

    /// Catches a thread that came back twice and has two cards with the same text.
    func testOnlyTheLastResultIsACard() {
        let thread = ProjectThread(id: "t1", title: "Links", status: .returned, result: ProjectResult(text: "Two dead links."))
        let events = [1, 3].map { ProjectEvent(n: Int64($0), at: at($0), kind: .returned, run: "t1", say: "Links returned.") }
        XCTAssertEqual(projectRows(rows([], events, threads: [thread])), [.aside(n: 1, say: "Links returned."), .result(n: 3, thread: thread)])
    }

    /// Catches an answer shown twice, as a row and as the message that carried it, and one put to the wrong question.
    func testADecision() {
        let asked = ProjectEvent(n: 1, at: at(1), kind: .decision, say: "Keep the blog?")
        let chose = ProjectEvent(n: 2, at: at(2), kind: .decided, say: "You chose Keep.")
        XCTAssertEqual(rows([said(1, "About \"Keep the blog?\": Keep", 2, by: .user)], [asked, chose]),
                       [.project(.decided(n: 2, question: "Keep the blog?", answer: .chose("Keep")))])
        let other = ProjectEvent(n: 3, at: at(1), kind: .decision, say: "Drop the map?")
        let later = ProjectEvent(n: 4, at: at(3), kind: .decided, say: "You answered: Ask me again.")
        XCTAssertEqual(projectRows(rows([], [asked, other, later])), [.decided(n: 4, question: nil, answer: .said("Ask me again."))])
    }

    /// Catches a fact the daemon knows and the app leaves out, one it makes up for an older daemon, and a
    /// row that says something else than the web page.
    func testTheRowsSayWhatTheDaemonKnows() throws {
        struct Case: Decodable {
            var name: String
            var events: [ProjectEvent]
            var words: String
            var under: String?
        }
        let cases = try DaemonClient.decoder.decode([Case].self, from: ProjectSamples.data("events"))
        XCTAssertFalse(cases.isEmpty)
        let threads = try ProjectSamples.detail().threads
        for one in cases {
            let row = try XCTUnwrap(projectRows(rows([said(1, "Hello.", 0)], one.events, threads: threads)).last, one.name)
            XCTAssertEqual(row.words.hasSuffix(".") ? String(row.words.dropLast()) : row.words, one.words, one.name)
            XCTAssertEqual(row.under, one.under, one.name)
        }
    }

    func testAFailedThreadOpensItsTerminalOnlyWhileItFailed() {
        let event = ProjectEvent(n: 1, at: at(1), kind: .failed, run: "t1", say: "Links failed: Its program ended.")
        func row(_ status: ProjectThread.Status) -> ProjectRow? { projectRows(rows([], [event], threads: [ProjectThread(id: "t1", title: "Links", status: status)])).first }
        XCTAssertEqual(row(.failed), .failed(n: 1, title: "Links", why: "Its program ended.", run: "t1"))
        XCTAssertEqual(row(.working), .failed(n: 1, title: "Links", why: "Its program ended.", run: nil))
    }

    func testAnUnknownEventShowsItsSentence() throws {
        let event = try DaemonClient.decoder.decode(ProjectEvent.self, from: Data(#"{"n":9,"at":"2027-01-02T09:01:00Z","kind":"danced","say":"Something new."}"#.utf8))
        XCTAssertEqual(projectRows(rows([], [event])), [.aside(n: 9, say: "Something new.")])
    }

    func testATimeStandsOnlyWhereADayBegins() {
        let made = rows([said(1, "One.", 0), said(2, "Hours later.", 59), said(3, "Tomorrow.", 0, day: 3)])
        XCTAssertEqual(made.map(\.id), ["prose.1.0", "prose.2.0", "time.3", "prose.3.0"])
    }

    /// "You can leave" goes with the lead's first words, and is not said of an old project.
    func testTheFirstMinute() {
        func leaves(_ made: [AgentChatRow]) -> Bool { projectRows(made).contains(.youCanLeave) }
        XCTAssertTrue(leaves(rows()))
        XCTAssertFalse(leaves(rows([said(1, "A static site.", 1)])))
        XCTAssertFalse(leaves(rows(threads: [ProjectThread(id: "t1", title: "T")])))
        XCTAssertFalse(leaves(rows { $0.detail.leads = 2 }))
        XCTAssertFalse(leaves(rows { $0.detail.head.lead.state = .gone }))
    }

    /// Before its chat is read, an old project draws nothing: it would stand at its start and then jump.
    func testAnOldProjectWaitsForItsChat() throws {
        XCTAssertEqual(ProjectStory(detail: try ProjectSamples.detail()).page(AgentChatLog()).rows, [])
    }

    /// Catches an answer whose question is scrolled away, and a page that opens far above what was said last.
    func testAReadyProjectOpensAtTheQuestionOfTheLastMessage() {
        let story = ProjectStory(detail: ProjectDetail(head: ProjectHead(id: "p", name: "P", lead: .init(state: .idle), lineKind: .ready, results: 4),
                                                       notes: [ProjectNote(n: 1, text: "N"), ProjectNote(n: 2, text: "M")]))
        let page = story.page(ProjectSamples.log(AgentChatPage(rev: "r", items: [said(1, "Working.", 1), said(2, "And?", 2, by: .user), said(3, "It is ready.", 3)])))
        XCTAssertEqual(page.opening, "item.2")
        let later = story.page(ProjectSamples.log(AgentChatPage(rev: "r", items: [said(1, "And?", 1, by: .user), said(2, "Working.", 2), said(3, "It is ready.", 3)])))
        XCTAssertEqual(later.opening, "prose.3.0", "the question is far above")
        XCTAssertEqual(page.rows.last, .project(.foot(results: 4, notes: 2)))
        XCTAssertEqual(projectRows(page.rows).last?.words, "4 results, 2 notes")
        var beside = story
        beside.hasColumn = true
        XCTAssertEqual(projectRows(beside.page(AgentChatLog()).rows), projectRows(page.rows).filter { $0.id != "foot" }, "they stand beside the conversation")
    }

    /// Catches a question that cannot be reached with the largest text, and a row between a question and its answer.
    func testWithTheLargestTextWhatWaitsIsTheLastRow() {
        let made = rows([said(1, "Working.", 1), said(2, "And?", 2, by: .user), said(3, "Keep the blog?", 3)]) { $0.hasAllInText = true }
        XCTAssertEqual(made.map(\.id), ["prose.1.0", "item.2", "prose.3.0", "project.ask"])
    }

    func testMoreSpaceWhereAnotherOneSpeaks() {
        let story = ProjectStory(detail: ProjectDetail(head: ProjectHead(id: "p", name: "P", lead: .init(state: .idle))))
        let page = story.page(ProjectSamples.log(AgentChatPage(rev: "r", items: [said(1, "One.", 1), said(2, "Two.", 2), said(3, "And?", 3, by: .user)])))
        XCTAssertEqual(page.rows.map { page.gap(over: $0.id) }, [8, 12, 28])
    }

    /// Catches a fold that opens with a tap and does not close again.
    func testAFoldOpensAndCloses() {
        let story = ProjectStory(detail: ProjectDetail(head: ProjectHead(id: "p", name: "P", lead: .init(state: .idle))))
        let log = ProjectSamples.log(AgentChatPage(rev: "r", items: [step(1, 1), step(2, 2), said(3, "Done.", 3)]))
        let open = story.page(log).toggled("steps.1", open: [])
        XCTAssertEqual(story.page(log, open: open).rows.count, 4)
        XCTAssertEqual(story.page(log, open: open).toggled("steps.1", open: open), [])
    }
}
