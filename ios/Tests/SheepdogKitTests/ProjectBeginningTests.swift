import XCTest
@testable import SheepdogKit

/// A project without a goal: nothing runs until its first message.
final class ProjectBeginningTests: XCTestCase {
    private func detail(draft: String = "") throws -> ProjectDetail {
        let json = """
        {"id":"p7mq","name":"garden","folder":"/Users/me/garden","archived":false,"not_started":true,
         "lead":{"run":"l1","pane_id":"","kind":"claude","state":"idle","number":1},"hold":"","line":"Not started","line_kind":"ready",
         "needs_you":0,"question_ids":[],"threads":{"working":0,"waiting":0,"returned":0},"results":0,"last_at":"2027-01-02T10:00:00Z",
         "goal":"","draft":"\(draft)","at_once":3,"limits":{"at_once_max":5,"per_day":12,"today":0},"state_note":null,"runs":[],
         "decisions":[],"notes":[],"events":[],"waiting":{"reports":0,"why":""},"leads":[]}
        """
        return try DaemonClient.decoder.decode(ProjectDetail.self, from: Data(json.utf8))
    }

    /// Catches a new project that stands in the list as ready, with a green tick.
    func testItIsNotReady() throws {
        let view = try detail(draft: "Move the site.")
        XCTAssertTrue(view.head.notStarted)
        XCTAssertEqual(view.draft, "Move the site.")
        XCTAssertFalse(view.head.isReady)
        XCTAssertEqual(ProjectSign(view.head, isNew: true), .quiet)
        XCTAssertFalse(ProjectHead(id: "p", name: "P").notStarted, "an older Sheepdog never says it")
    }

    /// Catches a lead that is asked to suggest threads on a computer that cannot show them.
    func testTheFirstWordsAreWhatTheComputerCanDo() {
        XCTAssertTrue(ProjectBeginning.Starter.recentWork.words(suggests: true).hasSuffix("then suggest up to three things; start nothing yet."))
        XCTAssertTrue(ProjectBeginning.Starter.recentWork.words(suggests: false).hasSuffix("ask me which to start."))
        XCTAssertEqual(ProjectBeginning.Starter.plan.words(suggests: true), ProjectBeginning.Starter.plan.words(suggests: false))
    }

    /// Catches a first message that waits in the field though it arrived, and is sent a second time.
    func testAFirstMessageWhoseAnswerWasLost() throws {
        let running = ProjectDetail(head: ProjectHead(id: "p", name: "P", line: "The lead is starting", lineKind: .working), goal: "Move the site.")
        XCTAssertTrue(ProjectBeginning.took(" Move the site.\n", running))
        XCTAssertFalse(ProjectBeginning.took("Move the blog.", running))
        XCTAssertFalse(ProjectBeginning.took("", running))
        XCTAssertFalse(ProjectBeginning.took("Move the site.", try detail(draft: "Move the site.")), "it has not started")
        XCTAssertFalse(ProjectBeginning.took("Move the site.", nil))
    }

    /// Catches a page that stays empty, or turns empty again, while the first message starts the lead.
    func testTheFirstMessageStartsTheLead() throws {
        let head = try detail().head
        XCTAssertEqual(ProjectBeginning.head(head, .none), head)
        for step in [ProjectBeginning.Step.going, .arrived] {
            let shown = ProjectBeginning.head(head, step)
            XCTAssertFalse(shown.notStarted)
            XCTAssertEqual(shown.line, "The lead is starting")
            XCTAssertEqual(shown.lead.state, .starting)
        }
        let running = ProjectHead(id: "p", name: "P", line: "The lead is working", lineKind: .working)
        XCTAssertEqual(ProjectBeginning.head(running, .arrived), running, "what the computer says of a running project stands")
    }

    /// Catches words that are lost with a failed start, and words that come back after the owner took them out.
    func testTheWordsOfAFailedStartComeBackOnce() throws {
        let view = try detail(draft: " Move the site. ")
        func returned(_ step: ProjectBeginning.Step = .none, field: String = "", offered: String? = nil) -> String? {
            ProjectBeginning.returned(view, step, field: field, offered: offered)
        }
        XCTAssertEqual(returned(), "Move the site.")
        XCTAssertNil(returned(field: "Something else"), "never over the owner's words")
        XCTAssertNil(returned(.going))
        XCTAssertNil(returned(offered: "Move the site."))
        XCTAssertNil(ProjectBeginning.returned(try detail(), .none, field: "", offered: nil))
    }

    /// Catches the first message twice: as the goal at the top, and as the bubble that is still on its way.
    func testTheFirstMessageStandsOnce() {
        func words(_ goal: String) -> Int {
            var detail = ProjectDetail(head: ProjectHead(id: "p", name: "P", lead: .init(state: .starting)))
            detail.goal = goal
            var log = AgentChatLog()
            _ = log.send("Move the site.", working: false)
            return ProjectStory(detail: detail).page(log).rows.filter {
                switch $0 {
                case .user, .sent: true
                default: false
                }
            }.count
        }
        XCTAssertEqual(words(""), 1)
        XCTAssertEqual(words("Move the site."), 1)
    }
}
