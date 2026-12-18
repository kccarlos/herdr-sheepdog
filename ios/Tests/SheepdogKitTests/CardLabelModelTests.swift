#if os(iOS)
import XCTest
@testable import Sheepdog
@testable import SheepdogKit

/// The label's own timer, in the app's `CardLabelModel`: it hides the label
/// by itself. (`CardLabelTests` covers the state; this covers that the model
/// schedules the hide.) Replaces a UI test that waited out a real 15 s timer.
@MainActor
final class CardLabelModelTests: XCTestCase {
    private func card(_ id: String) -> ScreenCard {
        ScreenCard(cardID: id, kind: .card, at: nil, title: "Card \(id)", markdown: "- one")
    }

    func testTheLabelHidesByItselfWhenItsTimerEnds() async throws {
        let model = CardLabelModel(duration: .milliseconds(10))
        model.show(card("a"), appActive: true)
        XCTAssertEqual(model.card?.cardID, "a", "shown at once")
        let timer = try XCTUnwrap(model.timer, "showing a card schedules the timer")
        await timer.value
        XCTAssertNil(model.card, "the timer hid it")
    }
}
#endif
