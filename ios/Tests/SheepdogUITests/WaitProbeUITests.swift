import XCTest
final class WaitProbeUITests: XCTestCase {
    override func setUp() { continueAfterFailure = true }
    private func go(busy: Bool, _ wait: (XCUIApplication) -> Void) throws {
        let ask = #"{"id":"fask-del-1","pane_id":"factory:proj-1","kind":"answer_prompt","agent":"notes","question":"Delete it?","summary":"Delete it?","factory":{"project":"proj-1","task":"T10","kind":"delete"},"options":[{"index":1,"label":"Keep it","default":true,"recommended":true},{"index":2,"label":"Delete it"}]}"#
        let factory = #"[{"id":"proj-1","name":"notes","goal":"Notes","state":"running","counts":{"working":1},"folder":"~/code/notes","coordinator_pane":"c1"}]"#
        let stub = try StubDaemon(.computer(name: "Work Mac", agents: "[]", questions: "[]", factory: factory))
        let host = try stub.start(); defer { stub.stop() }
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogComputers", "Work Mac=\(host)"] + (busy ? ["-probeBusy"] : [])
        app.launch()
        XCTAssertTrue(app.buttons["main.pane.flock"].firstMatch.waitForExistence(timeout: 30))
        sleep(3)
        DispatchQueue.global().asyncAfter(deadline: .now() + 2.5) {
            stub.questionsState = "[\(ask)]"; stub.pendingActionState = ask
            stub.emitFactoryChanged(project: "proj-1"); NSLog("PROBE LABEL CHANGES")
        }
        NSLog("PROBE BEGIN"); wait(app); NSLog("PROBE END")
        NSLog("PROBE LABEL IS \(app.buttons["main.pane.flock"].firstMatch.label)")
    }
    private func old(_ app: XCUIApplication) {
        let e = expectation(for: NSPredicate(format: "label == %@", "Agents, 1 waiting on you"), evaluatedWith: app.buttons["main.pane.flock"].firstMatch)
        XCTAssertEqual(XCTWaiter().wait(for: [e], timeout: 15), .completed)
    }
    private func new(_ app: XCUIApplication) { waitForText(app.buttons, "main.pane.flock", "label == %@", "Agents, 1 waiting on you", timeout: 15) }
    func test1Old() throws { try go(busy: false, old) }
    func test1New() throws { try go(busy: false, new) }
    func test2Old() throws { try go(busy: false, old) }
    func test2New() throws { try go(busy: false, new) }
    func test3Old() throws { try go(busy: false, old) }
    func test3New() throws { try go(busy: false, new) }
    func test4Old() throws { try go(busy: false, old) }
    func test4New() throws { try go(busy: false, new) }
    /// When does the app itself show the new label? Read by snapshot, no waiter.
    func testReadIdle() throws { try go(busy: false) { app in
        for _ in 0 ..< 150 {
            let one = (try? app.buttons["main.pane.flock"].firstMatch.snapshot().label) ?? "nil"
            let q = app.buttons.matching(identifier: "main.pane.flock").matching(NSPredicate(format: "label == %@", "Agents, 1 waiting on you")).firstMatch.exists
            NSLog("PROBE READ label=\(one) query=\(q)"); if q { return }
            usleep(100_000)
        } } }
}
