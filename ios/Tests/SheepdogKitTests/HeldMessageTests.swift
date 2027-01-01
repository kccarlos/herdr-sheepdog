import XCTest
@testable import SheepdogKit

/// The message that waits until an agent is done (`HeldMessage`).
final class HeldMessageTests: XCTestCase {
    override func setUp() {
        super.setUp()
        StubProtocol.handler = nil
        StubProtocol.seen = []
    }

    /// Catches a field the daemon spells another way, and a state that an older daemon's agent breaks.
    func testAnAgentCarriesItsHeldMessage() throws {
        let agent = try DaemonClient.decoder.decode(Agent.self, from: Data(#"{"pane_id":"p","alias":"auth","state":"working","held_message":{"id":"held-1","text":"Run the tests","line":"Goes when the agent is done."}}"#.utf8))
        XCTAssertEqual(agent.heldMessage, HeldMessage(id: "held-1", text: "Run the tests", line: "Goes when the agent is done."))
        let older = try DaemonClient.decoder.decode(Agent.self, from: Data(#"{"pane_id":"p","alias":"auth","state":"working"}"#.utf8))
        XCTAssertNil(older.heldMessage)
    }

    /// Catches a wrong route or body: words typed at once, or another message taken than the one shown.
    func testEachStepAsksItsOwnRoute() async throws {
        StubProtocol.handler = { request in
            (200, Data((request.url?.path.hasSuffix("/take") == true ? #"{"ok":true,"text":"Run the tests"}"# : #"{"ok":true,"spoken":"Sent to auth."}"#).utf8))
        }
        let client = StubProtocol.client()
        _ = try await client.holdMessage(paneID: "held:p1", text: "Run the tests")
        let words = try await client.takeHeldMessage(paneID: "held:p1", id: "held-1")
        let reply = try await client.sendHeldMessage(paneID: "held:p1", id: "held-2")
        XCTAssertEqual(words, "Run the tests")
        XCTAssertEqual(reply.spoken, "Sent to auth.")
        let mine = StubProtocol.seen.filter { $0.url?.path.contains("held:p1") == true }
        XCTAssertEqual(mine.map { $0.url?.path }, ["/api/agents/held:p1/held", "/api/agents/held:p1/held/take", "/api/agents/held:p1/held/send"])
        XCTAssertEqual(mine.map(\.httpMethod), ["POST", "POST", "POST"])
        let bodies = try mine.map { request in
            let body = try XCTUnwrap(request.httpBody)
            return try DaemonClient.decoder.decode([String: String].self, from: body)
        }
        XCTAssertEqual(bodies, [["text": "Run the tests"], ["id": "held-1"], ["id": "held-2"]])
    }

    /// Catches Edit losing what was typed since.
    @MainActor
    func testEditKeepsWhatIsInTheField() {
        let draft = PromptDraft()
        draft.putBack("Run the tests")
        XCTAssertEqual(draft.text, "Run the tests")
        draft.text = "And lint."
        draft.putBack("Run the tests")
        XCTAssertEqual(draft.text, "Run the tests\n\nAnd lint.")
    }
}
