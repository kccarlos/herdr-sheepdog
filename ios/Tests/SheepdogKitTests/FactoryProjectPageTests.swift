import Foundation
import XCTest
@testable import SheepdogKit

/// What a project's page shows (dev/design/0016-factory-ui.md section 2): the coordinator's terminal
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

    /// Terminal and Board together from 800 pt, on iPad only.
    func testTheBoardIsBesideTheTerminalFrom800Points() {
        for (isRegular, width, beside) in [(true, 799.0, false), (true, 800, true), (false, 900, false)] {
            XCTAssertEqual(FactoryBoardLayout.isBesideTerminal(isRegular: isRegular, pageWidth: width), beside, "\(width)")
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
            ("the counts", computer([try head(counts: ["working": 2, "done": 1])]), .init(.progress, "1 of 3 done · 2 working")),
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
                       "9 of 21 done · 2 waiting on you · 1 blocked · 2 working · 1 waiting on CI · 1 new stage")
        XCTAssertTrue(item.accessibilitySummary.hasSuffix("1 new stage, 5 not started"), item.accessibilitySummary)
        XCTAssertEqual(item.barCounts, [9, 2, 3, 7], "green, amber, blue, gray")
    }

    /// Nothing moves in a stopped project, nor in one that can't start: its begun work is paused and gray.
    func testBegunWorkIsPausedWhileTheProjectCannotRun() throws {
        let counts = ["working": 1, "ci": 1, "owner_answer": 1, "done": 2]
        var cannotStart = try head(counts: counts)
        cannotStart.blocked = true
        for head in [try head(state: "stopped", counts: counts), cannotStart] {
            let item = try XCTUnwrap(computer([head]).factoryList.items.first)
            XCTAssertEqual(item.countsLine, "2 of 5 done · 1 waiting on you · 2 paused")
            XCTAssertEqual(item.barCounts, [2, 1, 0, 2])
        }
    }

    /// Each part is its share of the bar, but never too narrow to see.
    func testTheBarsPartsFillItsWidth() {
        XCTAssertEqual(FactoryAgentsList.Item.barWidths([3, 0, 1, 0], in: 102), [75, 0, 25, 0])
        XCTAssertEqual(FactoryAgentsList.Item.barWidths([97, 1, 1, 1], in: 106), [82, 6, 6, 6])
        // Widening one part can make the next too narrow.
        XCTAssertEqual(FactoryAgentsList.Item.barWidths([1, 6, 93, 0], in: 104), [6, 6, 88, 0])
        XCTAssertEqual(FactoryAgentsList.Item.barWidths([0, 0, 0, 5], in: 100), [0, 0, 0, 100])
    }

    /// The Board says what a missing coordinator means, unless an alert that stops it already does.
    func testTheBoardSaysTheCoordinatorIsStarting() throws {
        XCTAssertEqual(FactoryProjectBoard(head: try head(pane: nil), tasks: []).barNote,
                       "The coordinator is starting. Its terminal opens on the project's page.")
        XCTAssertNil(FactoryProjectBoard(head: try head(), tasks: []).barNote)
        for kind in ["agents_down", "no_pool", "disk", "consent_prompt"] {
            XCTAssertNil(FactoryProjectBoard(head: try head(pane: nil, alert: .init(kind: kind, cause: "x")), tasks: []).barNote, kind)
        }
        XCTAssertNotNil(FactoryProjectBoard(head: try head(pane: nil, alert: .init(kind: "ci_stalled", cause: "x")), tasks: []).barNote)
    }
}
