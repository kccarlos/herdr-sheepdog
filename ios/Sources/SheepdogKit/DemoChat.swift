import Foundation

/// The offline demo's chats (`GET /api/agents/{pane}/chat`): one conversation written out, with steps
/// and a picture, and a short one for every other agent, made from what its card says.
enum DemoChat {
    private static let flow = AgentChatItem.Picture(ref: "demo-login-flow", name: "login-flow.png")

    static func picture(_ ref: String?) -> DemoDaemon.Response {
        guard ref == flow.ref else {
            let body = (try? JSONSerialization.data(withJSONObject: ["error": "That picture is no longer there.", "reason": "gone"])) ?? Data()
            return DemoDaemon.Response(status: 404, body: body)
        }
        return DemoDaemon.Response(status: 200, body: DemoImage.png("Path=/ so both pages see it"), contentType: "image/png")
    }

    /// The daemon's own rule: everything from a line on, or nothing new since `rev`.
    static func page(of agent: Agent, said: [String], start: Date, query: [URLQueryItem]) -> AgentChatPage {
        func value(_ name: String) -> String? { query.first { $0.name == name }?.value }
        let rev = "demo.\(agent.state.rawValue).\(said.count)"
        let all = items(of: agent, said: said, start: start)
        if let before = value("before").flatMap({ Int64($0) }) { return AgentChatPage(rev: rev, items: all.filter { $0.line < before }) }
        guard let from = value("from").flatMap({ Int64($0) }) else { return AgentChatPage(rev: rev, items: all) }
        if value("rev") == rev { return AgentChatPage(rev: rev, unchanged: true) }
        return AgentChatPage(rev: rev, items: all.filter { $0.line >= from })
    }

    /// The daemon's search: a line of the newest message that has the words.
    static func line(of agent: Agent, said: [String], start: Date, with search: AgentSearch) -> String? {
        for item in items(of: agent, said: said, start: start).reversed() where item.kind == .user || item.kind == .assistant {
            let text = AgentSearch.oneSpace(item.text ?? "")
            guard let found = text.range(of: search.words, options: .caseInsensitive) else { continue }
            let from = text.index(found.lowerBound, offsetBy: -20, limitedBy: text.startIndex) ?? text.startIndex
            return (from > text.startIndex ? "…" : "") + String(text[from...].prefix(120))
        }
        return nil
    }

    private static func items(of agent: Agent, said: [String], start: Date) -> [AgentChatItem] {
        var items = agent.paneID == DemoWorld.authPane ? login(agent, start: start) : short(agent, start: start)
        for (n, text) in said.enumerated() {
            let line = Int64(1_000 + n * 2)
            items.append(AgentChatItem(id: "\(line)", line: line, kind: .user, text: text))
            items.append(AgentChatItem(id: "\(line + 1)", line: line + 1, kind: .notice, text: "This is the demo: its agents are scripted, so nothing was sent."))
        }
        return items
    }

    private static func login(_ agent: Agent, start: Date) -> [AgentChatItem] {
        let diff = "-\thttp.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: \"/app\"})\n+\thttp.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: \"/\"})"
        let works = agent.state == .working
        var items: [AgentChatItem] = [
            AgentChatItem(id: "1", line: 1, kind: .user, at: start, text: agent.currentTask ?? agent.lastTask ?? "Fix the login redirect loop"),
            AgentChatItem(id: "2", line: 2, kind: .thinking, at: start, text: "The loop starts after a correct password, so the session is made and then not found. The cookie is the first suspect."),
            AgentChatItem(id: "3", line: 3, kind: .assistant, at: start, text: "I'll look at how the session cookie is set and read."),
            step(4, start, .init(name: "Read", what: .read, title: "internal/auth/token.go", output: "func setSession(w http.ResponseWriter, name, value string)")),
            step(5, start, .init(name: "Grep", what: .search, title: "SetCookie", output: "internal/auth/token.go:41\ninternal/web/api.go:88")),
            AgentChatItem(id: "6", line: 6, kind: .assistant, at: start,
                          text: "Found it. The cookie is set for `/app` only, so **/login never sees it** and sends you back. This is how it should go:\n\n![Login flow](docs/images/login-flow.png)",
                          images: [flow]),
            step(7, start, .init(name: "Edit", what: .edit, title: "internal/auth/token.go", input: diff)),
            step(8, start, .init(name: "Bash", what: .run, title: "go test ./internal/auth", input: "go test ./internal/auth",
                                 output: works ? nil : "ok  \tshop/internal/auth\t0.412s", state: works ? .running : .done)),
        ]
        if !works {
            let result = "The login redirect loop is fixed.\n\n- The cookie path is now `/`\n- A new test covers the redirect\n\n| Suite | Passed |\n|---|---|\n| auth | 42 |\n| web | 18 |"
            items.append(AgentChatItem(id: "9", line: 9, kind: .assistant, at: start, text: result))
        }
        return items
    }

    private static func short(_ agent: Agent, start: Date) -> [AgentChatItem] {
        var items: [AgentChatItem] = []
        if let task = agent.currentTask ?? agent.lastTask, !task.isEmpty {
            items.append(AgentChatItem(id: "1", line: 1, kind: .user, at: start, text: task))
        }
        if agent.state == .working {
            items.append(step(2, start, .init(name: "Read", what: .read, title: "README.md", state: .running)))
        } else if let text = agent.lastWorkerMessage?.lastAssistant ?? agent.lastResult?.detail, !text.isEmpty {
            items.append(AgentChatItem(id: "3", line: 3, kind: .assistant, at: start, text: text))
        }
        return items
    }

    private static func step(_ line: Int64, _ at: Date, _ tool: AgentChatItem.Tool) -> AgentChatItem {
        AgentChatItem(id: "\(line)", line: line, kind: .tool, at: at, tool: tool)
    }
}
