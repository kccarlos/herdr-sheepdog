#if os(iOS)
import SwiftUI
import UIKit
import XCTest
@testable import Sheepdog
@testable import SheepdogKit

/// The watch's wait, held until the test ends it, so that no test waits.
@MainActor
final class HeldWaits {
    private(set) var started = 0
    private(set) var asked: Duration?
    private var ended = 0
    private var held: [CheckedContinuation<Void, Never>] = []

    nonisolated init() {}

    /// What follows the return runs before the main actor does anything
    /// else: whoever sees `ended` counted sees what the watch did too.
    func wait(_ time: Duration) async {
        asked = time
        await withCheckedContinuation {
            held.append($0)
            started += 1
        }
        ended += 1
    }

    /// Ends every wait held and returns once each has had its look.
    func end() async {
        let due = started
        release()
        await pump("the looks") { ended >= due }
    }

    /// Ends waits as they come until `condition` holds: for something that a
    /// look must bring about, whichever wait it is.
    @discardableResult
    func end(until what: String, file: StaticString = #filePath, line: UInt = #line, _ condition: () -> Bool) async -> Bool {
        await pump(what, file: file, line: line) {
            release()
            return condition()
        }
    }

    /// Also at the end of a test, so that no wait is left hanging.
    func release() {
        let waiting = held
        held = []
        waiting.forEach { $0.resume() }
    }
}

/// The watch the conversation puts on its list, on a small list that is made
/// blank by a gap above its rows. Unlike a scroll from outside, the gap stays:
/// SwiftUI does not take it back.
@MainActor
final class BlankWatchTests: XCTestCase {
    @Observable
    final class Screen {
        var gap: CGFloat = 0
        var blanks = 0
        var scrolling = false
        let waits = HeldWaits()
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
            .blankWatch(watch, canJudge: true, scrolling: screen.scrolling, changes: [], after: .seconds(3), sleep: { await screen.waits.wait($0) }, inFront: { true }, onBlank: { screen.blanks += 1 })
        }
    }

    /// Catches a watch that stopped recording, records one blank twice, or
    /// lost the scroll view it reads.
    func testABlankListIsRecordedOnceForEachBlank() async throws {
        let screen = Screen()
        try await host(screen) { watch in
            XCTAssertNotNil(watch.scrollView)
            guard await pump("the first wait", until: { screen.waits.started > 0 }) else { return }
            await screen.waits.end()
            XCTAssertEqual(screen.waits.asked, .seconds(3))
            XCTAssertEqual(screen.blanks, 0, "with its rows on screen")
            screen.gap = 2000
            guard await screen.waits.end(until: "the blank recorded", { screen.blanks == 1 }) else { return }
            // Anything that starts the wait over looks at the same blank.
            let looks = screen.waits.started
            screen.scrolling.toggle()
            guard await pump("another wait", until: { screen.waits.started > looks }) else { return }
            await screen.waits.end()
            XCTAssertEqual(screen.blanks, 1, "the same blank was recorded again")
            screen.gap = 0
            guard await screen.waits.end(until: "the watch seeing rows", { !watch.rows.recorded }) else { return }
            screen.gap = 2000
            await screen.waits.end(until: "the next blank recorded", { screen.blanks == 2 })
        }
    }

    /// Catches a watch that waits for a scroll to end: iOS 27.2 can report
    /// one that never does.
    func testABlankListIsRecordedWhileAScrollIsReportedUnderWay() async throws {
        let screen = Screen()
        screen.scrolling = true
        try await host(screen) { _ in
            screen.gap = 2000
            await screen.waits.end(until: "the blank recorded", { screen.blanks == 1 })
        }
    }

    /// Catches a record for a page that is blank only for a moment, as one
    /// is between a change and its layout.
    func testABlankShorterThanTheWaitIsNotRecorded() async throws {
        let screen = Screen()
        try await host(screen) { watch in
            var looks = screen.waits.started
            screen.gap = 2000
            guard await pump("the blank's wait", until: { watch.rows.isEmpty && screen.waits.started > looks }) else { return }
            XCTAssertEqual(screen.blanks, 0, "before the wait is over")
            looks = screen.waits.started
            screen.gap = 0
            guard await pump("the rows' wait", until: { !watch.rows.isEmpty && screen.waits.started > looks }) else { return }
            await screen.waits.end()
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
            screen.waits.release()
        }
        guard await pump("the rows", until: { !watch.rows.isEmpty }) else { return }
        await body(watch)
    }
}
#endif
