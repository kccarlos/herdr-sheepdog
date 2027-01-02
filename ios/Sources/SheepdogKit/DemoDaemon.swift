import Foundation

/// The offline demo's wall clock. Normally the real one (offset 0); the debug
/// launch argument `-sheepdogDemoClock 09:38` shifts it so the App Store
/// screenshots' timestamps agree with their 9:41 status bar. Only
/// `DebugLaunch` ever sets the offset, so a release build is unchanged.
public enum DemoClock {
    nonisolated(unsafe) public static var offset: TimeInterval = 0
    public static func now() -> Date { Date().addingTimeInterval(offset) }
    public static func shifted(_ date: Date) -> Date { date.addingTimeInterval(offset) }
}

/// The offline demo's daemon: `DemoWorld` behind the same HTTP routes and
/// shapes the real daemon serves, inside the app. `DaemonClient` reaches it
/// through `DemoURLProtocol` on a `URLSession` that never opens a socket,
/// so the app's own code paths (state, conversation, `/events`, approvals,
/// the agent window, typed questions) run unchanged and nothing goes on
/// the network.
///
/// There is no `/ws` here: in the demo the app speaks the voice's lines
/// itself, on the device (`onLines`).
public final class DemoDaemon: @unchecked Sendable {
    /// The made-up address the demo's client points at. `.invalid` can
    /// never resolve, so a request that escaped the protocol would fail
    /// instead of reaching anything.
    public static let host = "demo.sheepdog.invalid"
    public static let endpoint = DaemonEndpoint(host: host, port: 7777)

    /// The daemon `DemoURLProtocol` serves. Set by `start()`.
    public internal(set) static var current: DemoDaemon?

    /// New lines for the voice, on the main queue.
    public var onLines: (([DemoWorld.Line]) -> Void)?
    /// New cards for the screen, on the main queue (the demo's `/ws`
    /// `card` messages).
    public var onCards: (([ScreenCard]) -> Void)?
    /// What `/api/state` reports as `update`: nil, as a demo daemon has
    /// no release to compare with, unless a recording sets one
    /// (`-sheepdogDemoUpdate`).
    public var update: UpdateInfo?
    /// A recording (`-sheepdogDemoRecording`): a prompt sent to an agent is
    /// answered as a daemon answers it ("Sent to claude-auth."), not with
    /// "This is the demo".
    public var recording = false

    /// A state for a board (`-sheepdogDemoBoard`); nil is the script alone.
    public var board: DemoBoard? {
        didSet {
            if board == .keys { lock.withLock { world.seedKeys() } }
            if board == .running { lock.withLock { world.seedRunning() } }
        }
    }

    private var usage = DemoUsage()
    /// The second in which the board `calm` has changed last.
    private var changed = -1

    private let lock = NSLock()
    private var world: DemoWorld
    private var spaces = DemoSpaces()
    private var folders = DemoFolders()
    private let clock: () -> Date
    private var timer: DispatchSourceTimer?
    private let queue = DispatchQueue(label: "sheepdog.demo")
    /// What was sent to each agent: its chat shows it.
    private var said: [String: [String]] = [:]
    private var streams: [ObjectIdentifier: (since: UInt64, send: (Data) -> Void)] = [:]
    private var streamEnds: [ObjectIdentifier: () -> Void] = [:]

    public init(clock: @escaping () -> Date = Date.init) {
        self.clock = clock
        world = DemoWorld(now: clock())
    }

    /// `DemoWorld.longQuestion`; set before `start()`.
    public var longQuestion: Bool {
        get { lock.withLock { world.longQuestion } }
        set { lock.withLock { world.longQuestion = newValue } }
    }

    /// The fixed attention list (`-sheepdogDemoAttention`); set before
    /// `start()`. See `DemoWorld.seedAttention`.
    public func seedAttention() {
        lock.withLock { world.seedAttention() }
    }

    /// A `URLSession` whose every request is answered by this daemon.
    public static func session() -> URLSession {
        let config = URLSessionConfiguration.ephemeral
        config.protocolClasses = [DemoURLProtocol.self]
        config.timeoutIntervalForRequest = 3600
        return URLSession(configuration: config)
    }

    /// Makes this the served daemon and starts the script's clock.
    public func start() {
        Self.current = self
        let timer = DispatchSource.makeTimerSource(queue: queue)
        timer.schedule(deadline: .now() + 0.5, repeating: 0.5)
        timer.setEventHandler { [weak self] in self?.tick() }
        timer.resume()
        self.timer = timer
        // The greeting.
        queue.async { [weak self] in self?.flushLines() }
    }

    public func stop() {
        timer?.cancel()
        timer = nil
        if Self.current === self { Self.current = nil }
        lock.lock()
        streams.removeAll()
        lock.unlock()
    }

    /// The agents of the script now.
    public var agents: [Agent] { lock.withLock { world.agents } }

    /// As a computer that cannot be reached (`board`), from now on or no longer. What is open ends.
    public func setReachable(_ reachable: Bool) {
        lock.lock()
        board = reachable ? nil : .offline
        let ends = reachable ? [] : Array(streamEnds.values)
        if !reachable { streams.removeAll(); streamEnds.removeAll() }
        lock.unlock()
        for end in ends { end() }
    }

    /// Runs whatever the script has due and tells the streams and the voice.
    func tick() {
        lock.lock()
        world.advance(to: clock())
        let second = Int(clock().timeIntervalSince(world.start))
        if board == .calm, second != changed {
            changed = second
            world.changeAll(second: second)
        }
        lock.unlock()
        publish()
    }

    private func publish() {
        lock.lock()
        let events = world.events
        var sends: [(Data) -> Void] = []
        var payloads: [Data] = []
        for (key, stream) in streams {
            let fresh = events.filter { $0.seq > stream.since }
            guard let last = fresh.last else { continue }
            streams[key] = (last.seq, stream.send)
            sends.append(stream.send)
            payloads.append(Data(fresh.map(Self.sseFrame).joined().utf8))
        }
        lock.unlock()
        for (send, data) in zip(sends, payloads) { send(data) }
        flushLines()
    }

    /// A request that is never answered, for a board that shows a page while it reads.
    func hangs(_ url: URL) -> Bool { lock.withLock { board == .usage && usage.hangs(url.path) } }

    private func flushLines() {
        lock.lock()
        let lines = world.takeLines()
        lock.unlock()
        guard !lines.isEmpty else { return }
        DispatchQueue.main.async { [weak self] in self?.onLines?(lines) }
    }

    /// An agent's scripted screen, for the demo's live window
    /// (`DemoTermTransport`).
    public func agentScreen(paneID: String) -> AgentScreen? {
        lock.lock()
        defer { lock.unlock() }
        world.advance(to: clock())
        return world.screen(paneID: paneID)
    }

    // MARK: - Routes

    struct Response {
        var status: Int
        var body: Data
        var contentType = "application/json"
    }

    func respond(to request: URLRequest) -> Response {
        let url = request.url
        let path = url.map { URLComponents(url: $0, resolvingAgainstBaseURL: false)?.percentEncodedPath ?? $0.path } ?? ""
        let method = request.httpMethod ?? "GET"
        let body = request.httpBody ?? request.httpBodyStream.map(Self.read) ?? Data()
        let object = (try? JSONSerialization.jsonObject(with: body)) as? [String: Any] ?? [:]

        lock.lock()
        defer { lock.unlock() }
        world.advance(to: clock())

        if board == .usage, let answer = usage.answer(method: method, path: path, now: clock()) { return json(answer) }
        switch (method, path) {
        case ("GET", "/api/hello"):
            return json([
                "name": "sheepdog", "version": "demo", "voice_name": "Sheepdog", "auth": "none", "ws": "/ws",
                "audio": ["in_hz": 16000, "out_hz": 24000, "format": "pcm16le mono"],
                "features": [AgentChat.feature, AgentSearch.feature] + (board == .usage ? [AgentAction.usagePageFeature] : [])
                    + (board == .running ? [RunningCounts.feature] : []),
            ])
        case ("GET", "/api/state"):
            var state = world.state(mutes: spaces.mutes)
            state.update = update
            return encoded(state)
        case ("GET", "/api/conversation"):
            return encoded(ConversationPage(items: world.history.items, nextBefore: nil))
        case ("GET", "/api/events"):
            let list = "[" + world.events.map(Self.eventJSON).joined(separator: ",") + "]"
            return Response(status: 200, body: Data(list.utf8))
        case ("GET", "/api/settings"), ("PUT", "/api/settings"):
            return json(["chattiness": "chatty", "levels": ["quiet", "normal", "chatty"]])
        case ("POST", "/api/pending/answer"):
            let id = object["id"] as? String ?? ""
            let option = object["option"] as? Int ?? 0
            do {
                let spoken = try world.answer(pendingID: id, option: option)
                DispatchQueue.global().async { [weak self] in self?.publish() }
                DispatchQueue.main.async { [weak self] in self?.onLines?([DemoWorld.Line(text: spoken, urgency: "answer")]) }
                return json(["spoken": spoken])
            } catch {
                return json(["error": "that question is no longer open"], status: 409)
            }
        case ("POST", "/api/utterance"), ("POST", "/api/turn"):
            let text = (object["text"] as? String ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
            guard !text.isEmpty else { return json(["error": "empty text"], status: 400) }
            let reply = world.ask(text)
            let cards = world.takeCards()
            if !cards.isEmpty {
                // Before the reply reaches the app, as the daemon's `/ws`
                // card comes before its history item.
                DispatchQueue.main.async { [weak self] in self?.onCards?(cards) }
            }
            DispatchQueue.global().async { [weak self] in self?.publish() }
            if path == "/api/turn" {
                // A typed turn is answered in text, not through the demo's
                // on-device voice.
                let turnID = world.events.last.map { "demo-turn-\($0.seq)" } ?? "demo-turn"
                return json(["reply": reply, "turn_id": turnID, "acted": false])
            }
            DispatchQueue.main.async { [weak self] in self?.onLines?([DemoWorld.Line(text: reply, urgency: "answer")]) }
            return json(["via": "typed", "tool": "demo", "spoken": reply])
        case ("GET", "/api/spaces"):
            return json(spaces.view(agents: world.agents))
        case ("POST", "/api/agents/search"):
            let search = AgentSearch(object["q"] as? String ?? "")
            return json(["hits": world.agents.compactMap { agent in
                DemoChat.line(of: agent, said: said[agent.paneID] ?? [], start: world.start, with: search).map { ["pane_id": agent.paneID, "text": $0] }
            }])
        case ("POST", "/api/agents"):
            // The failure states, on demand: a worktree in the folder that
            // is not a repository, the branch "main", or a first prompt
            // with "fail" in it (a start that timed out, its pane open).
            let worktree = (object["worktree"] as? [String: Any])?["branch"] as? String
            if worktree != nil, (object["dir"] as? String)?.hasSuffix("/notes") == true {
                return json(["error": "notes is not in a git repository", "reason": "not_git"], status: 400)
            }
            if worktree == "main" {
                return json(["error": "the branch main is already checked out", "reason": "branch_exists"], status: 400)
            }
            if (object["text"] as? String)?.lowercased().contains("fail") == true {
                return json(["error": "herdr never saw the agent running", "reason": "timeout", "pane_id": DemoWorld.authPane], status: 502)
            }
            // Anything else starts a scripted agent, in the space it was
            // asked for (or the folder's name).
            let workspace = (object["space"] as? String).flatMap { id in spaces.spaces.first { $0.id == id }?.name }
                ?? (object["dir"] as? String).map { ($0 as NSString).lastPathComponent } ?? "shop"
            let started = world.startAgent(kind: object["kind"] as? String ?? "claude", workspace: workspace, text: object["text"] as? String)
            return json(["ok": true, "pane_id": started.paneID, "spoken": started.spoken])
        default:
            if let reply = filesRoute(method: method, path: path, url: url) { return reply }
            let folderQuery = url.flatMap { URLComponents(url: $0, resolvingAgainstBaseURL: false)?.queryItems?.first { $0.name == "path" }?.value }
            if let reply = folders.handle(method: method, path: path, query: folderQuery, body: object) {
                return json(reply.body, status: reply.status)
            }
            // A folder chosen in the picker becomes a free folder New space can use.
            if method == "POST", path == "/api/spaces", let dir = object["dir"] as? String, folders.exists(dir), dir != DemoFolders.root {
                spaces.adopt(path: dir, git: folders.isRepo(dir))
            }
            let busy = world.agents.contains { $0.state == .working || $0.state == .blocked }
            if let reply = spaces.handle(method: method, path: path, body: object, busy: busy) {
                // Like the real daemon, tell the streams a mute changed, so
                // the phone fetches the state again.
                let parts = path.split(separator: "/")
                if method == "POST", reply.status == 200, parts.count == 4, parts[3] == "mute",
                   let space = spaces.spaces.first(where: { $0.id == String(parts[2]) }) {
                    world.spaceMuted(name: space.name, path: space.path, muted: space.muted)
                    DispatchQueue.global().async { [weak self] in self?.publish() }
                }
                return json(reply.body, status: reply.status)
            }
            if path.hasPrefix("/api/shells/"), path.hasSuffix("/close"), method == "POST" {
                return json(["ok": true])
            }
            if path.hasPrefix("/api/agents/"), method == "POST",
               let last = path.split(separator: "/").last, ["seen", "pin"].contains(String(last)) {
                let parts = path.dropFirst("/api/agents/".count).split(separator: "/")
                let pane = parts.first.flatMap { String($0).removingPercentEncoding } ?? ""
                let found: Bool
                if last == "pin" {
                    guard let pinned = object["pinned"] as? Bool else { return json(["error": "pinned must be a boolean"], status: 400) }
                    found = world.setPinned(pane: pane, pinned)
                } else {
                    let turn = object["turn"] as? Int
                    let unread = object["unread"] as? Bool == true
                    guard (turn != nil) != unread else { return json(["error": "send exactly one of turn and unread"], status: 400) }
                    found = world.markSeen(pane: pane, turn: turn, unread: unread)
                }
                guard found else { return json(["error": "no such agent"], status: 404) }
                DispatchQueue.global().async { [weak self] in self?.publish() }
                return json(["ok": true])
            }
            if path.hasPrefix("/api/agents/"), path.hasSuffix("/code-state"), method == "POST" { return json(["ok": true]) }
            if path.hasPrefix("/api/agents/"), method == "POST",
               let last = path.split(separator: "/").last, ["rename", "interrupt", "close"].contains(String(last)) {
                return json(["ok": true, "spoken": "This is the demo: its agents are scripted, so nothing changed."])
            }
            if path.hasPrefix("/api/agents/") {
                let parts = path.dropFirst("/api/agents/".count).split(separator: "/")
                let pane = parts.first.flatMap { String($0).removingPercentEncoding } ?? ""
                if parts.last == "screen", let screen = world.screen(paneID: pane) {
                    return encoded(screen)
                }
                if parts.last == "running", method == "GET" { return encoded(["items": DemoRunning.items(pane, start: world.start)]) }
                if parts.last == "message", let text = world.agents.first(where: { $0.paneID == pane })?.lastWorkerMessage?.lastAssistant {
                    return json(["text": text])
                }
                if parts.count >= 2, parts[1] == "chat", method == "GET", let agent = world.agents.first(where: { $0.paneID == pane }) {
                    let query = url.flatMap { URLComponents(url: $0, resolvingAgainstBaseURL: false)?.queryItems } ?? []
                    if parts.last == "image" {
                        return DemoChat.picture(query.first { $0.name == "ref" }?.value)
                    }
                    return encoded(DemoChat.page(of: agent, said: said[pane] ?? [], start: world.start, query: query))
                }
                if parts.last == "input", method == "POST" {
                    if let text = object["text"] as? String { said[pane, default: []].append(text) }
                    if recording, object["text"] != nil, let alias = world.agents.first(where: { $0.paneID == pane })?.alias {
                        return json(["ok": true, "kind": "prompt", "spoken": "Sent to \(alias)."])
                    }
                    return json(["ok": true, "kind": "prompt", "spoken": "This is the demo: its agents are scripted, so nothing was sent."])
                }
                if world.screen(paneID: pane) != nil, parts.count >= 2, parts[1] == "changes" || parts[1] == "attachments" {
                    return demoPhase4(parts: parts.map(String.init), method: method, body: body)
                }
                return json(["error": "no such agent"], status: 404)
            }
            return json(["error": "not in the demo"], status: 404)
        }
    }

    /// `GET /api/agents/{pane}/files…` and `/api/spaces/{id}/files…` (the
    /// file browser): the demo's folder for the scripted agents and the
    /// "shop" space, a small one for any other. Called with the lock held.
    private func filesRoute(method: String, path: String, url: URL?) -> Response? {
        let parts = path.split(separator: "/").map { String($0).removingPercentEncoding ?? String($0) }
        guard parts.count >= 4, parts[0] == "api", parts[1] == "agents" || parts[1] == "spaces", parts[3] == "files" else { return nil }
        guard method == "GET" else { return json(["error": "method not allowed"], status: 405) }
        let id = parts[2]
        let folder: String
        if parts[1] == "agents" {
            guard let agent = world.agents.first(where: { $0.paneID == id }) else {
                return json(["error": "not a tracked agent", "reason": "no_agent"], status: 404)
            }
            folder = agent.workspaceLabel ?? "shop"
        } else {
            guard let space = spaces.spaces.first(where: { $0.id == id }) else {
                return json(["error": "no such space", "reason": "no_space"], status: 404)
            }
            folder = (space.path as NSString).lastPathComponent
        }
        let items = url.flatMap { URLComponents(url: $0, resolvingAgainstBaseURL: false)?.queryItems } ?? []
        func item(_ name: String) -> String? { items.first { $0.name == name }?.value }
        let isRead = parts.count > 4
        return DemoFiles.respond(
            nodes: folder == "shop" ? DemoFiles.shop : DemoFiles.small, rootName: folder,
            path: isRead ? parts[4...].joined(separator: "/") : item("path") ?? "", isRead: isRead,
            query: item("q"), raw: item("raw") == "1", now: clock()
        )
    }

    /// `/events`: what happened after `since`, then held open; later
    /// events are pushed as the script runs.
    func openStream(since: UInt64, id: ObjectIdentifier, end: @escaping () -> Void = {}, send: @escaping (Data) -> Void) -> Data {
        lock.lock()
        world.advance(to: clock())
        let backlog = world.events.filter { $0.seq > since }
        streams[id] = (backlog.last?.seq ?? max(since, world.events.last?.seq ?? 0), send)
        streamEnds[id] = end
        lock.unlock()
        return Data((": demo\n\n" + backlog.map(Self.sseFrame).joined()).utf8)
    }

    func closeStream(id: ObjectIdentifier) {
        lock.lock()
        streams[id] = nil
        streamEnds[id] = nil
        lock.unlock()
    }

    // MARK: - Encoding

    func json(_ object: [String: Any], status: Int = 200) -> Response {
        Response(status: status, body: (try? JSONSerialization.data(withJSONObject: object)) ?? Data())
    }

    func encoded<T: Encodable>(_ value: T) -> Response {
        Response(status: 200, body: (try? Self.encoder.encode(value)) ?? Data())
    }

    static let encoder: JSONEncoder = {
        let e = JSONEncoder()
        e.dateEncodingStrategy = .custom { date, encoder in
            var c = encoder.singleValueContainer()
            try c.encode(RFC3339Date.string(from: date))
        }
        return e
    }()

    static func eventJSON(_ event: DaemonEvent) -> String {
        var object: [String: JSONValue] = [
            "id": .number(Double(event.seq)),
            "source": .string(event.source),
            "type": .string(event.type),
            "payload": .object(event.payload),
        ]
        if let ts = event.ts { object["ts"] = .string(RFC3339Date.string(from: ts)) }
        if let pane = event.paneID { object["pane_id"] = .string(pane) }
        let data = (try? encoder.encode(object)) ?? Data("{}".utf8)
        return String(decoding: data, as: UTF8.self)
    }

    static func sseFrame(_ event: DaemonEvent) -> String {
        "id: \(event.seq)\nevent: log\ndata: \(eventJSON(event))\n\n"
    }

    private static func read(_ stream: InputStream) -> Data {
        stream.open()
        defer { stream.close() }
        var data = Data()
        var buffer = [UInt8](repeating: 0, count: 4096)
        while stream.hasBytesAvailable {
            let n = stream.read(&buffer, maxLength: buffer.count)
            guard n > 0 else { break }
            data.append(buffer, count: n)
        }
        return data
    }
}

/// Answers every request of `DemoDaemon.session()` from `DemoDaemon.current`.
public final class DemoURLProtocol: URLProtocol {
    override public class func canInit(with request: URLRequest) -> Bool {
        request.url?.host == DemoDaemon.host
    }

    override public class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override public func startLoading() {
        guard let url = request.url, let daemon = DemoDaemon.current, daemon.board != .offline else {
            client?.urlProtocol(self, didFailWithError: URLError(.cannotConnectToHost))
            return
        }
        if url.path == "/events" {
            let since = request.value(forHTTPHeaderField: "Last-Event-ID").flatMap(UInt64.init)
                ?? URLComponents(url: url, resolvingAgainstBaseURL: false)?.queryItems?.first { $0.name == "since" }?.value.flatMap(UInt64.init)
                ?? 0
            let response = HTTPURLResponse(url: url, statusCode: 200, httpVersion: "HTTP/1.1", headerFields: ["Content-Type": "text/event-stream"])!
            client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
            let first = daemon.openStream(since: since, id: ObjectIdentifier(self), end: { [weak self] in
                guard let self else { return }
                self.client?.urlProtocol(self, didFailWithError: URLError(.networkConnectionLost))
            }) { [weak self] data in
                guard let self else { return }
                self.client?.urlProtocol(self, didLoad: data)
            }
            client?.urlProtocol(self, didLoad: first)
            return
        }
        if daemon.hangs(url) { return }
        let answer = daemon.respond(to: request)
        let response = HTTPURLResponse(url: url, statusCode: answer.status, httpVersion: "HTTP/1.1", headerFields: ["Content-Type": answer.contentType])!
        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: answer.body)
        client?.urlProtocolDidFinishLoading(self)
    }

    override public func stopLoading() {
        DemoDaemon.current?.closeStream(id: ObjectIdentifier(self))
    }
}
