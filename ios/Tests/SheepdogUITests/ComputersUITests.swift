import XCTest

/// Several computers (dev/design/0007-app-redesign.md "The one rule for one
/// computer"), against `StubDaemon`s on loopback (no daemon checkout).
///
/// With one computer paired the Agents page names it (UI reach pass A), but
/// there is no computer-level switch: no Talk to, no computer in the capsule.
final class ComputersUITests: UITestCase {
    override func setUpWithError() throws {
        continueAfterFailure = false
    }

    /// UI reach pass A, one computer: the Agents page names it in a header
    /// that is not a fold button and marks the voice there; "Add a
    /// computer" ends the list and opens pairing. Still no computer-level
    /// switch: no Talk to, and the capsule does not name the computer.
    /// Catches the header hiding with one computer or in the empty state
    /// (FlockUnavailableView used to replace it), a dead Add a computer,
    /// and Talk to leaking into the one-computer menu.
    // slow: about 32 s. One launch covers the voice menu, the Agents page and the pairing
    // sheet; splitting it would add a second launch (about 10 s) for the same checks.
    func testOneComputerShowsItsNameButNoSwitch() throws {
        let stub = try StubDaemon(.daemon(update: nil))
        let host = try stub.start()
        defer { stub.stop() }

        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogComputers", "Work Mac=\(host)"]
        app.launch()

        // The voice menu: the connection, Manage computers… and Start; no Talk to.
        let menu = app.buttons["voice.menu"]
        XCTAssertTrue(menu.waitForExistence(timeout: 10))
        XCTAssertEqual(app.descendants(matching: .any).matching(NSPredicate(format: "identifier BEGINSWITH 'computerLabel.'")).count, 0,
                       "no computer name on the conversation pane")
        XCTAssertFalse(menu.label.contains("Work Mac"), "the capsule does not name the only computer: \(menu.label)")
        openMenu(app, "voice.menu", until: "voice.manageComputers")
        XCTAssertEqual(app.buttons.matching(NSPredicate(format: "identifier BEGINSWITH 'voice.talkTo' OR label BEGINSWITH 'Talk to'")).count, 0, "no Talk to with one computer")
        closeMenu(app, item: "voice.manageComputers")

        // The Agents page: the header above the empty state, not a button.
        showAgentsPane(app)
        let header = app.descendants(matching: .any).matching(identifier: "computerLabel.section.fixture-1").firstMatch
        XCTAssertTrue(header.waitForExistence(timeout: 10), "the one computer's header")
        XCTAssertTrue(header.label.hasPrefix("Work Mac, voice is here"), header.label)
        XCTAssertFalse(app.buttons["computerLabel.section.fixture-1"].exists, "nothing to fold with one computer")
        XCTAssertTrue(app.descendants(matching: .any)["flock.empty.refresh"].waitForExistence(timeout: 10), "the empty state under it")
        XCTAssertTrue(app.buttons["agents.addComputer"].exists, "Add a computer ends the list")
        shot(app, "agents-one")

        // Add a computer opens pairing.
        tapWhenTappable(app.buttons["agents.addComputer"], "Add a computer")
        let pairing = app.descendants(matching: .any).matching(NSPredicate(format: "identifier BEGINSWITH 'pairing.'")).firstMatch
        XCTAssertTrue(pairing.waitForExistence(timeout: 10), "the pairing sheet")
    }

    /// The header is there before the computer answers (the loading state
    /// used to replace the whole page), and Show screen stays for a Mac
    /// seen before, since Screen Sharing does not need sheepdog; it opens
    /// the shipped Show screen flow for that Mac. A closed port: connecting
    /// for the 30 s quiet period, then offline; the test takes either.
    func testTheHeaderAndShowScreenStayBeforeTheComputerAnswers() throws {
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogScreenMacFound", "-sheepdogComputers", "Work Mac=127.0.0.1:9"]
        app.launch()
        showAgentsPane(app)
        let header = app.descendants(matching: .any).matching(identifier: "computerLabel.section.fixture-1").firstMatch
        XCTAssertTrue(header.waitForExistence(timeout: 10), "the header before the computer answers")
        // Connecting for the first 30 s, then offline: both keep the header.
        XCTAssertTrue(header.label.contains("connecting") || header.label.contains("offline"), header.label)

        // Show screen: the first-time page, or the sign-in page once it was seen on this simulator.
        tapWhenTappable(app.buttons["computer.showScreen.section.fixture-1"], "Show screen")
        let page = app.navigationBars.matching(NSPredicate(format: "identifier IN %@", ["Show screen", "Sign in"])).firstMatch
        XCTAssertTrue(page.waitForExistence(timeout: 10), "Show screen's flow for Work Mac")
    }

    /// Two computers that answer and one that does not: the markers, the
    /// sections, the labelled question from another computer answered there
    /// by tap, Settings ▸ Computers, and switching.
    func testSeveralComputers() throws {
        let work = StubDaemon.blocked(alias: "api", space: "webapp", pane: "w1:p1", question: "Run the database migration?", created: "2026-10-23T09:05:00Z")
        let home = StubDaemon.blocked(alias: "writer", space: "blog", pane: "h1:p1", question: "Publish the post now?", created: "2026-10-23T09:00:00Z")
        let workStub = try StubDaemon(.computer(name: "Work Mac", agents: "[\(work.agent)]", questions: "[\(work.question)]"))
        let homeStub = try StubDaemon(.computer(name: "Home Mac", agents: "[\(home.agent)]", questions: "[\(home.question)]"))
        let workHost = try workStub.start()
        let homeHost = try homeStub.start()
        defer { workStub.stop(); homeStub.stop() }

        let app = XCUIApplication()
        // Studio's port is closed: an offline computer.
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogComputers", "Work Mac=\(workHost);Home Mac=\(homeHost);Studio=127.0.0.1:9"]
        app.launch()

        // The conversation: Work Mac's question first, then Home Mac's,
        // labelled, with Talk to. Two cards may not fit above the capsule:
        // then the "2 questions" bar opens them in the sheet.
        let label = app.descendants(matching: .any).matching(identifier: "computerLabel.question.fixture-2").firstMatch
        let bar = app.buttons["questions.answer"]
        let shown = NSPredicate { _, _ in label.exists || bar.exists }
        expectation(for: shown, evaluatedWith: NSNull())
        waitForExpectations(timeout: 20)
        let inSheet = !label.exists
        if inSheet { tapWhenTappable(bar, "the Answer bar") }
        XCTAssertTrue(label.waitForExistence(timeout: 10), "Home Mac's question is labelled")
        XCTAssertTrue(label.label.contains("Home Mac · blog"), label.label)
        XCTAssertTrue(app.staticTexts["Answers by tap go to Home Mac."].exists)
        XCTAssertTrue(app.buttons["computerLabel.talkTo.fixture-2"].exists)
        if inSheet { tapWhenTappable(app.buttons["questions.sheet.close"], "Done") }
        XCTAssertTrue(app.descendants(matching: .any).matching(NSPredicate(format: "label CONTAINS %@", "Hi from Work Mac")).firstMatch.waitForExistence(timeout: 10), "Work Mac's conversation")
        shot(app, "conversation")

        // Talk to in the voice menu, with every computer.
        let menu = app.buttons["voice.menu"]
        XCTAssertTrue(menu.waitForExistence(timeout: 5))
        // (A menu drops its items' identifiers, so these go by label.)
        openMenu(app, "voice.menu", until: "voice.manageComputers")
        XCTAssertTrue(starting(app, "Work Mac, talking here").waitForExistence(timeout: 5), "the current computer, checked")
        // The menu's, and the floating question's when it is inline.
        XCTAssertTrue(app.buttons.matching(NSPredicate(format: "label BEGINSWITH 'Talk to Home Mac'")).count >= (inSheet ? 1 : 2), "the menu's and the question's")
        let studio = starting(app, "Talk to Studio")
        XCTAssertTrue(studio.exists)
        XCTAssertFalse(studio.isEnabled, "an offline computer cannot be picked")
        shot(app, "voice-menu")
        closeMenu(app, item: "voice.manageComputers")

        // The Agents page: one section per computer, in the store's order.
        showAgentsPane(app)
        XCTAssertTrue(app.descendants(matching: .any).matching(identifier: "computerLabel.section.fixture-1").firstMatch.waitForExistence(timeout: 10))
        XCTAssertTrue(app.descendants(matching: .any).matching(identifier: "computerLabel.section.fixture-2").firstMatch.exists)
        assertVoiceHeader(app, on: "fixture-1", not: "fixture-2")
        assertHeadersAlignedAndInOrder(app, ["fixture-1", "fixture-2"])
        XCTAssertTrue(app.descendants(matching: .any).matching(identifier: "computerLabel.offline.Studio").firstMatch.waitForExistence(timeout: 45), "Studio's dashed row, after the 30 s quiet period")
        shot(app, "agents")

        // Answer Home Mac's question by tap: it goes to Home Mac.
        let yes = app.buttons["question.writer.option.1"]
        XCTAssertTrue(yes.waitForExistence(timeout: 5))
        yes.tap()
        XCTAssertTrue(app.descendants(matching: .any).matching(identifier: "question.writer.answered").firstMatch.waitForExistence(timeout: 10), "answered on Home Mac")

        // Settings ▸ Computers and one computer's page.
        tapMenuItem(app, menu: "toolbar.more", item: "toolbar.settings")
        let homeRow = app.buttons["computerLabel.settings.fixture-2"]
        XCTAssertTrue(homeRow.waitForExistence(timeout: 10))
        XCTAssertTrue(app.buttons["settings.addComputer"].exists)
        shot(app, "settings")
        homeRow.tap()
        XCTAssertTrue(app.textFields["computer.name"].waitForExistence(timeout: 5))
        shot(app, "computer-page")

        // Talk to Home Mac from its page: the voice moves there.
        app.buttons["computer.talkTo"].tap()
        XCTAssertTrue(menu.waitForExistence(timeout: 10))
        XCTAssertTrue(menu.label.contains("Home Mac"), menu.label)
        openMenu(app, "voice.menu", until: "voice.manageComputers")
        XCTAssertTrue(starting(app, "Talk to Work Mac").waitForExistence(timeout: 5))
        XCTAssertTrue(starting(app, "Home Mac, talking here").exists, "Home Mac is current now")
        closeMenu(app, item: "voice.manageComputers")

        // The conversation is Home Mac's now, caught up at once, with
        // nothing of Work Mac's.
        tapWhenTappable(app.buttons.matching(identifier: "main.pane.conversation").firstMatch, "the Conversation tab")
        XCTAssertTrue(app.descendants(matching: .any).matching(NSPredicate(format: "label CONTAINS %@", "Hi from Home Mac")).firstMatch.waitForExistence(timeout: 10), "Home Mac's conversation after the switch")
        XCTAssertFalse(app.descendants(matching: .any).matching(NSPredicate(format: "label CONTAINS %@", "Hi from Work Mac")).firstMatch.exists, "nothing of Work Mac's conversation")

        // Moving the voice did not reorder anything: Work Mac is still above
        // Home Mac on the Agents page, Home Mac (current) in its place, and
        // the headers still start at the same x.
        showAgentsPane(app)
        assertHeadersAlignedAndInOrder(app, ["fixture-1", "fixture-2"])
        shot(app, "agents-after-talk-to")
    }

    /// A computer older than the app needs says so in its section and on the
    /// orb (it used to read "Offline" and "Connecting…"), the other computer
    /// keeps working, and Retry finds it again once it is updated.
    func testATooOldComputerSaysWhatToUpdate() throws {
        let oldStub = try StubDaemon(.computer(name: "Old Mac", agents: "[]", questions: "[]"))
        oldStub.stateVersion = "v0.1.42"
        let newStub = try StubDaemon(.computer(name: "New Mac", agents: "[]", questions: "[]"))
        let oldHost = try oldStub.start()
        let newHost = try newStub.start()
        defer { oldStub.stop(); newStub.stop() }

        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogComputers", "Old Mac=\(oldHost);New Mac=\(newHost)"]
        app.launch()
        showAgentsPane(app)
        let row = app.descendants(matching: .any).matching(identifier: "computerLabel.offline.Old Mac").firstMatch
        XCTAssertTrue(row.waitForExistence(timeout: 20), "Old Mac's row")
        let words = app.staticTexts.matching(NSPredicate(format: "label == %@", "Sheepdog on your computer is too old for this app. Update it there."))
        XCTAssertEqual(words.count, 1, "the sentence, on Old Mac only")
        XCTAssertTrue(app.buttons["computerLabel.section.fixture-1"].label.contains("update needed"), app.buttons["computerLabel.section.fixture-1"].label)
        XCTAssertTrue(app.buttons["computerLabel.section.fixture-2"].label.contains("no agents"), app.buttons["computerLabel.section.fixture-2"].label)

        tapWhenTappable(app.buttons["controls.orb"], "the orb")
        tapWhenTappable(app.buttons["consent.agree"], "Agree")
        XCTAssertTrue(words.element(boundBy: 1).waitForExistence(timeout: 10), "the orb's banner says it too")
        XCTAssertFalse(app.buttons["controls.orb"].label.contains("Connecting"), app.buttons["controls.orb"].label)

        oldStub.stateVersion = "v0.2.26"
        tapWhenTappable(app.buttons["Retry Old Mac"], "Retry")
        XCTAssertTrue(row.waitForNonExistence(timeout: 10), "an updated computer is back")
    }

    /// At a large text size every header is still leading-aligned, and a section's name folds only
    /// its agents (the voice moves only from the capsule's Talk to).
    func testStackedSectionHeadersAreLeadingAligned() throws {
        let workStub = try StubDaemon(.computer(name: "Work Mac", agents: #"[{"pane_id":"w1:p1","alias":"api","kind":"claude","state":"working","workspace_label":"webapp"}]"#, questions: "[]"))
        let homeStub = try StubDaemon(.computer(name: "Home Mac", agents: "[]", questions: "[]"))
        let workHost = try workStub.start()
        let homeHost = try homeStub.start()
        defer { workStub.stop(); homeStub.stop() }

        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogComputers", "Work Mac=\(workHost);Home Mac=\(homeHost)",
                               "-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityL"]
        app.launch()
        showAgentsPane(app)
        assertHeadersAlignedAndInOrder(app, ["fixture-1", "fixture-2"])

        let workName = app.buttons["computerLabel.section.fixture-1"]
        let workCard = app.descendants(matching: .any).matching(identifier: "flock.agent.api").firstMatch
        XCTAssertTrue(workCard.waitForExistence(timeout: 10))
        tapWhenTappable(workName, "Work Mac's section name")
        XCTAssertTrue(workCard.waitForNonExistence(timeout: 5), "the name folds the current computer's agents")
        tapWhenTappable(workName, "Work Mac's section name")
        XCTAssertTrue(workCard.waitForExistence(timeout: 5), "the name expands them again")
    }

    /// The voice computer's header says so; the other's does not.
    private func assertVoiceHeader(_ app: XCUIApplication, on voice: String, not other: String, file: StaticString = #filePath, line: UInt = #line) {
        let label = { (id: String) in app.descendants(matching: .any).matching(identifier: "computerLabel.section.\(id)").firstMatch.label }
        XCTAssertTrue(label(voice).contains("voice is here"), label(voice), file: file, line: line)
        XCTAssertFalse(label(other).contains("voice is here"), label(other), file: file, line: line)
    }

    /// The Agents page's section headers (ids as in
    /// `computerLabel.section.<id>`): leading aligned (same minX) and top to
    /// bottom in `order`, wherever the current computer is.
    private func assertHeadersAlignedAndInOrder(_ app: XCUIApplication, _ order: [String], file: StaticString = #filePath, line: UInt = #line) {
        let frames = order.map { id -> CGRect in
            let element = app.descendants(matching: .any).matching(identifier: "computerLabel.section.\(id)").firstMatch
            XCTAssertTrue(element.waitForExistence(timeout: 10), "header \(id)", file: file, line: line)
            return element.frame
        }
        for frame in frames.dropFirst() {
            XCTAssertEqual(frame.minX, frames[0].minX, accuracy: 0.5, "headers are leading-aligned", file: file, line: line)
        }
        XCTAssertEqual(frames.map(\.minY), frames.map(\.minY).sorted(), "sections keep the store's order", file: file, line: line)
    }

    /// Talk to from the voice menu while the Conversation is in front,
    /// scrolled up in a long conversation: the new computer's conversation
    /// shows at its latest row at once, with no Jump to latest tap and
    /// nothing of the old computer's.
    func testSwitchShowsTheNewConversationAtItsLatestRow() throws {
        let workStub = try StubDaemon(.computer(name: "Work Mac", agents: "[]", questions: "[]", history: 60))
        let homeStub = try StubDaemon(.computer(name: "Home Mac", agents: "[]", questions: "[]", history: 12, idBase: 5000))
        let workHost = try workStub.start()
        let homeHost = try homeStub.start()
        defer { workStub.stop(); homeStub.stop() }

        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogComputers", "Work Mac=\(workHost);Home Mac=\(homeHost)"]
        app.launch()

        func text(_ needle: String) -> XCUIElement {
            app.descendants(matching: .any).matching(NSPredicate(format: "label CONTAINS %@", needle)).firstMatch
        }
        XCTAssertTrue(text("Latest from Work Mac").waitForExistence(timeout: 20), "Work Mac's latest row")
        // Scroll up, away from the latest row.
        for _ in 0 ..< 2 { app.swipeDown() }

        openMenu(app, "voice.menu", until: "voice.manageComputers")
        let talk = starting(app, "Talk to Home Mac")
        XCTAssertTrue(talk.waitForExistence(timeout: 5))
        talk.tap()

        let latest = text("Latest from Home Mac")
        XCTAssertTrue(latest.waitForExistence(timeout: 10), "Home Mac's latest row")
        XCTAssertTrue(latest.isHittable, "the latest row is on screen without tapping Jump to latest")
        XCTAssertFalse(text("Work Mac.").exists, "nothing of Work Mac's conversation")
    }

    /// Settings ▸ Add a computer while the session view model re-renders
    /// ten times a second (as during a live voice session): the scan sheet
    /// opens once and stays. It used to close and reopen on every
    /// re-render, because its identity was minted in the binding's getter.
    func testAddComputerSheetStaysWhileTheSessionRerenders() throws {
        let stub = try StubDaemon(.daemon(update: nil))
        let host = try stub.start()
        defer { stub.stop() }

        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogComputers", "Work Mac=\(host)", "-sheepdogNoAnimations",
                               "-sheepdogRenderChurnOnPairing", "-sheepdogCountRenders"]
        app.launch()

        // Reach Settings first, with the session still: the churn starts
        // when the scan sheet appears, so a tap on the capsule or its menu
        // is not lost to ten re-renders a second. (It used to start 20 s
        // after launch, which a slow launch reached before the menu.)
        let add = app.buttons["settings.addComputer"]
        tapMenuItem(app, menu: "voice.menu", item: "voice.manageComputers", until: add)
        tapWhenTappable(add, "Add a computer")

        let sheet = app.descendants(matching: .any).matching(NSPredicate(format: "identifier BEGINSWITH 'pairing.'")).firstMatch
        XCTAssertTrue(sheet.waitForExistence(timeout: 10), "the scan sheet opens")
        let id = sheet.identifier
        // Stays up, the same screen, for 40 churn ticks (4 s of re-renders),
        // counted by the churn itself (`debug.renders`, churn=), so a churn
        // that never started fails here rather than passing on a still screen.
        let done = app.buttons["settings.done"]
        var rerenders = 0
        let deadline = Date().addingTimeInterval(60)
        repeat {
            let current = app.descendants(matching: .any).matching(identifier: id).firstMatch
            XCTAssertTrue(current.exists, "the scan sheet is still up after \(rerenders) re-renders")
            XCTAssertFalse(done.isHittable, "Settings stays covered after \(rerenders) re-renders")
            let counts = RenderCounts(app)
            rerenders = counts["churn"]
            // Without animations a sheet dismissed and presented again is
            // back at once, so the count shows it, not `exists`.
            XCTAssertEqual(counts["pairing.appear"], 1, "the scan sheet appeared once, not again on a re-render (after \(rerenders) re-renders)")
        } while rerenders < 40 && Date() < deadline
        XCTAssertGreaterThanOrEqual(rerenders, 40, "the churn ran under the sheet (-sheepdogRenderChurnOnPairing)")
        shot(app, "add-computer")
    }

    /// The first button whose label starts with `prefix`.
    private func starting(_ app: XCUIApplication, _ prefix: String) -> XCUIElement {
        app.buttons.matching(NSPredicate(format: "label BEGINSWITH %@", prefix)).firstMatch
    }

    /// Opens a menu until one of its items shows (a tap can be lost while
    /// something still animates).
    private func openMenu(_ app: XCUIApplication, _ menu: String, until item: String) {
        var seen: [String] = []
        for _ in 0 ..< 4 {
            let button = app.buttons[menu]
            if button.waitForExistence(timeout: 5), button.isTappable { button.tap() }
            if app.buttons[item].waitForExistence(timeout: 3) { return }
            seen = app.buttons.allElementsBoundByIndex.map { "\($0.identifier)=\($0.label)" }
            closeMenu(app)
        }
        XCTFail("no \(item) in \(menu): \(seen)")
    }

    /// Light and dark screenshots for the design review, when
    /// SHEEPDOG_SHOTS_DIR is set (SHEEPDOG_SHOTS_MODE: light or dark).
    private func shot(_ app: XCUIApplication, _ name: String) {
        let env = ProcessInfo.processInfo.environment
        guard let dir = env["SHEEPDOG_SHOTS_DIR"], !dir.isEmpty else { return }
        sleep(1)
        let mode = env["SHEEPDOG_SHOTS_MODE"] ?? "light"
        try? app.screenshot().pngRepresentation.write(to: URL(fileURLWithPath: dir).appendingPathComponent("multi-computer-\(name)-\(mode).png"))
    }
}

private extension XCUIElement {
    func tapIfExists() {
        if waitForExistence(timeout: 2), isTappable { tap() }
    }
}
