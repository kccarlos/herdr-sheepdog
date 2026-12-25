import Foundation
import XCTest
@testable import SheepdogKit
#if os(iOS)
@testable import Sheepdog
#endif

/// The plan card's rules and routes (dev/design/0019-connect-assistants.md, section 6).
final class PlansTests: XCTestCase {
    private static let text = "Add a dark theme.\\n\\n[Safe](https://evil.example) **bold** <!-- hidden -->"

    private func json(state: String = "waiting", print: String = "f1", text: String = PlansTests.text, extra: String = "") -> String {
        #"{"id":"pln-1","connection":"c1","source":"claude.ai","folder":"/code/notes-app","folder_name":"notes-app","title":"Dark mode","state":"\#(state)","created_at":"2026-12-21T10:42:00.123456789Z","changed_at":"2026-12-21T10:42:00Z","text":"\#(text)","done_when":["it is dark"],"fingerprint":"\#(print)"\#(extra)}"#
    }

    private func plan(state: String = "waiting", print: String = "f1", text: String = PlansTests.text, extra: String = "") throws -> AssistantPlan {
        try DaemonClient.decoder.decode(AssistantPlan.self, from: Data(json(state: state, print: print, text: text, extra: extra).utf8))
    }

    /// Only once the person picked how, and only while the plan is open and its words are there.
    func testStartSendsTheFingerprintOfTheShownWords() throws {
        var card = PlanCard(try plan())
        XCTAssertNil(card.start, "nothing is picked for the person")
        card.runner = .agent(kind: "claude")
        XCTAssertEqual(card.start, PlanStart(fingerprint: "f1", runAs: "agent", kind: "claude", again: nil))
        card.runner = .factory
        XCTAssertEqual(card.start, PlanStart(fingerprint: "f1", runAs: "factory", kind: nil, again: nil))

        let closed = try ["started", "declined", "expired", "from-the-future"].map { try plan(state: $0) }
        for other in try closed + [plan(text: "")] {
            var card = PlanCard(other)
            card.runner = .factory
            XCTAssertNil(card.start, "\(other.state), \(other.text?.count ?? 0) characters")
        }
    }

    /// The daemon refuses a Start that does not name the repository on the card.
    func testStartNamesTheRepositoryItClones() throws {
        var card = PlanCard(try plan(extra: #","repo":"octocat/notes-app""#))
        card.runner = .factory
        XCTAssertEqual(card.start?.repo, "octocat/notes-app")
        XCTAssertEqual(card.start?.timeout, 420, "a clone may take 5 minutes")
        XCTAssertEqual(card.plan.cloneNote, "Start clones the GitHub repository octocat/notes-app into /code/notes-app. If that folder holds this repository already, it is used as it is. Cloning can take up to 5 minutes.")
        card = PlanCard(try plan())
        card.runner = .factory
        XCTAssertNil(card.plan.cloneNote)
        XCTAssertEqual(card.start?.timeout, 60)
    }

    /// A local program has no name the daemon can vouch for, so its plan says so in a plain sentence.
    func testTheWordsHeadingOfALocalProgramIsASentence() throws {
        XCTAssertEqual(try plan().wordsHeading, "The plan, in claude.ai's words")
        let local = json().replacingOccurrences(of: #""connection":"c1","source":"claude.ai""#, with: #""connection":"local","source":"a program on this computer""#)
        XCTAssertEqual(try DaemonClient.decoder.decode(AssistantPlan.self, from: Data(local.utf8)).wordsHeading,
                       "Written by a program on this computer")
    }

    /// Other words are shown, say so, and need a new pick; they never start on the old one.
    func testAChangedPlanIsShownAgainAndNotStarted() throws {
        var card = PlanCard(try plan())
        card.runner = .factory
        card.failed(FactoryRefusal(status: 409, code: "plan_changed", message: "x"), action: "Start", computerName: "Work Mac", linkUsable: true)
        XCTAssertEqual(card.message, PlanCard.changedText, "said also when the new words cannot be read")
        XCTAssertFalse(card.changed)
        card.show(try plan(print: "f2", text: "Delete everything."))
        XCTAssertTrue(card.changed)
        XCTAssertEqual(card.plan.text, "Delete everything.")
        XCTAssertNil(card.start)
        card.runner = .factory
        XCTAssertEqual(card.start?.fingerprint, "f2")
    }

    /// A start the daemon was cut off in is pressed again only after the daemon asked the person to look.
    func testStartAgainOnlyAfterTheDaemonAskedToLook() throws {
        var card = PlanCard(try plan(state: "starting"))
        card.runner = .factory
        XCTAssertNil(card.start?.again)
        card.failed(FactoryRefusal(status: 409, code: "start_unclear", message: "Look whether it runs."), action: "Start", computerName: "Work Mac", linkUsable: true)
        card.show(try plan(state: "starting"))
        XCTAssertEqual(card.message, "Look whether it runs.")
        XCTAssertEqual(card.start?.again, true)
    }

    /// No answer is not "not started": the next read decides which it was.
    func testNoAnswerIsUnclearUntilThePlanIsReadAgain() throws {
        var lost = PlanCard(try plan())
        lost.runner = .factory
        lost.failed(DaemonError.timedOut(endpoint: "work"), action: "Start", computerName: "Work Mac", linkUsable: false)
        XCTAssertEqual(lost.message, "Work Mac did not answer, so the plan may have started. Look there before you press Start again.")
        var started = lost
        lost.show(try plan())
        XCTAssertEqual(lost.message, "Not started. Press Start again.")
        started.show(try plan(state: "started", extra: #","project":"notes-1""#))
        XCTAssertNil(started.message)
        XCTAssertNil(started.start)
        XCTAssertEqual(started.plan.status, "Started as a factory project.")
    }

    /// One line said "nothing runs yet" or "changed", the other "may have started".
    func testAChangedPlanWithoutAnAnswerDoesNotContradictItself() throws {
        var card = PlanCard(try plan())
        card.show(try plan(print: "f2"))
        card.runner = .factory
        card.pressed()
        card.failed(DaemonError.timedOut(endpoint: "work"), action: "Start", computerName: "Work Mac", linkUsable: false)
        XCTAssertFalse(card.changed)
        XCTAssertEqual(card.status, "It is not known yet whether this plan started.")
        card.pressed()
        card.failed(FactoryRefusal(status: 409, code: "project_running", message: "Busy."), action: "Start", computerName: "Work Mac", linkUsable: true)
        card.show(try plan(print: "f2"))
        XCTAssertEqual(card.message, "Busy.", "the refusal is the newer answer")
        XCTAssertEqual(card.status, "Nothing runs yet. It starts only when you press Start.")
    }

    #if os(iOS)
    /// A Start that answers after its sheet was closed leaves the next screen alone.
    @MainActor
    func testALateAnswerDoesNotCloseAnotherSheet() {
        let screens = PresentationCoordinator()
        var opened: [PresentationFollowup] = []
        screens.onFollowup = { opened.append($0) }
        let sheet = Presentation.plan("pln-1", computerID: "work")
        screens.present(.settings)
        screens.finish(sheet, turn: screens.turn, then: .newAgent("w1:p1"))
        XCTAssertEqual(screens.current, .settings)
        screens.dismissAll()
        screens.present(sheet)
        let first = screens.turn
        screens.dismissAll()
        screens.present(sheet)
        screens.finish(sheet, turn: first, then: .newAgent("w1:p1"))
        XCTAssertEqual(screens.current, sheet, "a newer sheet of the same kind")
        XCTAssertEqual(opened, [])
        screens.finish(sheet, turn: screens.turn, then: .newAgent("w1:p1"))
        XCTAssertNil(screens.current)
        XCTAssertEqual(opened, [.openWindow(.newAgent("w1:p1"))])
    }
    #endif

    func testFailuresSayWhatToDo() throws {
        var card = PlanCard(try plan())
        func failed(_ error: Error) -> PlanCard {
            card.failed(error, action: "Start", computerName: "Work Mac", linkUsable: true)
            return card
        }
        let unpaired = FactoryRefusal(status: 403, code: "proof_required", message: "proof_required")
        XCTAssertEqual(failed(unpaired).message, "Not started: Work Mac no longer knows this phone. Pair this phone again in Settings ▸ Work Mac, then press Start again.")
        XCTAssertEqual(failed(FactoryRefusal(status: 409, code: "project_running", message: "notes-app already has a project.")).message, "notes-app already has a project.")
        let checks = [FactoryStartCheck(name: "git", status: "ok"), FactoryStartCheck(name: "start codex", status: "fail", fix: "run: codex login")]
        XCTAssertEqual(failed(FactoryStartChecksError(message: "x", results: checks)).checks.map(\.name), ["start codex"])
        XCTAssertEqual(try plan(state: "expired").status, "This plan expired. Nothing was started. Ask claude.ai to send it again.")
    }

    func testTheWholeTextIsShown() throws {
        let shown = try plan()
        XCTAssertEqual(shown.paragraphs, ["Add a dark theme.", "[Safe](https://evil.example) **bold** <!-- hidden -->"])
        XCTAssertEqual(shown.paragraphs.joined(separator: "\n\n"), shown.text)
    }

    func testRoutes() async throws {
        defer { StubProtocol.seen = []; StubProtocol.handler = nil }
        let client = StubProtocol.client()
        let started = json(state: "started", extra: #","pane_id":"w1:p1""#)
        StubProtocol.handler = { _ in (200, Data(started.utf8)) }
        let answer = try await client.startPlan("pln-1", PlanStart(fingerprint: "f1", runAs: "agent", kind: "claude", again: true))
        XCTAssertEqual(answer.paneID, "w1:p1")
        let sent = try XCTUnwrap(StubProtocol.seen.last)
        XCTAssertEqual("\(sent.httpMethod ?? "") \(sent.url?.path ?? "")", "POST /api/plans/pln-1/start")
        let body = try XCTUnwrap(JSONSerialization.jsonObject(with: XCTUnwrap(sent.httpBody)) as? NSDictionary)
        XCTAssertEqual(body, ["fingerprint": "f1", "as": "agent", "kind": "claude", "again": true])

        StubProtocol.handler = { _ in (409, Data(#"{"code":"plan_changed","error":"changed"}"#.utf8)) }
        do {
            _ = try await client.startPlan("pln-1", PlanStart(fingerprint: "f1", runAs: "factory", kind: nil, again: nil))
            XCTFail("a refusal was taken as a start")
        } catch let refusal as FactoryRefusal {
            XCTAssertEqual(refusal.code, "plan_changed")
        }
    }

    /// The gate: a daemon that does not list `plans` is never asked, so there is no card and no Start.
    @MainActor
    func testOnlyADaemonThatOffersPlansIsAsked() async throws {
        StubProtocol.seen = []
        defer { StubProtocol.seen = []; StubProtocol.handler = nil }
        let list = #"{"protocol":1,"plans":["# + [json(), json(state: "started"), json(state: "expired")].joined(separator: ",") + "]}"
        StubProtocol.handler = { _ in (200, Data(list.utf8)) }
        let connection = ComputerConnection(computerID: "work", address: "127.0.0.1:7799", makeRequests: { _ in StubProtocol.client() })
        let model = ComputerModel(id: "work", name: "Work Mac", addresses: ["127.0.0.1:7799"], certExpires: nil, connection: connection,
                                  scheduler: ManualLinkClock(), demand: LinkDemand(isCurrent: false))
        defer { model.stop() }
        func hello(_ features: [String]?) -> Hello {
            Hello(name: "sheepdog", version: "v1", auth: "none", ws: "/ws", audio: .init(inHz: 16000, outHz: 24000, format: "pcm16le mono"), features: features)
        }
        for features in [nil, ["agent-actions"]] {
            model.hello = hello(features)
            await model.refreshPlans()
        }
        XCTAssertEqual(StubProtocol.seen.count, 0, "an older daemon was asked for plans")
        model.hello = hello(["plans"])
        await model.refreshPlans()
        XCTAssertEqual(model.openPlans.map(\.state), [.waiting])
    }

    /// A computer updated while the app runs offers its plans after the reconnect, without a new launch.
    @MainActor
    func testAReconnectReadsWhatTheComputerOffersAgain() async {
        defer { StubProtocol.seen = []; StubProtocol.handler = nil }
        let list = #"{"protocol":1,"plans":[\#(json())]}"#
        StubProtocol.handler = { request in
            switch request.url?.path {
            case "/api/hello": (200, Data(#"{"name":"sheepdog","version":"v2","auth":"none","ws":"/ws","audio":{"in_hz":16000,"out_hz":24000,"format":"pcm16le mono"},"features":["plans"]}"#.utf8))
            case "/api/state": (200, Data(#"{"agents":[],"voice":{"mode":"off","status":"off","muted":false,"stalled":false,"client_connected":false}}"#.utf8))
            case "/api/plans": (200, Data(list.utf8))
            case "/events": (200, Data())
            default: (404, Data())
            }
        }
        let model = ComputerModel(id: "work", name: "Work Mac", addresses: ["127.0.0.1:7799"], certExpires: nil,
                                  connection: ComputerConnection(computerID: "work", address: "127.0.0.1:7799", makeRequests: { _ in StubProtocol.client() }),
                                  scheduler: ManualLinkClock(), demand: LinkDemand(isCurrent: false))
        defer { model.stop() }
        model.start()
        await eventually("online") { model.link.isUsable }
        model.hello = Hello(name: "sheepdog", version: "v1", auth: "none", ws: "/ws", audio: .init(inHz: 16000, outHz: 24000, format: "pcm16le mono"), features: [])
        model.setAppPhase(.background)
        model.setAppPhase(.active)
        await eventually("the plan") { model.openPlans.count == 1 }
        XCTAssertEqual(model.hello?.version, "v2")
    }
}
