import XCTest
@testable import SheepdogKit

/// The folder picker's logic (docs/dev/ws-contract.md "Folders"): what the
/// app reads from the daemon, the name rule it checks first, and the words
/// and buttons each answer turns into.
final class FoldersTests: XCTestCase {
    private func decode<T: Decodable>(_ type: T.Type, _ json: String) throws -> T {
        try DaemonClient.decoder.decode(type, from: Data(json.utf8))
    }

    private let rootJSON = """
    {"can_shell": false, "can_start": false, "display": "~/code", "git": "", "name": "code", "needs_access": [],
     "parent": null, "path": "/Users/me/code", "root": "/Users/me/code", "truncated": false,
     "entries": [{"name": "blog-engine", "path": "/Users/me/code/blog-engine", "git": "repo"},
                 {"name": "shared", "path": "/Users/me/infra/shared", "link": true},
                 {"name": "webapp", "path": "/Users/me/code/webapp"}]}
    """

    private let projectJSON = """
    {"can_shell": true, "can_start": true, "display": "~/code/blog-engine", "git": "repo", "name": "blog-engine",
     "needs_access": [], "parent": "/Users/me/code", "path": "/Users/me/code/blog-engine", "root": "/Users/me/code",
     "truncated": false, "entries": []}
    """

    /// Catches: a strict decoder that throws on the daemon's real answers,
    /// above all the macOS-blocked one, which carries only three fields.
    func testDecodesTheDaemonsAnswers() throws {
        let roots = try decode(FolderRoots.self, """
        {"roots": [{"name": "code", "path": "/Users/me/code", "display": "~/code"},
                   {"name": "gone", "path": "", "display": "~/gone", "missing": true}], "shell": true, "needs_access": []}
        """)
        XCTAssertEqual(roots.roots.map(\.display), ["~/code", "~/gone"])
        XCTAssertEqual(roots.roots.map(\.isMissing), [false, true])
        XCTAssertTrue(roots.shell)

        let atRoot = try decode(FolderListing.self, rootJSON)
        XCTAssertNil(atRoot.parent, "at a root Up goes to the roots")
        XCTAssertFalse(atRoot.isRepo, "git \"\" is no repository")
        XCTAssertEqual(atRoot.entries.map(\.isRepo), [true, false, false])
        XCTAssertEqual(atRoot.entries[1].link, true)

        let blocked = try decode(FolderListing.self, """
        {"entries": [], "truncated": false, "needs_access": [{"path": "/Users/me/Documents", "reason": "denied"}]}
        """)
        XCTAssertTrue(blocked.path.isEmpty)
        XCTAssertEqual(blocked.needsAccess.map(\.reason), [.denied])
        XCTAssertFalse(FolderPicker.canUse(blocked, .shell), "nothing to use while macOS blocks the read")
        XCTAssertFalse(FolderPicker.showsNewFolder(blocked, create: true))

        let made = try decode(NewFolder.self, #"{"display": "~/code/new-app", "path": "/Users/me/code/new-app"}"#)
        XCTAssertEqual(made.path, "/Users/me/code/new-app")
    }

    /// Catches: the phone's name check drifting from the daemon's
    /// validFolderName (cases from internal/web/folders_test.go
    /// TestFolderCreate), including a combining mark that Swift's
    /// Character comparison would miss.
    func testTheNameRuleIsTheDaemons() {
        for good in ["new-app", "notes", "My Project", String(repeating: "a", count: 255), "é"] {
            XCTAssertTrue(FolderPicker.validName(good), good)
        }
        for bad in ["", ".", "..", ".cache", "a/b", "a\\b", "a\nb", "a\u{7F}b", "a\u{85}b", String(repeating: "a", count: 256),
                    String(repeating: "é", count: 128), ".\u{301}x", "a/\u{301}b"] {
            XCTAssertFalse(FolderPicker.validName(bad), bad.debugDescription)
        }
        XCTAssertNil(FolderPicker.nameProblem(""), "an empty field is not an error yet")
        XCTAssertEqual(FolderPicker.nameProblem(".cache/app"), "A name can't contain / or \\ or start with a dot.")
        XCTAssertEqual(FolderPicker.nameProblem(String(repeating: "a", count: 256)), "A name is at most 255 bytes.")
    }

    /// Catches: Use on at a root for New agent (the daemon would refuse
    /// it), off for a shell at a root, or a shell offered while it is off.
    func testUseFollowsThePurpose() throws {
        let atRoot = try decode(FolderListing.self, rootJSON)
        XCTAssertFalse(FolderPicker.canUse(atRoot, .agent))
        XCTAssertEqual(FolderPicker.useLabel(atRoot, .agent), "Use this folder")
        XCTAssertEqual(FolderPicker.useHint(atRoot, .space), "Pick a project inside ~/code.")
        XCTAssertEqual(FolderPicker.useHint(atRoot, .shell), "The shell is off on this computer.")

        var shellRoot = atRoot
        shellRoot.canShell = true
        XCTAssertTrue(FolderPicker.canUse(shellRoot, .shell), "a shell may open in a root")
        XCTAssertEqual(FolderPicker.useLabel(shellRoot, .shell), "Open shell in ~/code")

        let project = try decode(FolderListing.self, projectJSON)
        XCTAssertTrue(FolderPicker.canUse(project, .agent))
        XCTAssertEqual(FolderPicker.useLabel(project, .agent), "Use blog-engine")
        XCTAssertEqual(FolderPicker.useLabel(project, .shell), "Open shell in blog-engine")
        XCTAssertNil(FolderPicker.useHint(project, .space))
    }

    /// Catches: a picked folder that already has a space opening a second
    /// space there instead of joining it.
    func testAPickedFolderJoinsItsSpace() throws {
        let project = try decode(FolderListing.self, projectJSON)
        let space = SpacesView.Space(id: "w7", name: "blog", path: project.path, git: true, repo: nil, branch: nil, worktree: false,
                                     agents: [], shells: [], commands: [])
        let joined = NewAgentOptions.project(for: project, in: SpacesView(spaces: [space], folders: [], kinds: [], worktrees: true))
        XCTAssertEqual(joined.space, "w7")
        let fresh = NewAgentOptions.project(for: project, in: SpacesView(spaces: [], folders: [], kinds: [], worktrees: true))
        XCTAssertNil(fresh.space)
        XCTAssertTrue(fresh.git, "a repository offers a worktree")
        XCTAssertEqual(fresh.path, "/Users/me/code/blog-engine", "the daemon's path, not one built from the row")
    }

    /// Catches: New folder here offered without the daemon's feature, or
    /// where it cannot work.
    func testNewFolderOnlyAtOrInsideARoot() throws {
        let atRoot = try decode(FolderListing.self, rootJSON)
        XCTAssertTrue(FolderPicker.showsNewFolder(atRoot, create: true))
        XCTAssertFalse(FolderPicker.showsNewFolder(atRoot, create: false), "an older daemon")
        var blocked = atRoot
        blocked.needsAccess = [SpacesView.NeedsAccess(path: "/Users/me/code", reason: .slow)]
        XCTAssertFalse(FolderPicker.showsNewFolder(blocked, create: true))
    }

    /// Catches: a refusal shown as a raw error, a pasted path outside the
    /// roots told apart from a missing one, or a long roots list.
    func testRefusalsReadPlainly() throws {
        let roots = try decode(FolderRoots.self, #"{"roots": [{"name": "code", "path": "/Users/me/code", "display": "~/code"}, {"name": "Documents", "path": "/Users/me/Documents", "display": "~/Documents"}, {"name": "gone", "path": "", "display": "~/gone", "missing": true}], "shell": true, "needs_access": []}"#).roots
        let outside = FolderFailure(reason: .outside, status: 403, message: "")
        XCTAssertEqual(FolderPicker.pasteError(outside, roots: roots),
                       "That path is outside your project folders. Sheepdog only opens folders inside ~/code and ~/Documents.")
        XCTAssertEqual(FolderPicker.pasteError(FolderFailure(reason: .notAFolder, status: 404, message: ""), roots: roots), "No folder at that path.")
        let many = (1 ... 4).map { FolderRoots.Root(name: "r\($0)", path: "/r\($0)", display: "~/r\($0)", missing: nil) }
        XCTAssertEqual(FolderPicker.rootsPhrase(many), "~/r1 and 3 more")

        XCTAssertEqual(FolderPicker.createError(FolderFailure(reason: .exists, status: 409, message: ""), name: "infra", parent: "~/code", computer: "Work Mac"),
                       "infra already exists here. Open it, or pick another name.")
        XCTAssertEqual(FolderPicker.createError(outside, name: "new-app", parent: "~/code", computer: "Work Mac"),
                       "Work Mac refused: ~/code is no longer inside your project folders there (settings changed). Nothing was created.")
        XCTAssertEqual(FolderPicker.createError(FolderFailure(reason: .notAFolder, status: 404, message: ""), name: "x", parent: "~/code", computer: "Work Mac"),
                       "That folder is gone. Go up and try again.")
    }

    /// Catches: a slow answer for a folder the user already left replacing
    /// the one they are in, and a failed paste throwing away the list.
    func testTheLatestAnswerWins() throws {
        let project = try decode(FolderListing.self, projectJSON)
        let atRoot = try decode(FolderListing.self, rootJSON)
        var nav = FolderNavigator()
        let first = nav.begin(.open("/Users/me/code"))
        let second = nav.begin(.open("/Users/me/code/blog-engine"))
        XCTAssertTrue(nav.finish(second, .folder(project)))
        XCTAssertFalse(nav.finish(first, .folder(atRoot)), "the older answer is dropped")
        XCTAssertEqual(nav.screen, .folder(project))

        let paste = nav.begin(.paste("~/Desktop/old-app"))
        XCTAssertEqual(nav.screen, .folder(project), "a paste keeps the list while it checks")
        XCTAssertTrue(nav.finish(paste, .refused(FolderFailure(reason: .outside, status: 403, message: ""))))
        XCTAssertEqual(nav.screen, .folder(project))
        XCTAssertEqual(nav.pasteError?.hasPrefix("That path is outside"), true)

        let ok = nav.begin(.paste("~/code"))
        XCTAssertTrue(nav.finish(ok, .folder(atRoot)))
        XCTAssertEqual(nav.screen, .folder(atRoot), "a pasted path opens before it is used")
        XCTAssertNil(nav.pasteError)
        XCTAssertEqual(nav.lastBrowse, .open("/Users/me/code"), "Try again reloads the pasted folder, not the one before")
    }

    /// Catches: a path with + or & reaching the daemon as another path
    /// (Go reads + in a query as a space).
    func testAPathGoesOutWhole() throws {
        let client = DaemonClient(endpoint: DaemonEndpoint(host: "127.0.0.1", port: 7799))
        let url = try XCTUnwrap(client.folderRequest(path: "~/code/c++ lab&x#y").url)
        let path = URLComponents(url: url, resolvingAgainstBaseURL: false)?.queryItems?.first { $0.name == "path" }?.value
        XCTAssertEqual(path, "~/code/c++ lab&x#y")
        XCTAssertTrue(url.absoluteString.contains("c%2B%2B"), url.absoluteString)
        XCTAssertNil(try client.folderRequest(path: nil).url?.query, "the roots")
    }

    /// Catches: New shell's default not being where the user last was.
    func testNewShellDefaultsToTheLastSpace() throws {
        func space(_ id: String, _ name: String, panes: [String]) -> SpacesView.Space {
            SpacesView.Space(id: id, name: name, path: "/Users/me/code/\(name)", git: true, repo: nil, branch: nil, worktree: false,
                             agents: panes.map { SpacesView.SpaceAgent(paneID: $0, alias: $0, name: $0, kind: "claude", state: "idle") },
                             shells: [], commands: [])
        }
        let view = SpacesView(spaces: [space("w1", "docs-site", panes: ["p1"]), space("w2", "webapp", panes: ["p2"])], folders: [], kinds: [], worktrees: false)
        let rows = ShellWhere.rows(view, lastPane: "p2")
        XCTAssertEqual(rows.map(\.name), ["webapp", "docs-site"], "the default first")
        XCTAssertEqual(rows.map(\.isDefault), [true, false])
        XCTAssertEqual(rows[0].detail, "~/code/webapp · you were last here")
        XCTAssertEqual(ShellWhere.rows(view, lastPane: "gone").first?.name, "docs-site", "else the first space")
        XCTAssertEqual(ShellWhere.rows(view, lastPane: "gone").first?.detail, "~/code/docs-site")
        let none = ShellWhere.rows(SpacesView(spaces: [], folders: [], kinds: [], worktrees: false), lastPane: nil)
        XCTAssertEqual(none.count, 1)
        XCTAssertNil(none[0].path, "else the first project folder, as before")
    }
}

/// The demo's folder tree through `DaemonClient`, so demo users see the
/// picker and its answers decode as the real daemon's do.
final class DemoFoldersTests: XCTestCase {
    private var daemon: DemoDaemon!
    private var client: DaemonClient!

    override func setUp() {
        super.setUp()
        daemon = DemoDaemon(clock: { Date(timeIntervalSince1970: 1_800_000_000) })
        DemoDaemon.current = daemon
        client = DaemonClient(endpoint: DemoDaemon.endpoint, session: DemoDaemon.session())
    }

    override func tearDown() {
        daemon.stop()
        super.tearDown()
    }

    /// Catches: the demo answering what the daemon would refuse (outside
    /// the root, an existing name), or a new folder that New space cannot
    /// use.
    func testBrowseMakeAndUseAFolder() async throws {
        let roots = try await client.folderRoots()
        let root = try XCTUnwrap(roots.roots.first)
        let code = try await client.folder(path: root.path)
        XCTAssertNil(code.parent)
        XCTAssertTrue(code.entries.contains { $0.name == "shop" && $0.isRepo })
        do {
            _ = try await client.folder(path: "/Users/demo/Desktop")
            XCTFail("outside the root")
        } catch let failure as FolderFailure {
            XCTAssertEqual(failure.reason, .outside)
        }
        let made = try await client.newFolder(parent: code.path, name: "new-app")
        XCTAssertEqual(made.display, "~/code/new-app")
        do {
            _ = try await client.newFolder(parent: code.path, name: "new-app")
            XCTFail("exists")
        } catch let failure as FolderFailure {
            XCTAssertEqual(failure.reason, .exists)
        }
        let opened = try await client.folder(path: made.path)
        XCTAssertTrue(opened.canStart)
        _ = try await client.newSpace(dir: opened.path)
        let spaces = try await client.spaces()
        XCTAssertTrue(spaces.spaces.contains { $0.path == made.path }, "New space works in the new folder")
    }
}
