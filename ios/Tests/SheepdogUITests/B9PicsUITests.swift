import XCTest

/// Pictures of batch 9 beside their boards, throw-away.
final class B9PicsUITests: UITestCase {
    private let env = ProcessInfo.processInfo.environment
    private var app: XCUIApplication!
    private var daemons: [ProjectDaemon] = []
    private var isPad: Bool { UIDevice.current.userInterfaceIdiom == .pad }
    private var large: Bool { env["B9_LARGE"] == "1" }

    override func setUpWithError() throws {
        continueAfterFailure = true
        executionTimeAllowance = 600
        if isPad { XCUIDevice.shared.orientation = .landscapeLeft }
    }

    override func tearDownWithError() throws {
        for daemon in daemons { daemon.stub.stop() }
        daemons = []
        if isPad { XCUIDevice.shared.orientation = .portrait }
    }

    // MARK: - Tools

    private var dir: URL { URL(fileURLWithPath: env["B9_SHOTS"] ?? NSTemporaryDirectory()) }
    private var tail: String { (isPad ? "ipad" : "iphone") + "-" + (env["B9_LOOK"] ?? "light") + (large ? "-xxxl" : "") }

    private func note(_ line: String, _ file: String = "missed") {
        let url = dir.appendingPathComponent("\(file)-\(tail).txt")
        let data = Data((line + "\n").utf8)
        if let h = try? FileHandle(forWritingTo: url) { h.seekToEndOfFile(); h.write(data); try? h.close() } else { try? data.write(to: url) }
    }

    private func shot(_ name: String, wait: TimeInterval = 1.2, tree: Bool = true) {
        Thread.sleep(forTimeInterval: wait)
        let image = XCUIScreen.main.screenshot().image
        let format = UIGraphicsImageRendererFormat()
        format.scale = image.scale
        let upright = UIGraphicsImageRenderer(size: image.size, format: format).pngData { _ in image.draw(in: CGRect(origin: .zero, size: image.size)) }
        try? upright.write(to: dir.appendingPathComponent("\(name)-\(tail).png"))
        guard tree, let root = try? app.snapshot() else { return }
        var lines: [String] = []
        let screen = root.frame
        func look(_ e: XCUIElementSnapshot) {
            let f = e.frame
            if f.minX.isFinite, f.intersects(screen), !e.label.isEmpty || e.elementType == .button {
                let button = [.button, .switch, .textField, .link].contains(e.elementType)
                let small = button && (f.width < 43.5 || f.height < 43.5) ? " SMALL" : ""
                if button || e.elementType == .staticText {
                    let value = (e.value as? String).map { " = \($0.prefix(60))" } ?? ""
                    lines.append("\(button ? "B" : "t") [\(Int(f.minX)),\(Int(f.minY)) \(Int(f.width))x\(Int(f.height))]\(small)\(e.isEnabled ? "" : " off") \(e.identifier) | \(e.label.prefix(160))\(value)")
                }
            }
            e.children.forEach(look)
        }
        look(root)
        note("== \(name)\n" + lines.joined(separator: "\n"), "tree")
    }

    @discardableResult
    private func tap(_ e: XCUIElement, _ what: String, _ timeout: TimeInterval = 10) -> Bool {
        guard e.waitUntilTappable(timeout: timeout) else { note("no tap: \(what)"); return false }
        e.tap()
        return true
    }

    @discardableResult
    private func see(_ e: XCUIElement, _ what: String, _ timeout: TimeInterval = 10) -> Bool {
        let there = e.waitForExistence(timeout: timeout)
        if !there { note("not there: \(what)") }
        return there
    }

    private func any(_ id: String) -> XCUIElement { app.descendants(matching: .any)[id].firstMatch }
    private func button(_ id: String) -> XCUIElement { app.buttons[id].firstMatch }
    private func back() { _ = tap(app.navigationBars.buttons.element(boundBy: 0), "back") }


    private func open(_ stage: ProjectDaemon.Stage, _ changes: ((inout [String: Any]) -> Void)? = nil, others: [[String: Any]] = [], page: Bool = true) throws -> ProjectDaemon {
        for daemon in daemons { daemon.stub.stop() }
        daemons = []
        let daemon = try ProjectDaemon(stage)
        daemon.stub.enableEvents = true
        if let changes { daemon.change(changes) }
        daemon.others = others
        daemons = [daemon]
        app?.terminate()
        app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogComputers", "\(daemon.name)=\(try daemon.stub.start())"]
            + (large ? ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"] : [])
        app.launch()
        if !isPad { showAgentsPane(app) }
        guard page else { Thread.sleep(forTimeInterval: 2); return daemon }
        let card = button("project.ask.open"), row = button(isPad ? "sidebar.project.p3k9" : "flock.project.p3k9")
        for _ in 0 ..< 20 where !card.exists && !row.exists { Thread.sleep(forTimeInterval: 1) }
        tap(row.exists ? row : card, "project")
        _ = see(any("project.page.p3k9"), "page")
        Thread.sleep(forTimeInterval: 1)
        return daemon
    }

    /// The end of the text shows first, and large text is long: look up first, then down.
    private func reach(_ e: XCUIElement) -> XCUIElement {
        let start = app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.45))
        for step in 0 ..< 44 {
            if e.exists, e.isTappable { return e }
            start.press(forDuration: 0.05, thenDragTo: start.withOffset(CGVector(dx: 0, dy: step < 18 ? 190 : -190)), withVelocity: .slow, thenHoldForDuration: 0.1)
        }
        return e
    }
    private func down(_ e: XCUIElement) -> XCUIElement {
        for _ in 0 ..< 24 where !(e.exists && e.isTappable) {
            app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).press(forDuration: 0.05, thenDragTo: app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.28)), withVelocity: .slow, thenHoldForDuration: 0.1)
        }
        return e
    }
    private func close() { tap(button("project.sheet.close"), "close"); Thread.sleep(forTimeInterval: 1) }
    private func keyboardAway() {
        let keyboard = app.keyboards.firstMatch
        if keyboard.exists, keyboard.frame.height > 150, keyboard.frame.minY < app.frame.maxY - 150 { any("project.page.p3k9").swipeDown(velocity: .slow); Thread.sleep(forTimeInterval: 1); app.swipeUp() }
    }
    /// A tall page or sheet in pieces.
    private func pieces(_ name: String, _ count: Int = 3) {
        shot(name)
        guard large else { return }
        for n in 1 ... count { app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.7)).press(forDuration: 0.05, thenDragTo: app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.2)), withVelocity: .slow, thenHoldForDuration: 0.1); shot("\(name)-\(n + 1)", wait: 0.8, tree: false) }
    }

    // ui-only: pictures.
    func testACard() throws {
        let daemon = try open(.suggested)
        _ = see(button("project.card.start"), "start")
        shot("card")
        if large { any("project.page.p3k9").swipeDown(velocity: .slow); shot("card-up", tree: false); any("project.page.p3k9").swipeDown(velocity: .slow); shot("card-up2", tree: false); app.swipeUp(); app.swipeUp() }
        tap(reach(button("project.suggestion.s4")), "s4")
        _ = see(any("project.brief.s4"), "brief")
        pieces("brief", 5)
        tap(large ? down(button("project.brief.change")) : button("project.brief.change"), "change")
        shot("change")
        keyboardAway()
        daemon.stub.postDelay = 12
        tap(reach(button("project.card.start")), "start")
        shot("way")
        Thread.sleep(forTimeInterval: 13)
        shot("started")
        tap(reach(button("project.suggestion.s4")), "t4")
        _ = see(any("project.threadSheet.t4"), "t4 sheet")
        shot("started-thread")
        close()
        tap(reach(button("project.suggestion.s5")), "s5")
        _ = see(any("project.brief.s5"), "s5 brief")
        shot("failed-brief")
    }

    // ui-only: pictures.
    func testBOld() throws {
        _ = try open(.suggested)
        _ = see(button("project.card.start"), "start")
        let page = any("project.page.p3k9")
        let old = app.buttons.matching(NSPredicate(format: "label CONTAINS 'threads suggested, 1 started' OR label CONTAINS '2 threads suggested'")).firstMatch
        for _ in 0 ..< 12 where !old.isTappable { page.swipeDown(velocity: .slow) }
        shot("old-folded")
        tap(old, "old card")
        shot("old-open")
        tap(large ? reach(button("project.suggestion.s3")) : button("project.suggestion.s3"), "s3")
        _ = see(button("project.brief.again"), "old brief")
        shot("old-brief")
        tap(large ? down(button("project.brief.again")) : button("project.brief.again"), "again")
        shot("old-again")
    }

    // ui-only: pictures.
    func testCTrouble() throws {
        let daemon = try open(.suggested)
        daemon.suggestedStarts(.isLost, lostReads: 200)
        _ = see(button("project.card.start"), "start")
        Thread.sleep(forTimeInterval: 1)
        tap(reach(button("project.card.start")), "start")
        Thread.sleep(forTimeInterval: 2)
        shot("no-answer")
        let other = try open(.suggested)
        _ = see(button("project.card.start"), "start")
        other.stub.cut = true
        Thread.sleep(forTimeInterval: 45)
        shot("offline")
        _ = try open(.suggested) { view in
            view["lead"] = ["run": "l1", "pane_id": "w3:p2", "kind": "claude", "state": "gone", "number": 1] as [String: Any]
            view["line"] = "The lead is not running"; view["line_kind"] = "gone"; view["group"] = "you"
            var cards = view["suggestions"] as? [[String: Any]] ?? []
            cards[cards.count - 1]["blocked"] = "The lead is not running. Open it again first."
            view["suggestions"] = cards
        }
        shot("gone", wait: 3)
    }

    // ui-only: pictures.
    func testDQuestion() throws {
        _ = try open(.permission)
        shot("question-page", wait: 2)
        let asker = app.buttons.matching(NSPredicate(format: "identifier == 'project.ask.open' AND label == 'Open the thread New header'")).firstMatch
        if !asker.waitForExistence(timeout: 4) { tap(large ? reach(button("project.ask.next")) : button("project.ask.next"), "next") }
        shot("question-thread")
        tap(large ? reach(asker) : asker, "asker")
        _ = see(any("project.threadSheet.t3"), "t3")
        pieces("question-sheet", 2)
        close()
        _ = try open(.permission) { view in Self.steps(&view) }
        sheet("t4", "question-other")
    }

    private static func steps(_ view: inout [String: Any]) {
        view["runs"] = (view["runs"] as? [[String: Any]])?.map { run in
            guard run["id"] as? String == "t3" else { return run }
            var run = run
            run["steps"] = [("Move the logo", true), ("Build the menu", true), ("Add the slider", false), ("Check it at phone width", false)].map { ["text": $0.0, "done": $0.1] as [String: Any] }
            run["done"] = 2; run["of"] = 4; run["now"] = "Add the slider"
            return run
        }
    }

    private func sheet(_ thread: String, _ name: String) {
        let row = button("project.thread.\(thread)")
        if !row.exists { tap(large ? reach(button("project.status")) : button("project.status"), "line") }
        tap(large ? down(row) : row, thread)
        _ = see(any("project.threadSheet.\(thread)"), thread)
        pieces(name, 5)
        close()
    }

    // ui-only: pictures.
    func testEFeet() throws {
        func ended(_ status: String, _ by: String) -> (inout [String: Any]) -> Void {
            { view in
                Self.steps(&view)
                view["runs"] = (view["runs"] as? [[String: Any]])?.map { run in
                    guard run["id"] as? String == "t3" else { return run }
                    var run = run
                    run["status"] = status; run["ended_by"] = by; run["ended"] = run["started"]; run["question_id"] = ""
                    return run
                }
            }
        }
        _ = try open(.working, { Self.steps(&$0) })
        shot("live")
        let line = button("project.status")
        if line.exists, line.isTappable { line.tap() }
        shot("threads")
        sheet("t1", "foot-done")
        sheet("t2", "foot-returned")
        sheet("t4", "foot-working")
        for (status, by) in [("stopped", "owner"), ("silent", ""), ("failed", "")] {
            _ = try open(.permission, ended(status, by))
            sheet("t3", "foot-\(status)")
        }
    }

    // ui-only: pictures.
    func testFLists() throws {
        let heads = try ProjectDaemon.sample("states", [[String: Any]].self)
        func head(_ state: String, _ id: String, _ name: String, _ say: String) -> [String: Any] {
            var head = heads.first { $0["name"] as? String == state }?["head"] as? [String: Any] ?? [:]
            head["id"] = id; head["name"] = name
            head["say"] = say
            return head
        }
        let others = [head("ready with new results", "p2", "Pricing page", "The page has a plan for each size of team."),
                      head("threads work", "p4", "家庭相册整理", "已经分好 2019 到 2023 年。"),
                      head("stopped", "p6", "Old shop", "The pages are copied, not checked."),
                      head("a restart", "p5", "Price list", "The sheet has all 40 prices."),
                      head("a thread went quiet", "p7", "Invoice import", "All invoices of 2026 are in the sheet.")]
        _ = try open(.permission, others: others, page: false)
        pieces("list", 4)
        if !isPad, !large { app.swipeUp(); shot("list-end") }
    }

    // ui-only: pictures.
    func testGManyThreads() throws {
        _ = try open(.working) { view in
            let names = ["Start page on old phones", "Photo pages on old phones", "Forms on old phones", "Blog on old phones", "Print on old phones"]
            guard let base = (view["runs"] as? [[String: Any]])?.first(where: { $0["id"] as? String == "t4" }) else { return }
            view["runs"] = names.enumerated().map { n, name in
                var run = base
                run["id"] = "t\(n + 1)"; run["title"] = name
                if n == 1 { run["steps"] = [[String: Any]](); run["of"] = 0; run["done"] = 0 }
                if n == 2 { run["status"] = "starting"; run["steps"] = [[String: Any]](); run["of"] = 0; run["done"] = 0 }
                return run
            }
            view["events"] = names.indices.map { ["n": $0 + 1, "at": base["started"] ?? "", "kind": "started", "run": "t\($0 + 1)", "say": "started."] as [String: Any] }
            view["line"] = "5 working"; view["threads"] = ["working": 5, "waiting": 0, "returned": 0]; view["steps"] = ["done": 4, "of": 8]
        }
        shot("many")
        tap(button("project.live.more"), "more")
        shot("many-open")
    }

    // ui-only: pictures.
    func testHElsewhere() throws {
        let daemon = try open(.suggested)
        tap(reach(button("project.suggestion.s4")), "s4")
        _ = see(any("project.brief.s4"), "brief")
        let next = try ProjectDaemon.sample("view-suggested-started", [String: Any].self)
        daemon.change { $0 = next }
        _ = see(button("project.brief.thread"), "open the thread", 40)
        shot("elsewhere")
    }
}
