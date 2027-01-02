import XCTest
@testable import SheepdogKit

/// The change a question is about, on its card (feature `pending-edit`).
final class EditCardTests: XCTestCase {
    private func question(_ edit: PendingEdit?, id: String = "ap-1", pane: String = "w1:p1") -> PendingAction {
        PendingAction(id: id, paneID: pane, kind: "answer_prompt", question: "do you want to make this edit to webhook.ts",
                      options: [PendingOption(index: 1, label: "Yes"), PendingOption(index: 2, label: "No")],
                      summary: "payments wants to edit webhook.ts, 1 added.", edit: edit)
    }

    private func shown(_ hash: String) -> PendingEdit {
        PendingEdit(state: .shown, hash: hash, added: 1, files: [.init(path: "src/webhook.ts", added: 1)])
    }

    /// Regression: an answer goes out without saying which change was on the card, or while it is read.
    func testAnAnswerNamesTheChange() {
        XCTAssertEqual(EditSeen(shown("b3")).fields as? [String: String], ["edit_hash": "b3"])
        XCTAssertEqual(EditSeen(PendingEdit(state: .unknown)).fields as? [String: String], ["edit_seen": "unknown"])
        var flow = ApprovalFlow()
        XCTAssertNil(flow.tap(question(PendingEdit(state: .reading)), index: 1))
        XCTAssertNotNil(flow.tap(question(shown("b3")), index: 1))
    }

    /// Regression: the card of the new change does not say that nothing was sent, or another agent's does.
    func testNothingWasSentStandsOnTheNewChange() {
        let a = question(shown("a"))
        func phase(_ now: PendingAction, changed: Bool = true) -> ApprovalFlow.Phase {
            var flow = ApprovalFlow()
            flow.notSent(a, open: [now], changed: changed)
            return flow.phase(now.id)
        }
        XCTAssertEqual(phase(question(shown("b"), id: "ap-2")), .open(error: EditWords.changed))
        XCTAssertEqual(phase(question(shown("b"), id: "ap-2"), changed: false), .open(error: EditWords.changed), "the old id is gone")
        XCTAssertEqual(phase(question(shown("b"))), .open(error: EditWords.changed), "the same question, another change")
        XCTAssertEqual(phase(question(shown("a"))), .open(error: EditWords.unreadNow))
        XCTAssertEqual(phase(question(shown("b"), id: "ap-3", pane: "w2:p1")), .open(error: nil), "another agent")
        XCTAssertEqual(phase(question(nil, id: "ap-4")), .open(error: nil), "not about a change")
    }

    /// An event has counts only: its question can't be answered before the state brought the
    /// change, and one that comes late does not take it away.
    func testAnEventBringsNoChange() throws {
        let payload = Data(#"{"id":"ap-1","kind":"answer_prompt","options":[{"index":1,"label":"Yes"}],"edit":{"id":"ap-1","state":"shown","added":1,"deleted":0,"files":1,"source":"transcript"}}"#.utf8)
        let event = DaemonEvent(seq: 1, source: "supervisor", type: "pending.created", paneID: "w1:p1",
                                payload: try JSONDecoder().decode([String: JSONValue].self, from: payload))
        let action = try XCTUnwrap(PendingAction(event: event))
        XCTAssertEqual(action.edit?.state, .reading)
        var flow = ApprovalFlow()
        flow.present(question(shown("a")))
        flow.present(action)
        XCTAssertEqual(flow.card?.pending.edit, shown("a"))
    }

    /// Regression: a line that begins with a joiner or an accent is left out of the change, or
    /// two lines are one where the file has "\r\n".
    func testNoLineIsLost() {
        let lines = DiffParser.parse("@@ -1,2 +1,4 @@\n-one\r\n+\u{200D}rm()\r\n+\u{200C}a\n+\u{301}b\n \u{200D}c\n")
        XCTAssertEqual(lines.map(\.kind), [.hunk, .removed, .added, .added, .added, .context])
        XCTAssertEqual(lines.dropFirst().map { Array($0.text.unicodeScalars) },
                       ["one", "\u{200D}rm()", "\u{200C}a", "\u{301}b", "\u{200D}c"].map { Array($0.unicodeScalars) })
    }

    func testOnlyWholeLinesFit() {
        let lines = DiffParser.parse("@@ -1,3 +1,4 @@\n one\n-two two two\n+2\n+3\n@@ -9,1 +9,1 @@\n-x\n")
        XCTAssertEqual(EditFit.count(lines, columns: 80, most: 8), lines.count)
        XCTAssertEqual(EditFit.count(lines, columns: 80, most: 4), 5, "no heading without a line")
        XCTAssertEqual(EditFit.count(lines, columns: 6, most: 2), 0, "only what stands around the change")
        XCTAssertEqual(EditFit.count(lines, columns: 6, most: 3), 3, "a line that wraps counts as what it takes")
        XCTAssertEqual(EditFit.count(lines, columns: 80, most: 8, mostChanged: 2), 4)
    }

    /// Regression: one hidden line has a whole row that leads to it; or a card with less room keeps
    /// all its lines and pushes its answers out.
    func testTheRowSeeAllIsOnlyThereWhenItIsLowerThanWhatItHides() {
        let lines = DiffParser.parse("@@ -42,2 +42,5 @@\n const body\n-await send\n+for\n+  if\n+  await\n+}\n")
        XCTAssertEqual(EditFit.count(lines, columns: 40, most: 8, mostChanged: 4), 6)
        XCTAssertEqual(EditFit.count(lines, columns: 40, most: 8, mostChanged: 4, slack: 2), lines.count)
        XCTAssertEqual(EditFit.count(lines, columns: 40, most: 8, mostChanged: 2, slack: 2), 4, "three rows more")
        let next = lines + DiffParser.parse("@@ -9,1 +9,1 @@\n-x\n")
        XCTAssertEqual(EditFit.count(next, columns: 40, most: 6, slack: 2), lines.count, "a heading is a row too")

        XCTAssertEqual(EditFit.rows(of: lines[...], columns: 40, rowHeight: 18, give: 10, more: 45), 2, "6 rows, less 10 points and the row See all")
        XCTAssertEqual(EditFit.rows(of: lines[...], columns: 40, rowHeight: 18, give: 10, more: 0), 5)
        XCTAssertEqual(EditFit.rows(of: lines[...], columns: 40, rowHeight: 18, give: 200, more: 0), 0)
        XCTAssertEqual(EditFit.rows(of: lines[...], columns: 40, rowHeight: 18, give: .infinity, more: 0), 0)
    }

    /// Regression: a path broken as a word shows a hyphen that is not in the file's name.
    func testAPathIsBrokenWithoutAHyphen() {
        XCTAssertEqual(EditWords.folded("src/api/webhook.ts"), "src/api/\nwebhook.ts")
        XCTAssertEqual(EditWords.folded(".env"), ".env")
        XCTAssertEqual(EditWords.breakable("a.ts"), "a\u{200B}.\u{200B}t\u{200B}s")
    }

    func testTheCardAsksInTheAgentsWords() {
        XCTAssertEqual(question(shown("a")).cardQuestion, "Do you want to make this edit to webhook.ts?")
        XCTAssertEqual(question(nil).cardQuestion, "payments wants to edit webhook.ts, 1 added.")
        XCTAssertEqual(question(shown("a")).editFileName, "webhook.ts")
        XCTAssertEqual(EditWords.more(59, of: 63, isNew: false), "59 more changed lines")
        XCTAssertEqual(EditWords.more(1, of: 20, isNew: true), "1 more line")
        XCTAssertEqual(EditWords.more(31, of: 31, isNew: false), "31 changed lines", "none stands above")
        XCTAssertEqual(EditWords.more(31, of: 31, isNew: true), "31 lines")
    }
}
