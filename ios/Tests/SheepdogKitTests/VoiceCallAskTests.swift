import XCTest
@testable import SheepdogKit

/// What waits beside a voice call: agents' questions and projects' decisions in one line.
final class VoiceCallAskTests: XCTestCase {
    private func question(_ id: String, pane: String, agent: String, at seconds: TimeInterval?) -> ApprovalFlow.Card {
        ApprovalFlow.Card(pending: PendingAction(id: id, paneID: pane, kind: "answer_prompt", options: [PendingOption(index: 1, label: "Yes")],
                                                 agent: agent, createdAt: seconds.map(Date.init(timeIntervalSince1970:))))
    }

    /// The daemon's own sample of a project whose lead asks.
    private func sample() throws -> (head: ProjectHead, asks: [VoiceCallAsk]) {
        var head = try ProjectSamples.detail().head
        head.openDecision?.at = Date(timeIntervalSince1970: 20)
        let decision = try XCTUnwrap(head.openDecision, "the sample has an open decision")
        return (head, [.decision(computerID: "mac", head: head, decision)])
    }

    /// Catches a decision that no call shows, and one that stands behind a younger question.
    func testADecisionWaitsInLineWithTheQuestions() throws {
        let (head, decisions) = try sample()
        XCTAssertEqual(VoiceCallAsk.decisions(of: [head], on: "mac"), decisions)
        let all = VoiceCallAsk.others(
            questions: [question("late", pane: "w1:p1", agent: "Shop tests", at: 30), question("early", pane: "w2:p1", agent: "payments", at: 10),
                        question("own", pane: "w9:p1", agent: "blog", at: 5)],
            decisions: decisions, called: "w9:p1")
        XCTAssertEqual(all.map(\.name), ["payments", head.name, "Shop tests"])
    }

    /// Catches a decision that is asked again after its answer, or from the archive.
    func testAnAnsweredDecisionWaitsNoMore() throws {
        var head = try sample().head
        head.openDecision?.answer = "Keep it"
        XCTAssertEqual(VoiceCallAsk.decisions(of: [head], on: "mac"), [])
        head.openDecision?.answer = nil
        head.archived = true
        XCTAssertEqual(VoiceCallAsk.decisions(of: [head], on: "mac"), [])
    }

    /// Catches the amber line on a page that shows the same question already, and another computer's question
    /// taken for the called agent's because the terminals have the same number.
    func testWhatThePageShowsIsNotSaidAgain() throws {
        let (head, decisions) = try sample()
        let id = VoiceCallAsk.decisionID(computerID: "mac", projectID: head.id, try XCTUnwrap(head.openDecision).n)
        let far = question(RemoteQuestion.id(computer: "home", question: "q"), pane: "w9:p1", agent: "news", at: nil)
        let all = VoiceCallAsk.others(questions: [far], decisions: decisions, called: "w9:p1", besides: [id])
        XCTAssertEqual(all.map(\.name), ["news"])
    }

    /// Catches an open microphone before another one's question, and a shut one before the called agent's own.
    func testWhoseQuestionPausesTheMicrophone() {
        func asks(_ asker: VoiceCallPage.Asker?, computer: String? = nil) -> Bool {
            VoiceCallPage(paneID: "w3:p6", computer: computer, asker: asker, hosts: true).asksAnother(than: "w3:p6")
        }
        XCTAssertFalse(asks(nil), "a page with nothing to answer")
        XCTAssertFalse(asks(.agent("w3:p6")), "the called agent hears the answer")
        XCTAssertTrue(asks(.agent("w6:p1")), "a thread of the called lead's own project")
        XCTAssertTrue(asks(.agent("w3:p6"), computer: "home"), "the same number on another computer")
        // Its lead is the one in the call: what it hears does not close the decision.
        XCTAssertTrue(asks(.project))
    }

    /// Catches a decision's page that shuts the microphone in the model only: the call itself must be paused,
    /// and heard again when the page no longer asks.
    func testAProjectsPageWithADecisionPausesTheCall() {
        var call = VoiceCallCore()
        let now = Date(timeIntervalSince1970: 0)
        _ = call.apply(.message(VoiceCall(id: "c1", paneID: "w3:p6", spoken: "blog", state: .on)), now: now)
        _ = call.apply(.large(false), now: now)
        func shows(_ asker: VoiceCallPage.Asker?) {
            let page = VoiceCallPage(paneID: "w3:p6", computer: nil, asker: asker, hosts: true)
            _ = call.apply(.pages(ask: page.asksAnother(than: call.callee?.paneID), coveredByLarge: true), now: now)
        }
        shows(nil)
        XCTAssertFalse(call.micHeld)
        shows(.project)
        XCTAssertTrue(call.micHeld)
        shows(nil)
        XCTAssertFalse(call.micHeld)
    }

    /// Catches a card that invites to say what only a tap does.
    func testACardSaysWhereWordsGo() {
        let listening = VoiceCallCardContext(paneID: "w3:p6", name: "blog", paused: false)
        XCTAssertNil(listening.line(for: .agent("w3:p6"), elsewhere: false))
        XCTAssertEqual(listening.line(for: .agent("w3:p6"), elsewhere: true), "Tap to answer. What you say goes to blog.")
        let paused = VoiceCallCardContext(paneID: "w3:p6", name: "blog", paused: true)
        XCTAssertEqual(paused.line(for: .project, elsewhere: false), "Tap to answer. blog can’t hear you now.")
    }
}
