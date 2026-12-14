import RemoteDesktopCore
import RemoteDesktopInteraction
import XCTest
@testable import SheepdogKit

/// The display sizer driver: pane changes become one setVirtualDisplays call
/// after the debounce, with a fake clock and a recording configuration.
@MainActor
final class ScreenSizerDriverTests: XCTestCase {
    private static let macLimits = DisplayConfigurationLimits(
        maximumVirtualDisplays: 1,
        minimumPointSize: PixelSize(width: 200, height: 200),
        minimumHiDPIPointSize: PixelSize(width: 800, height: 600),
        maximumPixelSize: PixelSize(width: 3840, height: 2160),
        canSelectPhysicalDisplays: false
    )

    private final class Recorder: DisplayConfiguration, @unchecked Sendable {
        let limits: DisplayConfigurationLimits
        private(set) var calls: [[VirtualDisplayRequest]] = []
        private(set) var callTimes: [Double] = []
        var failures = 0
        var clock: Clock?
        init(limits: DisplayConfigurationLimits) { self.limits = limits }
        func setVirtualDisplays(_ requests: [VirtualDisplayRequest]) async throws {
            calls.append(requests)
            callTimes.append(clock?.time ?? 0)
            if failures > 0 { failures -= 1; throw TestError.refused }
        }
        func selectPhysicalDisplays(_ selection: PhysicalDisplaySelection) async throws {}
    }

    private enum TestError: Error { case refused }

    private final class Clock: @unchecked Sendable {
        var time = 0.0
        func sleep(_ seconds: Double) async { time += seconds }
    }

    private func make(scale: Double, limits: DisplayConfigurationLimits = macLimits)
        -> (ScreenSizerDriver, Recorder, Clock) {
        let recorder = Recorder(limits: limits)
        let clock = Clock()
        recorder.clock = clock
        let driver = ScreenSizerDriver(
            configuration: recorder, deviceScale: scale,
            now: { clock.time }, sleep: { await clock.sleep($0) }
        )
        return (driver, recorder, clock)
    }

    private func size(_ w: Int, _ h: Int) -> PixelSize { PixelSize(width: w, height: h) }
    private func pane(_ w: Double, _ h: Double) -> CGSize { CGSize(width: w, height: h) }

    func testOnePaneChangeMakesOneCallAfterTheDebounce() async {
        let (driver, rec, clock) = make(scale: 3)
        driver.paneChanged(container: pane(390, 763), safeAreaInsets: .init())
        XCTAssertTrue(rec.calls.isEmpty, "nothing before the pane has been still")
        await driver.settle()
        XCTAssertEqual(rec.calls.count, 1)
        XCTAssertEqual(rec.callTimes[0], 0.35, accuracy: 0.001)
        XCTAssertEqual(clock.time, 0.35, accuracy: 0.001)
    }

    func testAStormOfResizesMakesOneCall() async {
        let (driver, rec, clock) = make(scale: 2)
        for step in 0..<20 {
            clock.time = Double(step) * 0.02
            driver.paneChanged(container: pane(700 + Double(step) * 20, 900), safeAreaInsets: .init())
        }
        await driver.settle()
        XCTAssertEqual(rec.calls.count, 1)
        XCTAssertGreaterThanOrEqual(rec.callTimes[0], 0.38 + 0.35 - 0.001)
    }

    func testTheConnectTimeRequestIsNotAskedForAgain() async throws {
        let (driver, rec, _) = make(scale: 3)
        let request = VirtualDisplayRequest(pointSize: size(780, 1526), scale: 1)
        driver.markApplied(request)
        driver.paneChanged(container: pane(390, 763), safeAreaInsets: .init())
        await driver.settle()
        XCTAssertTrue(rec.calls.isEmpty)
        // A rotation is news.
        driver.paneChanged(container: pane(750, 369), safeAreaInsets: .init())
        await driver.settle()
        XCTAssertEqual(rec.calls.count, 1)
    }

    func testTheKeyboardNeverProposes() async {
        // The view reports its container and the safe-area insets without the keyboard, so showing
        // and hiding it repeats the same values.
        let (driver, rec, _) = make(scale: 3)
        driver.paneChanged(container: pane(390, 844), safeAreaInsets: .init(top: 47, bottom: 34))
        await driver.settle()
        XCTAssertEqual(rec.calls.count, 1)
        for _ in 0..<3 {
            driver.paneChanged(container: pane(390, 844), safeAreaInsets: .init(top: 47, bottom: 34))
            await driver.settle()
        }
        XCTAssertEqual(rec.calls.count, 1)
        // A rotation with the keyboard up still counts.
        driver.paneChanged(container: pane(844, 390), safeAreaInsets: .init(top: 0, leading: 47, bottom: 21, trailing: 47))
        await driver.settle()
        XCTAssertEqual(rec.calls.count, 2)
    }

    func testRotationAsksForTheSizesOfTheDesign() async {
        // The iPhone 13 (3x) and the 11-inch iPad (2x) with a Mac's limits.
        let cases: [(scale: Double, w: Double, h: Double, size: PixelSize, displayScale: Int)] = [
            (3, 390, 763, size(780, 1526), 1),
            (3, 750, 369, size(1220, 600), 2),
            (2, 1180, 820, size(1180, 820), 2),
            (2, 820, 1180, size(1502, 2160), 1),
            (2, 590, 820, size(1180, 1640), 1),
            (2, 320, 820, size(640, 1640), 1),
        ]
        for c in cases {
            let (driver, rec, _) = make(scale: c.scale)
            driver.paneChanged(container: pane(c.w, c.h), safeAreaInsets: .init())
            await driver.settle()
            XCTAssertEqual(rec.calls.count, 1, "\(c)")
            XCTAssertEqual(rec.calls.first?.count, 1)
            XCTAssertEqual(rec.calls.first?.first?.pointSize, c.size, "\(c)")
            XCTAssertEqual(rec.calls.first?.first?.scale, c.displayScale, "\(c)")
        }
    }

    func testInsetsShrinkThePane() async {
        let (driver, rec, _) = make(scale: 3)
        driver.paneChanged(container: pane(390, 844), safeAreaInsets: .init(top: 47, bottom: 34))
        await driver.settle()
        // 390 x 763 once the insets are gone.
        XCTAssertEqual(rec.calls.first?.first?.pointSize, size(780, 1526))
    }

    func testAFailedChangeIsReportedAndTheSameSizeCanBeTriedAgain() async {
        let (driver, rec, _) = make(scale: 3)
        var failures = 0
        driver.onFailure = { _ in failures += 1 }
        rec.failures = 1
        driver.paneChanged(container: pane(390, 763), safeAreaInsets: .init())
        await driver.settle()
        XCTAssertEqual(failures, 1)
        driver.paneChanged(container: pane(391, 763), safeAreaInsets: .init())
        await driver.settle()
        XCTAssertEqual(rec.calls.count, 2, "the failed size is proposed again")
    }

    func testNothingIsCalledAfterStop() async {
        let (driver, rec, _) = make(scale: 3)
        driver.paneChanged(container: pane(390, 763), safeAreaInsets: .init())
        driver.stop()
        await driver.settle()
        driver.paneChanged(container: pane(750, 369), safeAreaInsets: .init())
        await driver.settle()
        XCTAssertTrue(rec.calls.isEmpty)
    }

    func testNoCallWhenTheSessionCannotMakeVirtualDisplays() async {
        var limits = Self.macLimits
        limits.maximumVirtualDisplays = 0
        let (driver, rec, _) = make(scale: 3, limits: limits)
        driver.paneChanged(container: pane(390, 763), safeAreaInsets: .init())
        await driver.settle()
        XCTAssertTrue(rec.calls.isEmpty)
    }
}
