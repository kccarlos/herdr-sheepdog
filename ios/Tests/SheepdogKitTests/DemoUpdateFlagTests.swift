#if os(iOS) && DEBUG
import XCTest
@testable import Sheepdog

/// The demo shows an update notice only when `-sheepdogDemoUpdate` asks
/// for one (the launch video's shot); a plain demo, the one App Review
/// sees, never claims a newer release.
final class DemoUpdateFlagTests: XCTestCase {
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
