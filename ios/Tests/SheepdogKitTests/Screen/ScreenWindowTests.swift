#if os(iOS)
import RemoteDesktopCore
import XCTest
@testable import Sheepdog
@testable import SheepdogKit

/// The screen in its own iPad window (design PR 11, Q4, board 6): where Show
/// screen opens, how the window gets the Mac's password without it going into
/// the window's saved route, and what a window with nothing to show says.
@MainActor
final class ScreenWindowTests: XCTestCase {
    private let open = ScreenOpen(name: "Studio Mac", hosts: ["192.0.2.10"],
                                  credential: ScreenCredential(account: "someone", password: "not-a-real-password"))

    func testIPadOpensAWindowAndIPhoneAFullScreenCover() {
        XCTAssertEqual(ScreenPlacement(supportsMultipleWindows: true), .window)
        XCTAssertEqual(ScreenPlacement(supportsMultipleWindows: false), .cover)
    }

    func testTheRouteNamesTheComputerOnlyAndTheWindowTakesTheCredentialOnce() throws {
        let windows = ScreenWindows()
        let route = windows.hand(open, computerID: "mac-1")
        XCTAssertEqual(route, ScreenWindowRoute(computerID: "mac-1"))
        // iPadOS saves a window's value to restore it: never the account or the password.
        let saved = String(decoding: try JSONEncoder().encode(route), as: UTF8.self)
        XCTAssertFalse(saved.contains("not-a-real-password"))
        XCTAssertFalse(saved.contains("someone"))
        let taken = windows.take(route)
        XCTAssertEqual(taken?.open.credential, open.credential)
        XCTAssertNil(windows.take(route), "a restored or second copy of the window gets nothing")
        _ = taken
    }

    func testAMacAlreadyOnScreenKeepsNoSecondPassword() {
        let windows = ScreenWindows()
        let route = windows.hand(open, computerID: "mac-1")
        let taken = windows.take(route)
        XCTAssertNotNil(taken)
        // Show screen again: iPadOS brings the open window forward; nothing waits for it.
        _ = windows.hand(open, computerID: "mac-1")
        XCTAssertNil(windows.take(route))
        windows.closed(route)
        XCTAssertNotNil(windows.take(windows.hand(open, computerID: "mac-1")), "after closing, it opens again")
        _ = taken
    }

    /// A window that went without `onDisappear` (a swipe, iPadOS discarding
    /// it) must not leave its Mac marked as showing: the next Show screen
    /// would open on "This screen session has ended".
    func testAWindowGoneWithoutClosingDoesNotStopTheNextOpen() {
        let windows = ScreenWindows()
        let route = windows.hand(open, computerID: "mac-1")
        do { XCTAssertNotNil(windows.take(route)) }   // the window's state is gone; `closed` never ran
        XCTAssertNotNil(windows.take(windows.hand(open, computerID: "mac-1")))
    }

    func testClosingAWindowDropsAPasswordItNeverTook() {
        let windows = ScreenWindows()
        let route = windows.hand(open, computerID: "mac-1")
        windows.closed(route)
        XCTAssertNil(windows.take(route))
    }

    func testTwoMacsHaveAWindowEach() {
        let windows = ScreenWindows()
        let first = windows.hand(open, computerID: "mac-1")
        let second = windows.hand(open, computerID: "mac-2")
        XCTAssertNotEqual(first, second)
        XCTAssertNotNil(windows.take(first))
        XCTAssertNotNil(windows.take(second))
    }

    // MARK: Logging every display change (no reconnect storm on rotation or split view)

    private final class Recorder: DisplayConfiguration, @unchecked Sendable {
        var calls: [[VirtualDisplayRequest]] = []
        var refuse = false
        var limits: DisplayConfigurationLimits { ScreenConnector.highPerformanceLimits }
        func setVirtualDisplays(_ requests: [VirtualDisplayRequest]) async throws {
            calls.append(requests)
            if refuse { throw ConnectionFailure.busy(detail: "another viewer") }
        }
        func selectPhysicalDisplays(_ selection: PhysicalDisplaySelection) async throws {}
    }

    private final class Lines: @unchecked Sendable { var all: [String] = [] }

    func testEverySetVirtualDisplaysCallIsLoggedWithItsSize() async throws {
        let recorder = Recorder()
        let lines = Lines()
        let logged = ScreenLoggedDisplays(recorder) { lines.all.append($0) }
        let landscape = VirtualDisplayRequest(pointSize: PixelSize(width: 1180, height: 820), scale: 2)
        let portrait = VirtualDisplayRequest(pointSize: PixelSize(width: 1502, height: 2160), scale: 1)
        try await logged.setVirtualDisplays([landscape])
        try await logged.setVirtualDisplays([portrait])
        XCTAssertEqual(recorder.calls, [[landscape], [portrait]])
        XCTAssertEqual(lines.all, ["screen sizer call=1 ask=1180x820@2x", "screen sizer call=1 done",
                                   "screen sizer call=2 ask=1502x2160@1x", "screen sizer call=2 done"])
        XCTAssertEqual(logged.limits, recorder.limits)
    }

    func testARefusedDisplayChangeIsLoggedAndStillThrown() async {
        let recorder = Recorder()
        recorder.refuse = true
        let lines = Lines()
        let logged = ScreenLoggedDisplays(recorder) { lines.all.append($0) }
        do {
            try await logged.setVirtualDisplays([VirtualDisplayRequest(pointSize: PixelSize(width: 1180, height: 1640), scale: 1)])
            XCTFail("the refusal must reach the sizer driver")
        } catch {}
        XCTAssertEqual(lines.all.first, "screen sizer call=1 ask=1180x1640@1x")
        XCTAssertTrue(lines.all.last?.hasPrefix("screen sizer call=1 failed=") ?? false, "\(lines.all)")
    }

    func testTheDisplayTheMacMadeIsLoggedInPointsAndPixels() {
        let display = RemoteDisplay(id: DisplayID(1), name: "Virtual", kind: .virtual,
                                    frameInDesktop: PixelRect(x: 0, y: 0, width: 2360, height: 1640), scale: 2)
        XCTAssertEqual(ScreenSessionLog.shown(display), "screen display shown=1180x820@2x pixels=2360x1640")
    }
}
#endif
