import XCTest
@testable import SheepdogKit

final class DaemonEndpointTests: XCTestCase {
    func testParsesWhatSomeoneActuallyTypes() {
        XCTAssertEqual(DaemonEndpoint(text: "192.168.1.20:7777")?.display, "192.168.1.20:7777")
        XCTAssertEqual(DaemonEndpoint(text: "http://mac.local:7799")?.display, "mac.local:7799")
        XCTAssertEqual(DaemonEndpoint(text: "  mac.local  ")?.display, "mac.local:7777")
        XCTAssertEqual(DaemonEndpoint(text: "http://100.101.102.103:7777/voice")?.display, "100.101.102.103:7777")
        XCTAssertEqual(DaemonEndpoint(text: "[fd7a::1]:7777")?.display, "fd7a::1:7777")
    }

    func testRejectsNonsense() {
        XCTAssertNil(DaemonEndpoint(text: ""))
        XCTAssertNil(DaemonEndpoint(text: "   "))
        XCTAssertNil(DaemonEndpoint(text: "http://"))
        XCTAssertNil(DaemonEndpoint(text: "host:99999"))
    }

    func testBuildsTheURLsTheContractNames() {
        let endpoint = DaemonEndpoint(text: "127.0.0.1:7799")!
        XCTAssertEqual(endpoint.url(path: "/api/hello")?.absoluteString, "http://127.0.0.1:7799/api/hello")
        XCTAssertEqual(endpoint.webSocketURL?.absoluteString, "ws://127.0.0.1:7799/ws")
        XCTAssertEqual(
            endpoint.url(path: "/events", query: [URLQueryItem(name: "since", value: "12")])?.absoluteString,
            "http://127.0.0.1:7799/events?since=12"
        )
    }

    func testAnIPv6LiteralIsBracketedInTheURL() {
        let endpoint = DaemonEndpoint(text: "[fd7a::1]:7777", secure: true)!
        XCTAssertEqual(endpoint.webSocketURL?.absoluteString, "wss://[fd7a::1]:7777/ws")
        XCTAssertEqual(DaemonEndpoint(text: "[::1]:7799")!.webSocketURL?.absoluteString, "ws://[::1]:7799/ws")
    }

    // ATS is off (it cannot express a pin), so the app itself refuses plain
    // HTTP to anything but this device.
    func testPlainHTTPGoesToLoopbackOnly() {
        for host in ["127.0.0.1", "127.1.2.3", "localhost", "LocalHost", "localhost.", "::1", "[::1]", "0:0:0:0:0:0:0:1"] {
            XCTAssertTrue(DaemonEndpoint.isLoopback(host), host)
            let endpoint = DaemonEndpoint(host: host, port: 7799)
            XCTAssertTrue(endpoint.allowsConnection, host)
            XCTAssertEqual(endpoint.url(path: "/api/hello")?.scheme, "http", host)
        }
        for host in ["192.168.1.20", "100.64.0.2", "10.0.0.1", "mac.local", "mac.example.ts.net", "fd7a::1",
                     "128.0.0.1", "127.0.0.1.nip.io", "localhost.example", "::ffff:127.0.0.1", "0.0.0.0", "::", ""] {
            XCTAssertFalse(DaemonEndpoint.isLoopback(host), host)
            let plain = DaemonEndpoint(host: host, port: 7777)
            XCTAssertFalse(plain.allowsConnection, host)
            XCTAssertNil(plain.url(path: "/api/hello"), host)
            XCTAssertNil(plain.url(percentEncodedPath: "/api/panes/a%2Fb"), host)
            XCTAssertNil(plain.webSocketURL, host)
            // The same address is fine once it is the paired computer (pinned TLS).
            let paired = DaemonEndpoint(host: host.isEmpty ? "mac.local" : host, port: 7777, secure: true)
            XCTAssertEqual(paired.url(path: "/api/hello")?.scheme, "https", host)
            XCTAssertEqual(paired.webSocketURL?.scheme, "wss", host)
        }
    }

    func testTheOfflineDemoNeverLeavesTheApp() {
        XCTAssertTrue(DemoDaemon.endpoint.allowsConnection)
        XCTAssertFalse(DaemonEndpoint(host: "demo.sheepdog.invalid.example.com").allowsConnection)
    }

    func testTheClientRefusesAPlainRemoteAddress() {
        let client = DaemonClient(endpoint: DaemonEndpoint(text: "http://192.168.1.20:7777")!)
        for build in [{ try client.request(path: "/api/state") }, { try client.eventsRequest(since: 0) }] {
            XCTAssertThrowsError(try build()) { error in
                XCTAssertEqual(error as? DaemonError, .pairing(.notPaired))
            }
        }
    }

    func testThePairedComputerIsTLS() {
        let endpoint = DaemonEndpoint(text: "sheepdog.example:443", secure: true)!
        XCTAssertTrue(endpoint.secure)
        XCTAssertEqual(endpoint.webSocketURL?.absoluteString, "wss://sheepdog.example:443/ws")
    }

    func testTheTicketGoesOnEveryRequestToThePairedComputer() throws {
        let credentials = DeviceCredentials(daemonID: "d", secrets: InMemorySecretStore())
        credentials.adopt(SessionTicket(ticket: "abc", expires: Date().addingTimeInterval(3600)))
        let endpoint = DaemonEndpoint(text: "192.168.1.20:7777", secure: true, credentials: credentials)!
        let client = DaemonClient(endpoint: endpoint)
        for request in [try client.request(path: "/api/state"), try client.eventsRequest(since: 0)] {
            XCTAssertEqual(request.value(forHTTPHeaderField: "Authorization"), "Bearer sds_abc")
            XCTAssertEqual(request.url?.scheme, "https")
            // Never in the query string: a header is readable and a URL is logged.
            XCTAssertFalse(request.url!.absoluteString.contains("abc"))
        }
        var upgrade = URLRequest(url: endpoint.webSocketURL!)
        endpoint.authorize(&upgrade)
        XCTAssertEqual(upgrade.value(forHTTPHeaderField: "Authorization"), "Bearer sds_abc")
        XCTAssertEqual(upgrade.url?.scheme, "wss")
        // An expired ticket is not sent.
        credentials.adopt(SessionTicket(ticket: "old", expires: Date().addingTimeInterval(-1)))
        XCTAssertNil(try client.request(path: "/api/state").value(forHTTPHeaderField: "Authorization"))
    }

    func testNoTokenMeansNoHeaderAtAll() throws {
        let client = DaemonClient(endpoint: DaemonEndpoint(text: "127.0.0.1:7799")!)
        XCTAssertNil(try client.request(path: "/api/hello").value(forHTTPHeaderField: "Authorization"))
    }
}

final class DaemonModelTests: XCTestCase {
    private enum Wordless: Error { case one }

    /// Catches "(SheepdogKit.DaemonError error 0.)" on a card: the name of a type instead of words.
    func testNoErrorShowsTheNameOfItsType() {
        let away = DaemonError.unreachable(endpoint: "demo", detail: "")
        XCTAssertEqual((away as any Error).localizedDescription, away.message)
        XCTAssertEqual(DaemonError(away), away, "the demo's probe says that nothing answered, not that the answer was bad")
        XCTAssertEqual(DaemonError(Wordless.one).message, "The daemon sent something the app could not read.")
        XCTAssertEqual(Wordless.one.plainWords, "Something went wrong.")
        XCTAssertEqual(CancellationError().plainWords, "Something went wrong.")
        XCTAssertEqual(RequestFailure(Wordless.one, linkUsable: true).message, "Something went wrong.")
        let told = URLError(.notConnectedToInternet, userInfo: [NSLocalizedDescriptionKey: "The Internet connection appears to be offline."])
        XCTAssertEqual(told.plainWords, "The Internet connection appears to be offline.", "the system's own sentence stays")
    }

    func testDecodesTheHelloPayloadFromTheContract() throws {
        let json = #"{"name":"sheepdog","version":"0.9.1","voice_name":"Rex","auth":"token","ws":"/ws","audio":{"in_hz":16000,"out_hz":24000,"format":"pcm16le mono"}}"#
        let hello = try DaemonClient.decoder.decode(Hello.self, from: Data(json.utf8))
        XCTAssertEqual(hello.name, "sheepdog")
        XCTAssertEqual(hello.voiceName, "Rex")
        XCTAssertTrue(hello.needsToken)
        XCTAssertEqual(hello.audio.inHz, 16_000)
        XCTAssertEqual(hello.audio.outHz, 24_000)
        XCTAssertEqual(hello.displayName, "Rex")
    }

    func testAHelloWithoutAVoiceNameFallsBackToSheepdog() throws {
        let json = #"{"name":"sheepdog","version":"0.9.1","auth":"none","ws":"/ws","audio":{"in_hz":16000,"out_hz":24000,"format":"pcm16le mono"}}"#
        let hello = try DaemonClient.decoder.decode(Hello.self, from: Data(json.utf8))
        XCTAssertFalse(hello.needsToken)
        XCTAssertEqual(hello.displayName, "Sheepdog")
    }

    func testDecodesStateWithAgentsAndAPendingAction() throws {
        let json = """
        {"agents":[{"pane_id":"w1:p1","alias":"auth","kind":"codex","state":"blocked","state_since":"2026-09-22T00:10:00.5Z",
        "current_task":"add the migration","last_block":{"question":"run the migration?"},"last_result":{"spoken":"wrote hello.txt"}}],
        "pending_action":{"id":"p1","pane_id":"w1:p1","kind":"answer_prompt","spoken_summary":"auth is asking",
        "question":"whether to run the migration","options":[{"label":"Yes, proceed"}]},
        "session":{},"voice":{"mode":"off","name":"Rex","status":"closed","reason":"voice_off","muted":false,"stalled":false,"client_connected":true},
        "herdr":"mock","version":"0.9.1","now":"2026-09-22T00:10:01Z"}
        """
        let state = try DaemonClient.decoder.decode(DaemonState.self, from: Data(json.utf8))
        XCTAssertEqual(state.agents.count, 1)
        XCTAssertEqual(state.agents[0].alias, "auth")
        XCTAssertEqual(state.agents[0].state, .blocked)
        XCTAssertNotNil(state.agents[0].stateSince)
        XCTAssertTrue(state.voice.isOff)
        XCTAssertEqual(state.pendingQuestion(for: "w1:p1"), "whether to run the migration")
        XCTAssertNil(state.pendingQuestion(for: "w9:p9"))
        XCTAssertEqual(state.herdr, "mock")
    }

    func testDecodesEveryOpenQuestionTheChosenAnswerTitleAndComputer() throws {
        let json = """
        {"agents":[{"pane_id":"w1:p1","alias":"auth","kind":"codex","state":"blocked","title":"Fix the login test",
        "last_block":{"question":"run the migration?","answered":false}},
        {"pane_id":"w2:p1","alias":"docs","kind":"claude","state":"blocked"},
        {"pane_id":"w3:p1","alias":"web","kind":"claude","state":"idle","last_block":{"question":"push?","answered":true,"answer":"Yes","via":"tap"}}],
        "pending_action":{"id":"p2","pane_id":"w2:p1","kind":"answer_prompt","spoken_summary":"docs is asking","question":"whether to edit README"},
        "questions":[{"id":"p1","pane_id":"w1:p1","kind":"answer_prompt","spoken_summary":"auth is asking","question":"whether to run the migration","options":[{"index":1,"label":"Yes","keys":["y"],"default":true}]},
        {"id":"p2","pane_id":"w2:p1","kind":"answer_prompt","spoken_summary":"docs is asking","question":"whether to edit README"}],
        "voice":{"mode":"off","status":"closed","muted":false,"stalled":false,"client_connected":false}}
        """
        let state = try DaemonClient.decoder.decode(DaemonState.self, from: Data(json.utf8))
        XCTAssertNil(state.pendingQuestion(for: "w1:p1"))
        XCTAssertEqual(state.pendingQuestion(for: "w2:p1"), "whether to edit README")
        XCTAssertEqual(state.question(for: "w2:p1")?.id, "p2")
        XCTAssertEqual(state.question(for: "w1:p1")?.id, "p1")
        XCTAssertNil(state.question(for: "w3:p1"))
        XCTAssertEqual(state.agents[0].title, "Fix the login test")
        XCTAssertEqual(state.agents[2].lastBlock?.answer, "Yes")
        XCTAssertEqual(state.agents[2].lastBlock?.via, "tap")

        let hello = #"{"name":"sheepdog","version":"1.0.0","auth":"none","ws":"/ws","audio":{"in_hz":16000,"out_hz":24000,"format":"pcm16le mono"},"computer":{"id":"AAAAAAAAAAAAAAAAAAAAAA","name":"Studio Mac"}}"#
        let h = try DaemonClient.decoder.decode(Hello.self, from: Data(hello.utf8))
        XCTAssertEqual(h.computer, Hello.Computer(id: "AAAAAAAAAAAAAAAAAAAAAA", name: "Studio Mac"))
    }

    func testDecodesSpacesIntoTheNewAgentChoices() throws {
        let json = """
        {"spaces":[{"id":"w3","name":"bench","path":"/code/bench","git":true,"repo":"bench","branch":"main","worktree":false,
        "agents":[{"pane_id":"w3:p1","alias":"bench-claude","name":"Claude","kind":"claude","state":"idle"}],
        "shells":["w3:p2"],"commands":[{"id":"a1b2c3d4","name":"Run tests","command":"go test ./..."}]}],
        "folders":[{"name":"app","path":"/code/app","git":false}],"kinds":[{"kind":"claude","name":"Claude"},{"kind":"codex","name":"Codex"},{"kind":"agy","name":"Antigravity"}],"worktrees":true}
        """
        let view = try DaemonClient.decoder.decode(SpacesView.self, from: Data(json.utf8))
        XCTAssertEqual(view.spaces[0].agents[0].paneID, "w3:p1")
        XCTAssertEqual(view.spaces[0].commands[0].command, "go test ./...")
        let options = NewAgentOptions(spaces: view)
        XCTAssertEqual(options.kinds, ["claude", "codex", "agy"])
        XCTAssertEqual(options.projects.map(\.name), ["bench", "app"])
        XCTAssertEqual(options.projects[0].space, "w3")
        XCTAssertNil(options.projects[1].space)
        XCTAssertTrue(options.worktree)
        XCTAssertEqual(options.kindName("agy"), "Antigravity")
    }

    /// Catches: the kind's model choices not decoding, or the picked model not
    /// sent (and "Default" or an older daemon sending one).
    func testANewAgentSendsThePickedModel() throws {
        let json = #"{"spaces":[],"folders":[],"worktrees":true,"kinds":[{"kind":"claude","name":"Claude","models":["opus","haiku"]},{"kind":"grok","name":"Grok Build"}]}"#
        let view = try DaemonClient.decoder.decode(SpacesView.self, from: Data(json.utf8))
        XCTAssertEqual(view.kinds.map(\.models), [["opus", "haiku"], nil])
        let project = NewAgentOptions.Project(name: "app", path: "/code/app")
        func sent(_ model: String?) -> String? {
            DaemonClient.newAgentBody(kind: "claude", project: project, worktree: nil, text: nil, model: model)["model"] as? String
        }
        XCTAssertEqual(sent("haiku"), "haiku")
        XCTAssertNil(sent(""), "Default")
        XCTAssertNil(sent(nil), "a daemon without agent-model")
        func effort(_ effort: String) -> String? {
            DaemonClient.newAgentBody(kind: "claude", project: project, worktree: nil, text: nil, model: nil, effort: effort)["effort"] as? String
        }
        XCTAssertEqual(effort("high"), "high")
        XCTAssertNil(effort(""), "as set on the computer")
    }

    /// Catches: the last model of a kind not restored, a typed one included.
    func testTheModelRowStartsAtTheLastChoice() {
        let listed = ["opus", "haiku"]
        XCTAssertEqual(AgentModelChoice(last: "", listed: listed).selection, "")
        XCTAssertEqual(AgentModelChoice(last: "haiku", listed: listed).selection, "haiku")
        var typed = AgentModelChoice(last: "my-model", listed: listed)
        XCTAssertEqual(typed.selection, AgentModelChoice.typing)
        XCTAssertEqual(typed.model, "my-model")
        typed.typed = " other "
        XCTAssertEqual(typed.model, "other")
        XCTAssertTrue(AgentAction.validModel(""))
        XCTAssertTrue(AgentAction.validModel("claude-opus-5-5:1.0"))
        XCTAssertTrue(AgentAction.validModel("anthropic/claude-opus-5-6"), "as OpenCode and pi name them")
        XCTAssertFalse(AgentAction.validModel(AgentModelChoice.typing))
        XCTAssertFalse(AgentAction.validModel("-x"))
        XCTAssertFalse(AgentAction.validModel("haiku; rm"))
    }

    func testDecodesConversationStartedAtWhenTheDaemonReportsIt() throws {
        let json = #"{"agents":[],"voice":{"mode":"off","status":"closed","muted":false,"stalled":false,"client_connected":false},"conversation_started_at":"2026-09-23T01:40:29.425157Z"}"#
        let state = try DaemonClient.decoder.decode(DaemonState.self, from: Data(json.utf8))
        XCTAssertNotNil(state.conversationStartedAt)
    }

    func testAnOlderStateWithoutConversationStartedAtDecodesAsNil() throws {
        let json = #"{"agents":[],"voice":{"mode":"off","status":"closed","muted":false,"stalled":false,"client_connected":false}}"#
        let state = try DaemonClient.decoder.decode(DaemonState.self, from: Data(json.utf8))
        XCTAssertNil(state.conversationStartedAt)
    }

    func testDecodesTheConversationResetReply() throws {
        let json = #"{"ok":true,"reset_id":"rs-abc123","at":"2026-09-23T01:40:29.425157Z"}"#
        let reset = try DaemonClient.decoder.decode(ConversationReset.self, from: Data(json.utf8))
        XCTAssertTrue(reset.ok)
        XCTAssertEqual(reset.resetID, "rs-abc123")
    }

    func testAnUnknownAgentStateDoesNotFailTheWholeResponse() throws {
        let json = #"{"agents":[{"pane_id":"a","alias":"a","state":"dreaming"}],"voice":{"mode":"gemini","status":"connected","muted":false,"stalled":false,"client_connected":false}}"#
        let state = try DaemonClient.decoder.decode(DaemonState.self, from: Data(json.utf8))
        XCTAssertEqual(state.agents[0].state, .unknown)
    }

    func testTheChipSubtitlePrefersThePendingQuestion() {
        let agent = Agent(
            paneID: "w1:p1", alias: "auth", state: .blocked,
            currentTask: "add the migration",
            lastBlock: .init(question: "run the migration?"),
            lastResult: .init(spoken: "wrote hello.txt")
        )
        XCTAssertEqual(agent.subtitle(pendingQuestion: "whether to run it"), "whether to run it")
        XCTAssertEqual(agent.subtitle(pendingQuestion: nil), "run the migration?")

        let working = Agent(paneID: "w1:p2", alias: "docs", state: .working, currentTask: "write the README", lastResult: .init(spoken: "done earlier"))
        XCTAssertEqual(working.subtitle(pendingQuestion: nil), "done earlier")

        let fresh = Agent(paneID: "w1:p3", alias: "new", state: .working, currentTask: "write the README")
        XCTAssertEqual(fresh.subtitle(pendingQuestion: nil), "write the README")
        XCTAssertNil(Agent(paneID: "w1:p4", alias: "quiet", state: .idle).subtitle(pendingQuestion: nil))
    }

    func testEveryErrorReadsLikeASentenceAndNamesTheDaemon() {
        XCTAssertEqual(
            DaemonError.unreachable(endpoint: "192.168.1.20:7777", detail: "").message,
            "Can't reach the daemon at 192.168.1.20:7777 — is it running?"
        )
        XCTAssertTrue(DaemonError.unauthorized(endpoint: "mac:7777").message.contains("Scan the pairing code"))
        XCTAssertEqual(DaemonError.pairing(.revoked).message, "Please scan again")
        XCTAssertEqual(DaemonError.pairing(.codeUsed).message, "This code has expired or was used")
        XCTAssertTrue(DaemonError.notSheepdog(endpoint: "mac:80").message.contains("isn't a sheepdog daemon"))
        for error: DaemonError in [
            .unreachable(endpoint: "a", detail: ""), .unauthorized(endpoint: "a"),
            .notSheepdog(endpoint: "a"), .http(status: 500, endpoint: "a"), .malformed("x"),
        ] {
            XCTAssertFalse(error.message.isEmpty)
            XCTAssertFalse(error.message.contains("Error Domain"), "no raw errors in front of the user")
        }
    }

    func testHerdrBackendSwitchAvailabilityAndReadOnlyReason() throws {
        let json = """
        {"agents":[],"voice":{"mode":"off","status":"closed","muted":false,"stalled":false,"client_connected":false},
        "herdr":"socket","herdr_backend":"herdr","herdr_backends":["herdr"]}
        """
        let state = try DaemonClient.decoder.decode(DaemonState.self, from: Data(json.utf8))
        let sw = try XCTUnwrap(HerdrBackendSwitch(state: state))
        XCTAssertEqual(sw.current, .tui)
        XCTAssertEqual(sw.currentLabel, "tui")
        XCTAssertFalse(sw.isReadOnly)
        XCTAssertEqual(sw.options.map(\.title), ["tui", "core (not running)"])
        XCTAssertEqual(sw.options.map(\.canSelect), [false, false])

        let bothUp = DaemonState(agents: [], voice: state.voice, herdrBackend: "herdr", herdrBackends: ["herdr", "hc"])
        let swBoth = try XCTUnwrap(HerdrBackendSwitch(state: bothUp))
        XCTAssertEqual(swBoth.options.map(\.title), ["tui", "core"])
        XCTAssertEqual(swBoth.options.map(\.canSelect), [false, true])

        let overridden = DaemonState(agents: [], voice: state.voice, herdrBackend: "hc", herdrBackends: ["herdr", "hc"], herdrBackendOverride: "set by SHEEPDOG_HERDR_BACKEND in the environment")
        let swOver = try XCTUnwrap(HerdrBackendSwitch(state: overridden))
        XCTAssertTrue(swOver.isReadOnly)
        XCTAssertEqual(swOver.readOnlyReason, "set by SHEEPDOG_HERDR_BACKEND in the environment")

        let legacy = DaemonState(agents: [], voice: state.voice)
        XCTAssertNil(HerdrBackendSwitch(state: legacy))
    }
}

/// `DaemonClient.invalidate`, against requests that start late. A request on
/// a closed `URLSession` is an Objective-C exception, so without the check
/// these do not fail: they take the whole test process down.
final class DaemonClientInvalidateTests: XCTestCase {
    /// Hands its caller over to the test before the request goes out.
    private final class HeldClient: ComputerRequests {
        let client: DaemonClient
        let asked = AsyncStream<Void>.makeStream()
        let goOn = AsyncStream<Void>.makeStream()

        init(_ client: DaemonClient) { self.client = client }

        func state() async throws -> DaemonState {
            asked.continuation.finish()
            for await _ in goOn.stream {}
            return try await client.state()
        }

        func answerPending(id: String, option: Int) async throws -> String { "" }
        func answerPending(id: String, options: [Int]) async throws -> String { "" }
        func answerPending(id: String, text: String) async throws -> String { "" }
        func events(since: UInt64, onOpen: (@Sendable () -> Void)?) -> AsyncThrowingStream<SSEParser.Output, Error> { client.events(since: since, onOpen: onOpen) }
        func invalidate() { client.invalidate() }
    }

    private func makeClient(port: UInt16 = 9) -> DaemonClient {
        DaemonClient(endpoint: DaemonEndpoint(host: "127.0.0.1", port: Int(port)))
    }

    /// Catches the crash when a computer is removed, or its credentials
    /// change, between the link's probe and its request.
    func testAProbeWhoseConnectionStopsBeforeItsRequestIsCancelled() async {
        let held = HeldClient(makeClient())
        let connection = ComputerConnection(computerID: "mac", address: "mac") { _ in held }
        let probe = Task { await connection.probe(address: "mac", epoch: 0).value }
        for await _ in held.asked.stream {}
        await connection.stop()
        held.goOn.continuation.finish()
        let result = await probe.value
        guard case .failure(.cancelled) = result else { return XCTFail("\(result)") }
    }

    func testAnEventStreamOpenedAfterInvalidateEndsQuietly() async throws {
        let client = makeClient()
        client.invalidate()
        for try await output in client.events() { XCTFail("\(output)") }
    }

    func testInvalidateCancelsARequestInFlight() async throws {
        let server = try await FakeRFBServer(greeting: nil)
        let client = makeClient(port: server.port)
        let request = Task { try await client.state() }
        await pump("the request at the server") { server.bytesReceived > 0 }
        client.invalidate()
        do {
            _ = try await request.value
            XCTFail("a silent server answered")
        } catch {
            XCTAssertEqual(LinkError(error), .cancelled)
        }
    }
}
