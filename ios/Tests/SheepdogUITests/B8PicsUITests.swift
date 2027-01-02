import XCTest

/// Pictures of batch 8 beside their boards, throw-away.
final class B8PicsUITests: UITestCase {
    private let env = ProcessInfo.processInfo.environment
    private var app: XCUIApplication!
    private var daemons: [ProjectDaemon] = []
    private var isPad: Bool { UIDevice.current.userInterfaceIdiom == .pad }
    private var large: Bool { env["B8_LARGE"] == "1" }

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

    private var dir: URL { URL(fileURLWithPath: env["B8_SHOTS"] ?? NSTemporaryDirectory()) }
    private var tail: String { (isPad ? "ipad" : "iphone") + "-" + (env["B8_LOOK"] ?? "light") + (large ? "-xxxl" : "") }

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


    private static let spaces = #"{"spaces":[{"id":"w1","name":"garden","path":"/Users/me/code/garden","git":true,"worktree":false,"agents":[{"pane_id":"w1:p1","alias":"claude-1","name":"claude-1","kind":"claude","state":"working"}],"shells":[],"commands":[]},{"id":"w2","name":"shop","path":"/Users/me/code/shop","git":true,"worktree":false,"agents":[],"shells":[],"commands":[]}],"folders":[{"name":"pricing","path":"/Users/me/code/pricing","git":true},{"name":"photos","path":"/Users/me/code/photos","git":true},{"name":"drafts","path":"/Users/me/Documents/drafts","git":false}],"kinds":[{"kind":"claude","name":"Claude Code","models":["opus","sonnet"],"efforts":["low","high"]},{"kind":"codex","name":"Codex"}],"worktrees":true,"needs_access":[]}"#
    private static let factory = #"[{"id":"f1","name":"shop","goal":"Pay with a saved card","state":"running","folder":"/Users/me/code/shop","counts":{"working":2,"done":4,"queued":3}}]"#

    private func computer(_ stage: ProjectDaemon.Stage, _ name: String, failedStarts: Int = 0, goalIsOptional: Bool = true) throws -> ProjectDaemon {
        let daemon = try ProjectDaemon(stage, name: name, failedStarts: failedStarts, goalIsOptional: goalIsOptional)
        daemon.stub.spacesJSON = Self.spaces
        daemon.stub.factoryState = Self.factory.replacingOccurrences(of: "f1", with: "f\(daemons.count + 1)")
        daemon.stub.enableEvents = true
        daemons.append(daemon)
        return daemon
    }

    private func launch() throws {
        app = XCUIApplication()
        let computers = try daemons.map { "\($0.name)=\(try $0.stub.start())" }.joined(separator: ";")
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogComputers", computers]
            + (large ? ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"] : [])
        app.launch()
        if !isPad { showAgentsPane(app) }
        _ = see(button("toolbar.new"), "+", 20)
        Thread.sleep(forTimeInterval: 2)
    }

    private func open(_ item: String, _ sheet: String) { tapMenuItem(app, menu: "toolbar.new", item: item, until: any(sheet)) }
    private func choose(_ name: String) {
        tap(scrollToVisible(app, button("start.computer")), "computer row")
        tap(button("start.computer.\(name)"), "computer \(name)")
        Thread.sleep(forTimeInterval: 1.5)
    }
    private func keyboardAway() { 
        let keyboard = app.keyboards.firstMatch
        if keyboard.exists, keyboard.frame.height > 150, keyboard.frame.minY < app.frame.maxY - 150 { app.swipeDown(velocity: .slow) }
    }

    /// Scrolls back up, and no further: one swipe more could close the sheet.
    private func upTo(_ id: String) {
        for _ in 0 ..< 8 {
            let f = any(id).frame
            if f.minY > 110 { return }
            app.swipeDown(velocity: .slow)
        }
    }

    private func several() throws {
        _ = try computer(.none, "Work Mac")
        _ = try computer(.none, "Home Mac")
        try computer(.none, "Studio").stub.projectsState = nil
        try launch()
    }

    // ui-only: pictures.
    func testAAgent() throws {
        try several()
        shot("agents")
        tap(button("toolbar.new"), "+")
        shot("menu")
        open("new.agent", "newAgent.where")
        shot("agent-where")
        tap(scrollToVisible(app, button("start.computer")), "computer row")
        shot("agent-computers")
        tap(button("start.computer.Home Mac"), "Home Mac")
        shot("agent-where-home")
        app.swipeUp()
        shot("agent-where-end")
        upTo("newAgent.space.shop")
        tap(scrollToVisible(app, button("newAgent.space.shop")), "shop")
        shot("agent-which")
        for _ in 0 ..< (large ? 5 : 1) { app.swipeUp() }
        shot("agent-which-end")
        daemons[1].stub.cut = true
        Thread.sleep(forTimeInterval: 45)
        shot("agent-which-gone")
    }

    // ui-only: pictures.
    func testBProject() throws {
        try several()
        open("new.project", "newProject.sheet")
        shot("project-open")
        keyboardAway()
        if large { app.swipeUp(velocity: .slow) }
        shot("project-empty")
        tap(scrollToVisible(app, button("start.computer")), "computer row")
        shot("project-computers")
        tap(button("start.computer.Work Mac"), "Work Mac")
        if large { upTo("newProject.name") }
        typeWhenFocused(any("newProject.name"), "Pricing")
        shot("project-guess", wait: 2)
        typeWhenFocused(any("newProject.goal"), "Move the garden site to the new theme and check every page.")
        keyboardAway()
        shot("project-words")
        tap(scrollToVisible(app, button("newProject.folder")), "folder")
        shot("folders")
        app.swipeUp()
        shot("folders-end")
        tap(scrollToVisible(app, button("projectFolders.photos")), "photos")
        tap(scrollToVisible(app, button("newProject.change")), "change")
        app.swipeUp()
        shot("project-change")
        upTo("start.computer")
        choose("Home Mac")
        shot("project-other")
        daemons[1].stub.cut = true
        Thread.sleep(forTimeInterval: 45)
        shot("project-gone")
        upTo("start.computer")
        tap(scrollToVisible(app, button("start.computer")), "computer row")
        shot("project-gone-computers")
    }

    // ui-only: pictures.
    func testFMore() throws {
        try several()
        open("new.project", "newProject.sheet")
        typeWhenFocused(any("newProject.goal"), "Move the garden site to the new theme and check every page.")
        shot("project-keyboard")
        keyboardAway()
        tap(scrollToVisible(app, button("newProject.folder")), "folder")
        tap(scrollToVisible(app, button("projectFolders.photos")), "photos")
        upTo("start.computer")
        tap(scrollToVisible(app, button("start.computer")), "computer row")
        tap(button("start.computer.Home Mac"), "computer Home Mac")
        shot("project-folder-was", wait: 2)
        for daemon in daemons { daemon.stub.cut = true }
        Thread.sleep(forTimeInterval: 45)
        shot("project-none")
    }

    // ui-only: pictures.
    func testGRefused() throws {
        let daemon = try ProjectDaemon(.none, refusals: 1)
        daemon.stub.spacesJSON = Self.spaces
        daemons.append(daemon)
        try launch()
        open("new.project", "newProject.sheet")
        typeWhenFocused(any("newProject.goal"), "Move the garden site to the new theme.")
        keyboardAway()
        tap(scrollToVisible(app, button("newProject.folder")), "folder")
        tap(scrollToVisible(app, button("projectFolders.photos")), "photos")
        tap(button("newProject.start"), "start")
        _ = see(any("newProject.error"), "refused")
        shot("project-refused")
    }

    // ui-only: pictures.
    func testCOlder() throws {
        _ = try computer(.none, "Work Mac", goalIsOptional: false)
        try launch()
        open("new.project", "newProject.sheet")
        keyboardAway()
        shot("project-older")
        tap(button("newProject.cancel"), "cancel")
        open("new.factoryProject", "factoryNewProject.sheet")
        shot("factory-one")
    }

    // ui-only: pictures.
    func testDFactory() throws {
        try several()
        open("new.factoryProject", "factoryNewProject.sheet")
        shot("factory")
        tap(scrollToVisible(app, button("pricing")), "pricing")
        typeWhenFocused(scrollToVisible(app, any("factoryNewProject.goal")), "Pay with a saved card")
        keyboardAway()
        shot("factory-words", wait: 2)
        app.swipeUp()
        shot("factory-end")
    }

    // ui-only: pictures.
    func testEEmpty() throws {
        _ = try computer(.empty, "Work Mac", failedStarts: 1)
        try launch()
        shot("empty-list")
        tap(button(isPad ? "sidebar.project.p3k9" : "flock.project.p3k9"), "project")
        _ = see(any("project.begin"), "the empty page")
        shot("empty")
        if !large {
            tap(button("project.menu"), "menu")
            shot("empty-menu")
            app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.25)).tap()
        }
        tap(scrollToVisible(app, button("project.begin.plan")), "make a plan")
        _ = see(any("project.begin.failed"), "failed")
        shot("empty-failed")
        daemons[0].stub.cut = true
        Thread.sleep(forTimeInterval: 45)
        shot("empty-offline")
        daemons[0].stub.cut = false
        tap(button("project.send"), "send", 60)
        _ = see(any("project.row.leave"), "started", 20)
        shot("started")
    }

    // ui-only: pictures.
    func testHChecks() throws {
        let daemon = try computer(.none, "Work Mac")
        daemon.stub.checkHandler = { _ in (200, #"{"results":[{"name":"start codex","status":"fail","detail":"codex is not signed in","fix":"run: codex login"},{"name":"start agy","status":"fail","detail":"agy is not signed in","fix":"run agy without arguments and sign in"}]}"#) }
        try launch()
        open("new.factoryProject", "factoryNewProject.sheet")
        tap(scrollToVisible(app, button("pricing")), "pricing")
        typeWhenFocused(scrollToVisible(app, any("factoryNewProject.goal")), "Pay with a saved card")
        shot("factory-checks", wait: 4)
    }
}
