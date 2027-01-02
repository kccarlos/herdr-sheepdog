@testable import SheepdogKit
import XCTest

/// The keys of the bar against the table the web page reads too (Terminal/agent-keys.json;
/// web/voice/keys.test.mjs also looks at the recordings it names).
final class AgentKeysTests: XCTestCase {
    private struct Shared: Decodable {
        struct Key: Decodable { var word, name, spoken: String; var bytes: [UInt8] }
        struct Front: Decodable { var key: String; var proved: String? }
        struct Row: Decodable { var agent, state: String; var front: [Front] }
        struct Case: Decodable { var kind: String?; var state: String; var asks: Bool?; var front: [String] }
        struct Bar: Decodable { var what: String; var front: [String]; var shell, typing: Bool?; var bar, words, keys: [String]? }
        struct Line: Decodable { var what: String; var screen: [String]; var empty: Bool? }
        var keys: [String: Key]
        var table: [Row]
        var fronts: [Case]
        var bars, large: [Bar]
        var lines: [Line]
    }

    private static let all: [FrontKey] = [.stop, .background, .tasks, .details, .rewind]
    private func shared() throws -> Shared {
        let url = try XCTUnwrap(Bundle(for: Self.self).url(forResource: "agent-keys", withExtension: "json"))
        return try JSONDecoder().decode(Shared.self, from: Data(contentsOf: url))
    }

    private func key(_ id: String) throws -> BarKey {
        if id == "esc" { return .plain(.esc) }
        return .front(try XCTUnwrap(Self.all.first { $0.id == id }, id))
    }

    func testTheTableIsTheOneOfTheWebPage() throws {
        let shared = try shared()
        XCTAssertEqual(Set(shared.keys.keys), Set(Self.all.map(\.id)))
        for key in Self.all {
            let want = try XCTUnwrap(shared.keys[key.id])
            XCTAssertEqual([key.word, key.name, key.spoken], [want.word, want.name, want.spoken])
            XCTAssertEqual(key.bytes, want.bytes, key.id)
        }
        XCTAssertEqual(AgentKeys.table.map { "\($0.agent) \($0.phase.rawValue)" }, shared.table.map { "\($0.agent) \($0.state)" })
        for (row, want) in zip(AgentKeys.table, shared.table) {
            XCTAssertEqual(row.keys.map(\.key.id), want.front.map(\.key), row.agent)
            XCTAssertEqual(row.keys.map(\.proved), want.front.map(\.proved), row.agent)
        }
        for it in shared.fronts {
            let state = try XCTUnwrap(Agent.State(rawValue: it.state))
            XCTAssertEqual(AgentKeys.front(kind: it.kind, state: state, asks: it.asks ?? false).map(\.id), it.front, "\(it.kind ?? "-") \(it.state)")
        }
    }

    func testTheBarInOneRowAndInTwo() throws {
        let shared = try shared()
        for it in shared.bars {
            let front = try it.front.map(key)
            XCTAssertEqual(AgentKeys.bar(front: front, shell: it.shell ?? false, typing: it.typing ?? false).map(\.id), it.bar, it.what)
        }
        for it in shared.large {
            let front = try it.front.map(key)
            let rows = AgentKeys.large(front: front, shell: it.shell ?? false, typing: it.typing ?? false)
            XCTAssertEqual(rows.words.map(\.id), it.words, it.what)
            XCTAssertEqual(rows.keys.map(\.id), it.keys, it.what)
        }
    }

    func testTheAgentsOwnLine() throws {
        for it in try shared().lines { XCTAssertEqual(AgentKeys.ownLineEmpty(it.screen), it.empty, it.what) }
    }

    func testWhatAnAgentWaitsFor() {
        var agent = Agent(paneID: "p", alias: "a", kind: "claude", state: .working)
        XCTAssertNil(AgentKeys.ask(agent, question: nil))
        XCTAssertNotEqual(AgentKeys.ask(agent, question: "1"), AgentKeys.ask(agent, question: "2"))
        agent.state = .unknown
        XCTAssertNotNil(AgentKeys.ask(agent, question: nil))
        agent.state = .blocked
        let first = AgentKeys.ask(agent, question: nil)
        XCTAssertNotNil(first)
        agent.lastBlock = Agent.Block(seenAt: Date(timeIntervalSince1970: 5))
        XCTAssertNotEqual(AgentKeys.ask(agent, question: nil), first, "another screen")
    }
}
