#if os(iOS)
import SwiftUI
import UIKit
import XCTest
@testable import Sheepdog
@testable import SheepdogKit

/// The list of background work as an agent's page holds it (`BackgroundWork`).
@MainActor
final class BackgroundWorkTests: XCTestCase {
    private func item(_ state: RunningItem.State) -> RunningItem { RunningItem(id: "c", kind: .command, title: "Build", state: state) }

    private func source(_ work: BackgroundWork, counts: RunningCounts? = nil, failed: RunningCounts? = nil, isOffline: Bool = false) -> BackgroundWorkSource {
        BackgroundWorkSource(work: work, paneID: "p", firstSeen: nil, state: .done, stateSince: nil, counts: counts, failed: failed, turnIsOver: true,
                             computer: "Work Mac", isOffline: isOffline, asOf: nil) { _ in nil }
    }

    /// Catches a list that shows what was read long ago when it is opened again, and one that a failed try empties.
    func testAListStaysWhileItIsOpenAndNoLonger() async {
        let work = BackgroundWork()
        work.open()
        await work.follow { nil }
        XCTAssertTrue(work.hasFailed)
        work.again()
        XCTAssertFalse(work.hasFailed)
        await work.follow { [self.item(.done)] }
        XCTAssertEqual(work.list?.all.map(\.id), ["c"])
        await work.follow { nil }
        XCTAssertEqual(work.list?.all.map(\.id), ["c"])
        XCTAssertFalse(work.hasFailed)

        work.entry = .init(id: "c")
        work.close()
        XCTAssertNil(work.list)
        XCTAssertNil(work.entry)
    }

    /// Catches a read while the list is closed, while nothing answers, or behind another app.
    func testItIsReadOnlyWhileItIsLookedAt() {
        let work = BackgroundWork()
        XCTAssertFalse(source(work).moment(isActive: true).isRead)
        work.open()
        XCTAssertTrue(source(work).moment(isActive: true).isRead)
        XCTAssertFalse(source(work).moment(isActive: false).isRead)
        XCTAssertFalse(source(work, isOffline: true).moment(isActive: true).isRead)
        work.entry = .init(id: "c")
        XCTAssertFalse(source(work).moment(isActive: true).isRead, "the entry over it is read alone")
    }

    /// Catches an open list that says "running" of a command that failed while the agent rested.
    func testAnotherFailureReadsTheListAgain() {
        let work = BackgroundWork()
        work.open()
        XCTAssertEqual(source(work).moment(isActive: true), source(work).moment(isActive: true))
        XCTAssertNotEqual(source(work, failed: RunningCounts(commands: 1)).moment(isActive: true), source(work, failed: RunningCounts(commands: 2)).moment(isActive: true))
    }

    /// Catches an entry that stays as the list had it, and one that says "No output" when it could not be read.
    func testAnEntryIsReadAlone() async {
        let work = BackgroundWork()
        work.open()
        await work.follow { [self.item(.done), RunningItem(id: "d", kind: .command, title: "Test", state: .done)] }
        let failed = await work.follow("c") { nil }
        XCTAssertFalse(failed)
        var whole = item(.done)
        whole.output = "built"
        let arrived = await work.follow("c") { [whole] }
        XCTAssertTrue(arrived)
        XCTAssertEqual(work.list?.all.map(\.output), ["built", nil])
    }

    /// Catches an entry that loses its command's words when the list, which has none, is read again.
    func testTheListReadAgainKeepsACommandsWords() async {
        let work = BackgroundWork()
        work.open()
        await work.follow { [self.item(.done)] }
        var whole = item(.done)
        whole.command = "make build"
        _ = await work.follow("c") { [whole] }
        await work.follow { [self.item(.done)] }
        XCTAssertEqual(work.list?.item("c")?.command, "make build")
    }

    /// Catches a bar that says that something runs when nobody can know it.
    func testItsPartOfTheBar() async {
        let work = BackgroundWork(), one = RunningCounts(commands: 1)
        XCTAssertNil(source(work).part)
        XCTAssertNil(source(work, counts: one, isOffline: true).part)
        XCTAssertEqual(source(work, counts: one).part?.words, "1 command still runs")
        XCTAssertEqual(source(work, counts: one).part?.short, "1 still runs")
        XCTAssertEqual(source(work, counts: one).part?.spoken, "1 command still runs. Show background work")
        work.open()
        XCTAssertEqual(source(work).part, .init(words: "Background work", short: "Background work", sign: .idle))
        let reading = Task { await work.follow { [self.item(.running)] } }
        while work.list == nil { await Task.yield() }
        reading.cancel()
        XCTAssertEqual(source(work, counts: one, isOffline: true).part, .init(words: "1 command", short: "1 command", sign: .idle))
    }

    /// Catches the way in for an agent of which nothing runs now, and one for an older computer.
    func testTheMenuHasItAfterChanges() {
        func titles(_ has: Bool, _ line: String?) -> [String] {
            AgentWindowMenu(style: .toolbar, observing: false, canResetTextSize: true, actionsAvailable: false, filesAvailable: true,
                            hasBackground: has, backgroundLine: line, working: false, showsChat: true, others: []) { _ in }
                .entries.compactMap { entry in
                    guard case let .button(_, title, _, _, _, _, subtitle, _) = entry else { return nil }
                    return [title, subtitle].compactMap { $0 }.joined(separator: ": ")
                }
        }
        XCTAssertEqual(titles(true, "2 run"), ["View terminal", "Files", "Changes", "Background work: 2 run"])
        XCTAssertEqual(titles(true, nil).last, "Background work")
        XCTAssertEqual(titles(false, nil).last, "Changes")
    }

    // MARK: - On the screen

    private func host(_ view: some View, height: CGFloat = 800) -> UIWindow {
        let window = UIWindow(frame: CGRect(x: 0, y: 0, width: 402, height: height))
        window.rootViewController = UIHostingController(rootView: view.ignoresSafeArea())
        window.isHidden = false
        window.layoutIfNeeded()
        return window
    }

    private func views<V: UIView>(_ type: V.Type, in view: UIView) -> [V] {
        ((view as? V).map { [$0] } ?? []) + view.subviews.flatMap { views(type, in: $0) }
    }

    /// Catches "1 needs you" over a card that is on the screen but many screens tall (the largest text).
    func testATallRowThatIsOnTheScreenIsInView() async {
        let hold = ListHold()
        let window = host(ScrollView { VStack(spacing: 0) { Color.clear.frame(height: 500); Color.red.frame(height: 3000).tellsInView("k", hold) } })
        defer { window.isHidden = true }
        await pump("the row") { hold.inView.contains("k") }
        XCTAssertTrue(hold.inView.contains("k"), "300 of its 3000 points are seen")
    }

    /// Catches "Limit until 16:10" after 16:10, on a row and on a page that nothing else draws again.
    func testTheWordsOfALimitTurnAtItsTime() async {
        struct Words: UIViewRepresentable {
            let text: String
            func makeUIView(context: Context) -> UILabel { UILabel() }
            func updateUIView(_ view: UILabel, context: Context) { view.text = text }
        }
        let limit = UsageLimit(which: .session, resetsAt: Date().addingTimeInterval(1.5))
        let window = host(LimitClock(limit: limit) { Words(text: limit.words(isLong: false, $0)) })
        defer { window.isHidden = true }
        var said: [String] = []
        func look() -> String? {
            if let now = views(UILabel.self, in: window).first?.text, said.last != now { said.append(now) }
            return said.last
        }
        await pump("the words of before") { look()?.hasPrefix("Limit until ") == true }
        await pump("the words of after") { look() == "Limit is over" }
        XCTAssertEqual(said.count, 2)
    }

    /// Catches a bar at the largest text that gives its words' room to the chat: "command still runs" without its "1".
    func testAtTheLargestTextTheBarKeepsItsWords() async {
        @MainActor func bar(height: CGFloat) async -> CGFloat {
            var top: CGFloat = 0
            let chat = Color.clear.frame(height: 500).onGeometryChange(for: CGFloat.self) { $0.frame(in: .named("page")).minY } action: { top = $0 }
            let window = host(chat.modifier(PlanLine(source: nil, work: source(BackgroundWork(), counts: RunningCounts(commands: 1))))
                .coordinateSpace(.named("page")).frame(height: height, alignment: .top).dynamicTypeSize(.accessibility5), height: 1200)
            defer { window.isHidden = true }
            await pump("the bar") { top > 0 }
            await pumpPastQueuedWork()
            return top
        }
        let whole = await bar(height: 1200), tight = await bar(height: 520)
        XCTAssertGreaterThan(whole, 100, "its words need more than one line")
        XCTAssertEqual(tight, whole, accuracy: 1)
    }

    /// Catches a list that has room for one row at the largest text, because the bar over it stays.
    func testAtTheLargestTextTheListHasThePage() async {
        let work = BackgroundWork()
        work.open()
        let reading = Task { await work.follow { (1 ... 9).map { RunningItem(id: "\($0)", kind: .command, title: "Run the browser tests", state: .running) } } }
        while work.list == nil { await Task.yield() }
        reading.cancel()
        for (size, share) in [(DynamicTypeSize.large, 0.3 ... 0.62), (.accessibility5, 0.9 ... 1)] {
            let window = host(Color.clear.modifier(PlanLine(source: nil, work: source(work, counts: RunningCounts(commands: 9)))).dynamicTypeSize(size))
            defer { window.isHidden = true }
            var height: CGFloat = 0
            await pump("the list") {
                window.layoutIfNeeded()
                height = views(UIScrollView.self, in: window).map(\.frame.height).max() ?? 0
                return share.contains(height / 800)
            }
            XCTAssert(share.contains(height / 800), "\(size): \(height)")
        }
    }

    /// Catches a command that is broken after "-" or "/", and one that is not the same words when it is copied.
    func testACommandIsBrokenOnlyAtSpaces() async throws {
        let text = "cd ~/code/shop && npm run build -- --release --out-dir=dist/2027-01-02 && ./scripts/upload.sh --bucket=shop-releases-eu-central-1\n" + String(repeating: "a-b/", count: 40)
        let window = host(CodeWords(text: text, color: .black).fixedSize(horizontal: false, vertical: true).frame(width: 300))
        defer { window.isHidden = true }
        await pump("the words") { window.layoutIfNeeded(); return views(UITextView.self, in: window).first?.frame.width == 300 }
        let view = try XCTUnwrap(views(UITextView.self, in: window).first)
        XCTAssertEqual(view.text, text)
        var lines: [String] = []
        let layout = view.layoutManager
        layout.enumerateLineFragments(forGlyphRange: layout.glyphRange(for: view.textContainer)) { _, _, _, glyphs, _ in
            lines.append((text as NSString).substring(with: layout.characterRange(forGlyphRange: glyphs, actualGlyphRange: nil)))
        }
        let words = try XCTUnwrap(lines.firstIndex { $0.hasSuffix("\n") })
        XCTAssertGreaterThan(words, 2)
        for line in lines[..<words] { XCTAssert(line.hasSuffix(" "), line) }
        XCTAssertGreaterThan(lines.count, words + 3, "a word longer than the line")
        let used = layout.usedRect(for: view.textContainer)
        XCTAssertLessThanOrEqual(used.width, 300)
        XCTAssertEqual(view.frame.height, used.height, accuracy: 1)
    }
}
#endif
