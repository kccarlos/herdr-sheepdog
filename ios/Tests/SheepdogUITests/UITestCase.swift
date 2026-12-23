import XCTest

/// Every UI test class derives from this one, so that asking whether an
/// element can be tapped (`isTappable`) can neither fail a test nor end it.
class UITestCase: XCTestCase {
    /// The failure `isHittable` records, instead of answering false, for an
    /// element without an activation point.
    static let noHitPoint = "Failed to determine hittability"

    nonisolated(unsafe) private static var asking = false
    nonisolated(unsafe) private static var refused = false

    /// `hittable()`, but false when XCTest records `noHitPoint` during it. XCTest's way to
    /// expect a failure will not do (ci-xctest_test.sh refuses it here): with
    /// `continueAfterFailure = false` it ends the test on the spot and calls it passed.
    static func hitTest(_ hittable: () -> Bool) -> Bool {
        asking = true
        refused = false
        defer { asking = false }
        let hit = hittable()
        return hit && !refused
    }

    override func record(_ issue: XCTIssue) {
        if Self.asking, issue.compactDescription.hasPrefix(Self.noHitPoint) {
            Self.refused = true
            return
        }
        super.record(issue)
    }
}

/// The query's own tests; they need no app.
final class HitTestUITests: UITestCase {
    override func setUp() { continueAfterFailure = false }

    /// Catches a hit test that ends the test, or answers true, when an element has no hit point.
    // ui-only: it tests the UI tests' own base class.
    func testAnElementWithoutAHitPointIsNotTappableAndTheTestGoesOn() {
        let hit = Self.hitTest {
            record(XCTIssue(type: .system, compactDescription: "\(Self.noHitPoint) of a button: Activation point invalid"))
            return true
        }
        XCTAssertFalse(hit)
        XCTAssertTrue(Self.hitTest { true }, "the next element is asked afresh")
    }
}
