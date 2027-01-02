import Foundation

// What stands on the key bar under an agent's terminal: in front what this agent can do now, then
// the keys that are always there. The web page has the same (web/voice/keys.js); the tests of both
// read one table, agent-keys.json.

/// A key with a word: what it does in this agent, over the key it is.
public struct FrontKey: Hashable, Sendable, Identifiable {
    public let id: String
    public let word: String
    /// The key's own name, under the word.
    public let name: String
    public let key: TermKey
    public var times = 1
    /// What VoiceOver says.
    public let spoken: String

    public var bytes: [UInt8] { Array(repeatElement(key.bytes, count: times).joined()) }

    public static let stop = FrontKey(id: "stop", word: "Stop", name: "esc", key: .esc, spoken: "Stop, escape")
    public static let background = FrontKey(id: "background", word: "Background", name: "⌃B", key: .ctrl("b"), spoken: "Background, Control B")
    public static let tasks = FrontKey(id: "tasks", word: "Tasks", name: "⌃T", key: .ctrl("t"), spoken: "Tasks, Control T")
    public static let details = FrontKey(id: "details", word: "Details", name: "⌃O", key: .ctrl("o"), spoken: "Details, Control O")
    public static let rewind = FrontKey(id: "rewind", word: "Rewind", name: "esc esc", key: .esc, times: 2, spoken: "Rewind, escape twice")
}

/// A key of the bar.
public enum BarKey: Hashable, Sendable, Identifiable {
    case front(FrontKey)
    case plain(TermKey)
    /// Control, for what is typed.
    case ctrl

    public var id: String {
        switch self {
        case let .front(key): return key.id
        case let .plain(key): return key.name
        case .ctrl: return "ctrl"
        }
    }

    /// Esc, whatever it is called: the one key that always goes.
    public var isEsc: Bool { self == .plain(.esc) || self == .front(.stop) }
}

public extension TermKey {
    /// The name in an identifier: the daemon's where it has one.
    var name: String { allowListed?.rawValue ?? label }
    /// Held, it goes out again and again.
    var repeats: Bool { [.up, .down, .left, .right, .backspace].contains(self) }
}

public enum AgentKeys {
    public enum Phase: String, Sendable { case works, waits }

    /// `proved`: the version of the agent the key was tried in (testdata/herdr/claude-keys). Nil: not
    /// tried, and not shown. Esc is today's key and needs none.
    struct Entry {
        let key: BarKey
        let proved: String?
        var isShown: Bool { proved != nil || key == .plain(.esc) }
    }

    struct Row {
        let agent: String
        let phase: Phase
        let keys: [Entry]
    }

    static let table: [Row] = [
        Row(agent: "claude", phase: .works, keys: [
            Entry(key: .front(.stop), proved: "2.1.358"),
            Entry(key: .front(.background), proved: "2.1.358"),
            Entry(key: .front(.tasks), proved: "2.1.358"),
        ]),
        Row(agent: "claude", phase: .waits, keys: [
            Entry(key: .front(.details), proved: "2.1.358"),
            Entry(key: .plain(.esc), proved: nil),
            Entry(key: .front(.rewind), proved: "2.1.358"),
        ]),
        Row(agent: "codex", phase: .works, keys: [Entry(key: .front(.stop), proved: "0.154.0")]),
        Row(agent: "agy", phase: .works, keys: [Entry(key: .front(.details), proved: nil)]),
        Row(agent: "agy", phase: .waits, keys: [Entry(key: .front(.details), proved: "1.6.4")]),
    ]

    static func phase(_ state: Agent.State) -> Phase? {
        switch state {
        case .working: return .works
        case .idle, .done: return .waits
        default: return nil
        }
    }

    /// The front keys of an agent in this state; none at a question.
    public static func front(kind: String?, state: Agent.State, asks: Bool = false) -> [BarKey] {
        guard !asks, let phase = phase(state) else { return [] }
        return table.first { $0.agent == kind && $0.phase == phase }?.keys.filter(\.isShown).map(\.key) ?? []
    }

    /// The bar in one row: the front keys, then today's. In typing mode Control stands after ↓ and the
    /// words make place for it.
    public static func bar(front: [BarKey], shell: Bool = false, typing: Bool = false) -> [BarKey] {
        let front = typing ? [] : front
        var keys = front
        if !front.contains(where: \.isEsc) { keys.append(.plain(.esc)) }
        keys += [.plain(.tab), .plain(.up), .plain(.down)]
        if typing { keys.append(.ctrl) } else if shell { keys.append(.plain(.ctrl("c"))) }
        return keys + [.plain(.enter)]
    }

    /// The bar at the largest text: always two rows, so the terminal keeps its size. Typing, Control
    /// has the place of Return, which the keyboard has too.
    public static func large(front: [BarKey], shell: Bool = false, typing: Bool = false) -> (words: [BarKey], keys: [BarKey]) {
        let last: BarKey = typing ? .ctrl : .plain(.enter)
        var keys: [BarKey] = [.plain(.tab), .plain(.up), .plain(.down)]
        guard !front.isEmpty else {
            if shell, !typing { keys.append(.plain(.ctrl("c"))) }
            return ([.plain(.esc), last], keys)
        }
        return (front.contains(where: \.isEsc) ? front : front + [.plain(.esc)], keys + [last])
    }

    /// What the agent waits for at a screen of its own: a question, a menu, or a state nobody knows.
    /// Nil is nothing; another question is another string.
    public static func ask(_ agent: Agent, question: String?) -> String? {
        if let question { return "question " + question }
        if agent.shownState == .blocked { return "blocked \(agent.lastBlock?.seenAt?.timeIntervalSince1970 ?? 0)" }
        return phase(agent.state) == nil ? "unknown" : nil
    }

    /// Whether Claude Code's own line is empty; nil when the screen does not say. Esc twice would take
    /// the words in it.
    public static func ownLineEmpty(_ lines: [String]) -> Bool? {
        guard let at = lines.lastIndex(where: { $0.hasPrefix("❯") }), at > 0, isRule(lines[at - 1]) else { return nil }
        if lines[at].dropFirst().contains(where: { !$0.isWhitespace }) { return false }
        return at + 1 < lines.count && isRule(lines[at + 1]) ? true : nil
    }

    private static func isRule(_ line: String) -> Bool { line.hasPrefix("───") }
}
