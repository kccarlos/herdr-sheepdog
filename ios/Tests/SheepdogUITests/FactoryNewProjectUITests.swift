import XCTest

/// **+ ▸ New factory project** against `StubDaemon`: a folder and a sentence, the checks that run by
/// themselves and show only what fails, Start, and the empty and error states.
final class FactoryNewProjectUITests: UITestCase {
    override func setUpWithError() throws { continueAfterFailure = false }

    private func launch(host: String) -> XCUIApplication {
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogComputers", "Work Mac=\(host)"]
        app.launch()
        return app
    }

    private func startButton(_ app: XCUIApplication) -> XCUIElement { app.buttons["factoryNewProject.start"].firstMatch }

    private func waitUntilOn(_ button: XCUIElement, _ message: String) {
        let on = XCTNSPredicateExpectation(predicate: NSPredicate(format: "exists == true AND enabled == true"), object: button)
        XCTAssertEqual(XCTWaiter().wait(for: [on], timeout: 15), .completed, message)
    }

    /// With the keyboard up the form scrolls from above the goal field (`revealInForm`).
    private func revealBelowGoal(_ app: XCUIApplication, _ element: XCUIElement, file: StaticString = #filePath, line: UInt = #line) -> XCUIElement {
        revealInForm(app.descendants(matching: .any)["factoryNewProject.sheet"].firstMatch, element,
                     avoiding: app.descendants(matching: .any)["factoryNewProject.goal"].firstMatch, file: file, line: line)
    }

    private static let failingChecks = #"{"results":[{"name":"git version","status":"ok","detail":"git version 2.47.1"},{"name":"start codex","status":"fail","detail":"codex is not signed in","fix":"run: codex login"},{"name":"start agy","status":"fail","detail":"agy is not signed in","fix":"run agy without arguments and sign in"},{"name":"base protection","status":"warn","detail":"main has no branch protection"}]}"#
    private static let passingChecks = #"{"results":[{"name":"git version","status":"ok","detail":"git version 2.47.1"},{"name":"base protection","status":"warn","detail":"main has no branch protection"}]}"#

    private static let fullDiskChecks = #"{"results":[{"name":"disk","status":"warn","detail":"volume / is 97% full","fix":"free space on /"}]}"#

    private static let existingPhotos = #"[{"id":"proj-photos","name":"photos","goal":"Faster thumbnails","state":"stopped","counts":{"done":2,"queued":4},"folder":"~/code/photos"}]"#
    private static let startedProjects = #"[{"id":"proj-notes","name":"notes","goal":"A notes page with search","state":"running","counts":{},"folder":"~/code/notes","coordinator_pane":"coord-notes-1"},{"id":"proj-photos","name":"photos","goal":"Faster thumbnails","state":"stopped","counts":{"done":2,"queued":4},"folder":"~/code/photos"}]"#
    private static let spacesWithMixedFolders = #"""
    {"spaces":[
      {"id":"w1","name":"notes","path":"~/code/notes","git":true,"worktree":false,"agents":[],"shells":[],"commands":[]},
      {"id":"w2","name":"photos","path":"~/code/photos","git":true,"worktree":false,"agents":[],"shells":[],"commands":[]}
    ],"folders":[
      {"name":"drafts","path":"~/Documents/drafts","git":false}
    ],"kinds":[{"kind":"claude","name":"Claude"}],"worktrees":true,"needs_access":[]}
    """#

    // slow: shares a launch. The whole New project flow took 56 to 80 s on CI (December 2026), before step 5 joined it.
    func testPlusMenuNewProjectValidationCheckFailureRetryAndBoardNavigation() throws {
        let stub = try StubDaemon(.computer(name: "Work Mac", agents: "[]", questions: "[]", factory: Self.existingPhotos))
        stub.helloFeatures = ["agent-actions"]
        stub.enableEvents = true
        stub.spacesJSON = Self.spacesWithMixedFolders
        stub.checkHandler = { _ in (200, Self.failingChecks) }
        let host = try stub.start(); defer { stub.stop() }

        let app = launch(host: host)
        showAgentsPane(app)
        XCTAssertTrue(app.descendants(matching: .any)["flock.factory.proj-photos"].waitForExistence(timeout: 15))

        // 1. `+` menu shows "New factory project" next to "New agent" and "New shell".
        tapWhenTappable(app.buttons["toolbar.new"].firstMatch, "New menu")
        let newAgent = app.buttons["new.agent"].firstMatch
        let newFactory = app.buttons["new.factoryProject"].firstMatch
        let newShell = app.buttons["new.shell"].firstMatch
        XCTAssertTrue(newFactory.waitForExistence(timeout: 5))
        XCTAssertTrue(newAgent.exists && newShell.exists)
        // No voice session has started: the daemon's features come from /api/hello.
        expectation(for: NSPredicate(format: "isEnabled == true"), evaluatedWith: newAgent)
        waitForExpectations(timeout: 5)
        XCTAssertEqual(newFactory.label, "New factory project, Agree on a plan, then agents build it.")
        XCTAssertFalse(app.buttons["new.project"].firstMatch.isEnabled, "this computer's Sheepdog is from before projects")
        let sheet = app.descendants(matching: .any)["factoryNewProject.sheet"].firstMatch
        tapMenuItem(app, menu: "toolbar.new", item: "new.factoryProject", until: sheet)

        // 2. An existing project cannot be picked, a folder without git is refused, and Start stays off.
        let photosRow = app.buttons["photos, Already a factory project. Open it to give it a new goal."].firstMatch
        XCTAssertTrue(photosRow.waitForExistence(timeout: 10))
        XCTAssertFalse(photosRow.isEnabled, "existing project folder cannot be picked")

        let startBtn = startButton(app)
        XCTAssertTrue(startBtn.waitForExistence(timeout: 5))
        XCTAssertFalse(startBtn.isEnabled, "Start disabled before folder and goal")
        XCTAssertTrue(app.staticTexts["Start turns on when a folder is picked."].exists)

        tapWhenTappable(scrollToVisible(app, app.buttons["drafts, Not a git repository"].firstMatch), "non-git folder")
        XCTAssertTrue(app.staticTexts["This folder is not a git repository. Pick another folder, or make it one."].waitForExistence(timeout: 5))
        XCTAssertFalse(startBtn.isEnabled)

        tapWhenTappable(scrollToVisible(app, app.buttons["notes"].firstMatch), "notes git folder")
        XCTAssertTrue(app.staticTexts["Start turns on when you say what you want to work on."].waitForExistence(timeout: 5))
        XCTAssertEqual(stub.checkBodies().count, 0, "nothing to check before there is something to start")

        // 3. A sentence is there: the checks run once by themselves, and only the failures show.
        let goalField = scrollToVisible(app, app.descendants(matching: .any)["factoryNewProject.goal"].firstMatch)
        typeWhenFocused(goalField, "A notes page with search")
        let signedOut = app.staticTexts["codex is not signed in"].firstMatch
        XCTAssertTrue(signedOut.waitForExistence(timeout: 10))
        XCTAssertTrue(app.buttons["Copy the command codex login"].firstMatch.exists)
        XCTAssertTrue(app.staticTexts.matching(NSPredicate(format: "label CONTAINS 'Fix: run agy without arguments and sign in'")).firstMatch.exists)
        XCTAssertFalse(app.staticTexts["git version 2.47.1"].exists || app.staticTexts["main has no branch protection"].exists)
        XCTAssertFalse(startBtn.isEnabled, "a failed check keeps Start off")
        XCTAssertTrue(app.staticTexts["Start turns on when no check fails."].exists)
        XCTAssertEqual(stub.checkBodies().count, 1, "not once per letter")
        XCTAssertEqual(stub.requests("POST /api/factory/projects/start"), 0)

        // 4. Check again says when nobody answers, and clears what is fixed; a check that fails at Start
        //    comes back the same way.
        stub.checkHandler = { _ in (500, "{}") }
        tapWhenTappable(revealBelowGoal(app, app.buttons["Check again"].firstMatch), "Check again (no answer)")
        let noAnswer = app.staticTexts["Can't run the start checks: sheepdog did not answer in time. Check that sheepdog is running, then check again."].firstMatch
        XCTAssertTrue(noAnswer.waitForExistence(timeout: 10))
        XCTAssertTrue(signedOut.exists && !startBtn.isEnabled, "the known failures stay")
        stub.checkHandler = { _ in (200, Self.passingChecks) }
        tapWhenTappable(revealBelowGoal(app, app.buttons["Check again"].firstMatch), "Check again (passing)")
        waitUntilOn(startBtn, "passing checks turn Start on")
        XCTAssertFalse(signedOut.exists || noAnswer.exists)

        // A full disk shows after a refused Start's checks, leaves Start on, and Check again clears it once space is freed.
        stub.startHandler = { _ in
            (400, #"{"error":"not starting","results":[{"name":"disk","status":"warn","detail":"volume / is 97% full"},{"name":"start codex","status":"fail","detail":"codex is not signed in"}]}"#)
        }
        tapWhenTappable(revealBelowGoal(app, startBtn), "Start (refused, disk full)")
        let fullDisk = app.staticTexts["volume / is 97% full"].firstMatch
        XCTAssertTrue(fullDisk.waitForExistence(timeout: 10))
        stub.checkHandler = { _ in (200, Self.fullDiskChecks) }
        tapWhenTappable(revealBelowGoal(app, app.buttons["Check again"].firstMatch), "Check again (disk still full)")
        waitUntilOn(startBtn, "a full disk does not keep Start off")
        XCTAssertTrue(fullDisk.exists)
        stub.checkHandler = { _ in (200, Self.passingChecks) }
        tapWhenTappable(revealBelowGoal(app, app.buttons["Check again"].firstMatch), "Check again (space freed)")
        XCTAssertTrue(fullDisk.waitForNonExistence(timeout: 10))

        stub.startHandler = { _ in
            (400, #"{"error":"not starting; fix these first","results":[{"name":"start codex","status":"fail","detail":"codex is not signed in","fix":"run: codex login"}]}"#)
        }
        tapWhenTappable(revealBelowGoal(app, startBtn), "Start (refused by a check)")
        XCTAssertTrue(signedOut.waitForExistence(timeout: 10))
        XCTAssertFalse(startBtn.isEnabled)
        XCTAssertTrue(stub.startBodies().contains { $0.contains("~/code/notes") && $0.contains("A notes page with search") })

        tapWhenTappable(revealBelowGoal(app, app.buttons["Check again"].firstMatch), "Check again (fixed)")
        waitUntilOn(startBtn, "a fixed check turns Start on")

        // 5. Start says when the computer does not know this phone, and when the factory is not there.
        stub.startHandler = { _ in (403, #"{"code":"proof_required","error":"proof_required"}"#) }
        tapWhenTappable(revealBelowGoal(app, startBtn), "Start (unpaired)")
        XCTAssertTrue(app.staticTexts["Not started: Work Mac no longer knows this phone. Pair this phone again in Settings ▸ Work Mac, then press Start again."].waitForExistence(timeout: 10))
        stub.factoryUnavailable = true
        tapWhenTappable(revealBelowGoal(app, startBtn), "Start (factory unavailable)")
        XCTAssertTrue(app.staticTexts["The factory is not available on Work Mac"].waitForExistence(timeout: 10))
        XCTAssertTrue(app.buttons["Copy the command hc server start"].firstMatch.exists)
        // The factory is back: the sentence is still there, and the folder is checked again unasked.
        // That check is not answered: Start, which checks again, is on.
        stub.factoryUnavailable = false
        stub.checkHandler = { _ in (500, "{}") }
        let checks = stub.checkBodies().count
        tapWhenTappable(app.buttons["Check again"].firstMatch, "Check again (factory back)")
        let checked = XCTNSPredicateExpectation(predicate: NSPredicate { _, _ in stub.checkBodies().count > checks }, object: nil)
        XCTAssertEqual(XCTWaiter().wait(for: [checked], timeout: 10), .completed, "the folder is checked again")
        waitUntilOn(startBtn, "an unanswered check leaves Start on")
        XCTAssertEqual(goalField.value as? String, "A notes page with search")

        stub.startHandler = { [weak stub] _ in
            stub?.factoryState = Self.startedProjects
            stub?.screens["coord-notes-1"] = "Here is what I understood\n"
            stub?.factoryGraphs["proj-notes"] = #"{"protocol":1,"project":"proj-notes","folder":"~/code/notes","tasks":[]}"#
            stub?.emitFactoryChanged(project: "proj-notes")
            return (200, #"{"ok":true,"device_id":"dev-1"}"#)
        }

        tapWhenTappable(revealBelowGoal(app, startBtn), "Start project (passing)")
        let terminal = app.descendants(matching: .any)["agentScreen.terminal"].firstMatch
        XCTAssertTrue(terminal.waitForExistence(timeout: 15), "Start lands in the coordinator's terminal")
        let greets = XCTNSPredicateExpectation(predicate: NSPredicate(format: "value CONTAINS 'what I understood'"), object: terminal)
        XCTAssertEqual(XCTWaiter().wait(for: [greets], timeout: 15), .completed)

        app.navigationBars.buttons.element(boundBy: 0).tap()
        showAgentsPane(app)
        XCTAssertTrue(scrollToVisible(app, app.descendants(matching: .any)["flock.factory.proj-notes"].firstMatch).exists)
    }

    /// Typing the goal brings the keyboard up over the bottom of the form; the failed checks that come
    /// back while typing, Check again and then Start used to stay under it until the form was dragged.
    func testFailedChecksAndStartShowAboveTheKeyboard() throws {
        let stub = try StubDaemon(.computer(name: "Work Mac", agents: "[]", questions: "[]", factory: "[]"))
        stub.helloFeatures = ["agent-actions"]
        stub.spacesError = (502, #"{"error":"herdr does not answer"}"#)
        stub.spacesJSON = Self.spacesWithMixedFolders
        stub.checkHandler = { _ in (200, Self.failingChecks) }
        let host = try stub.start(); defer { stub.stop() }

        // On iPad the keyboard takes most of a landscape screen, and the + menu is in the sidebar.
        let pad = UIDevice.current.userInterfaceIdiom == .pad
        if pad {
            XCUIDevice.shared.orientation = .landscapeLeft
            addTeardownBlock { XCUIDevice.shared.orientation = .portrait }
        }
        let app = launch(host: host)
        if pad {
            XCTAssertTrue(app.descendants(matching: .any)["sidebar.empty"].waitForExistence(timeout: 15))
        } else {
            showAgentsPane(app)
            XCTAssertTrue(app.descendants(matching: .any)["flock.empty"].waitForExistence(timeout: 15))
        }
        let sheet = app.descendants(matching: .any)["factoryNewProject.sheet"].firstMatch
        tapMenuItem(app, menu: "toolbar.new", item: "new.factoryProject", until: sheet)
        XCTAssertTrue(app.staticTexts["An agent, the coordinator, talks it over with you. Then it plans the tasks, and other agents build and review them."].exists)
        XCTAssertTrue(app.staticTexts.matching(NSPredicate(format: "label CONTAINS 'herdr cannot be reached on Work Mac'")).firstMatch.waitForExistence(timeout: 10))
        stub.spacesError = nil
        tapWhenTappable(app.buttons["Try again"].firstMatch, "Try again (folders)")
        tapWhenTappable(scrollToVisible(app, app.buttons["notes"].firstMatch), "notes git folder")
        let goal = app.descendants(matching: .any)["factoryNewProject.goal"].firstMatch
        typeWhenFocused(goal, "A notes page with search")
        let keyboard = app.keyboards.firstMatch
        XCTAssertTrue(keyboard.waitForExistence(timeout: 5))
        let failure = app.staticTexts["codex is not signed in"].firstMatch
        XCTAssertTrue(failure.waitForExistence(timeout: 10))
        waitAboveKeyboard(failure, keyboard, "the first failed check")
        XCTAssertTrue(goal.isTappable, "the goal field stays on screen")
        shot("new-project-checks-keyboard")
        let checkAgain = app.buttons["Check again"].firstMatch
        if pad {
            // A landscape iPad has room above its keyboard for the field and one check: the rest is a drag away.
            _ = revealBelowGoal(app, checkAgain)
        }
        waitAboveKeyboard(checkAgain, keyboard, "Check again, below the failed checks")

        stub.checkHandler = { _ in (200, Self.passingChecks) }
        tapWhenTappable(checkAgain, "Check again")
        let start = startButton(app)
        waitUntilOn(start, "passing checks turn Start on")
        XCTAssertTrue(keyboard.exists, "the keyboard is still up")
        waitAboveKeyboard(start, keyboard, "Start")
        shot("new-project-start-keyboard")
    }

    /// Waits until the element can be tapped above the keyboard, without a drag.
    private func waitAboveKeyboard(_ element: XCUIElement, _ keyboard: XCUIElement, _ what: String,
                                   file: StaticString = #filePath, line: UInt = #line) {
        let above = NSPredicate { _, _ in
            element.isTappable && element.frame.maxY <= keyboard.frame.minY
        }
        let wait = XCTWaiter().wait(for: [XCTNSPredicateExpectation(predicate: above, object: nil)], timeout: 5)
        XCTAssertEqual(wait, .completed, "\(what) is under the keyboard: \(element.frame) vs \(keyboard.frame)", file: file, line: line)
    }

    private func shot(_ name: String) {
        guard let dir = ProcessInfo.processInfo.environment["SHEEPDOG_SHOTS"], !dir.isEmpty else { return }
        let idiom = UIDevice.current.userInterfaceIdiom == .pad ? "ipad" : "iphone"
        try? XCUIScreen.main.screenshot().pngRepresentation
            .write(to: URL(fileURLWithPath: dir).appendingPathComponent("\(name)-\(idiom).png"))
    }

    /// A drag down from the top of the form, as a person puts the keyboard away, used to close the
    /// sheet and lose the typed goal.
    func testDragDownToHideKeyboardKeepsTheGoal() throws {
        let stub = try StubDaemon(.computer(name: "Work Mac", agents: "[]", questions: "[]", factory: "[]"))
        stub.helloFeatures = ["agent-actions"]
        let host = try stub.start(); defer { stub.stop() }

        let app = launch(host: host)
        showAgentsPane(app)
        XCTAssertTrue(app.descendants(matching: .any)["flock.empty"].waitForExistence(timeout: 15))
        let sheet = app.descendants(matching: .any)["factoryNewProject.sheet"].firstMatch
        tapMenuItem(app, menu: "toolbar.new", item: "new.factoryProject", until: sheet)
        let goal = app.descendants(matching: .any)["factoryNewProject.goal"].firstMatch
        typeWhenFocused(goal, "A notes page with search")
        let keyboard = app.keyboards.firstMatch
        XCTAssertTrue(keyboard.waitForExistence(timeout: 5))

        func dragDown() {
            sheet.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.15))
                .press(forDuration: 0.05, thenDragTo: app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.95)),
                       withVelocity: .default, thenHoldForDuration: 0.1)
        }
        // The keyboard has scrolled the form, so the first drag only scrolls it back. The second pulls the sheet.
        dragDown()
        XCTAssertTrue(keyboard.waitForNonExistence(timeout: 5), "the drag puts the keyboard away")
        dragDown()
        XCTAssertFalse(sheet.waitForNonExistence(timeout: 2), "the drag closed New project")
        XCTAssertEqual(goal.value as? String, "A notes page with search", "the goal is kept")

        // Cancel still closes it with a goal typed.
        tapWhenTappable(app.buttons["Cancel"].firstMatch, "Cancel")
        XCTAssertTrue(sheet.waitForNonExistence(timeout: 5), "Cancel closes New project")
    }
}
