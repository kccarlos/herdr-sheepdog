import UIKit
import XCTest

/// "View as chat" in an agent's window, against a stub daemon.
final class AgentChatUITests: UITestCase {
    override func setUpWithError() throws { continueAfterFailure = false }

    private let pane = "w1:p1"

    private func daemon(features: [String]) throws -> StubDaemon {
        let agents = #"[{"pane_id":"w1:p1","alias":"api","kind":"claude","state":"done","first_seen":"2026-12-26T09:00:00Z"}]"#
        let stub = try StubDaemon(.computer(name: "Work Mac", agents: agents, questions: "[]"))
        stub.helloFeatures = features
        stub.enableTerm = true
        stub.enableEvents = true
        stub.screens = [pane: "API_TERMINAL_111\n"]
        return stub
    }

    /// A question comes up, and the computer says so.
    private func ask(_ stub: StubDaemon, _ questions: String) {
        stub.questionsState = questions
        stub.emitFactoryChanged(project: "none") // the app asks for the state at each
    }

    private func item(_ line: Int, _ kind: String, _ rest: String) -> String {
        #"{"id":"\#(line)","line":\#(line),"kind":"\#(kind)",\#(rest)}"#
    }

    /// 300 × 200 pixels, in one colour.
    private var picture: Data {
        let format = UIGraphicsImageRendererFormat()
        format.scale = 1
        return UIGraphicsImageRenderer(size: CGSize(width: 300, height: 200), format: format).pngData { context in
            UIColor.systemTeal.setFill()
            context.fill(CGRect(x: 0, y: 0, width: 300, height: 200))
        }
    }

    // ui-only: the switch, a list of UIKit cells with SwiftUI in them, a full-screen cover with pages to swipe, the keyboard under the list and a second launch.
    // slow: shares a launch
    func testTheChatIsReadAnsweredAndRememberedAndTheTerminalStays() throws {
        let stub = try daemon(features: ["term", "chat"])
        defer { stub.stop() }
        let items = [
            item(1, "user", #""text":"Add up the orders""#),
            item(2, "assistant", #""text":"Here is the **total**:\n\n/tmp/total.png","images":[{"ref":"2.0","name":"total.png"},{"ref":"2.1","name":"chart.png"}]"#),
            item(3, "tool", #""tool":{"name":"Bash","what":"run","title":"go test ./...","input":"go test ./...","output":"ok shop 0.4s","state":"done"}"#),
            item(4, "assistant", #""text":"All green.\n\n**等苹果：**0.2.30 已发""#),
        ]
        stub.chats = [pane: (rev: "a.1", items: "[" + items.joined(separator: ",") + "]")]
        stub.chatPictures = ["2.0": picture, "2.1": picture]
        let computers = ["-sheepdogNoAnimations", "-sheepdogComputers", "Work Mac=\(try stub.start())"]
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogAgentDefault"] + computers
        app.launch()
        showAgentsPane(app)
        let anything = app.descendants(matching: .any)
        // The chat is the default; the terminal is in the ⋯ menu.
        let list = app.collectionViews["agentChat.list"]
        openAgentWindow(app, alias: "api", until: list)
        let words = app.staticTexts.matching(identifier: "agentChat.user")
        XCTAssertTrue(words.firstMatch.waitForExistence(timeout: 15), "what the user said")
        XCTAssertEqual(words.firstMatch.label, "You: Add up the orders")
        XCTAssertTrue(app.staticTexts["Here is the total:"].exists, "what the agent said")
        XCTAssertTrue(app.staticTexts["All green."].exists)
        XCTAssertTrue(app.staticTexts["等苹果：0.2.30 已发"].exists, "bold beside Chinese punctuation, without its stars")
        XCTAssertFalse(app.staticTexts.matching(NSPredicate(format: "label CONTAINS '/tmp/total.png'")).firstMatch.exists, "the picture stands for its path")
        XCTAssertFalse(app.buttons["agentScreen.key.esc"].exists, "the terminal's keys go with it")

        // Pulled at its top, the chat stays: the zoom the window opened with would close it.
        for _ in 1 ... 3 { list.swipeDown() }
        XCTAssertTrue(list.isHittable, "the chat after a pull")

        tapWhenTappable(app.buttons.matching(identifier: "agentChat.picture").firstMatch, "the first picture", timeout: 15)
        let close = app.buttons["agentChat.viewer.close"]
        XCTAssertTrue(anything["viewer.image.zoom"].firstMatch.waitForExistence(timeout: 10), "the picture, full screen")
        // Sideways goes through the chat's pictures and stops at its ends; a zoomed one moves instead.
        let first = app.navigationBars["total.png"], second = app.navigationBars["chart.png"]
        waitForText(anything, "viewer.image.picture", "value BEGINSWITH %@", "1 of 2", timeout: 10)
        app.swipeLeft()
        XCTAssertTrue(second.waitForExistence(timeout: 10), "the next one")
        waitForText(anything, "viewer.image.picture", "value BEGINSWITH %@", "2 of 2", timeout: 10)
        app.swipeLeft()
        XCTAssertFalse(first.waitForExistence(timeout: 2), "the end")
        app.swipeRight()
        XCTAssertTrue(first.waitForExistence(timeout: 10), "the one before")
        app.doubleTap()
        app.swipeLeft()
        XCTAssertFalse(second.waitForExistence(timeout: 2), "zoomed: the finger moves the picture")
        tapWhenTappable(close, "Done")
        XCTAssertTrue(close.waitForNonExistence(timeout: 10))

        let step = app.buttons["agentChat.tool.3"]
        XCTAssertEqual(step.label, "Command go test ./..., done")
        tapWhenTappable(step, "the step")
        XCTAssertTrue(app.staticTexts["ok shop 0.4s"].waitForExistence(timeout: 10), "what the command printed")

        // Sent words show at once, dimmed, until the agent's record has them.
        typeWhenFocused(app.textFields["agentScreen.field"], "Now the refunds")
        tapWhenTappable(app.buttons["agentScreen.send"], "Send")
        let sent = app.staticTexts["agentChat.sent"]
        XCTAssertTrue(sent.waitForExistence(timeout: 10), "the words on their way")
        XCTAssertEqual(stub.agentInputBodies().count, 1)
        stub.chats = [pane: (rev: "a.2", items: "[" + (items + [item(5, "user", #""text":"Now the refunds""#)]).joined(separator: ",") + "]")]
        XCTAssertTrue(sent.waitForNonExistence(timeout: 15), "they arrived")
        XCTAssertTrue(words.matching(NSPredicate(format: "label == 'You: Now the refunds'")).firstMatch.exists)

        tapMenuItem(app, menu: "agentScreen.menu", item: "agentScreen.menu.viewTerminal", until: app.buttons["agentScreen.key.esc"])
        waitForText(anything, "agentScreen.terminal", "value CONTAINS %@", "API_TERMINAL_111", timeout: 15)
        XCTAssertFalse(list.exists)

        // The next launch opens on the terminal again, and the chat is one choice away.
        app.terminate()
        app.launchArguments = computers
        app.launch()
        showAgentsPane(app)
        openAgentWindow(app, alias: "api", until: app.buttons["agentScreen.key.esc"])
        XCTAssertFalse(list.exists, "the terminal was chosen")
        tapMenuItem(app, menu: "agentScreen.menu", item: "agentScreen.menu.viewChat", until: list)
    }

    // ui-only: the bar in the field's place, the keyboard and the list's way to a page that was not there. Catches
    // a first message that cannot be reached, a draft that is lost, and a question that find hides.
    func testFindReachesTheFirstMessageAndAQuestionIsAnsweredMeanwhile() throws {
        let stub = try daemon(features: ["term", "chat"])
        defer { stub.stop() }
        func page(_ lines: ClosedRange<Int>, _ says: [Int: String] = [:]) -> String {
            "[" + lines.map { item($0, $0 % 2 == 0 ? "assistant" : "user", #""text":"\#(says[$0] ?? "Message \($0)")""#) }.joined(separator: ",") + "]"
        }
        stub.chats = [pane: (rev: "a.1", items: page(81 ... 120, [120: "The cafe is done."]))]
        stub.olderChats = [pane: [81: (page(41 ... 80), true), 41: (page(1 ... 40, [1: "Start with the Café."]), false)]]
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogAgentDefault", "-sheepdogNoAnimations", "-sheepdogComputers", "Work Mac=\(try stub.start())"]
        app.launch()
        showAgentsPane(app)
        openAgentWindow(app, alias: "api", until: app.collectionViews["agentChat.list"])
        let draft = app.textFields["agentScreen.field"], field = app.textFields["chatFind.field"]
        let count = app.staticTexts["chatFind.count"], first = app.staticTexts["You: Start with the Café."]
        typeWhenFocused(draft, "a draft")

        tapMenuItem(app, menu: "agentScreen.menu", item: "agentScreen.menu.find", until: field)
        XCTAssertFalse(draft.exists, "it takes the field's place")
        typeWhenFocused(field, "CAFE")
        XCTAssertTrue(count.waitForExistence(timeout: 10))
        XCTAssertEqual(count.label, "1 of at least 1")
        tapWhenTappable(app.buttons["chatFind.older"], "the one before")
        XCTAssertTrue(first.waitForExistence(timeout: 15), "the first message")
        XCTAssertTrue(first.isHittable)
        XCTAssertEqual(count.label, "2 of 2")
        XCTAssertFalse(app.buttons["chatFind.older"].isEnabled)

        // A question stands over the bar, and is answered without closing it.
        ask(stub, #"[{"id":"ask-1","pane_id":"w1:p1","kind":"answer_prompt","agent":"api","question":"Run npm test?","summary":"Run npm test?","options":[{"index":1,"label":"Yes"},{"index":2,"label":"No"}]}]"#)
        let yes = app.buttons["question.api.option.1"], bar = app.buttons["questions.answer"]
        let card = app.buttons.matching(NSPredicate(format: "identifier IN %@", ["question.api.option.1", "questions.answer"])).firstMatch
        XCTAssertTrue(card.waitForExistence(timeout: 30), "its card")
        // With the keyboard up there can be room for its one line only.
        if bar.exists { tapWhenTappable(bar, "Answer") }
        tapWhenTappable(yes, "Yes")
        let answered = expectation(for: NSPredicate { _, _ in stub.answerBodies().count == 1 }, evaluatedWith: nil)
        wait(for: [answered], timeout: 15)
        stub.questionsState = "[]"
        XCTAssertTrue(field.waitForExistence(timeout: 10), "find is still open")

        tapWhenTappable(app.buttons["chatFind.done"], "Done")
        XCTAssertTrue(draft.waitForExistence(timeout: 10))
        XCTAssertEqual(draft.value as? String, "a draft")
        XCTAssertTrue(first.exists, "it stays there")
        XCTAssertEqual(stub.agentInputBodies().count, 0, "find sends nothing")
        tapWhenTappable(app.buttons["agentChat.latest"], "Latest")
        XCTAssertTrue(app.staticTexts["The cafe is done."].waitForExistence(timeout: 10))
    }

    // ui-only: a hardware keyboard, which goes to the field that has the focus. Catches Return or Esc that answers a
    // question or does nothing in find, and a prompt field without the keyboard after it.
    func testFindWithAHardwareKeyboardAnswersNothing() throws {
        let stub = try daemon(features: ["term", "chat"])
        defer { stub.stop() }
        let items = (1 ... 6).map { item($0, "user", #""text":"The cap, for the time \#($0)""#) }
        stub.chats = [pane: (rev: "a.1", items: "[" + items.joined(separator: ",") + "]")]
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogAgentDefault", "-sheepdogNoAnimations", "-sheepdogComputers", "Work Mac=\(try stub.start())"]
        app.launch()
        showAgentsPane(app)
        openAgentWindow(app, alias: "api", until: app.collectionViews["agentChat.list"])
        let draft = app.textFields["agentScreen.field"], field = app.textFields["chatFind.field"], count = app.staticTexts["chatFind.count"]
        typeWhenFocused(draft, "a draf")
        // iOS drops a ⌘F that is the very first key of an app, as ⌘Z (`RowSwipeUITests`): it never reaches it.
        app.typeKey("t", modifierFlags: [])
        app.typeKey("f", modifierFlags: .command)
        XCTAssertTrue(field.waitForExistence(timeout: 10), "⌘F")
        typeWhenFocused(field, "cap")
        waitForText(app.staticTexts, "chatFind.count", "label == %@", "1 of 6", timeout: 10)

        ask(stub, #"[{"id":"ask-1","pane_id":"w1:p1","kind":"answer_prompt","agent":"api","question":"Run npm test?","summary":"Run npm test?","options":[{"index":1,"label":"Yes","default":true},{"index":2,"label":"No"}]}]"#)
        let card = app.buttons.matching(NSPredicate(format: "identifier IN %@", ["question.api.option.1", "questions.answer"])).firstMatch
        XCTAssertTrue(card.waitForExistence(timeout: 30), "its card")
        // "\n": XCTest's `.return` and `.escape` send no key to an app. ⌘. is the other way to press Esc's button.
        app.typeKey("\n", modifierFlags: [])
        waitForText(app.staticTexts, "chatFind.count", "label == %@", "2 of 6", timeout: 10)
        app.typeKey("\n", modifierFlags: .shift)
        waitForText(app.staticTexts, "chatFind.count", "label == %@", "1 of 6", timeout: 10)
        app.typeKey(".", modifierFlags: .command)
        XCTAssertTrue(field.waitForNonExistence(timeout: 10), "⌘. closes it")
        XCTAssertFalse(count.exists)
        // The field has the keyboard again, with its words.
        XCTAssertTrue(draft.waitForExistence(timeout: 10))
        let focused = expectation(for: NSPredicate(format: "hasKeyboardFocus == true"), evaluatedWith: draft)
        wait(for: [focused], timeout: 10)
        // The simulator sometimes types that "t" as "T", and iOS may correct it later: neither is find's doing.
        XCTAssertEqual((draft.value as? String)?.lowercased(), "a draft")
        XCTAssertEqual(stub.answerBodies(), [], "nothing was answered")
        XCTAssertEqual(stub.agentInputBodies().count, 0)
    }

    // ui-only: the window changes its view by itself, and only as long as nobody chose one in it.
    func testAnAgentWithoutAChatOpensOnItsTerminal() throws {
        // The daemon has chats, but none for this agent.
        let stub = try daemon(features: ["term", "chat"])
        defer { stub.stop() }
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogAgentDefault", "-sheepdogNoAnimations", "-sheepdogComputers", "Work Mac=\(try stub.start())"]
        app.launch()
        showAgentsPane(app)
        let keys = app.buttons["agentScreen.key.esc"], message = app.staticTexts["agentChat.message"]
        openAgentWindow(app, alias: "api", until: keys)
        waitForText(app.descendants(matching: .any), "agentScreen.terminal", "value CONTAINS %@", "API_TERMINAL_111", timeout: 15)

        tapMenuItem(app, menu: "agentScreen.menu", item: "agentScreen.menu.viewChat", until: message)
        XCTAssertFalse(keys.waitForExistence(timeout: 3), "chosen: it says why there is no chat, and stays")
        tapWhenTappable(app.buttons["agentChat.openTerminal"], "Open the terminal")
        XCTAssertTrue(keys.waitForExistence(timeout: 10))
    }

    // ui-only: the same answer as a chat row and as the line under the composer.
    func testTheDemoSaysOnceThatNothingWasSent() throws {
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogOpenDemo", "-sheepdogAgentChat", "-sheepdogDemoSilent"]
        app.launch()
        showAgentsPane(app)
        openAgentWindow(app, alias: "claude-auth", until: app.collectionViews["agentChat.list"])
        typeWhenFocused(app.textFields["agentScreen.field"], "Now add a test")
        tapWhenTappable(app.buttons["agentScreen.send"], "Send")
        let notice = app.staticTexts.matching(NSPredicate(format: "label CONTAINS 'nothing was sent'"))
        XCTAssertTrue(notice.firstMatch.waitForExistence(timeout: 15), "the demo's answer")
        XCTAssertFalse(app.staticTexts["agentScreen.reply"].waitForExistence(timeout: 5), "not again under the composer")
        XCTAssertEqual(notice.count, 1)
    }

    // ui-only: the window's zoom transition closes it on a drag down that the list does not keep. A chat
    // long enough to scroll: one that is not passes without the guard too.
    func testDraggingPastTheStartOfALongChatLeavesTheWindowOpen() throws {
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogNoAnimations", "-sheepdogOpenDemo", "-sheepdogAgentChat", "-sheepdogDemoSilent"]
        app.launch()
        showAgentsPane(app)
        let list = app.collectionViews["agentChat.list"]
        openAgentWindow(app, alias: "claude-auth", until: list)
        for turn in 1 ... 6 {
            list.swipeDown()
            XCTAssertFalse(list.waitForNonExistence(timeout: 2), "drag \(turn) down closed the window")
        }
    }

    // ui-only: the real window against a daemon without the feature, with the chat remembered from another one.
    func testADaemonWithoutTheChatKeepsTheTerminalAlone() throws {
        let stub = try daemon(features: ["term"])
        defer { stub.stop() }
        let app = XCUIApplication()
        app.launchArguments = ["-sheepdogResetState", "-sheepdogAgentChat", "-sheepdogNoAnimations", "-sheepdogComputers", "Work Mac=\(try stub.start())"]
        app.launch()
        showAgentsPane(app)
        openAgentWindow(app, alias: "api")
        waitForText(app.descendants(matching: .any), "agentScreen.terminal", "value CONTAINS %@", "API_TERMINAL_111", timeout: 15)
        XCTAssertTrue(app.buttons["agentScreen.key.esc"].exists)
        tapWhenTappable(app.buttons["agentScreen.menu"], "⋯")
        XCTAssertTrue(app.buttons["agentScreen.menu.copy"].waitForExistence(timeout: 10), "the terminal's menu")
        XCTAssertFalse(app.buttons["agentScreen.menu.viewChat"].exists, "no chat to offer")
    }
}
