import XCTest
@testable import SheepdogKit

/// A project as the daemon sends it, and the words of a refusal.
final class ProjectsTests: XCTestCase {
    private func date(_ text: String) throws -> Date { try XCTUnwrap(RFC3339Date.date(from: text)) }

    /// Catches a field of a list entry that is read under another name: the card then loses its question or its sign.
    func testReadsTheHeads() throws {
        let asks = try ProjectSamples.head()
        XCTAssertEqual(asks.lineKind, .needsYou)
        XCTAssertEqual(asks.needsYou, 2)
        XCTAssertEqual(asks.questionIDs, ["act-12"])
        XCTAssertEqual(asks.asks, .init(run: "t3", title: "New header", role: "thread", questionID: "act-12"))
        XCTAssertEqual(asks.steps, .init(done: 1, of: 2))
        XCTAssertEqual(asks.threads, .init(working: 1, waiting: 2, returned: 2))
        XCTAssertEqual(asks.openDecision?.options, ["Keep", "Drop"])
        XCTAssertEqual(asks.openDecision?.reason, "The blog has no new posts since 2024. Keep means two more templates to move.")
        XCTAssertEqual(asks.openDecision?.at, try date("2027-01-02T10:07:00Z"))
        XCTAssertEqual(asks.leftOut, 2)

        let ready = try ProjectSamples.head("head-ready")
        XCTAssertTrue(ready.isReady)
        XCTAssertEqual(ready.readyAt, try date("2027-01-02T11:30:00Z"))

        let quota = try ProjectSamples.head("head-quota")
        XCTAssertEqual(quota.hold, .quota)
        XCTAssertEqual(quota.lead.state, .outOfQuota)
        XCTAssertEqual(quota.holdUntil, try date("2027-01-02T15:00:00Z"))
    }

    /// Catches a page that loses its threads, results, notes or dates.
    func testReadsTheWholeProject() throws {
        let view = try ProjectSamples.detail()
        XCTAssertEqual(view.head.id, "p3k9")
        XCTAssertEqual(view.goal, "Move the garden site to the new theme and check every page.")
        XCTAssertEqual(view.leads, 2)
        XCTAssertEqual(view.threads.count, 5)
        XCTAssertEqual(view.events.count, 14)
        XCTAssertEqual(view.decisions.map(\.n), [1])
        XCTAssertEqual(view.author(of: "owner"), "You")
        XCTAssertEqual(view.author(of: "l1"), "The lead")
        XCTAssertEqual(view.author(of: "t3"), "New header")

        let links = try XCTUnwrap(view.thread("t2")?.result)
        XCTAssertEqual(links.notDone, ["The blog"])
        XCTAssertTrue(links.isMissing("reports/links.csv"))
        XCTAssertFalse(links.isMissing("reports/links.md"))
        XCTAssertFalse(links.isMissing("never looked at"), "nobody looked, so nothing is said")
        XCTAssertNil(links.git)
        XCTAssertEqual(view.thread("t1")?.result?.git?.outside, ["config.toml"])
        XCTAssertEqual(view.results.map(\.id), ["t2", "t1"], "the newest first")
    }

    func testReadsAStop() throws {
        let view = try ProjectSamples.detail("view-stopped")
        let stop = try XCTUnwrap(view.stop)
        XCTAssertFalse(stop.isRunning)
        XCTAssertEqual(stop.notStopped.map(\.run), ["t3"])
        XCTAssertTrue(view.canContinue)
    }

    func testReadsEveryRefusal() throws {
        struct Cases: Decodable {
            struct One: Decodable { var status: Int }
            var owner: [One]
        }
        let data = try ProjectSamples.data("refusals")
        let raw = try XCTUnwrap(JSONSerialization.jsonObject(with: data) as? [String: [[String: Any]]])
        let cases = try JSONDecoder().decode(Cases.self, from: data).owner
        XCTAssertFalse(cases.isEmpty)
        for (i, one) in cases.enumerated() {
            let body = try JSONSerialization.data(withJSONObject: XCTUnwrap(raw["owner"]?[i]["body"]))
            let refusal = try XCTUnwrap(ProjectRefusal(data: body, status: one.status))
            let words = ProjectRefusal.words(refusal, linkUsable: true, computer: "Work Mac")
            XCTAssertFalse(words.contains("_"), "a code is no sentence: \(words)")
            if let fix = refusal.fix { XCTAssertTrue(words.hasSuffix(fix), words) }
        }
    }

    /// Catches one new word of a newer daemon that costs the app the project, or the whole list.
    func testWordsOfANewerDaemonCostNothing() throws {
        let text = #"""
        {"projects":[
          {"id":"a","name":"A","line":"Resting","line_kind":"resting","hold":"frozen","lead":{"state":"dreaming","number":3},
           "threads":{"working":"many"},"open_decision":{"text":"no number"},"ready_at":"soon","question_ids":["q",7]},
          {"name":"no id"},
          {"id":"c","unreadable":true,"line":"Its record could not be read."}],
         "archived":null,"later":{}}
        """#
        let list = try DaemonClient.decoder.decode(ProjectList.self, from: Data(text.utf8))
        XCTAssertEqual(list.projects.map(\.id), ["a", "c"])
        let first = list.projects[0]
        XCTAssertEqual(first.lineKind, .working)
        XCTAssertEqual(first.hold, .unsure, "Continue is still offered")
        XCTAssertEqual(first.lead.number, 3)
        XCTAssertNil(first.openDecision)
        XCTAssertNil(first.readyAt)
        XCTAssertEqual(first.questionIDs, ["q"])
        XCTAssertEqual(list.projects[1].name, "c", "a project without a name has its id")
    }

    /// Catches `/api/state` of a daemon without projects taken for one with none, which would show an empty section.
    func testStateTellsNoneFromNoFeature() throws {
        func state(_ extra: String) throws -> DaemonState {
            let voice = #""voice":{"mode":"off","status":"idle","muted":false,"stalled":false,"client_connected":false}"#
            let agent = #"{"pane_id":"w1:p1","alias":"a","state":"idle","project":{"id":"p3k9","role":"thread","thread":"t1"}}"#
            return try DaemonClient.decoder.decode(DaemonState.self, from: Data("{\"agents\":[\(agent)],\(voice)\(extra)}".utf8))
        }
        XCTAssertNil(try state("").projects)
        XCTAssertEqual(try state(#","projects":[]"#).projects, [])
        XCTAssertEqual(try state(#","projects":[{"id":"x"},3]"#).projects?.map(\.id), ["x"])
        XCTAssertEqual(try state("").agents.first?.project, ProjectTag(id: "p3k9", role: "thread", thread: "t1"))
    }

    /// Catches the agents of a project listed a second time, among the agents.
    func testTheAgentsOfAProjectAreNotInTheList() {
        let own = Agent(paneID: "w1:p1", alias: "own", state: .working)
        let thread = Agent(paneID: "w1:p2", alias: "thread", state: .blocked, project: ProjectTag(id: "p", role: "thread", thread: "t1"))
        let list = FactoryAgentsList(agents: [own, thread], heads: [], questions: [])
        XCTAssertEqual(list.agents.all.map(\.paneID), ["w1:p1"])
        XCTAssertEqual(list.waitingCount, 0)
    }

    func testAPushOpensItsProject() throws {
        let sent = try XCTUnwrap(JSONSerialization.jsonObject(with: ProjectSamples.data("push")) as? [String: Any])
        let push = PushPayload(userInfo: sent)
        XCTAssertEqual(push?.projectID, "p3k9")
        XCTAssertEqual(push?.paneID, "w3:p6", "what an app without projects opens")
        XCTAssertEqual(push?.computer, "home")
        XCTAssertNil(PushPayload(userInfo: ["sheepdog": ["kind": "done", "project": "label", "pane_id": "w3:p6"]])?.projectID)
    }

    /// Catches an answer sent as the option's number on the screen: the contract counts from 0.
    func testTheBodyOfEachAct() throws {
        func body(_ act: ProjectAct) -> NSDictionary? { act.request.body.map { $0 as NSDictionary } }
        XCTAssertEqual(body(.choose(1, option: 0)), ["option": 0])
        XCTAssertEqual(ProjectAct.choose(4, option: 0).request.path, "decisions/4")
        XCTAssertEqual(body(.answer(1, words: " Later. ")), ["text": "Later."])
        XCTAssertEqual(body(.dismiss(1)), ["dismiss": true])
        XCTAssertEqual(body(.archive(false)), ["on": false])
        XCTAssertEqual(body(.settings(name: " ", atOnce: 2)), ["at_once": 2])
        XCTAssertEqual(ProjectAct.deleteNote(2).request.method, "DELETE")
        XCTAssertEqual(ProjectAct.opened(Date(timeIntervalSince1970: 0)).request.path, "opened")
        XCTAssertEqual(body(.opened(Date(timeIntervalSince1970: 0))), ["ready_at": "1970-01-01T00:00:00.000Z"])
        XCTAssertEqual(ProjectAct.stopThread("t/1").request.path, "threads/t%2F1/stop")
        XCTAssertEqual(ProjectAct.choose(1, option: 0).key, ProjectAct.dismiss(1).key, "one answer for each question")
        XCTAssertEqual(ProjectStart(folder: "/f", goal: " Do it. ", name: " ").body as NSDictionary, ["folder": "/f", "goal": "Do it."])
        XCTAssertEqual(ProjectStart(folder: "/f", goal: " ", name: "Garden").body as NSDictionary, ["folder": "/f", "name": "Garden"],
                       "without words there is no goal, not an empty one")
    }

    @MainActor
    func testReadyIsNewUntilItWasOpened() throws {
        let suite = "sheepdog.tests.projects-seen"
        let defaults = try XCTUnwrap(UserDefaults(suiteName: suite))
        defaults.removePersistentDomain(forName: suite)
        defer { defaults.removePersistentDomain(forName: suite) }
        var head = try ProjectSamples.head("head-ready")
        let seen = ProjectsSeen(defaults: defaults)
        XCTAssertTrue(seen.isNew(head, on: "home"))
        seen.opened(head, on: "home")
        XCTAssertFalse(ProjectsSeen(defaults: defaults).isNew(head, on: "home"), "kept for the next start of the app")
        XCTAssertTrue(seen.isNew(head, on: "work"), "another computer can have the same id")
        head.readyAt = head.readyAt?.addingTimeInterval(60)
        XCTAssertTrue(seen.isNew(head, on: "home"), "ready again is new again")
        XCTAssertFalse(try seen.isNew(ProjectSamples.head("head-opened"), on: "home"), "it was opened on another device")
    }
}
