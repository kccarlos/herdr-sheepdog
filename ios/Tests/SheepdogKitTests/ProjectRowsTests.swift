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
            "Started Build the new theme", "Build the new theme", "Started 2 threads", "Check the links", "1 result went with it",
            "A fresh lead from here", "Started 2 threads", "You added a note.", "Try the contact form asked the lead", "The lead is working",
        ])
    }

    /// Catches three rows for three starts when the lead's own commands stand between them.
    func testStartsInARowAreOneRow() {
        let starts = (1 ... 3).map { ProjectEvent(n: Int64($0), at: at($0), kind: .started, run: "t\($0)", say: "T\($0) started.") }
        let made = rows([said(1, "Three threads.", 0), step(2, 1), step(3, 2), step(4, 3), said(5, "Done.", 5)], starts)
        XCTAssertEqual(made.map(\.id), ["prose.1.0", "steps.2", "project.1", "prose.5.0"])
        XCTAssertEqual(projectRows(made), [.started(n: 1, titles: ["T1", "T2", "T3"])])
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

    func testAReadyProjectOpensAtTheLastMessage() {
        let story = ProjectStory(detail: ProjectDetail(head: ProjectHead(id: "p", name: "P", lead: .init(state: .idle), lineKind: .ready, results: 4),
                                                       notes: [ProjectNote(n: 1, text: "N"), ProjectNote(n: 2, text: "M")]))
        let page = story.page(ProjectSamples.log(AgentChatPage(rev: "r", items: [said(1, "Working.", 1), said(2, "And?", 2, by: .user), said(3, "It is ready.", 3)])))
        XCTAssertEqual(page.lastMessage, "prose.3.0")
        XCTAssertEqual(page.rows.last, .project(.foot(results: 4, notes: 2)))
        XCTAssertEqual(projectRows(page.rows).last?.words, "4 results, 2 notes")
    }

    /// Catches a question that cannot be reached with the largest text, where the page opens at the last message.
    func testWithTheLargestTextTheLineAndTheQuestionAreRows() {
        let made = rows([said(1, "Working.", 1), said(2, "And?", 2, by: .user), said(3, "Keep the blog?", 3)]) { $0.hasAllInText = true }
        XCTAssertEqual(made.map(\.id), ["prose.1.0", "item.2", "project.line", "prose.3.0", "project.ask"])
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
