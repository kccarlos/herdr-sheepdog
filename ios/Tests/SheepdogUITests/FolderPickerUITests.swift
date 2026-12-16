import XCTest

/// The folder picker and New shell ▸ Where on the offline demo, whose
/// small folder tree sits under ~/code (`DemoFolders`).
///
/// `TEST_RUNNER_SHEEPDOG_DEMO_SHOTS=<directory>` saves screenshots there.
final class FolderPickerUITests: XCTestCase {
    override func setUpWithError() throws {
        continueAfterFailure = false
    }

    private func shot(_ name: String) {
        let environment = ProcessInfo.processInfo.environment
        guard let dir = environment["SHEEPDOG_DEMO_SHOTS"] else { return }
        let suffix = environment["SHEEPDOG_DEMO_SHOTS_SUFFIX"].map { "-" + $0 } ?? ""
        try? XCUIScreen.main.screenshot().pngRepresentation.write(to: URL(fileURLWithPath: dir).appendingPathComponent(name + suffix + ".png"))
    }

    private func launch() -> XCUIApplication {
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogDemoSilent", "-sheepdogOpenDemo"]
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
        tapWhenTappable(app.buttons["folders.entry.website"], "website")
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
        typeWhenFocused(field, "~/Desktop/old-app\n")
        let error = app.staticTexts["folders.pasteError"]
        XCTAssertTrue(error.waitForExistence(timeout: 10))
        XCTAssertTrue(error.label.hasPrefix("That path is outside your project folders"), error.label)
        waitForLabel(app.staticTexts["folders.current"], "~/code")
        shot("folders-paste-outside")
        replaceText(field, with: "~/code/notes")
        waitForLabel(app.staticTexts["folders.current"], "~/code/notes")
        XCTAssertFalse(error.exists)

        tapWhenTappable(app.buttons["folders.new"], "New folder here")
        let name = app.textFields["folders.newName"]
        typeWhenFocused(name, ".hidden")
        XCTAssertTrue(app.staticTexts["folders.newError"].waitForExistence(timeout: 5), "the name rule, before the daemon")
        XCTAssertFalse(app.buttons["folders.create"].isEnabled)
        replaceText(name, with: "new-app")
        tapWhenTappable(app.buttons["folders.create"], "Create")
        waitForLabel(app.staticTexts["folders.current"], "~/code/notes/new-app")
        let use = app.buttons["folders.use"]
        waitForLabel(use, "Use new-app")
        XCTAssertTrue(use.isEnabled)
        shot("folders-created")
    }

    /// Catches: + ▸ New shell opening the first project folder without
    /// asking, or the picker refusing a root for a shell (can_shell).
    func testNewShellAsksWhereFirst() throws {
        let app = launch()
        showAgentsPane(app)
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
