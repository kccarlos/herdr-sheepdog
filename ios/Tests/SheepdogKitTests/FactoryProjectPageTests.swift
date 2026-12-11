import Foundation
import XCTest
@testable import SheepdogKit

/// What a project's page shows (docs/dev/design/factory-ui.md section 2): the coordinator's terminal
/// or the Board, the one status line, and the counts.
final class FactoryProjectPageTests: XCTestCase {
    private func head(
        state: String = "running", counts: [String: Int] = ["working": 1], pane: String? = "coord-1",
        alert: FactoryProjectAlert? = nil, goalUndelivered: Bool = false
    ) throws -> FactoryProjectHead {
        var json: [String: Any] = ["id": "p1", "name": "notes", "goal": "A notes page", "state": state, "counts": counts,
                                   "folder": "~/code/notes", "goal_undelivered": goalUndelivered]
        json["coordinator_pane"] = pane
        json["alert"] = alert.map { ["kind": $0.kind, "cause": $0.cause].merging($0.fix.map { ["fix": $0] } ?? [:]) { a, _ in a } }
        return try DaemonClient.decoder.decode(FactoryProjectHead.self, from: JSONSerialization.data(withJSONObject: json))
    }

    private func computer(_ heads: [FactoryProjectHead], reachability: Reachability = .online, blocked: Bool = false,
                          asks: Int = 0) -> ComputerSnapshot {
        let questions = (0 ..< asks).map {
            PendingAction(id: "fask-\($0)", paneID: "factory:p1", kind: "answer_prompt", question: "Delete it?", options: [],
                          agent: "notes", factory: FactoryAskMeta(project: "p1", task: "T\($0)", kind: "delete"))
        }
        return ComputerSnapshot(id: "c", name: "Work Mac", isCurrent: true, reachability: reachability,
                                agents: [Agent(paneID: "coord-1", alias: "notes", state: blocked ? .blocked : .working)],
                                questions: questions, factoryHeads: heads)
    }

    /// The terminal only while a coordinator runs on a computer that answers; everything else is the Board.
    func testTheTerminalShowsOnlyWhileItsCoordinatorRuns() throws {
        let rows: [(String, FactoryProjectHead?, Reachability, String?)] = [
            ("running", try head(), .online, "coord-1"),
            ("a short break in the link keeps it", try head(), .connecting, "coord-1"),
            ("offline", try head(), .offline(since: nil), nil),
            ("the coordinator is starting", try head(pane: nil), .online, nil),
            ("a blank pane", try head(pane: "  "), .online, nil),
            ("stopped, with a stale pane", try head(state: "stopped"), .online, nil),
            ("finished, with a stale pane", try head(state: "finished"), .online, nil),
            ("gone", nil, .online, nil),
        ]
        for (name, head, reachability, pane) in rows {
            XCTAssertEqual(computer(head.map { [$0] } ?? [], reachability: reachability).coordinatorPane(of: "p1"), pane, name)
        }
    }

    /// The first that fits, in the design's order. Amber is only for what the owner can do something about.
    func testTheStatusLineIsTheFirstThatFits() throws {
        let signedOut = FactoryProjectAlert(kind: "agents_down", cause: "claude is signed out", fix: "sign in to claude")
        let noQuota = FactoryProjectAlert(kind: "no_pool", cause: "claude quota used up until 3:04 PM")
        let offline = Reachability.offline(since: nil)
        let rows: [(String, ComputerSnapshot, FactoryStatusLine)] = [
            ("offline, before everything", computer([try head(alert: signedOut)], reachability: offline, blocked: true, asks: 1),
             .init(.offline, "Can't reach Work Mac. This may be out of date.")),
            ("a question, before a prompt", computer([try head(alert: signedOut)], blocked: true, asks: 1),
             .init(.question, "1 question for you", isAmber: true)),
            ("questions", computer([try head()], asks: 2), .init(.question, "2 questions for you", isAmber: true)),
            ("a prompt, before an alert", computer([try head(alert: signedOut)], blocked: true),
             .init(.prompt, "The coordinator is waiting at a prompt. Answer it with the keys.", isAmber: true)),
            ("an alert the owner can fix, before the counts", computer([try head(alert: signedOut)]),
             .init(.alert, "claude is signed out", isAmber: true)),
            ("out of quota: the owner can only wait, so gray", computer([try head(alert: noQuota)]),
             .init(.alert, "claude quota used up until 3:04 PM")),
            ("no plan", computer([try head(counts: [:])]), .init(.progress, "No plan yet")),
            ("the counts", computer([try head(counts: ["working": 2, "done": 1])]), .init(.progress, "2 working · 1 of 3 done")),
        ]
        for (name, computer, line) in rows {
            let item = try XCTUnwrap(computer.factoryList.items.first)
            XCTAssertEqual(computer.statusLine(of: item), line, name)
        }
    }

    /// Every task is in exactly one part of the counts, so the parts add up to the total.
    func testTheCountsAddUp() throws {
        let counts = ["working": 2, "ci": 1, "blocked_or_failed": 1, "owner_answer": 1, "owner_gate": 1,
                      "queued": 2, "waiting_on_dep": 3, "new_stage": 1, "done": 9]
        let item = try XCTUnwrap(computer([try head(counts: counts)]).factoryList.items.first)
        XCTAssertEqual(item.countsLine,
                       "2 working · 1 blocked · 1 new stage · 1 waiting on CI · 2 waiting on you · 5 not started · 9 of 21 done")
    }

    /// Before a plan the owner just tells the coordinator, so New goal waits for tasks; a goal that
    /// never arrived and a finished project need it anyway.
    func testNewGoalWaitsForAPlan() throws {
        let task = try DaemonClient.decoder.decode(FactoryTask.self, from: Data(#"{"ref":"T1","title":"x","stage":"working","layer":0,"rounds":0,"steps":[]}"#.utf8))
        XCTAssertFalse(FactoryProjectBoard(head: try head(), tasks: []).showsGoalAction)
        XCTAssertTrue(FactoryProjectBoard(head: try head(), tasks: [task]).showsGoalAction)
        XCTAssertTrue(FactoryProjectBoard(head: try head(goalUndelivered: true), tasks: []).showsGoalAction)
        XCTAssertTrue(FactoryProjectBoard(head: try head(state: "finished", pane: nil), tasks: []).showsGoalAction)
    }

    /// The Board says what a missing coordinator means, unless an alert already does.
    func testTheBoardSaysTheCoordinatorIsStarting() throws {
        XCTAssertEqual(FactoryProjectBoard(head: try head(pane: nil), tasks: []).barNote,
                       "The coordinator is starting. This page turns into its terminal.")
        XCTAssertNil(FactoryProjectBoard(head: try head(), tasks: []).barNote)
        XCTAssertNil(FactoryProjectBoard(head: try head(pane: nil, alert: .init(kind: "agents_down", cause: "signed out")), tasks: []).barNote)
    }
}
