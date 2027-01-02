import Foundation
import XCTest
@testable import SheepdogKit

/// The New project sheet (`dev/design/0016-factory-ui.md` §4) and its two routes.
final class FactoryNewProjectTests: XCTestCase {
    private func head(id: String, name: String, state: FactoryProjectState, folder: String) throws -> FactoryProjectHead {
        let obj: [String: Any] = ["id": id, "name": name, "goal": "Goal", "state": state.rawValue, "counts": [String: Int](), "folder": folder]
        return try DaemonClient.decoder.decode(FactoryProjectHead.self, from: JSONSerialization.data(withJSONObject: obj))
    }

    private func sampleSpaces() throws -> SpacesView {
        let json = #"""
        {"spaces":[
          {"id":"w1","name":"notes","path":"~/code/notes","git":true,"worktree":false,"agents":[],"shells":[],"commands":[]},
          {"id":"w2","name":"photos","path":"~/code/photos/","git":true,"worktree":false,"agents":[],"shells":[],"commands":[]}
        ],"folders":[
          {"name":"webapp","path":"~/code/webapp","git":true},
          {"name":"drafts","path":"~/Documents/drafts","git":false}
        ],"kinds":[{"kind":"claude","name":"Claude"}],"worktrees":true,"needs_access":[]}
        """#
        return try DaemonClient.decoder.decode(SpacesView.self, from: Data(json.utf8))
    }

    /// Reuses `SpacesView` + existing project folders, deduplicates trailing slashes, and marks
    /// existing running/stopped/finished projects non-pickable (`app.np.known`).
    func testFolderOptionsReuseSpacesDeduplicateAndDisableExistingProjects() throws {
        let spaces = try sampleSpaces()
        let heads = [
            try head(id: "p1", name: "photos", state: .stopped, folder: "~/code/photos"),
            try head(id: "p2", name: "recipes", state: .finished, folder: "~/code/recipes"),
        ]
        let form = FactoryNewProjectForm(spaces: spaces, heads: heads, selectedFolder: nil, goal: "")
        XCTAssertFalse(form.isEmptyFolders)
        XCTAssertEqual(form.folders.map(\.path), ["~/code/notes", "~/code/photos", "~/code/webapp", "~/Documents/drafts", "~/code/recipes"])

        XCTAssertNil(form.folders[0].mark)
        XCTAssertTrue(form.folders[0].isSelectable && form.folders[0].git)
        XCTAssertEqual(form.folders[0].accessibilityLabel, "notes")

        XCTAssertTrue(form.folders[1].isExistingProject && !form.folders[1].isSelectable)
        XCTAssertEqual(form.folders[1].mark, "Already a factory project. Open it to give it a new goal.")
        XCTAssertEqual(form.folders[1].accessibilityLabel, "photos, Already a factory project. Open it to give it a new goal.")

        XCTAssertFalse(form.folders[3].git)
        XCTAssertTrue(form.folders[3].isSelectable)
        XCTAssertEqual(form.folders[3].mark, "Not a git repository")
        XCTAssertEqual(form.folders[3].accessibilityLabel, "drafts, Not a git repository")

        XCTAssertTrue(form.folders[4].isExistingProject && !form.folders[4].isSelectable)
        XCTAssertEqual(form.folders[4].mark, "Already a factory project. Open it to give it a new goal.")
    }

    /// Folders go by their name; only two of one name show where they are, also to VoiceOver.
    func testOnlyFoldersOfOneNameShowTheirPath() throws {
        let heads = [try head(id: "p1", name: "notes", state: .stopped, folder: "~/archive/notes")]
        let folders = FactoryNewProjectForm(spaces: try sampleSpaces(), heads: heads, selectedFolder: nil, goal: "").folders
        XCTAssertEqual(folders.map(\.name), ["notes", "photos", "webapp", "drafts", "notes"])
        XCTAssertEqual(folders.map(\.shownPath), ["~/code/notes", nil, nil, nil, "~/archive/notes"])
        XCTAssertEqual(folders[0].accessibilityLabel, "notes, ~/code/notes")
    }

    /// A folder and a sentence are enough: checks run once both are there, a known failure turns Start
    /// off, and only failures show (the daemon warns about every unprotected branch).
    func testAFolderAndASentenceStartUnlessACheckOfThatFolderFails() throws {
        let spaces = try sampleSpaces()
        let heads = [try head(id: "p1", name: "photos", state: .running, folder: "~/code/photos")]
        func form(_ folder: String?, _ goal: String = "Goal", _ checks: [String: [FactoryStartCheck]] = [:]) -> FactoryNewProjectForm {
            FactoryNewProjectForm(spaces: spaces, heads: heads, selectedFolder: folder, goal: goal, checks: checks)
        }
        let notes = "~/code/notes"
        let pick = "Start turns on when a folder is picked.", say = "Start turns on when you say what you want to work on."
        let failing = "Start turns on when no check fails.", ready = "Starting runs agents on your model accounts. They use your quota."

        XCTAssertTrue(FactoryNewProjectForm(spaces: nil, heads: [], selectedFolder: nil, goal: "").isEmptyFolders)
        let off: [(FactoryNewProjectForm, String)] = [
            (form(nil), pick), (form("   "), pick), (form("~/code/gone"), pick),
            (form("~/code/photos"), pick), (form("~/Documents/drafts"), "This folder is not a git repository. Pick another folder, or make it one."),
            (form(notes, " \n\t "), say),
        ]
        for (row, (form, hint)) in off.enumerated() {
            XCTAssertFalse(form.canStart, "row \(row)")
            XCTAssertNil(form.folderToCheck, "row \(row)")
            XCTAssertEqual(form.startHint, hint, "row \(row)")
        }

        // The daemon checks again at Start, so an unanswered check does not hold it back.
        XCTAssertEqual(form("~/code/notes/", "G").folderToCheck, notes)
        XCTAssertEqual(form(notes, "Goal, longer").folderToCheck, notes, "another letter of the goal is not another check")
        XCTAssertTrue(form(notes).canStart)
        XCTAssertEqual(form(notes).startHint, ready)

        let ok = FactoryStartCheck(name: "git version", status: "ok", detail: "git version 2.47.1")
        let warn = FactoryStartCheck(name: "base protection", status: "warn", detail: "not required")
        let skip = FactoryStartCheck(name: "github remote", status: "skip")
        let fail = FactoryStartCheck(name: "start claude", status: "fail", detail: "claude is not installed")
        let passed = form(notes, "Goal", [notes: [ok, warn, skip]])
        XCTAssertTrue(passed.canStart && passed.problems.isEmpty)
        XCTAssertNil(passed.problemsSummary)
        let one = form(notes, "Goal", [notes: [ok, warn, fail]])
        XCTAssertFalse(one.canStart)
        XCTAssertEqual(one.problems, [fail])
        XCTAssertEqual(one.startHint, failing)
        XCTAssertEqual(one.problemsSummary, "1 check failed. Fix it, then check again.")
        XCTAssertEqual(form(notes, "Goal", [notes: [fail, fail]]).problemsSummary, "2 checks failed. Fix them, then check again.")

        // A full disk is the one warning that shows; it does not turn Start off.
        let full = FactoryStartCheck(name: "disk", status: "warn", detail: "volume / is 97% full")
        let low = form(notes, "Goal", [notes: [ok, warn, full]])
        XCTAssertEqual(low.diskWarning, full)
        XCTAssertTrue(low.canStart && low.problems.isEmpty)
        XCTAssertNil(passed.diskWarning)
        XCTAssertEqual(low.shownChecks, [full])
        XCTAssertEqual(low.checksAnnouncement, "Warning: volume / is 97% full.")
        XCTAssertEqual(low.canStartAnnouncement, "No check fails. You can start. Warning: volume / is 97% full.")
        XCTAssertNil(passed.checksAnnouncement)
        XCTAssertEqual(passed.canStartAnnouncement, "No check fails. You can start.")
        XCTAssertEqual(form(notes, "Goal", [notes: [full, fail]]).checksAnnouncement,
                       "1 check failed. Fix it, then check again. Warning: volume / is 97% full.")

        // A slow answer about the folder picked before says nothing about this one.
        let late = form("~/code/webapp", "Goal", [notes: [fail]])
        XCTAssertTrue(late.canStart && late.problems.isEmpty)
        XCTAssertFalse(form(notes, "Goal", [notes: [fail], "~/code/webapp": [ok]]).canStart)
    }

    /// What a check row says, and which fixes can be copied as a command.
    func testCheckWordsAndCommandFixes() {
        func check(_ status: String, _ fix: String? = nil) -> FactoryStartCheck { FactoryStartCheck(name: "x", status: status, fix: fix) }
        XCTAssertEqual(["ok", "warn", "fail", "skip"].map { check($0).statusWord }, ["pass", "warning", "fail", "skipped"])
        let rows: [(String, String?, String?)] = [
            ("run: codex login", "codex login", nil),
            ("run: git fetch origin (sign in to git if it asks)", "git fetch origin", "(sign in to git if it asks)"),
            ("run: hc server start, then check again", "hc server start", "then check again"),
            ("run agy without arguments and sign in", nil, nil),
            ("install Claude Code, then run: claude auth login", nil, nil),
        ]
        for (fix, command, rest) in rows {
            let cut = check("fail", fix).commandFix
            XCTAssertEqual(cut?.command, command, fix)
            XCTAssertEqual(cut?.rest, rest, fix)
        }
    }

    /// `POST /api/factory/projects/start` and `/check` wire shapes, 400 `results`, 403 & 503 refusals.
    func testStartAndCheckRoutesAndErrorMapping() async throws {
        StubProtocol.seen = []
        defer { StubProtocol.seen = []; StubProtocol.handler = nil }

        let checksJSON = #"{"error":"not starting; fix these first","results":[{"name":"git version","status":"ok","detail":"git 2.47"},{"name":"start codex","status":"fail","detail":"codex is not signed in","fix":"run: codex login"}]}"#
        StubProtocol.handler = { _ in (400, Data(checksJSON.utf8)) }
        do {
            try await DaemonClient.$idempotencyKey.withValue("start-1") {
                try await StubProtocol.client().startFactory(folder: "~/code/notes", goal: "A notes page with search")
            }
            XCTFail("expected FactoryStartChecksError")
        } catch let err as FactoryStartChecksError {
            let req = try XCTUnwrap(StubProtocol.seen.last)
            XCTAssertEqual(req.httpMethod, "POST")
            XCTAssertEqual(req.url?.path, "/api/factory/projects/start")
            XCTAssertEqual(req.value(forHTTPHeaderField: "Idempotency-Key"), "start-1")
            XCTAssertEqual(try JSONDecoder().decode([String: String].self, from: try XCTUnwrap(req.httpBody)), ["folder": "~/code/notes", "goal": "A notes page with search"])
            XCTAssertEqual(err.results, [
                FactoryStartCheck(name: "git version", status: "ok", detail: "git 2.47"),
                FactoryStartCheck(name: "start codex", status: "fail", detail: "codex is not signed in", fix: "run: codex login"),
            ])
        }

        StubProtocol.handler = { _ in (200, Data(#"{"results":[{"name":"git version","status":"ok","detail":"git 2.47"}]}"#.utf8)) }
        let checked = try await StubProtocol.client().checkFactory(folder: "~/code/notes")
        XCTAssertEqual(StubProtocol.seen.last?.url?.path, "/api/factory/projects/check")
        XCTAssertEqual(try JSONDecoder().decode([String: String].self, from: try XCTUnwrap(StubProtocol.seen.last?.httpBody)), ["folder": "~/code/notes"])
        XCTAssertEqual(checked, [FactoryStartCheck(name: "git version", status: "ok", detail: "git 2.47")])

        StubProtocol.handler = { _ in (200, Data(#"{"ok":true,"device_id":"dev-1"}"#.utf8)) }
        try await StubProtocol.client().startFactory(folder: "~/code/notes", goal: "A notes page with search")

        XCTAssertEqual(FactoryNewProjectForm.spacesFailureMessage(computerName: "Work Mac"), "No folders to pick: herdr cannot be reached on Work Mac. Open herdr-app on Work Mac, then try again.")
        XCTAssertEqual(FactoryNewProjectForm.spacesFailureMessage(.failure(DaemonError.unauthorized(endpoint: "192.0.2.1:7777")), computerName: "Work Mac"), "192.0.2.1:7777 turned this phone down. Scan the pairing code again.", "only a 502 is herdr's")
        XCTAssertEqual(FactoryNewProjectForm.startErrorMessage(DaemonError.rejected(status: 403, message: "proof_required"), computerName: "Work Mac"), "Not started: Work Mac no longer knows this phone. Pair this phone again in Settings ▸ Work Mac, then press Start again.")
        XCTAssertTrue(FactoryNewProjectForm.isFactoryUnavailable(DaemonError.rejected(status: 503, message: "factory is not available")))
    }

    /// `POST /api/factory/projects/check` must override the 8 s JSON session timeout with
    /// at least the web page's 45 s start-check budget (`web/factory/project.js` `AbortSignal.timeout(45000)`).
    func testCheckRouteUsesStartCheckTimeoutPastEightSecondSessionLimit() async throws {
        DelayedCheckProtocol.reset()
        defer { DelayedCheckProtocol.reset() }

        let config = DeviceCredentials.ephemeral(timeout: 0.15)
        config.protocolClasses = [DelayedCheckProtocol.self]
        let client = DaemonClient(endpoint: DaemonEndpoint(text: "127.0.0.1:7799")!, session: URLSession(configuration: config))

        let checked = try await client.checkFactory(folder: "~/code/notes")
        XCTAssertEqual(checked, [FactoryStartCheck(name: "git version", status: "ok", detail: "git 2.47")])
        let timeout = try XCTUnwrap(DelayedCheckProtocol.seenTimeout)
        XCTAssertGreaterThanOrEqual(timeout, 45, "check route must allow at least 45 s for start checks")
    }
}

private final class DelayedCheckProtocol: URLProtocol {
    nonisolated(unsafe) static var seenTimeout: TimeInterval?
    static func reset() { seenTimeout = nil }

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        Self.seenTimeout = request.timeoutInterval
        DispatchQueue.global().asyncAfter(deadline: .now() + 0.35) {
            let url = self.request.url!
            let res = HTTPURLResponse(url: url, statusCode: 200, httpVersion: "HTTP/1.1", headerFields: nil)!
            let body = Data(#"{"results":[{"name":"git version","status":"ok","detail":"git 2.47"}]}"#.utf8)
            self.client?.urlProtocol(self, didReceive: res, cacheStoragePolicy: .notAllowed)
            self.client?.urlProtocol(self, didLoad: body)
            self.client?.urlProtocolDidFinishLoading(self)
        }
    }

    override func stopLoading() {}
}
