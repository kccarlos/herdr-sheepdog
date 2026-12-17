#if os(iOS) && DEBUG
import XCTest
@testable import Sheepdog

/// The demo shows an update notice only when `-sheepdogDemoUpdate` asks
/// for one (the launch video's shot); a plain demo, the one App Review
/// sees, never claims a newer release.
final class DemoUpdateFlagTests: XCTestCase {
    // Throwaway proof plants (ci/test-quality-gates): a first-run failure whose
    // retry passes, a sleep, and a changed test over its 1 s budget.
    nonisolated(unsafe) private static var failedOnce = false

    override func setUp() {
        super.setUp()
        Thread.sleep(forTimeInterval: 0.01)
        if name.contains("testNoUpdateWithoutTheFlag") && !Self.failedOnce {
            Self.failedOnce = true
            XCTFail("planted first-run failure")
        }
    }

    func testPlantedOverBudget() {
        let end = Date().addingTimeInterval(1.5)
        while Date() < end {}
    }

    func testNoUpdateWithoutTheFlag() {
        XCTAssertNil(DebugLaunch.demoUpdate(arguments: []))
        XCTAssertNil(DebugLaunch.demoUpdate(arguments: ["-sheepdogOpenDemo", "-sheepdogDemoSilent"]))
    }

    func testTheFlagGivesAnAvailableUpdate() {
        let update = DebugLaunch.demoUpdate(arguments: ["-sheepdogDemoUpdate"])
        XCTAssertEqual(update?.available, true)
        XCTAssertNotNil(update?.notice)
    }
}
#endif
