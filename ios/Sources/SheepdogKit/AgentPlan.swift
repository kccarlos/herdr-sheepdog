import Foundation

// An agent's own list of steps (dev/reference/ws-contract.md "An agent's
// plan", feature `agent-plan`).

/// `plan` of an agent in `GET /api/state`, only while it works on it.
public struct AgentPlan: Codable, Equatable, Sendable {
    public static let feature = "agent-plan"

    /// Done + 1, never over `total`.
    public var step: Int
    public var total: Int
    public var text: String

    public init(step: Int, total: Int, text: String) {
        self.step = step
        self.total = total
        self.text = text
    }
}

/// `GET /api/agents/{pane_id}/plan`.
public struct AgentPlanFull: Codable, Equatable, Sendable {
    public enum State: String, Codable, Equatable, Sendable {
        case live, stopped, none

        /// A state from a newer daemon shows no list.
        public init(from decoder: Decoder) throws {
            self = State(rawValue: try decoder.singleValueContainer().decode(String.self)) ?? State.none
        }
    }

    public struct Step: Codable, Equatable, Sendable {
        public enum State: String, Codable, Equatable, Sendable {
            case done, now, open

            public init(from decoder: Decoder) throws {
                self = State(rawValue: try decoder.singleValueContainer().decode(String.self)) ?? .open
            }
        }

        public var text: String
        public var state: State

        public init(text: String, state: State) {
            self.text = text
            self.state = state
        }
    }

    public var state: State
    public var steps: [Step]

    public init(state: State, steps: [Step] = []) {
        self.state = state
        self.steps = steps
    }
}

extension AgentPlan {
    /// On the iPad's sidebar: "3 of 7".
    public var count: String { "\(step) of \(total)" }
    /// On the agent's card and its page: "3 of 7 · Write the tests".
    public var line: String { "\(count) · \(text)" }
    public var spoken: String { "Step \(count), \(text)" }
}

extension Agent {
    /// Its plan while the list has it under Working: an agent that works can stand under Needs you.
    public var shownPlan: AgentPlan? { group == .working && !isStillRunning ? plan : nil }
}

/// The line under an agent's title.
public struct AgentPlanLine: Equatable, Sendable {
    public var words: String
    /// What VoiceOver reads; a tap opens the steps.
    public var spoken: String
    public var isStopped: Bool

    /// Nil for no line. `plan` is the working agent's own, `full` its steps as they were read last,
    /// which alone tell of an agent that stopped.
    public init?(plan: AgentPlan?, full: AgentPlanFull?) {
        if let plan {
            words = plan.line
            spoken = plan.spoken + ". Show the plan"
            isStopped = false
            return
        }
        guard let full, full.state == .stopped, !full.steps.isEmpty else { return nil }
        let step = min(full.steps.filter { $0.state == .done }.count + 1, full.steps.count)
        words = "Stopped at step \(step) of \(full.steps.count)"
        spoken = words + ". Show the plan"
        isStopped = true
    }
}

extension AgentPlanFull {
    /// The step to have in view: the one it is at, else the first that is open.
    public var present: Int? {
        steps.firstIndex { $0.state == .now } ?? steps.firstIndex { $0.state == .open }
    }
}

extension DaemonClient {
    /// `GET /api/agents/{pane}/plan`. Ask only a daemon that lists `AgentPlan.feature`.
    public func agentPlan(paneID: String) async throws -> AgentPlanFull {
        let request = try filesRequest(encodedPath: DaemonClient.agentPath(paneID: paneID, suffix: "plan"), query: [])
        let (data, response) = try await perform(request)
        guard let http = response as? HTTPURLResponse else { throw DaemonError.malformed("no HTTP response") }
        guard (200 ..< 300).contains(http.statusCode) else {
            throw http.statusCode == 401 ? DaemonError.unauthorized(endpoint: endpoint.display) : DaemonError.rejected(status: http.statusCode, message: "")
        }
        guard let plan = try? DaemonClient.decoder.decode(AgentPlanFull.self, from: data) else { throw DaemonError.malformed("the plan did not decode") }
        return plan
    }
}
