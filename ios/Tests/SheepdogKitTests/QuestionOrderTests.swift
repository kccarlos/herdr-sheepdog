import SheepdogKit
import XCTest

final class QuestionOrderTests: XCTestCase {
    private func q(_ id: String) -> PendingAction {
        PendingAction(id: id, paneID: "p-" + id, kind: "answer_prompt", options: [PendingOption(index: 1, label: "Yes")], agent: id)
    }

    /// The age decides, not the computer: until now the current computer's came first.
    func testOldestFirstWhateverTheComputer() {
        let asked = ["work2": 20.0, "home1": 10, "work1": 5, "home2": 30]
        let ordered = QuestionOrder.oldestFirst(["old", "work2", "home1", "older", "work1", "home2"]) { asked[$0].map { Date(timeIntervalSince1970: $0) } }
        XCTAssertEqual(ordered, ["work1", "home1", "work2", "home2", "old", "older"], "without a time: last, in the order they came")
    }

    func testTheVoicesSettledQuestionStaysInFrontUntilItGoes() {
        let open = [q("b"), q("c")]
        XCTAssertEqual(QuestionOrder.floating(open: open, voice: q("a"), voiceSettled: true).map(\.id), ["a", "b", "c"])
        XCTAssertEqual(QuestionOrder.floating(open: open, voice: q("a"), voiceSettled: false).map(\.id), ["b", "c"], "an open voice question is among `open` already")
        XCTAssertEqual(QuestionOrder.floating(open: open, voice: q("b"), voiceSettled: true).map(\.id), ["b", "c"], "no duplicate")
        XCTAssertEqual(QuestionOrder.floating(open: open, voice: nil, voiceSettled: false).map(\.id), ["b", "c"])
    }
}
