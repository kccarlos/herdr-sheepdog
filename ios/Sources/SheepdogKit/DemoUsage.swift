import Foundation

/// The demo's answers for the page Usage (`DemoBoard.usage`). Each opening shows other states: first
/// numbers, then little left, old numbers and "not known", then reading, "does not say" and a failure.
struct DemoUsage {
    /// How often the page was opened.
    private(set) var opened = 0

    /// Nothing answers this one: the page says "Reading…".
    func hangs(_ path: String) -> Bool { opened % 3 == 0 && opened > 0 && path == "/api/usage/claude" }

    /// Nil for any other route.
    mutating func answer(method: String, path: String, now: Date) -> [String: Any]? {
        if method == "GET", path == "/api/usage/kinds" {
            opened += 1
            return ["kinds": [["kind": "claude", "name": "Claude Code"], ["kind": "codex", "name": "Codex"], ["kind": "agy", "name": "Antigravity"]]]
        }
        guard method == "POST", path.hasPrefix("/api/usage/") else { return nil }
        func window(_ minutes: Int, _ left: Int, hours: Double, _ more: [String: Any] = [:]) -> [String: Any] {
            var all: [String: Any] = ["minutes": minutes, "left": left, "resets_at": RFC3339Date.string(from: now.addingTimeInterval(hours * 3600))]
            all.merge(more) { $1 }
            return all
        }
        let old: [String: Any] = ["as_of": RFC3339Date.string(from: now.addingTimeInterval(-3.2 * 3600))]
        switch (opened % 3, path.dropFirst("/api/usage/".count)) {
        case (1, "claude"):
            return ["windows": [window(300, 62, hours: 1.6), window(10080, 81, hours: 66), window(10080, 44, hours: 66, ["model": "Fable"])]]
        case (1, "codex"):
            return ["windows": [window(300, 90, hours: 2.5), window(10080, 37, hours: 53)]]
        case (1, "agy"):
            return ["windows": [window(300, 100, hours: 5, ["group": "Gemini"]), window(300, 71, hours: 1, ["group": "Claude and GPT"])]]
        case (2, "claude"):
            return ["windows": [window(300, 0, hours: 1.6), window(10080, 8, hours: 66)]]
        case (2, "codex"):
            return ["windows": [window(300, 9, hours: -2.8, old), window(10080, 37, hours: 53, old)]]
        case (0, "agy"):
            return ["windows": [[String: Any]](), "failed": true]
        default:
            return ["windows": [[String: Any]]()]
        }
    }
}
