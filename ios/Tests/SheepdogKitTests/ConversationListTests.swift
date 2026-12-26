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
    @MainActor @Observable
    final class Screen {
        var rows: [TimelineRow] = []
        var strip = false
        var older = false
        /// An earlier page on its way.
        var page: CheckedContinuation<Void, Never>?
        /// Another screen over the conversation.
        var covered = false
        let waits = HeldWaits()
        let watch = BlankWatch()
        var blanks = 0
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
                    }, ask: { _ in }, blankSleep: { await screen.waits.wait($0) }, onBlank: { screen.blanks += 1 }, inFront: { true }, watch: screen.watch)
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

    /// Catches a false alarm: a record while the reader moves through the
    /// history, or when the rows are swapped under the list.
    func testAListThatMovesOrGetsOtherRowsIsNotRecorded() async throws {
        let screen = Screen()
        screen.older = true
        _ = try await showsNewestRow([], then: history(20), animated: true, on: screen) { list in
            guard await pump("the first wait", until: { screen.waits.started > 0 && !screen.watch.rows.isEmpty }) else { return }
            await expectNoRecord(screen, "at the newest row")
            list.setContentOffset(CGPoint(x: 0, y: -list.adjustedContentInset.top), animated: false)
            await pumpPastQueuedWork()
            await expectNoRecord(screen, "at the first row")
            let height = list.contentSize.height, looks = screen.waits.started
            screen.rows = history(12, days: 3, newestDay: 4)
            guard await pump("the other rows", until: {
                list.contentSize.height != height && !screen.watch.rows.isEmpty && screen.waits.started > looks
            }) else { return }
            await expectNoRecord(screen, "after other rows came in")
            XCTAssertEqual(screen.waits.asked, .seconds(3), "the list was never looked at")
        }
    }

    /// Catches a false alarm while the history is on its way.
    func testAListWaitingForItsHistoryIsNotRecorded() async throws {
        let screen = Screen()
        screen.older = true
        _ = try await showsNewestRow([], then: history(20), animated: true, on: screen) { list in
            let height = list.contentSize.height
            screen.rows = []
            guard await pump("the empty state", until: { list.contentSize.height != height }) else { return }
            await pumpPastQueuedWork()
            await expectNoRecord(screen, "with no messages yet")
            let looks = screen.waits.started
            screen.rows = history(30)
            guard await pump("the end of the history", until: {
                showsItsEnd(list) && !screen.watch.rows.isEmpty && screen.waits.started > looks
            }) else { return }
            await expectNoRecord(screen, "after the history of a launch")
            XCTAssertEqual(screen.waits.asked, .seconds(3), "the list was never looked at")
        }
    }

    /// Catches a false alarm around another screen covering the list.
    func testACoveredListIsNotRecorded() async throws {
        let screen = Screen()
        _ = try await showsNewestRow([], then: history(20), animated: true, on: screen) { list in
            // The push and the pop take their time otherwise.
            @MainActor func cover(_ covered: Bool) async {
                UIView.setAnimationsEnabled(false)
                defer { UIView.setAnimationsEnabled(true) }
                screen.covered = covered
                await pump("the list \(covered ? "covered" : "back")") {
                    if covered { return list.window == nil }
                    return list.window != nil && !screen.watch.rows.isEmpty
                }
            }
            guard await pump("the first wait", until: { screen.waits.started > 0 && !screen.watch.rows.isEmpty }) else { return }
            await cover(true)
            await expectNoRecord(screen, "under another screen")
            await cover(false)
            await expectNoRecord(screen, "back from another screen")
            XCTAssertEqual(screen.waits.asked, .seconds(3), "the list was never looked at")
        }
    }

    /// Ends the waits held, once the test has seen what they are to look at.
    private func expectNoRecord(_ screen: Screen, _ state: String, file: StaticString = #filePath, line: UInt = #line) async {
        await screen.waits.end()
        XCTAssertEqual(screen.blanks, 0, state, file: file, line: line)
    }

    /// Hosts a 402x700 pt screen with the cached rows and gives it the
    /// history: in its first turn when animated, else once it is drawn.
    private func showsNewestRow(
        _ cached: [TimelineRow], then rows: [TimelineRow], animated: Bool,
        on given: Screen? = nil, and next: (UIScrollView) async -> Void = { _ in }
    ) async throws -> Bool {
        let scene = try XCTUnwrap(UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }.first)
        let screen: Screen
        if let given { screen = given } else { screen = Screen() }
        screen.rows = cached
        let window = UIWindow(windowScene: scene)
        window.frame = CGRect(x: 0, y: 0, width: 402, height: 700)
        window.rootViewController = UIHostingController(rootView: Host(screen: screen, animated: animated))
        window.isHidden = false
        defer {
            window.isHidden = true
            window.rootViewController = nil
            screen.waits.release()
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
