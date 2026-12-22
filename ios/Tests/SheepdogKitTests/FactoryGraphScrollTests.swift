#if os(iOS)
import UIKit
import XCTest
@testable import Sheepdog
@testable import SheepdogKit

/// The graph window's scroll view keeps its place over a refresh.
@MainActor
final class FactoryGraphScrollTests: XCTestCase {
    /// VoiceOver and the status bar scroll without a drag. Catches a refresh
    /// that goes back to the opening view then.
    func testARefreshKeepsAPlaceReachedWithoutADrag() {
        let specs = (1...160).map { GT("T\($0)", $0 == 160 ? "owner_answer" : "queued") }
        let graph = GraphFixtures.graph(specs, .notDone)
        let layout = FactoryGraphLayout(graph: graph, metrics: .init(availableWidth: 390))
        let view = FactoryGraphScrollView(page: UIView())
        view.frame = CGRect(x: 0, y: 0, width: 390, height: 700)
        func refresh() {
            view.show(graph, layout, filter: .notDone, highlighted: nil, fits: 0)
            view.layoutIfNeeded()
        }
        refresh()
        let opening = view.contentOffset
        XCTAssertGreaterThan(opening.y, 700, "opens far down, on the task that needs you")
        refresh()
        XCTAssertEqual(view.contentOffset, opening)

        view.contentOffset = .zero
        refresh()
        XCTAssertEqual(view.contentOffset, .zero, "the refresh moves nothing")
    }
}
#endif
