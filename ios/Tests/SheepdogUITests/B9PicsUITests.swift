import XCTest

/// Pictures, throw-away.
final class B9PicsUITests: UITestCase {
    private let env = ProcessInfo.processInfo.environment
    private var app: XCUIApplication!
    private var daemon: ProjectDaemon?
    private var isPad: Bool { UIDevice.current.userInterfaceIdiom == .pad }
    private var large: Bool { env["B9_LARGE"] == "1" }

    override func setUpWithError() throws {
        continueAfterFailure = true
        executionTimeAllowance = 600
        if isPad { XCUIDevice.shared.orientation = .landscapeLeft }
    }

    override func tearDownWithError() throws {
        daemon?.stub.stop()
        daemon = nil
        if isPad { XCUIDevice.shared.orientation = .portrait }
    }

    private var dir: URL { URL(fileURLWithPath: env["B9_SHOTS"] ?? NSTemporaryDirectory()) }
    private var tail: String {
        let width = min(app.frame.width, app.frame.height)
        return (isPad ? (width > 900 ? "ipad13" : "ipad11") : "iphone") + "-" + (env["B9_LOOK"] ?? "light") + (large ? "-xxxl" : "")
    }

    private func note(_ line: String) {
        let url = dir.appendingPathComponent("missed-\(tail).txt")
        let data = Data((line + "\n").utf8)
        if let h = try? FileHandle(forWritingTo: url) { h.seekToEndOfFile(); h.write(data); try? h.close() } else { try? data.write(to: url) }
    }

    private func shot(_ name: String, wait: TimeInterval = 1.2) {
        Thread.sleep(forTimeInterval: wait)
        let image = XCUIScreen.main.screenshot().image
        let format = UIGraphicsImageRendererFormat()
        format.scale = image.scale
        let upright = UIGraphicsImageRenderer(size: image.size, format: format).pngData { _ in image.draw(in: CGRect(origin: .zero, size: image.size)) }
        try? upright.write(to: dir.appendingPathComponent("\(name)-\(tail).png"))
    }

    private func tap(_ e: XCUIElement, _ what: String, _ timeout: TimeInterval = 10) {
        guard e.waitUntilTappable(timeout: timeout) else { return note("no tap: \(what)") }
        e.tap()
    }

    private func any(_ id: String) -> XCUIElement { app.descendants(matching: .any)[id].firstMatch }
    private func button(_ id: String) -> XCUIElement { app.buttons[id].firstMatch }

    private static let clock = ISO8601DateFormatter()
    private func at(_ minutes: Double) -> String { Self.clock.string(from: Date(timeIntervalSinceNow: -minutes * 60)) }

    private func garden(_ stage: ProjectDaemon.Stage, asks: Bool = false, pulls: Int = 1) throws {
        daemon?.stub.stop()
        let daemon = try ProjectDaemon(stage)
        self.daemon = daemon
        if stage != .suggested {
            func said(_ line: Int, _ kind: String, _ minutes: Double, _ text: String) -> [String: Any] {
                ["id": "1~\(line).0", "line": line, "kind": kind, "at": at(minutes), "text": text]
            }
            daemon.chat = [["answer": ["rev": "1~9000", "items": [
                said(0, "user", 60, "Move the garden site to the new theme and check every page. The old site stays up until Sunday."),
                said(100, "assistant", 59, "A static site with two templates and 11 pages. I start with the theme, then the pages."),
                said(200, "assistant", 50, "The theme is in. I started three threads for the rest."),
                said(900, "user", 3, "Is the header ready?"),
                said(1000, "assistant", 2, "Yes. New header came back a few minutes ago and I opened all 11 pages at phone width. 把联系页翻译成中文 is the last one."),
            ]] as [String: Any]]]
            daemon.change { view in
                let base = (view["runs"] as? [[String: Any]])?.first { $0["id"] as? String == (asks ? "t3" : "t4") } ?? [:]
                func make(_ id: String, _ title: String, _ status: String, _ done: Int, _ of: Int, _ pane: String) -> [String: Any] {
                    var run = base
                    run["id"] = id; run["title"] = title; run["status"] = status; run["done"] = done; run["of"] = of; run["question_id"] = ""
                    run["pane_id"] = pane; run["branch"] = ""; run["points"] = [String](); run["started"] = self.at(50)
                    return run
                }
                var header = make("t3", "New header", asks ? "waiting" : "returned", asks ? 2 : 4, 4, "w6:p1")
                header["brief"] = "Rebuild the header in the new theme: logo, menu and the photo slider. It has to work on a phone."
                header["steps"] = [["text": "Move the logo", "done": true], ["text": "Build the menu", "done": true], ["text": "Add the slider", "done": !asks], ["text": "Check it at phone width", "done": !asks]]
                if asks {
                    header["question_id"] = "act-12"
                } else {
                    let links = ["https://github.com/garden/site/pull/42", "https://github.com/garden/forms/pull/8", "https://git.example.com/garden/mail/pull/3"]
                    header["result"] = ["at": self.at(5), "text": "The menu, the photo slider and the phone layout are in.", "points": ["The menu folds below 700 pixels.", "The slider moves by finger and by key."],
                                        "paths": ["header.html", "css/header.css", "js/slider.js"], "links": Array(links.prefix(pulls)) + (pulls > 1 ? ["https://example.com/board"] : []), "not_done": ["Print styles."], "question": "",
                                        "facts": ["paths": [["path": "header.html", "found": true], ["path": "css/header.css", "found": true], ["path": "js/slider.js", "found": pulls == 1]]]] as [String: Any]
                    header["checked"] = ["at": self.at(4), "by": "l2", "text": "Opened all 11 pages at phone width."]
                }
                var links = make("t2", "Check the links", "returned", 0, 0, "")
                links["result"] = ["at": self.at(20), "text": "Every link works.", "points": [String](), "paths": [String](), "links": [String](), "not_done": [String](), "question": "", "facts": ["paths": [[String: Any]]()]] as [String: Any]
                links["checked"] = ["at": self.at(19), "by": "l2", "text": ""]
                var chinese = make("t4", "把联系页翻译成中文", "working", 2, 3, "w3:p7")
                chinese["now"] = "Translate the form"
                view["runs"] = [header, chinese, links]
                view["events"] = [["n": 1, "at": self.at(61), "kind": "lead", "run": "l2", "say": "The lead started."]] +
                    ["t3", "t4", "t2"].enumerated().map { n, run in ["n": n + 2, "at": self.at(49.9 - Double(n) / 10), "kind": "started", "run": run, "say": "Started."] as [String: Any] }
                if asks {
                    view["decisions"] = [[String: Any]](); view["open_decision"] = nil
                    view["line"] = "New header needs you · 1 working"; view["needs_you"] = 1
                }  else { view["line"] = "1 working" }
            }
        }
        app?.terminate()
        app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogComputers", "\(daemon.name)=\(try daemon.stub.start())"]
            + (large ? ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"] : [])
        if isPad { XCUIDevice.shared.orientation = .landscapeLeft }
        app.launch()
        if !isPad { showAgentsPane(app) }
        let card = button("project.ask.open"), row = button(isPad ? "sidebar.project.p3k9" : "flock.project.p3k9")
        for _ in 0 ..< 20 where !card.exists && !row.exists { Thread.sleep(forTimeInterval: 1) }
        tap(row.exists ? row : card, "project")
        if !any("project.page.p3k9").waitForExistence(timeout: 10) { note("no page") }
        Thread.sleep(forTimeInterval: 1.5)
    }

    private func reach(_ id: String) -> XCUIElement {
        let e = button(id)
        for step in 0 ..< 24 where !(e.exists && e.isTappable) {
            let from = app.coordinate(withNormalizedOffset: CGVector(dx: isPad ? 0.6 : 0.5, dy: 0.45))
            from.press(forDuration: 0.05, thenDragTo: from.withOffset(CGVector(dx: 0, dy: step < 14 ? 220 : -220)), withVelocity: .slow, thenHoldForDuration: 0.1)
        }
        return e
    }

    private func turned(_ name: String) {
        shot(name)
        guard isPad else {
            if large { for n in 2 ... 4 { app.swipeUp(velocity: .slow); shot("\(name)-\(n)", wait: 0.8) } }
            return
        }
        XCUIDevice.shared.orientation = .portrait
        shot("\(name)-up", wait: 2.5)
    }

    // ui-only: pictures.
    func testThread() throws {
        try garden(.working)
        shot("page")
        tap(reach("project.live.t3"), "New header")
        turned("thread")
        try garden(.working)
        tap(reach("project.live.t3"), "New header")
        tap(button("project.result.files"), "files")
        turned("files")
    }

    // ui-only: pictures.
    func testPulls() throws {
        try garden(.working, pulls: 3)
        tap(reach("project.live.t3"), "New header")
        tap(button("project.result.pulls"), "pulls")
        turned("pulls")
    }

    // ui-only: pictures.
    func testQuestion() throws {
        try garden(.permission, asks: true)
        tap(reach("project.live.t3"), "New header")
        turned("question")
    }

    // ui-only: pictures.
    func testBrief() throws {
        try garden(.suggested)
        tap(reach("project.suggestion.s4"), "the brief")
        turned("brief")
    }
}
