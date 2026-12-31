@testable import SheepdogKit
import XCTest

final class AgentSearchTests: XCTestCase {
    override func tearDown() {
        StubProtocol.handler = nil
        StubProtocol.seen = []
    }

    /// Catches a field left out, the letters' case, a Chinese name, or the whole path taken for the folder.
    func testItFindsAgentsByNameTitleSpaceAndFolder() {
        let auth = Agent(paneID: "a", alias: "auth", workspaceLabel: "Shop", state: .idle, cwd: "/Users/me/work/web-client/", title: "Fix the  Login")
        let refunds = Agent(paneID: "b", alias: "b2", state: .exited, spoken: "退款 流程")
        let worker = Agent(paneID: "w", alias: "auth-worker", state: .working, labels: ["sheepdog.project": "p1"])
        let list = FactoryAgentsList(agents: [auth, refunds, worker], heads: [], questions: [])
        func find(_ typed: String) -> [String] { list.matching(AgentSearch(typed)).agents.all.map(\.paneID) }
        for typed in ["AUTH", " fix the login ", "shop", "web-cl"] { XCTAssertEqual(find(typed), ["a"], typed) }
        XCTAssertEqual(find("退款"), ["b"], "also one that is not running")
        XCTAssertEqual(find("users"), [])
        XCTAssertEqual(list.matching(AgentSearch("  ")), list, "nothing typed leaves the list as it is")
        XCTAssertEqual(["退", "退款", String(repeating: "a", count: 201)].map { AgentSearch($0).reachesChats }, [false, true, false])
    }

    /// Catches the words in the address, where a proxy logs them, and a hit of an agent the list does not show.
    func testTheDaemonIsAskedInTheBody() async throws {
        StubProtocol.handler = { _ in (200, Data(#"{"hits":[{"pane_id":"w1:p2","text":"…the refund bug"}],"partial":true}"#.utf8)) }
        let found = try await StubProtocol.client().searchChats("refund & bug")
        XCTAssertEqual(found, ChatSearch(hits: [.init(paneID: "w1:p2", text: "…the refund bug")], partial: true))
        let request = try XCTUnwrap(StubProtocol.seen.first { $0.url?.path == "/api/agents/search" }, "another test's late request may be there too")
        XCTAssertEqual(request.httpMethod, "POST")
        XCTAssertEqual(request.url?.absoluteString, "http://127.0.0.1:7799/api/agents/search")
        XCTAssertEqual(try JSONDecoder().decode([String: String].self, from: XCTUnwrap(request.httpBody)), ["q": "refund & bug"])
    }

    func testAHitShowsOnlyForAnAgentOfTheLists() {
        let here = FactoryAgentsList(agents: [Agent(paneID: "p", alias: "here", state: .idle)], heads: [], questions: [])
        func other(_ id: String, _ reachability: Reachability) -> ComputerSnapshot {
            ComputerSnapshot(id: id, name: id, isCurrent: false, reachability: reachability, agents: [Agent(paneID: "p", alias: id, state: .idle)])
        }
        let others = [other("home", .online), other("lab", .offline(since: nil))]
        func agent(_ computer: String?, _ pane: String = "p") -> String? {
            ChatSearch.Hit(computer: computer, paneID: pane, text: "x").agent(current: here, others: others)?.alias
        }
        XCTAssertEqual(agent(nil), "here")
        XCTAssertEqual(agent("home"), "home", "the same pane id on another computer")
        XCTAssertNil(agent("lab"))
        XCTAssertNil(agent(nil, "gone"))
    }

    /// Catches "No chat has these words" where the chats were not all read.
    func testWhatCouldNotBeSearchedIsSaid() {
        let hit = ChatSearch.Hit(paneID: "p", text: "x")
        XCTAssertNil(ChatSearch(hits: [hit]).note(shown: 1))
        XCTAssertEqual(ChatSearch(hits: [hit]).note(shown: 0), "No chat has these words.")
        XCTAssertEqual(ChatSearch(partial: true).note(shown: 1), "Not everything was searched: a chat is very long, or it took too long.")
        let both = ChatSearch(joining: [ChatSearch(hits: [hit]), ChatSearch(failed: true)])
        XCTAssertEqual(both.hits, [hit])
        XCTAssertEqual(both.note(shown: 1), "Not every computer could be searched.")
    }

    // MARK: The field

    /// Runs the field's search as the view does; `asked` gets the words that went out.
    @MainActor
    private func look(_ model: AgentSearchModel, offered: Bool = true, asked: inout [String], finding: ChatSearch = ChatSearch()) async {
        var words: [String] = []
        await model.lookInChats(after: .zero, offered: { offered }, look: { words.append($0); return finding })
        asked += words
    }

    /// Catches a route asked of an older Sheepdog, a single letter sent, and the same words asked again when the
    /// list comes back into view.
    @MainActor
    func testOnlyADaemonThatCanIsAskedAndOnce() async {
        let model = AgentSearchModel()
        var asked: [String] = []
        model.text = "refund"
        await look(model, offered: false, asked: &asked)
        XCTAssertEqual(model.chats, .off)
        model.text = "r"
        await look(model, asked: &asked)
        XCTAssertEqual(model.chats, .off)
        XCTAssertEqual(asked, [])
        model.text = " refund  bug"
        let found = ChatSearch(hits: [.init(paneID: "p", text: "x")])
        await look(model, asked: &asked, finding: found)
        await look(model, asked: &asked)
        XCTAssertEqual(asked, ["refund bug"])
        XCTAssertEqual(model.chats, .found(found))
        model.retry()
        await look(model, asked: &asked)
        XCTAssertEqual(asked, ["refund bug", "refund bug"])
        model.clear()
        await look(model, asked: &asked)
        XCTAssertEqual(model.chats, .off)
    }

    /// Catches words typed again after a change in between that stay at "Searching" for ever.
    @MainActor
    func testWordsTypedAgainAreSearchedAgain() async {
        let model = AgentSearchModel()
        var asked: [String] = []
        let found = ChatSearch(hits: [.init(paneID: "p", text: "x")])
        for typed in ["bug", "", "bug"] {
            model.text = typed
            await look(model, asked: &asked, finding: found)
        }
        XCTAssertEqual(asked, ["bug", "bug"])
        XCTAssertEqual(model.chats, .found(found))
    }

    /// Catches the answer to older words shown under newer ones.
    @MainActor
    func testAnAnswerThatCameTooLateIsNotShown() async {
        let model = AgentSearchModel()
        model.text = "refund"
        await model.lookInChats(after: .zero, offered: { true }, look: { _ in
            model.text = "refund bug"
            return ChatSearch(hits: [.init(paneID: "p", text: "an old refund")])
        })
        XCTAssertEqual(model.chats, .searching)
    }
}
