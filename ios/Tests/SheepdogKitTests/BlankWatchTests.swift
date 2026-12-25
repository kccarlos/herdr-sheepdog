#if os(iOS)
import SwiftUI
import UIKit
import XCTest
@testable import Sheepdog
@testable import SheepdogKit

/// The watch the conversation puts on its list, on a small list that is made
/// blank by a gap above its rows. Unlike a scroll from outside, the gap stays:
/// SwiftUI does not take it back.
@MainActor
final class BlankWatchTests: XCTestCase {
    @Observable
    final class Screen {
        var gap: CGFloat = 0
        var blanks = 0
        var blankAfter: Duration = .milliseconds(300)
        var scrolling = false
    }

    private struct Host: View {
        let screen: Screen
        let watch: BlankWatch

        var body: some View {
            ScrollView {
                VStack(spacing: 0) {
                    Color.clear.frame(height: screen.gap)
                    ForEach(0 ..< 5) { i in
                        Text("row \(i)").frame(height: 50).watchedRow("\(i)", by: watch)
                    }
                }
                .blankProbe(watch)
            }
            .blankWatch(watch, canJudge: true, scrolling: screen.scrolling, changes: [], after: screen.blankAfter, inFront: { true }, onBlank: { screen.blanks += 1 })
        }
    }

    /// Catches a watch that stopped recording, or lost the scroll view it
    /// reads.
    func testABlankListIsRecordedOnceForEachBlank() async throws {
        let screen = Screen()
        try await host(screen) { watch in
            XCTAssertNotNil(watch.scrollView)
            await hold(.milliseconds(900))
            XCTAssertEqual(screen.blanks, 0, "with its rows on screen")
            for blank in 1 ... 2 {
                screen.gap = 2000
                guard await pump("blank \(blank) recorded", until: { screen.blanks == blank }) else { return }
                await hold(.milliseconds(900))
                XCTAssertEqual(screen.blanks, blank, "the same blank was recorded again")
                screen.gap = 0
                guard await pump("the rows again", until: { !watch.rows.isEmpty }) else { return }
                await hold(.milliseconds(900))
            }
        }
    }

    /// Catches a watch that waits for a scroll to end: iOS 27.2 can report
    /// one that never does.
    func testABlankListIsRecordedWhileAScrollIsReportedUnderWay() async throws {
        let screen = Screen()
        screen.scrolling = true
        try await host(screen) { _ in
            screen.gap = 2000
            await pump("the blank recorded", until: { screen.blanks == 1 })
        }
    }

    /// Catches a record for a page that is blank only for a moment, as one
    /// is between a change and its layout.
    func testABlankShorterThanTheWaitIsNotRecorded() async throws {
        let screen = Screen()
        screen.blankAfter = .seconds(2)
        try await host(screen) { watch in
            screen.gap = 2000
            guard await pump("no row on screen", until: { watch.rows.isEmpty }) else { return }
            await hold(.milliseconds(500))
            XCTAssertTrue(watch.rows.isEmpty, "the blank did not last")
            screen.gap = 0
            guard await pump("the rows again", until: { !watch.rows.isEmpty }) else { return }
            await hold(.milliseconds(2500))
            XCTAssertEqual(screen.blanks, 0)
        }
    }

    /// Hosts the list and runs `body` once its rows are on screen.
    private func host(_ screen: Screen, _ body: (BlankWatch) async -> Void) async throws {
        let scene = try XCTUnwrap(UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }.first)
        let watch = BlankWatch()
        let window = UIWindow(windowScene: scene)
        window.frame = CGRect(x: 0, y: 0, width: 402, height: 700)
        window.rootViewController = UIHostingController(rootView: Host(screen: screen, watch: watch))
        window.isHidden = false
        defer {
            window.isHidden = true
            window.rootViewController = nil
        }
        guard await pump("the rows", until: { !watch.rows.isEmpty }) else { return }
        await body(watch)
    }

    /// Runs the screen for this long: for showing that something that waits
    /// its own time did not happen.
    private func hold(_ time: Duration) async {
        let end = ContinuousClock.now + time
        await pump("\(time) to pass", timeout: 30) { ContinuousClock.now >= end }
    }
}
#endif
