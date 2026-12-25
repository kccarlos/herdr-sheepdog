#if os(iOS)
import SwiftUI
import UIKit
import XCTest
@testable import Sheepdog
@testable import SheepdogKit

/// The conversation list hosted in a window, laid out as `PhoneRootView`
/// lays it out: the agent strip above it takes some of its height.
@MainActor
final class ConversationListTests: XCTestCase {
    @Observable
    final class Screen {
        var rows: [TimelineRow] = []
        var strip = false
        var older = false
        /// An earlier page on its way.
        var page: CheckedContinuation<Void, Never>?
        /// Another screen over the conversation.
        var covered = false
        var blankAfter: Duration = .seconds(3)
        var blanks = 0
        /// Stands in for the test host's own state, which is the machine's.
        var inFront = true
    }

    private struct Host: View {
        let screen: Screen
        let animated: Bool

        var body: some View {
            @Bindable var screen = screen
            NavigationStack {
                VStack(spacing: 0) {
                    if screen.strip { Color.clear.frame(height: 50) }
                    ConversationView(rows: screen.rows, voiceName: "Sheepdog", canLoadOlder: screen.older, loadOlder: {
                        await withCheckedContinuation { screen.page = $0 }
                    }, ask: { _ in }, blankAfter: screen.blankAfter, onBlank: { screen.blanks += 1 }, inFront: { screen.inFront })
                        .frame(maxHeight: .infinity)
                }
                .toolbar(.hidden, for: .navigationBar)
                .navigationDestination(isPresented: $screen.covered) { Text("Another screen") }
            }
            .transaction {
                guard !animated else { return }
                $0.disablesAnimations = true
                $0.animation = nil
            }
        }
    }

    /// Catches a blank conversation after a launch with no cache: the empty
    /// state ("Just talk") was measured as one of the lazy stack's rows, so
    /// the history that replaced it got a list much taller than its rows,
    /// scrolled to an end with nothing drawn there. It takes the right
    /// number of rows: at 402x700 pt these were blank. Without animations,
    /// as under `-sheepdogNoAnimations`, where CI saw it.
    func testTheFirstHistoryShowsItsNewestRow() async throws {
        for count in [4, 9, 10] {
            guard try await showsNewestRow([], then: history(count), animated: false) else { return }
        }
    }

    /// The same with animations, and the history there before the screen's
    /// first turn is over. Catches the first rows' scroll being animated: it
    /// left about one list in three short of its end or past it, hence the
    /// repeats.
    // slow: ten screens, one after the other: hosted at once, none went wrong
    func testAHistoryInTheScreensFirstTurnShowsItsNewestRow() async throws {
        for _ in 1 ... 10 {
            guard try await showsNewestRow([], then: history(40), animated: true) else { return }
        }
    }

    /// The same with a few cached rows on screen first: the scroll from
    /// them to a whole history must not be animated either.
    // slow: ten screens, one after the other, as above
    func testAHistoryAfterAShortCacheShowsItsNewestRow() async throws {
        let rows = history(200)
        for _ in 1 ... 10 {
            guard try await showsNewestRow(Array(rows.prefix(5)), then: rows, animated: true) else { return }
        }
    }

    /// Catches a blank conversation when the history spans several days: with
    /// each day's rows in their own list, the end it scrolled to had nothing
    /// drawn, likely because the lazy stack guessed the height of the days
    /// it had not drawn wrong. It takes the right number of rows a day: 6 days with
    /// 10 to 25 rows on the newest were blank.
    func testAHistoryOfSeveralDaysShowsItsNewestRow() async throws {
        let rows = history(200, days: 6, newestDay: 16)
        _ = try await showsNewestRow(Array(rows.suffix(5)), then: rows, animated: true)
    }

    /// Catches a reader who went on to the newest row while an earlier page
    /// was on its way being taken back to where the load started.
    func testAnEarlierPageLeavesAReaderWhoScrolledAway() async throws {
        let rows = history(80), screen = Screen()
        screen.older = true
        _ = try await showsNewestRow([], then: Array(rows.suffix(40)), animated: true, on: screen) { list in
            list.setContentOffset(CGPoint(x: 0, y: -list.adjustedContentInset.top), animated: false)
            await pumpPastQueuedWork()
            list.refreshControl?.sendActions(for: .valueChanged)
            guard await pump("the load", until: { screen.page != nil }) else { return }
            list.setContentOffset(CGPoint(x: 0, y: list.contentSize.height - list.bounds.height), animated: false)
            guard await pump("the newest row again", until: { showsItsEnd(list) }) else { return }
            let height = list.contentSize.height
            screen.rows = rows
            screen.page?.resume()
            guard await pump("the earlier rows", until: { list.contentSize.height > height + 500 }) else { return }
            for _ in 1 ... 5 { await pumpPastQueuedWork() }
            XCTAssertTrue(showsItsEnd(list), "the reader was taken to \(list.contentOffset.y) of \(list.contentSize.height)")
        }
    }

    /// Catches a blank page leaving no trace, one blank counted again and
    /// again, and a later one not counted.
    func testAListWithNoRowOnScreenIsRecordedOnceForEachBlank() async throws {
        let screen = Screen()
        screen.blankAfter = .milliseconds(300)
        _ = try await showsNewestRow([], then: history(40), animated: false, on: screen) { list in
            print("test host application state: \(UIApplication.shared.applicationState.rawValue)")
            // Not while the app is out of sight.
            screen.inFront = false
            scrollPastTheRows(list)
            await hold(.milliseconds(900))
            XCTAssertEqual(screen.blanks, 0, "recorded while not in front")
            scrollBackToTheRows(list)
            guard await pump("the rows again", until: { showsItsEnd(list) }) else { return }
            await hold(.milliseconds(100))
            screen.inFront = true
            for blank in 1 ... 2 {
                // What the two blank pages looked like: the list scrolled
                // past everything it has drawn.
                scrollPastTheRows(list)
                guard await pump(
                    "blank \(blank) recorded (at \(Int(list.contentOffset.y))/\(Int(list.contentSize.height)), drawn \(spaceBelowTheLastDrawn(in: list).map { Int($0) } ?? -1))",
                    until: {
                        // The lazy stack may move the list once more as it
                        // measures its rows: that is not the page under test.
                        if screen.blanks < blank, spaceBelowTheLastDrawn(in: list) != nil { scrollPastTheRows(list) }
                        return screen.blanks == blank
                    }
                ) else { return }
                XCTAssertNil(spaceBelowTheLastDrawn(in: list), "rows on screen at blank \(blank)")
                await hold(.milliseconds(900))
                XCTAssertEqual(screen.blanks, blank, "the same blank was recorded again")
                scrollBackToTheRows(list)
                guard await pump("the rows again", until: { showsItsEnd(list) }) else { return }
                await hold(.milliseconds(100))
            }
        }
    }

    /// Catches a false alarm: a record while the history is on its way,
    /// while the reader moves through it, when the rows are swapped under
    /// the list, or around another screen covering it.
    func testAListThatLoadsMovesOrIsCoveredIsNotRecorded() async throws {
        let screen = Screen()
        screen.blankAfter = .milliseconds(300)
        // Longer than the wait, as each state below is held.
        let wait = Duration.milliseconds(900)
        screen.older = true
        _ = try await showsNewestRow([], then: history(40), animated: true, on: screen) { list in
            await hold(wait)
            XCTAssertEqual(screen.blanks, 0, "at the newest row")
            list.setContentOffset(CGPoint(x: 0, y: -list.adjustedContentInset.top), animated: false)
            await hold(wait)
            XCTAssertEqual(screen.blanks, 0, "at the first row")
            screen.rows = history(12, days: 3, newestDay: 4)
            await hold(wait)
            XCTAssertEqual(screen.blanks, 0, "after other rows came in")
            screen.covered = true
            await hold(wait)
            XCTAssertEqual(screen.blanks, 0, "under another screen")
            screen.covered = false
            await hold(wait)
            XCTAssertEqual(screen.blanks, 0, "back from another screen")
            screen.rows = []
            await hold(wait)
            XCTAssertEqual(screen.blanks, 0, "with no messages yet")
            screen.rows = history(200)
            await hold(wait)
            XCTAssertEqual(screen.blanks, 0, "after the history of a launch")
        }
    }

    /// Catches a record for a page that is blank only for a moment, as one
    /// is between a change and its layout.
    func testABlankShorterThanTheWaitIsNotRecorded() async throws {
        let screen = Screen()
        screen.blankAfter = .seconds(2)
        _ = try await showsNewestRow([], then: history(40), animated: false, on: screen) { list in
            scrollPastTheRows(list)
            guard await pump("nothing drawn", until: { spaceBelowTheLastDrawn(in: list) == nil }) else { return }
            await hold(.milliseconds(100))
            scrollBackToTheRows(list)
            guard await pump("the rows again", until: { showsItsEnd(list) }) else { return }
            await hold(.milliseconds(2500))
            XCTAssertEqual(screen.blanks, 0)
        }
    }

    /// Puts the list past everything it has drawn, with room below so that
    /// a later layout does not take it back to its end.
    private func scrollPastTheRows(_ list: UIScrollView) {
        list.contentInset.bottom = 3 * list.bounds.height
        list.setContentOffset(CGPoint(x: 0, y: list.contentSize.height + list.bounds.height), animated: false)
    }

    private func scrollBackToTheRows(_ list: UIScrollView) {
        list.contentInset.bottom = 0
        list.setContentOffset(CGPoint(x: 0, y: list.contentSize.height - list.bounds.height), animated: false)
    }

    /// Runs the screen for this long: only for showing that something that
    /// waits its own time did not happen.
    private func hold(_ time: Duration) async {
        let end = ContinuousClock.now + time
        await pump("\(time) to pass", timeout: 30) { ContinuousClock.now >= end }
    }

    /// Hosts a 402x700 pt screen with the cached rows and gives it the
    /// history: in its first turn when animated, else once it is drawn.
    private func showsNewestRow(
        _ cached: [TimelineRow], then rows: [TimelineRow], animated: Bool,
        on screen: Screen = Screen(), and next: (UIScrollView) async -> Void = { _ in }
    ) async throws -> Bool {
        let scene = try XCTUnwrap(UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }.first)
        screen.rows = cached
        let window = UIWindow(windowScene: scene)
        window.frame = CGRect(x: 0, y: 0, width: 402, height: 700)
        window.rootViewController = UIHostingController(rootView: Host(screen: screen, animated: animated))
        window.isHidden = false
        defer {
            window.isHidden = true
            window.rootViewController = nil
        }
        window.layoutIfNeeded()
        let list = try XCTUnwrap(findSubview(ofType: UIScrollView.self, in: window))
        if !animated { await pumpPastQueuedWork() }
        // The state and the history answer within one frame.
        screen.strip = true
        if !animated { window.layoutIfNeeded() }
        screen.rows = rows
        // Laying out here by hand would hide what the animation does.
        if !animated { await pumpPastQueuedWork { window.layoutIfNeeded() } }
        // A scroll on its way past the end is in the right place for a
        // moment: the list has to be there and stand still.
        var place = CGPoint.zero, still = 0
        let shown = await pump("the newest of \(rows.count) rows at the bottom of the list (content \(list.contentSize.height), offset \(list.contentOffset.y))") {
            let now = CGPoint(x: list.contentSize.height, y: list.contentOffset.y)
            still = showsItsEnd(list) && now == place ? still + 1 : 0
            place = now
            return still == 5
        }
        if shown { await next(list) }
        return shown
    }

    private func showsItsEnd(_ list: UIScrollView) -> Bool {
        let end = max(-list.adjustedContentInset.top, list.contentSize.height + list.adjustedContentInset.bottom - list.bounds.height)
        guard let space = spaceBelowTheLastDrawn(in: list) else { return false }
        return (0 ... 60).contains(space) && abs(list.contentOffset.y - end) <= 2
    }

    /// From the lowest text or shape on screen to the bottom of the list;
    /// nil when nothing is drawn.
    private func spaceBelowTheLastDrawn(in list: UIScrollView) -> CGFloat? {
        var lowest: CGFloat?
        func walk(_ layer: CALayer) {
            guard !layer.isHidden else { return }
            if layer !== list.layer, layer.contents != nil || layer.backgroundColor != nil {
                let frame = layer.convert(layer.bounds, to: list.layer)
                if frame.width > 20, frame.height > 4, frame.height < list.bounds.height, frame.intersects(list.bounds) {
                    lowest = max(lowest ?? frame.maxY, frame.maxY)
                }
            }
            layer.sublayers?.forEach(walk)
        }
        walk(list.layer)
        return lowest.map { list.bounds.maxY - $0 }
    }

    private func findSubview<T: UIView>(ofType type: T.Type, in view: UIView) -> T? {
        if let match = view as? T { return match }
        for child in view.subviews {
            if let match = findSubview(ofType: type, in: child) { return match }
        }
        return nil
    }

    /// Rows in time order from a fixed noon, so no test depends on the time
    /// it runs at: 10 s apart, or over `days` days with `newestDay` rows on
    /// the last one, from 8:00.
    private func history(_ count: Int, days: Int = 1, newestDay: Int = 0) -> [TimelineRow] {
        let noon = Calendar.current.startOfDay(for: Date(timeIntervalSince1970: 1_790_000_000)).addingTimeInterval(12 * 3600)
        let earlier = count - newestDay
        let step = days == 1 ? 10 : (Double(days - 1) * 24 - 14) * 3600 / Double(earlier)
        func time(_ i: Int) -> Date {
            guard i > earlier else { return noon.addingTimeInterval(Double(i) * step) }
            return noon.addingTimeInterval((Double(days - 1) * 24 - 4) * 3600 + Double(i))
        }
        var items = (1 ..< count).map { i -> ConversationItem in
            let id = Int64(i), at = time(i)
            switch i % 4 {
            case 1: return ConversationItem(id: id, ts: at, kind: .shepherd, text: "what is going on", via: "typed")
            case 2: return ConversationItem(id: id, ts: at, kind: .dog, text: "No agents are running right now. Start one in herdr and I will keep an eye on it for you.")
            case 3: return ConversationItem(id: id, ts: at, kind: .approval, text: "qa asks to run printf.", agent: "qa", pendingID: "p\(i)", answered: false, resolution: .cancelled)
            default: return ConversationItem(id: id, ts: at, kind: .push, text: "qa has gone away; its pane closed.", agent: "qa")
            }
        }
        items.append(ConversationItem(id: Int64(count), ts: time(count), kind: .notice, text: "Sheepdog started."))
        return ConversationTimeline.rows(history: items, live: [])
    }
}
#endif
