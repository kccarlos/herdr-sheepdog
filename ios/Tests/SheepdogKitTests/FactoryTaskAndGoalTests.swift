import Foundation
import XCTest
@testable import SheepdogKit

/// Failing unit tests for app-factory PR 10 (`dev/design/0015-app-factory.md`
/// §4, §5.3, §8, D8, D10–D11, §10 row 10; `FactoryTask`, `FactoryProject`,
/// `FactoryProjectActions`; `slice14-wording.md`; `internal/web/factory.go`).
final class FactoryTaskAndGoalTests: XCTestCase {
    private let now = RFC3339Date.date(from: "2026-11-25T11:32:00Z")!

    private func head(
        id: String = "proj-1", name: String = "notes", goal: String = "A notes page with search",
        state: FactoryProjectState = .running, counts: [String: Int] = [:], folder: String? = "~/code/notes"
    ) throws -> FactoryProjectHead {
        var o: [String: Any] = ["id": id, "name": name, "goal": goal, "state": state.rawValue, "counts": counts]
        folder.map { o["folder"] = $0 }
        return try DaemonClient.decoder.decode(FactoryProjectHead.self, from: JSONSerialization.data(withJSONObject: o))
    }

    private func decodeTask(_ json: String) throws -> FactoryTask {
        try DaemonClient.decoder.decode(FactoryTask.self, from: Data(json.utf8))
    }

    /// The task's page: its steps with their icons and VoiceOver, who has it now, the last decision and the brief.
    func testTaskPageShowsStepsRunLastDecisionAndBrief() throws {
        let task = try decodeTask(#"{"ref":"T8","title":"feat: tags","brief":"Tags on a note, and a tag filter on the notes page.","stage":"working","why_waiting":"Worker is working","after":["T6"],"dependents":["T11"],"layer":1,"rounds":2,"model":"gpt-6.2-sol","terminal":"w-8","run_role":"worker","run_cli":"codex","run_started_at":"2026-11-25T11:01:00Z","last_actor_decision":{"at":"2026-11-25T11:05:00Z","by":"coordinator","decision":"sent back","why":"the tag index must be case-insensitive"},"steps":[{"name":"planned","state":"done"},{"name":"implementing","state":"now","text":"sent back from review round 1; 1 round done"},{"name":"review","state":"todo","text":"needs 2 passing, at most 5"},{"name":"CI","state":"skipped","text":"skipped by your override"},{"name":"merged","state":"todo"}]}"#)
        let detail = FactoryTaskDetail(task: task, in: try head(), now: now)
        XCTAssertEqual(detail.word, "working")
        XCTAssertEqual(detail.tone, .working)
        XCTAssertEqual(detail.afterLine, "After T6")
        XCTAssertEqual(detail.runLine, "worker · codex · gpt-6.2-sol · 31 min")
        XCTAssertEqual(detail.runAccessibilityLabel, "Running now: worker, codex, gpt-6.2-sol, started 31 minutes ago")
        XCTAssertEqual(detail.roundsLine, "2 review rounds")
        XCTAssertEqual(detail.brief, "Tags on a note, and a tag filter on the notes page.")

        XCTAssertEqual(detail.steps.map(\.mark), [.done, .now(.working), .toCome, .skipped, .toCome])
        XCTAssertEqual(detail.steps.map(\.accessibilityLabel), [
            "planned, done", "implementing, now: sent back from review round 1; 1 round done", "review, to come: needs 2 passing, at most 5",
            "CI, skipped: skipped by your override", "merged, to come",
        ])
        XCTAssertEqual(detail.lastDecision, .init(actorLabel: "coordinator", decision: "sent back", why: "the tag index must be case-insensitive",
                                                  at: RFC3339Date.date(from: "2026-11-25T11:05:00Z")))

        // Nothing is under way in a project that stands still: no run, and a quiet step.
        var cannotStart = try head()
        cannotStart.blocked = true
        for paused in [try head(state: .stopped), cannotStart] {
            let detail = FactoryTaskDetail(task: task, in: paused, now: now)
            XCTAssertNil(detail.runLine)
            XCTAssertEqual(detail.word, "paused")
            XCTAssertEqual(detail.steps[1].mark, .now(.quiet))
            XCTAssertEqual(detail.steps[1].text, "paused")
        }
    }

    /// What the current step says when the task waits, and for whom.
    func testTheCurrentStepSaysWhatTheTaskWaitsFor() throws {
        func now(_ stage: String, why: String) throws -> FactoryTaskDetail.Step {
            let task = try decodeTask(#"{"ref":"T1","title":"t","stage":"\#(stage)","why_waiting":"\#(why)","after":[],"dependents":[],"layer":0,"rounds":1,"steps":[{"name":"review","state":"now","text":"round 2"}]}"#)
            return try XCTUnwrap(FactoryTaskDetail(task: task, in: try head(), now: self.now).steps.first)
        }
        let asked = try now("owner_answer", why: "Delete the old table?")
        XCTAssertEqual(asked.text, "waiting on you", "the question is on the page, over the steps")
        XCTAssertEqual(asked.mark, .now(.needsYou))
        let blocked = try now("blocked_or_failed", why: "At size recap, waiting on the coordinator")
        XCTAssertEqual(blocked.text, "At size recap, waiting on the coordinator")
        XCTAssertEqual(blocked.mark, .now(.quiet))
        XCTAssertEqual(try now("ci", why: "CI is running").text, "round 2")
    }

    /// A task that ended without a merge says how, in gray, and one with nothing to tell has no empty parts.
    func testDroppedAndEmptyTasks() throws {
        let dropped = FactoryTaskDetail(task: try decodeTask(#"{"ref":"T9","title":"feat: export to PDF","stage":"done","after":[],"dependents":[],"layer":0,"rounds":1,"last_actor_decision":{"at":"2026-11-25T11:04:00Z","by":"owner","decision":"answered ask-1"},"steps":[{"name":"planned","state":"done"},{"name":"dropped","state":"ended","text":"ended without merging"}]}"#), in: try head(state: .finished), now: now)
        XCTAssertEqual(dropped.word, "dropped")
        XCTAssertEqual(dropped.roundsLine, "1 review round")
        XCTAssertEqual(dropped.tone, .quiet)
        XCTAssertNil(dropped.afterLine)
        XCTAssertNil(dropped.runLine)
        XCTAssertNil(dropped.brief)
        XCTAssertEqual(dropped.steps.map(\.mark), [.done, .ended])
        XCTAssertEqual(dropped.steps.last?.accessibilityLabel, "dropped, ended: ended without merging")
        XCTAssertEqual(dropped.lastDecision?.actorLabel, "you")
        XCTAssertNil(dropped.lastDecision?.why)

        let empty = FactoryTaskDetail(task: try decodeTask(#"{"ref":"T11","title":"feat: sync","brief":"  \n ","stage":"waiting_on_dep","after":["T7","T8"],"dependents":[],"layer":2,"rounds":0,"steps":[]}"#), in: try head(), now: now)
        XCTAssertEqual(empty.word, "not started")
        XCTAssertNil(empty.roundsLine)
        XCTAssertEqual(empty.afterLine, "After T7 and T8")
        XCTAssertNil(empty.brief)
        XCTAssertNil(empty.lastDecision)
        XCTAssertTrue(empty.steps.isEmpty)
    }

    /// Board & goal form wording for running/stopped New goal and finished Reopen
    /// (slice14-wording.md, FactoryProject.dc.html, D11).
    func testGoalFormWordingValidationAndErrorMappingAcrossProjectStates() throws {
        let running = FactoryProjectBoard(head: try head(state: .running), tasks: [])
        XCTAssertTrue(running.canChangeGoal)
        XCTAssertEqual(running.goalActionLabel, "New goal")
        let runForm = running.goalForm(draft: "  ")
        XCTAssertFalse(runForm.isReopen || runForm.canSubmit)
        XCTAssertEqual(runForm.title, "New goal")
        XCTAssertEqual(runForm.fieldLabel, "New goal")
        XCTAssertEqual(runForm.hint, "The folder and the settings stay as they are. The coordinator plans the new goal.")
        XCTAssertEqual(runForm.quotaHint, "Starting runs agents on your model accounts. They use your quota.")
        XCTAssertEqual(runForm.submitLabel, "Give it this goal")
        XCTAssertEqual(runForm.cancelLabel, "Cancel")
        XCTAssertEqual(runForm.emptyValidationMessage, "Write a goal first.")

        let stopForm = FactoryProjectBoard(head: try head(state: .stopped), tasks: []).goalForm(draft: "Add tags")
        XCTAssertEqual(stopForm.submitLabel, "Start with this goal")
        XCTAssertTrue(stopForm.canSubmit)

        let finished = FactoryProjectBoard(head: try head(state: .finished), tasks: [])
        XCTAssertTrue(finished.canChangeGoal)
        XCTAssertEqual(finished.goalActionLabel, "Reopen with a new goal")
        XCTAssertEqual(finished.barNote, "Finished. To go on, reopen it with a new goal.")
        let reopenForm = finished.goalForm(draft: "Add dark mode")
        XCTAssertTrue(reopenForm.isReopen && reopenForm.canSubmit)
        XCTAssertEqual(reopenForm.title, "Reopen with a new goal")
        XCTAssertEqual(reopenForm.hint, "The folder and the settings stay as they are. To change a model first, use settings.")
        XCTAssertEqual(reopenForm.submitLabel, "Reopen with this goal")

        let noFolder = FactoryProjectBoard(head: try head(state: .finished, folder: nil), tasks: [])
        XCTAssertFalse(noFolder.canChangeGoal || noFolder.goalForm(draft: "Add dark mode").canSubmit)

        let checkErr = FactoryStartChecksError(message: "start checks failed", results: [
            FactoryStartCheck(name: "git version", status: "ok", detail: "git 2.47", fix: nil),
            FactoryStartCheck(name: "start claude", status: "fail", detail: "claude is not signed in", fix: "run: claude auth login"),
        ])
        XCTAssertEqual(checkErr.results.map(\.statusWord), ["pass", "fail"])
        XCTAssertEqual(FactoryGoalForm.errorMessage(checkErr, state: .stopped, computerName: "Work Mac"), "Not started: a start check failed. Fix it, then press New goal again.")
        XCTAssertEqual(FactoryGoalForm.errorMessage(checkErr, state: .finished, computerName: "Work Mac"), "Not started: a start check failed. Fix it, then press Reopen again.")
        XCTAssertEqual(FactoryGoalForm.errorMessage(DaemonError.rejected(status: 409, message: "This project is finished. Give it a new goal."), state: .finished, computerName: "Work Mac"), "This project is finished. Give it a new goal.")
        XCTAssertEqual(FactoryGoalForm.errorMessage(DaemonError.rejected(status: 400, message: "Not started: a setting is not allowed. Change it in settings below."), state: .stopped, computerName: "Work Mac"), "Not started: a setting is not allowed. Change it in settings below.")
        XCTAssertEqual(FactoryGoalForm.errorMessage(DaemonError.rejected(status: 403, message: "proof_required"), state: .finished, computerName: "Work Mac"), "Not started: Work Mac no longer knows this phone. Pair this phone again in Settings ▸ Work Mac, then press Reopen again.")
        XCTAssertEqual(FactoryGoalForm.errorMessage(DaemonError.rejected(status: 404, message: "factory project not found"), state: .running, computerName: "Work Mac"), "This project is gone.")
    }

    /// Real `POST /api/factory/projects/start` wire shapes (`internal/web/factory.go`):
    /// success, 409 `already_closed`, 400 `results` start checks, and 403 `proof_required`.
    func testStartFactoryRoutePostsGoalAndDecodesRealDaemonRefusals() async throws {
        StubProtocol.seen = []
        defer { StubProtocol.seen = []; StubProtocol.handler = nil }

        StubProtocol.handler = { _ in (200, Data(#"{"ok":true,"device_id":"dev-1"}"#.utf8)) }
        try await DaemonClient.$idempotencyKey.withValue("goal-1") { try await StubProtocol.client().startFactory(folder: "/work/notes", goal: "Add dark mode") }
        let req = try XCTUnwrap(StubProtocol.seen.last)
        XCTAssertEqual(req.httpMethod, "POST")
        XCTAssertEqual(req.url?.path, "/api/factory/projects/start")
        XCTAssertEqual(req.value(forHTTPHeaderField: "Idempotency-Key"), "goal-1")
        XCTAssertEqual(try JSONDecoder().decode([String: String].self, from: try XCTUnwrap(req.httpBody)), ["folder": "/work/notes", "goal": "Add dark mode"])

        StubProtocol.handler = { _ in (409, Data(#"{"code":"already_closed","error":"This project is finished. Give it a new goal."}"#.utf8)) }
        do { try await StubProtocol.client().startFactory(folder: "/work/notes", goal: "A notes page with search"); XCTFail("expected 409") }
        catch { XCTAssertEqual(error as? DaemonError, .rejected(status: 409, message: "This project is finished. Give it a new goal.")) }

        let checksJSON = #"{"error":"start checks failed","results":[{"name":"git version","status":"ok","detail":"git 2.47"},{"name":"start claude","status":"fail","detail":"claude is not signed in","fix":"run: claude auth login"}]}"#
        StubProtocol.handler = { _ in (400, Data(checksJSON.utf8)) }
        do { try await StubProtocol.client().startFactory(folder: "/work/notes", goal: "Add dark mode"); XCTFail("expected start checks error") }
        catch let err as FactoryStartChecksError {
            XCTAssertEqual(err.results.count, 2)
            XCTAssertEqual(err.results[1], FactoryStartCheck(name: "start claude", status: "fail", detail: "claude is not signed in", fix: "run: claude auth login"))
        }

        StubProtocol.handler = { _ in (403, Data(#"{"code":"proof_required","error":"proof_required"}"#.utf8)) }
        do { try await StubProtocol.client().startFactory(folder: "/work/notes", goal: "Add dark mode"); XCTFail("expected 403") }
        catch { XCTAssertEqual(error as? DaemonError, .rejected(status: 403, message: "proof_required")) }
    }

    /// Fix-round (Opus B1 & Carbon 1/2): `resumeFactory` + `FactoryAgentsList.resumeErrorMessage`
    /// on a real HTTP 400 start-check reply must return `ac.refused` ("…press Resume again."),
    /// never Foundation's `localizedDescription` fallback; `FactoryStartChecksError.localizedDescription`
    /// must not leak NSError domain/code; and `statusWord` covers `ok`/`warn`/`fail`/`skip`.
    func testResumeStartCheckFailureUsesPlainRefusalInsteadOfLocalizedDescription() async throws {
        StubProtocol.seen = []
        defer { StubProtocol.seen = []; StubProtocol.handler = nil }

        let daemonChecksJSON = #"""
        {"error":"not starting; fix these first (sheepdog factory doctor /work/notes shows every check):\n✗ start claude: claude is not signed in — fix: run: claude auth login",
         "results":[
           {"name":"git version","status":"ok","detail":"git 2.47"},
           {"name":"start claude","status":"fail","detail":"claude is not signed in","fix":"run: claude auth login"},
           {"name":"review rule","status":"warn","detail":"branch protection optional"},
           {"name":"retro cli","status":"skip","detail":"not configured"}
         ]}
        """#
        StubProtocol.handler = { _ in (400, Data(daemonChecksJSON.utf8)) }

        do {
            try await StubProtocol.client().resumeFactory(folder: "/work/notes", goal: "A notes page with search")
            XCTFail("expected FactoryStartChecksError on 400 results")
        } catch {
            let checksErr = try XCTUnwrap(error as? FactoryStartChecksError)
            XCTAssertEqual(checksErr.results.map(\.statusWord), ["pass", "fail", "warning", "skipped"])

            let msg = FactoryAgentsList.resumeErrorMessage(error, computerName: "Work Mac")
            XCTAssertEqual(msg, "Not started: a start check failed. Fix it, then press Resume again.")
            XCTAssertFalse(msg.contains("operation couldn"), "must not leak Foundation NSError text: \(msg)")
            XCTAssertFalse(msg.contains("FactoryStartChecksError"), "must not leak Swift type name: \(msg)")
            XCTAssertFalse(error.localizedDescription.contains("FactoryStartChecksError"), error.localizedDescription)
            XCTAssertFalse(error.localizedDescription.contains("operation couldn"), error.localizedDescription)
        }

        XCTAssertEqual(
            FactoryAgentsList.resumeErrorMessage(
                DaemonError.rejected(status: 400, message: "Not started: a setting is not allowed. Change it in settings below."),
                computerName: "Work Mac"
            ),
            "Not started: a setting is not allowed. Change it in settings below."
        )
        XCTAssertEqual(
            FactoryAgentsList.resumeErrorMessage(
                DaemonError.rejected(status: 404, message: "factory project not found"),
                computerName: "Work Mac"
            ),
            "This project is gone."
        )
    }
}

#if os(iOS)
import SwiftUI
import UIKit
@testable import Sheepdog

/// Fix-round view unit tests for PR 10: running-project `New goal` reloads `factoryGraph`
/// even without SSE `factory.changed`, and `FactoryGoalSheet` keeps submit/Cancel inside its
/// `ScrollView` at Accessibility Dynamic Type.
@MainActor
final class FactoryPR10ViewFixTests: XCTestCase {
    private var suiteName: String!
    private var defaults: UserDefaults!
    private var cacheDir: URL!
    private var shownWindow: UIWindow?

    override func setUp() async throws {
        try await super.setUp()
        suiteName = "sheepdog.tests.pr10-fix-\(UUID().uuidString)"
        defaults = UserDefaults(suiteName: suiteName)!
        defaults.removePersistentDomain(forName: suiteName)
        cacheDir = FileManager.default.temporaryDirectory.appendingPathComponent(suiteName, isDirectory: true)
        PR10FixStub.reset()
    }

    override func tearDown() async throws {
        PR10FixStub.reset()
        defaults.removePersistentDomain(forName: suiteName)
        try? FileManager.default.removeItem(at: cacheDir)
        try await super.tearDown()
    }

    /// Each test's computer talks to its own port, so a request that an earlier
    /// test's computer still sends cannot count for this one.
    private static var nextPort = 7900
    private var port = 0

    private func makeSessionAndComputer(initialStateJSON: String) throws -> (SessionViewModel, ComputerModel) {
        Self.nextPort += 1
        port = Self.nextPort
        let initialState = try DaemonClient.decoder.decode(DaemonState.self, from: Data(initialStateJSON.utf8))
        let store = ComputerStore(defaults: defaults, secrets: InMemorySecretStore())
        let settings = SettingsStore(defaults: defaults, computers: store)
        settings.address = "127.0.0.1:7799"
        settings.hasBeenConfigured = true
        let session = SessionViewModel(settings: settings, cache: ConversationCache(directory: cacheDir))

        let endpoint = DaemonEndpoint(host: "127.0.0.1", port: port)
        let connection = ComputerConnection(computerID: "work-mac", address: endpoint.display) { _ in
            let config = URLSessionConfiguration.ephemeral
            config.protocolClasses = [PR10FixStub.self]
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
        workMac.accept(initialState)
        session.fleet.set([workMac])
        return (session, workMac)
    }

    /// A resize between the iPad and iPhone layouts rebuilds the stack from its path, over a board that has loaded nothing.
    func testTaskPageRestoredFromThePathIsNotBlank() async throws {
        let state = #"""
        {"agents":[],"questions":[],"factory":[{"id":"proj-1","name":"notes","goal":"Search","state":"running","counts":{},"folder":"~/code/notes"}],
         "voice":{"mode":"off","status":"closed","muted":false,"stalled":false,"client_connected":false}}
        """#
        PR10FixStub.graphJSON = #"{"protocol":1,"project":"proj-1","folder":"~/code/notes","tasks":[]}"#
        let task = try DaemonClient.decoder.decode(FactoryTask.self, from: Data(#"{"ref":"T1","title":"feat: search","stage":"working","layer":0,"rounds":0}"#.utf8))
        let (session, workMac) = try makeSessionAndComputer(initialStateJSON: state)
        let head = try XCTUnwrap(workMac.factoryHeads.first)
        session.navigation.path.append(FactoryProjectRoute(head: head, computerID: "work-mac"))
        session.navigation.path.append(FactoryProjectPage.task(task))
        let host = try show(session)
        defer { close(session, workMac) }
        func bar(_ controller: UIViewController) -> UINavigationController? {
            controller as? UINavigationController ?? controller.children.lazy.compactMap(bar).first
        }
        await pump("the task page shows its task, not an empty page: \(bar(host)?.topViewController?.navigationItem.title ?? "nil")", timeout: 10) {
            bar(host)?.topViewController?.navigationItem.title == "T1"
        }
    }

    /// The computer's list can drop a project before any request about it is refused.
    func testProjectPageClosesWithNoticeWhenProjectLeavesTheList() async throws {
        let state = #"""
        {"agents":[],"questions":[],"factory":[{"id":"proj-1","name":"notes","goal":"Search","state":"running","counts":{},"folder":"~/code/notes"}],
         "voice":{"mode":"off","status":"closed","muted":false,"stalled":false,"client_connected":false}}
        """#
        PR10FixStub.graphJSON = #"{"protocol":1,"project":"proj-1","folder":"~/code/notes","tasks":[]}"#
        let (session, workMac) = try makeSessionAndComputer(initialStateJSON: state)
        let head = try XCTUnwrap(workMac.factoryHeads.first)
        session.navigation.path.append(FactoryProjectRoute(head: head, computerID: "work-mac"))
        _ = try show(session)
        defer { close(session, workMac) }
        await pump("the project graph's first request", timeout: 10) { PR10FixStub.graphRequests(port: self.port) >= 1 }

        let gone = #"""
        {"agents":[],"questions":[],"factory":[],
         "voice":{"mode":"off","status":"closed","muted":false,"stalled":false,"client_connected":false}}
        """#
        workMac.accept(try DaemonClient.decoder.decode(DaemonState.self, from: Data(gone.utf8)))
        await pump("the project page closes", timeout: 10) { session.navigation.path.isEmpty }
        XCTAssertEqual(session.notices.banner?.message, "This project is gone.")
    }

    /// Shows the pages in the session's path, as the iPhone layout does.
    private func show(_ session: SessionViewModel) throws -> UIViewController {
        // A stack makes its navigation controller only in a window with a scene.
        let scene = try XCTUnwrap(UIApplication.shared.connectedScenes.first as? UIWindowScene)
        let host = UIHostingController(rootView: NavigationStack(path: Bindable(session.navigation).path) {
            Color.clear.navigationDestination(for: FactoryProjectRoute.self) {
                FactoryProjectView(initialHead: $0.head, computerID: $0.computerID)
            }
        }.environmentObject(session))
        let window = UIWindow(windowScene: scene)
        window.rootViewController = host
        window.makeKeyAndVisible()
        shownWindow = window
        return host
    }

    private func close(_ session: SessionViewModel, _ workMac: ComputerModel) {
        workMac.stop()
        session.fleet.set([])
        shownWindow?.isHidden = true
        shownWindow?.rootViewController = nil
        shownWindow = nil
    }

    func testRunningProjectGoalChangeReloadsGraphWithoutFactoryChangedEvent() async throws {
        let stateV1 = #"""
        {"agents":[],"questions":[],"factory":[{"id":"proj-1","name":"notes","goal":"A notes page with search","state":"running","counts":{"working":1},"folder":"~/code/notes"}],
         "voice":{"mode":"off","status":"closed","muted":false,"stalled":false,"client_connected":false}}
        """#
        let stateV2 = #"""
        {"agents":[],"questions":[],"factory":[{"id":"proj-1","name":"notes","goal":"Add keyboard shortcuts","state":"running","counts":{"working":1},"folder":"~/code/notes"}],
         "voice":{"mode":"off","status":"closed","muted":false,"stalled":false,"client_connected":false}}
        """#
        PR10FixStub.graphJSON = #"{"protocol":1,"project":"proj-1","folder":"~/code/notes","tasks":[{"ref":"T1","title":"feat: search","stage":"working","after":[],"dependents":[],"layer":0,"rounds":0,"steps":[{"name":"implementing","state":"now"}]}]}"#

        let (session, workMac) = try makeSessionAndComputer(initialStateJSON: stateV1)
        let initialHead = try XCTUnwrap(workMac.factoryHeads.first)
        let root = NavigationStack {
            FactoryProjectView(initialHead: initialHead, computerID: "work-mac")
        }.environmentObject(session)

        let host = UIHostingController(rootView: root)
        let window = UIWindow(frame: CGRect(x: 0, y: 0, width: 390, height: 844))
        window.rootViewController = host
        window.makeKeyAndVisible()
        host.view.layoutIfNeeded()
        defer {
            workMac.stop()
            session.fleet.set([])
            window.isHidden = true
            window.rootViewController = nil
        }

        await pump("the project graph's first request") { PR10FixStub.graphRequests(port: self.port) >= 1 }
        XCTAssertEqual(PR10FixStub.graphRequests(port: port), 1)

        // Simulate `await computer.refresh()` after submitting New goal on an already-running
        // project when `/events` is closed (Low Data Mode) or delayed (`factoryChanges` stays 0).
        PR10FixStub.graphJSON = #"{"protocol":1,"project":"proj-1","folder":"~/code/notes","tasks":[{"ref":"T2","title":"feat: shortcuts","stage":"queued","after":[],"dependents":[],"layer":0,"rounds":0,"steps":[]}]}"#
        workMac.accept(try DaemonClient.decoder.decode(DaemonState.self, from: Data(stateV2.utf8)))
        host.view.setNeedsLayout()
        host.view.layoutIfNeeded()

        await pump("changing head.goal on an already-running project must reload factoryGraph even without a factory.changed SSE event") {
            PR10FixStub.graphRequests(port: self.port) >= 2
        }
    }

    func testGoalSheetButtonsScrollInsideScrollViewAtAccessibilityDynamicType() async throws {
        let finishedState = #"""
        {"agents":[],"questions":[],"factory":[{"id":"proj-1","name":"notes","goal":"A notes page with search","state":"finished","counts":{"done":2},"folder":"~/code/notes"}],
         "voice":{"mode":"off","status":"closed","muted":false,"stalled":false,"client_connected":false}}
        """#
        let (session, workMac) = try makeSessionAndComputer(initialStateJSON: finishedState)
        let finishedHead = try XCTUnwrap(workMac.factoryHeads.first)
        defer {
            workMac.stop()
            session.fleet.set([])
        }

        let axView = FactoryGoalSheet(head: finishedHead, computer: workMac, onGone: {})
            .environment(\.dynamicTypeSize, .accessibility5)
        let axHost = UIHostingController(rootView: axView)
        let window = UIWindow(frame: CGRect(x: 0, y: 0, width: 320, height: 480))
        window.rootViewController = axHost
        window.makeKeyAndVisible()
        defer {
            window.isHidden = true
            window.rootViewController = nil
        }

        // The inset is read once the sheet's scroll view has laid its content out.
        var laidOut: UIScrollView?
        await pump("the goal sheet's scroll view lays out its content") {
            axHost.view.layoutIfNeeded()
            laidOut = findSubview(ofType: UIScrollView.self, in: axHost.view)
            return (laidOut?.contentSize.height ?? 0) > 0
        }
        let axScroll = try XCTUnwrap(laidOut)
        XCTAssertLessThan(
            axScroll.adjustedContentInset.bottom,
            60,
            "At Accessibility Dynamic Type sizes, FactoryGoalSheet must keep submit and Cancel inside the ScrollView rather than reserving a large sticky bottom safeAreaInset"
        )
    }

    private func findSubview<T: UIView>(ofType type: T.Type, in view: UIView) -> T? {
        if let matched = view as? T { return matched }
        for subview in view.subviews {
            if let found = findSubview(ofType: type, in: subview) { return found }
        }
        return nil
    }
}

private final class PR10FixStub: URLProtocol {
    private static let lock = NSLock()
    nonisolated(unsafe) private static var state = (graphJSON: "{}", graphPorts: [Int]())

    static var graphJSON: String {
        get { lock.withLock { state.graphJSON } }
        set { lock.withLock { state.graphJSON = newValue } }
    }

    /// `/graph` requests to one computer's port: a computer from an earlier
    /// test, still finishing, asks on its own port and is not counted.
    static func graphRequests(port: Int) -> Int {
        lock.withLock { state.graphPorts.filter { $0 == port }.count }
    }

    static func reset() {
        lock.withLock { state = (graphJSON: "{}", graphPorts: []) }
    }

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        let url = request.url ?? URL(string: "http://127.0.0.1:7777")!
        if url.path.hasSuffix("/graph") {
            let body = Self.lock.withLock { () -> String in
                Self.state.graphPorts.append(url.port ?? 0)
                return Self.state.graphJSON
            }
            guard let response = HTTPURLResponse(url: url, statusCode: 200, httpVersion: "HTTP/1.1", headerFields: ["Content-Type": "application/json"]) else { return }
            client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
            client?.urlProtocol(self, didLoad: Data(body.utf8))
            client?.urlProtocolDidFinishLoading(self)
            return
        }
        guard let response = HTTPURLResponse(url: url, statusCode: 404, httpVersion: "HTTP/1.1", headerFields: ["Content-Type": "application/json"]) else { return }
        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: Data(#"{"error":"not found"}"#.utf8))
        client?.urlProtocolDidFinishLoading(self)
    }

    override func stopLoading() {}
}
#endif
