import XCTest
@testable import SheepdogKit

/// The threads a lead suggests: the card, its ticks, its place in the conversation and the brief, on the
/// daemon's own samples.
final class ProjectSuggestionsTests: XCTestCase {
    private func row(_ sample: String = "view-suggested", card: Int = 1, state: ProjectCardState = .init(), isShut: Bool = false,
                     change: (inout ProjectDetail) -> Void = { _ in }) throws -> ProjectCardRow {
        var detail = try ProjectSamples.detail(sample)
        change(&detail)
        return ProjectCardRow(detail.suggestions[card], state: state, in: detail, isShut: isShut)
    }

    private func lines(_ row: ProjectCardRow) -> [ProjectCardRow.Line] { row.card.items.map(row.line) }

    /// Catches a field that is read under another name, and an old card that still starts something.
    func testReadsTheCards() throws {
        let view = try ProjectSamples.detail("view-suggested")
        XCTAssertEqual(view.head.group, .rest)
        XCTAssertEqual(view.head.suggested, 3)
        XCTAssertEqual(view.suggestions.map(\.n), [1, 2])
        XCTAssertEqual(view.suggestions.map(\.isOld), [true, false])
        XCTAssertEqual(view.thread("t2")?.suggestion, "s1")
        let item = try XCTUnwrap(view.suggestions[1].item("s4"))
        XCTAssertEqual(item.line, "Links from other sites go on working after the move.")
        XCTAssertEqual(item.points.count, 2)
        XCTAssertEqual(item.files, ["redirects.conf"])
        XCTAssertTrue(item.write && item.copy && item.begin)
        let started = try ProjectSamples.detail("view-suggested-started").suggestions[1]
        XCTAssertEqual(started.room, 1)
        XCTAssertEqual(started.roomSay, "Only 1 more can run now.")
        XCTAssertEqual(started.item("s4")?.run, "t4")
        XCTAssertEqual(started.item("s5")?.failedWords, "Did not start. The terminal did not open.")
        XCTAssertEqual(started.item("s6")?.blocked, "Shrink the pictures works on the same files.")
        XCTAssertEqual(try ProjectSamples.detail().suggestions, [], "an older computer suggests nothing")
    }

    // MARK: - Ticks

    /// Catches more ticks than can start, and a tap on a full card that does nothing.
    func testATickMovesWhereNoMoreFit() throws {
        var card = try ProjectSamples.detail("view-suggested").suggestions[1]
        XCTAssertEqual(card.ticks(nil), ["s4", "s5"], "what the lead would begin with")
        XCTAssertEqual(card.tapped("s4", nil), ["s5"])
        XCTAssertEqual(card.tapped("s6", nil), ["s4", "s5", "s6"])
        card.room = 2
        XCTAssertEqual(card.tapped("s6", nil), ["s5", "s6"], "the first tick moves here")
        XCTAssertEqual(card.ticks(["s6", "s5", "s4"]), ["s6", "s5"])
        card.room = 0
        XCTAssertEqual(card.tapped("s6", nil), [])
        card.room = 3
        card.blocked = "The project is stopped."
        XCTAssertEqual(card.ticks(nil), [])
        XCTAssertEqual(card.tapped("s6", ["s4"]), [])
    }

    /// Catches a tick that stays on a thread that runs, and threads that start in the order of the taps.
    func testOnlyWhatIsFreeIsTicked() throws {
        let card = try ProjectSamples.detail("view-suggested-started").suggestions[1]
        XCTAssertEqual(card.ticks(["s4", "s5", "s6"]), ["s5"])
        XCTAssertEqual(card.tapped("s6", ["s5"]), ["s5"], "it works on the same files as another")
        XCTAssertEqual(card.inOrder(["s6", "s4"]), ["s4", "s6"])
        XCTAssertEqual(ProjectAct.startSuggested(card: 2, ["s4"]).request.path, "suggestions/2/start")
        XCTAssertEqual(ProjectAct.startSuggested(card: 2, ["s4"]).request.body as NSDictionary?, ["items": ["s4"]])
    }

    // MARK: - The card

    func testACardThatIsNew() throws {
        let row = try row()
        XCTAssertEqual(lines(row), [.box(isOn: true, isFaint: false, canTap: true), .box(isOn: true, isFaint: false, canTap: true), .box(isOn: false, isFaint: false, canTap: true)])
        XCTAssertEqual(row.start?.title, "Start 2")
        XCTAssertEqual(row.start?.isOn, true)
        XCTAssertEqual(row.note, "")
        let none = try self.row(state: .init(kept: []))
        XCTAssertEqual(none.start?.title, "Start")
        XCTAssertEqual(none.start?.isOn, false)
    }

    /// Catches a second Start while the first is on its way, or while nobody knows what became of it.
    func testWhileAStartIsOnItsWayNothingElseCanBePressed() throws {
        for says in ["", ProjectCardState.noAnswer] {
            let row = try row(state: .init(going: ["s4", "s5"], says: says))
            XCTAssertEqual(lines(row), [.starting, .starting, .box(isOn: false, isFaint: false, canTap: false)])
            XCTAssertEqual(row.start?.isOn, false)
            XCTAssertEqual(row.note, says)
        }
    }

    /// Catches a start from a phone that reaches nobody, or from a project that is stopped.
    func testWithoutAConnectionNothingStarts() throws {
        let away = try row(isShut: true)
        XCTAssertEqual(away.start?.title, "Start 2", "the ticks stay")
        XCTAssertEqual(away.start?.isOn, false)
        XCTAssertEqual(lines(away).first, .box(isOn: true, isFaint: false, canTap: false))
        let stopped = try row { $0.suggestions[1].blocked = "Continue first." }
        XCTAssertEqual(stopped.start?.title, "Start 2", "the ticks stay to be seen")
        XCTAssertEqual(stopped.start?.isOn, false)
        XCTAssertEqual(stopped.note, "Continue first.")
        XCTAssertEqual(lines(stopped), [.box(isOn: true, isFaint: false, canTap: false), .box(isOn: true, isFaint: false, canTap: false), .box(isOn: false, isFaint: true, canTap: false)])
        XCTAssertEqual(stopped.card.ticks(nil), [], "and none of them starts")
    }

    /// Catches a reason that stands twice, on the card and in the notice over the field, and one that stands nowhere.
    func testTheNoticeOverTheFieldSaysWhyTheLeadIsGone() throws {
        func gone(needsYou: Int = 0) throws -> ProjectCardRow {
            try row { detail in
                detail.head.lead.state = .gone
                detail.head.needsYou = needsYou
                detail.suggestions[1].blocked = "The lead is not running."
            }
        }
        XCTAssertEqual(try gone().note, "")
        XCTAssertEqual(try gone(needsYou: 1).note, "The lead is not running.", "a question stands in the notice's place")
        XCTAssertEqual(try gone().ticks, ["s4", "s5"])
    }

    /// Catches a Start that takes the second tap of a double one: it comes back, or stands elsewhere, when a start
    /// has ended. A tick does not hold it up.
    func testStartWaitsAfterTheRowsChanged() throws {
        let card = try ProjectSamples.detail("view-suggested").suggestions[1], after = try ProjectSamples.detail("view-suggested-started").suggestions[1]
        XCTAssertEqual(card.mark(.init()), card.mark(.init(kept: ["s6"])))
        XCTAssertNotEqual(card.mark(.init()), card.mark(.init(going: ["s4"])))
        XCTAssertNotEqual(card.mark(.init(going: ["s4"])), card.mark(.init(says: "Not now.")))
        XCTAssertNotEqual(card.mark(.init()), after.mark(.init()))
        var moved = after
        moved.items[1].failed = nil
        XCTAssertNotEqual(moved.mark(.init()), after.mark(.init()), "a reason went, and Start moved up")
    }

    func testSomeStarted() throws {
        let row = try row("view-suggested-started")
        let thread = try XCTUnwrap(row.threads.first)
        XCTAssertEqual(thread.id, "t4")
        XCTAssertEqual(lines(row), [.thread(thread), .box(isOn: true, isFaint: false, canTap: true), .box(isOn: false, isFaint: true, canTap: false)])
        XCTAssertEqual(row.start?.title, "Start 1")
        XCTAssertEqual(row.note, "Only 1 more can run now.")
        // Nothing ticked, and something runs: the card needs no button.
        XCTAssertNil(try self.row("view-suggested-started", state: .init(kept: [])).start)
        let gone = try self.row("view-suggested-started") { $0.threads = [] }
        XCTAssertEqual(lines(gone).first, .closed, "its thread is too old to be kept")
    }

    func testAnOldCardIsOneLineAndStartsNothing() throws {
        let row = try row("view-suggested-started", card: 0)
        XCTAssertTrue(row.isFolded)
        XCTAssertEqual(row.foldedWords, "3 threads suggested, 2 started")
        XCTAssertNil(row.start)
        XCTAssertEqual(lines(row).last, .words)
        XCTAssertEqual(row.ticks, [])
        let archived = try self.row { $0.head.archived = true }
        XCTAssertTrue(archived.isFolded, "an archived project starts nothing")
    }

    // MARK: - Its place

    /// Catches a card under words that were written after it, and a thread that stands twice.
    func testTheOrderOfTheContract() throws {
        struct Case: Decodable {
            struct Card: Decodable { var n: Int64; var at: String; var closed: String }
            struct Row: Decodable { var chat: String?; var event: Int64?; var card: Int64?; var thread: String? }
            var name: String
            var chat: [AgentChatItem]
            var events: [ProjectEvent]
            var cards: [Card]
            var rows: [Row]
        }
        let cases = try DaemonClient.decoder.decode([Case].self, from: ProjectSamples.data("cards"))
        XCTAssertFalse(cases.isEmpty)
        let items = try XCTUnwrap(ProjectSamples.detail("view-suggested").suggestions.last).items
        for one in cases {
            var detail = ProjectDetail(head: ProjectHead(id: "p", name: "P"), events: one.events)
            detail.suggestions = try one.cards.map {
                try ProjectSuggestions(n: $0.n, at: XCTUnwrap(RFC3339Date.date(from: $0.at)), closed: RFC3339Date.date(from: $0.closed), items: items)
            }
            let made = ProjectStory.entries(one.chat, more: false, detail: detail).map { entry -> String in
                switch entry {
                case let .item(item): "chat \(item.id)"
                case let .card(card): "card \(card.n)"
                case let .event(event): event.kind == .started ? "thread \(event.run)" : "event \(event.n)"
                }
            }
            XCTAssertEqual(made, one.rows.map { row in
                row.chat.map { "chat \($0)" } ?? row.card.map { "card \($0)" } ?? row.thread.map { "thread \($0)" } ?? "event \(row.event ?? 0)"
            }, one.name)
        }
    }

    /// The sample as the page draws it: the old card is one line, and a thread of it that runs stands below.
    func testTheSampleConversation() throws {
        let detail = try ProjectSamples.detail("view-suggested-started")
        let story = ProjectStory(detail: detail, cards: [2: .init(kept: [])])
        let page = story.page(ProjectSamples.log(AgentChatPage(rev: "r", items: [])))
        let rows = page.rows.compactMap { if case let .project(row) = $0 { row } else { nil } }
        XCTAssertEqual(rows.map(\.id), ["3", "card1", "card1.live", "7", "card2"])
        guard case let .live(_, live) = rows[2], case let .suggested(card) = rows[4] else { return XCTFail("a live row, then the card") }
        XCTAssertEqual(live.threads.map(\.id), ["t3"])
        XCTAssertEqual(card.ticks, [], "what was ticked here")
        XCTAssertEqual(page.toggled("project.card1", open: []), ["project.card1"])
    }

    // MARK: - The brief

    /// Catches an owner who is told that a thread changes files when it only reads them.
    func testTheBrief() throws {
        let detail = try ProjectSamples.detail("view-suggested-started")
        let (card, item) = try XCTUnwrap(ProjectBrief.find("s6", in: detail))
        XCTAssertEqual(card.n, 2)
        XCTAssertFalse(ProjectBrief.canStart(card, item))
        XCTAssertEqual(ProjectBrief.note(card, item, says: ""), "Shrink the pictures works on the same files.")
        let failed = try XCTUnwrap(card.item("s5"))
        XCTAssertTrue(ProjectBrief.canStart(card, failed))
        XCTAssertEqual(ProjectBrief.note(card, failed, says: ""), "Did not start. The terminal did not open.")
        XCTAssertEqual(ProjectBrief.note(card, failed, says: "Not now."), "Not now.")
        let old = try XCTUnwrap(ProjectBrief.find("s3", in: detail))
        XCTAssertFalse(ProjectBrief.canStart(old.card, old.item))
        XCTAssertNil(ProjectBrief.note(old.card, old.item, says: ""))
        var earlier = card
        earlier.isOld = true
        XCTAssertNil(ProjectBrief.note(earlier, item, says: ""), "why it cannot start now is no matter any more")
        XCTAssertEqual(item.filesTitle, "Changes these files")
        XCTAssertEqual(ProjectSuggestion(id: "s", title: "T", files: ["a"]).filesTitle, "Files to look at")
        XCTAssertEqual(item.aboutWords, "About “Make the pictures smaller”: ")
        XCTAssertEqual(item.againWords, "Suggest “Make the pictures smaller” again. ")
    }

    /// Catches a refusal that is taken for a lost answer, which would lock the card, and the reverse, which
    /// would offer a second start.
    func testWhatIsLostAndWhatIsRefused() {
        XCTAssertFalse(ProjectCardState.isLost(ProjectRefusal(status: 409, code: "card_old", message: "This is from an older card.")))
        XCTAssertFalse(ProjectCardState.isLost(DaemonError.rejected(status: 404, message: "")))
        XCTAssertTrue(ProjectCardState.isLost(DaemonError.rejected(status: 502, message: "")))
        XCTAssertTrue(ProjectCardState.isLost(DaemonError.timedOut(endpoint: "home")))
        XCTAssertTrue(ProjectCardState.isLost(DaemonError.malformed("the project did not decode")))
        XCTAssertTrue(ProjectCardState.isLost(URLError(.networkConnectionLost)))
    }
}
