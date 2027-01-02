@testable import SheepdogKit
import XCTest

final class AllAgentsTests: XCTestCase {
    func testFilters() {
        let blocked = Agent(paneID: "a", alias: "a", state: .blocked)
        let working = Agent(paneID: "b", alias: "b", state: .working)
        let idle = Agent(paneID: "c", alias: "c", state: .idle)
        XCTAssertEqual([blocked, working, idle].filter(AgentFilter.waiting.matches).map(\.alias), ["a"])
        XCTAssertEqual([blocked, working, idle].filter(AgentFilter.working.matches).map(\.alias), ["b"])
        XCTAssertEqual([blocked, working, idle].filter(AgentFilter.all.matches).count, 3)
    }

    /// The badge, the page's summary and the Waiting filter agree with the
    /// list, where an agent at a prompt in its terminal is under Needs you.
    func testAnAgentAtAPromptInItsTerminalIsCountedAsWaiting() {
        var agent = Agent(paneID: "a", alias: "a", state: .done, lastBlock: .init(question: "which one?"), attention: AgentAttention(group: .needsYou))
        agent.lastBlock?.unread = true
        let list = FactoryAgentsList(agents: [agent], heads: [], questions: [])
        XCTAssertEqual(list.agents.sections.map(\.group), [.needsYou])
        XCTAssertEqual(list.waitingCount, 1)
        XCTAssertEqual(list.shown(.waiting).map(\.alias), ["a"])
        agent.lastBlock?.unread = nil
        XCTAssertEqual(FactoryAgentsList(agents: [agent], heads: [], questions: []).waitingCount, 0)
    }

    func testTwoColumnsKeepTheReadingOrder() {
        let (left, right) = AgentFilter.columns([1, 2, 3, 4, 5])
        XCTAssertEqual(left, [1, 3, 5])
        XCTAssertEqual(right, [2, 4])
    }

    func testAtTheLargestTextAllAgentsIsOneColumn() {
        XCTAssertEqual(AgentFilter.columns([1, 2, 3, 4], accessibilitySize: true), [[1, 2, 3, 4]], "one column, every card, in order")
        XCTAssertEqual(AgentFilter.columns([1, 2, 3, 4], accessibilitySize: false), [[1, 3], [2, 4]])
    }

    func testEarlierIsTheThreeBeforeTheNewestNewestFirst() {
        let entries = (1 ... 6).map { Agent.JournalEntry(event: "e\($0)", lastAssistant: $0 == 3 ? "  " : "m\($0)") }
        let agent = Agent(paneID: "a", alias: "a", state: .done, journal: entries)
        XCTAssertEqual(agent.lastWorkerMessage?.lastAssistant, "m6")
        XCTAssertEqual(agent.earlierWorkerMessages().map(\.lastAssistant), ["m5", "m4", "m2"], "skips empty ones")
        XCTAssertTrue(Agent(paneID: "b", alias: "b", state: .done, journal: [entries[0]]).earlierWorkerMessages().isEmpty)
    }

    // MARK: The page's filters, asks and buttons (lowered from the iPad UI tests)

    private func head(_ id: String, state: String = "running") throws -> FactoryProjectHead {
        let json = #"{"id":"\#(id)","name":"notes","goal":"A notes page","state":"\#(state)","counts":{"working":1}}"#
        return try DaemonClient.decoder.decode(FactoryProjectHead.self, from: Data(json.utf8))
    }

    private func factoryAsk(_ id: String = "fask-del-1") -> PendingAction {
        PendingAction(
            id: id, paneID: "factory:proj-1", kind: "answer_prompt", question: "Delete the old notes table?",
            options: [PendingOption(index: 1, label: "Keep it", isDefault: true), PendingOption(index: 2, label: "Delete it")],
            agent: "notes", summary: "Delete the old notes table?", command: nil,
            factory: FactoryAskMeta(project: "proj-1", task: "T10", kind: "delete")
        )
    }

    /// Exited and unknown agents have no card: All agents shows "No agents
    /// running." under every filter, not an empty grid. The list is not
    /// empty, so the page shows (not the no-agents screen).
    func testOnlyExitedOrUnknownAgentsLeaveEveryFilterEmpty() {
        let list = FactoryAgentsList(agents: [
            Agent(paneID: "p-old", alias: "old", state: .exited),
            Agent(paneID: "p-stale", alias: "stale", state: .unknown),
        ], heads: [], questions: [])
        XCTAssertFalse(list.isEmpty, "the page shows, with its own empty state")
        for filter in AgentFilter.allCases {
            XCTAssertFalse(list.hasMatches(filter, settled: nil), "\(filter): no card for an exited or unknown agent")
        }
        XCTAssertEqual(AgentFilter.all.emptyText, "No agents running.")
    }

    /// Waiting with nobody blocked is empty while All and Working are not;
    /// a finished agent is neither working nor waiting.
    func testWaitingWithNobodyBlockedIsEmpty() {
        let list = FactoryAgentsList(agents: [
            Agent(paneID: "pay", alias: "payments", state: .working),
            Agent(paneID: "docs", alias: "docs", state: .done),
        ], heads: [], questions: [])
        XCTAssertFalse(list.hasMatches(.waiting, settled: nil))
        XCTAssertEqual(AgentFilter.waiting.emptyText, "No agent is waiting on you.")
        XCTAssertTrue(list.hasMatches(.all, settled: nil))
        XCTAssertTrue(list.hasMatches(.working, settled: nil))
        XCTAssertEqual(list.shown(.working).map(\.alias), ["payments"], "a finished agent is not working")
        XCTAssertEqual(Set(list.shown(.all).map(\.alias)), ["payments", "docs"])
    }

    /// A factory ask answered on this phone: the state refresh right after
    /// drops it, and its settled card lingers under All and Waiting, not
    /// under Working.
    func testAnAnsweredFactoryAskLingersUnderAllButNotWorking() throws {
        let ask = factoryAsk()
        let agents = [Agent(paneID: "p-pay", alias: "payments", state: .working)]
        var flow = ApprovalFlow()
        XCTAssertEqual(flow.present(ask), .appeared)
        let listed = FactoryAgentsList(agents: agents, heads: [try head("proj-1")], questions: [ask])
        XCTAssertNil(listed.settledAsk(from: flow.card), "open: it is the listed card, not a lingering one")

        _ = try XCTUnwrap(flow.tap(ask, index: 1))
        XCTAssertEqual(flow.succeeded(pendingID: ask.id, spoken: "Answered."), .settled)
        XCTAssertNil(listed.settledAsk(from: flow.card), "still listed: shown once, as the listed card")

        // The refresh after the answer no longer has it.
        flow.retain(open: [])
        flow.present(nil)
        let refreshed = FactoryAgentsList(agents: agents, heads: [try head("proj-1")], questions: [])
        let settled = refreshed.settledAsk(from: flow.card)
        XCTAssertEqual(settled?.id, ask.id, "the answered card lingers")
        XCTAssertEqual(refreshed.asks(.all, settled: settled).map(\.id), [ask.id])
        XCTAssertEqual(refreshed.asks(.waiting, settled: settled).map(\.id), [ask.id])
        XCTAssertEqual(refreshed.asks(.working, settled: settled), [], "Working shows no ask")

        let onlyTheAsk = FactoryAgentsList(agents: [], heads: [], questions: [])
        XCTAssertTrue(onlyTheAsk.hasMatches(.all, settled: settled), "the lingering card is not an empty page")
        XCTAssertFalse(onlyTheAsk.hasMatches(.working, settled: settled))

        XCTAssertNil(refreshed.settledAsk(from: ApprovalFlow.Card(pending: ask)),
                     "an open card the state dropped was resolved elsewhere: it does not linger")

        var plain = ask
        plain.factory = nil
        XCTAssertNil(refreshed.settledAsk(from: ApprovalFlow.Card(pending: plain, phase: .answered(outcome: "Answered", spoken: nil))),
                     "an agent's question lingers on its agent's card, not as a factory ask")
    }

    /// Factory projects alone fill the page: any project under All, a
    /// running one under Working; a finished one is not working.
    func testFactoryProjectsAloneFillAllAndWorking() throws {
        let running = FactoryAgentsList(agents: [], heads: [try head("proj-1")], questions: [])
        XCTAssertTrue(running.hasMatches(.all, settled: nil), "All: a factory project is a card")
        XCTAssertTrue(running.hasMatches(.working, settled: nil), "Working: a running project is a card")
        XCTAssertFalse(running.hasMatches(.waiting, settled: nil), "nobody waits on a project that is not stuck")
        let finished = FactoryAgentsList(agents: [], heads: [try head("proj-2", state: "finished")], questions: [])
        XCTAssertTrue(finished.hasMatches(.all, settled: nil), "All: a finished project is a card")
        XCTAssertFalse(finished.hasMatches(.working, settled: nil), "a finished project is not working")
    }

    /// Expand all opens every shown card without a question, and then says
    /// Collapse all; Collapse all closes only those.
    func testExpandAllSkipsCardsWithAQuestion() {
        let shown = [
            Agent(paneID: "a", alias: "auth", state: .blocked),
            Agent(paneID: "b", alias: "billing", state: .working),
            Agent(paneID: "c", alias: "docs", state: .done),
        ]
        let button = ExpandAll(shown: shown) { $0 == "a" }
        XCTAssertEqual(button.ids, ["b", "c"], "a card with a question is left as it is")
        XCTAssertFalse(button.allExpanded([]), "Expand all")
        let open = button.toggled(["home|x"])
        XCTAssertEqual(open, ["b", "c", "home|x"])
        XCTAssertTrue(button.allExpanded(open), "Collapse all")
        XCTAssertEqual(button.toggled(open), ["home|x"], "another computer's open card stays open")
        XCTAssertFalse(ExpandAll(shown: [shown[0]]) { _ in true }.allExpanded([]), "nothing to open says Expand all")
    }

    /// The subtitle adds up the current computer and every other computer
    /// that is online; one that is offline or still connecting is left out.
    func testTheSubtitleCountsOnlyOnlineComputers() throws {
        let current = FactoryAgentsList(
            agents: [Agent(paneID: "p-pay", alias: "payments", state: .working)],
            heads: [try head("proj-1")], questions: [factoryAsk()]
        )
        let home = ComputerSnapshot(id: "home", name: "Home Mac", isCurrent: false, reachability: .online, agents: [
            Agent(paneID: "h1", alias: "writer", state: .blocked),
            Agent(paneID: "h2", alias: "editor", state: .working),
        ])
        let lab = ComputerSnapshot(id: "lab", name: "Lab Mac", isCurrent: false, reachability: .offline(since: nil),
                                   agents: [Agent(paneID: "l1", alias: "old", state: .blocked)], factoryHeads: [try head("proj-9")])
        let attic = ComputerSnapshot(id: "attic", name: "Attic Mac", isCurrent: false, reachability: .connecting,
                                     agents: [Agent(paneID: "t1", alias: "slow", state: .working)])
        XCTAssertEqual(ComputerSnapshot.allAgentsSummary(current: current, others: [home, lab, attic]),
                       "3 agents · 1 factory project · 2 waiting")
        XCTAssertEqual(ComputerSnapshot.allAgentsSummary(current: current, away: true, others: [home, lab, attic]),
                       "3 agents · 1 factory project · 1 waiting", "what is kept of a computer that is away waits for nobody")
    }
}
