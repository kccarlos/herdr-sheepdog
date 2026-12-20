import XCTest

/// MEASUREMENT BRANCH ONLY, never merged: does the open ⋯ menu visibly
/// flicker? Each test opens a menu and leaves it open for 5 s with no UI
/// query, then takes 12 screenshots, still open. The screen recording is kept
/// too (ci-xctest.sh). The app copies its render counts at the start and stop
/// signals (`MenuMeasure`), and the churn runs only between them, so the
/// setup and the reading afterwards meet a quiet app. Animations are off for
/// the setup and on from the start signal, as a user has them.
///
/// Each result is a log line "MEASURE <case> ..." and an attachment.
final class MenuFlickerMeasureUITests: XCTestCase {
    private static let churn = ["-sheepdogRenderChurn"]

    override func setUpWithError() throws {
        continueAfterFailure = false
        executionTimeAllowance = 420
    }

    // ui-only: what an open system menu looks like on screen
    // slow: 5 s open and 12 screenshots on a busy app
    func testA_ShellMenuNoChurn() {
        let app = launch([])
        openShell(app)
        measure("a", app, menu: "shell.menu", keyboard: true)
    }

    // ui-only: what an open system menu looks like on screen
    // slow: 5 s open and 12 screenshots on a busy app
    func testB_ShellMenuChurn() {
        let app = launch(Self.churn)
        openShell(app)
        measure("b", app, menu: "shell.menu", keyboard: true)
    }

    /// As in the CI sample: the menu opens while the churn already runs.
    // ui-only: what an open system menu looks like on screen
    // slow: XCTest can wait a minute for the busy app to idle around the tap
    func testB2_ShellMenuOpenedDuringChurn() {
        let app = launch(Self.churn)
        openShell(app)
        measure("b2", app, menu: "shell.menu", keyboard: true, churnFirst: true)
    }

    // ui-only: what an open system menu looks like on screen
    // slow: 5 s open and 12 screenshots on a busy app
    func testC_ShellMenuChurnKeyboardDown() {
        let app = launch(Self.churn)
        openShell(app)
        tapWhenTappable(app.buttons.matching(identifier: "agentScreen.key.typing").firstMatch, "Stop typing")
        XCTAssertTrue(app.keyboards.keys.firstMatch.waitForNonExistence(timeout: 10), "the keyboard went down")
        measure("c", app, menu: "shell.menu", keyboard: false)
    }

    // ui-only: what an open system menu looks like on screen
    // slow: 5 s open and 12 screenshots on a busy app
    func testD_AgentMenuChurn() {
        let app = launch(Self.churn)
        showAgentsPane(app)
        openAgentWindow(app, alias: "claude-auth")
        measure("d", app, menu: "agentScreen.menu", keyboard: false)
    }

    /// The demo as it plays (agents work, finish and ask), no churn: the
    /// nearest to real use. A question arriving shows as a real change.
    // ui-only: what an open system menu looks like on screen
    // slow: 5 s open and 12 screenshots on a busy app
    func testF_ShellMenuLiveDemo() {
        let app = launch([], paused: false)
        openShell(app)
        measure("f", app, menu: "shell.menu", keyboard: true)
    }

    /// The positive control: the menu's first item counts the churn.
    // ui-only: what an open system menu looks like on screen
    // slow: 5 s open and 12 screenshots on a busy app
    func testE_ControlMenuThatRebuilds() {
        let app = launch(Self.churn + ["-sheepdogMenuTick"])
        openShell(app)
        measure("e", app, menu: "shell.menu", keyboard: true)
    }

    // MARK: - Helpers

    private func launch(_ extra: [String], paused: Bool = true) -> XCUIApplication {
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogDemoSilent",
                               "-sheepdogOpenDemo", "-sheepdogCountRenders", "-sheepdogMenuMeasure"] + (paused ? ["-sheepdogDemoPaused"] : []) + extra
        app.launch()
        XCTAssertTrue(app.descendants(matching: .any)["demo.header"].waitForExistence(timeout: 15))
        return app
    }

    /// New shell in the default space, with the keyboard up.
    private func openShell(_ app: XCUIApplication) {
        // The Agents tab learns whether the computer offers the shell.
        showAgentsPane(app)
        let place = app.buttons["newShell.default"]
        tapMenuItem(app, menu: "toolbar.new", item: "new.shell", until: place)
        tapWhenTappable(place, "New shell's default space")
        XCTAssertTrue(app.descendants(matching: .any).matching(identifier: "shell.header").firstMatch.waitForExistence(timeout: 10))
        XCTAssertTrue(app.keyboards.keys.firstMatch.waitForExistence(timeout: 20), "the keyboard is up")
        // A new simulator's "slide to type" tip comes a second or two later.
        let tip = app.buttons["Continue"]
        if tip.waitForExistence(timeout: 4) { tapWhenTappable(tip, "the keyboard tip") }
    }

    private func signal(_ name: String) {
        CFNotificationCenterPostNotification(CFNotificationCenterGetDarwinNotifyCenter(), CFNotificationName("sheepdog.menuMeasure.\(name)" as CFString), nil, nil, true)
    }

    private func measure(_ name: String, _ app: XCUIApplication, menu: String, keyboard: Bool, churnFirst: Bool = false) {
        XCTAssertEqual(app.keyboards.keys.firstMatch.exists, keyboard, "\(name): the keyboard before the menu")
        let item = app.buttons.matching(identifier: menu + ".copy").firstMatch
        let buttons = app.buttons.matching(identifier: menu)
        var center: CGPoint?
        let deadline = Date().addingTimeInterval(20)
        while center == nil, Date() < deadline {
            for i in 0 ..< buttons.count where buttons.element(boundBy: i).isTappable {
                if let frame = try? buttons.element(boundBy: i).snapshot().frame { center = CGPoint(x: frame.midX, y: frame.midY) }
            }
        }
        guard let center else { return XCTFail("\(name): no \(menu) button to tap") }
        let point = app.coordinate(withNormalizedOffset: .zero).withOffset(CGVector(dx: center.x, dy: center.y))

        var times: [(String, Date)] = []
        func mark(_ what: String) { times.append((what, Date())) }
        if churnFirst {
            signal("start"); mark("start")
            sleep(1) // sleep-ok: the churn is under way before the tap
            mark("tap"); point.tap(); mark("tapReturned")
        } else {
            mark("tap")
            for _ in 0 ..< 3 where !item.exists {
                point.tap()
                _ = item.waitForExistence(timeout: 5)
            }
            mark("open")
            XCTAssertTrue(item.exists, "\(name): the menu opened")
            signal("start"); mark("start")
        }

        // From here to the stop signal nothing is asked of the app.
        mark("windowStart")
        sleep(5) // sleep-ok: the measured window; nothing is waited for
        mark("windowEnd")
        var shots: [(XCUIScreenshot, Date)] = []
        for _ in 0 ..< 12 { shots.append((XCUIScreen.main.screenshot(), Date())) }
        mark("shotsEnd")
        signal("stop"); mark("stop")

        continueAfterFailure = true // every number is logged, whatever fails
        sleep(2) // sleep-ok: the app's readout refreshes twice a second
        for (i, shot) in shots.enumerated() {
            let attachment = XCTAttachment(screenshot: shot.0)
            attachment.name = String(format: "%@-%02d", name, i + 1)
            attachment.lifetime = .keepAlways
            add(attachment)
        }
        let open = item.exists
        let first = (try? item.snapshot().frame) ?? .null
        let last = app.buttons.matching(identifier: menu + ".close").firstMatch
        let lastFrame = (try? last.snapshot().frame) ?? .null
        let readout = app.descendants(matching: .any).matching(identifier: "debug.measure").firstMatch
        let counts = readout.waitForExistence(timeout: 10) ? readout.label : "no readout"
        let stamps = times.map { "\($0.0)=" + String(format: "%.3f", $0.1.timeIntervalSince1970) }.joined(separator: " ")
        let shotTimes = shots.map { String(format: "%.3f", $0.1.timeIntervalSince1970) }.joined(separator: ",")
        let lines = [
            "MEASURE \(name) times \(stamps)",
            "MEASURE \(name) shots \(shotTimes)",
            "MEASURE \(name) counts \(counts)",
            "MEASURE \(name) screen open=\(open) keyboardAfter=\(app.keyboards.keys.firstMatch.exists) tipAfter=\(app.buttons["Continue"].exists) firstItem=\(first) lastItem=\(lastFrame) app=\(app.frame) label=\(open ? item.label : "-")",
        ]
        for line in lines { print("\n" + line) }
        fflush(stdout)
        let text = XCTAttachment(string: lines.joined(separator: "\n"))
        text.name = "MEASURE-\(name)"
        text.lifetime = .keepAlways
        add(text)
        XCTAssertTrue(open, "\(name): the menu is still open")
        XCTAssertTrue(counts.contains("after["), "\(name): the app got both signals (\(counts))")
    }
}
