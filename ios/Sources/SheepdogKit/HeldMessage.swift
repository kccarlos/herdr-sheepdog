import Foundation

/// What the user wrote while an agent works, kept by the computer until the agent is done
/// (dev/reference/ws-contract.md "Held message").
public struct HeldMessage: Codable, Equatable, Sendable {
    /// The daemon feature behind it.
    public static let feature = "held-message"

    /// Another one each time words are added.
    public var id: String
    public var text: String
    /// When it goes, or why it does not, in the daemon's words.
    public var line: String

    public init(id: String, text: String, line: String) {
        self.id = id
        self.text = text
        self.line = line
    }
}

extension DaemonClient {
    /// `POST /api/agents/{pane_id}/held`. Words held before stay, and these come after them.
    public func holdMessage(paneID: String, text: String) async throws -> AgentInputReply {
        try await postHeld(AgentInputReply.self, paneID: paneID, suffix: "held", fields: ["text": text])
    }

    /// `POST /api/agents/{pane_id}/held/take`: drops the message, and gives its words back.
    public func takeHeldMessage(paneID: String, id: String) async throws -> String {
        struct Reply: Decodable { let text: String }
        return try await postHeld(Reply.self, paneID: paneID, suffix: "held/take", fields: ["id": id]).text
    }

    /// `POST /api/agents/{pane_id}/held/send`: the agent gets it now.
    public func sendHeldMessage(paneID: String, id: String) async throws -> AgentInputReply {
        try await postHeld(AgentInputReply.self, paneID: paneID, suffix: "held/send", fields: ["id": id])
    }

    private func postHeld<T: Decodable>(_ type: T.Type, paneID: String, suffix: String, fields: [String: String]) async throws -> T {
        let body = try JSONSerialization.data(withJSONObject: fields)
        let request = try request(encodedPath: DaemonClient.agentPath(paneID: paneID, suffix: suffix), method: "POST", body: body)
        let (data, response) = try await perform(request)
        return try decodeAgentReply(type, data: data, response: response, what: "the reply")
    }
}
