import Foundation
import SheepdogKit
import XCTest
@testable import SheepdogMac

/// A daemon in-process: /api/state lists the open questions; every request is recorded.
private final class StubAnswerDaemon: URLProtocol {
    private static let lock = NSLock()
    nonisolated(unsafe) private static var _requests: [(URLRequest, Data)] = []
    nonisolated(unsafe) static var state = "{}"
    nonisolated(unsafe) static var answerStatus = 200
    nonisolated(unsafe) private static var held: (gate: DispatchSemaphore, reached: () -> Void)?

    static func reset(state: String, answerStatus: Int = 200) {
        lock.withLock { _requests = []; self.state = state; self.answerStatus = answerStatus; held = nil }
    }

    /// The next /api/state read calls `reached` and then waits for `gate`.
    static func holdNextRead(_ gate: DispatchSemaphore, reached: @escaping () -> Void) {
        lock.withLock { held = (gate, reached) }
    }

    static var requests: [(URLRequest, Data)] { lock.withLock { _requests } }

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        if request.url?.path == "/api/state", let hold = Self.lock.withLock({ () -> (gate: DispatchSemaphore, reached: () -> Void)? in
            defer { Self.held = nil }
            return Self.held
        }) {
            hold.reached()
            hold.gate.wait()
        }
        var body = request.httpBody ?? Data()
        if body.isEmpty, let stream = request.httpBodyStream {
            stream.open(); defer { stream.close() }
            var buf = [UInt8](repeating: 0, count: 4096)
            while stream.hasBytesAvailable { let n = stream.read(&buf, maxLength: buf.count); if n <= 0 { break }; body.append(buf, count: n) }
        }
        let (status, text): (Int, String) = Self.lock.withLock {
            Self._requests.append((request, body))
            return request.url?.path == "/api/state" ? (200, Self.state) : (Self.answerStatus, #"{"ok":true}"#)
        }
        let response = HTTPURLResponse(url: request.url!, statusCode: status, httpVersion: nil, headerFields: ["Content-Type": "application/json"])!
        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: Data(text.utf8))
        client?.urlProtocolDidFinishLoading(self)
    }

    override func stopLoading() {}
}

private final class TicketSessions: BrowserPairingSessionProviding {
    var removed = false
    private(set) var ticketCalls = 0, pairAgainCalls = 0
    func sessionTicket(base: URL) async throws -> SessionTicket {
        ticketCalls += 1
        if removed { throw BrowserPairingError.removed }
        return SessionTicket(ticket: "mac-ticket", expires: Date().addingTimeInterval(3600))
    }
    func invalidateTicket() {}
    func pairAgain() { pairAgainCalls += 1; removed = false }
}

@MainActor
private final class ScriptedPresenter: FactoryAnswerPresenting {
    var press = 0, pairAgain = false
    private(set) var asked: [FactoryAnswerPrompt] = [], shown: [String] = [], pairAgainAsked = 0, focused = 0
    func ask(_ prompt: FactoryAnswerPrompt) -> Int { asked.append(prompt); return press }
    func focus() { focused += 1 }
    func confirmPairAgain() -> Bool { pairAgainAsked += 1; return pairAgain }
    func show(title: String, message: String) { shown.append(title) }
}

@MainActor
final class FactoryAnswerTests: XCTestCase {
    private static let openState = #"""
    {"agents":[],"voice":{"mode":"gemini","status":"connected"},"questions":[
     {"id":"fask-ask-1","pane_id":"","kind":"answer_prompt","summary":"Publish v2.0?","factory":{"project":"notes","kind":"release"},
      "options":[{"index":3,"label":"Publish","keys":["3"],"default":true},{"index":7,"label":"Cancel","keys":["7"],"default":false}]},
     {"id":"q-agent","pane_id":"w1:p1","kind":"answer_prompt","summary":"Run tests?",
      "options":[{"index":1,"label":"Yes","keys":["1"],"default":true}]}]}
    """#

    private let sessions = TicketSessions()
    private let presenter = ScriptedPresenter()

    override func tearDown() {
        StubAnswerDaemon.reset(state: "{}")
        super.tearDown()
    }

    private func flow() -> FactoryAnswerFlow {
        let config = URLSessionConfiguration.ephemeral
        config.protocolClasses = [StubAnswerDaemon.self]
        let client = FactoryAnswerClient(locator: FakeLocator(port: 7777), sessions: sessions, urlSession: URLSession(configuration: config))
        return FactoryAnswerFlow(client: client, presenter: presenter, log: FakeLog())
    }

    private var answers: [(URLRequest, Data)] { StubAnswerDaemon.requests.filter { $0.0.url?.path == "/api/pending/answer" } }

    // The words come from the daemon, read without a ticket; the second
    // option button sends the daemon's number for that option (7, not 2), with the ticket.
    func testQuestionComesFromTheDaemonAndThePickGoesAsThisMac() async throws {
        StubAnswerDaemon.reset(state: Self.openState)
        presenter.press = 2
        await flow().open(id: "fask-ask-1")

        let prompt = try XCTUnwrap(presenter.asked.first)
        XCTAssertEqual(prompt.title, "Publish v2.0?")
        XCTAssertEqual(prompt.buttons, ["Not now", "Publish", "Cancel"])
        XCTAssertNil(StubAnswerDaemon.requests.first?.0.value(forHTTPHeaderField: "Authorization"), "reading the question needs no ticket")
        let (req, body) = try XCTUnwrap(answers.first)
        XCTAssertEqual(req.value(forHTTPHeaderField: "Authorization"), SessionTicket(ticket: "mac-ticket", expires: Date()).header)
        let sent = try XCTUnwrap(try JSONSerialization.jsonObject(with: body) as? [String: Any])
        XCTAssertEqual(sent["id"] as? String, "fask-ask-1")
        XCTAssertEqual(sent["option"] as? Int, 7, "the daemon's option number, not the button's")
        XCTAssertEqual(presenter.shown, ["Answered"])
    }

    // Not now (the default button) sends nothing and takes no ticket.
    func testNotNowSendsNothing() async {
        StubAnswerDaemon.reset(state: Self.openState)
        presenter.press = 0
        await flow().open(id: "fask-ask-1")
        XCTAssertTrue(answers.isEmpty)
        XCTAssertEqual(sessions.ticketCalls, 0)
    }

    // A question the daemon no longer lists, or one that is not a factory
    // question, shows "closed" and sends nothing, whatever the link says.
    func testClosedQuestionSendsNothing() async {
        StubAnswerDaemon.reset(state: Self.openState)
        for id in ["fask-gone", "q-agent"] { await flow().open(id: id) }
        XCTAssertTrue(presenter.asked.isEmpty)
        XCTAssertTrue(answers.isEmpty)
        XCTAssertEqual(presenter.shown, [FactoryAnswerFlow.closed.title, FactoryAnswerFlow.closed.title])
    }

    // An option the coordinator labelled "Cancel" or "Don't Save" gets no key:
    // Escape and Cmd-D must not answer. Return is Not now.
    func testNoKeyPressesAnOption() {
        let q = PendingAction(id: "fask-1", paneID: "", kind: "answer_prompt", options: [PendingOption(index: 1, label: "Cancel"), PendingOption(index: 2, label: "Don't Save")],
                              summary: "Delete the table?", factory: FactoryAskMeta(project: "p", kind: "delete"))
        let alert = FactoryAnswerAlertPresenter.makeAlert(FactoryAnswerPrompt(q))
        XCTAssertEqual(alert.buttons.map(\.title), ["Not now", "Cancel", "Don't Save"])
        XCTAssertEqual(alert.buttons.map(\.keyEquivalent), ["\r", "", ""])
        XCTAssertIdentical(alert.window.initialFirstResponder, alert.buttons[0], "Space presses Not now")
    }

    // A pick that reaches a question closed meanwhile (409) says so.
    func testAnswerToAClosedQuestionSaysClosed() async {
        StubAnswerDaemon.reset(state: Self.openState, answerStatus: 409)
        presenter.press = 1
        await flow().open(id: "fask-ask-1")
        XCTAssertEqual(answers.count, 1)
        XCTAssertEqual(presenter.shown, [FactoryAnswerFlow.closed.title])
    }

    // A second link for the question being answered brings the open alert
    // forward instead of a second alert.
    // The first flow is held while it reads the question, so the second link
    // surely arrives while the first is open.
    func testRepeatedLinkFocusesTheOpenQuestion() async {
        StubAnswerDaemon.reset(state: Self.openState)
        let reading = expectation(description: "the first flow reads the question")
        let gate = DispatchSemaphore(value: 0)
        StubAnswerDaemon.holdNextRead(gate) { reading.fulfill() }
        let flow = flow()
        let first = Task { await flow.open(id: "fask-ask-1") }
        await fulfillment(of: [reading], timeout: 10)
        await flow.open(id: "fask-ask-1")
        XCTAssertEqual(presenter.focused, 1)
        XCTAssertTrue(presenter.asked.isEmpty, "the second link opened no alert")
        gate.signal()
        await first.value
        XCTAssertEqual(presenter.asked.count, 1)
        await flow.open(id: "fask-ask-1")
        XCTAssertEqual(presenter.asked.count, 2, "a link after the first flow ended opens again")
    }

    // A removed Mac asks before it pairs again; Cancel sends nothing.
    func testRemovedMacAsksBeforePairingAgain() async {
        StubAnswerDaemon.reset(state: Self.openState)
        sessions.removed = true
        presenter.press = 1
        await flow().open(id: "fask-ask-1")
        XCTAssertEqual(presenter.pairAgainAsked, 1)
        XCTAssertEqual(sessions.pairAgainCalls, 0)
        XCTAssertTrue(answers.isEmpty)

        presenter.pairAgain = true
        await flow().open(id: "fask-ask-1")
        XCTAssertEqual(sessions.pairAgainCalls, 1)
        XCTAssertEqual(answers.count, 1)
    }
}
