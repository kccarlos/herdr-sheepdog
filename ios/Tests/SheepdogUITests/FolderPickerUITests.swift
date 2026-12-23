import XCTest

/// The folder picker and New shell ▸ Where on the offline demo, whose
/// small folder tree sits under ~/code (`DemoFolders`).
///
/// `TEST_RUNNER_SHEEPDOG_DEMO_SHOTS=<directory>` saves screenshots there.
final class FolderPickerUITests: UITestCase {
    override func setUpWithError() throws {
        continueAfterFailure = false
    }

    /// The iPad run turns to landscape (the sidebar's + menu): turn back, so
    /// the classes after this one start as they would alone.
    override func tearDownWithError() throws {
        if UIDevice.current.userInterfaceIdiom == .pad { XCUIDevice.shared.orientation = .portrait }
    }

    /// Kept in the result bundle when `SHEEPDOG_SHOT_ATTACH` is set (devices:
    /// TEST_RUNNER_SHEEPDOG_SHOT_ATTACH=1), and written to
    /// `SHEEPDOG_DEMO_SHOTS` when set (simulators).
    private func shot(_ name: String) {
        let screenshot = XCUIScreen.main.screenshot()
        if ProcessInfo.processInfo.environment["SHEEPDOG_SHOT_ATTACH"] != nil {
            let attachment = XCTAttachment(screenshot: screenshot)
            attachment.name = name
            attachment.lifetime = .keepAlways
            add(attachment)
        }
        guard let dir = ProcessInfo.processInfo.environment["SHEEPDOG_DEMO_SHOTS"] else { return }
        try? screenshot.pngRepresentation.write(to: URL(fileURLWithPath: dir).appendingPathComponent(name + ".png"))
    }

    private func launch() -> XCUIApplication {
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogDemoSilent", "-sheepdogOpenDemo"]
        // SHEEPDOG_LOOK (TEST_RUNNER_SHEEPDOG_LOOK=1 on a device): dark at AX5, by launch argument, not the device's settings.
        if ProcessInfo.processInfo.environment["SHEEPDOG_LOOK"] != nil {
            app.launchArguments += ["-sheepdogDark", "-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"]
        }
        // On an iPad (screenshots only; CI runs this class on an iPhone) the + menu is in the sidebar.
        if UIDevice.current.userInterfaceIdiom == .pad { XCUIDevice.shared.orientation = .landscapeLeft }
        app.launch()
        XCTAssertTrue(app.descendants(matching: .any)["demo.header"].waitForExistence(timeout: 15))
        return app
    }

    /// New agent ▸ Choose another folder… ▸ the picker, at ~/code.
    private func openPicker(_ app: XCUIApplication) {
        openNewAgent(app)
        tapWhenTappable(scrollToVisible(app, app.buttons["newAgent.chooseFolder"]), "Choose another folder")
        tapWhenTappable(app.buttons["folders.root.code"], "the root ~/code")
        waitForLabel(app.staticTexts["folders.current"], "~/code")
    }

    private func waitForLabel(_ element: XCUIElement, _ label: String, file: StaticString = #filePath, line: UInt = #line) {
        let holds = XCTNSPredicateExpectation(predicate: NSPredicate(format: "label == %@", label), object: element)
        XCTAssertEqual(XCTWaiter().wait(for: [holds], timeout: 10), .completed, "\(element) is not \(label)", file: file, line: line)
    }

    /// Catches: Choose another folder… still the typed-path step, Use
    /// allowed at a root (the daemon refuses an agent there), or the
    /// picked folder not reaching Which agent.
    func testNewAgentBrowsesToAFolder() throws {
        let app = launch()
        openPicker(app)
        XCTAssertFalse(app.buttons["folders.use"].isEnabled, "no agent at a root")
        shot("folders-at-root")
        // Under the Use bar at accessibility sizes: scroll to it first.
        tapWhenTappable(scrollToVisible(app, app.buttons["folders.entry.website"]), "website")
        waitForLabel(app.staticTexts["folders.current"], "~/code/website")
        let use = app.buttons["folders.use"]
        waitForLabel(use, "Use website")
        XCTAssertTrue(use.isEnabled)
        shot("folders-inside")
        tapWhenTappable(use, "Use website")
        XCTAssertTrue(app.buttons["newAgent.start"].waitForExistence(timeout: 10), "Which agent, with Start")
        XCTAssertTrue(app.switches["newAgent.worktree"].exists, "website is a repository: a worktree is possible")
    }

    /// Catches: a path outside the roots accepted or passed over in
    /// silence, a pasted path not opening before it is used, or New folder
    /// here not opening the new folder ready to use.
    func testPasteAPathThenMakeAFolder() throws {
        let app = launch()
        openPicker(app)
        let field = app.textFields["folders.path"]
        typeWhenFocused(field, "/tmp\n")
        let error = app.staticTexts["folders.pasteError"]
        XCTAssertTrue(error.waitForExistence(timeout: 10))
        XCTAssertTrue(error.label.hasPrefix("That path is outside your project folders"), error.label)
        waitForLabel(app.staticTexts["folders.current"], "~/code")
        shot("folders-paste-outside")
        replaceText(field, with: "~/code/notes")
        waitForLabel(app.staticTexts["folders.current"], "~/code/notes")
        XCTAssertFalse(error.exists)

        tapWhenTappable(scrollToVisible(app, app.buttons["folders.new"]), "New folder here")
        let name = app.textFields["folders.newName"]
        typeWhenFocused(name, ".hidden")
        XCTAssertTrue(app.staticTexts["folders.newError"].waitForExistence(timeout: 5), "the name rule, before the daemon")
        XCTAssertFalse(app.buttons["folders.create"].isEnabled)
        // Return would create it: delete and type instead, then tap Create.
        typeWhenFocused(name, String(repeating: XCUIKeyboardKey.delete.rawValue, count: 7) + "new-app")
        tapWhenTappable(scrollToVisible(app, app.buttons["folders.create"]), "Create")
        waitForLabel(app.staticTexts["folders.current"], "~/code/notes/new-app")
        let use = app.buttons["folders.use"]
        waitForLabel(use, "Use new-app")
        XCTAssertTrue(use.isEnabled)
        shot("folders-created")
        // The picker knows that it is not a repository, so Which agent says so.
        tapWhenTappable(use, "Use new-app")
        XCTAssertTrue(app.descendants(matching: .any)["newAgent.notGit"].waitForExistence(timeout: 10))
    }

    /// Catches: + ▸ New shell opening the first project folder without
    /// asking, or the picker refusing a root for a shell (can_shell).
    func testNewShellAsksWhereFirst() throws {
        let app = launch()
        if UIDevice.current.userInterfaceIdiom != .pad { showAgentsPane(app) }
        let place = app.descendants(matching: .any)["newShell.where"]
        tapMenuItem(app, menu: "toolbar.new", item: "new.shell", until: place)
        XCTAssertTrue(app.buttons["newShell.default"].waitForExistence(timeout: 10), "the default space")
        shot("new-shell-where")
        tapWhenTappable(scrollToVisible(app, app.buttons["newShell.chooseFolder"]), "Choose another folder")
        tapWhenTappable(app.buttons["folders.root.code"], "the root ~/code")
        let use = app.buttons["folders.use"]
        waitForLabel(use, "Open shell in ~/code")
        XCTAssertTrue(use.isEnabled, "a shell may open in a root")
        tapWhenTappable(use, "Open shell in ~/code")
        let header = app.descendants(matching: .any).matching(identifier: "shell.header").firstMatch
        XCTAssertTrue(header.waitForExistence(timeout: 10))
        XCTAssertTrue(header.label.contains("Shell · code"), header.label)
    }
}
