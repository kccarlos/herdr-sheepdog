import XCTest

/// Where something new starts: New agent and New project with two computers, and a project without a goal.
final class NewSheetsUITests: UITestCase {
    override func setUpWithError() throws { continueAfterFailure = false }

    private func launch(_ daemons: [ProjectDaemon]) throws -> XCUIApplication {
        let app = XCUIApplication()
        let computers = try daemons.map { "\($0.name)=\(try $0.stub.start())" }.joined(separator: ";")
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogComputers", computers]
        app.launch()
        return app
    }

    private func any(_ app: XCUIApplication, _ id: String) -> XCUIElement { app.descendants(matching: .any)[id].firstMatch }

    private func choose(_ app: XCUIApplication, _ name: String) {
        let row = app.buttons.matching(NSPredicate(format: "identifier == 'start.computer' AND label == %@", "Computer, \(name)")).firstMatch
        tapMenuItem(app, menu: "start.computer", item: "start.computer.\(name)", until: row)
    }

    /// Catches a project that starts on another computer than the sheet shows, and words that are lost with the choice.
    // ui-only: a menu over the sheet's row, pushed pages, and the request that leaves for the other computer.
    func testAProjectStartsOnTheChosenComputer() throws {
        let work = try ProjectDaemon(.none, goalIsOptional: false)
        let home = try ProjectDaemon(.none, name: "Home Mac", folder: "photos")
        let old = try ProjectDaemon(.none, name: "Studio")
        old.stub.projectsState = nil
        defer { for daemon in [work, home, old] { daemon.stub.stop() } }
        let app = try launch([work, home, old])
        showAgentsPane(app)
        tapMenuItem(app, menu: "toolbar.new", item: "new.project", until: any(app, "newProject.sheet"))
        XCTAssertTrue(app.buttons["start.computer"].firstMatch.waitForExistence(timeout: 10))
        XCTAssertEqual(app.buttons["start.computer"].firstMatch.label, "Computer, Work Mac", "the current computer")

        let start = app.buttons["newProject.start"].firstMatch
        typeWhenFocused(any(app, "newProject.name"), "Summer")
        typeWhenFocused(any(app, "newProject.goal"), "Move the garden site")
        let folder = app.buttons["newProject.folder"].firstMatch
        tapWhenTappable(folder, "Choose a folder")
        tapWhenTappable(app.buttons["projectFolders.garden"].firstMatch, "garden on Work Mac")
        XCTAssertTrue(folder.waitForExistence(timeout: 5))
        XCTAssertEqual(folder.label, "Folder garden, ~/garden")
        XCTAssertEqual(start.label, "Start project")

        tapWhenTappable(app.buttons["start.computer"].firstMatch, "the row Computer")
        let studio = app.buttons["start.computer.Studio"].firstMatch
        XCTAssertTrue(studio.waitForExistence(timeout: 10))
        XCTAssertFalse(studio.isEnabled, "its Sheepdog has no projects")
        XCTAssertTrue(studio.label.contains("Update Sheepdog there"), studio.label)
        choose(app, "Home Mac")
        XCTAssertEqual(any(app, "newProject.name").value as? String, "Summer", "the words stay")
        XCTAssertEqual(any(app, "newProject.goal").value as? String, "Move the garden site")
        XCTAssertEqual(folder.label, "Choose a folder", "the folder was on the other one")
        XCTAssertTrue(app.staticTexts["The folder was on Work Mac. Choose one here."].waitForExistence(timeout: 10))
        XCTAssertFalse(start.isEnabled)

        tapWhenTappable(folder, "Choose a folder")
        tapWhenTappable(app.buttons["projectFolders.photos"].firstMatch, "photos on Home Mac")
        tapWhenTappable(start, "Start")
        XCTAssertTrue(any(app, "project.page.p3k9").waitForExistence(timeout: 15), "Start opens the project")
        XCTAssertEqual(work.posted("/api/projects"), [], "nothing started on the other computer")
        let sent = home.posted("/api/projects")
        XCTAssertEqual(sent.count, 1)
        XCTAssertTrue(sent[0].contains("photos") && sent[0].contains("Move the garden site") && sent[0].contains("Summer"), sent[0])
    }

    /// Catches an agent that starts on the current computer though another one is chosen.
    // ui-only: a menu over the sheet's row, the second page, and the request that leaves for the other computer.
    func testAnAgentStartsOnTheChosenComputer() throws {
        let work = try ProjectDaemon(.none), home = try ProjectDaemon(.none, name: "Home Mac", folder: "photos")
        defer { work.stub.stop(); home.stub.stop() }
        let lock = NSLock()
        var starts: [String] = []
        for daemon in [work, home] {
            let name = daemon.name
            daemon.stub.routeHandler = { method, path, body in
                guard method == "POST", path == "/api/agents" else { return nil }
                lock.withLock { starts.append("\(name) \(body)") }
                return (200, #"{"spoken":"Claude is ready in photos.","pane_id":"w9:p1"}"#)
            }
        }
        let app = try launch([work, home])
        showAgentsPane(app)
        tapMenuItem(app, menu: "toolbar.new", item: "new.agent", until: any(app, "newAgent.where"))
        XCTAssertTrue(app.buttons["newAgent.folder.garden"].firstMatch.waitForExistence(timeout: 10))
        choose(app, "Home Mac")
        tapWhenTappable(app.buttons["newAgent.folder.photos"].firstMatch, "photos on Home Mac")
        home.stub.holdSuffix = "/api/agents"
        tapWhenTappable(scrollToVisible(app, app.buttons["newAgent.start"]), "Start")
        XCTAssertTrue(app.buttons["newAgent.close"].firstMatch.waitForExistence(timeout: 10))
        XCTAssertEqual(app.navigationBars.buttons.matching(NSPredicate(format: "label == 'New agent' OR label == 'Back'")).count, 0,
                       "no way back to another computer while it starts")
        home.stub.releaseHeld()
        let sent = XCTNSPredicateExpectation(predicate: NSPredicate { _, _ in lock.withLock { !starts.isEmpty } }, object: nil)
        XCTAssertEqual(XCTWaiter().wait(for: [sent], timeout: 15), .completed, "nothing was started")
        let made = lock.withLock { starts }
        XCTAssertEqual(made.count, 1)
        XCTAssertTrue(made[0].hasPrefix("Home Mac") && made[0].contains("photos"), made[0])
    }

    /// Catches a start without words that runs an agent, and a first message that is lost when the agent does not start.
    // ui-only: the empty page in place of the conversation, a suggestion sent with one tap, and the words back in the field.
    func testAProjectWithoutAGoalStartsWithItsFirstMessage() throws {
        let daemon = try ProjectDaemon(.none, failedStarts: 1)
        defer { daemon.stub.stop() }
        let app = try launch([daemon])
        showAgentsPane(app)
        tapMenuItem(app, menu: "toolbar.new", item: "new.project", until: any(app, "newProject.sheet"))
        XCTAssertFalse(app.buttons["start.computer"].exists, "one computer: nothing to choose")
        tapWhenTappable(app.buttons["newProject.folder"].firstMatch, "Choose a folder")
        tapWhenTappable(app.buttons["projectFolders.garden"].firstMatch, "garden")
        let create = app.buttons["newProject.start"].firstMatch
        XCTAssertTrue(create.waitForExistence(timeout: 5))
        XCTAssertEqual(create.label, "Create project")
        tapWhenTappable(create, "Create")

        XCTAssertTrue(app.staticTexts["What should be done first?"].waitForExistence(timeout: 15))
        XCTAssertFalse(app.buttons["project.status"].exists, "no line and no threads yet")
        XCTAssertFalse(daemon.posted("/api/projects")[0].contains("goal"))
        tapWhenTappable(app.buttons["project.begin.recentWork"].firstMatch, "Pick up recent work")
        XCTAssertTrue(any(app, "project.begin.failed").waitForExistence(timeout: 15), "why it did not start")
        let field = any(app, "project.composer")
        let words = field.value as? String ?? ""
        XCTAssertTrue(words.hasPrefix("Look at the recent work in this folder"), "the words are back: \(words)")
        daemon.stub.holdSuffix = "/say"
        tapWhenTappable(app.buttons["project.send"].firstMatch, "Send")
        XCTAssertTrue(any(app, "project.begin").waitForNonExistence(timeout: 10))
        typeWhenFocused(field, "Leave the blog")
        tapWhenTappable(app.buttons["project.send"].firstMatch, "Send, while the lead starts")
        XCTAssertTrue(app.staticTexts.matching(NSPredicate(format: "label CONTAINS 'Leave the blog'")).firstMatch.waitForExistence(timeout: 10),
                      "a second message goes out while the first starts the lead")
        daemon.stub.releaseHeld()
        XCTAssertTrue(any(app, "project.row.leave").waitForExistence(timeout: 15), "the conversation has begun")
        XCTAssertFalse(any(app, "project.begin").exists)
        XCTAssertEqual(app.staticTexts.matching(NSPredicate(format: "identifier BEGINSWITH 'agentChat.' AND label CONTAINS 'Look at the recent work'")).count, 1,
                       "the message stands once")
        XCTAssertEqual(daemon.posted("/say").count, 3, "one for each tap")
    }

    /// Catches a name that is not enough, a project that lands in another folder than the sheet shows, and a place that is not kept.
    // ui-only: what the row shows while a name is typed, the pushed page with its menu, and the request that leaves.
    func testANameIsEnoughForAProject() throws {
        let daemon = try ProjectDaemon(.none, newFolders: ["/Users/me/code", "/Users/me/sites"])
        defer { daemon.stub.stop() }
        let app = try launch([daemon])
        showAgentsPane(app)
        tapMenuItem(app, menu: "toolbar.new", item: "new.project", until: any(app, "newProject.sheet"))
        typeWhenFocused(any(app, "newProject.name"), "Pricing")
        let folder = app.buttons["newProject.folder"].firstMatch, create = app.buttons["newProject.start"].firstMatch
        func shows(_ label: String) {
            let told = XCTNSPredicateExpectation(predicate: NSPredicate(format: "label == %@", label), object: folder)
            XCTAssertEqual(XCTWaiter().wait(for: [told], timeout: 10), .completed, folder.label)
        }
        shows("New folder Pricing, ~/code/Pricing")
        tapWhenTappable(folder, "the new folder")
        tapMenuItem(app, menu: "projectFolders.place", item: "projectFolders.place./Users/me/sites", until: folder)
        shows("New folder Pricing, ~/sites/Pricing")
        XCTAssertEqual(any(app, "newProject.newFolder").label, "Sheepdog makes the folder ~/sites/Pricing.")
        tapWhenTappable(create, "Create")
        XCTAssertTrue(any(app, "project.page.p3k9").waitForExistence(timeout: 15), "Create opens the project")
        let sent = daemon.posted("/api/projects")
        XCTAssertEqual(sent.count, 1)
        let body = try XCTUnwrap(JSONSerialization.jsonObject(with: Data(sent[0].utf8)) as? [String: Any])
        XCTAssertEqual(body["new_folder"] as? [String: String], ["parent": "/Users/me/sites", "name": "Pricing"])
        XCTAssertNil(body["folder"])
        XCTAssertEqual(body["name"] as? String, "Pricing")
    }

    /// Catches a first message that is called "not started" and waits in the field, though only its answer was lost.
    // ui-only: the page goes on with the conversation, and the field stays empty.
    func testAFirstMessageWhoseAnswerIsLost() throws {
        let daemon = try ProjectDaemon(.empty)
        defer { daemon.stub.stop() }
        daemon.stub.lostSuffix = "/say"
        let app = try launch([daemon])
        showAgentsPane(app)
        tapWhenTappable(app.buttons["flock.project.p3k9"].firstMatch, "the project")
        tapWhenTappable(app.buttons["project.begin.plan"].firstMatch, "Make a plan")
        XCTAssertTrue(any(app, "project.row.leave").waitForExistence(timeout: 20), "the conversation has begun")
        XCTAssertFalse(any(app, "project.begin.failed").waitForExistence(timeout: 5))
        let words = any(app, "project.composer").value as? String ?? ""
        XCTAssertFalse(words.contains("plan this project"), "the words wait to be sent a second time: \(words)")
    }
}
