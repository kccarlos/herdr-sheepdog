import XCTest
@testable import SheepdogKit

/// What is typed in an agent's window and New agent and not sent (`AgentDrafts`).
@MainActor
final class AgentDraftsTests: XCTestCase {
    /// As `/api/state` sends it, so a `first_seen` the app no longer reads fails here too.
    private func agent(_ pane: String, firstSeen: String = "2026-10-21T09:00:00Z", state: String = "idle") throws -> Agent {
        let json = #"{"pane_id":"\#(pane)","alias":"api","kind":"claude","state":"\#(state)","first_seen":"\#(firstSeen)"}"#
        return try DaemonClient.decoder.decode(Agent.self, from: Data(json.utf8))
    }

    /// Catches a draft made anew each time the window opens: the words were lost.
    func testTheWordsAreThereWhenTheWindowOpensAgain() throws {
        let drafts = AgentDrafts()
        drafts.draft(computer: "work", agent: try agent("w1:p1")).text = "Run the tests"
        // The agent moved on meanwhile; it is still the same agent.
        XCTAssertEqual(drafts.draft(computer: "work", agent: try agent("w1:p1", state: "working")).text, "Run the tests")
    }

    /// Catches a first prompt that names a file which only another computer has.
    func testAFileStaysWithItsComputer() throws {
        let file = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
        defer { try? FileManager.default.removeItem(at: file) }
        let drafts = AgentDrafts(file: file)
        let mine = drafts.newAgent(computer: "work")
        mine.text = "Look at"
        mine.attach("/w/attachments/new/a.png", on: "work")
        XCTAssertEqual(mine.text, "Look at /w/attachments/new/a.png ")

        let same = drafts.newAgent(mine, for: "home")
        XCTAssertTrue(same === mine, "the words go along")
        XCTAssertEqual(same.text, "Look at ")
        same.attach("/w/attachments/new/late.png", on: "work")
        XCTAssertEqual(same.text, "Look at ", "an upload of the computer before came late")
        same.attach("/h/attachments/new/b.png", on: "home")
        XCTAssertEqual(same.text, "Look at /h/attachments/new/b.png ")
        drafts.flush()
        XCTAssertEqual(AgentDrafts(file: file).newAgent(computer: "work").text, "Look at ", "what is kept for work")
        XCTAssertEqual(drafts.newAgent(computer: "work").text, "Look at ", "the sheet opens on work again")
    }

    /// Catches another computer's unsent words that never show, or that replace what was typed.
    func testOnlyAnEmptyFieldShowsTheOtherComputersWords() {
        let drafts = AgentDrafts()
        drafts.newAgent(computer: "home").text = "Left at home"
        let mine = drafts.newAgent(computer: "work")
        XCTAssertEqual(drafts.newAgent(mine, for: "home").text, "Left at home")
        mine.text = "Typed"
        XCTAssertEqual(drafts.newAgent(mine, for: "home").text, "Typed")
        XCTAssertEqual(drafts.newAgent(computer: "home").text, "Left at home")
    }

    /// Catches a key without the pane or without the computer: pane ids repeat across computers.
    func testAgentsDoNotShareADraft() throws {
        let drafts = AgentDrafts()
        drafts.draft(computer: "work", agent: try agent("w1:p1")).text = "Run the tests"
        XCTAssertEqual(drafts.draft(computer: "work", agent: try agent("w1:p2")).text, "")
        XCTAssertEqual(drafts.draft(computer: "home", agent: try agent("w1:p1")).text, "")
        XCTAssertEqual(drafts.draft(computer: "work", agent: try agent("w1:p1")).text, "Run the tests")
    }

    /// Catches words for one agent waiting in the field of the next one in its pane.
    func testALaterAgentInThePaneStartsEmpty() throws {
        let drafts = AgentDrafts()
        let first = drafts.draft(computer: "work", agent: try agent("w1:p1"))
        first.text = "Delete the branch"
        let later = drafts.draft(computer: "work", agent: try agent("w1:p1", firstSeen: "2026-10-21T10:00:00Z"))
        XCTAssertEqual(later.text, "")
        XCTAssertFalse(first === later)
    }

    /// The reply can come after the window closed: the draft it was sent from is the one a new window shows.
    func testSentWordsAreGoneAlsoInAWindowOpenedSince() throws {
        let drafts = AgentDrafts()
        let sending = drafts.draft(computer: "work", agent: try agent("w1:p1"))
        sending.text = "Run the tests\n"
        let reopened = drafts.draft(computer: "work", agent: try agent("w1:p1"))
        sending.clear(sent: "Run the tests")
        XCTAssertEqual(reopened.text, "")
    }

    /// Catches a reply that wipes what was typed while the words before it were on their way.
    func testWordsTypedSinceStay() {
        let draft = PromptDraft()
        draft.text = "Then push"
        draft.clear(sent: "Run the tests")
        XCTAssertEqual(draft.text, "Then push")
    }

    /// Catches words lost when a waiting message comes into the field to be changed, and that message kept
    /// a second time as unsent words.
    func testWordsAreAsideWhileAMessageIsChanged() throws {
        let file = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
        defer { try? FileManager.default.removeItem(at: file) }
        let drafts = AgentDrafts(file: file)
        let draft = drafts.draft(computer: "work", agent: try agent("w1:p1"))
        draft.text = "Then push"
        draft.beginEdit("Run the tests")
        draft.text = "Run all the tests"
        draft.beginEdit("Another one")
        drafts.flush()
        XCTAssertEqual(AgentDrafts(file: file).draft(computer: "work", agent: try agent("w1:p1")).text, "Then push")
        draft.endEdit()
        XCTAssertEqual(draft.text, "Then push")
        XCTAssertFalse(draft.isEditing)
    }

    /// Catches private words of a removed computer that come back when it is paired again.
    func testARemovedComputersDraftsAreForgotten() throws {
        let drafts = AgentDrafts()
        drafts.draft(computer: "work", agent: try agent("w1:p1")).text = "Run the tests"
        drafts.draft(computer: "home", agent: try agent("w1:p1")).text = "Stay"
        drafts.forget(computer: "work")
        XCTAssertEqual(drafts.draft(computer: "work", agent: try agent("w1:p1")).text, "")
        XCTAssertEqual(drafts.draft(computer: "home", agent: try agent("w1:p1")).text, "Stay")
    }

    /// A place for the file that is not the app's folder.
    private func temporaryFile() -> URL {
        let folder = FileManager.default.temporaryDirectory.appendingPathComponent("drafts-\(UUID().uuidString)", isDirectory: true)
        addTeardownBlock { try? FileManager.default.removeItem(at: folder) }
        return folder.appendingPathComponent("drafts.json")
    }

    /// Catches words lost with the app, and a sent message that comes back, also when the app ends before
    /// the computer answered.
    func testUnsentWordsOutliveTheAppAndSentOnesDoNot() async throws {
        let file = temporaryFile()
        let api = try agent("w1:p1")
        let first = AgentDrafts(file: file)
        first.draft(computer: "work", agent: api).text = "Run the tests"
        first.draft(computer: "work", agent: api).comments.save(
            DiffComment(path: "a.go", number: 1, place: 1, deleted: false, text: "x := 1", comment: "Why?"))
        first.newAgent(computer: "work").text = "Build it"
        first.flush()

        let second = AgentDrafts(file: file)
        let draft = second.draft(computer: "work", agent: api)
        XCTAssertEqual(draft.text, "Run the tests")
        XCTAssertEqual(draft.comments.list.map(\.comment), ["Why?"])
        XCTAssertEqual(second.newAgent(computer: "work").text, "Build it")

        // On the way, no answer yet.
        draft.sending("Run the tests")
        XCTAssertEqual(AgentDrafts(file: file).draft(computer: "work", agent: api).text, "")
        // It did not arrive: kept again.
        draft.finished("Run the tests", arrived: false)
        XCTAssertEqual(AgentDrafts(file: file).draft(computer: "work", agent: api).text, "Run the tests")
        draft.sending("Run the tests")
        draft.finished("Run the tests", arrived: true)
        await draft.comments.send { _ in
            XCTAssertTrue(AgentDrafts(file: file).draft(computer: "work", agent: api).comments.list.isEmpty)
            return nil
        }
        let third = AgentDrafts(file: file).draft(computer: "work", agent: api)
        XCTAssertEqual(third.text, "")
        XCTAssertTrue(third.comments.list.isEmpty)
    }

    /// Catches private words kept for ever.
    func testWordsUnchangedFor14DaysAreDeleted() {
        let file = temporaryFile()
        var now = Date(timeIntervalSince1970: 1_000_000)
        let first = AgentDrafts(file: file, now: { now })
        first.newAgent(computer: "work").text = "Build it"
        first.flush()
        now += AgentDrafts.maxAge - 60
        XCTAssertEqual(AgentDrafts(file: file, now: { now }).newAgent(computer: "work").text, "Build it")
        now += 120
        XCTAssertEqual(AgentDrafts(file: file, now: { now }).newAgent(computer: "work").text, "")
        XCTAssertFalse(FileManager.default.fileExists(atPath: file.path))
    }

    /// Catches a file sent to the current computer while its agent runs on another one.
    func testAFileGoesToItsAgentsComputer() async throws {
        StubProtocol.handler = { _ in (201, Data(#"{"path":"/a/b.png","name":"b.png","bytes":1,"type":"image/png"}"#.utf8)) }
        defer { StubProtocol.handler = nil }
        let fleet = ComputerFleet()
        fleet.set([("work", 7801), ("home", 7802)].map { name, port -> ComputerModel in
            let config = URLSessionConfiguration.ephemeral
            config.protocolClasses = [StubProtocol.self]
            let client = DaemonClient(endpoint: DaemonEndpoint(text: "127.0.0.1:\(port)")!, session: URLSession(configuration: config))
            let connection = ComputerConnection(computerID: name, address: name) { _ in client }
            return ComputerModel(id: name, name: name, addresses: [name], certExpires: nil, connection: connection,
                                 scheduler: ManualLinkClock(), demand: LinkDemand(isCurrent: false))
        })
        fleet.makeCurrent("work")
        _ = try await fleet.uploadAttachment(computer: "home", paneID: "w1:p1", data: Data("x".utf8), fileName: "b.png", mimeType: "image/png")
        let sent = StubProtocol.seen.filter { $0.url?.path.hasSuffix("w1:p1/attachments") == true }
        XCTAssertEqual(sent.last?.url?.port, 7802)
    }

    /// Catches a locked phone's file taken for an empty one and written over.
    func testAFileThatCannotBeReadIsNotWrittenOver() throws {
        let file = temporaryFile()
        let first = AgentDrafts(file: file)
        first.newAgent(computer: "work").text = "Build it"
        first.flush()
        try FileManager.default.setAttributes([.posixPermissions: 0], ofItemAtPath: file.path)

        let locked = AgentDrafts(file: file)
        locked.newAgent(computer: "home").text = "Stay"
        locked.flush()
        try FileManager.default.setAttributes([.posixPermissions: 0o600], ofItemAtPath: file.path)
        locked.flush()

        let later = AgentDrafts(file: file)
        XCTAssertEqual(later.newAgent(computer: "work").text, "Build it")
        XCTAssertEqual(later.newAgent(computer: "home").text, "Stay")
    }
}
