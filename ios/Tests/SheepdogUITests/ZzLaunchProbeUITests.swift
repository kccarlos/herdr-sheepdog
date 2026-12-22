import XCTest

/// Throwaway: one app launch, nothing else.
final class ZzLaunchProbeUITests: XCTestCase {
    func testLaunch() {
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogDemoSilent", "-sheepdogNoAnimations"]
        app.launch()
        XCTAssertEqual(app.state, .runningForeground)
        app.terminate()
    }
}
