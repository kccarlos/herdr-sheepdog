import XCTest

/// A daemon with one waiting plan.
private final class PlanDaemon {
    let stub: StubDaemon
    private let lock = NSLock()
    private var state = "waiting", print = "f1", starts: [String] = []
    /// The first Start finds other words than the ones on screen.
    private var changes: Bool

    init(changes: Bool = false, name: String = "Work Mac") throws {
        self.changes = changes
        stub = try StubDaemon(.computer(name: name, agents: "[]", questions: "[]"))
        stub.helloFeatures = ["agent-actions", "plans"]
        stub.spacesJSON = #"{"spaces":[],"folders":[],"kinds":[{"kind":"claude","name":"Claude"}],"worktrees":true,"needs_access":[]}"#
        stub.plansHandler = { [unowned self] method, path, body in lock.withLock { answer(method, path, body) } }
    }

    /// The plan cannot be read until another device began to start it.
    var broken: Bool {
        get { lock.withLock { _broken } }
        set { lock.withLock { (_broken, state) = (newValue, newValue ? "waiting" : "starting") } }
    }
    private var _broken = false

    /// The plan needs one file, whose first upload is cut off.
    var listsAFile: Bool {
        get { lock.withLock { needsFile } }
        set { lock.withLock { needsFile = newValue } }
    }
    private var needsFile = false, uploads = 0

    var startBodies: [String] { lock.withLock { starts } }

    private func answer(_ method: String, _ path: String, _ body: String) -> (Int, String) {
        if path == "/api/plans" { return (200, #"{"protocol":1,"plans":[\#(plan(whole: false))]}"#) }
        if _broken { return (500, #"{"error":"broken"}"#) }
        if path.hasSuffix("/check") { return (200, #"{"recommend":"factory","reason":"The checks pass and there are 2 results to reach."}"#) }
        if path.contains("/files?for=1") {
            uploads += 1
            if uploads == 1 { return (408, #"{"error":"the upload took too long"}"#) }
        }
        if path.hasSuffix("/decline") { state = "declined" }
        if path.hasSuffix("/start") {
            starts.append(body)
            if changes {
                (changes, print) = (false, "f2")
                return (409, #"{"code":"plan_changed","error":"This is not the text on your screen."}"#)
            }
            state = "started"
            stub.factoryGraphs["notes-1"] = #"{"protocol":1,"project":"notes-1","folder":"/code/notes-app","tasks":[]}"#
            stub.factoryState = #"[{"id":"notes-1","name":"notes-app","goal":"Dark mode","state":"running","counts":{},"folder":"/code/notes-app"}]"#
        }
        return (200, plan(whole: true))
    }

    private func plan(whole: Bool) -> String {
        let steps = (1 ... 30).map { "Step \($0): change one more screen, then look at it in the dark." }.joined(separator: #"\n\n"#)
        let words = whole ? #","text":"Words \#(print).\n\n\#(steps)\n\nThe last words.","done_when":["it is dark","tests pass"],"fingerprint":"\#(print)\#(uploads > 1 ? "-file" : "")"\#(files)"# : ""
        return #"{"id":"pln-1","source":"claude.ai","folder":"/code/notes-app","folder_name":"notes-app","title":"Dark mode","state":"\#(state)","created_at":"2026-12-21T10:42:00Z","changed_at":"2026-12-21T10:42:00Z","project":"\#(state == "started" ? "notes-1" : "")"\#(words)}"#
    }

    /// The added file is what `-sheepdogPlanFile` gives.
    private var files: String {
        guard needsFile else { return "" }
        let added = #","added":[{"n":1,"name":"logo.png","bytes":7,"sha256":"48168fa99cb7e014e77dbf4af79fc5b2a50caac8e820883ea7326f88bc713ac9","type":"image/png","by":"person","for":1}]"#
        return #","files":[{"name":"logo.png","bytes":1200000,"note":"The logo for the start page."}]"# + (uploads > 1 ? added : "")
    }

    func launch(_ extra: [String] = []) throws -> XCUIApplication {
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogComputers", "Work Mac=\(try stub.start())"] + extra
        app.launch()
        return app
    }
}

private extension XCTestCase {
    /// Scrolls Factory clear of the buttons' bar: between the two buttons a row under it counts as hittable.
    func pickFactory(_ app: XCUIApplication) {
        let factory = app.buttons.matching(NSPredicate(format: "label BEGINSWITH 'Factory'")).firstMatch
        let start = app.buttons["plan.start"].firstMatch
        XCTAssertTrue(factory.waitForExistence(timeout: 10))
        for _ in 0 ..< 40 where factory.frame.maxY > start.frame.minY - 40 { app.swipeUp(velocity: .slow) }
        tapWhenTappable(factory, "Factory")
    }
}

final class PlanCardUITests: UITestCase {
    override func setUpWithError() throws { continueAfterFailure = false }

    // ui-only: the row, the sheet and its scroll to Start below a long plan at a real size, and a real double tap.
    func testAChangedPlanIsReadAgainAndADoubleTapStartsItOnce() throws {
        let daemon = try PlanDaemon(changes: true)
        defer { daemon.stub.stop() }
        let app = try daemon.launch()
        showAgentsPane(app)
        tapWhenTappable(app.buttons["plan.row.pln-1"].firstMatch, "the plan's row", timeout: 15)
        XCTAssertTrue(app.staticTexts["Words f1."].waitForExistence(timeout: 10))

        let start = app.buttons["plan.start"].firstMatch
        pickFactory(app)
        tapWhenTappable(scrollToVisible(app, start), "Start")
        XCTAssertTrue(app.staticTexts["plan.changed"].waitForExistence(timeout: 10))
        XCTAssertTrue(app.staticTexts["Words f2."].isHittable, "the new words are not on screen")

        pickFactory(app)
        daemon.stub.postDelay = 5 // the first Start is still out when the second tap lands
        let point = scrollToVisible(app, start).coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5))
        point.tap()
        point.tap()
        XCTAssertTrue(app.descendants(matching: .any)["factoryProject.board"].waitForExistence(timeout: 15), "Start opens the project")
        XCTAssertEqual(daemon.startBodies.map { $0.contains("f2") }, [false, true], "one start for each words shown")
    }

    // ui-only: the menu and the buttons of a file's row at a real size, and that Start stays on after an own file.
    func testAFileIsAddedAfterACutUploadAndStartStaysOn() throws {
        let daemon = try PlanDaemon()
        daemon.listsAFile = true
        defer { daemon.stub.stop() }
        let app = try daemon.launch(["-sheepdogPlanFile", "logo.png"])
        showAgentsPane(app)
        tapWhenTappable(app.buttons["plan.row.pln-1"].firstMatch, "the plan's row", timeout: 15)
        pickFactory(app)
        let start = app.buttons["plan.start"].firstMatch
        XCTAssertTrue(start.isEnabled, "a missing file stops Start")
        XCTAssertTrue(app.staticTexts["plan.missing"].exists)
        let add = app.buttons["plan.file.add.1"].firstMatch
        for _ in 0 ..< 20 where !add.isHittable { app.swipeDown(velocity: .slow) }
        let again = app.buttons["Try again to add logo.png, 7 bytes"].firstMatch
        tapWhenTappable(add, "Add")
        tapWhenTappable(app.buttons["plan.file.pick"].firstMatch, "File")
        tapWhenTappable(again, "Try again")
        XCTAssertTrue(app.buttons["Remove logo.png, 7 bytes"].firstMatch.waitForExistence(timeout: 10))
        XCTAssertFalse(again.exists)
        XCTAssertFalse(app.staticTexts["plan.missing"].exists)
        XCTAssertFalse(app.staticTexts["plan.changed"].exists)
        XCTAssertTrue(start.isEnabled, "an own file took the pick away")
        tapWhenTappable(start, "Start")
        XCTAssertTrue(app.descendants(matching: .any)["factoryProject.board"].waitForExistence(timeout: 15))
        XCTAssertEqual(daemon.startBodies.map { $0.contains("f1-file") }, [true])
    }
}

final class PlanNotificationUITests: UITestCase {
    override func setUpWithError() throws { continueAfterFailure = false }

    // ui-only: a launch by a notification's tap, where the app is not there yet, shows a sheet
    // for a computer that is not the current one, with its words read over that computer's link.
    func testALaunchFromAPlanNotificationShowsTheSecondComputersPlan() throws {
        let work = try StubDaemon(.computer(name: "Work Mac", agents: "[]", questions: "[]"))
        let home = try PlanDaemon(name: "Home Mac")
        defer { work.stop(); home.stub.stop() }
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations",
                               "-sheepdogComputers", "Work Mac=\(try work.start());Home Mac=\(try home.stub.start())",
                               "-sheepdogTapNotification", #"{"kind":"plan","plan_id":"pln-1","computer":"fixture-2"}"#]
        app.launch()
        XCTAssertTrue(app.staticTexts["Words f1."].waitForExistence(timeout: 15), "the tap did not open the plan")
        XCTAssertTrue(app.staticTexts.matching(NSPredicate(format: "label BEGINSWITH 'Home Mac'")).firstMatch.exists, "whose computer is it")
        XCTAssertEqual(work.requests("GET /api/plans"), 0, "the plan was asked of the current computer")
    }
}

final class LargeTextPlanCardUITests: UITestCase {
    override func setUpWithError() throws {
        continueAfterFailure = false
        guard UIDevice.current.userInterfaceIdiom == .phone else { throw XCTSkip("iPhone only") }
    }

    // ui-only: what is on screen next to a grey Start at the largest text, and what VoiceOver reads of a paragraph.
    func testAtTheLargestTextTheReasonIsByStartAndAParagraphSaysItsPlace() throws {
        let daemon = try PlanDaemon()
        defer { daemon.stub.stop() }
        let app = try daemon.launch(["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"])
        showAgentsPane(app)
        tapWhenTappable(app.buttons["plan.row.pln-1"].firstMatch, "the plan's row", timeout: 15)
        let first = app.staticTexts["Words f1."]
        XCTAssertTrue(first.waitForExistence(timeout: 10))
        XCTAssertEqual(first.value as? String, "part 2 of 36 of the plan")
        XCTAssertTrue(app.staticTexts["plan.pick"].isHittable, "nothing by Start says why it is grey")
        XCTAssertFalse(app.buttons["plan.start"].firstMatch.isEnabled)
    }
}

final class IPadPlanCardUITests: UITestCase {
    override func setUpWithError() throws {
        continueAfterFailure = false
        guard UIDevice.current.userInterfaceIdiom == .pad else { throw XCTSkip("iPad only") }
        XCUIDevice.shared.orientation = .landscapeLeft
        addTeardownBlock { @MainActor in XCUIDevice.shared.orientation = .portrait }
    }

    // ui-only: the iPad's All agents page with a plan and no agent, and the sheet over it, whose
    // buttons stay where they are when the checks answer late, also when the first read failed.
    func testAPlanShowsWithoutAgentsAndDeclineTakesItAway() throws {
        let daemon = try PlanDaemon()
        daemon.stub.holdSuffix = "/check"
        daemon.stub.enableEvents = true
        daemon.broken = true
        defer { daemon.stub.stop() }
        let app = try daemon.launch()
        tapWhenTappable(app.descendants(matching: .any)["sidebar.allAgents"].firstMatch, "All agents", timeout: 15)
        let row = app.buttons["plan.row.pln-1"].firstMatch
        tapWhenTappable(row, "the plan's row", timeout: 15)
        XCTAssertTrue(app.buttons["plan.retry"].waitForExistence(timeout: 10))
        daemon.broken = false
        daemon.stub.emitFactoryChanged(project: "x")
        let decline = app.buttons["plan.decline"].firstMatch
        let factory = app.buttons.matching(NSPredicate(format: "label BEGINSWITH 'Factory'")).firstMatch
        XCTAssertTrue(app.staticTexts["Words f1."].waitForExistence(timeout: 10))
        let before = scrollToVisible(app, decline, maxSwipes: 20).frame
        XCTAssertFalse(factory.exists, "something to pick before the checks answered")
        daemon.stub.releaseHeld()
        XCTAssertTrue(factory.waitForExistence(timeout: 10))
        XCTAssertEqual(decline.frame, before, "the late checks moved Decline")
        tapWhenTappable(decline, "Decline")
        XCTAssertTrue(row.waitForNonExistence(timeout: 10))
    }
}
