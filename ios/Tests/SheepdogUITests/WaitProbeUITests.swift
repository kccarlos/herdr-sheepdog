import XCTest

/// Throwaway: how long after the app got the new state does each wait see the new label?
final class ProbeClock: @unchecked Sendable {
    static let shared = ProbeClock()
    private let lock = NSLock(); private var first: Date?
    func served(_ waiting: Bool) { lock.withLock { if waiting, first == nil { first = Date() } } }
    func reset() { lock.withLock { first = nil } }
    var at: Date? { lock.withLock { first } }
}

final class WaitProbeUITests: XCTestCase {
    static let want = "Agents, 1 waiting on you"
    private func measure(_ name: String, _ wait: (XCUIApplication) -> String) throws {
        continueAfterFailure = true
        var out: [String] = []
        for _ in 0 ..< 4 {
            ProbeClock.shared.reset()
            let ask = #"{"id":"fask-del-1","pane_id":"factory:proj-1","kind":"answer_prompt","agent":"notes","question":"Delete it?","summary":"Delete it?","factory":{"project":"proj-1","task":"T10","kind":"delete"},"options":[{"index":1,"label":"Keep it","default":true,"recommended":true},{"index":2,"label":"Delete it"}]}"#
            let factory = #"[{"id":"proj-1","name":"notes","goal":"Notes","state":"running","counts":{"working":1},"folder":"~/code/notes","coordinator_pane":"c1"}]"#
            let stub = try StubDaemon(.computer(name: "Work Mac", agents: "[]", questions: "[]", factory: factory))
            let host = try stub.start(); defer { stub.stop() }
            let app = XCUIApplication()
            app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogComputers", "Work Mac=\(host)"]
            app.launch()
            XCTAssertTrue(app.buttons["main.pane.flock"].firstMatch.waitForExistence(timeout: 30))
            sleep(2)
            let changed = Date().addingTimeInterval(2.5)
            DispatchQueue.global().asyncAfter(deadline: .now() + 2.5) {
                stub.questionsState = "[\(ask)]"; stub.pendingActionState = ask
                stub.emitFactoryChanged(project: "proj-1")
            }
            let note = wait(app)
            let end = Date(), served = ProbeClock.shared.at
            func f(_ d: Date?) -> String { d.map { String(format: "%.1f", $0.timeIntervalSince(changed)) } ?? "never" }
            out.append("served +\(f(served)) seen +\(f(end)) \(note)")
        }
        XCTFail("PROBE \(name): " + out.joined(separator: " | "))
    }
    func testOld() throws { try measure("old") { app in
        let e = self.expectation(for: NSPredicate(format: "label == %@", Self.want), evaluatedWith: app.buttons["main.pane.flock"].firstMatch)
        return XCTWaiter().wait(for: [e], timeout: 25) == .completed ? "ok" : "TIMEOUT" } }
    func testNew() throws { try measure("new") { app in
        app.buttons.matching(identifier: "main.pane.flock").matching(NSPredicate(format: "label == %@", Self.want)).firstMatch.waitForExistence(timeout: 25) ? "ok" : "TIMEOUT" } }
    /// The label by snapshot beside the query, ten times a second: do they ever disagree?
    func testAgree() throws { try measure("agree") { app in
        let end = Date().addingTimeInterval(25); var differ = 0
        while Date() < end {
            let q = app.buttons.matching(identifier: "main.pane.flock").matching(NSPredicate(format: "label == %@", Self.want)).firstMatch.exists
            let one = (try? app.buttons["main.pane.flock"].firstMatch.snapshot().label) ?? "nil"
            if q { return "ok, looks where only the label had changed: \(differ)" }
            if one == Self.want { differ += 1 }
            usleep(100_000)
        }
        return "TIMEOUT differ \(differ)" } }
}
