import XCTest

/// A voice call to an agent, against a stub daemon that has one: the first time from the agreement to Back,
/// and another agent's question in the middle of a call. What the app decides on the way is
/// `VoiceCallCoreTests`'; here the taps, the sheets and the microphone's own message on `/ws`.
final class VoiceCallUITests: UITestCase {
    /// The daemon's side: one agent with a voice ("blog") and the call to it.
    private final class Desk: @unchecked Sendable {
        private let lock = NSLock()
        private var _agreed: Bool
        private var _calls = 0
        private var _ends: [String] = []
        private var _muted: Bool?

        private let pane: String

        init(agreed: Bool, pane: String = "w3:p6") {
            _agreed = agreed
            self.pane = pane
        }

        var agreed: Bool { lock.withLock { _agreed } }
        var calls: Int { lock.withLock { _calls } }
        var ends: [String] { lock.withLock { _ends } }
        /// The app's last `mute` on `/ws`.
        var muted: Bool? { lock.withLock { _muted } }

        func call(_ state: String) -> String {
            #"{"id":"c1","pane_id":"\#(pane)","spoken":"blog","state":"\#(state)","since":"2026-10-23T09:02:00Z","can_interrupt":false}"#
        }

        /// What a daemon sends on `/ws`.
        func voice(_ text: String) -> [String] {
            guard let message = (try? JSONSerialization.jsonObject(with: Data(text.utf8))) as? [String: Any] else { return [] }
            switch message["type"] as? String {
            case "client-ready":
                return [#"{"type":"bot-ready","protocol":1,"min_protocol":1,"daemon":{"version":"v0.2.26"},"features":["voice-call"]}"#,
                        #"{"type":"call","call":{"state":"desk","can_interrupt":false}}"#]
            case "ping":
                return [#"{"type":"pong"}"#]
            case "mute":
                lock.withLock { _muted = message["on"] as? Bool }
                return []
            default:
                return []
            }
        }

        func route(_ method: String, _ path: String, _ body: String) -> (Int, String)? {
            if path.hasPrefix("/api/settings") {
                if method == "PUT" { lock.withLock { _agreed = body.contains("true") } }
                return (200, #"{"chattiness":"normal","levels":["quiet","normal"],"voice_calls":{"on":\#(agreed)}}"#)
            }
            if method == "POST", path.hasPrefix("/api/call/end") {
                lock.withLock { _ends.append(body) }
                return (200, #"{"ok":true}"#)
            }
            if method == "POST", path.hasPrefix("/api/agents/"), path.hasSuffix("/call") {
                lock.withLock { _calls += 1 }
                return (202, call("ringing"))
            }
            return nil
        }
    }

    private static let blog = #"{"pane_id":"w3:p6","alias":"blog","kind":"agy","state":"idle","call":{"can":true,"voice":"own"}}"#

    override func setUpWithError() throws {
        continueAfterFailure = false
    }

    /// The system's question for the microphone, on a simulator that was not granted it. Not an interruption
    /// monitor: that runs only at the next tap, and the call waits for the answer.
    private func allowMicrophone() {
        let allow = XCUIApplication(bundleIdentifier: "com.apple.springboard").alerts.buttons["Allow"].firstMatch
        if allow.exists { allow.tap() }
    }

    private func launch(_ stub: StubDaemon, _ desk: Desk) throws -> XCUIApplication {
        stub.enableEvents = true
        stub.enableTerm = true
        stub.screens = ["w3:p6": "BLOG_TERMINAL\n"]
        stub.voiceHandler = { desk.voice($0) }
        stub.routeHandler = { desk.route($0, $1, $2) }
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogFakeVoice",
                               "-sheepdogComputers", "Work Mac=\(try stub.start())"]
        app.launch()
        return app
    }

    private func wait(_ what: String, timeout: TimeInterval = 15, _ done: () -> Bool) {
        let deadline = Date().addingTimeInterval(timeout)
        while !done(), Date() < deadline { RunLoop.current.run(until: Date().addingTimeInterval(0.1)) }
        XCTAssertTrue(done(), what)
    }

    private func waitForTheCall(_ desk: Desk) {
        let deadline = Date().addingTimeInterval(20)
        while desk.calls == 0, Date() < deadline {
            allowMicrophone()
            RunLoop.current.run(until: Date().addingTimeInterval(0.5))
        }
        XCTAssertEqual(desk.calls, 1, "the call was asked for, once")
    }

    /// Catches a call that starts without the agreement, an Agree that does not ask for the call again, a
    /// Cancel or Back that ends nothing, and a Back that leaves the large call over the Conversation.
    // ui-only: the message field's button, a sheet, the cover and the way back to the Conversation.
    func testTheFirstCallFromTheAgreementToBack() throws {
        let desk = Desk(agreed: false)
        let stub = try StubDaemon(.computer(name: "Work Mac", agents: "[\(Self.blog)]", questions: "[]"))
        defer { stub.stop() }
        let app = try launch(stub, desk)
        showAgentsPane(app)
        openAgentWindow(app, alias: "blog")

        tapWhenTappable(app.buttons["call.talk"].firstMatch, "Talk to it")
        XCTAssertTrue(app.staticTexts["call.agree.title"].waitForExistence(timeout: 10), "the agreement")
        XCTAssertEqual(desk.calls, 0, "nobody is called before Agree")
        tapWhenTappable(app.buttons["call.agree"].firstMatch, "Agree")

        XCTAssertTrue(app.buttons["call.cancel"].waitForExistence(timeout: 20), "Putting you through")
        waitForTheCall(desk)
        XCTAssertTrue(desk.agreed)
        stub.pushVoice(#"{"type":"call","call":\#(desk.call("on"))}"#)
        waitForText(app.descendants(matching: .any), "call.who", "value == %@", "Listening to you", timeout: 10)

        tapWhenTappable(app.buttons["call.back"].firstMatch, "Back to Sheepdog")
        wait("the daemon ends the call") { desk.ends.contains { $0.contains("c1") } }
        XCTAssertTrue(app.descendants(matching: .any)["call.large"].waitForNonExistence(timeout: 10), "the large call is gone")
        XCTAssertTrue(app.descendants(matching: .any)["voice.capsule"].waitForExistence(timeout: 10), "Sheepdog has its place again")
    }

    /// Catches a microphone that stays open while another agent's question covers the call (a "yes" said
    /// aloud would go to the agent in the call), and one that stays shut after the answer.
    // ui-only: the amber line, the card over the call and its half second without touch.
    func testAnotherAgentsQuestionPausesTheMicrophone() throws {
        let desk = Desk(agreed: true)
        let shop = StubDaemon.blocked(alias: "Shop tests", space: "shop", pane: "w1:p1", question: "Run npm test in shop?")
        let stub = try StubDaemon(.computer(name: "Work Mac", agents: "[\(Self.blog),\(shop.agent)]", questions: "[\(shop.question)]"))
        defer { stub.stop() }
        let app = try launch(stub, desk)
        showAgentsPane(app)

        tapWhenTappable(app.buttons["flock.agent.blog.talk"].firstMatch, "the wave button", timeout: 15)
        waitForTheCall(desk)
        stub.pushVoice(#"{"type":"call","call":\#(desk.call("on"))}"#)
        waitForText(app.descendants(matching: .any), "call.who", "value == %@", "Listening to you", timeout: 10)
        wait("the microphone is open") { desk.muted == false }

        tapWhenTappable(app.buttons["call.others"].firstMatch, "Shop tests needs you")
        waitForText(app.staticTexts, "call.question.callLine", "label == %@", "Tap to answer. blog can’t hear you now.", timeout: 10)
        wait("the microphone is shut") { desk.muted == true }

        let yes = app.buttons.matching(identifier: "call.question.option.1").matching(NSPredicate(format: "isEnabled == true")).firstMatch
        tapWhenTappable(yes, "Yes")
        wait("the answer went out") { stub.answerBodies().contains { $0.contains("q-w1:p1") } }
        stub.agentsState = "[\(Self.blog)]"
        stub.questionsState = "[]"
        XCTAssertTrue(app.descendants(matching: .any)["call.question.card"].waitForNonExistence(timeout: 20), "the card closes")
        waitForText(app.descendants(matching: .any), "call.who", "value == %@", "Listening to you", timeout: 10)
        wait("the microphone is open again") { desk.muted == false }
    }

    /// Catches a project's decision that a call does not show or that leaves the microphone open: its lead is
    /// not in the call, so a "keep it" said aloud would go to the wrong agent and change nothing.
    // ui-only: the decision's card over the call, answered there.
    func testAProjectsDecisionPausesTheMicrophone() throws {
        let desk = Desk(agreed: true, pane: "w9:p1")
        let daemon = try ProjectDaemon(.decision)
        let stub = daemon.stub
        defer { stub.stop() }
        stub.agentsState = "[\(Self.blog.replacingOccurrences(of: "w3:p6", with: "w9:p1"))]"
        stub.voiceHandler = { desk.voice($0) }
        stub.routeHandler = { desk.route($0, $1, $2) }
        let app = try daemon.launch(["-sheepdogFakeVoice"])
        showAgentsPane(app)

        let wave = app.buttons["flock.agent.blog.talk"].firstMatch
        tapWhenTappable(scrollToVisible(app, wave), "the wave button", timeout: 15)
        waitForTheCall(desk)
        stub.pushVoice(#"{"type":"call","call":\#(desk.call("on"))}"#)
        waitForText(app.descendants(matching: .any), "call.who", "value == %@", "Listening to you", timeout: 10)
        wait("the microphone is open") { desk.muted == false }

        tapWhenTappable(app.buttons["call.others"].firstMatch, "the project needs you")
        waitForText(app.staticTexts, "project.decision.callLine", "label == %@", "Tap to answer. blog can’t hear you now.", timeout: 10)
        wait("the microphone is shut") { desk.muted == true }

        let first = app.buttons.matching(identifier: "project.decision.1.option.0").matching(NSPredicate(format: "isEnabled == true")).firstMatch
        tapWhenTappable(first, "the first answer")
        wait("the answer went to the project") { daemon.posted("/decisions/1").count == 1 }
        XCTAssertTrue(app.descendants(matching: .any)["project.decision.1"].waitForNonExistence(timeout: 20), "the card closes")
        wait("the microphone is open again") { desk.muted == false }
    }

    /// Catches "Putting you through" that never ends: a voice that does not connect must say so, and nobody is
    /// called then.
    // ui-only: the large call makes way for the sheet.
    func testAVoiceThatDoesNotConnectSaysSo() throws {
        let desk = Desk(agreed: true)
        let stub = try StubDaemon(.computer(name: "Work Mac", agents: "[\(Self.blog)]", questions: "[]"))
        defer { stub.stop() }
        stub.voiceGreeting = nil
        let app = try launch(stub, desk)
        showAgentsPane(app)

        tapWhenTappable(app.buttons["flock.agent.blog.talk"].firstMatch, "the wave button", timeout: 15)
        XCTAssertTrue(app.buttons["call.cancel"].waitForExistence(timeout: 10), "Putting you through")
        let note = app.staticTexts["call.note.text"]
        let deadline = Date().addingTimeInterval(60)
        while !note.exists, Date() < deadline {
            allowMicrophone()
            RunLoop.current.run(until: Date().addingTimeInterval(0.5))
        }
        waitForText(app.staticTexts, "call.note.text", "label CONTAINS %@", "did not connect", timeout: 5)
        XCTAssertEqual(desk.calls, 0)
        tapWhenTappable(app.buttons["call.note.close"].firstMatch, "OK")
        XCTAssertFalse(app.descendants(matching: .any)["call.large"].exists)
    }
}
