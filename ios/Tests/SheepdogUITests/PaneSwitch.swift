import XCTest

extension XCUIElement {
    /// `isHittable`, but false (not a test failure) for an element that is
    /// in the tree without a place on screen yet: a menu item while the
    /// menu opens or closes has the frame {inf, inf}, and asking it
    /// `isHittable` fails the test with "Activation point invalid".
    var isTappable: Bool {
        // A snapshot, not `exists` then `frame`: an element that goes
        // between the two fails the test ("no matches found").
        guard let frame = try? snapshot().frame else { return false }
        guard frame.minX.isFinite, frame.minY.isFinite, !frame.isEmpty else { return false }
        // A finite frame on screen can still have no activation point: a menu
        // item 0.2 s later, while the menu opens. `isHittable` then records a
        // failure; here that means "not tappable yet" (UITestCase).
        return UITestCase.hitTest { isHittable }
    }

    /// Waits until the element can be tapped. One look decides: a second one can
    /// find a menu item that still moves without its hit point again.
    func waitUntilTappable(timeout: TimeInterval) -> Bool {
        let deadline = Date().addingTimeInterval(timeout)
        while true {
            if isTappable { return true }
            guard Date() < deadline else { return false }
            usleep(150_000)
        }
    }
}

extension XCTestCase {
    /// Switches the main view to Agents and waits until that pane is the
    /// selected one. A tap while the demo's cover or the first-run sheet
    /// still animates can be lost on a slow Mac, which left the Agents
    /// rows in the tree but never hittable; so tap the visible tab again
    /// until it reports itself selected.
    func showAgentsPane(_ app: XCUIApplication, file: StaticString = #filePath, line: UInt = #line) {
        let tabs = app.buttons.matching(identifier: "main.pane.flock")
        XCTAssertTrue(tabs.firstMatch.waitForExistence(timeout: 10), "main.pane.flock", file: file, line: line)
        // The pane is up once one of its agent rows can be tapped.
        let row = app.buttons.matching(NSPredicate(format: "identifier BEGINSWITH 'flock.agent.'")).firstMatch
        let deadline = Date().addingTimeInterval(20)
        // True once the pane is up. On a Mac whose app is busy one query can
        // take many seconds, so the deadline can pass during the tap that
        // opened the pane: look once more before giving up.
        func isUp() -> Bool {
            if row.isTappable { return true }
            for i in 0 ..< tabs.count where tabs.element(boundBy: i).isTappable {
                let tab = tabs.element(boundBy: i)
                if tab.isSelected { return true }
                tab.tap()
                break
            }
            return false
        }
        repeat {
            if isUp() { return }
            usleep(300_000)
        } while Date() < deadline
        if isUp() { return }
        XCTFail("the Agents pane never opened", file: file, line: line)
    }

    /// Opens one of the main screen's menus (`toolbar.new`, `toolbar.more`
    /// or the capsule's `voice.menu`) and taps one of its items. The demo
    /// keeps the real main view under its cover, so both look for the
    /// copy that is on screen, and the menu is opened again if a tap was
    /// lost while something still animated.
    /// With `until`, the tap counts only once that element shows up (the
    /// screen the item opens); otherwise the menu is opened again.
    func tapMenuItem(_ app: XCUIApplication, menu: String, item: String, until: XCUIElement? = nil, timeout: TimeInterval = 40, file: StaticString = #filePath, line: UInt = #line) {
        let deadline = Date().addingTimeInterval(timeout)
        let items = app.buttons.matching(identifier: item)
        func landed() -> Bool { until.map { $0.waitForExistence(timeout: max(1, min(10, deadline.timeIntervalSinceNow))) } ?? true }
        repeat {
            if until?.exists == true { return }
            // A menu the caller (or an earlier round) already opened has its
            // item on screen: tapping the menu button again would close it
            // while it animates, and the round after would find it half
            // closed. Open it only when no item can be tapped yet.
            var open = isAnyTappable(items)
            if !open {
                let menuButtons = app.buttons.matching(identifier: menu)
                if tapElementTappable(menuButtons) || tapTappable(app, menuButtons) {
                    let itemDeadline = Date().addingTimeInterval(8)
                    while !items.firstMatch.exists && Date() < itemDeadline { usleep(100_000) }
                    open = items.firstMatch.exists
                }
            }
            if open {
                scrollMenuToItem(app, items)
                if (tapElementTappable(items) || tapTappable(app, items) || tapOnScreen(app, items)), landed() { return }
            }
            usleep(300_000)
        } while Date() < deadline
        XCTFail("no \(item) in \(menu)" + (until.map { ", or it never opened \($0)" } ?? ""), file: file, line: line)
    }

    /// Opens a project's settings from the ••• menu of its Board.
    func openFactorySettings(_ app: XCUIApplication, until: XCUIElement? = nil, file: StaticString = #filePath, line: UInt = #line) {
        tapMenuItem(app, menu: "factoryProject.menu", item: "factoryProject.settings",
                    until: until ?? app.staticTexts.matching(NSPredicate(format: "label BEGINSWITH 'For this project only.'")).firstMatch, file: file, line: line)
    }

    /// Brings `items` (the open menu's item) into the menu's tappable area.
    /// A menu still opening has its items in the tree before UIKit finishes
    /// placing them, so wait briefly first: a drag across the middle of the
    /// screen closes a small menu it was meant to scroll. At the
    /// accessibility sizes a menu is taller than its platter and clips lower
    /// items even while their unclipped frames sit inside `app.frame`, so
    /// check hittability (`isTappable`) rather than screen bounds and drag
    /// up inside the open menu until the item can be tapped.
    private func scrollMenuToItem(_ app: XCUIApplication, _ items: XCUIElementQuery) {
        let settled = Date().addingTimeInterval(1)
        while !isAnyTappable(items), Date() < settled { usleep(150_000) }
        for _ in 0 ..< 4 {
            if isAnyTappable(items) { break }
            dragMenuUp(app)
        }
    }

    /// One drag up an open menu. It ends above the menu: in a menu that
    /// fits on screen a drag scrolls nothing and chooses the item it is let
    /// go on, which opened the wrong screen and left `tapMenuItem` stuck.
    func dragMenuUp(_ app: XCUIApplication) {
        app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).press(forDuration: 0.05, thenDragTo: app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.02)))
    }

    /// Whether some match of `query` is hittable on screen. Indexing each
    /// match (`element(boundBy:)`) avoids the ambiguity `app.buttons[id]`
    /// hits when a cover keeps a second copy in the tree, while still asking
    /// UIKit's hit test so an item clipped below an open menu's scroll view
    /// is not mistaken for visible.
    private func isAnyTappable(_ query: XCUIElementQuery) -> Bool {
        tappableCenter(query) != nil
    }


    /// Taps `element` once it is on screen and hittable: a sheet or cover
    /// still moving leaves it in the tree but not tappable, and a tap then
    /// lands on nothing.
    func tapWhenTappable(_ element: XCUIElement, _ what: String, timeout: TimeInterval = 10, file: StaticString = #filePath, line: UInt = #line) {
        XCTAssertTrue(element.waitForExistence(timeout: timeout), "\(what) never appeared", file: file, line: line)
        XCTAssertTrue(element.waitUntilTappable(timeout: timeout), "\(what) never became tappable", file: file, line: line)
        element.tap()
    }

    /// Opens an agent's window from the Agents list and waits for its
    /// terminal (or `until`, for a window without one). The window button
    /// can be below the fold (at the largest text only a few rows fit) or
    /// under the voice capsule, and a tap
    /// that lands while the cover or list still settles is lost on a slow
    /// Mac: so scroll to the button, tap it, and look for the terminal; if
    /// it did not come up, look for the button again and retry.
    func openAgentWindow(_ app: XCUIApplication, alias: String, terminalTimeout: TimeInterval = 30, until: XCUIElement? = nil, file: StaticString = #filePath, line: UInt = #line) {
        let terminal = until ?? app.descendants(matching: .any)["agentScreen.terminal"]
        let windows = app.buttons.matching(identifier: "flock.agent.\(alias).window")
        let capsule = app.scrollViews.matching(identifier: "voice.capsule").firstMatch
        // No wait for the button first: the Agents list is lazy, so a row
        // below the fold is not in the tree until a swipe brings it near.
        // At the largest text, once the demo's script has re-sorted the
        // agents, claude-auth's row is there, and waiting for it failed.
        let deadline = Date().addingTimeInterval(90)
        var swipes = 0
        var seen = false
        repeat {
            if terminal.exists { return }
            seen = seen || windows.count > 0
            let capsuleTop = capsule.exists ? (try? capsule.snapshot().frame.minY) : nil
            var tapped = false
            for i in (0 ..< windows.count).reversed() {
                let button = windows.element(boundBy: i)
                guard button.isTappable, let frame = try? button.snapshot().frame else { continue }
                if let capsuleTop, frame.midY >= capsuleTop { continue }
                button.tap()
                tapped = true
                break
            }
            if tapped {
                if terminal.waitForExistence(timeout: terminalTimeout) { return }
                continue
            }
            if swipes < 6 {
                app.swipeUp(velocity: .slow)
                swipes += 1
            } else {
                scrollToTop(app)
                swipes = 0
            }
        } while Date() < deadline
        XCTAssertTrue(terminal.exists, seen ? "\(alias)'s window never reached its expected state" : "\(alias)'s window button never showed in the Agents list", file: file, line: line)
    }

    /// Types into a text field once it has the keyboard focus, tapping it
    /// if the focus has not arrived (a field focused on appear gets it a
    /// moment after it shows). `tapAt` taps that point of the field
    /// instead of its middle.
    func typeWhenFocused(_ field: XCUIElement, _ text: String, tapAt: CGVector? = nil, file: StaticString = #filePath, line: UInt = #line) {
        XCTAssertTrue(field.waitForExistence(timeout: 10), "\(field) never appeared", file: file, line: line)
        let focused = NSPredicate(format: "hasKeyboardFocus == true")
        // Ten looks of a second, not a deadline: `tap()` returns only once the app is idle, and an app
        // that froze for 30 s in the tap (December 2026) used up a deadline there. UIKit takes the focus
        // away from an app that comes back from such a freeze, so it needs another look and tap.
        var looks = 0
        while !focused.evaluate(with: field), looks < 10 {
            looks += 1
            let wait = XCTNSPredicateExpectation(predicate: focused, object: field)
            if XCTWaiter().wait(for: [wait], timeout: 1) == .completed { break }
            if field.isTappable {
                if let tapAt { field.coordinate(withNormalizedOffset: tapAt).tap() } else { field.tap() }
            }
        }
        XCTAssertTrue(focused.evaluate(with: field), "\(field) never got the keyboard focus", file: file, line: line)
        field.typeText(text)
    }

    /// Replaces all the text of `field` with `text`, then Return, and checks
    /// that the field holds `text`. The tap that focuses a field puts the
    /// caret at the word boundary nearest the tap, so a tap in the middle of
    /// a centred "400" lands before it on one screen width and after it on
    /// another (before it on an iPhone 18 Pro Max, where deleting removed
    /// nothing and typing "800" made "800400"). So tap near the trailing
    /// edge, where the end of the text is nearest, and delete as many
    /// characters as the field holds.
    func replaceText(_ field: XCUIElement, with text: String, file: StaticString = #filePath, line: UInt = #line) {
        XCTAssertTrue(field.waitForExistence(timeout: 10), "\(field) never appeared", file: file, line: line)
        let old = (field.value as? String).map { $0 == field.placeholderValue ? "" : $0 } ?? ""
        // 0.85, not the very edge: the field's frame can include padding that is not the text field.
        let trailing = CGVector(dx: 0.85, dy: 0.5)
        // A field that already has the focus keeps its caret where it is: move it to the end too.
        if field.isTappable { field.coordinate(withNormalizedOffset: trailing).tap() }
        typeWhenFocused(field, String(repeating: XCUIKeyboardKey.delete.rawValue, count: old.count) + text + "\n", tapAt: trailing, file: file, line: line)
        let holds = XCTNSPredicateExpectation(predicate: NSPredicate(format: "value == %@", text), object: field)
        XCTAssertEqual(XCTWaiter().wait(for: [holds], timeout: 5), .completed,
                       "\(field) holds \(String(describing: field.value)), not \(text)", file: file, line: line)
    }

    /// The label of a menu item: opens the menu, reads it, closes the menu.
    func menuItemLabel(_ app: XCUIApplication, menu: String, item: String) -> String {
        let deadline = Date().addingTimeInterval(15)
        var label = ""
        repeat {
            if tapOnScreen(app, app.buttons.matching(identifier: menu)), app.buttons[item].waitForExistence(timeout: 3) {
                label = app.buttons[item].label
                break
            }
            usleep(300_000)
        } while Date() < deadline
        closeMenu(app, item: item)
        return label
    }

    /// Polls a menu item's label until it reads `label`.
    func waitForMenuItem(_ app: XCUIApplication, menu: String, item: String, label: String, timeout: TimeInterval) -> Bool {
        let deadline = Date().addingTimeInterval(timeout)
        repeat {
            if menuItemLabel(app, menu: menu, item: item) == label { return true }
            sleep(1)
        } while Date() < deadline
        return false
    }

    /// + ▸ New agent, until its first step (Where) is up. At the
    /// accessibility sizes the rows below the fold are not in the tree, so
    /// wait for the list, not a row.
    func openNewAgent(_ app: XCUIApplication, file: StaticString = #filePath, line: UInt = #line) {
        let list = app.descendants(matching: .any)["newAgent.where"]
        for _ in 0 ..< 3 where !list.exists {
            tapMenuItem(app, menu: "toolbar.new", item: "new.agent", file: file, line: line)
            if list.waitForExistence(timeout: 10) { break }
        }
        XCTAssertTrue(list.exists, "New agent opens on Where", file: file, line: line)
    }

    /// Swipes up until `element` is on screen: lists only hold the rows
    /// they show, and at the accessibility sizes few fit.
    @discardableResult
    func scrollToVisible(_ app: XCUIApplication, _ element: XCUIElement, maxSwipes: Int = 8, file: StaticString = #filePath, line: UInt = #line) -> XCUIElement {
        for _ in 0 ..< maxSwipes {
            if element.exists, element.isTappable { return element }
            app.swipeUp(velocity: .slow)
        }
        XCTAssertTrue(element.exists && element.isTappable, "\(element) is not on screen", file: file, line: line)
        return element
    }

    /// Drags the upper part of `form` up until `element` can be tapped, as a person scrolls a form
    /// with the keyboard up. The drag never starts on `field`: on an iPhone 13 a drag that starts on
    /// a focused multi-line field (where `swipeUp` starts) does not move the form. Fails as soon as
    /// a drag leaves `element` where it was, instead of dragging on.
    @discardableResult
    func revealInForm(_ form: XCUIElement, _ element: XCUIElement, avoiding field: XCUIElement, maxDrags: Int = 6, file: StaticString = #filePath, line: UInt = #line) -> XCUIElement {
        for _ in 0 ..< maxDrags {
            if element.exists, element.isTappable { return element }
            let before = element.exists ? element.frame.minY : nil
            var from = form.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.25))
            if field.exists, field.frame.insetBy(dx: 0, dy: -15).contains(from.screenPoint) {
                from = form.coordinate(withNormalizedOffset: .zero)
                    .withOffset(CGVector(dx: form.frame.width / 2, dy: field.frame.maxY + 30 - form.frame.minY))
            }
            from.press(forDuration: 0.05, thenDragTo: form.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.05)),
                       withVelocity: .slow, thenHoldForDuration: 0.1)
            if let before, element.exists, abs(element.frame.minY - before) < 1 {
                XCTFail("the form did not move: \(element) stays at y \(before)", file: file, line: line)
                return element
            }
        }
        XCTAssertTrue(element.exists && element.isTappable, "\(element) is not on screen", file: file, line: line)
        return element
    }

    /// For the message of an assertion that fails anyway: the scroll views
    /// and the last 30 of the labels that `line` makes
    /// a line of, with their frames, all read in one moment.
    func whatStands(_ app: XCUIApplication, line: (String) -> String?) -> String {
        guard let root = try? app.snapshot() else { return "no tree" }
        var lists: [String] = [], lines: [String] = []
        func visit(_ e: XCUIElementSnapshot) {
            let at = String(format: "(%.0f,%.0f %.0fx%.0f)", e.frame.minX, e.frame.minY, e.frame.width, e.frame.height)
            if e.elementType == .scrollView { lists.append(e.identifier + at) }
            if let text = line(e.label), lines.last != text + at { lines.append(text + at) }
            e.children.forEach(visit)
        }
        visit(root)
        return "lists \(lists.joined(separator: " ")); \(lines.count) lines: \(lines.suffix(30).joined(separator: " | "))"
    }

    /// Swipes down until the top of the list shows, for a test that scrolled
    /// past what it needs next.
    func scrollToTop(_ app: XCUIApplication, maxSwipes: Int = 6) {
        for _ in 0 ..< maxSwipes { app.swipeDown(velocity: .fast) }
    }

    /// Asserts that the elements with these identifiers come in this order
    /// from the top of the list. At the accessibility sizes only the rows
    /// near the screen are in the tree, so each is found by scrolling down,
    /// and two rows are compared whenever both are in the tree.
    func assertListOrder(_ app: XCUIApplication, _ identifiers: [String], file: StaticString = #filePath, line: UInt = #line) {
        scrollToTop(app)
        var previous: XCUIElement?
        for id in identifiers {
            let element = app.descendants(matching: .any).matching(identifier: id).firstMatch
            for _ in 0 ..< 10 {
                if element.exists, let frame = try? element.snapshot().frame, app.frame.contains(CGPoint(x: frame.midX, y: frame.midY)) { break }
                app.swipeUp(velocity: .slow)
            }
            XCTAssertTrue(element.exists, "\(id) is in the list", file: file, line: line)
            if let previous, previous.exists, element.exists {
                XCTAssertLessThan(previous.frame.minY, element.frame.minY, "\(previous.identifier) comes before \(id)", file: file, line: line)
            }
            previous = element
        }
    }

    /// Waits until exactly one voice capsule can be touched and `place` holds for its frame. The demo
    /// keeps a covered capsule under its cover, so `firstMatch` can be the wrong one.
    func waitForCapsule(_ app: XCUIApplication, timeout: TimeInterval = 10, _ place: (CGRect) -> Bool) -> Bool {
        let deadline = Date().addingTimeInterval(timeout)
        repeat {
            // A snapshot per capsule: one fading out between two reads must not fail the test.
            let touchable = app.scrollViews.matching(identifier: "voice.capsule").allElementsBoundByIndex
                .filter(\.isHittable).compactMap { try? $0.snapshot().frame }
            if touchable.count == 1, place(touchable[0]) { return true }
            usleep(100_000)
        } while Date() < deadline
        return false
    }

    /// Swipes the screen up until `element` sits clear of the voice
    /// capsule floating over the bottom of the main view. On a short
    /// phone a card's last row can end under the capsule, where XCTest
    /// still calls it hittable but a tap lands on the capsule's buttons.
    func revealAboveCapsule(_ app: XCUIApplication, _ element: XCUIElement, maxSwipes: Int = 4, file: StaticString = #filePath, line: UInt = #line) -> XCUIElement {
        // The demo keeps the real main view, and its capsule, under its cover.
        let capsule = app.scrollViews.matching(identifier: "voice.capsule").firstMatch
        func clear() -> Bool {
            guard element.isTappable else { return false }
            guard capsule.exists, let top = try? capsule.snapshot().frame.minY else { return true }
            return element.frame.maxY <= top
        }
        for _ in 0 ..< maxSwipes where !clear() { app.swipeUp(velocity: .slow) }
        XCTAssertTrue(clear(), "\(element) stays under the voice capsule", file: file, line: line)
        return element
    }

    /// Closes an open menu by tapping outside it: at `point`, else at the
    /// left edge halfway down. The tap also reaches what is under it (on
    /// iPadOS a tap outside a menu is not swallowed), so a screen with a
    /// control there passes a `point` where nothing opens.
    /// Taps until `item` (an item of the open menu) is gone, so a tap
    /// that lands while the menu still animates in is not lost.
    func closeMenu(_ app: XCUIApplication, item: String? = nil, at point: XCUICoordinate? = nil) {
        for _ in 0 ..< 4 {
            sleep(1)
            (point ?? app.coordinate(withNormalizedOffset: CGVector(dx: 0.03, dy: 0.45))).tap()
            guard let item else { sleep(1); return }
            let gone = NSPredicate(format: "exists == false")
            let wait = XCTNSPredicateExpectation(predicate: gone, object: app.buttons[item])
            if XCTWaiter().wait(for: [wait], timeout: 2) == .completed { return }
        }
    }

    /// Taps the first match that has a place on screen, at the middle of
    /// the frame it has now. A menu item can lose its frame between the
    /// check and the tap (the menu closes or is rebuilt when the state
    /// under it changes), and both `isHittable` and an element `tap()` then
    /// fail the test; a coordinate tap cannot, and `tapMenuItem(until:)`
    /// notices one that landed nowhere. The copy under the demo's cover
    /// sits at the same place, and a coordinate tap reaches the top one.
    private func tapOnScreen(_ app: XCUIApplication, _ query: XCUIElementQuery) -> Bool {
        guard let point = onScreenCenter(app, query) else { return false }
        let screen = app.frame
        app.coordinate(withNormalizedOffset: .zero).withOffset(CGVector(dx: point.x - screen.minX, dy: point.y - screen.minY)).tap()
        return true
    }

    /// The middle of the first match that has a place on screen.
    private func onScreenCenter(_ app: XCUIApplication, _ query: XCUIElementQuery) -> CGPoint? {
        let screen = app.frame
        for i in 0 ..< query.count {
            guard let frame = try? query.element(boundBy: i).snapshot().frame else { continue }
            guard frame.minX.isFinite, frame.minY.isFinite, !frame.isEmpty else { continue }
            let center = CGPoint(x: frame.midX, y: frame.midY)
            if screen.contains(center) { return center }
        }
        return nil
    }

    /// Taps the first match that UIKit reports as hittable, by coordinate.
    private func tapTappable(_ app: XCUIApplication, _ query: XCUIElementQuery) -> Bool {
        guard let point = tappableCenter(query) else { return false }
        let screen = app.frame
        app.coordinate(withNormalizedOffset: .zero).withOffset(CGVector(dx: point.x - screen.minX, dy: point.y - screen.minY)).tap()
        return true
    }

    private func tappableCenter(_ query: XCUIElementQuery) -> CGPoint? {
        // When the demo covers the real app, both copies can report as
        // hittable at the same coordinates. SwiftUI exposes the covered
        // copy first, so prefer the last match (the visible demo copy).
        for i in (0 ..< query.count).reversed() {
            let element = query.element(boundBy: i)
            guard element.isTappable, let frame = try? element.snapshot().frame else { continue }
            return CGPoint(x: frame.midX, y: frame.midY)
        }
        return nil
    }

    /// Repeatedly opens the composer, types and closes it with `type.close`.
    /// Uses a fixed small cycle count (overridable via `SHEEPDOG_STRESS_CYCLES`
    /// for local soaking) with generous per-cycle timeouts and no wall-clock
    /// budget assertion so slower CI runners never flake.
    func stressCloseTypingBox(_ app: XCUIApplication, cycles: Int = 5, file: StaticString = #filePath, line: UInt = #line) {
        let totalCycles = max(1, ProcessInfo.processInfo.environment["SHEEPDOG_STRESS_CYCLES"].flatMap(Int.init) ?? cycles)
        // Under `-sheepdogOpenDemo`, SwiftUI exposes the covered unconfigured
        // root `MainView` first, where `controls.type` is disabled (`canType == false`).
        // Filtering on `isEnabled == true` selects only the visible demo copy
        // (and is absent while `CapsuleComposer` is open).
        let typeButtons = app.buttons.matching(NSPredicate(format: "identifier == 'controls.type' AND isEnabled == true"))
        let field = app.textFields.matching(identifier: "type.field").firstMatch
        let close = app.buttons.matching(identifier: "type.close").firstMatch
        for cycle in 1 ... totalCycles {
            XCTAssertTrue(typeButtons.firstMatch.waitForExistence(timeout: 15), "cycle \(cycle): controls.type", file: file, line: line)
            let openDeadline = Date().addingTimeInterval(15)
            while !field.exists, Date() < openDeadline {
                if tapElementTappable(typeButtons) {
                    _ = field.waitForExistence(timeout: 2)
                } else {
                    usleep(100_000)
                }
            }
            XCTAssertTrue(field.exists, "cycle \(cycle): tapping controls.type opened type.field", file: file, line: line)
            typeWhenFocused(field, "a", file: file, line: line)
            if close.isTappable { close.tap() } else { tapWhenTappable(close, "cycle \(cycle): type.close", file: file, line: line) }
            if field.exists {
                XCTAssertTrue(field.waitForNonExistence(timeout: 10), "cycle \(cycle): composer closed", file: file, line: line)
            }
            XCTAssertTrue(typeButtons.firstMatch.waitForExistence(timeout: 10), "cycle \(cycle): controls.type returned", file: file, line: line)
        }
    }

    /// Activates the matched accessibility element itself. This preserves
    /// which copy was selected when the demo and the covered app share an
    /// identifier; a coordinate tap would hit whichever copy is visually on
    /// top, which may not be the menu whose item was queried.
    private func tapElementTappable(_ query: XCUIElementQuery) -> Bool {
        for i in (0 ..< query.count).reversed() {
            let element = query.element(boundBy: i)
            if element.isTappable {
                element.tap()
                return true
            }
        }
        return false
    }
}
