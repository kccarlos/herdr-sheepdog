#if os(iOS)
import SwiftUI
import UIKit
import XCTest
@testable import Sheepdog
@testable import SheepdogKit

/// A list of agents stands still under a finger (`StillList`): a row that moves as the finger
/// comes down, or turns into a question card, is a tap on the wrong thing.
final class StillListTests: XCTestCase {
    private func agent(_ alias: String, _ state: Agent.State = .working, first: TimeInterval = 1, code: String? = nil) -> Agent {
        Agent(paneID: "p-\(alias)", alias: alias, state: state, currentTask: "Fix it", firstSeen: Date(timeIntervalSince1970: first), codeState: code)
    }

    private func question(_ id: String) -> ApprovalFlow.Card {
        ApprovalFlow.Card(pending: PendingAction(id: id, paneID: "p", kind: "answer_prompt"))
    }

    // MARK: - When

    /// Catches a hold that ends under the finger or while the list still runs out, one that ends
    /// before or long after 800 ms, and one that a list which never stands still keeps for good.
    func testItHoldsUntilTheListHasStood() {
        var hold = StillHold()
        XCTAssertFalse(hold.holds(at: 0))
        hold.touch(at: 100)
        XCTAssertTrue(hold.holds(at: 160), "a finger that rests")
        hold.scrolls(true, byUser: true, at: 160)
        hold.lift(at: 161)
        XCTAssertTrue(hold.holds(at: 164), "it runs out")
        hold.scrolls(false, byUser: false, at: 164)
        XCTAssertTrue(hold.holds(at: 164.79))
        XCTAssertFalse(hold.holds(at: 164.81))

        hold.touch(at: 200)
        hold.scrolls(true, byUser: true, at: 200)
        hold.lift(at: 201)
        XCTAssertTrue(hold.holds(at: 210.9))
        XCTAssertFalse(hold.holds(at: 211.1), "10 seconds after the last touch")
    }

    /// Catches a tap that does not hold, a scroll by the app itself that does, and a hold that comes back
    /// while the finger that ended it is still down.
    func testATapATrackpadAndTheAppsOwnScrolling() {
        var hold = StillHold()
        hold.scrolls(true, byUser: false, at: 1)
        XCTAssertFalse(hold.holds(at: 1))
        hold.scrolls(false, byUser: false, at: 2)
        hold.touch(at: 10)
        hold.lift(at: 10.1)
        XCTAssertTrue(hold.holds(at: 10.8))
        XCTAssertFalse(hold.holds(at: 11))
        hold.scrolls(true, byUser: true, at: 20)
        XCTAssertTrue(hold.holds(at: 20.5), "no finger touches the glass")
        hold.scrolls(false, byUser: false, at: 21)
        XCTAssertFalse(hold.holds(at: 21.9))
        hold.touch(at: 30)
        hold.release()
        hold.scrolls(false, byUser: false, at: 30.1)
        hold.lift(at: 30.2)
        XCTAssertFalse(hold.holds(at: 30.3))
    }

    /// Catches VoiceOver steps that hold the list for as long as the user goes on.
    func testVoiceOverHoldsTenSecondsAtMost() {
        var hold = StillHold()
        for step in 0 ..< 19 { hold.focusMoved(at: Double(step) * 0.5) }
        XCTAssertTrue(hold.holds(at: 9.7))
        hold.focusMoved(at: 9.7)
        XCTAssertFalse(hold.holds(at: 10.1))
        hold.focusMoved(at: 10.2)
        XCTAssertTrue(hold.holds(at: 10.9), "the next step begins again")
    }

    // MARK: - What stays

    /// Catches rows that change places, come or go while the list is held, and a list that keeps them after.
    func testTheOrderStaysAndThenAllMove() {
        let before = AgentOrder.sorted([agent("a"), agent("b"), agent("c", .done)])
        var list = StillList<[Agent]>()
        XCTAssertEqual(list.shown(before), before)
        list.touch(before, at: 0)
        // b asks, c has closed, d is new.
        let after = AgentOrder.sorted([agent("a"), agent("b", .blocked), agent("d")])
        XCTAssertEqual(after.map(\.alias), ["b", "a", "d"])
        XCTAssertEqual(list.shown(after).map(\.alias), ["a", "b", "c"])
        list.lift(at: 1)
        XCTAssertFalse(list.releaseIfOver(at: 1.7))
        list.touch(after, at: 1.75)
        XCTAssertEqual(list.shown(after).map(\.alias), ["a", "b", "c"], "a second touch goes on with what is drawn")
        list.lift(at: 2)
        XCTAssertTrue(list.releaseIfOver(at: 2.81))
        XCTAssertEqual(list.shown(after).map(\.alias), ["b", "a", "d"])
    }

    /// Catches a row that stays as it was while its agent goes on, a line that comes under the finger, a
    /// closed row that looks open, and the next agent of the same pane in the row of the one before.
    func testARowGoesOnInTheLinesItHas() {
        let was = agent("a")
        var now = agent("a", .done, code: "3 files not committed")
        now.currentTask = "Write the tests"
        let row = StillRow(was: was, now: now)
        XCTAssertEqual(row.agent.shownState, .done)
        XCTAssertEqual(row.task, "Write the tests")
        XCTAssertEqual(row.codeParts, [], "a third line waits")
        XCTAssertEqual(StillRow(now).codeParts, ["3 files not committed"])
        XCTAssertFalse(row.isClosed)

        for gone in [StillRow(was: was, now: nil), StillRow(was: was, now: agent("a", .exited)), StillRow(was: was, now: agent("a", first: 2))] {
            XCTAssertTrue(gone.isClosed)
            XCTAssertEqual(gone.agent, was)
        }
        XCTAssertTrue(StillRow(was: was, now: agent("a", first: 2)).isReplaced)
        var away = was
        away.attention = AgentAttention(group: .done, putAway: true)
        XCTAssertFalse(StillRow(was: was, now: away).isClosed, "put away on another device")
        XCTAssertEqual(StillRow(was: was, now: away).agent.movedWord, LaterWords.putAway)
    }

    /// Catches a row that opens into a question card under the finger, and a card whose buttons become
    /// those of another question, or answer one that is over.
    func testNoCardComesAndNoneChanges() {
        var cards = StillQuestions(["asks": question("q1")])
        XCTAssertNil(cards.shown("quiet", now: question("q9")).card)
        XCTAssertEqual(cards.shown("asks", now: question("q1")).card, question("q1"))
        XCTAssertFalse(cards.shown("asks", now: question("q1")).isOver)
        let next = cards.shown("asks", now: question("q2"))
        XCTAssertEqual(next.card, question("q1"))
        XCTAssertTrue(next.isOver)
        var sent = question("q1")
        sent.phase = .sending(PendingOption(index: 1, label: "Yes"))
        _ = cards.shown("asks", now: sent)
        XCTAssertEqual(cards.shown("asks", now: nil).card, sent, "the answer does not turn back into the question")
    }

    // MARK: - Without a connection

    /// Catches rows that move, close or take an answer under the finger because their computer went away,
    /// a kept list that turns into the live one under it when the computer is back, and messages that
    /// wait in the chat and change their places or their buttons meanwhile.
    @MainActor
    func testItStandsStillWhileItsComputerGoesAndComesBack() throws {
        let agents = [agent("a"), agent("b", .blocked)], asks = question("q1")
        func list(_ agents: [Agent]) -> ListShown {
            ListShown(factory: FactoryAgentsList(agents: agents, heads: [], questions: []), currentID: "mac")
        }
        let online = list(agents)
        var offline = list([]) // what the app still had of it can go too
        offline.kept = ["mac": KeptFlock(asOf: Date(timeIntervalSince1970: 100), agents: agents)]
        let hold = ListHold()
        hold.take(online)
        hold.touch(online, cards: { ["p-b": asks] })
        hold.take(offline)
        XCTAssertEqual(hold.drawn?.places, online.places)
        XCTAssertEqual(hold.drawn?.kept, [:])
        XCTAssertFalse(hold.row(agents[0], on: nil).isClosed, "nobody knows whether it closed")
        let card = hold.question("p-b", on: nil, now: asks)
        XCTAssertEqual(card.card, asks)
        XCTAssertTrue(card.isOver, "it takes no answer")
        XCTAssertEqual(offline.waiting, [], "a kept list asks nothing")
        hold.end()
        XCTAssertEqual(hold.drawn?.kept, offline.kept)

        // It is back, and another agent has the pane of b.
        let back = list([agents[0], agent("b", first: 2)])
        hold.touch(offline, cards: { [:] })
        hold.take(back)
        XCTAssertEqual(hold.drawn?.kept, offline.kept)
        XCTAssertFalse(hold.row(agents[0], on: nil).isReplaced)
        XCTAssertTrue(hold.row(agents[1], on: nil).isReplaced, "a tap does not open the other one")
        hold.end()
        XCTAssertEqual(hold.drawn?.kept, [:])
        XCTAssertEqual(hold.drawn?.places, back.places)

        let chat = AgentChatController(), now = Date(timeIntervalSince1970: 1000)
        chat.agentWorks(true)
        chat.isOffline = true
        chat.outbox = AgentOutbox(["m1", "m2"].map { OutboxMessage(id: $0, text: $0, written: now) }, situation: .away, computer: "Work Mac", now: now)
        let waiting = chat.outbox.rows, mark = chat.outbox.mark
        XCTAssertEqual(waiting.count, 2)
        for (isOffline, since) in [(true, 940.0), (false, 940), (false, 400), (true, 400)] {
            chat.isOffline = isOffline
            chat.workingSince = Date(timeIntervalSince1970: since)
            XCTAssertEqual(Array(chat.rows.suffix(2)), waiting)
        }
        XCTAssertEqual(chat.outbox.mark, mark)
    }

    // MARK: - Who needs the user

    /// Catches a pill for a question that was there before or whose row is in view, one that stays once
    /// it was seen or answered, and none when the card goes up and away as the rows move.
    func testWhoCameWhileItWasHeld() {
        typealias Waiting = NewQuestions.Waiting
        let old = Waiting(key: "a", paneID: "a", question: "q1"), b = Waiting(key: "b", paneID: "b", question: "q2"), c = Waiting(key: "c", paneID: "c")
        var new = NewQuestions()
        new.take([old], isHeld: false)
        new.take([old, b], isHeld: true)
        XCTAssertEqual(new.away(inView: []), [b])
        XCTAssertEqual(new.away(inView: ["b"]), [])
        new.take([old, b], isHeld: false)
        XCTAssertEqual(new.away(inView: []), [b], "the rows have moved, and its card is out of view")
        new.see(["b"])
        XCTAssertEqual(new.away(inView: []), [])
        new.take([old, b, c], isHeld: true)
        new.take([old, b, Waiting(key: "c", paneID: "c", question: "q3")], isHeld: true)
        XCTAssertEqual(new.away(inView: []).map(\.key), ["c"], "its question came a moment later")
        new.take([old, b], isHeld: true)
        XCTAssertEqual(new.away(inView: []), [], "answered")
        new.take([Waiting(key: "a", paneID: "a", question: "q4")], isHeld: true)
        XCTAssertEqual(new.away(inView: []).map(\.key), ["a"], "the next question of the same agent")
        XCTAssertEqual([1, 2].map(NewQuestions.words), ["1 needs you", "2 need you"])
        XCTAssertTrue(NewQuestions.isBelow("d", order: ["a", "b", "c", "d"], inView: ["b", "c"]))
        XCTAssertFalse(NewQuestions.isBelow("a", order: ["a", "b", "c", "d"], inView: ["b", "c"]))
        // A card of 2,000 pt with 300 on the screen is in view: no "1 needs you" over it.
        XCTAssertEqual(NewQuestions.inViewShare(height: 100), 0.2)
        XCTAssertLessThan(NewQuestions.inViewShare(height: 2000), 300 / 2000)
    }

    // MARK: - How long it has been at it

    /// Catches a first minute that is counted, and a chat and a card that do not turn at the same moment.
    func testTheWorkingTime() {
        let since = Date(timeIntervalSince1970: 1_000_000)
        func words(_ seconds: TimeInterval) -> String { Agent.workingWords(since: since, now: since.addingTimeInterval(seconds)) }
        XCTAssertEqual([0, 59, 60, 3 * 60 + 59, 65 * 60].map(words),
                       ["Working…", "Working…", "Working for 1 min", "Working for 3 min", "Working for 1 h 5 min"])
        XCTAssertEqual(Agent.workingWords(since: nil, now: since), "Working…")
        // Each tick is just after a full minute, and the first is never ahead of now.
        for now in [since.addingTimeInterval(1234), since.addingTimeInterval(-90)] {
            let first = Agent.minuteTicks(since: since, now: now)
            XCTAssertLessThanOrEqual(first, now)
            let past = first.timeIntervalSince(since)
            XCTAssertEqual(past - (past / 60).rounded(.down) * 60, 0.05, accuracy: 0.01)
        }
    }

    // MARK: - On the screen

    /// A session with nothing in it, and what removes it.
    @MainActor
    private func session() -> (SessionViewModel, () -> Void) {
        let suite = "StillListTests.\(UUID().uuidString)"
        let defaults = UserDefaults(suiteName: suite)!
        let folder = FileManager.default.temporaryDirectory.appendingPathComponent(suite)
        let model = SessionViewModel(settings: SettingsStore(defaults: defaults, computers: ComputerStore(defaults: defaults, secrets: InMemorySecretStore())),
                                     cache: ConversationCache(directory: folder))
        return (model, {
            defaults.removePersistentDomain(forName: suite)
            try? FileManager.default.removeItem(at: folder)
        })
    }

    /// Cards in a list that is held, as `FlockScrollContent` draws them.
    fileprivate struct Cards: View {
        @Observable final class Now {
            var agents: [Agent] = []
            var questions: [String: ApprovalFlow.Card] = [:]
            @ObservationIgnored var frames: [String: CGRect] = [:]
        }

        let now: Now
        let hold: ListHold
        var shown: ListShown { ListShown(factory: FactoryAgentsList(agents: now.agents, heads: [], questions: [])) }

        var body: some View {
            let _ = hold.take(shown)
            VStack(spacing: 8) {
                ForEach(hold.drawn?.factory.agents.running ?? []) { agent in
                    let row = hold.row(agent, on: nil)
                    AgentCard(agent: row.agent, question: hold.question(agent.paneID, on: nil, now: now.questions[agent.paneID]).card, row: row,
                              expanded: .constant(false), answer: { _, _ in })
                        .onGeometryChange(for: CGRect.self) { $0.frame(in: .named("list")) } action: { now.frames[agent.alias] = $0 }
                }
            }
            .frame(width: 360)
            .coordinateSpace(.named("list"))
            .environment(\.listHold, hold)
            .frame(maxHeight: .infinity, alignment: .top)
        }
    }

    /// The list of the Agents page.
    fileprivate struct Page: View {
        @Observable final class Now { var agents: [Agent] = [] }

        let now: Now
        let model: SessionViewModel

        var body: some View {
            FlockView(flock: Flock(now.agents), model: model, question: { _ in nil }, answer: { _, _ in }, expanded: .constant([]), focusedAgent: .constant(nil))
                .environmentObject(model)
        }
    }

    /// Catches a row that goes from Working to Done and says "Working" there for good: it must look as it does
    /// in a list that is drawn for the first time.
    @MainActor
    func testARowThatChangesItsSectionHasItsNewWords() async throws {
        let (model, clean) = session()
        defer { clean() }
        let scene = try XCTUnwrap(UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }.first)
        let since = Date(timeIntervalSinceNow: -330)
        func page(_ state: Agent.State) -> (Page.Now, UIWindow) {
            let now = Page.Now()
            now.agents = agents(state)
            let window = UIWindow(windowScene: scene) // without one a picture of it is empty
            window.frame = CGRect(x: 0, y: 0, width: 400, height: 700)
            window.rootViewController = UIHostingController(rootView: Page(now: now, model: model))
            window.isHidden = false
            return (now, window)
        }
        func agents(_ state: Agent.State) -> [Agent] {
            [("a", .working), ("migrate", state), ("z", .done)].map { Agent(paneID: $0.0, alias: $0.0, state: $0.1, stateSince: since, currentTask: "Fix it", firstSeen: since) }
        }
        func picture(_ window: UIWindow) -> Data {
            UIGraphicsImageRenderer(bounds: window.bounds).pngData { _ in window.drawHierarchy(in: window.bounds, afterScreenUpdates: true) }
        }
        let (_, working) = page(.working), (_, done) = page(.done), (now, window) = page(.working)
        defer { [working, done, window].forEach { $0.isHidden = true } }
        await pump("the two lists, which are not the same") { picture(window) == picture(working) && picture(working) != picture(done) }
        now.agents = agents(.done)
        await pump("the row as it is under Done") { picture(window) == picture(done) }
        now.agents = agents(.working)
        await pump("the row as it is under Working") { picture(window) == picture(working) }
    }

    /// 5.2 (M7). Catches any row that changes its place or its height while the list is held: a third line
    /// that comes or goes, an agent that closes, a new one, a question, one that is done.
    @MainActor
    func testEveryRowKeepsItsPlaceAndItsHeight() async throws {
        let (model, clean) = session()
        defer { clean() }
        let now = Cards.Now(), hold = ListHold()
        now.agents = [agent("a"), agent("b", code: "all on main"), agent("c"), agent("d"), agent("e"), agent("f")]
        let window = UIWindow(frame: CGRect(x: 0, y: 0, width: 400, height: 1200))
        window.rootViewController = UIHostingController(rootView: Cards(now: now, hold: hold).environmentObject(model))
        window.isHidden = false
        defer { window.isHidden = true }
        await pump("the cards") { now.frames.count == 6 }
        await pumpPastQueuedWork()
        let before = now.frames

        let drawn = try XCTUnwrap(hold.drawn)
        hold.touch(drawn, cards: { [:] })
        let steps: [(String, () -> Void)] = [
            ("a third line comes", { now.agents[0].codeState = "3 files not committed" }),
            ("a third line goes", { now.agents[1].codeState = nil }),
            ("an agent closes", { now.agents.remove(at: 2) }),
            ("a new agent", { now.agents.append(self.agent("aa")) }),
            ("a question", {
                now.agents[2].state = .blocked
                now.questions["p-d"] = self.question("q1")
            }),
            ("done", { now.agents[3].state = .done }),
        ]
        for (what, step) in steps {
            step()
            await pumpPastQueuedWork()
            XCTAssertEqual(now.frames, before, what)
        }

        // Then all of it is there at once.
        hold.end()
        func grew(_ alias: String) -> Bool { (now.frames[alias]?.height ?? 0) > (before[alias]?.height ?? .infinity) }
        await pump("the new agent, the question first, and the third line") {
            now.frames["aa"] != nil && now.frames["d"]?.minY == 0 && grew("d") && grew("a")
        }
    }
}
#endif
