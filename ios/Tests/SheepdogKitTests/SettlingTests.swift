import XCTest
@testable import SheepdogKit

/// The half second in which a card takes no touch. Keyed on the question alone, a
/// change that comes up under the same question could be approved by a tap meant for
/// the one before.
final class SettlingTests: XCTestCase {
    private func question(_ id: String = "q1", hash: String? = nil, state: PendingEdit.State? = nil) -> PendingAction {
        PendingAction(id: id, paneID: "w1:p1", kind: "answer_prompt", edit: state.map { PendingEdit(state: $0, hash: hash) })
    }

    func testAnswersWaitUntilTheCardStood() {
        var settling = Settling()
        let mark = SettleMark(question())
        XCTAssertTrue(settling.waits(for: mark), "a card that has just come")
        settling.begin()
        settling.stand(mark)
        XCTAssertFalse(settling.waits(for: mark))
    }

    func testEachChangeStartsItAgain() {
        var settling = Settling()
        settling.stand(SettleMark(question(hash: "a", state: .shown)))
        XCTAssertFalse(settling.waits(for: SettleMark(question(hash: "a", state: .shown))))
        XCTAssertTrue(settling.waits(for: SettleMark(question(hash: "b", state: .shown))), "another change under the same question")
        XCTAssertTrue(settling.waits(for: SettleMark(question(hash: "a", state: .partly))), "another state")
        var moved = question(hash: "a", state: .shown)
        moved.edit?.head = "@@ -3,1 +3,1 @@"
        XCTAssertTrue(settling.waits(for: SettleMark(moved)), "the same change, drawn anew")
        XCTAssertTrue(settling.waits(for: SettleMark(question("q2", hash: "a", state: .shown))), "another question")
    }

    /// A comes, B for a moment, and A again: A has just come, whatever stood before.
    func testWhatComesBackStartsAgain() {
        var settling = Settling()
        let a = SettleMark(id: "a")
        settling.stand(a)
        settling.begin() // B
        settling.begin() // A again
        XCTAssertTrue(settling.waits(for: a))
    }
}
