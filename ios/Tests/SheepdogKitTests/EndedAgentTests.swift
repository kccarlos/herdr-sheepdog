@testable import SheepdogKit
import XCTest

final class EndedAgentTests: XCTestCase {
    override func tearDown() {
        StubProtocol.handler = nil
        StubProtocol.seen = []
    }

    private func state(_ ended: String) throws -> DaemonState {
        try DaemonClient.decoder.decode(DaemonState.self, from: Data(#"{"agents":[],"voice":{"mode":"off","status":"closed","muted":false,"stalled":false,"speaking":false,"client_connected":false}\#(ended)}"#.utf8))
    }

    /// Catches a field that does not decode, and a list this app cannot read that takes the whole state with it.
    func testTheStateListsThem() throws {
        let listed = try state(#","ended_agents":[{"id":"a-1","kind":"claude","name":"Login fix","given":"Login fix","cwd":"/r/shop","ended_at":"2026-12-30T10:00:00.5Z"}]"#)
        let agent = try XCTUnwrap(listed.endedAgents?.first)
        XCTAssertEqual([agent.id, agent.kind, agent.name, agent.folder], ["a-1", "claude", "Login fix", "shop"])
        XCTAssertNil(try state("").endedAgents, "an older daemon")
        XCTAssertNil(try state(#","ended_agents":[{"id":7}]"#).endedAgents)
    }

    /// Catches another route or key, which would leave the list empty or failed, and a row that does not say the program.
    func testEarlierConversationsAreRead() async throws {
        StubProtocol.handler = { request in
            request.url?.path == "/api/agents/earlier"
                ? (200, Data(#"{"earlier_agents":[{"id":"e-1","kind":"codex","name":"Mend the moon","cwd":"/r/shop","ended_at":"2026-12-30T10:00:00.5+01:00"}]}"#.utf8))
                : (404, Data())
        }
        let listed = try await StubProtocol.client().earlierAgents()
        let one = try XCTUnwrap(listed.first)
        XCTAssertEqual(one.name, "Mend the moon")
        XCTAssertEqual(one.earlierLine(now: one.endedAt.addingTimeInterval(120)), "Codex · shop · 2 min ago")
    }

    /// Catches another route or body, and a refusal shown in the daemon's own words or as New agent's.
    func testOpenAgainAsksForTheOneAndSaysWhyNot() async throws {
        StubProtocol.handler = { _ in (200, Data(#"{"ok":true,"pane_id":"w1:p2","spoken":"Claude is ready in shop.","blocked":false}"#.utf8)) }
        let reply = try await StubProtocol.client().reopenAgent(id: "a-1")
        XCTAssertEqual(reply.paneID, "w1:p2")
        let request = try XCTUnwrap(StubProtocol.seen.first { $0.url?.path == "/api/agents/reopen" }, "another test's late request may be there too")
        XCTAssertEqual(request.httpMethod, "POST")
        XCTAssertEqual(try JSONDecoder().decode([String: String].self, from: XCTUnwrap(request.httpBody)), ["id": "a-1"])

        let agent = EndedAgent(id: "a-1", kind: "claude", name: "Login fix", cwd: "/r/shop", endedAt: .distantPast)
        for (status, reason, words) in [
            (400, "folder_gone", "The folder of Login fix is gone: /r/shop"),
            (409, "running", "Login fix is open already."),
            (400, "not_installed", "Claude Code isn't installed on this computer. Install it there, then try again."),
        ] {
            StubProtocol.handler = { _ in (status, Data(#"{"error":"bad request: no","reason":"\#(reason)"}"#.utf8)) }
            do {
                _ = try await StubProtocol.client().reopenAgent(id: "a-1")
                XCTFail("\(reason) was no failure")
            } catch let error as AgentStartError {
                XCTAssertEqual(agent.words(for: error), words)
            }
        }
    }
}
