import Foundation
import XCTest
@testable import SheepdogKit
#if os(iOS)
import ImageIO
@testable import Sheepdog
#endif

/// The plan card's rules and routes (dev/design/0019-connect-assistants.md, section 6).
final class PlansTests: XCTestCase {
    private static let text = "Add a dark theme.\\n\\n[Safe](https://evil.example) **bold** <!-- hidden -->"

    private func json(state: String = "waiting", print: String = "f1", text: String = PlansTests.text, extra: String = "") -> String {
        #"{"id":"pln-1","connection":"c1","source":"claude.ai","folder":"/code/notes-app","folder_name":"notes-app","title":"Dark mode","state":"\#(state)","created_at":"2026-12-21T10:42:00.123456789Z","changed_at":"2026-12-21T10:42:00Z","text":"\#(text)","done_when":["it is dark"],"fingerprint":"\#(print)"\#(extra)}"#
    }

    private func plan(state: String = "waiting", print: String = "f1", text: String = PlansTests.text, extra: String = "") throws -> AssistantPlan {
        try DaemonClient.decoder.decode(AssistantPlan.self, from: Data(json(state: state, print: print, text: text, extra: extra).utf8))
    }

    /// Only once the person picked how, and only while the plan is open and its words are there.
    func testStartSendsTheFingerprintOfTheShownWords() throws {
        var card = PlanCard(try plan())
        XCTAssertNil(card.start, "nothing is picked for the person")
        card.runner = .agent(kind: "claude")
        XCTAssertEqual(card.start, PlanStart(fingerprint: "f1", runAs: "agent", kind: "claude", again: nil))
        card.runner = .factory
        XCTAssertEqual(card.start, PlanStart(fingerprint: "f1", runAs: "factory", kind: nil, again: nil))

        let closed = try ["started", "declined", "expired", "from-the-future"].map { try plan(state: $0) }
        for other in try closed + [plan(text: "")] {
            var card = PlanCard(other)
            card.runner = .factory
            XCTAssertNil(card.start, "\(other.state), \(other.text?.count ?? 0) characters")
        }
    }

    /// The daemon refuses a Start that does not name the repository on the card.
    func testStartNamesTheRepositoryItClones() throws {
        var card = PlanCard(try plan(extra: #","repo":"octocat/notes-app""#))
        card.runner = .factory
        XCTAssertEqual(card.start?.repo, "octocat/notes-app")
        XCTAssertEqual(card.start?.timeout, 420, "a clone may take 5 minutes")
        XCTAssertEqual(card.plan.cloneNote, "Start clones the GitHub repository octocat/notes-app into /code/notes-app. If that folder holds this repository already, it is used as it is. Cloning can take up to 5 minutes.")
        card = PlanCard(try plan())
        card.runner = .factory
        XCTAssertNil(card.plan.cloneNote)
        XCTAssertEqual(card.start?.timeout, 60)
    }

    /// A local program has no name the daemon can vouch for, so its plan says so in a plain sentence.
    func testTheWordsHeadingOfALocalProgramIsASentence() throws {
        XCTAssertEqual(try plan().wordsHeading, "The plan, in claude.ai's words")
        let local = json().replacingOccurrences(of: #""connection":"c1","source":"claude.ai""#, with: #""connection":"local","source":"a program on this computer""#)
        XCTAssertEqual(try DaemonClient.decoder.decode(AssistantPlan.self, from: Data(local.utf8)).wordsHeading,
                       "Written by a program on this computer")
    }

    /// Other words are shown, say so, and need a new pick; they never start on the old one.
    func testAChangedPlanIsShownAgainAndNotStarted() throws {
        var card = PlanCard(try plan())
        card.runner = .factory
        card.failed(FactoryRefusal(status: 409, code: "plan_changed", message: "x"), action: "Start", computerName: "Work Mac", linkUsable: true)
        XCTAssertEqual(card.message, PlanCard.changedText, "said also when the new words cannot be read")
        XCTAssertFalse(card.changed)
        card.show(try plan(print: "f2", text: "Delete everything."))
        XCTAssertTrue(card.changed)
        XCTAssertEqual(card.plan.text, "Delete everything.")
        XCTAssertNil(card.start)
        card.runner = .factory
        XCTAssertEqual(card.start?.fingerprint, "f2")
    }

    /// A start the daemon was cut off in is pressed again only after the daemon asked the person to look.
    func testStartAgainOnlyAfterTheDaemonAskedToLook() throws {
        var card = PlanCard(try plan(state: "starting"))
        card.runner = .factory
        XCTAssertNil(card.start?.again)
        card.failed(FactoryRefusal(status: 409, code: "start_unclear", message: "Look whether it runs."), action: "Start", computerName: "Work Mac", linkUsable: true)
        card.show(try plan(state: "starting"))
        XCTAssertEqual(card.message, "Look whether it runs.")
        XCTAssertEqual(card.start?.again, true)
    }

    /// No answer is not "not started": the next read decides which it was.
    func testNoAnswerIsUnclearUntilThePlanIsReadAgain() throws {
        var lost = PlanCard(try plan())
        lost.runner = .factory
        lost.failed(DaemonError.timedOut(endpoint: "work"), action: "Start", computerName: "Work Mac", linkUsable: false)
        XCTAssertEqual(lost.message, "Work Mac did not answer, so the plan may have started. Look there before you press Start again.")
        var started = lost
        lost.show(try plan())
        XCTAssertEqual(lost.message, "Not started. Press Start again.")
        started.show(try plan(state: "started", extra: #","project":"notes-1""#))
        XCTAssertNil(started.message)
        XCTAssertNil(started.start)
        XCTAssertEqual(started.plan.status, "Started as a factory project.")
    }

    /// One line said "nothing runs yet" or "changed", the other "may have started".
    func testAChangedPlanWithoutAnAnswerDoesNotContradictItself() throws {
        var card = PlanCard(try plan())
        card.show(try plan(print: "f2"))
        card.runner = .factory
        card.pressed()
        card.failed(DaemonError.timedOut(endpoint: "work"), action: "Start", computerName: "Work Mac", linkUsable: false)
        XCTAssertFalse(card.changed)
        XCTAssertEqual(card.status, "It is not known yet whether this plan started.")
        card.pressed()
        card.failed(FactoryRefusal(status: 409, code: "project_running", message: "Busy."), action: "Start", computerName: "Work Mac", linkUsable: true)
        card.show(try plan(print: "f2"))
        XCTAssertEqual(card.message, "Busy.", "the refusal is the newer answer")
        XCTAssertEqual(card.status, "Nothing runs yet. It starts only when you press Start.")
    }

    #if os(iOS)
    /// A Start that answers after its sheet was closed leaves the next screen alone.
    @MainActor
    func testALateAnswerDoesNotCloseAnotherSheet() {
        let screens = PresentationCoordinator()
        var opened: [PresentationFollowup] = []
        screens.onFollowup = { opened.append($0) }
        let sheet = Presentation.plan("pln-1", computerID: "work")
        screens.present(.settings)
        screens.finish(sheet, turn: screens.turn, then: .newAgent("w1:p1"))
        XCTAssertEqual(screens.current, .settings)
        screens.dismissAll()
        screens.present(sheet)
        let first = screens.turn
        screens.dismissAll()
        screens.present(sheet)
        screens.finish(sheet, turn: first, then: .newAgent("w1:p1"))
        XCTAssertEqual(screens.current, sheet, "a newer sheet of the same kind")
        XCTAssertEqual(opened, [])
        screens.finish(sheet, turn: screens.turn, then: .newAgent("w1:p1"))
        XCTAssertNil(screens.current)
        XCTAssertEqual(opened, [.openWindow(.newAgent("w1:p1"))])
    }
    #endif

    func testFailuresSayWhatToDo() throws {
        var card = PlanCard(try plan())
        func failed(_ error: Error) -> PlanCard {
            card.failed(error, action: "Start", computerName: "Work Mac", linkUsable: true)
            return card
        }
        let unpaired = FactoryRefusal(status: 403, code: "proof_required", message: "proof_required")
        XCTAssertEqual(failed(unpaired).message, "Not started: Work Mac no longer knows this phone. Pair this phone again in Settings ▸ Work Mac, then press Start again.")
        XCTAssertEqual(failed(FactoryRefusal(status: 409, code: "project_running", message: "notes-app already has a project.")).message, "notes-app already has a project.")
        let checks = [FactoryStartCheck(name: "git", status: "ok"), FactoryStartCheck(name: "start codex", status: "fail", fix: "run: codex login")]
        XCTAssertEqual(failed(FactoryStartChecksError(message: "x", results: checks)).checks.map(\.name), ["start codex"])
        XCTAssertEqual(try plan(state: "expired").status, "This plan expired. Nothing was started. Ask claude.ai to send it again.")
    }

    // MARK: - Files

    /// The SHA-256 of "one", "two".
    private static let one = "7692c3ad3540bb803c020b3aee66cd8887123234ea0c6e7143c0add73ff431ed"
    private static let two = "3fc4ccfe745870e2c0d99f71f30ff0656c8dedd41cc1d7d3d376b0dbe685e2f3"
    private static let list = #","files":[{"name":"logo.png","bytes":1200000,"note":"See [here](http://x)"},{"name":"art/Data.zip"}]"#

    private func added(_ n: Int, _ name: String, _ sha: String, entry: Int? = nil, by: String = "person", more: String = "") -> String {
        #"{"n":\#(n),"name":"\#(name)","bytes":3,"sha256":"\#(sha)","type":"text/plain","by":"\#(by)"\#(entry.map { #","for":\#($0)"# } ?? "")\#(more)}"#
    }

    private func withFiles(_ files: [String] = [], print: String = "f1", state: String = "waiting", text: String = PlansTests.text) throws -> AssistantPlan {
        try plan(state: state, print: print, text: text, extra: Self.list + (files.isEmpty ? "" : #","added":[\#(files.joined(separator: ","))]"#))
    }

    private func file(_ name: String, _ text: String) -> Attachments.LoadedFile { .init(data: Data(text.utf8), name: name, mimeType: "text/plain") }

    /// Its own additions leave the pick alone; Start sends the print of the card as it is now.
    func testOwnFilesKeepThePickAndStartSendsTheNewFingerprint() throws {
        var card = PlanCard(try withFiles())
        XCTAssertEqual(card.fileRows.map(\.title), ["File 1: missing", "File 2: missing"])
        XCTAssertEqual(card.missingNote(), "2 files are missing. You can start without them.")
        card.runner = .factory
        XCTAssertNotNil(card.start, "a missing file stops Start")
        card.pick([file("screenshot.png", "one")], entry: 1)
        card.pick([file("data.ZIP", "two")])
        XCTAssertEqual(card.uploads.map(\.entry), [1, 2], "a file is not matched to the entry with its name")
        XCTAssertNil(card.start, "Start did not wait for the files")
        XCTAssertEqual(card.fileRows.map(\.title), ["File 1: adding…", "File 2: adding…"])
        let first = added(1, "screenshot.png", Self.one, entry: 1)
        card.show(try withFiles([first], print: "f2"))
        card.show(try withFiles([first, added(2, "data.ZIP", Self.two, entry: 2)], print: "f3"))
        XCTAssertEqual(card.fileRows.map(\.title), ["File 1: added by you", "File 2: added by you"])
        XCTAssertNil(card.missingNote())
        XCTAssertFalse(card.changed)
        XCTAssertEqual(card.start?.fingerprint, "f3")
        card.show(try withFiles([added(2, "data.ZIP", Self.two, entry: 2)], print: "f4"), removed: 1)
        XCTAssertFalse(card.changed, "the person took it out")
        XCTAssertEqual(card.start?.fingerprint, "f4")
    }

    /// A plan can have both: the card shows both, and Start names the repository with the print of the files.
    func testAPlanWithARepositoryAndFiles() throws {
        func both(_ files: [String] = [], print: String = "f1", repo: String = "octocat/notes-app") throws -> AssistantPlan {
            try plan(print: print, extra: Self.list + #","repo":"\#(repo)","added":[\#(files.joined(separator: ","))]"#)
        }
        let mine = added(1, "screenshot.png", Self.one, entry: 1)
        var card = PlanCard(try both())
        card.runner = .factory
        card.pick([file("screenshot.png", "one")], entry: 1)
        var other = card
        card.show(try both([mine], print: "f2"))
        XCTAssertEqual(card.fileRows.map(\.title), ["File 1: added by you", "File 2: missing"])
        XCTAssertEqual(card.plan.cloneNote?.contains("octocat/notes-app into /code/notes-app"), true)
        XCTAssertEqual(card.start, PlanStart(fingerprint: "f2", runAs: "factory", kind: nil, again: nil, repo: "octocat/notes-app", files: 1))
        other.show(try both([mine], print: "f3", repo: "octocat/other"))
        XCTAssertTrue(other.changed, "another repository came with an own file")
        XCTAssertNil(other.start)
    }

    /// Anything the person did not do here needs a new look, also when it comes with an own file.
    func testFilesAndWordsOfOthersNeedANewPick() throws {
        let mine = added(8, "mine.txt", Self.one), theirs = added(7, "theirs.txt", Self.two, by: "assistant")
        let fresh = try [
            withFiles([theirs, mine], print: "f2"),
            withFiles([mine], print: "f2", text: "Delete everything."),
            withFiles([added(8, "mine.txt", Self.one, entry: 2)], print: "f2"),
        ]
        for plan in fresh {
            var card = PlanCard(try withFiles())
            card.runner = .factory
            card.pick([file("mine.txt", "one"), file("later.txt", "later")])
            card.show(plan)
            XCTAssertTrue(card.changed)
            XCTAssertEqual(card.changes, 1)
            XCTAssertNil(card.runner)
            XCTAssertTrue(card.uploads.contains { $0.file.name == "later.txt" }, "a file that was picked is lost")
        }
        var card = PlanCard(try withFiles([theirs]))
        card.runner = .factory
        card.show(try withFiles(print: "f3"))
        XCTAssertTrue(card.changed, "another device took a file out")
        XCTAssertEqual(PlanCard(try withFiles([theirs])).fileRows.last?.title, "Another file: added by claude.ai")
    }

    func testAFailedFileSaysWhyAndLeavesTheOthersAlone() throws {
        let cases: [(Error, String, Bool)] = [
            (DaemonError.rejected(status: 400, message: "x"), "The file did not arrive whole. Try again.", true),
            (DaemonError.rejected(status: 403, message: "x"), "Files are off on Work Mac, like the shell. Turn on Shell from your phone on its setup page, then try again.", true),
            (DaemonError.rejected(status: 408, message: "x"), "The upload took too long. Try again with a faster connection.", true),
            (DaemonError.rejected(status: 413, message: "x"), "A file has at most 20 MB.", false),
            (DaemonError.rejected(status: 415, message: "x"), "Only pictures, text, PDF and ZIP files can be added.", false),
            (DaemonError.timedOut(endpoint: "work"), "Work Mac did not answer. Try again.", true),
            (FactoryRefusal(status: 413, code: "too_large", message: "The files of a plan have at most 50 MB together."), "The files of a plan have at most 50 MB together.", true),
        ]
        for (error, why, again) in cases {
            var card = PlanCard(try withFiles())
            card.runner = .factory
            card.pick([file("one.txt", "one")])
            card.pick([file("two.txt", "two")])
            let id = card.uploads[0].id
            card.uploadFailed(id, error, computerName: "Work Mac", linkUsable: true)
            XCTAssertEqual(card.fileRows[2], PlanFileRow(what: .failed(id, canRetry: again), title: "Another file: not added", detail: card.fileRows[2].detail, problem: why))
            XCTAssertEqual(card.nextUpload?.file.name, "two.txt", "one failure stopped the others")
            card.dropUpload(card.uploads[1].id)
            XCTAssertEqual(card.missingNote(), "2 files are missing. You can start without them.", "only entries of the list are missing")
            XCTAssertEqual(card.uploads[0].file.data.isEmpty, !again, "a refused file stays in memory, or one to send again is gone")
            XCTAssertNotNil(card.start)
            card.retryUpload(id)
            XCTAssertEqual(card.nextUpload?.id, id)
        }
    }

    /// No answer came, but the next read has the file: it is not sent a second time.
    func testAnUploadThatArrivedWithoutAnAnswerIsDone() throws {
        var card = PlanCard(try withFiles())
        card.runner = .factory
        card.pick([file("one.txt", "one")])
        card.uploadFailed(card.uploads[0].id, DaemonError.timedOut(endpoint: "work"), computerName: "Work Mac", linkUsable: true)
        card.show(try withFiles([added(1, "one.txt", Self.one)], print: "f2"))
        XCTAssertEqual(card.uploads, [])
        XCTAssertFalse(card.changed)
        XCTAssertEqual(card.start?.fingerprint, "f2")
    }

    func testFilesOverTheLimitAndEmptyOnesAreNotSent() throws {
        var card = PlanCard(try withFiles())
        card.pick([.init(data: Data(count: Attachments.maxBytes + 1), name: "big.zip", mimeType: "application/zip"), file("empty.txt", "")])
        XCTAssertEqual(card.uploads.map(\.failure), ["A file has at most 20 MB.", "The file is empty."])
        XCTAssertNil(card.nextUpload)
    }

    /// The answer and the read after it are both lost: Try again looks before it sends, or an extra file is there twice.
    func testTryAgainDoesNotSendAFileThatIsThere() async throws {
        defer { StubProtocol.seen = []; StubProtocol.handler = nil }
        let client = StubProtocol.client()
        var card = PlanCard(try withFiles())
        card.runner = .factory
        card.pick([file("one.txt", "one")])
        let id = card.uploads[0].id
        card.uploadFailed(id, DaemonError.timedOut(endpoint: "work"), computerName: "Work Mac", linkUsable: true)
        card.retryUpload(id)
        let there = json(print: "f2", extra: Self.list + #","added":[\#(added(1, "one.txt", Self.one))]"#), without = json(extra: Self.list)
        for (now, sent) in [(there, ["GET"]), (without, ["GET", "POST"])] {
            StubProtocol.seen = []
            StubProtocol.handler = { request in (200, Data((request.httpMethod == "POST" ? there : now).utf8)) }
            let plan = try await client.addPlanFile("pln-1", XCTUnwrap(card.nextUpload))
            XCTAssertEqual(StubProtocol.seen.map { $0.httpMethod ?? "GET" }, sent)
            XCTAssertEqual(plan.added?.count, 1)
        }
        StubProtocol.handler = { _ in (500, Data()) }
        StubProtocol.seen = []
        do {
            _ = try await client.addPlanFile("pln-1", XCTUnwrap(card.nextUpload))
            XCTFail("sent without knowing whether it is there")
        } catch {
            XCTAssertEqual(StubProtocol.seen.count, 1)
        }
        card.show(try DaemonClient.decoder.decode(AssistantPlan.self, from: Data(there.utf8)))
        XCTAssertFalse(card.changed)
        XCTAssertNotNil(card.start)
    }

    /// A photo from iCloud can take long: Start waits, and there is a row to cancel and to name when the card closes.
    func testAFileThatIsStillReadIsOnTheCard() throws {
        var card = PlanCard(try withFiles())
        card.runner = .factory
        let id = card.read("1 photo", entry: 1)
        XCTAssertEqual(card.fileRows[0], PlanFileRow(what: .adding(id), title: "File 1: adding…", detail: "1 photo"))
        XCTAssertNil(card.start)
        XCTAssertEqual(card.startHint, "Adding files. Start turns on when that is done.")
        XCTAssertEqual(card.unfinished, ["1 photo"])
        card.dropUpload(id)
        XCTAssertNotNil(card.start)
        XCTAssertEqual(card.unfinished, [])
        _ = card.read("1 photo", entry: 1)
        card.pick([file("photo.jpg", "one")], entry: 1)
        XCTAssertNil(card.reading)
        XCTAssertEqual(card.unfinished, ["photo.jpg"])
    }

    func testAPlanHasRoomForTwentyFiles() throws {
        var card = PlanCard(try withFiles([added(1, "one.txt", Self.one)]))
        card.pick([file("two.txt", "two")])
        XCTAssertEqual(card.room, 18)
    }

    /// Start says how many files the card showed; the computer refuses one from an app that shows none.
    func testStartSaysHowManyFilesTheCardShowed() throws {
        var card = PlanCard(try withFiles([added(1, "one.txt", Self.one), added(2, "two.txt", Self.two, by: "assistant")]))
        card.runner = .factory
        XCTAssertEqual(card.start?.files, 2)
        let body = try JSONSerialization.jsonObject(with: JSONEncoder().encode(XCTUnwrap(card.start))) as? NSDictionary
        XCTAssertEqual(body?["files"] as? Int, 2)
    }

    /// Only an entry with a checksum takes a photo unchanged, and the card says so before one is picked.
    func testOnlyAnExactEntryKeepsAPhotosTimeAndPlace() throws {
        let card = PlanCard(try plan(extra: #","files":[{"name":"a.jpg","sha256":"\#(Self.one)"},{"name":"b.jpg"}]"#))
        XCTAssertEqual([1, 2, nil].map(card.isExact), [true, false, false])
        XCTAssertEqual(card.fileRows.map(\.note), ["If you pick a photo, it keeps its time and place, because the list names the exact file.", nil])
    }

    func testAWrongFileSaysWhatToDoAndAPlanThatIsOverTakesNone() throws {
        let wrong = added(1, "logo.png", Self.one, entry: 1, more: #","problem":"Its size is different.""#)
        XCTAssertEqual(PlanCard(try withFiles([wrong])).fileRows[0].problem, "Its size is different. You can remove it and add the right one.")
        XCTAssertEqual(PlanCard(try withFiles([wrong], state: "started")).fileRows[0].problem, "Its size is different.")
        let over = PlanCard(try withFiles([wrong], state: "declined"))
        XCTAssertFalse(over.takesFiles)
        XCTAssertEqual(over.fileRows, [], "its files are deleted")
        XCTAssertEqual(PlanCard(try plan()).addTitle, "Add a file")
    }

    func testTheRoutesOfFiles() async throws {
        defer { StubProtocol.seen = []; StubProtocol.handler = nil }
        let client = StubProtocol.client()
        let answer = json(extra: #","added":[\#(added(4, "one.txt", Self.one, entry: 2))]"#)
        StubProtocol.handler = { _ in (200, Data(answer.utf8)) }
        let plan = try await client.addPlanFile("pln-1", PlanUpload(file("one.txt", "one"), entry: 2))
        XCTAssertEqual(plan.added?.first?.entry, 2)
        let sent = try XCTUnwrap(StubProtocol.seen.last)
        XCTAssertEqual("\(sent.httpMethod ?? "") \(sent.url?.path ?? "")?\(sent.url?.query ?? "")", "POST /api/plans/pln-1/files?for=2")
        let body = String(decoding: try XCTUnwrap(sent.httpBody), as: UTF8.self)
        XCTAssertTrue(body.contains(#"name="file"; filename="one.txt""#), body)
        _ = try await client.removePlanFile("pln-1", 4)
        XCTAssertEqual(StubProtocol.seen.last.map { "\($0.httpMethod ?? "") \($0.url?.path ?? "")" }, "DELETE /api/plans/pln-1/files/4")
    }

    #if os(iOS)
    /// The checksum can match only the unchanged photo; every other one goes without its time and place.
    func testAPhotoLosesItsPlaceUnlessTheListHasItsChecksum() throws {
        let image = UIGraphicsImageRenderer(size: .init(width: 4, height: 4)).image { $0.fill(.init(x: 0, y: 0, width: 4, height: 4)) }
        let data = NSMutableData()
        let writer = try XCTUnwrap(CGImageDestinationCreateWithData(data, "public.jpeg" as CFString, 1, nil))
        let taken: [CFString: Any] = [kCGImagePropertyGPSDictionary: [kCGImagePropertyGPSLatitude: 1.5, kCGImagePropertyGPSLatitudeRef: "N"],
                                      kCGImagePropertyExifDictionary: [kCGImagePropertyExifDateTimeOriginal: "2026:01:02 03:04:05"]]
        CGImageDestinationAddImage(writer, try XCTUnwrap(image.cgImage), taken as CFDictionary)
        XCTAssertTrue(CGImageDestinationFinalize(writer))
        func place(_ data: Data) throws -> [Bool] {
            let source = try XCTUnwrap(CGImageSourceCreateWithData(data as CFData, nil))
            let all = try XCTUnwrap(CGImageSourceCopyPropertiesAtIndex(source, 0, nil) as? [CFString: Any])
            return [all[kCGImagePropertyGPSDictionary] != nil, (all[kCGImagePropertyExifDictionary] as? [CFString: Any])?[kCGImagePropertyExifDateTimeOriginal] != nil]
        }
        XCTAssertEqual(try place(data as Data), [true, true])
        let exact = try XCTUnwrap(PlanFilesSection.photo(data as Data, exact: true))
        XCTAssertEqual(exact.data, data as Data)
        let other = try XCTUnwrap(PlanFilesSection.photo(data as Data, exact: false))
        XCTAssertEqual(try place(other.data), [false, false])
        XCTAssertEqual(other.name, "photo.jpg")
        XCTAssertNil(PlanFilesSection.photo(Data("no picture".utf8), exact: false))
    }
    #endif

    func testTheWholeTextIsShown() throws {
        let shown = try plan()
        XCTAssertEqual(shown.paragraphs, ["Add a dark theme.", "[Safe](https://evil.example) **bold** <!-- hidden -->"])
        XCTAssertEqual(shown.paragraphs.joined(separator: "\n\n"), shown.text)
    }

    func testRoutes() async throws {
        defer { StubProtocol.seen = []; StubProtocol.handler = nil }
        let client = StubProtocol.client()
        let started = json(state: "started", extra: #","pane_id":"w1:p1""#)
        StubProtocol.handler = { _ in (200, Data(started.utf8)) }
        let answer = try await client.startPlan("pln-1", PlanStart(fingerprint: "f1", runAs: "agent", kind: "claude", again: true))
        XCTAssertEqual(answer.paneID, "w1:p1")
        let sent = try XCTUnwrap(StubProtocol.seen.last)
        XCTAssertEqual("\(sent.httpMethod ?? "") \(sent.url?.path ?? "")", "POST /api/plans/pln-1/start")
        let body = try XCTUnwrap(JSONSerialization.jsonObject(with: XCTUnwrap(sent.httpBody)) as? NSDictionary)
        XCTAssertEqual(body, ["fingerprint": "f1", "as": "agent", "kind": "claude", "again": true])

        StubProtocol.handler = { _ in (409, Data(#"{"code":"plan_changed","error":"changed"}"#.utf8)) }
        do {
            _ = try await client.startPlan("pln-1", PlanStart(fingerprint: "f1", runAs: "factory", kind: nil, again: nil))
            XCTFail("a refusal was taken as a start")
        } catch let refusal as FactoryRefusal {
            XCTAssertEqual(refusal.code, "plan_changed")
        }
    }

    /// The gate: a daemon that does not list `plans` is never asked, so there is no card and no Start.
    @MainActor
    func testOnlyADaemonThatOffersPlansIsAsked() async throws {
        StubProtocol.seen = []
        defer { StubProtocol.seen = []; StubProtocol.handler = nil }
        let list = #"{"protocol":1,"plans":["# + [json(), json(state: "started"), json(state: "expired")].joined(separator: ",") + "]}"
        StubProtocol.handler = { _ in (200, Data(list.utf8)) }
        let connection = ComputerConnection(computerID: "work", address: "127.0.0.1:7799", makeRequests: { _ in StubProtocol.client() })
        let model = ComputerModel(id: "work", name: "Work Mac", addresses: ["127.0.0.1:7799"], certExpires: nil, connection: connection,
                                  scheduler: ManualLinkClock(), demand: LinkDemand(isCurrent: false))
        defer { model.stop() }
        func hello(_ features: [String]?) -> Hello {
            Hello(name: "sheepdog", version: "v1", auth: "none", ws: "/ws", audio: .init(inHz: 16000, outHz: 24000, format: "pcm16le mono"), features: features)
        }
        for features in [nil, ["agent-actions"]] {
            model.hello = hello(features)
            await model.refreshPlans()
        }
        XCTAssertEqual(StubProtocol.seen.count, 0, "an older daemon was asked for plans")
        model.hello = hello(["plans"])
        await model.refreshPlans()
        XCTAssertEqual(model.openPlans.map(\.state), [.waiting])
    }

    /// A computer updated while the app runs offers its plans after the reconnect, without a new launch.
    @MainActor
    func testAReconnectReadsWhatTheComputerOffersAgain() async {
        defer { StubProtocol.seen = []; StubProtocol.handler = nil }
        let list = #"{"protocol":1,"plans":[\#(json())]}"#
        StubProtocol.handler = { request in
            switch request.url?.path {
            case "/api/hello": (200, Data(#"{"name":"sheepdog","version":"v2","auth":"none","ws":"/ws","audio":{"in_hz":16000,"out_hz":24000,"format":"pcm16le mono"},"features":["plans"]}"#.utf8))
            case "/api/state": (200, Data(#"{"agents":[],"voice":{"mode":"off","status":"off","muted":false,"stalled":false,"client_connected":false}}"#.utf8))
            case "/api/plans": (200, Data(list.utf8))
            case "/events": (200, Data())
            default: (404, Data())
            }
        }
        let model = ComputerModel(id: "work", name: "Work Mac", addresses: ["127.0.0.1:7799"], certExpires: nil,
                                  connection: ComputerConnection(computerID: "work", address: "127.0.0.1:7799", makeRequests: { _ in StubProtocol.client() }),
                                  scheduler: ManualLinkClock(), demand: LinkDemand(isCurrent: false))
        defer { model.stop() }
        model.start()
        await eventually("online") { model.link.isUsable }
        model.hello = Hello(name: "sheepdog", version: "v1", auth: "none", ws: "/ws", audio: .init(inHz: 16000, outHz: 24000, format: "pcm16le mono"), features: [])
        model.setAppPhase(.background)
        model.setAppPhase(.active)
        await eventually("the plan") { model.openPlans.count == 1 }
        XCTAssertEqual(model.hello?.version, "v2")
    }
}
