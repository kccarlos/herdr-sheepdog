import XCTest

/// A computer with one project, answered from the daemon's own samples (`internal/projects/testdata`),
/// moved in time so that the last thing in them was a minute ago.
final class ProjectDaemon {
    /// What the page shows. Each is a board of the design.
    enum Stage {
        case none, empty, starting, working, decision, permission, ready, stopped, held
    }

    let stub: StubDaemon
    private let lock = NSLock()
    private var view: [String: Any] = [:]
    private var exists = false
    private var refusals = 0
    /// So many first messages start no lead.
    private var failedStarts = 0
    private var bodies: [(path: String, body: String)] = []
    private let chat: [[String: Any]]
    private let started: [String: Any]
    private let empty: [String: Any]
    /// Where it makes new folders; nil as a Sheepdog up to 0.2.42.
    private let newFolders: [String]?
    let name: String

    /// `refusals`: so many starts are refused first, because another project works in the folder.
    /// `goalIsOptional`: false as a Sheepdog up to 0.2.40.
    init(_ stage: Stage, name: String = "Work Mac", refusals: Int = 0, failedStarts: Int = 0, goalIsOptional: Bool = true, folder: String = "garden",
         newFolders: [String]? = nil) throws {
        self.newFolders = newFolders
        (self.name, self.refusals, self.failedStarts) = (name, refusals, failedStarts)
        empty = try Self.view(.empty)
        started = try Self.view(.starting)
        switch stage {
        case .none, .empty, .starting: chat = []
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
        stub.helloFeatures = ["projects", "folders", "agent-actions"] + (goalIsOptional ? ["project-goal-optional", "new-agent-attachments"] : []) + (newFolders == nil ? [] : ["project-new-folder"])
        stub.spacesJSON = #"{"spaces":[],"folders":[{"name":"\#(folder)","path":"/Users/me/\#(folder)","git":true}],"kinds":[{"kind":"claude","name":"Claude Code"},{"kind":"codex","name":"Codex"}],"worktrees":true,"needs_access":[]}"#
        stub.projectsState = { [unowned self] in lock.withLock { exists ? "[\(Self.json(view))]" : "[]" } }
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

    private func answer(_ method: String, _ path: String, _ body: String) -> (Int, String) {
        let clean = String(path.prefix { $0 != "?" })
        if method == "POST" { bodies.append((clean, body)) }
        if clean == "/api/folders/new", let newFolders {
            let asked = URLComponents(string: path)?.queryItems ?? []
            let name = asked.first { $0.name == "name" }?.value, parent = asked.first { $0.name == "parent" }?.value ?? newFolders[0]
            guard let name else {
                return (200, Self.json(["parents": newFolders.map { ["path": $0, "display": $0.replacingOccurrences(of: "/Users/me", with: "~")] }, "parent": parent]))
            }
            return (200, Self.json(["parent": parent, "name": name, "path": "\(parent)/\(name)", "display": "x"]))
        }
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

    private static func sample<T>(_ name: String, _ type: T.Type) throws -> T {
        let url = try XCTUnwrap(Bundle(for: ProjectDaemon.self).url(forResource: name, withExtension: "json", subdirectory: "testdata"), "no sample \(name).json")
        let text = moved(try String(contentsOf: url, encoding: .utf8))
        let object = try JSONSerialization.jsonObject(with: Data(text.utf8))
        return try XCTUnwrap(object as? T)
    }

    private static let clock = ISO8601DateFormatter()
    private static var now: String { clock.string(from: Date()) }

    /// The samples' last minute is 10:45.
    private static func moved(_ text: String) -> String {
        guard let last = clock.date(from: "2027-01-02T10:45:00Z") else { return text }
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
        var view = try sample(stage == .stopped ? "view-stopped" : "view", [String: Any].self)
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
        case .none, .stopped, .permission:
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
