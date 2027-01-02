#if os(iOS)
import SwiftUI
import UIKit
import XCTest
@testable import Sheepdog
@testable import SheepdogKit

/// Find in a chat with the chat's own controller, against a record that answers as the daemon does.
@MainActor
final class ChatFindControllerTests: XCTestCase {
    /// User messages on lines 1 to `last`, in pages of 40.
    @MainActor
    private final class Record {
        var last: Int64 = 400
        var rev = "r"
        /// What the lines say, where it is not "line 7".
        var says: [Int64: String] = [:]
        /// No answer about older pages.
        var isSilent = false
        /// Holds older pages back until `letGo`.
        var holdsBack = false
        private(set) var held: [CheckedContinuation<Void, Never>] = []
        private(set) var older = 0

        func letGo() {
            holdsBack = false
            held.forEach { $0.resume() }
            held = []
        }

        private func items(_ lines: some Sequence<Int64>) -> [AgentChatItem] {
            lines.map { AgentChatItem(id: "\($0)", line: $0, kind: .user, text: says[$0] ?? "line \($0)") }
        }

        private func answer(_ ask: AgentChatLog.Ask) async throws -> AgentChatPage {
            let newest = AgentChatPage(rev: rev, items: items(max(1, last - 39) ... last), more: last > 40)
            switch ask {
            case .newest: return newest
            case let .news(asked, from):
                return asked == rev ? AgentChatPage(rev: rev, items: items(min(from, last) ... last)) : AgentChatPage(rev: rev, items: newest.items, more: newest.more, reset: true)
            case let .older(asked, before):
                older += 1
                if holdsBack { await withCheckedContinuation { held.append($0) } }
                if isSilent { throw URLError(.timedOut) }
                guard asked == rev else { return AgentChatPage(rev: rev, items: newest.items, more: newest.more, reset: true) }
                return AgentChatPage(rev: rev, items: before > 1 ? items(max(1, before - 40) ..< before) : [], more: before > 41)
            }
        }

        var source: AgentChatController.Source {
            .init(page: { try await self.answer($0) }, picture: { _ in throw URLError(.badURL) }, files: { _ in [:] }, describe: { _ in "It did not answer." })
        }
    }

    private func drive(_ record: Record, _ body: (AgentChatController, HeldWaits) async -> Void) async {
        let waits = HeldWaits()
        let chat = AgentChatController(sleep: { await waits.wait($0) }, find: ChatFindController(sleep: { _ in }))
        let task = Task { await chat.run(record.source) }
        await pump("the chat") { waits.started == 1 }
        chat.find.open()
        await body(chat, waits)
        task.cancel()
        record.letGo()
        waits.release()
        await task.value
    }

    private func lines(_ chat: AgentChatController) -> [Int64] { chat.shown.items.map(\.line) }

    /// Catches: the first message of a long chat that find never reaches, or reaches with a hole above the newest.
    func testItReachesTheFirstMessageAndDoneStaysThereWithLatest() async {
        let record = Record()
        record.says = [1: "Start with the Café.", 399: "The cafe is done."]
        await drive(record) { chat, _ in
            chat.find.typed = "café"
            await pump("the newest") { chat.find.count.shown == "1 of 1+" && !chat.isAtEnd }
            XCTAssertEqual(record.older, 0, "nothing older is read while there is a hit")
            chat.find.step(1)
            await pump("the first message") { chat.find.count.shown == "2 of 2" && self.lines(chat).first == 1 }
            XCTAssertEqual(chat.find.count.said, "2 of 2")
            XCTAssertEqual(lines(chat), Array(1 ... 80), "its page and the one after it")
            XCTAssertFalse(chat.find.canOlder)
            chat.find.close()
            XCTAssertEqual(lines(chat).first, 1)
            XCTAssertFalse(chat.isAtEnd, "Latest is there")
            chat.toLatest()
            XCTAssertEqual(lines(chat), Array(361 ... 400))
            XCTAssertTrue(chat.isAtEnd)
        }
    }

    /// Catches: "No match" before all was read, and a count without its "+".
    func testNoMatchIsSaidOnlyWhenAllWasRead() async {
        let record = Record()
        record.holdsBack = true
        await drive(record) { chat, _ in
            chat.find.typed = "invoice"
            await pump("an older page is asked for") { !record.held.isEmpty }
            XCTAssertEqual(chat.find.count.shown, "")
            await pump("it takes a while") { chat.find.line == .looking }
            record.letGo()
            await pump("all read") { chat.find.count.shown == "No match" }
            XCTAssertNil(chat.find.line)
            XCTAssertEqual(record.older, 9)
            XCTAssertEqual(lines(chat), Array(361 ... 400), "what find reads is not put into the chat")
        }
    }

    /// Catches: a lost page that ends the search for good, or one that is called "No match".
    func testALostPageIsSaidAndTriedAgain() async {
        let record = Record()
        record.says = [5: "the cap"]
        record.isSilent = true
        await drive(record) { chat, _ in
            chat.find.typed = "cap"
            await pump("it says so") { chat.find.line == .failed }
            XCTAssertEqual(chat.find.count.shown, "")
            record.isSilent = false
            chat.find.retry()
            await pump("the place") { chat.find.count.shown == "1 of 1" && self.lines(chat).contains(5) }
            XCTAssertNil(chat.find.line)
        }
    }

    /// Catches: news that moves the reader at a place near the end, or that is not counted.
    func testNewsDoesNotMoveTheReader() async {
        let record = Record()
        record.says = [400: "the cap", 401: "the cap again"]
        await drive(record) { chat, waits in
            chat.find.typed = "cap"
            await pump("the place") { chat.find.count.shown == "1 of 1+" && !chat.isAtEnd }
            chat.endReached(true)
            XCTAssertFalse(chat.isAtEnd, "the list stands at its end, the reader at a place")
            record.last = 401
            waits.release()
            await pump("the news is counted") { chat.find.count.shown == "2 of 2+" }
            XCTAssertEqual(chat.find.marks?.at?.line, 400)
            XCTAssertFalse(chat.isAtEnd)
            chat.letGo()
            chat.endReached(true)
            XCTAssertTrue(chat.isAtEnd, "the reader went on by hand")
        }
    }

    /// Catches: places of the record before, after /clear made another one.
    func testARecordThatBeginsAgainIsLookedThroughFromItsStart() async {
        let record = Record()
        record.says = [3: "the cap", 250: "the cap"]
        await drive(record) { chat, _ in
            chat.find.typed = "cap"
            await pump("a place further up") { self.lines(chat).contains(250) && chat.away != nil }
            (record.rev, record.last) = ("s", 10)
            chat.find.step(1)
            await pump("the new record") { chat.find.count.shown == "1 of 1" }
            XCTAssertEqual(lines(chat), Array(1 ... 10))
            XCTAssertEqual(chat.find.marks?.at?.line, 3)
            XCTAssertEqual(chat.pageLines, [1], "where pages of the record before began means nothing now")
        }
    }

    /// Catches: two quick presses, where the answer about the first one comes last and wins.
    func testOfTwoWaysOnlyTheLastOneCounts() async {
        let record = Record()
        await drive(record) { chat, _ in
            for before: Int64 in [361, 321, 281] { _ = await chat.olderPage(before: before) }
            record.holdsBack = true
            let first = Task { await chat.reveal(290) }
            await pump("its page is asked for") { !record.held.isEmpty }
            let second = await chat.reveal(390)
            XCTAssertEqual(second, true)
            record.letGo()
            let late = await first.value
            XCTAssertNil(late)
            XCTAssertEqual(lines(chat), Array(361 ... 400))
        }
    }

    /// Catches: the chat that jumps far up after Done, Latest or Send, or for words that are changed to some that
    /// are nowhere, when the page for a place comes late.
    func testAPlaceWhosePageComesLateDoesNotMoveTheChat() async {
        let acts: [(String, (AgentChatController) -> Void)] = [
            ("Done", { $0.find.close() }), ("Latest", { $0.toLatest() }), ("Send", { _ = $0.willSend("go on") }), ("other words", { $0.find.typed = "invoice" }),
        ]
        for (what, act) in acts {
            let record = Record()
            record.says = [250: "the cap"]
            await drive(record) { chat, _ in
                for before: Int64 in [361, 321, 281, 241, 201, 161, 121, 81, 41] { _ = await chat.olderPage(before: before) }
                chat.find.typed = "cap"
                await pump("the place") { chat.find.count.shown == "1 of 1+" && chat.away != nil }
                chat.toLatest()
                // The way there again, held back.
                record.holdsBack = true
                let way = Task { await chat.reveal(250) }
                await pump("its page is asked for") { !record.held.isEmpty }
                act(chat)
                if what == "other words" { await pump("looked for") { chat.find.marks?.at == nil } }
                record.letGo()
                let there = await way.value
                XCTAssertNil(there, what)
                XCTAssertEqual(lines(chat).first, 361, what)
                XCTAssertTrue(chat.isAtEnd, what)
            }
        }
    }

    /// Catches: "Could not load" that stays after a step to a place that is known, and holds back the next try.
    func testAStepTakesTheOldErrorAway() async {
        let record = Record()
        record.says = [398: "the cap", 399: "a cap"]
        await drive(record) { chat, _ in
            chat.find.typed = "cap"
            await pump("the newest") { chat.find.count.shown == "1 of 2+" }
            record.isSilent = true
            chat.find.step(1)
            chat.find.step(1)
            await pump("it says so") { chat.find.line == .failed }
            chat.find.step(-1)
            XCTAssertNil(chat.find.line)
            XCTAssertEqual(chat.find.count.shown, "1 of 2+")
            record.isSilent = false
            chat.find.step(1)
            chat.find.step(1)
            await pump("read on") { chat.find.count.shown == "2 of 2" }
        }
    }

    /// Catches: a run that ends after the next one began, and takes its source away.
    func testAnOldRunThatEndsLateLeavesTheNewOneItsComputer() async {
        let record = Record(), waits = HeldWaits()
        let chat = AgentChatController(sleep: { await waits.wait($0) })
        let old = Task { await chat.run(record.source) }
        await pump("the first run") { waits.started == 1 }
        let new = Task { await chat.run(record.source) }
        await pump("the second run") { waits.started == 2 }
        old.cancel()
        waits.release()
        await old.value
        XCTAssertTrue(chat.canReadOlder)
        // Its wait too: one that begins after the last release would never end.
        await pump("the second run waits again") { waits.started == 3 }
        new.cancel()
        waits.release()
        await new.value
        XCTAssertFalse(chat.canReadOlder)
    }

    /// Catches: a prompt field without the keyboard after find, and one that takes it though it did not have it.
    func testTheFieldHasTheKeyboardAgainOnlyIfItHadIt() {
        let find = AgentChatController().find
        find.fieldFocused(true)
        find.open()
        find.fieldFocused(false) // its field is not there
        find.close()
        XCTAssertTrue(find.returnsToField())
        XCTAssertFalse(find.returnsToField(), "once")
        find.fieldFocused(true)
        find.fieldFocused(false)
        find.open()
        find.close()
        XCTAssertFalse(find.returnsToField())
    }

    /// Catches: Find in chat or ⌘F that does nothing while the bar is open and its field has lost the keyboard.
    func testAskedForAgainItWantsTheKeyboard() {
        let find = AgentChatController().find
        find.open()
        let asks = find.asks
        find.open()
        XCTAssertEqual(find.asks, asks + 1)
        XCTAssertTrue(find.isOpen)
    }

    /// Catches: "No match" beside "Only what is on this phone", when the record was whole as the connection went.
    func testWithoutAConnectionNothingIsSaidOfTheRest() async {
        let record = Record()
        record.last = 20
        await drive(record) { chat, _ in
            chat.find.typed = "invoice"
            await pump("all read") { chat.find.count.shown == "No match" }
            chat.isOffline = true
            await pump("only its line") { chat.find.count.shown.isEmpty && chat.find.line == .offline }
        }
    }

    /// Catches: Return, ⇧Return or Esc in the field that goes the wrong way, does nothing, or takes another key.
    func testTheKeysOfTheField() async {
        let record = Record()
        record.says = [399: "a cap", 400: "the cap"]
        await drive(record) { chat, _ in
            chat.find.typed = "cap"
            await pump("the newest") { chat.find.count.shown == "1 of 2+" }
            XCTAssertTrue(chat.find.pressed(.return, shift: false))
            XCTAssertEqual(chat.find.count.shown, "2 of 2+")
            XCTAssertTrue(chat.find.pressed(.return, shift: true))
            XCTAssertEqual(chat.find.count.shown, "1 of 2+")
            XCTAssertFalse(chat.find.pressed("1", shift: false))
            XCTAssertTrue(chat.find.pressed(.escape, shift: false))
            XCTAssertFalse(chat.find.isOpen)
        }
    }

    /// Catches: words looked for without a connection that are called not there, and an arrow that leads nowhere.
    func testWithoutAConnectionItLooksInWhatIsHere() async {
        let record = Record()
        record.says = [390: "the cap"]
        await drive(record) { chat, _ in
            chat.isOffline = true
            chat.find.typed = "cap"
            await pump("the place") { chat.find.count.shown == "1 of 1+" }
            XCTAssertEqual(chat.find.line, .offline)
            XCTAssertFalse(chat.find.canOlder)
            chat.find.typed = "invoice"
            await pump("none") { chat.find.marks.map { $0.at == nil } == true && chat.find.count.shown.isEmpty }
            XCTAssertEqual(chat.find.count.said, "No match here", "not No match")
            XCTAssertEqual(record.older, 0)
            chat.isOffline = false
            await pump("it reads on") { chat.find.count.shown == "No match" }
        }
    }

    /// Catches: words sent from a place further up that nobody sees.
    func testWordsSentFromAPlaceFurtherUpShowAtTheEnd() async {
        let record = Record()
        record.says = [100: "the cap"]
        await drive(record) { chat, _ in
            chat.find.typed = "cap"
            await pump("the place") { chat.away != nil }
            let id = chat.willSend("go on")
            XCTAssertEqual(chat.rows.last?.id, "sent.\(id)")
            XCTAssertTrue(chat.isAtEnd)
        }
    }
}

/// Which pane of an iPad has ⌘F.
@MainActor
final class ChatFindPaneTests: XCTestCase {
    /// Catches: ⌘F that does nothing with one pane or in an agent's own window, because no pane is the focused one of two.
    func testThePaneThatIsAloneOrFocusedTakesTheKeys() {
        XCTAssertTrue(PaneChrome.takesKeys(0, of: 1, focused: 0))
        XCTAssertTrue(PaneChrome.takesKeys(0, of: 1, focused: 1), "the second pane was closed")
        XCTAssertEqual([0, 1].map { PaneChrome.takesKeys($0, of: 2, focused: 1) }, [false, true])
        var own = PaneChrome(onGone: {})
        XCTAssertTrue(own.takesKeys, "an agent's own window")
        let key = own.key
        own.takesKeys = false
        XCTAssertNotEqual(own.key, key, "the window is drawn anew")
    }

    /// Catches: ⌘F that does nothing after a change of agent, when the chat that leaves goes last, or opens find in a chat nobody sees.
    func testTheKeyIsForTheChatThatCameLast() {
        let ui = SceneUI(), old = AgentChatController(), new = AgentChatController()
        ui.findsIn(old.find, true)
        ui.findsIn(new.find, true)
        ui.findsIn(old.find, false)
        XCTAssertTrue(ui.chatFind === new.find)
        ui.findsIn(new.find, false)
        XCTAssertNil(ui.chatFind)
    }
}

/// The list goes to a place in a real window: rows of every height, which only a laid-out list has.
@MainActor
final class ChatFindListTests: XCTestCase {
    private var window: UIWindow!
    private var controller: AgentChatListController!
    private let chat = AgentChatController(sleep: { _ in })

    override func tearDown() async throws {
        window?.isHidden = true
        window?.rootViewController = nil
        window = nil
    }

    private var list: UICollectionView { controller.view.subviews.compactMap { $0 as? UICollectionView }.first! }

    /// How far below the list's top edge a part of the row stands.
    private func place(_ id: String, _ part: CGFloat = 0) throws -> CGFloat {
        let index = try XCTUnwrap(chat.rows.firstIndex { $0.id == id })
        let frame = try XCTUnwrap(list.layoutAttributesForItem(at: IndexPath(item: index, section: 0))).frame
        return frame.minY + part * frame.height - list.contentOffset.y
    }

    private func show(_ items: [AgentChatItem], largest: Bool = false) async throws {
        chat.take(AgentChatPage(rev: "r", items: items), to: .newest, [])
        let scene = try XCTUnwrap(UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }.first)
        window = UIWindow(windowScene: scene)
        window.frame = CGRect(x: 0, y: 0, width: 402, height: 600)
        if largest { window.traitOverrides.preferredContentSizeCategory = .accessibilityExtraExtraExtraLarge }
        controller = AgentChatListController(chat: chat)
        window.rootViewController = controller
        window.isHidden = false
        controller.take(AgentChatList(rows: chat.rows, chat: chat, agent: "api", show: { _ in }))
        await pump("the rows") { window.layoutIfNeeded(); return list.contentSize.height > 0 && controller.follows }
    }

    private func filler(_ lines: ClosedRange<Int>) -> [AgentChatItem] {
        lines.map { AgentChatItem(id: "\($0)", line: Int64($0), kind: .user, text: "Message \($0) has nothing of it.") }
    }

    /// The place the reader is at, as its row has drawn it, is in the window and stays there.
    private func isInSight(_ id: String, file: StaticString = #filePath, line: UInt = #line) async {
        await pump("\(id) in sight", file: file, line: line) {
            window.layoutIfNeeded()
            guard chat.find.marks?.at?.id == id, let place = controller.foundInSight else { return false }
            return place.upperBound > place.lowerBound && place.lowerBound >= -0.5 && place.upperBound <= window.frame.height + 0.5
        }
    }

    /// Catches: a place far down in a tall step that stays under the bar, as only the step's first line was looked
    /// at; and one that a card and the keyboard push out of the line of chat that is left.
    func testAtTheLargestTextThePlaceItselfIsInSight() async throws {
        let edit = AgentChatItem(id: "e", line: 11, kind: .tool, tool: .init(name: "Edit", what: .edit, title: "packages/payments/src/webhooks/retry/schedule/sender-with-backoff.ts", input: "+ one"))
        let run = AgentChatItem(id: "r", line: 12, kind: .tool, tool: .init(name: "Bash", what: .run, title: "Run the webhook tests of this package again", input: "npm test\nnpm run lint\nnpm test -- --backoff"))
        let words = AgentChatItem(id: "w", line: 13, kind: .assistant, text: "First the sender, then its tests.\n\n- one more word about the entry\n- and here the backoff itself")
        try await show(filler(1 ... 10) + [edit, run, words] + filler(14 ... 20), largest: true)
        chat.find.open()
        chat.find.typed = "backoff"
        for id in ["w", "r", "e"] {
            await isInSight(id)
            if id != "e" { chat.find.step(1) }
        }
        // Room for less than a line.
        window.frame.size.height = 70
        await isInSight("e")
        chat.find.step(-1)
        await isInSight("r")
    }

    /// Catches: a place at the far end of a command that stays off to the side.
    func testACommandGoesSidewaysToThePlace() async throws {
        let run = AgentChatItem(id: "r", line: 5, kind: .tool, tool: .init(name: "Bash", what: .run, title: "Run the tests", input: "npm test -- --runInBand --reporter verbose --coverage --grep backoff"))
        try await show(filler(1 ... 4) + [run] + filler(6 ... 7))
        chat.find.open()
        chat.find.typed = "backoff"
        func boxes(_ view: UIView) -> [UIScrollView] {
            view.subviews.flatMap { ($0 as? UIScrollView).map { [$0] } ?? boxes($0) }
        }
        await pump("the end of the command") {
            window.layoutIfNeeded()
            return boxes(list).contains { $0.contentSize.width > $0.bounds.width + 20 && $0.contentOffset.x > 20 }
        }
    }

    /// Catches: Latest on a chat that stands at its end already.
    func testAtTheEndNoLatestAfterDone() async throws {
        try await show(filler(1 ... 3))
        chat.find.open()
        chat.find.typed = "message 2"
        await isInSight("2")
        chat.find.close()
        XCTAssertFalse(chat.offersLatest)
        // News that go under the edge.
        chat.take(AgentChatPage(rev: "r", items: filler(1 ... 40)), to: .newest, [])
        controller.take(AgentChatList(rows: chat.rows, chat: chat, agent: "api", show: { _ in }))
        await pump("Latest") { window.layoutIfNeeded(); return chat.offersLatest }
    }

    /// Catches: a place that ends up out of sight, because the rows above it have other heights than guessed,
    /// or under a card that takes room; and a list that follows the news from there.
    func testItGoesToAPlaceAndKeepsItInSight() async throws {
        let items = (1 ... 200).map { line in
            AgentChatItem(id: "\(line)", line: Int64(line), kind: .user, text: (0 ... (line % 5) * 2).map { "Line \($0) of message \(line)." }.joined(separator: "\n"))
        }
        chat.take(AgentChatPage(rev: "r", items: items), to: .newest, [])
        let scene = try XCTUnwrap(UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }.first)
        window = UIWindow(windowScene: scene)
        window.frame = CGRect(x: 0, y: 0, width: 402, height: 600)
        controller = AgentChatListController(chat: chat)
        window.rootViewController = controller
        window.isHidden = false
        controller.take(AgentChatList(rows: chat.rows, chat: chat, agent: "api", show: { _ in }))
        await pump("the end") { window.layoutIfNeeded(); return list.contentSize.height > 2_000 && controller.follows }

        // Far away: at once. Near: a glide of 200 ms.
        for (row, calm) in [("item.20", true), ("item.24", false)] {
            _ = await chat.reveal(20)
            controller.go(to: row, part: 0.5, calm: calm)
            await pump(row) { window.layoutIfNeeded(); return (try? (24 ... 528).contains(place(row, 0.5))) == true }
            XCTAssertFalse(controller.follows)
        }
        await pump("it stands still") { let was = list.contentOffset.y; window.layoutIfNeeded(); return abs(list.contentOffset.y - was) < 0.5 }

        // A card and the keyboard take more than half of it.
        window.frame.size.height = 250
        await pump("still in sight") { window.layoutIfNeeded(); return (try? (0 ... 250).contains(place("item.24", 0.5))) == true }

        // Near the end, and not following it.
        window.frame.size.height = 600
        _ = await chat.reveal(199)
        controller.go(to: "item.199", part: 0, calm: true)
        window.layoutIfNeeded()
        XCTAssertFalse(controller.follows)
        XCTAssertFalse(chat.isAtEnd)
        // The reader scrolls on by hand, to the end.
        controller.scrollViewWillBeginDragging(list)
        list.contentOffset.y = list.contentSize.height - list.bounds.height
        controller.scrollViewDidEndDecelerating(list)
        XCTAssertTrue(controller.follows)
        await pump("the end is the end again") { window.layoutIfNeeded(); return chat.isAtEnd }
    }
}
#endif
