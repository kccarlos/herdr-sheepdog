@testable import SheepdogKit
import XCTest

final class AgentPlanTests: XCTestCase {
    private func full(_ state: AgentPlanFull.State, _ steps: AgentPlanFull.Step.State...) -> AgentPlanFull {
        AgentPlanFull(state: state, steps: steps.enumerated().map { .init(text: "Step \($0.offset + 1)", state: $0.element) })
    }

    /// Catches a line from an old list: what the working agent says itself comes first, and the steps
    /// read last make a line only once it stopped with some open.
    func testTheLineIsTheAgentsOwnOrThatItStopped() {
        let plan = AgentPlan(step: 3, total: 7, text: "Write the tests")
        let live = AgentPlanLine(plan: plan, full: full(.stopped, .done, .open))
        XCTAssertEqual(live?.words, "3 of 7 · Write the tests")
        XCTAssertEqual(live?.spoken, "Step 3 of 7, Write the tests. Show the plan")
        XCTAssertEqual(live?.isStopped, false)
        XCTAssertEqual(plan.count, "3 of 7")

        let stopped = AgentPlanLine(plan: nil, full: full(.stopped, .done, .done, .open, .open))
        XCTAssertEqual(stopped?.words, "Stopped at step 3 of 4")
        XCTAssertEqual(stopped?.isStopped, true)
        XCTAssertEqual(AgentPlanLine(plan: nil, full: full(.stopped, .done, .done))?.words, "Stopped at step 2 of 2", "never over the total")

        XCTAssertNil(AgentPlanLine(plan: nil, full: nil))
        XCTAssertNil(AgentPlanLine(plan: nil, full: full(.none)))
        XCTAssertNil(AgentPlanLine(plan: nil, full: full(.live, .now, .open)), "read while it still worked")
    }

    func testThePresentStepIsTheOneToHaveInView() {
        XCTAssertEqual(full(.live, .done, .open, .now).present, 2)
        XCTAssertEqual(full(.stopped, .done, .open, .open).present, 1)
        XCTAssertNil(full(.none).present)
    }

    /// Catches "3 of 7" on a card that does not stand under Working.
    func testThePlanFollowsTheGroupTheListShows() {
        let plan = AgentPlan(step: 3, total: 7, text: "Write the tests")
        var agent = Agent(paneID: "p", alias: "auth", state: .working)
        agent.plan = plan
        XCTAssertEqual(agent.shownPlan, plan, "without marks the state decides")
        agent.attention = AgentAttention(group: .working)
        XCTAssertEqual(agent.shownPlan, plan)
        for group in [AgentGroup.needsYou, .done] {
            agent.attention = AgentAttention(group: group)
            XCTAssertNil(agent.shownPlan)
        }
    }

    /// Catches a pane id that breaks the path.
    func testTheComputerIsAskedForTheSteps() async throws {
        AgentPlanStub.asked = [] // the test can run several times in one process
        let config = URLSessionConfiguration.ephemeral
        config.protocolClasses = [AgentPlanStub.self]
        let client = DaemonClient(endpoint: try XCTUnwrap(DaemonEndpoint(text: "127.0.0.1:7799")), session: URLSession(configuration: config))
        let plan = try await client.agentPlan(paneID: "w1:p%2")
        XCTAssertEqual(plan, AgentPlanFull(state: .live, steps: [.init(text: "Write the tests", state: .now)]))
        XCTAssertEqual(AgentPlanStub.asked, ["http://127.0.0.1:7799/api/agents/w1:p%252/plan"])
    }
}

/// Answers this file's one request. Its own, since a late request of another test writes into a shared one.
private final class AgentPlanStub: URLProtocol {
    nonisolated(unsafe) static var asked: [String?] = []

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        Self.asked.append(request.url?.absoluteString)
        let response = HTTPURLResponse(url: request.url!, statusCode: 200, httpVersion: "HTTP/1.1", headerFields: ["Content-Type": "application/json"])!
        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: Data(#"{"state":"live","steps":[{"text":"Write the tests","state":"now"}]}"#.utf8))
        client?.urlProtocolDidFinishLoading(self)
    }

    override func stopLoading() {}
}
