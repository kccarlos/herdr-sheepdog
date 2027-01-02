#if os(iOS)
import SwiftUI
import UIKit
import XCTest
@testable import Sheepdog
@testable import SheepdogKit

/// The chat's controller against a scripted daemon.
@MainActor
final class AgentChatControllerTests: XCTestCase {
    /// Answers in turn, then "unchanged".
    @MainActor
    private final class Daemon {
        var answers: [Result<AgentChatPage, Error>]
        private(set) var asked: [AgentChatLog.Ask] = []

        init(_ answers: [Result<AgentChatPage, Error>]) { self.answers = answers }

        var source: AgentChatController.Source {
            .init(page: { ask in
                self.asked.append(ask)
                return try self.answers.isEmpty ? AgentChatPage(rev: "same", unchanged: true) : self.answers.removeFirst().get()
            }, picture: { _ in throw URLError(.badURL) }, files: { _ in [:] }, describe: { _ in "It did not answer." })
        }
    }

    private func user(_ line: Int64, _ text: String) -> AgentChatItem { AgentChatItem(id: "\(line)", line: line, kind: .user, text: text) }

    /// Runs the chat until `asked` questions were asked, each wait held until the test ends it.
    private func drive(_ daemon: Daemon, _ body: (AgentChatController, HeldWaits) async -> Void) async {
        let waits = HeldWaits()
        let chat = AgentChatController(sleep: { await waits.wait($0) })
        let task = Task { await chat.run(daemon.source) }
        await body(chat, waits)
        task.cancel()
        waits.release()
        await task.value
    }

    func testItAsksForNewsAndShowsSentWordsUntilTheyArrive() async {
        let daemon = Daemon([.success(AgentChatPage(rev: "r1", items: [user(1, "hi")])),
                             .success(AgentChatPage(rev: "r2", items: [user(1, "hi"), user(2, "run the tests")]))])
        await drive(daemon) { chat, waits in
            await pump("the first answer") { waits.started == 1 }
            XCTAssertEqual(chat.rows.map(\.id), ["item.1"])
            XCTAssertEqual(waits.asked, .seconds(4))
            let id = chat.willSend("run the tests")
            XCTAssertEqual(chat.rows.map(\.id), ["item.1", "sent.\(id)"], "at once")
            chat.sent(id, arrived: true)
            waits.release()
            await pump("the second answer") { waits.started == 2 }
            XCTAssertEqual(chat.rows.map(\.id), ["item.1", "item.2"])
            XCTAssertEqual(daemon.asked, [.newest, .news(rev: "r1", from: 1)])
            let lost = chat.willSend("again")
            chat.sent(lost, arrived: false)
            XCTAssertEqual(chat.rows.map(\.id), ["item.1", "item.2"], "words that did not go out are taken back")
        }
    }

    /// Catches a lost answer that empties the chat, and one that is told at once.
    func testAFailureKeepsTheRowsAndIsToldOnTheSecond() async {
        let page = AgentChatPage(rev: "r1", items: [user(1, "hi")])
        let daemon = Daemon([.success(page), .failure(URLError(.timedOut)), .failure(URLError(.timedOut))])
        await drive(daemon) { chat, waits in
            await pump("the first answer") { waits.started == 1 }
            waits.release()
            await pump("the first failure") { waits.started == 2 }
            XCTAssertNil(chat.stale)
            XCTAssertEqual(waits.asked, .seconds(2))
            waits.release()
            await pump("the second failure") { waits.started == 3 }
            XCTAssertNotNil(chat.stale)
            XCTAssertEqual(waits.asked, .seconds(4))
            XCTAssertEqual(chat.rows.map(\.id), ["item.1"])
            waits.release()
            await pump("an answer again") { waits.started == 4 }
            XCTAssertNil(chat.stale)
        }
    }

    func testARefusalIsShownInTheDaemonsWordsAndATooOldDaemonIsNotAskedAgain() async {
        let refused = Daemon([.failure(AgentChatProblem.refused(reason: "not_reported", sentence: "It has not said which session it is."))])
        await drive(refused) { chat, waits in
            await pump("the refusal") { waits.started == 1 }
            XCTAssertEqual(chat.phase, .refused("It has not said which session it is."))
            XCTAssertTrue(chat.isEmpty)
        }
        let old = Daemon([.failure(AgentChatProblem.tooOld)])
        await drive(old) { chat, waits in
            await pump("the refusal") { chat.phase == .tooOld }
            await pumpPastQueuedWork()
            XCTAssertEqual(waits.started, 0)
            XCTAssertEqual(old.asked.count, 1)
        }
    }

    /// Catches words sent where there is no chat taking the place of the view that says so, before or
    /// after the refusal; and their never being shown once there is a chat.
    func testWordsSentWhereThereIsNoChatLeaveTheReasonOnScreen() async {
        let refusal = AgentChatProblem.refused(reason: "not_reported", sentence: "It has not said which session it is.")
        let refused = Daemon([.failure(refusal), .failure(refusal), .success(AgentChatPage(rev: "r1"))])
        await drive(refused) { chat, waits in
            let id = chat.willSend("run the tests")
            XCTAssertFalse(chat.isEmpty, "nobody has refused yet")
            await pump("the refusal") { waits.started == 1 }
            XCTAssertTrue(chat.isEmpty)
            chat.sent(id, arrived: true)
            waits.release()
            await pump("the second refusal") { waits.started == 2 }
            _ = chat.willSend("and the linter")
            XCTAssertTrue(chat.isEmpty)
            XCTAssertEqual(chat.phase, .refused("It has not said which session it is."))
            waits.release()
            // Its wait too: one that begins after `drive` ends them would never end.
            await pump("a chat after all") { waits.started == 3 }
            XCTAssertEqual(chat.phase, .shown)
            XCTAssertFalse(chat.isEmpty, "the words are on their way")
        }
        let old = Daemon([.failure(AgentChatProblem.tooOld)])
        await drive(old) { chat, _ in
            await pump("the refusal") { chat.phase == .tooOld }
            _ = chat.willSend("run the tests")
            XCTAssertTrue(chat.isEmpty)
        }
    }

    func testTheWindowMenuOffersTheOtherView() {
        func titles(_ showsChat: Bool?) -> [String] {
            AgentWindowMenu(style: .toolbar, observing: false, canResetTextSize: true, actionsAvailable: false, filesAvailable: false,
                            changesAvailable: false, working: false, showsChat: showsChat, others: [], perform: { _ in }).entries.compactMap {
                if case let .button(_, title, _, _, _, _, _, _) = $0 { return title }
                return nil
            }
        }
        XCTAssertEqual(titles(nil), ["Copy screen", "Reset text size"])
        XCTAssertEqual(titles(false), ["View as chat", "Copy screen", "Reset text size"])
        XCTAssertEqual(titles(true), ["View terminal"])
    }

    /// Catches: Find in chat over the terminal, where nothing would be looked through.
    func testFindInChatStandsUnderViewTerminal() {
        func titles(_ canFind: Bool) -> [String] {
            AgentWindowMenu(style: .toolbar, observing: false, shellCwd: nil, canResetTextSize: false, actionsAvailable: true, filesAvailable: true, working: false,
                            showsChat: canFind, canFind: canFind, others: [], perform: { _ in })
                .entries.compactMap { if case let .button(_, title, _, _, _, _, _, _) = $0 { title } else { nil } }
        }
        XCTAssertEqual(titles(true).prefix(3), ["View terminal", "Find in chat", "Files"])
        XCTAssertFalse(titles(false).contains("Find in chat"))
    }

    func testTheChoiceIsRemembered() throws {
        let suite = "sheepdog.tests.agent-window-mode"
        let defaults = try XCTUnwrap(UserDefaults(suiteName: suite))
        defaults.removePersistentDomain(forName: suite)
        defer { defaults.removePersistentDomain(forName: suite) }
        let computers = ComputerStore(defaults: defaults, secrets: InMemorySecretStore())
        XCTAssertEqual(SettingsStore(defaults: defaults, computers: computers).agentWindowMode, .chat)
        SettingsStore(defaults: defaults, computers: computers).agentWindowMode = .terminal
        XCTAssertEqual(SettingsStore(defaults: defaults, computers: computers).agentWindowMode, .terminal)
    }

    func testAWindowOpensOnTheChatAndFallsBackToTheTerminal() {
        var window = AgentWindowChoice(remembered: .chat, needsTerminal: false)
        XCTAssertEqual(window.mode, .chat)
        window.noChat()
        XCTAssertEqual(window.mode, .terminal, "no chat: the terminal, by itself")
        window.choose(.chat)
        window.noChat()
        XCTAssertEqual(window.mode, .chat, "chosen here: it says why there is none")
        XCTAssertEqual(AgentWindowChoice(remembered: .chat, needsTerminal: true).mode, .terminal, "it waits there")
        XCTAssertEqual(AgentWindowChoice(remembered: .terminal, needsTerminal: false).mode, .terminal)
    }

    /// Without a terminal of its own there is nothing to fall back to, whatever is remembered.
    func testAViewOnlySessionStaysOnItsChat() {
        var window = AgentWindowChoice(remembered: .terminal, needsTerminal: false, viewOnly: true)
        XCTAssertEqual(window.mode, .chat)
        window.noChat()
        window.choose(.terminal)
        XCTAssertEqual(window.mode, .chat)
    }

    /// Its menu has what looks at it, and the way to its terminal.
    func testTheMenuOfAViewOnlySession() {
        let menu = AgentWindowMenu(style: .toolbar, observing: false, canResetTextSize: true, actionsAvailable: true, filesAvailable: true,
                                   working: true, showsChat: true, viewOnly: true, terminal: "t1", others: []) { _ in }
        let items = menu.entries.compactMap { entry -> AgentWindowMenu.Item? in
            if case let .button(item, _, _, _, _, _, _, _) = entry { return item }
            return nil
        }
        XCTAssertEqual(items, [.carrier("t1"), .files, .changes])
    }

    func testOnlyAComputerThatAnswersIsWithoutAChat() {
        typealias Phase = AgentChatController.Phase
        for phase in [Phase.refused("No chat."), .tooOld] {
            XCTAssertTrue(phase.isWithoutChat(terminalShows: false))
        }
        XCTAssertTrue(Phase.failed("No answer.").isWithoutChat(terminalShows: true))
        XCTAssertFalse(Phase.failed("No answer.").isWithoutChat(terminalShows: false), "out of reach: neither is there")
        for phase in [Phase.loading, .shown] {
            XCTAssertFalse(phase.isWithoutChat(terminalShows: true))
        }
    }
}

/// The list in a real window: where it stands is UIKit's work with rows of every height, which only a
/// laid-out list shows.
@MainActor
final class AgentChatListTests: XCTestCase {
    private var window: UIWindow!
    private var controller: AgentChatListController!
    private let chat = AgentChatController(sleep: { _ in })

    override func tearDown() async throws {
        window?.isHidden = true
        window?.rootViewController = nil
        window = nil
    }

    private var list: UICollectionView { controller.view.subviews.compactMap { $0 as? UICollectionView }.first! }
    private var toEnd: CGFloat { max(0, list.contentSize.height - list.bounds.height) - list.contentOffset.y }

    private func rows(_ lines: ClosedRange<Int64>) -> [AgentChatRow] {
        var log = AgentChatLog()
        let items = lines.map { line in
            // Rows of very different heights.
            AgentChatItem(id: "\(line)", line: line, kind: line % 3 == 0 ? .user : .assistant,
                          text: (0 ... (line % 5) * 3).map { "Line \($0) of message \(line)." }.joined(separator: "\n\n"))
        }
        log.apply(AgentChatPage(rev: "r", items: items), to: .newest)
        return AgentChatRow.rows(log)
    }

    private func show(_ rows: [AgentChatRow]) {
        controller.take(AgentChatList(rows: rows, chat: chat, agent: "api", show: { _ in }))
        window.layoutIfNeeded()
    }

    private func host(_ rows: [AgentChatRow]) throws {
        let scene = try XCTUnwrap(UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }.first)
        window = UIWindow(windowScene: scene)
        window.frame = CGRect(x: 0, y: 0, width: 402, height: 600)
        controller = AgentChatListController(chat: chat)
        window.rootViewController = controller
        window.isHidden = false
        show(rows)
    }

    /// Where the row stands below the list's top edge.
    private func place(_ id: String, in rows: [AgentChatRow]) throws -> CGFloat {
        let index = try XCTUnwrap(rows.firstIndex { $0.id == id })
        let frame = try XCTUnwrap(list.layoutAttributesForItem(at: IndexPath(item: index, section: 0))).frame
        return frame.minY - list.contentOffset.y
    }

    func testItOpensAtTheEndAndFollows() async throws {
        try host(rows(1 ... 200))
        await pump("the end") { window.layoutIfNeeded(); return list.contentSize.height > 2_000 && abs(toEnd) <= 1 }
        show(rows(1 ... 203))
        await pump("the new end") { window.layoutIfNeeded(); return abs(toEnd) <= 1 }
        XCTAssertTrue(list.indexPathsForVisibleItems.contains(IndexPath(item: rows(1 ... 203).count - 1, section: 0)), "the newest row is on screen")
        // The keyboard takes half of it.
        window.frame.size.height = 320
        await pump("the end above the keyboard") { window.layoutIfNeeded(); return abs(toEnd) <= 1 }
    }

    /// Catches the reader being moved: by rows that come in above, and by news at the end.
    func testAReaderFurtherUpStaysWhereTheyAre() async throws {
        let some = rows(101 ... 200)
        try host(some)
        await pump("the end") { window.layoutIfNeeded(); return list.contentSize.height > 2_000 && abs(toEnd) <= 1 }
        controller.scrollViewWillBeginDragging(list)
        list.setContentOffset(CGPoint(x: 0, y: 900), animated: false)
        window.layoutIfNeeded()
        controller.scrollViewDidEndDecelerating(list)
        window.layoutIfNeeded()
        let first = try XCTUnwrap(list.indexPathsForVisibleItems.min())
        let id = some[first.item].id
        let before = try place(id, in: some)

        let older = rows(61 ... 200)
        show(older)
        XCTAssertEqual(try place(id, in: older), before, accuracy: 1, "after an older page")
        let newer = rows(61 ... 210)
        show(newer)
        XCTAssertEqual(try place(id, in: newer), before, accuracy: 1, "after news")
        XCTAssertFalse(controller.follows)
        controller.scrollToEnd()
        await pump("the end again") { window.layoutIfNeeded(); return abs(toEnd) <= 1 }
        XCTAssertTrue(controller.follows)
    }
}
#endif
