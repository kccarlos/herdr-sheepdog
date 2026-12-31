@testable import SheepdogKit
import XCTest

final class FlockTests: XCTestCase {
    private func agent(_ alias: String, _ state: Agent.State) -> Agent {
        Agent(paneID: "p-\(alias)", alias: alias, state: state)
    }

    func testRunningStates() {
        XCTAssertTrue(Agent.State.idle.isRunning)
        XCTAssertTrue(Agent.State.working.isRunning)
        XCTAssertTrue(Agent.State.blocked.isRunning)
        XCTAssertTrue(Agent.State.done.isRunning)
        XCTAssertFalse(Agent.State.unknown.isRunning)
        XCTAssertFalse(Agent.State.exited.isRunning)
    }

    func testSortsBlockedThenWorkingThenIdleAndDoneByAlias() {
        let flock = Flock([
            agent("zeta", .done), agent("auth", .idle), agent("deploy", .working),
            agent("billing", .blocked), agent("api", .working), agent("old", .exited), agent("ghost", .unknown),
        ])
        XCTAssertEqual(flock.running.map(\.alias), ["billing", "api", "deploy", "auth", "zeta"])
        XCTAssertEqual(flock.notRunning.map(\.alias), ["ghost", "old"])
        XCTAssertEqual(flock.all.count, 7)
    }

    func testABlockedAgentIsNeverFolded() {
        let flock = Flock([agent("a", .blocked), agent("b", .exited)])
        XCTAssertEqual(flock.running.map(\.alias), ["a"])
        XCTAssertFalse(flock.notRunning.contains { $0.state == .blocked })
    }

    /// Two sessions in one terminal: a card each, and none for the terminal unless it needs the user.
    /// It can still be found by its id, for the way to it.
    func testSessionsStandForTheTerminalThatCarriesThem() throws {
        func list(_ group: String) throws -> FactoryAgentsList {
            let agents = try DaemonClient.decoder.decode([Agent].self, from: Data("""
            [{"pane_id":"t1","alias":"shop","state":"unknown","sessions":2,"attention":{"group":"\(group)"}},
             {"pane_id":"t1.aaaa","alias":"Fix the login","state":"working","view_only":true,"terminal":"t1"},
             {"pane_id":"t1.bbbb","alias":"shop bbbb","state":"idle","view_only":true,"terminal":"t1"}]
            """.utf8))
            XCTAssertEqual(agents.map(\.isViewOnly), [false, true, true])
            XCTAssertEqual(agents[1].terminal, "t1")
            XCTAssertTrue(Flock(agents).all.contains { $0.paneID == "t1" })
            return FactoryAgentsList(agents: agents, heads: [], questions: [])
        }
        XCTAssertEqual(try list("not_running").agents.all.map(\.paneID), ["t1.aaaa", "t1.bbbb"])
        XCTAssertEqual(try list("needs_you").agents.all.map(\.paneID), ["t1", "t1.aaaa", "t1.bbbb"])
    }

    /// It is counted as waiting, and says where to answer: no question, no terminal.
    func testASessionThatWaitsIsAnsweredWhereItWasStarted() throws {
        let agent = try DaemonClient.decoder.decode(Agent.self, from: Data(
            #"{"pane_id":"t1.aaaa","alias":"a","state":"unknown","view_only":true,"attention":{"group":"needs_you"}}"#.utf8))
        XCTAssertEqual(agent.shownState, .blocked)
        XCTAssertEqual(Flock([agent]).waitingCount, 1)
        XCTAssertEqual(agent.cardLine, "Waits for you. Answer it where you started it.")
        XCTAssertEqual(agent.chipSubtitle(pending: nil), "Waits for you. Answer it where you started it.")
    }

    /// It runs, whatever it does: not among the agents that are gone.
    func testASessionWithoutAKnownStateRuns() throws {
        let agent = try DaemonClient.decoder.decode(Agent.self, from: Data(
            #"{"pane_id":"t1.aaaa","alias":"a","state":"unknown","view_only":true,"attention":{"group":"running"}}"#.utf8))
        XCTAssertEqual(agent.shownState, .running)
        XCTAssertEqual(Flock([agent]).sections.map(\.title), ["Running"])
        XCTAssertTrue(Flock([agent]).notRunning.isEmpty)
    }

    func testWaitingCountsOnlyBlocked() {
        XCTAssertEqual(Flock([agent("a", .blocked), agent("b", .blocked), agent("c", .working)]).waitingCount, 2)
        XCTAssertEqual(Flock([agent("c", .working), agent("d", .exited)]).waitingCount, 0)
        XCTAssertTrue(Flock([]).isEmpty)
    }
}
