@testable import SheepdogKit
import XCTest

final class AgentCommandsTests: XCTestCase {
    override func tearDown() {
        StubProtocol.handler = nil
        StubProtocol.seen = []
    }

    /// Catches the list over ordinary words or a path, a filter that does not follow the letters (the
    /// keyboard's capital one too), and a choice that stays after it was made.
    func testWhatIsOfferedFollowsWhatIsTyped() {
        let list = [AgentCommand(name: "/model", about: "Switch", args: ["opus", "haiku"]), AgentCommand(name: "/mcp:Fix"), AgentCommand(name: "/compact")]
        func fills(_ text: String) -> [String] { AgentCommand.rows(for: text, in: list).map(\.fill) }
        XCTAssertEqual(fills("/"), ["/model ", "/mcp:Fix ", "/compact "])
        XCTAssertEqual(fills("/M"), ["/model ", "/mcp:Fix "])
        XCTAssertEqual(fills("/model "), ["/model opus", "/model haiku"])
        XCTAssertEqual(fills("/model O"), ["/model opus"])
        for none in ["", "use /model", " /", "/Users/me", "/model opus", "/model opus ", "/compact ", "/\n"] {
            XCTAssertEqual(fills(none), [], none)
        }
        XCTAssertEqual(AgentCommand.rows(for: "/mo", in: list), [.init(fill: "/model ", about: "Switch")])
        XCTAssertEqual(AgentCommand.Row(fill: "/model ").title, "/model")
    }

    /// Catches a pane id that breaks the path, and a command without words or a description that does not decode.
    func testTheComputerIsAskedForTheAgentsCommands() async throws {
        StubProtocol.handler = { _ in (200, Data(#"{"commands":[{"name":"/model","about":"Switch","args":["opus"]},{"name":"/mine"}]}"#.utf8)) }
        let commands = try await StubProtocol.client().agentCommands(paneID: "w1:p%2")
        XCTAssertEqual(commands, [AgentCommand(name: "/model", about: "Switch", args: ["opus"]), AgentCommand(name: "/mine")])
        XCTAssertEqual(StubProtocol.seen.first?.url?.absoluteString, "http://127.0.0.1:7799/api/agents/w1:p%252/commands")
    }
}
