#if os(iOS)
import XCTest
@testable import Sheepdog
@testable import SheepdogKit

/// A double tap on Send types the line once: `SessionViewModel.sendTyped`
/// refuses a second line while one is in flight, so the daemon gets one
/// `POST /api/turn`. Runs against the offline demo's daemon, whose history
/// keeps one "shepherd" item per request it took. Replaces a UI test that
/// double-tapped Send against a stub daemon.
@MainActor
final class TypedSendDedupTests: XCTestCase {
    func testTwoSendsOfOneLineReachTheDaemonOnce() async throws {
        let model = SessionViewModel.makeDemo()
        model.silentDemo = true // no speech or audio engine in a unit test
        model.start()
        defer { model.leaveDemo() }
        XCTAssertNotNil(model.fleet.current, "the demo computer is there")

        async let first = model.sendTyped("status please")
        async let second = model.sendTyped("status please")
        let results = await [first, second]
        XCTAssertEqual(results.filter { $0 }.count, 1, "one send went out, the other was refused: \(results)")

        let said = model.conversationModel.rows.filter {
            if case let .item(item) = $0 { return item.kind == .shepherd && item.text == "status please" }
            return false
        }
        XCTAssertEqual(said.count, 1, "one line for two taps")
    }
}
#endif
