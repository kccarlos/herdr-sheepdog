import XCTest

/// The tap helpers themselves; needs no app.
final class TapHelperTests: XCTestCase {
    private var reachedTheEnd = false

    override func setUpWithError() throws {
        continueAfterFailure = false
    }

    override func tearDown() {
        // Not an assertion: after an expected failure ended the test, XCTest
        // drops those too.
        precondition(reachedTheEnd, "the test ended early")
        super.tearDown()
    }

    /// A hittability failure inside `isTappable` must not end the test: the
    /// test then counted as passed, with the rest of its checks never run.
    func testAnIgnoredHittabilityFailureDoesNotEndTheTest() {
        // Any failure of XCUITest's own, with those words in its message.
        let missing = XCUIApplication(bundleIdentifier: "com.apple.springboard").buttons["determine hittability"]
        HittabilityFailures.ignored { missing.tap() }
        reachedTheEnd = true
    }
}
