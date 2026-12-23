import Foundation
import XCTest
@testable import SheepdogKit

/// Failing unit tests for app-factory PR 9 (`dev/design/0015-app-factory.md`
/// §4, §5.3, §6.1–6.2, D10–D12, §10 row 9; `FactoryProject*`, `FactoryWindow*`,
/// `FactoryWindowStates*`; `slice14-wording.md`).
final class FactoryProjectBoardTests: XCTestCase {
    private let now = RFC3339Date.date(from: "2026-11-25T11:32:00Z")!

    private func head(
        id: String = "proj-1", name: String = "notes", goal: String = "A notes page with search",
        state: FactoryProjectState = .running, counts: [String: Int] = [:],
        folder: String? = "~/code/notes", coordinatorPane: String? = "coord-notes-1",
        alert: FactoryProjectAlert? = nil, goalUndelivered: Bool? = nil, plan: String? = nil
    ) throws -> FactoryProjectHead {
        var o: [String: Any] = ["id": id, "name": name, "goal": goal, "state": state.rawValue, "counts": counts]
        folder.map { o["folder"] = $0 }; coordinatorPane.map { o["coordinator_pane"] = $0 }
        goalUndelivered.map { o["goal_undelivered"] = $0 }
        plan.map { o["plan"] = $0 }
        if let a = alert { o["alert"] = ["kind": a.kind, "cause": a.cause].merging(a.fix.map { ["fix": $0] } ?? [:]) { _, r in r } }
        return try DaemonClient.decoder.decode(FactoryProjectHead.self, from: JSONSerialization.data(withJSONObject: o))
    }

    private func decodeTasks(_ json: String) throws -> [FactoryTask] {
        try DaemonClient.decoder.decode([FactoryTask].self, from: Data(json.utf8))
    }

    /// Board header, task grouping & layer sort, and the step in each row.
    func testBoardGroupingAndSteps() throws {
        let project = try head(counts: ["working": 3, "owner_answer": 1, "waiting_on_dep": 1, "done": 9])
        let tasks = try decodeTasks(#"""
        [
          {"ref":"T11","title":"feat: sync","stage":"waiting_on_dep","why_waiting":"Waiting on T8","after":["T8"],"dependents":[],"layer":2,"rounds":0,"steps":[{"name":"planned","state":"now"},{"name":"implementing","state":"todo"}]},
          {"ref":"T8","title":"feat: tags","stage":"working","why_waiting":"Worker is working","after":["T6"],"dependents":["T11"],"layer":1,"rounds":1,"run_role":"worker","run_cli":"codex","run_started_at":"2026-11-25T11:01:00Z","last_actor_decision":{"at":"2026-11-25T11:03:00Z","by":"coordinator","decision":"sent back","why":"the tag index must be case-insensitive"},"steps":[{"name":"planned","state":"done"},{"name":"implementing","state":"now","text":"sent back from review round 1; 1 round done"},{"name":"review","state":"todo","text":"needs 2 passing, at most 5"},{"name":"CI","state":"todo"},{"name":"merged","state":"todo"}]},
          {"ref":"T7","title":"feat: search","stage":"working","why_waiting":"In review round 2","after":[],"dependents":[],"layer":0,"rounds":1,"run_role":"reviewer","run_cli":"claude","run_started_at":"2026-11-25T11:26:00Z","last_actor_decision":{"at":"2026-11-25T11:05:00Z","by":"owner","decision":"answered ask-1"},"steps":[{"name":"planned","state":"done"},{"name":"implementing","state":"done"},{"name":"review","state":"now","text":"review round 2; needs 2 passing, at most 5"},{"name":"CI","state":"todo"},{"name":"merged","state":"todo"}]},
          {"ref":"T10","title":"feat: import","stage":"owner_answer","why_waiting":"Delete the old notes table?","after":[],"dependents":[],"layer":0,"rounds":0,"steps":[{"name":"planned","state":"done"},{"name":"implementing","state":"now"}]},
          {"ref":"T12","title":"feat: hotfix","stage":"ci","why_waiting":"Merging now, by your override","after":[],"dependents":[],"layer":0,"rounds":0,"steps":[{"name":"planned","state":"done"},{"name":"implementing","state":"done"},{"name":"review","state":"skipped","text":"skipped by your override"},{"name":"CI","state":"now"}]},
          {"ref":"T9","title":"feat: export to PDF","stage":"done","after":[],"dependents":[],"layer":0,"rounds":0,"steps":[{"name":"planned","state":"done"},{"name":"dropped","state":"ended","text":"ended without merging"}]},
          {"ref":"T14","title":"feat: search filters","stage":"done","after":[],"dependents":[],"layer":0,"rounds":0,"steps":[{"name":"planned","state":"done"},{"name":"merged","state":"done"}]}
        ]
        """#)
        let ask = PendingAction(id: "fask-1", paneID: "factory:proj-1", kind: "answer_prompt", question: "Delete?", options: [PendingOption(index: 1, label: "Keep it")], agent: "notes", factory: FactoryAskMeta(project: "proj-1", task: "T10", kind: "delete"))
        let other = PendingAction(id: "fask-2", paneID: "factory:proj-2", kind: "answer_prompt", question: "Other?", options: [], agent: "photos", factory: FactoryAskMeta(project: "proj-2", task: nil, kind: "release"))

        let board = FactoryProjectBoard(head: project, tasks: tasks, asks: [ask, other], now: now)
        XCTAssertEqual(board.head.goal, "A notes page with search")
        XCTAssertEqual(board.stateWord, "running")
        XCTAssertEqual(board.countsLine, "9 of 14 done · 1 waiting on you · 3 working")
        XCTAssertEqual(board.openAsks.map(\.id), ["fask-1"])

        XCTAssertEqual(board.activeGroups.map(\.title), ["Needs you", "Working"], "CI is work too")
        XCTAssertEqual(board.activeGroups[1].tasks.map(\.ref), ["T7", "T12", "T8"], "sorted by layer ascending")
        XCTAssertEqual(board.notStartedTasks.map(\.ref), ["T11"])
        XCTAssertEqual(board.notStartedFoldLabel, "Not started (1)")
        XCTAssertEqual(board.doneTasks.map(\.ref), ["T9", "T14"])
        XCTAssertEqual(board.doneFoldLabel, "Done (2)")

        XCTAssertEqual(board.activeGroups[1].tasks.map(\.text), ["Review round 2", "Merging now, by your override", "Sent back from review round 1"])
        XCTAssertEqual(board.activeGroups[1].tasks.map(\.time), ["6 min", nil, "31 min"])
        XCTAssertEqual(board.activeGroups[0].tasks[0].marks, [.done, .now(.needsYou)], "a mark for each step, the current one in the task's colour")
        XCTAssertEqual((board.notStartedTasks + board.doneTasks).flatMap(\.marks), [], "none for a task that has not begun or is done")
        XCTAssertEqual(board.doneTasks[0].text, "Ended without merging")
        XCTAssertEqual(board.doneTasks[1].text, "Merged")
    }

    private func task(_ ref: String, _ stage: String, why: String? = nil, role: String? = nil, started: String? = nil,
                      ended: String? = nil, after: [String] = [], steps: [(String, String)] = []) throws -> FactoryTask {
        var o: [String: Any] = ["ref": ref, "title": "feat", "stage": stage, "layer": 0, "rounds": 0, "steps": steps.map { ["name": $0.0, "state": $0.1] }]
        o["why_waiting"] = why; o["run_role"] = role; o["run_started_at"] = started
        o["ended_at"] = ended; o["after"] = after
        return try DaemonClient.decoder.decode(FactoryTask.self, from: JSONSerialization.data(withJSONObject: o))
    }

    /// The one line under a task's title, by the first rule that fits (dev/design/0022-ios-factory-pages.md section 4).
    func testARowSaysOneThing() throws {
        let implementing = [("planned", "done"), ("implementing", "now")], run = "2026-11-25T11:14:00Z"
        let reviewed = [("planned", "done"), ("review", "done"), ("CI", "now")]
        let quota = "waiting for quota until 3:04 PM"
        var cannotStart = try head()
        cannotStart.blocked = true
        let running = try head(), stopped = try head(state: .stopped)
        let cases: [(task: FactoryTask, head: FactoryProjectHead, text: String, time: String?)] = [
            (try task("a live run", "working", why: "Worker is working", role: "worker", started: "2026-11-25T09:17:00Z", steps: implementing), running, "Implementing", "2 h 15 min"),
            (try task("a live run without its start", "working", why: "Worker is working", role: "worker", steps: implementing), running, "Implementing", nil),
            (try task("a question to you while its worker's terminal is open", "owner_answer", why: "Delete it?", role: "worker", started: run, steps: implementing), running, "Waiting on you", nil),
            (try task("a question of a stopped project", "owner_gate", why: "Delete it?", steps: implementing), stopped, "Waiting on you", nil),
            (try task("a recap while its worker's terminal is open", "blocked_or_failed", why: "At size recap, waiting on the coordinator", role: "worker", started: run, steps: implementing), running, "At size recap, waiting on the coordinator", nil),
            (try task("blocked in a stopped project", "blocked_or_failed", why: "CI red", steps: implementing), stopped, "CI red", nil),
            (try task("the run of a stopped project", "working", why: "Project is stopped", role: "worker", started: run, steps: implementing), stopped, "Paused", nil),
            (try task("the run of a project that can't start", "ci", why: "CI is running", role: "worker", started: run, steps: implementing), cannotStart, "Paused", nil),
            (try task("done in a stopped project", "done", steps: [("planned", "done"), ("merged", "done")]), stopped, "Merged", nil),
            (try task("not begun in a stopped project", "queued"), stopped, "Next", nil),
            (try task("not begun after another", "waiting_on_dep", after: ["T1", "T2"]), stopped, "After T2", nil),
            (try task("not begun after a dropped, a split and a closed one", "waiting_on_dep", after: ["T3", "T4", "T5"]), stopped, "After T3, T4", nil),
            (try task("reviewed, waits for its merge", "waiting_on_dep", why: "merges after T2", steps: reviewed), running, "Merges after T2", nil),
            (try task("no run", "working", why: quota, steps: implementing), running, "Waiting for quota until 3:04 PM", nil),
            (try task("no reason and no steps", "blocked_or_failed", why: ""), running, "Blocked", nil),
        ]
        for (task, head, text, time) in cases {
            let others = [try self.task("T1", "done"), try self.task("T2", "ci")]
                + [try self.task("T3", "done", steps: [("dropped", "ended")]), try self.task("T4", "done", steps: [("split", "ended")]), try self.task("T5", "done", steps: [("closed", "ended")])]
            let board = FactoryProjectBoard(head: head, tasks: others + [task], now: now)
            let row = try XCTUnwrap((board.activeGroups.flatMap(\.tasks) + board.notStartedTasks + board.doneTasks).first { $0.ref == task.ref })
            XCTAssertEqual(row.text, text, task.ref)
            XCTAssertEqual(row.time, time, task.ref)
        }
    }

    /// Every stage's word and colour. Amber is only for what waits on the owner.
    func testEveryStageHasOneWordAndColour() throws {
        let running = try head(), stopped = try head(state: .stopped), finished = try head(state: .finished)
        let cases: [(String, FactoryProjectHead, String, FactoryTaskStatus.Tone)] = [
            ("done", stopped, "done", .done), ("owner_answer", running, "waiting on you", .needsYou), ("owner_gate", stopped, "waiting on you", .needsYou),
            ("blocked_or_failed", running, "blocked", .quiet), ("working", running, "working", .working), ("working", stopped, "paused", .quiet),
            ("ci", running, "waiting on CI", .working), ("ci", stopped, "paused", .quiet), ("working", finished, "working", .working),
            ("queued", running, "not started", .quiet), ("waiting_on_dep", running, "not started", .quiet), ("new_stage", running, "new stage", .quiet),
        ]
        for (stage, head, word, tone) in cases {
            let status = FactoryTaskStatus(stage: stage, paused: head.isPaused)
            XCTAssertEqual(status.word, word, stage)
            XCTAssertEqual(status.tone, tone, stage)
        }
        XCTAssertEqual(FactoryTaskStatus(stage: "queued", reviewed: true, paused: false).word, "waiting on others")
    }

    /// Queued and waiting tasks fold, except one that was reviewed and waits for its merge. The fold is open when it is all there is to do.
    func testTheNotStartedFold() throws {
        let merging = [("planned", "done"), ("implementing", "done"), ("review", "skipped"), ("CI", "now")]
        let idle = [try task("T1", "queued", steps: [("planned", "now"), ("review", "todo")]), try task("T2", "waiting_on_dep"), try task("T3", "done")]
        let board = FactoryProjectBoard(head: try head(), tasks: idle)
        XCTAssertEqual(board.notStartedTasks.map(\.ref), ["T1", "T2"])
        XCTAssertTrue(board.activeGroups.isEmpty)
        XCTAssertTrue(board.opensNotStarted)
        XCTAssertFalse(FactoryProjectBoard(head: try head(), tasks: Array(idle.prefix(2))).isEmptyTasks, "planned but not started is not an empty project")

        let busy = FactoryProjectBoard(head: try head(), tasks: idle + [try task("T4", "waiting_on_dep", steps: merging)])
        XCTAssertEqual(busy.notStartedTasks.map(\.ref), ["T1", "T2"])
        XCTAssertEqual(busy.activeGroups.map(\.title), ["Waiting on others"])
        XCTAssertFalse(busy.opensNotStarted)
    }

    func testDoneIsNewestFirstAndUndatedLast() throws {
        let board = FactoryProjectBoard(head: try head(), tasks: [
            try task("undated 1", "done"), try task("old", "done", ended: "2026-11-24T10:00:00Z"),
            try task("undated 2", "done"), try task("new", "done", ended: "2026-11-25T10:00:00Z"),
        ])
        XCTAssertEqual(board.doneTasks.map(\.ref), ["new", "old", "undated 1", "undated 2"])
    }

    /// Stop/Resume actions, confirm dialog copy, board alerts, empty/loading/error copy.
    func testStopResumeConfirmDialogAlertsAndEmptyErrorStates() throws {
        let running = FactoryProjectBoard(head: try head(state: .running, coordinatorPane: nil, alert: FactoryProjectAlert(kind: "agents_down", cause: "claude coordinator is signed out", fix: "sign in to claude at this Mac")), tasks: [])
        XCTAssertTrue(running.canStop)
        XCTAssertEqual(running.stopConfirm.title, "Stop this project?")
        XCTAssertEqual(running.stopConfirm.message, "Its running agents end now. Resume goes on with the same goal.")
        XCTAssertEqual(running.stopConfirm.keepLabel, "Keep it running")
        XCTAssertEqual(running.stopConfirm.confirmLabel, "Stop the project")
        XCTAssertTrue(running.isEmptyTasks)
        XCTAssertEqual(running.emptyTasksHeading, "No tasks yet")
        XCTAssertEqual(running.emptyTasksDetail, "The coordinator plans when you say start.")

        let planned = FactoryProjectBoard(head: try head(goal: "Dark mode", plan: "pln-1"), tasks: [])
        XCTAssertEqual(planned.emptyTasksDetail, "The coordinator plans from your plan. You do not need to say start.")

        var held = try head(coordinatorPane: nil)
        held.blocked = true
        XCTAssertEqual(FactoryProjectBoard(head: held, tasks: []).emptyTasksDetail, "Nothing can start until this is solved.")

        let stopped = FactoryProjectBoard(head: try head(state: .stopped, coordinatorPane: nil), tasks: [])
        XCTAssertTrue(!stopped.canStop)
        XCTAssertEqual(stopped.resumeAccessibilityLabel, "Resume this project")
        XCTAssertEqual(stopped.emptyTasksDetail, "The coordinator has not planned this project yet.")
        XCTAssertEqual(stopped.barNote, "Stopped. No agent is running. Resume goes on with the same goal.")

        let finLive = FactoryProjectBoard(head: try head(state: .finished, coordinatorPane: nil), tasks: [], live: true)
        XCTAssertTrue(finLive.canStop)
        XCTAssertEqual(finLive.barNote, "Finished. An agent is still running.")
        XCTAssertEqual(finLive.stopConfirm.message, "Its last running agent ends now. The project stays finished.")

        XCTAssertEqual(FactoryProjectBoard.stopErrorMessage(DaemonError.rejected(status: 403, message: "proof_required"), computerName: "Work Mac"), "Not stopped: Work Mac no longer knows this phone. Pair this phone again in Settings ▸ Work Mac, then press Stop again.")
        XCTAssertEqual(FactoryProjectBoard.loadingMessage(projectName: "notes", computerName: "Work Mac"), "Loading notes from Work Mac…")
        let fail = FactoryProjectBoard.loadFailure(projectName: "notes", computerName: "Work Mac", error: DaemonError.timedOut(endpoint: "127.0.0.1:7777"))
        XCTAssertEqual(fail.heading, "Can't load notes. Trying again.")
        XCTAssertTrue(fail.detail.contains("The rest of the app still works."), fail.detail)
        XCTAssertEqual(fail.retryLabel, "Try again")
    }

    /// Offline says so on the Board with its own Try again: a load that failed too must not take the page over.
    func testOfflineHidesTheLoadErrorAndItsTryAgain() {
        let failed: Result<[Int], Error> = .failure(DaemonError.rejected(status: 503, message: "herdr busy"))
        XCTAssertNotNil(FactoryProjectBoard.shownLoadError(failed, isOffline: false))
        XCTAssertNil(FactoryProjectBoard.shownLoadError(failed, isOffline: true))
        XCTAssertNil(FactoryProjectBoard.shownLoadError(.success([1]), isOffline: false))
        XCTAssertNil(FactoryProjectBoard.shownLoadError(nil as Result<[Int], Error>?, isOffline: false), "still loading")
    }

    /// A coordinator at its own prompt refuses words; the refusal says what does work.
    func testCoordinatorInputRefusals() {
        func message(_ status: Int, _ text: String) -> String {
            FactoryCoordinatorWindow.inputErrorMessage(DaemonError.rejected(status: status, message: text), projectName: "notes", computerName: "Work Mac")
        }
        XCTAssertEqual(message(409, "the notes factory is waiting at a prompt; answer it first (agent is blocked)"),
                       "Not sent: the notes coordinator is waiting at its own prompt. Answer it with the keys, or on its card in Agents.")
        XCTAssertFalse(message(500, "herdr did not answer").contains("waiting at its own prompt"))
    }

    /// `DaemonClient.stopFactory` wire shape and refusal.
    func testFactoryStopClientRoute() async throws {
        StubProtocol.seen = []
        defer { StubProtocol.seen = []; StubProtocol.handler = nil }

        StubProtocol.handler = { _ in (200, Data(#"{"ok":true}"#.utf8)) }
        try await DaemonClient.$idempotencyKey.withValue("stop-1") { try await StubProtocol.client().stopFactory(projectID: "proj-1") }
        let stopReq = try XCTUnwrap(StubProtocol.seen.last)
        XCTAssertEqual(stopReq.httpMethod, "POST")
        XCTAssertEqual(stopReq.url?.path, "/api/factory/projects/stop")
        XCTAssertEqual(stopReq.value(forHTTPHeaderField: "Idempotency-Key"), "stop-1")
        XCTAssertEqual(try JSONDecoder().decode([String: String].self, from: try XCTUnwrap(stopReq.httpBody)), ["project": "proj-1"])

        StubProtocol.handler = { _ in (409, Data(#"{"code":"already_closed","error":"notes is finished. Give it a new goal."}"#.utf8)) }
        do { try await StubProtocol.client().stopFactory(projectID: "proj-1"); XCTFail("expected 409") }
        catch { XCTAssertEqual(error as? DaemonError, .rejected(status: 409, message: "notes is finished. Give it a new goal.")) }
    }

    /// Both kinds of owner stage are one group, and amber is only that group.
    func testBothOwnerStagesAreOneGroup() throws {
        let tasks = try decodeTasks(#"""
        [
          {"ref":"T2","title":"feat: answer","stage":"owner_answer","why_waiting":"Delete table?","after":[],"dependents":[],"layer":1,"rounds":0,"steps":[{"name":"implementing","state":"now"}]},
          {"ref":"T1","title":"feat: gate","stage":"owner_gate","why_waiting":"Approve deploy?","after":[],"dependents":[],"layer":0,"rounds":0,"steps":[{"name":"CI","state":"now"}]},
          {"ref":"T3","title":"feat: broken","stage":"blocked_or_failed","why_waiting":"CI red","after":[],"dependents":[],"layer":2,"rounds":0,"steps":[{"name":"CI","state":"now"}]}
        ]
        """#)
        let board = FactoryProjectBoard(head: try head(), tasks: tasks, now: now)
        XCTAssertEqual(board.activeGroups.map(\.title), ["Needs you", "Blocked"])
        XCTAssertEqual(board.activeGroups.map(\.status.tone), [.needsYou, .quiet], "amber means you; a blocked task waits on the coordinator or a worker")
        XCTAssertEqual(board.activeGroups.flatMap(\.tasks).map(\.ref), ["T1", "T2", "T3"])
    }

    func testGoalUndeliveredNoteAndPrefillAppearOnlyWhileRunningAndClearOnceSettled() throws {
        let undelivered = FactoryProjectBoard(head: try head(goal: "Add keyboard shortcuts", state: .running, goalUndelivered: true), tasks: [], now: now)
        XCTAssertEqual(undelivered.goalUndeliveredNote, "The coordinator did not get the new goal. Give it the goal again.")
        XCTAssertEqual(undelivered.initialGoalDraft, "Add keyboard shortcuts")

        let settled = FactoryProjectBoard(head: try head(goal: "Add keyboard shortcuts", state: .running, goalUndelivered: false), tasks: [], now: now)
        XCTAssertNil(settled.goalUndeliveredNote)
        XCTAssertEqual(settled.initialGoalDraft, "")

        let stopped = FactoryProjectBoard(head: try head(goal: "Add keyboard shortcuts", state: .stopped, goalUndelivered: true), tasks: [], now: now)
        XCTAssertNil(stopped.goalUndeliveredNote)
        XCTAssertEqual(stopped.initialGoalDraft, "")

        let finished = FactoryProjectBoard(head: try head(goal: "Add keyboard shortcuts", state: .finished, goalUndelivered: true), tasks: [], now: now)
        XCTAssertNil(finished.goalUndeliveredNote)
        XCTAssertEqual(finished.initialGoalDraft, "")
    }
}

#if os(iOS)
import SwiftUI
import UIKit
@testable import Sheepdog

/// PR 9b fix-round 2 (R3): when `/term` closes before `/api/state` refreshes,
/// coordinator mode must request a `/api/state` refresh on the originating computer without waiting for
/// `/events`, and must move `FactoryProjectView` to its
/// Board once that refresh completes.
@MainActor
final class FactoryCoordinatorWindowEndedTests: XCTestCase {
    private var suiteName: String!
    private var defaults: UserDefaults!
    private var cacheDir: URL!
    private var transports: [CoordinatorTermTransport] = []

    private static let runningStateJSON = #"""
    {
      "agents": [],
      "questions": [],
      "factory": [{
        "id": "proj-1",
        "name": "notes",
        "goal": "A notes page with search",
        "state": "running",
        "counts": {"working": 1},
        "folder": "~/code/notes",
        "coordinator_pane": "coord-notes-1"
      }],
      "voice": {"mode": "off", "status": "closed", "muted": false, "stalled": false, "client_connected": false}
    }
    """#

    private static let notRunningStateJSON = #"""
    {
      "agents": [],
      "questions": [],
      "factory": [{
        "id": "proj-1",
        "name": "notes",
        "goal": "A notes page with search",
        "state": "running",
        "counts": {"working": 1},
        "folder": "~/code/notes",
        "alert": {
          "kind": "agents_down",
          "cause": "claude coordinator is signed out",
          "fix": "sign in to claude at this Mac"
        }
      }],
      "voice": {"mode": "off", "status": "closed", "muted": false, "stalled": false, "client_connected": false}
    }
    """#

    override func setUp() async throws {
        try await super.setUp()
        suiteName = "sheepdog.tests.pr9b-r3-\(UUID().uuidString)"
        defaults = UserDefaults(suiteName: suiteName)!
        defaults.removePersistentDomain(forName: suiteName)
        cacheDir = FileManager.default.temporaryDirectory.appendingPathComponent("sheepdog-pr9b-r3-\(UUID().uuidString)", isDirectory: true)
        CoordinatorRefreshStub.reset()
    }

    override func tearDown() async throws {
        CoordinatorRefreshStub.reset()
        defaults.removePersistentDomain(forName: suiteName)
        try? FileManager.default.removeItem(at: cacheDir)
        try await super.tearDown()
    }

    func testCoordinatorWindowTermCloseRequestsRefreshAndMovesToNotRunning() async throws {
        try await verifyEndedTransition(closeReason: "gone", drawFrameFirst: true)
        CoordinatorRefreshStub.reset()
        try await verifyEndedTransition(closeReason: "refused:not_tracked", drawFrameFirst: false)
    }

    /// A window under a pushed page has let go of its pane. Going to the background and back must not
    /// take the pane again, or the computer keeps the phone's layout.
    func testAWindowUnderAnotherPageStaysClosedThroughTheBackground() throws {
        let (session, workMac, hub, _) = makeSession(try DaemonClient.decoder.decode(DaemonState.self, from: Data(Self.runningStateJSON.utf8)))
        defer { hub.disconnect(); workMac.stop(); session.fleet.set([]) }
        let window = AgentWindowController(paneID: "coord-notes-1", computer: "work-mac")
        window.attach(model: session)
        window.surface.onSizeChange?(58, 30)
        XCTAssertEqual(hub.openChannels.count, 1)

        window.detach()
        window.enteredBackground()
        window.becameActive()
        XCTAssertEqual(hub.openChannels, [])

        window.attach(model: session)
        XCTAssertEqual(hub.openChannels.count, 1)
    }

    /// Paste is offered only where input goes somewhere: not before the window is live, nor after it closed.
    func testPasteIsOfferedOnlyWhileTheWindowIsLive() async throws {
        let (session, workMac, hub, _) = makeSession(try DaemonClient.decoder.decode(DaemonState.self, from: Data(Self.runningStateJSON.utf8)))
        defer { hub.disconnect(); workMac.stop(); session.fleet.set([]) }
        let window = AgentWindowController(paneID: "coord-notes-1", computer: "work-mac")
        defer { window.detach() }
        let terminal = try XCTUnwrap(window.surface.view.subviews.first)
        // UIKit leaves an action with no target out of the menu.
        func offers(_ action: Selector) -> Bool { terminal.target(forAction: action, withSender: nil) != nil }
        let paste = #selector(UIResponderStandardEditActions.paste(_:))

        window.attach(model: session)
        window.surface.onSizeChange?(58, 30)
        XCTAssertFalse(offers(paste), "connecting")
        XCTAssertTrue(offers(#selector(UIResponderStandardEditActions.selectAll(_:))), "the rest of the menu is always there")

        let transport = try XCTUnwrap(transports.last)
        transport.text(#"{"type":"term-ready","protocol":1,"limits":{"channels":4},"shell":false}"#)
        let ch = try XCTUnwrap(transport.messages().first { $0.type == .open }?.ch)
        transport.text(#"{"type":"term-opened","ch":\#(ch),"pane_id":"coord-notes-1","mode":"control","cols":58,"rows":30,"kind":"agent"}"#)
        transport.binary(TermFrame(ch: ch, seq: 1, cols: 58, rows: 30, full: true, bytes: Array("ready".utf8)).encode())
        await pump("the live window") { window.state.takesRawInput }
        XCTAssertTrue(offers(paste), "live")

        transport.text(#"{"type":"term-closed","ch":\#(ch),"reason":"gone"}"#)
        await pump("the closed window") { !window.state.takesRawInput }
        XCTAssertFalse(offers(paste), "closed")
    }

    /// Each session talks to its own port, so a request that a stopped session
    /// still sends cannot count for the next one.
    private static var nextPort = 7800

    private func makeSession(_ state: DaemonState) -> (SessionViewModel, ComputerModel, TermHub, Int) {
        Self.nextPort += 1
        let port = Self.nextPort
        let store = ComputerStore(defaults: defaults, secrets: InMemorySecretStore())
        let settings = SettingsStore(defaults: defaults, computers: store)
        settings.address = "127.0.0.1:7799"
        settings.hasBeenConfigured = true
        let session = SessionViewModel(settings: settings, cache: ConversationCache(directory: cacheDir))

        let endpoint = DaemonEndpoint(host: "127.0.0.1", port: port)
        let connection = ComputerConnection(computerID: "work-mac", address: endpoint.display) { _ in
            let config = URLSessionConfiguration.ephemeral
            config.protocolClasses = [CoordinatorRefreshStub.self]
            return DaemonClient(endpoint: endpoint, session: URLSession(configuration: config))
        }
        let workMac = ComputerModel(
            id: "work-mac",
            name: "Work Mac",
            addresses: [endpoint.display],
            certExpires: nil,
            connection: connection,
            scheduler: ManualLinkClock(),
            demand: LinkDemand(isCurrent: false)
        )
        workMac.accept(state)
        workMac.features = ["term"]
        session.fleet.set([workMac])

        transports = []
        let hub = TermHub(endpoint: endpoint) { [unowned self] request in
            let t = CoordinatorTermTransport(request: request)
            transports.append(t)
            return t
        }
        session.remoteHubs["work-mac"] = hub
        return (session, workMac, hub, port)
    }

    private func verifyEndedTransition(closeReason: String, drawFrameFirst: Bool) async throws {
        let initialState = try DaemonClient.decoder.decode(DaemonState.self, from: Data(Self.runningStateJSON.utf8))
        let runningHead = try XCTUnwrap(initialState.factory?.first)
        CoordinatorRefreshStub.stateJSON = Self.notRunningStateJSON
        CoordinatorRefreshStub.hangState = true

        let (session, workMac, hub, port) = makeSession(initialState)
        defer { hub.disconnect(); workMac.stop(); session.fleet.set([]) }

        let root = NavigationStack {
            FactoryProjectView(initialHead: runningHead, computerID: "work-mac")
        }
        .environmentObject(session)

        let host = UIHostingController(rootView: root)
        let window = UIWindow(frame: CGRect(x: 0, y: 0, width: 390, height: 844))
        window.rootViewController = host
        window.makeKeyAndVisible()
        host.view.layoutIfNeeded()
        defer {
            window.isHidden = true
            window.rootViewController = nil
        }

        await pump("the coordinator terminal's hello") { (try? transports.last?.messages().contains { $0.type == .hello }) == true }
        let transport = try XCTUnwrap(transports.last)
        transport.text(#"{"type":"term-ready","protocol":1,"limits":{"channels":4},"shell":false}"#)
        await pump("the coordinator terminal's open") { (try? transport.messages().contains { $0.type == .open }) == true }

        let openMsg = try XCTUnwrap(try transport.messages().first { $0.type == .open })
        let ch = try XCTUnwrap(openMsg.ch)
        let cols = openMsg.cols ?? 58
        let rows = openMsg.rows ?? 30
        XCTAssertEqual(openMsg.target, .pane("coord-notes-1"))
        XCTAssertNotNil(findView(accessibilityID: "agentScreen.terminal", in: host.view))
        XCTAssertEqual(CoordinatorRefreshStub.stateRequests(port: port), 0, "state requests by port: \(CoordinatorRefreshStub.statePorts), this run's port \(port)")

        if drawFrameFirst {
            transport.text(#"{"type":"term-opened","ch":\#(ch),"pane_id":"coord-notes-1","mode":"control","cols":\#(cols),"rows":\#(rows),"kind":"agent"}"#)
            transport.binary(TermFrame(ch: ch, seq: 1, cols: cols, rows: rows, full: true, bytes: Array("● coordinator ready\r\n".utf8)).encode())
            await pump("the coordinator's first frame on screen") {
                (self.findView(accessibilityID: "agentScreen.terminal", in: host.view)?.accessibilityValue ?? "").contains("coordinator ready")
            }
        }

        // `/term` closes before any `/events` push or poll refreshes `/api/state`.
        transport.text(#"{"type":"term-closed","ch":\#(ch),"reason":"\#(closeReason)"}"#)

        await pump("closing the coordinator /term channel (\(closeReason)) must immediately request a /api/state refresh on the originating computer") {
            CoordinatorRefreshStub.stateRequests(port: port) >= 1
        }

        // Complete the triggered `/api/state` refresh (still without any `/events` push).
        CoordinatorRefreshStub.releaseState()
        await pump("refresh triggered by /term close (\(closeReason)) must update the project head on the originating computer") {
            workMac.factoryHeads.first?.coordinatorPane == nil
        }

        await pump("the Board must replace the terminal once /api/state refreshes (\(closeReason))") {
            host.view.setNeedsLayout()
            host.view.layoutIfNeeded()
            return self.findView(accessibilityID: "agentScreen.terminal", in: host.view) == nil
        }
    }

    private func findView(accessibilityID: String, in view: UIView) -> UIView? {
        if view.accessibilityIdentifier == accessibilityID { return view }
        for subview in view.subviews {
            if let found = findView(accessibilityID: accessibilityID, in: subview) { return found }
        }
        return nil
    }
}

@MainActor
private final class CoordinatorTermTransport: TermTransport {
    var onEvent: ((TermTransportEvent) -> Void)?
    let request: URLRequest
    var texts: [String] = []
    var binary: [Data] = []
    var isClosed = false

    init(request: URLRequest) { self.request = request }

    func messages() throws -> [TermMessage] {
        try texts.map { try TermMessage.decode(Data($0.utf8)) }
    }

    func start() {}
    func send(text: String) { texts.append(text) }
    func send(data: Data) { binary.append(data) }
    func ping(_ completion: @escaping (Bool) -> Void) { completion(true) }
    func close() { isClosed = true }

    func text(_ s: String) { onEvent?(.text(s)) }
    func binary(_ d: Data) { onEvent?(.data(d)) }
}

private final class CoordinatorRefreshStub: URLProtocol {
    private static let lock = NSLock()
    nonisolated(unsafe) private static var state = (
        stateJSON: "{}",
        hangState: false,
        statePorts: [Int](),
        waiting: [UUID: () -> Void]()
    )

    private var pendingID: UUID?

    static var stateJSON: String {
        get { lock.withLock { state.stateJSON } }
        set { lock.withLock { state.stateJSON = newValue } }
    }

    static var hangState: Bool {
        get { lock.withLock { state.hangState } }
        set { lock.withLock { state.hangState = newValue } }
    }

    /// `/api/state` requests to one computer's port: a computer from an earlier
    /// run, still finishing, asks on its own port and is not counted.
    static func stateRequests(port: Int) -> Int {
        lock.withLock { state.statePorts.filter { $0 == port }.count }
    }

    static var statePorts: [Int] {
        lock.withLock { state.statePorts }
    }

    static func reset() {
        lock.withLock {
            state = (stateJSON: "{}", hangState: false, statePorts: [], waiting: [:])
        }
    }

    static func releaseState() {
        let callbacks = lock.withLock { () -> [() -> Void] in
            state.hangState = false
            let all = Array(state.waiting.values)
            state.waiting.removeAll()
            return all
        }
        for cb in callbacks { cb() }
    }

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        let url = request.url ?? URL(string: "http://127.0.0.1:7777")!
        if url.path == "/api/state" {
            let shouldHang = Self.lock.withLock { () -> Bool in
                Self.state.statePorts.append(url.port ?? 0)
                return Self.state.hangState
            }
            if shouldHang {
                let id = UUID()
                pendingID = id
                Self.lock.withLock {
                    Self.state.waiting[id] = { [weak self] in self?.finishState(url: url) }
                }
                return
            }
            finishState(url: url)
            return
        }
        finish(url: url, status: 404, body: Data(#"{"error":"not found"}"#.utf8))
    }

    override func stopLoading() {
        if let id = pendingID {
            _ = Self.lock.withLock { Self.state.waiting.removeValue(forKey: id) }
            pendingID = nil
        }
    }

    private func finishState(url: URL) {
        let json = Self.lock.withLock { Self.state.stateJSON }
        finish(url: url, status: 200, body: Data(json.utf8))
    }

    private func finish(url: URL, status: Int, body: Data) {
        guard let response = HTTPURLResponse(url: url, statusCode: status, httpVersion: "HTTP/1.1", headerFields: ["Content-Type": "application/json"]) else { return }
        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: body)
        client?.urlProtocolDidFinishLoading(self)
    }
}
#endif
