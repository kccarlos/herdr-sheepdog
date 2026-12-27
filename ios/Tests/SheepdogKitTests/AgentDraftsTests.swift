import XCTest
@testable import SheepdogKit

/// What is typed in an agent's window and not sent (`AgentDrafts`).
@MainActor
final class AgentDraftsTests: XCTestCase {
    /// As `/api/state` sends it, so a `first_seen` the app no longer reads fails here too.
    private func agent(_ pane: String, firstSeen: String = "2026-10-21T09:00:00Z", state: String = "idle") throws -> Agent {
        let json = #"{"pane_id":"\#(pane)","alias":"api","kind":"claude","state":"\#(state)","first_seen":"\#(firstSeen)"}"#
        return try DaemonClient.decoder.decode(Agent.self, from: Data(json.utf8))
    }

    /// Catches a draft made anew each time the window opens: the words were lost.
    func testTheWordsAreThereWhenTheWindowOpensAgain() throws {
        let drafts = AgentDrafts()
        drafts.draft(computer: "work", agent: try agent("w1:p1")).text = "Run the tests"
        // The agent moved on meanwhile; it is still the same agent.
        XCTAssertEqual(drafts.draft(computer: "work", agent: try agent("w1:p1", state: "working")).text, "Run the tests")
    }

    /// Catches a key without the pane or without the computer: pane ids repeat across computers.
    func testAgentsDoNotShareADraft() throws {
        let drafts = AgentDrafts()
        drafts.draft(computer: "work", agent: try agent("w1:p1")).text = "Run the tests"
        XCTAssertEqual(drafts.draft(computer: "work", agent: try agent("w1:p2")).text, "")
        XCTAssertEqual(drafts.draft(computer: "home", agent: try agent("w1:p1")).text, "")
        XCTAssertEqual(drafts.draft(computer: "work", agent: try agent("w1:p1")).text, "Run the tests")
    }

    /// Catches words for one agent waiting in the field of the next one in its pane.
    func testALaterAgentInThePaneStartsEmpty() throws {
        let drafts = AgentDrafts()
        let first = drafts.draft(computer: "work", agent: try agent("w1:p1"))
        first.text = "Delete the branch"
        let later = drafts.draft(computer: "work", agent: try agent("w1:p1", firstSeen: "2026-10-21T10:00:00Z"))
        XCTAssertEqual(later.text, "")
        XCTAssertFalse(first === later)
    }

    /// The reply can come after the window closed: the draft it was sent from is the one a new window shows.
    func testSentWordsAreGoneAlsoInAWindowOpenedSince() throws {
        let drafts = AgentDrafts()
        let sending = drafts.draft(computer: "work", agent: try agent("w1:p1"))
        sending.text = "Run the tests\n"
        let reopened = drafts.draft(computer: "work", agent: try agent("w1:p1"))
        sending.clear(sent: "Run the tests")
        XCTAssertEqual(reopened.text, "")
    }

    /// Catches a reply that wipes what was typed while the words before it were on their way.
    func testWordsTypedSinceStay() {
        let draft = PromptDraft()
        draft.text = "Then push"
        draft.clear(sent: "Run the tests")
        XCTAssertEqual(draft.text, "Then push")
    }

    /// Catches private words of a removed computer that come back when it is paired again.
    func testARemovedComputersDraftsAreForgotten() throws {
        let drafts = AgentDrafts()
        drafts.draft(computer: "work", agent: try agent("w1:p1")).text = "Run the tests"
        drafts.draft(computer: "home", agent: try agent("w1:p1")).text = "Stay"
        drafts.forget(computer: "work")
        XCTAssertEqual(drafts.draft(computer: "work", agent: try agent("w1:p1")).text, "")
        XCTAssertEqual(drafts.draft(computer: "home", agent: try agent("w1:p1")).text, "Stay")
    }
}
