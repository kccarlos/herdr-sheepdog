@testable import SheepdogKit
import XCTest

/// Settings ▸ Notifications ▸ When I'm at the computer.
final class AwayChoiceTests: XCTestCase {
    private func status(_ json: String) throws -> PushStatus {
        try DaemonClient.decoder.decode(PushStatus.self, from: Data(json.utf8))
    }

    func testOneLineForEachComputerThatCannot() throws {
        let knows = try status(#"{"enabled":true,"devices":1,"away_choice":true,"presence":"known"}"#)
        let cannot = try status(#"{"enabled":true,"devices":1,"away_choice":true,"presence":"unknown"}"#)
        let old = try status(#"{"enabled":true,"devices":1,"finish_choice":true}"#)
        XCTAssertEqual(AwayChoice.notes([("Work Mac", knows), ("Home Mac", cannot), ("Studio mini", old), ("Away Mac", nil)]), [
            "Home Mac cannot tell if you are there, so it always notifies you.",
            "Update Sheepdog on Studio mini to use this.",
        ])
        XCTAssertFalse(AwayChoice.isOffered([old]))
        XCTAssertTrue(AwayChoice.isOffered([old, cannot]))
    }

    func testTheRegistrationSaysItOnlyWhenChosen() throws {
        let client = StubProtocol.client()
        let request = try client.pushRegisterRequest(PushRegistration(token: "abcd", environment: .sandbox, silent: true, when: .away))
        XCTAssertEqual(String(decoding: request.httpBody ?? Data(), as: UTF8.self), #"{"environment":"sandbox","silent":true,"token":"abcd","when":"away"}"#)
    }

    /// The icon's number is what the list shows under Needs you.
    func testCountsWhatStandsUnderNeedsYou() {
        let agents = [
            Agent(paneID: "a", alias: "a", state: .blocked), Agent(paneID: "b", alias: "b", state: .blocked),
            Agent(paneID: "c", alias: "c", state: .working), Agent(paneID: "d", alias: "d", state: .done),
        ]
        let list = FactoryAgentsList(agents: agents, heads: [], questions: [])
        XCTAssertEqual(list.needsYouCount, 2)
        XCTAssertEqual(list.needsYouCount, list.agents.sections.first { $0.group == .needsYou }?.agents.count)
    }
}
