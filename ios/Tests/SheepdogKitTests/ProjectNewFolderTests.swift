import XCTest
@testable import SheepdogKit

/// A new folder for a new project: what the computer says it would be, and when it is the one that is proposed.
final class ProjectNewFolderTests: XCTestCase {
    private func spot(_ json: String) throws -> NewFolderSpot { try DaemonClient.decoder.decode(NewFolderSpot.self, from: Data(json.utf8)) }

    private func offer() throws -> ProjectNewFolder {
        try XCTUnwrap(ProjectNewFolder(spot(#"{"parents":[{"path":"/Users/me/code","display":"~/code"},{"path":"/Users/me/sites","display":"~/sites"}],"parent":"/Users/me/code","parent_display":"~/code"}"#)))
    }

    /// The computer's answer for a name, as the sheet takes it.
    private func answered(_ name: String, _ made: String, in new: ProjectNewFolder) throws -> ProjectNewFolder {
        var new = new
        let ask = try XCTUnwrap(new.ask(name))
        new.take(try spot(#"{"parent":"\#(ask.parent)","name":"\#(made)","path":"\#(ask.parent)/\#(made)","display":"x"}"#), for: ask)
        return new
    }

    private let all = try! ProjectFolders(spaces: DaemonClient.decoder.decode(SpacesView.self, from: Data(#"""
    {"spaces":[],"folders":[{"name":"garden","path":"/Users/me/garden","git":true},{"name":"docs-site","path":"/Users/me/docs-site","git":true}],
     "kinds":[],"worktrees":true,"needs_access":[]}
    """#.utf8)), projects: [], factory: [])

    /// Catches a computer without a place that is offered all the same, and an answer for other words or another place that is shown.
    func testAnAnswerIsForItsNameAndPlace() throws {
        XCTAssertNil(ProjectNewFolder(try spot(#"{"parents":[]}"#)))
        var new = try offer()
        XCTAssertNil(new.ask("  "))
        new = try answered(" Garden ", "Garden 2", in: new)
        XCTAssertEqual(new.folder("Garden")?.path, "/Users/me/code/Garden 2", "the folder that is free, in the computer's words")
        XCTAssertNil(new.folder("Gardens"))
        new.choose(new.places[1])
        XCTAssertNil(new.folder("Garden"), "another place was chosen")
        XCTAssertEqual(new.ask("Garden")?.parent, "/Users/me/sites")
        let far = NewFolderSpot.Place(path: "/Users/me/far", display: "~/far")
        new.choose(far)
        new.choose(far)
        XCTAssertEqual(new.places.map(\.display), ["~/code", "~/sites", "~/far"], "a place from the picker stays in the list, once")
        let ask = try XCTUnwrap(new.ask(".."))
        new.fail(ProjectNewFolder.words(FolderFailure(reason: .badName), computer: "Work Mac"), for: ask)
        XCTAssertEqual(new.problem(".."), "A folder can't be called that. The name needs a letter or a digit.")
        XCTAssertNil(new.problem("Garden"))
    }

    /// Catches a project "pricing" that lands in "garden" because that was used last.
    func testANameAsksForItsOwnFolder() throws {
        let recent = ["/Users/me/garden"], new = try offer()
        XCTAssertEqual(all.guess(name: "", recent: recent, new: .ready(new))?.name, "garden", "without a name the one used last")
        XCTAssertEqual(all.guess(name: "Docs Site", recent: recent, new: .ready(new))?.name, "docs-site", "a free folder with the name")
        XCTAssertNil(all.guess(name: "Pricing", recent: recent, new: .reading))
        XCTAssertNil(all.guess(name: "Pricing", recent: recent, new: .ready(new)), "not answered yet")
        let made = all.guess(name: "Pricing", recent: recent, new: .ready(try answered("Pricing", "Pricing", in: new)))
        XCTAssertEqual(made?.use, .new(parent: "/Users/me/code", name: "Pricing"))
        XCTAssertEqual(all.guess(name: "Pricing", recent: recent, new: .none)?.name, "garden", "an older Sheepdog: as before")
    }

    /// Catches a start in the folder of the old name while the computer is asked about the new one.
    func testAStartWaitsForTheAnswer() throws {
        let recent = ["/Users/me/garden"], new = try offer()
        var choice = ProjectFolders.Choice()
        _ = choice.guess("", in: all, recent: recent, new: .ready(new))
        XCTAssertFalse(choice.needsNew("", in: all))
        XCTAssertFalse(choice.needsNew("Docs site", in: all))
        XCTAssertTrue(choice.needsNew("Pricing", in: all))
        XCTAssertFalse(choice.isSettled("Pricing", in: all, recent: recent, new: .ready(new)))
        XCTAssertTrue(choice.guess("Pricing", in: all, recent: recent, new: .ready(new)))
        XCTAssertNil(choice.folder)
        let done = try answered("Pricing", "Pricing", in: new)
        XCTAssertFalse(choice.isSettled("Pricing", in: all, recent: recent, new: .ready(done)), "the row does not show it yet")
        XCTAssertTrue(choice.guess("Pricing", in: all, recent: recent, new: .ready(done)))
        XCTAssertTrue(choice.isSettled("Pricing", in: all, recent: recent, new: .ready(done)))
    }

    /// Catches "New folder" that the owner chose and a free folder of that name replaces, and the other way round.
    func testTheOwnersChoiceStands() throws {
        let new = try answered("garden", "garden 2", in: offer())
        var choice = ProjectFolders.Choice()
        choice.pickNew()
        XCTAssertFalse(choice.needsNew("", in: all), "nothing to ask without a name")
        XCTAssertTrue(choice.needsNew("garden", in: all))
        _ = choice.guess("garden", in: all, recent: [], new: .ready(new))
        XCTAssertEqual(choice.folder?.name, "garden 2")
        choice.pick(ProjectFolders.Folder(path: "/Users/me/docs-site"))
        XCTAssertFalse(choice.wantsNew)
        XCTAssertFalse(choice.guess("garden", in: all, recent: [], new: .ready(new)))
        XCTAssertEqual(choice.folder?.name, "docs-site")
    }

    /// Catches a second project after an answer that was lost: asked again, in a sheet that was opened anew, or
    /// with the name typed again.
    @MainActor
    func testWithoutAnAnswerTheNameKeepsItsFolder() throws {
        let name = "new-folder-\(UUID().uuidString)"
        let defaults = try XCTUnwrap(UserDefaults(suiteName: name))
        defer { defaults.removePersistentDomain(forName: name) }
        var sheet = try offer()
        sheet.choose(sheet.places[1])
        sheet = try answered("Pricing", "Pricing", in: sheet)
        var choice = ProjectFolders.Choice()
        _ = choice.guess("Pricing", in: all, recent: [], new: .ready(sheet))
        let pending = try XCTUnwrap(sheet.asks("Pricing")), memory = StartMemory(defaults: defaults)
        let key = memory.asking("one", on: "a", newFolder: pending)
        sheet.wait(for: pending)
        choice.start()

        sheet.forget() // the link came back: everything is asked anew
        XCTAssertTrue(sheet.isAnswered("Pricing"), "it is not asked again")
        XCTAssertFalse(choice.guess("Pricing", in: all, recent: [], new: .ready(sheet)))
        XCTAssertNil(sheet.folder("Shop"), "another name has another folder")
        let shop = try answered("Shop", "Shop", in: sheet)
        XCTAssertEqual(shop.folder("Shop")?.name, "Shop")
        XCTAssertEqual(shop.folder("Pricing")?.path, "/Users/me/sites/Pricing", "the name was typed again")

        XCTAssertEqual(memory.asking("one", on: "a", newFolder: pending), key, "the same start has the same key")
        let later = StartMemory(defaults: defaults)
        XCTAssertNil(later.newFolder(on: "b"))
        var opened = try offer()
        opened.wait(for: later.newFolder(on: "a"))
        XCTAssertEqual(opened.place.path, "/Users/me/sites")
        XCTAssertEqual(opened.folder("Pricing")?.use, .new(parent: "/Users/me/sites", name: "Pricing"))

        memory.answered(key, on: "a", newFolder: pending)
        XCTAssertNil(memory.newFolder(on: "a"))
        XCTAssertNotEqual(memory.asking("one", on: "a", newFolder: pending), key)
        opened.wait(for: nil)
        XCTAssertNil(opened.folder("Pricing"))
    }

    /// Catches New folder that is missing without a word, and "makes" for a folder that is there.
    func testAComputerWithoutAPlaceAndAFolderThatIsThere() throws {
        let off = ProjectNewFolder.Offer(try spot(#"{"parents":[],"why":"No project folder is set"}"#))
        XCTAssertEqual(off, .off("No project folder is set"))
        XCTAssertEqual(all.guess(name: "Pricing", recent: ["/Users/me/garden"], new: off)?.name, "garden", "as before")
        XCTAssertEqual(ProjectNewFolder.Offer(try spot(#"{"parents":[]}"#)), .none)
        var new = try offer()
        new.take(try spot(#"{"name":"left","path":"/Users/me/code/left","exists":true}"#), for: try XCTUnwrap(new.ask("left")))
        XCTAssertTrue(new.isUsed("left"))
        XCTAssertFalse(new.isUsed("other"))
        XCTAssertFalse(try answered("x", "x", in: new).isUsed("x"))
    }

    /// Catches a start that was refused and is tried again in the wrong folder.
    func testAfterAStart() throws {
        let new = try answered("Pricing", "Pricing", in: offer()), later = try answered("Pricing", "Pricing 2", in: offer())
        func started() -> ProjectFolders.Choice {
            var choice = ProjectFolders.Choice()
            _ = choice.guess("Pricing", in: all, recent: [], new: .ready(new))
            choice.start()
            return choice
        }
        var failed = started()
        XCTAssertFalse(failed.refused(folder: "/Users/me/code/Pricing", code: "start_failed"))
        XCTAssertEqual(failed.folder, ProjectFolders.Folder(path: "/Users/me/code/Pricing"), "it is there now")
        XCTAssertFalse(failed.guess("Pricing", in: all, recent: [], new: .ready(later)))

        var taken = started()
        XCTAssertTrue(taken.refused(folder: "/Users/me/code/Pricing", code: "folder_exists"))
        XCTAssertTrue(taken.guess("Pricing", in: all, recent: [], new: .ready(later)))
        XCTAssertEqual(taken.folder?.name, "Pricing 2")

        var picked = ProjectFolders.Choice()
        picked.pick(ProjectFolders.Folder(path: "/Users/me/garden"))
        XCTAssertFalse(picked.refused(folder: nil, code: "folder_taken"), "a folder that the owner chose stays")
        XCTAssertEqual(picked.folder?.name, "garden")
    }

    /// Catches a request that an older or the new Sheepdog reads in another way.
    func testWhatIsSent() throws {
        let start = ProjectStart(folder: "/Users/me/code/Garden 2", goal: "", name: "Garden", use: .new(parent: "/Users/me/code", name: "Garden 2"))
        XCTAssertEqual(start.body as NSDictionary, ["new_folder": ["parent": "/Users/me/code", "name": "Garden 2"], "name": "Garden"])
        let refusal = try XCTUnwrap(ProjectRefusal(data: Data(#"{"code":"folder_exists","error":"The name garden is taken now in ~/code.","fix":"Sheepdog proposes garden 2 instead.","folder":"/Users/me/code/garden"}"#.utf8), status: 409))
        XCTAssertEqual(refusal.folder, "/Users/me/code/garden")
        XCTAssertTrue(refusal.isAboutFolder)
    }
}
