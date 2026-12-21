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
        /// When true, sleeps suspend until `wake(at:)`, so a test can change the pane mid-sleep.
        var gated = false
        private var sleepers: [CheckedContinuation<Void, Never>] = []
        var sleeping: Int { sleepers.count }
        func sleep(_ seconds: Double) async {
            if gated {
                await withCheckedContinuation { sleepers.append($0) }
            } else {
                time += seconds
            }
        }
        func wake(at newTime: Double) {
            time = newTime
            let waiting = sleepers
            sleepers = []
            waiting.forEach { $0.resume() }
        }
    }

    private func untilSleeping(_ clock: Clock, file: StaticString = #filePath, line: UInt = #line) async {
        let deadline = Date().addingTimeInterval(10)
        while clock.sleeping == 0 {
            if Date() > deadline {
                XCTFail("the driver never went to sleep within 10 s", file: file, line: line)
                return
            }
            await Task.yield()
        }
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

    func testRepeatedLayoutPassesMakeNoNewCall() async {
        // The driver takes no keyboard height: PR 6's view passes container and insets without it,
        // so showing the keyboard repeats the same values.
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

    func testAFailedChangeIsReportedAndTheSameSizeIsProposedAgainForTheSamePane() async {
        let (driver, rec, _) = make(scale: 3)
        var failures = 0
        var wanted: VirtualDisplayRequest?
        driver.onFailure = { failures += 1; wanted = $1 }
        rec.failures = 1
        driver.paneChanged(container: pane(390, 763), safeAreaInsets: .init())
        await driver.settle()
        XCTAssertEqual(failures, 1)
        XCTAssertEqual(rec.calls.count, 1)
        // The display that was asked for, so a reconnect can ask for it at once.
        XCTAssertEqual(wanted, rec.calls.first?.first)
        // No retry by itself.
        await driver.settle()
        XCTAssertEqual(rec.calls.count, 1)
        // The identical pane again (a layout pass): the refused display was rolled back, so it is asked for again.
        driver.paneChanged(container: pane(390, 763), safeAreaInsets: .init())
        await driver.settle()
        XCTAssertEqual(rec.calls.count, 2)
        guard rec.calls.count == 2 else { return }
        XCTAssertEqual(rec.calls[1], rec.calls[0])
        XCTAssertEqual(failures, 1)
    }

    func testOnAppliedIsCalledOnSuccessOnly() async {
        let (driver, rec, _) = make(scale: 3)
        var applied: [VirtualDisplaySizer.Proposal] = []
        driver.onApplied = { applied.append($0) }
        rec.failures = 1
        driver.paneChanged(container: pane(390, 763), safeAreaInsets: .init())
        await driver.settle()
        XCTAssertTrue(applied.isEmpty, "a refused change is not applied")
        driver.paneChanged(container: pane(390, 763), safeAreaInsets: .init())
        await driver.settle()
        XCTAssertEqual(applied.count, 1)
        XCTAssertEqual(applied.first?.request, rec.calls.last?.first)
        XCTAssertEqual(applied.first?.residualZoom ?? 0, 0.5, accuracy: 0.001)
    }

    func testAPaneChangeDuringTheSleepRestartsTheWait() async {
        let (driver, rec, clock) = make(scale: 3)
        clock.gated = true
        driver.paneChanged(container: pane(390, 763), safeAreaInsets: .init())
        await untilSleeping(clock)
        // The pane moves 0.2 s in; the first deadline (0.35) passes with no call.
        clock.time = 0.2
        driver.paneChanged(container: pane(750, 369), safeAreaInsets: .init())
        clock.wake(at: 0.35)
        await untilSleeping(clock)
        XCTAssertTrue(rec.calls.isEmpty)
        clock.wake(at: 0.55)
        await driver.settle()
        XCTAssertEqual(rec.calls.count, 1)
        XCTAssertEqual(rec.calls.first?.first?.pointSize, size(1220, 600))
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

    /// The display to connect with (PR 3's connector) is the one the driver
    /// would ask for, from the same pane rule, so marking it applied makes
    /// the first layout pass ask for nothing.
    func testTheConnectTimeRequestIsThePanesDisplay() async {
        let insets = ScreenSizerDriver.PaneInsets(top: 47, bottom: 34)
        let request = ScreenSizerDriver.request(container: pane(390, 844), safeAreaInsets: insets, deviceScale: 3, limits: Self.macLimits)
        XCTAssertEqual(request, VirtualDisplayRequest(pointSize: size(780, 1526), scale: 1))
        let (driver, rec, _) = make(scale: 3)
        driver.markApplied(request)
        driver.paneChanged(container: pane(390, 844), safeAreaInsets: insets)
        await driver.settle()
        XCTAssertTrue(rec.calls.isEmpty)

        var none = Self.macLimits
        none.maximumVirtualDisplays = 0
        XCTAssertNil(ScreenSizerDriver.request(container: pane(390, 844), safeAreaInsets: insets, deviceScale: 3, limits: none))
    }
}
