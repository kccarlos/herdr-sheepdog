import Foundation

/// A command to offer while "/" is typed to an agent. The computer has the list
/// (dev/reference/ws-contract.md "Slash commands"); what is not in it can be typed as before.
public struct AgentCommand: Decodable, Equatable, Sendable {
    /// The daemon feature behind the list.
    public static let feature = "slash-commands"

    /// With its "/".
    public var name: String
    public var about: String?
    /// Words offered after the name.
    public var args: [String]?
    /// The title under which the agent's ⋯ menu offers `args`; nil for a command it does not.
    public var menu: String?

    public init(name: String, about: String? = nil, args: [String]? = nil, menu: String? = nil) {
        self.menu = menu
        self.name = name
        self.about = about
        self.args = args
    }

    /// One line of the list.
    public struct Row: Equatable, Identifiable, Sendable {
        /// What a tap puts in the field.
        public let fill: String
        public let about: String?
        public var id: String { fill }
        public var title: String { fill.trimmed }

        public init(fill: String, about: String? = nil) {
            self.fill = fill
            self.about = about
        }
    }

    /// What to offer for the words in the field: the commands that begin with them, then the words of
    /// the one command that is there.
    public static func rows(for text: String, in commands: [AgentCommand]) -> [Row] {
        guard text.hasPrefix("/"), !text.contains(where: \.isNewline) else { return [] }
        let typed = text.lowercased()
        guard let space = typed.firstIndex(of: " ") else {
            return commands.filter { $0.name.lowercased().hasPrefix(typed) }.map { Row(fill: $0.name + " ", about: $0.about) }
        }
        guard let command = commands.first(where: { $0.name.lowercased() == typed[..<space] }) else { return [] }
        return (command.args ?? []).map { Row(fill: "\(command.name) \($0)") }.filter {
            let fill = $0.fill.lowercased()
            return fill.hasPrefix(typed) && fill != typed
        }
    }
}

extension DaemonClient {
    /// `GET /api/agents/{pane_id}/commands`.
    public func agentCommands(paneID: String) async throws -> [AgentCommand] {
        struct Reply: Decodable { var commands: [AgentCommand] }
        let request = try filesRequest(encodedPath: DaemonClient.agentPath(paneID: paneID, suffix: "commands"), query: [])
        let (data, response) = try await perform(request)
        guard let http = response as? HTTPURLResponse else { throw DaemonError.malformed("no HTTP response") }
        guard (200 ..< 300).contains(http.statusCode) else {
            throw http.statusCode == 401 ? DaemonError.unauthorized(endpoint: endpoint.display) : DaemonError.rejected(status: http.statusCode, message: "")
        }
        guard let reply = try? DaemonClient.decoder.decode(Reply.self, from: data) else { throw DaemonError.malformed("the commands did not decode") }
        return reply.commands
    }
}
