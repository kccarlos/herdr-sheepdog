import XCTest
@testable import SheepdogKit

/// What becomes of the owner's words to a lead, and of the field and the card over it, when something
/// goes wrong or is done elsewhere.
final class ProjectOutboxTests: XCTestCase {
    private let lost = DaemonError.timedOut(endpoint: "home")
    private let unsure = ProjectRefusal(status: 409, code: "unsure", message: "This may have reached the lead.", fix: "Look at its terminal before you send it again.")
    private let refused = ProjectRefusal(status: 409, code: "typing", message: "Words that were not sent stand in the lead's terminal.")

    private func failed(_ error: Error, _ text: String = "Hello", key: String = "k") -> ProjectOutbox {
        var outbox = ProjectOutbox()
        outbox.failed(1, text, key: key, after: 10, error: error, why: (error as? ProjectRefusal)?.sentence ?? "No answer.")
        return outbox
    }

    /// Catches words that go into the field when the page closes and come out of it as a new message.
    func testWordsFromTheFieldAreTheSameTryOnlyAsTheyWere() {
        var outbox = failed(lost)
        XCTAssertEqual(outbox.putBack(), ["Hello"])
        XCTAssertEqual(outbox.unsent, [])
        var changed = outbox
        XCTAssertNotEqual(changed.key(for: "Hello you"), "k", "other words are another message")
        XCTAssertNotEqual(changed.key(for: "Hello"), "k", "said later, they are a message of their own")
        XCTAssertEqual(outbox.key(for: "Hello"), "k")
    }

    /// Catches a refusal that is given again for ever: the computer repeats its answer to a key.
    func testARefusedMessageIsTriedWithANewKey() throws {
        var outbox = failed(refused)
        let words = try XCTUnwrap(outbox.unsent.first)
        XCTAssertNotEqual(outbox.again(words), "k")
    }

    /// Catches words that may have arrived offered as "Not sent", or put back into the field without the warning.
    func testUnsureWordsAreNeverOfferedAgain() throws {
        var outbox = failed(unsure)
        let words = try XCTUnwrap(outbox.unsent.first)
        XCTAssertTrue(words.isUnsure)
        XCTAssertEqual(ProjectRow.unsent(words).words, "This may have reached the lead. Look at its terminal before you send it again.")
        XCTAssertEqual(outbox.putBack(), [])
        XCTAssertEqual(outbox.unsent, [words], "the warning stays")
        outbox.delivered()
        XCTAssertEqual(outbox.unsent, [], "the owner has gone on")
        XCTAssertEqual(ProjectRow.unsent(try XCTUnwrap(failed(refused).unsent.first)).words, "Not sent. \(refused.sentence)")
    }

    /// Catches the warning beside the same words in the conversation, and one that hides because of words said earlier.
    func testUnsureWordsThatStandInTheChatAreSettled() {
        func warns(line: Int64) -> Bool {
            let log = ProjectSamples.log(AgentChatPage(rev: "r", items: [AgentChatItem(id: "a", line: line, kind: .user, text: "Hello")]))
            let story = ProjectStory(detail: ProjectDetail(head: ProjectHead(id: "p", name: "Garden site")), unsent: failed(unsure).unsent)
            return story.page(log).rows.contains { if case .project(.unsent) = $0 { true } else { false } }
        }
        XCTAssertFalse(warns(line: 11))
        XCTAssertTrue(warns(line: 10))
    }

    /// Catches "Your answer to" a decision that was answered elsewhere while the page was closed.
    func testTheFieldLeavesADecisionThatWasAnsweredElsewhere() {
        let first = ProjectDecision(n: 1, text: "Keep the blog?")
        var detail = ProjectDetail(head: ProjectHead(id: "p", name: "Garden site"))
        detail.decisions = [first]
        var answer = ProjectOwnAnswer()
        _ = answer.begin(first)
        answer.check(detail)
        answer.check(nil)
        XCTAssertEqual(answer.decision, first, "it is open, or nothing is known")
        detail.decisions = [ProjectDecision(n: 2, text: "Which colour?")]
        answer.check(detail)
        XCTAssertNil(answer.decision)
    }

    /// Catches words for one decision sent as the answer to another.
    func testWordsForOneDecisionDoNotGoToTheNext() {
        let first = ProjectDecision(n: 1, text: "Keep the blog?"), second = ProjectDecision(n: 2, text: "Which colour?")
        var answer = ProjectOwnAnswer()
        XCTAssertFalse(answer.begin(first))
        answer.end()
        XCTAssertFalse(answer.begin(first), "back to the same one: the words stay")
        answer.end()
        XCTAssertTrue(answer.begin(second), "the words go")
        XCTAssertEqual(answer.decision, second)
    }

    /// Catches a refused Archive or Stop all that says nothing, because a question stands over the field.
    func testAFailedActIsSaidBesideEveryCardButTheNotice() throws {
        let decision = ProjectDecision(n: 1, text: "Keep the blog?")
        let notice = ProjectNotice(sign: .stopped, title: "Stopped", text: "", actions: [.goOn])
        XCTAssertFalse(ProjectFront(writing: nil, asked: (.decision(decision), nil), notice: notice).saysFailedActItself, "the question wins")
        XCTAssertFalse(ProjectFront(writing: decision, asked: nil, notice: notice).saysFailedActItself)
        XCTAssertFalse(ProjectFront(writing: nil, asked: nil, notice: nil).saysFailedActItself)
        XCTAssertTrue(ProjectFront(writing: nil, asked: nil, notice: notice).saysFailedActItself)
    }
}
