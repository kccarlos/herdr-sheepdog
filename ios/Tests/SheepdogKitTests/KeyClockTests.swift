@testable import SheepdogKit
import XCTest

/// The bar over time, with a clock of the test's own. What a question stops is in `KeyPadTests`.
final class KeyClockTests: XCTestCase {
    private let works = AgentKeys.front(kind: "claude", state: .working)
    private let waits = AgentKeys.front(kind: "claude", state: .idle)

    func testTheBarFollowsAStateThatLastsAndNeverUnderAFinger() {
        var clock = KeyClock()
        XCTAssertFalse(clock.learns(ask: nil, front: works, at: 0))
        XCTAssertTrue(clock.takes(.plain(.tab), at: 0), "nothing stood there before")
        _ = clock.learns(ask: nil, front: waits, at: 1000)
        XCTAssertFalse(clock.turns(at: 1400))
        _ = clock.learns(ask: nil, front: works, at: 1400)
        XCTAssertFalse(clock.turns(at: 3000), "it was over before it had lasted")
        _ = clock.learns(ask: nil, front: waits, at: 3000)
        XCTAssertEqual(clock.next(after: 3000), 3500)
        clock.touches(true)
        XCTAssertFalse(clock.turns(at: 4000))
        XCTAssertEqual(clock.front, works)
        clock.touches(false)
        XCTAssertTrue(clock.turns(at: 4100))
        XCTAssertEqual(clock.front, waits)
        XCTAssertFalse(clock.takes(.front(.details), at: 9000), "not drawn yet")
        clock.drawn(clock.picture, at: 4100)
        XCTAssertFalse(clock.takes(.front(.details), at: 4599))
        XCTAssertTrue(clock.takes(.front(.details), at: 4600))
    }

    func testAHeldKeyRepeatsAndEndsAfterTenSeconds() {
        var held = KeyRepeat(at: 0)
        XCTAssertEqual(held.beat(at: 399, free: true), .wait)
        XCTAssertEqual(held.beat(at: 400, free: true), .press)
        XCTAssertEqual(held.beat(at: 444, free: true), .wait)
        XCTAssertEqual(held.beat(at: 445, free: false), .wait, "the last one has not left")
        XCTAssertEqual(held.beat(at: 489, free: true), .wait, "and is not made up for")
        XCTAssertEqual(held.beat(at: 490, free: true), .press)
        XCTAssertEqual(held.beat(at: 9999, free: true), .press)
        XCTAssertEqual(held.beat(at: 10000, free: true), .end)
        XCTAssertEqual(KeyEncoding.keys.filter(\.repeats), [.backspace])
        XCTAssertEqual(KeyEncoding.navigation.filter(\.repeats), [.left, .right, .up, .down])
    }
}
