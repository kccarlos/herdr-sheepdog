import XCTest

/// Menus and windows that must stay still while the app re-renders around
/// them (dev/design/0009-ios-state-architecture.md, 3.7 and phase 2).
///
/// `-sheepdogRenderChurn` makes the session view models announce a change
/// ten times a second, as a live voice session does. With
/// `-sheepdogCountRenders` the app counts change announcements and menu
/// body evaluations in a hidden element (`RenderCounts`). Each menu test
/// opens a menu under churn and checks that it stays open with the same
/// items, and that it was not refreshed in place.
final class RenderChurnUITests: UITestCase {
    override func setUpWithError() throws {
        continueAfterFailure = false
    }

    /// The offline demo, paused at its opening (nothing finishes or asks).
    private func launchDemo(_ extra: [String] = ["-sheepdogRenderChurn"]) -> XCUIApplication {
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogDemoSilent", "-sheepdogDemoPaused",
                               "-sheepdogOpenDemo", "-sheepdogCountRenders"] + extra
        app.launch()
        XCTAssertTrue(app.descendants(matching: .any)["demo.header"].waitForExistence(timeout: 15))
        return app
    }

    // slow: up to 278 s on a slow CI runner (census 2026-12-15), so a hang fails after 7 min, not the default 3
    func testMainScreenMenusStayOpenWhileTheSessionRerenders() throws {
        executionTimeAllowance = 420
        let app = launchDemo()
        // UIKit buttons (BarMenuButton): no SwiftUI body to count, so the
        // refreshes decide. That the probe sees a refresh at all is proved on
        // the Attach menu (testAgentWindowMenus…).
        assertMenuStaysOpen(app, menu: app.buttons.matching(identifier: "voice.menu"), item: app.buttons["voice.manageComputers"], probe: "voice",
                            countsRefreshes: true)
        assertMenuStaysOpen(app, menu: app.buttons.matching(identifier: "toolbar.new"), item: app.buttons["new.agent"], probe: "new",
                            countsRefreshes: true)
        assertMenuStaysOpen(app, menu: app.buttons.matching(identifier: "toolbar.more"), item: app.buttons["toolbar.settings"], probe: "more",
                            countsRefreshes: true)
    }

    func testAgentWindowMenusStayOpenWhileTheSessionRerenders() throws {
        let app = launchDemo()
        openWindow(app, "claude-auth")
        assertMenuStaysOpen(app, menu: app.buttons.matching(identifier: "agentScreen.menu"), item: app.buttons["agentScreen.menu.copy"], probe: "agent",
                            countsRefreshes: true)
        XCTAssertEqual(app.buttons.matching(identifier: "agentScreen.attach").firstMatch.label, "Attach", "the Attach button's VoiceOver label")
        // Still a SwiftUI Menu, refreshed while open: proof the probe sees
        // refreshes, so the 0 checks in this file cannot pass on a probe that
        // counts nothing.
        assertMenuStaysOpen(app, menu: app.buttons.matching(identifier: "agentScreen.attach"), item: app.buttons["Photo"], probe: "attach",
                            countsRefreshes: true, expectsRefreshes: true)
    }

    // Spaces sits behind a menu item. On the CI Mac, a menu item tapped
    // while the churn runs did not open its screen, so this taps its way
    // there first and the churn starts later (`-sheepdogRenderChurnAfter`).
    // slow: waits for the churn, which starts 30 s after launch so the taps reach Spaces first (CI median 61 s, 2026-12-21)
    func testSpacesNewMenuStaysOpenWhileTheSessionRerenders() throws {
        let app = launchDemo(["-sheepdogRenderChurnAfter", "30"])
        let tree = app.buttons["spaces.row.shop-fix-login"]
        chooseMenuItem(app, menu: app.buttons.matching(identifier: "toolbar.more"), item: app.buttons["toolbar.spaces"], until: tree)
        waitForChurn(app)
        // A UIKit bar button (BarMenuButton): no SwiftUI body to count, so the refreshes decide.
        assertMenuStaysOpen(app, menu: app.buttons.matching(identifier: "spaces.new"), item: app.buttons["website"], probe: "spaces.new",
                            countsRefreshes: true)
    }

    // MARK: - Helpers

    /// Until the delayed churn runs: the model announces changes.
    private func waitForChurn(_ app: XCUIApplication) {
        let start = RenderCounts(app)["model"]
        let deadline = Date().addingTimeInterval(60)
        while RenderCounts(app)["model"] - start < 10, Date() < deadline {}
        XCTAssertGreaterThanOrEqual(RenderCounts(app)["model"] - start, 10, "the churn started")
    }

    /// Opens `menu` and taps `item` once it has settled on screen. Under
    /// the churn a second tap on the menu button (as `tapMenuItem` retries)
    /// closes the menu again, so the button is tapped only while the item
    /// is not there.
    private func chooseMenuItem(_ app: XCUIApplication, menu: XCUIElementQuery, item: XCUIElement, until: XCUIElement) {
        let deadline = Date().addingTimeInterval(40)
        while !until.exists, Date() < deadline {
            if !item.exists {
                for i in 0 ..< menu.count where menu.element(boundBy: i).isTappable {
                    menu.element(boundBy: i).tap()
                    break
                }
                _ = item.waitForExistence(timeout: 4)
            }
            sleep(1)
            if let frame = try? item.snapshot().frame, frame.minX.isFinite, frame.minY.isFinite, !frame.isEmpty {
                app.coordinate(withNormalizedOffset: .zero).withOffset(CGVector(dx: frame.midX, dy: frame.midY)).tap()
            }
            _ = until.waitForExistence(timeout: 4)
        }
        XCTAssertTrue(until.exists, "\(item) opened \(until)")
    }

    private func openWindow(_ app: XCUIApplication, _ alias: String) {
        showAgentsPane(app)
        let open = app.buttons.matching(identifier: "flock.agent.\(alias).window")
        XCTAssertTrue(open.firstMatch.waitForExistence(timeout: 10))
        let deadline = Date().addingTimeInterval(10)
        repeat {
            for i in 0 ..< open.count where open.element(boundBy: i).isTappable {
                open.element(boundBy: i).tap()
                XCTAssertTrue(app.buttons["agentScreen.menu"].waitForExistence(timeout: 10), "\(alias)'s window")
                return
            }
            usleep(200_000)
        } while Date() < deadline
        XCTFail("no visible window button for \(alias)")
    }
}

/// The app's render counts (`RenderProbe`, `-sheepdogCountRenders`).
struct RenderCounts {
    let text: String
    private let counts: [String: Int]

    init(_ app: XCUIApplication) {
        // The readout refreshes twice a second.
        usleep(600_000)
        let element = app.descendants(matching: .any)["debug.renders"].firstMatch
        XCTAssertTrue(element.waitForExistence(timeout: 5), "the render counts (-sheepdogCountRenders)")
        text = element.label
        var counts: [String: Int] = [:]
        for pair in text.split(separator: " ") {
            let kv = pair.split(separator: "=")
            if kv.count == 2, let n = Int(kv[1]) { counts[String(kv[0])] = n }
        }
        self.counts = counts
    }

    subscript(_ name: String) -> Int { counts[name] ?? 0 }
}

extension XCTestCase {
    /// Opens `menu`, then after two seconds of churn checks that `item` is
    /// still on screen and unchanged and, with `countsRefreshes`, that the
    /// open menu was not refreshed in place (`MenuRefreshProbe`): that is
    /// what the user sees as dimming or flicker.
    ///
    /// How often SwiftUI runs a menu's body is not checked: on some launches
    /// it does so every churn tick without asking `==`, while the menu on
    /// screen stays still (#982). The value-only equality is `StableMenuTests`.
    func assertMenuStaysOpen(_ app: XCUIApplication, menu: XCUIElementQuery, item: XCUIElement, probe: String,
                             countsRefreshes: Bool = false, expectsRefreshes: Bool = false, closeAt: XCUICoordinate? = nil,
                             file: StaticString = #filePath, line: UInt = #line) {
        XCTAssertTrue(menu.firstMatch.waitForExistence(timeout: 10), "\(probe): the menu button", file: file, line: line)
        var opened = false
        let deadline = Date().addingTimeInterval(15)
        repeat {
            // The one on screen (the demo keeps the real screen's copy).
            for i in 0 ..< menu.count where menu.element(boundBy: i).isTappable {
                menu.element(boundBy: i).tap()
                break
            }
            opened = item.waitForExistence(timeout: 3)
        } while !opened && Date() < deadline
        if !opened { print("menu \(probe) did not open:\n\(app.debugDescription)") }
        XCTAssertTrue(opened, "\(probe): the menu opens under churn", file: file, line: line)
        let label = item.label
        if countsRefreshes {
            // The app's own counter decides, not a query every 200 ms (each one
            // is slow while the screen re-renders).
            let before = RenderCounts(app)
            sleep(2) // sleep-ok: the window the counter measures; nothing is waited for
            let after = RenderCounts(app)
            let refreshed = after["menu.refresh"] - before["menu.refresh"]
            XCTAssertEqual(after["menu.refresh.hook"], 1, "\(probe): MenuRefreshProbe installed its hook (\(after.text))", file: file, line: line)
            // An open menu redrawn in place dims each time (MenuRefreshProbe).
            if expectsRefreshes { // a SwiftUI Menu still: proof the probe sees refreshes
                XCTAssertGreaterThan(refreshed, 0, "\(probe): the probe counted no refresh of an open SwiftUI menu (\(after.text))", file: file, line: line)
            } else {
                XCTAssertEqual(refreshed, 0, "\(probe): the open menu was refreshed \(refreshed) times (\(after.text))", file: file, line: line)
            }
        } else {
            sleep(2) // sleep-ok: the churn window the menu must survive; nothing is waited for
        }
        XCTAssertTrue(item.exists, "\(probe): the menu is still open", file: file, line: line)
        XCTAssertEqual(item.label, label, "\(probe): the item did not change", file: file, line: line)
        closeMenu(app, item: item.identifier.isEmpty ? nil : item.identifier, at: closeAt)
    }
}
