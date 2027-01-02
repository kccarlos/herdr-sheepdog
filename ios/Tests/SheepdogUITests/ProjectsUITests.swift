import XCTest

/// A computer with one project, answered from the daemon's own samples (`internal/projects/testdata`),
/// moved in time so that the last thing in them was a minute ago.
final class ProjectDaemon {
    /// What the page shows. Each is a board of the design.
    enum Stage {
        case none, empty, starting, working, decision, permission, ready, stopped, held, suggested
    }

    let stub: StubDaemon
    private let lock = NSLock()
    private var view: [String: Any] = [:]
    private var exists = false
    var others: [[String: Any]] = []
    func change(_ how: (inout [String: Any]) -> Void) { lock.withLock { how(&view) } }
    private var refusals = 0
    /// So many first messages start no lead.
    private var failedStarts = 0
    /// What becomes of a start of suggested threads: the lost ones run, and the phone does not hear of it.
    enum SuggestedStart { case arrives, isLost }
    private var suggestedStart = SuggestedStart.arrives
    /// So many reads of the project are not answered after a lost start.
    private var lostReads = 0
    private var bodies: [(path: String, body: String)] = []
    private let chat: [[String: Any]]
    private let started: [String: Any]
    private let empty: [String: Any]
    let name: String

    /// `refusals`: so many starts are refused first, because another project works in the folder.
    /// `goalIsOptional`: false as a Sheepdog up to 0.2.40.
    init(_ stage: Stage, name: String = "Work Mac", refusals: Int = 0, failedStarts: Int = 0, goalIsOptional: Bool = true, folder: String = "garden") throws {
        (self.name, self.refusals, self.failedStarts) = (name, refusals, failedStarts)
        empty = try Self.view(.empty)
        started = try Self.view(.starting)
        switch stage {
        case .none, .empty, .starting: chat = []
        case .suggested:
            func said(_ line: Int, _ kind: String, _ text: String) -> [String: Any] {
                ["id": "1~\(line).0", "line": line, "kind": kind, "at": Self.clock.string(from: Date(timeIntervalSinceNow: kind == "user" ? -330 : -280)), "text": text]
            }
            let items = [said(0, "user", "What is left before Sunday?"),
                         said(900, "assistant", "All 11 pages use the new theme. I would do two more things before Sunday. The pictures can wait.")]
            chat = [["answer": ["rev": "1~1800", "items": items] as [String: Any]]]
        case .ready:
            let last: [String: Any] = ["id": "1~9.0", "line": 9, "kind": "assistant", "at": Self.now,
                                       "text": "The garden site uses the new theme, and every page is checked.\n\nLeft out: the print styles and the blog."]
            chat = [["answer": ["rev": "1~9", "items": [last]] as [String: Any]]]
        default: chat = try Self.sample("chat", [[String: Any]].self)
        }
        exists = stage != .none
        view = stage == .none ? started : try Self.view(stage)
        let question = #"{"id":"act-12","pane_id":"w6:p1","kind":"answer_prompt","agent":"claude-3","summary":"Claude wants to run: npm install swiper","created_at":"\#(Self.now)","options":[{"index":1,"label":"Yes"},{"index":2,"label":"No"}]}"#
        stub = try StubDaemon(.computer(name: name, agents: stage == .none || stage == .empty ? "[]" : Self.agents, questions: stage == .permission ? "[\(question)]" : "[]"))
        stub.helloFeatures = ["projects", "folders", "agent-actions", "project-suggest"] + (goalIsOptional ? ["project-goal-optional", "new-agent-attachments"] : [])
        stub.spacesJSON = #"{"spaces":[],"folders":[{"name":"\#(folder)","path":"/Users/me/\#(folder)","git":true}],"kinds":[{"kind":"claude","name":"Claude Code"},{"kind":"codex","name":"Codex"}],"worktrees":true,"needs_access":[]}"#
        stub.projectsState = { [unowned self] in lock.withLock { exists ? "[" + ([view] + others).map(Self.json).joined(separator: ",") + "]" : "[]" } }
        stub.projectsHandler = { [unowned self] method, path, body in lock.withLock { answer(method, path, body) } }
    }

    /// The bodies posted to a path that ends so.
    func posted(_ end: String) -> [String] { lock.withLock { bodies.filter { $0.path.hasSuffix(end) }.map(\.body) } }

    func launch(_ extra: [String] = []) throws -> XCUIApplication {
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogComputers", "\(name)=\(try stub.start())"] + extra
        app.launch()
        return app
    }

    func suggestedStarts(_ how: SuggestedStart, lostReads: Int = 0) {
        lock.withLock { (suggestedStart, self.lostReads) = (how, lostReads) }
    }

    /// One of the two that were asked for did not start, as in the sample.
    private func startSuggested() -> (Int, String) {
        if let next = try? Self.sample("view-suggested-started", [String: Any].self) { view = next }
        return suggestedStart == .isLost ? (502, "bad gateway") : (200, Self.json(view))
    }

    private func answer(_ method: String, _ path: String, _ body: String) -> (Int, String) {
        let clean = String(path.prefix { $0 != "?" })
        if method == "POST" { bodies.append((clean, body)) }
        if clean == "/api/folders" {
            guard path.contains("path=") else {
                return (200, #"{"roots":[{"name":"garden","path":"/Users/me/garden","display":"~/garden"}],"shell":true,"needs_access":[]}"#)
            }
            return (200, #"{"path":"/Users/me/garden","display":"~/garden","name":"garden","git":"repo","can_start":true,"can_shell":true,"truncated":false,"needs_access":[],"entries":[]}"#)
        }
        if clean == "/api/projects" {
            guard method == "POST" else { return (200, #"{"projects":[\#(exists ? Self.json(view) : "")],"archived":[]}"#) }
            if refusals > 0 {
                refusals -= 1
                return (409, #"{"code":"folder_taken","error":"Garden site already works in this folder."}"#)
            }
            let asked = (try? JSONSerialization.jsonObject(with: Data(body.utf8))) as? [String: Any] ?? [:]
            (exists, view) = (true, asked["goal"] == nil ? empty : started)
            return (201, Self.json(view))
        }
        if clean.hasSuffix("/say"), view["not_started"] as? Bool == true {
            let words = ((try? JSONSerialization.jsonObject(with: Data(body.utf8))) as? [String: Any])?["text"] as? String ?? ""
            if failedStarts > 0 {
                failedStarts -= 1
                view["draft"] = words
                return (502, #"{"code":"start_failed","error":"Claude Code is not signed in on \#(name)."}"#)
            }
            view = started
            view["goal"] = words
            return (200, #"{"kind":"held","included":0,"started":true}"#)
        }
        if clean.hasSuffix("/chat") { return (200, Self.json(chatPage(path))) }
        if clean.hasSuffix("/decisions/1") { decide() }
        if clean.hasSuffix("/suggestions/2/start") { return startSuggested() }
        if method == "GET", lostReads > 0, bodies.contains(where: { $0.path.hasSuffix("/start") }) {
            lostReads -= 1
            return (503, "")
        }
        return (200, Self.json(view))
    }

    private func decide() {
        view["decisions"] = [[String: Any]]()
        view["open_decision"] = nil
        view["asks"] = nil
        view["needs_you"] = 0
        view["line"] = "1 working"
        view["line_kind"] = "working"
        var events = view["events"] as? [[String: Any]] ?? []
        events.append(["n": 90, "at": Self.now, "kind": "decided", "run": "", "say": "You chose Keep."])
        view["events"] = events
    }

    /// The sample whose question this is; without one, the newest page.
    private func chatPage(_ path: String) -> [String: Any] {
        guard !chat.isEmpty else { return ["rev": "1~0.0", "items": [[String: Any]]()] }
        let items = URLComponents(string: path)?.queryItems ?? []
        func asked(_ name: String) -> String? { items.first { $0.name == name }?.value }
        let found = chat.first { one in
            let query = one["query"] as? [String: Any] ?? [:]
            return ["rev", "before", "from"].allSatisfy { query[$0].map { "\($0)" } == asked($0) }
        }
        return (found ?? chat[0])["answer"] as? [String: Any] ?? [:]
    }

    // MARK: - The samples

    static func sample<T>(_ name: String, _ type: T.Type) throws -> T {
        let url = try XCTUnwrap(Bundle(for: ProjectDaemon.self).url(forResource: name, withExtension: "json", subdirectory: "testdata"), "no sample \(name).json")
        // The last minute of the samples is 10:45, and 11:00 where there are suggestions.
        let text = moved(try String(contentsOf: url, encoding: .utf8), last: name.hasPrefix("view-suggested") ? "2027-01-02T11:00:30Z" : "2027-01-02T10:45:00Z")
        let object = try JSONSerialization.jsonObject(with: Data(text.utf8))
        return try XCTUnwrap(object as? T)
    }

    private static let clock = ISO8601DateFormatter()
    private static var now: String { clock.string(from: Date()) }

    private static func moved(_ text: String, last: String) -> String {
        guard let last = clock.date(from: last) else { return text }
        let by = Date().timeIntervalSince(last)
        let pattern = #/"(2027-01-02T\d\d:\d\d:\d\dZ)"/#
        return text.replacing(pattern) { match in
            "\"" + (clock.date(from: String(match.1)).map { clock.string(from: $0.addingTimeInterval(by)) } ?? String(match.1)) + "\""
        }
    }

    private static func json(_ object: [String: Any]) -> String {
        (try? JSONSerialization.data(withJSONObject: object)).map { String(decoding: $0, as: UTF8.self) } ?? "{}"
    }

    private static func view(_ stage: Stage) throws -> [String: Any] {
        var view = try sample(stage == .stopped ? "view-stopped" : stage == .suggested ? "view-suggested" : "view", [String: Any].self)
        func without(_ question: Bool, _ decision: Bool) {
            if question {
                view["question_ids"] = [String]()
                view["asks"] = ["run": "l2", "title": "", "role": "lead"]
                view["runs"] = (view["runs"] as? [[String: Any]])?.filter { $0["id"] as? String != "t3" }
            }
            if decision {
                view["decisions"] = [[String: Any]]()
                view["open_decision"] = nil
            }
        }
        switch stage {
        case .none, .stopped, .permission, .suggested:
            break
        case .decision:
            without(true, false)
            view["needs_you"] = 1
            view["line"] = "The lead needs you · 1 working"
        case .working:
            without(true, true)
            view["asks"] = nil
            view["needs_you"] = 0
            view["line"] = "1 working · 2 returned"
            view["line_kind"] = "working"
        case .ready, .held:
            without(true, true)
            view["asks"] = nil
            view["runs"] = (view["runs"] as? [[String: Any]])?.filter { $0["status"] as? String == "returned" }
            view["events"] = (view["events"] as? [[String: Any]])?.filter { !["t3", "t4", "t5"].contains($0["run"] as? String) }
            view.merge(try sample(stage == .ready ? "head-ready" : "head-quota", [String: Any].self)) { $1 }
            view["steps"] = nil
        case .empty:
            view = try Self.view(.starting)
            view.merge(["not_started": true, "line": "Not started", "line_kind": "ready", "goal": "", "events": [[String: Any]](),
                        "lead": ["run": "l1", "pane_id": "", "kind": "claude", "state": "idle", "number": 1] as [String: Any]]) { $1 }
        case .starting:
            view.merge(["line": "The lead is starting", "line_kind": "working", "needs_you": 0, "results": 0, "question_ids": [String](),
                        "threads": ["working": 0, "waiting": 0, "returned": 0], "runs": [[String: Any]](), "decisions": [[String: Any]](),
                        "notes": [[String: Any]](), "waiting": ["reports": 0, "why": ""], "last_at": now,
                        "lead": ["run": "l1", "pane_id": "w3:p6", "kind": "claude", "state": "working", "number": 1] as [String: Any],
                        "events": [["n": 1, "at": now, "kind": "lead", "run": "l1", "say": "The lead started."] as [String: Any]]]) { $1 }
            for left in ["open_decision", "asks", "steps", "say", "state_note", "left_out", "leads"] { view[left] = nil }
        }
        return view
    }

    private static let agents: String = {
        func agent(_ pane: String, _ alias: String, _ state: String, _ role: String) -> String {
            #"{"pane_id":"\#(pane)","alias":"\#(alias)","kind":"claude","state":"\#(state)","project":{"id":"p3k9",\#(role)}}"#
        }
        return "[" + [
            agent("w3:p6", "claude-1", "working", #""role":"lead""#),
            agent("w6:p1", "claude-3", "blocked", #""role":"thread","thread":"t3""#),
            agent("w3:p7", "claude-4", "working", #""role":"thread","thread":"t4""#),
        ].joined(separator: ",") + "]"
    }()
}

private extension XCTestCase {
    var isPad: Bool { UIDevice.current.userInterfaceIdiom == .pad }

    /// From the list, as a person does.
    func openProject(_ app: XCUIApplication, file: StaticString = #filePath, line: UInt = #line) {
        if !isPad { showAgentsPane(app, file: file, line: line) }
        // A project that needs you is a card, whose name opens it; the others are rows.
        let card = app.buttons["project.ask.open"].firstMatch
        let row = app.buttons[isPad ? "sidebar.project.p3k9" : "flock.project.p3k9"].firstMatch
        let either = NSPredicate { _, _ in card.exists || row.exists }
        _ = XCTWaiter().wait(for: [XCTNSPredicateExpectation(predicate: either, object: nil)], timeout: 20)
        tapWhenTappable(row.exists ? row : card, "the project in the list", file: file, line: line)
        XCTAssertTrue(app.descendants(matching: .any)["project.page.p3k9"].waitForExistence(timeout: 15), "the page did not open", file: file, line: line)
    }
}

final class ProjectsUITests: UITestCase {
    override func setUpWithError() throws { continueAfterFailure = false }

    // ui-only: the keyboard over the sheet, the folder page pushed in it, and that the sheet makes way for the page.
    func testAProjectStartsAfterARefusalWithTheSameWords() throws {
        let daemon = try ProjectDaemon(.none, refusals: 1)
        defer { daemon.stub.stop() }
        let app = try daemon.launch()
        showAgentsPane(app)
        tapWhenTappable(app.buttons["projects.new"].firstMatch, "New project", timeout: 20)
        let goal = app.descendants(matching: .any)["newProject.goal"].firstMatch
        let start = app.buttons["newProject.start"].firstMatch
        typeWhenFocused(goal, "Move the garden site")
        XCTAssertTrue(start.exists)
        XCTAssertFalse(start.isEnabled, "no folder yet")
        tapWhenTappable(app.buttons["newProject.folder"].firstMatch, "Choose a folder")
        tapWhenTappable(app.buttons["projectFolders.browse"].firstMatch, "Another folder")
        tapWhenTappable(app.buttons["folders.root.garden"], "the root ~/garden")
        tapWhenTappable(app.buttons["folders.use"], "Use this folder")
        tapWhenTappable(start, "Start")
        XCTAssertTrue(app.descendants(matching: .any)["newProject.error"].waitForExistence(timeout: 10), "the refusal stands in the sheet")
        XCTAssertEqual(goal.value as? String, "Move the garden site", "what was written stays")
        tapWhenTappable(start, "Start again")
        XCTAssertTrue(app.descendants(matching: .any)["project.page.p3k9"].waitForExistence(timeout: 15), "Start opens the project")
        XCTAssertFalse(start.exists, "the sheet is gone")
        let starts = daemon.posted("/api/projects")
        XCTAssertEqual(starts.count, 2, "one start for each tap")
        XCTAssertTrue(starts.last?.contains("Move the garden site") == true, starts.last ?? "")
    }

    // ui-only: the card over the field at a real size, that it takes a touch once it stands still, and a real double tap.
    func testADecisionIsAnsweredOnceWithOneTap() throws {
        let daemon = try ProjectDaemon(.decision)
        defer { daemon.stub.stop() }
        let app = try daemon.launch()
        openProject(app)
        let keep = app.buttons["project.decision.1.option.0"].firstMatch
        XCTAssertTrue(keep.waitForExistence(timeout: 15))
        let enabled = XCTNSPredicateExpectation(predicate: NSPredicate(format: "isEnabled == true"), object: keep)
        XCTAssertEqual(XCTWaiter().wait(for: [enabled], timeout: 10), .completed, "the card never took a touch")
        daemon.stub.postDelay = 3 // the answer is still out when the second tap lands
        let point = keep.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5))
        point.tap()
        point.tap()
        // The answer is a row of the conversation now, and the card is gone.
        let row = app.descendants(matching: .any)["project.row.90"].firstMatch
        XCTAssertTrue(row.waitForExistence(timeout: 20), "the answer is not in the conversation")
        XCTAssertFalse(keep.exists)
        let answers = daemon.posted("/decisions/1")
        XCTAssertEqual(answers.count, 1)
        XCTAssertEqual(answers.first?.filter { $0 != " " }, #"{"option":0}"#)
    }

    // ui-only: a result drawn in the conversation's list can be reached by scrolling and opens its sheet, and the way back.
    func testAResultOpensFromTheConversation() throws {
        let daemon = try ProjectDaemon(.working)
        defer { daemon.stub.stop() }
        let app = try daemon.launch()
        openProject(app)
        let result = app.buttons["project.row.8"].firstMatch
        let page = app.descendants(matching: .any)["project.page.p3k9"].firstMatch
        for _ in 0 ..< 12 where !result.waitUntilTappable(timeout: 2) { page.swipeDown(velocity: .slow) }
        tapWhenTappable(result, "the result of Check the links")
        let words = app.staticTexts["project.result.text"].firstMatch
        XCTAssertTrue(words.waitForExistence(timeout: 10))
        XCTAssertEqual(words.label, "Two dead links.")
        tapWhenTappable(app.buttons["project.sheet.close"].firstMatch, "Close")
        XCTAssertTrue(app.buttons["project.status"].firstMatch.waitUntilTappable(timeout: 10), "the page is back")
    }
}

/// The threads a lead suggests, on the daemon's own samples.
final class SuggestedThreadsUITests: UITestCase {
    override func setUpWithError() throws { continueAfterFailure = false }

    private func any(_ app: XCUIApplication, _ id: String) -> XCUIElement { app.descendants(matching: .any)[id].firstMatch }

    private func openCard(_ daemon: ProjectDaemon) throws -> XCUIApplication {
        let app = try daemon.launch()
        openProject(app)
        XCTAssertTrue(app.buttons["project.card.start"].firstMatch.waitUntilTappable(timeout: 20), "the card stands in the conversation")
        return app
    }

    /// Catches a box whose tap opens the page of the row, two starts of one double tap, a second tap that lands on
    /// the row that moved under it, and a card that keeps its boxes when the threads run.
    // ui-only: boxes inside a row that is a button itself, drawn in the conversation's cells, and a real double tap.
    func testWhatIsTickedStartsOnce() throws {
        let daemon = try ProjectDaemon(.suggested)
        defer { daemon.stub.stop() }
        let app = try openCard(daemon)
        let start = app.buttons["project.card.start"].firstMatch
        XCTAssertEqual(start.label, "Start 2 threads")
        tapWhenTappable(app.buttons["project.tick.s5"].firstMatch, "the box of Repair the two dead links")
        XCTAssertTrue(wait(start, label: "Start 1 thread"), "the tick is gone: \(start.label)")
        XCTAssertFalse(any(app, "project.brief.s5").exists, "a box opens nothing")
        daemon.stub.postDelay = 5
        let point = start.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5))
        point.tap()
        point.tap()
        XCTAssertFalse(start.isEnabled, "nothing starts while the first is on its way")
        XCTAssertTrue(app.buttons["project.tick.s4"].waitForNonExistence(timeout: 15), "it is a thread now, not a box")
        // The row says "Starting" before the computer does; this note comes only with the thread.
        XCTAssertTrue(wait(app.staticTexts["project.card.note"].firstMatch, label: "Only 1 more can run now."), "the project did not say that it runs")
        XCTAssertFalse(app.buttons["project.sheet.close"].exists, "the second tap opened a page")
        XCTAssertEqual(daemon.posted("/suggestions/2/start").map { $0.filter { $0 != " " } }, [#"{"items":["s4"]}"#])
        tapWhenTappable(app.buttons["project.suggestion.s4"].firstMatch, "the row of the thread")
        XCTAssertTrue(any(app, "project.threadSheet.t4").waitForExistence(timeout: 10), "its row opens the thread")
    }

    /// Catches a start that is sent again after a lost answer: two agents would do the same work.
    // ui-only: the card redraws in its cell while the phone looks again, and takes no second tap meanwhile.
    func testAStartWithoutAnAnswerIsNotRepeated() throws {
        let daemon = try ProjectDaemon(.suggested)
        defer { daemon.stub.stop() }
        daemon.suggestedStarts(.isLost, lostReads: 2)
        let app = try openCard(daemon)
        let start = app.buttons["project.card.start"].firstMatch
        start.tap()
        let note = app.staticTexts["project.card.note"].firstMatch
        XCTAssertTrue(wait(note, label: "No answer. Looking again…"), note.exists ? note.label : "no note")
        XCTAssertFalse(start.isEnabled)
        XCTAssertTrue(app.buttons["project.tick.s4"].waitForNonExistence(timeout: 30), "the project said that it runs")
        XCTAssertTrue(wait(note, label: "Only 1 more can run now."), note.label)
        XCTAssertEqual(daemon.posted("/suggestions/2/start").count, 1)
    }

    /// Catches words that replace what was being written, and a brief that stays when its thread has started.
    // ui-only: the keyboard comes up in the field after the sheet has closed, and the sheet turns into the thread's.
    func testTheBriefAsksForAChangeOrStartsOne() throws {
        let daemon = try ProjectDaemon(.suggested)
        defer { daemon.stub.stop() }
        let app = try openCard(daemon)
        let row = app.buttons["project.suggestion.s4"].firstMatch
        tapWhenTappable(row, "Redirect the old addresses")
        XCTAssertTrue(any(app, "project.brief.s4").waitForExistence(timeout: 10))
        tapWhenTappable(app.buttons["project.brief.change"].firstMatch, "Ask for a change")
        XCTAssertTrue(app.keyboards.firstMatch.waitForExistence(timeout: 10), "the field has the keyboard")
        XCTAssertEqual(any(app, "project.composer").value as? String, "About “Redirect the old addresses”: ")
        tapWhenTappable(row, "the row again")
        tapWhenTappable(app.buttons["project.brief.start"].firstMatch, "Start this one")
        XCTAssertTrue(any(app, "project.threadSheet.t4").waitForExistence(timeout: 15), "its page is the thread's now")
        XCTAssertEqual(daemon.posted("/suggestions/2/start").map { $0.filter { $0 != " " } }, [#"{"items":["s4"]}"#])
    }

    /// Catches a page of a thread that says it needs you and has nothing to press.
    // ui-only: the question's card in the thread's sheet takes a real touch once it stands still.
    func testTheQuestionIsAnsweredOnTheThreadsPage() throws {
        let daemon = try ProjectDaemon(.permission)
        defer { daemon.stub.stop() }
        let app = try daemon.launch()
        openProject(app)
        if !isPad {
            // Under the open list of threads the chat's rows took VoiceOver's touch.
            XCTAssertTrue(app.buttons["project.live.t4"].waitForExistence(timeout: 15))
            tapWhenTappable(app.buttons["project.status"].firstMatch, "the line")
            XCTAssertTrue(app.buttons["project.thread.t4"].firstMatch.waitUntilTappable(timeout: 10), "a row of the list is the one under the finger")
            XCTAssertFalse(app.buttons["project.live.t4"].exists)
            tapWhenTappable(app.buttons["project.status"].firstMatch, "the line again")
        }
        let next = app.buttons["project.ask.next"].firstMatch
        let asker = app.buttons.matching(NSPredicate(format: "label == 'Open the thread New header'")).firstMatch
        // The lead's own question is older, and stands first.
        if !asker.waitForExistence(timeout: 5) { tapWhenTappable(next, "the next question") }
        tapWhenTappable(asker, "who asks")
        XCTAssertTrue(any(app, "project.thread.permission.card").waitForExistence(timeout: 10), "the question stands on its page")
        let yes = app.buttons["project.thread.permission.option.1"].firstMatch
        let enabled = XCTNSPredicateExpectation(predicate: NSPredicate(format: "isEnabled == true"), object: yes)
        XCTAssertEqual(XCTWaiter().wait(for: [enabled], timeout: 10), .completed, "the card never took a touch")
        yes.tap()
        let answered = NSPredicate { _, _ in daemon.stub.answerBodies().count == 1 }
        XCTAssertEqual(XCTWaiter().wait(for: [XCTNSPredicateExpectation(predicate: answered, object: nil)], timeout: 10), .completed)
        XCTAssertTrue(daemon.stub.answerBodies()[0].contains("act-12"), daemon.stub.answerBodies()[0])
    }

    private func wait(_ element: XCUIElement, label: String) -> Bool {
        let says = XCTNSPredicateExpectation(predicate: NSPredicate { _, _ in element.exists && element.label == label }, object: nil)
        return XCTWaiter().wait(for: [says], timeout: 15) == .completed
    }
}

/// Pictures of the main boards (dev/design/0026-projects.md), in the appearance and the text size of the
/// simulator; on an iPad they are the iPad's. Runs only when asked:
///
///     xcodebuild … test -only-testing:SheepdogUITests/ProjectShotsUITests \
///       TEST_RUNNER_SHEEPDOG_PROJECT_SHOTS=<directory> TEST_RUNNER_SHEEPDOG_SHOTS_SUFFIX=light
final class ProjectShotsUITests: UITestCase {
    private let environment = ProcessInfo.processInfo.environment

    override func setUpWithError() throws {
        continueAfterFailure = false
        guard environment["SHEEPDOG_PROJECT_SHOTS"] != nil else { throw XCTSkip("set SHEEPDOG_PROJECT_SHOTS to take the pictures") }
    }

    // ui-only: pictures.
    func testListAndNewProject() throws {
        try with(.none, refusals: 1) { app in
            if !isPad { showAgentsPane(app) }
            XCTAssertTrue(app.buttons["projects.new"].firstMatch.waitForExistence(timeout: 20))
            shot("agents-empty")
            app.buttons["projects.new"].firstMatch.tap()
            typeWhenFocused(app.descendants(matching: .any)["newProject.goal"].firstMatch, "Move the garden site to the new theme and check every page.")
            shot("new")
            tapWhenTappable(app.buttons["newProject.folder"].firstMatch, "Choose a folder")
            tapWhenTappable(app.buttons["projectFolders.garden"].firstMatch, "garden")
            tapWhenTappable(app.buttons["newProject.start"].firstMatch, "Start")
            XCTAssertTrue(app.descendants(matching: .any)["newProject.error"].waitForExistence(timeout: 10))
            shot("new-refused")
        }
        try with(.decision) { app in
            if !isPad { showAgentsPane(app) }
            let id = isPad ? "sidebar.project.p3k9" : "flock.project.p3k9"
            XCTAssertTrue(app.descendants(matching: .any)[id].firstMatch.waitForExistence(timeout: 20))
            shot("agents")
        }
    }

    // ui-only: pictures.
    func testPages() throws {
        let stages: [(ProjectDaemon.Stage, String, until: String)] = [
            (.starting, "starting", "project.row.leave"), (.working, "page", "agentChat.assistant"),
            (.permission, "permission", "project.status"), (.stopped, "stopped", "project.stopResult"),
            (.held, "held", "project.stopResult"), (.ready, "ready", "project.row.foot"),
        ]
        for (stage, name, until) in stages {
            try with(stage) { app in
                openProject(app)
                XCTAssertTrue(app.descendants(matching: .any)[until].firstMatch.waitForExistence(timeout: 15), name)
                shot(name)
            }
        }
    }

    // ui-only: pictures.
    func testWhatOpensFromThePage() throws {
        try with(.decision) { app in
            openProject(app)
            let other = app.buttons["project.decision.1.else"].firstMatch
            XCTAssertTrue(other.waitForExistence(timeout: 15))
            shot("decision")
            tapWhenTappable(other, "Say something else")
            XCTAssertTrue(app.buttons["project.answer.back"].firstMatch.waitForExistence(timeout: 10))
            shot("decision-own-words")
            tapWhenTappable(app.buttons["project.answer.back"].firstMatch, "Back to the answers")
            // On an iPad with room the threads stand beside the text.
            let line = app.buttons["project.status"].firstMatch
            if line.exists, line.isTappable { line.tap() }
            XCTAssertTrue(app.buttons["project.thread.t2"].firstMatch.waitForExistence(timeout: 10))
            shot("threads")
            for (thread, name) in [("t4", "thread"), ("t2", "thread-result")] {
                let row = app.buttons["project.thread.\(thread)"].firstMatch
                if !row.exists { tapWhenTappable(line, "the line") }
                tapWhenTappable(row, "the thread \(thread)")
                XCTAssertTrue(app.descendants(matching: .any)["project.threadSheet.\(thread)"].waitForExistence(timeout: 10))
                shot(name)
                tapWhenTappable(app.buttons["project.sheet.close"].firstMatch, "Close")
            }
            let notes = app.buttons["project.notes"].firstMatch
            if !notes.exists { tapWhenTappable(line, "the line") }
            tapWhenTappable(notes, "Results and notes")
            XCTAssertTrue(app.buttons["project.sheet.close"].firstMatch.waitForExistence(timeout: 10))
            shot("results")
            tapWhenTappable(app.buttons["project.sheet.close"].firstMatch, "Close")
            tapWhenTappable(app.buttons["project.menu"].firstMatch, "the menu")
            XCTAssertTrue(app.buttons["Project settings"].firstMatch.waitForExistence(timeout: 10))
            shot("menu")
        }
    }

    private func with(_ stage: ProjectDaemon.Stage, refusals: Int = 0, _ body: (XCUIApplication) throws -> Void) throws {
        let daemon = try ProjectDaemon(stage, refusals: refusals)
        defer { daemon.stub.stop() }
        let app = try daemon.launch()
        try body(app)
        app.terminate()
    }

    private func shot(_ name: String) {
        sleep(1) // sleep-ok: a picture of a page at rest.
        guard let directory = environment["SHEEPDOG_PROJECT_SHOTS"] else { return }
        let file = "project-\(name)-\(isPad ? "ipad-" : "")\(environment["SHEEPDOG_SHOTS_SUFFIX"] ?? "light").png"
        let picture = XCUIScreen.main.screenshot()
        let attachment = XCTAttachment(screenshot: picture)
        attachment.name = file
        attachment.lifetime = .keepAlways
        add(attachment)
        try? picture.pngRepresentation.write(to: URL(fileURLWithPath: directory).appendingPathComponent(file))
    }
}
