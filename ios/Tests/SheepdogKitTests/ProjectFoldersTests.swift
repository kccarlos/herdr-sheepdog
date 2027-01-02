import XCTest
@testable import SheepdogKit

/// The folders of New project: which are free, who uses the others, and which one is chosen for the owner.
final class ProjectFoldersTests: XCTestCase {
    private func folders(projects: [ProjectHead] = [], factory: [(String, FactoryProjectState)] = []) throws -> ProjectFolders {
        let json = #"""
        {"spaces":[
          {"id":"w1","name":"garden","path":"/Users/me/garden/","git":true,"worktree":false,"shells":[],"commands":[],
           "agents":[{"pane_id":"w1:p1","alias":"garden","name":"Garden","kind":"claude","state":"working"}]},
          {"id":"w2","name":"pricing-page","path":"/Users/me/code/pricing-page","git":true,"worktree":false,"agents":[],"shells":[],"commands":[]},
          {"id":"w3","name":"fix","path":"/Users/me/wt/fix","git":true,"worktree":true,"agents":[],"shells":[],"commands":[]}
        ],"folders":[
          {"name":"photos","path":"/Users/me/photos","git":true},
          {"name":"garden","path":"/Users/me/garden","git":true},
          {"name":"notes","path":"/Users/me/notes","git":false}
        ],"kinds":[],"worktrees":true,"needs_access":[]}
        """#
        let heads = try factory.map { path, state in
            try DaemonClient.decoder.decode(FactoryProjectHead.self, from: JSONSerialization.data(withJSONObject: [
                "id": path, "name": "f", "goal": "g", "state": state.rawValue, "counts": [String: Int](), "folder": path,
            ] as [String: Any]))
        }
        return ProjectFolders(spaces: try DaemonClient.decoder.decode(SpacesView.self, from: Data(json.utf8)), projects: projects, factory: heads)
    }

    /// Catches a second project in the folder of a first, and a folder that is free again but stays taken.
    func testAFolderOfAnotherProjectIsTaken() throws {
        let all = try folders(projects: [ProjectHead(id: "a", name: "Notes", folder: "/Users/me/notes/"),
                                         ProjectHead(id: "b", name: "Old", folder: "/Users/me/photos", archived: true)],
                              factory: [("/Users/me/code/pricing-page", .running), ("/Users/me/garden", .finished)])
        XCTAssertEqual(all.free.map(\.name), ["photos", "garden"], "free ones first; a worktree is no place for a project")
        XCTAssertEqual(all.taken.map(\.name), ["pricing-page", "notes"])
        XCTAssertEqual(all.taken.map(\.detail), ["A factory project runs here", "Notes works here"])
        XCTAssertEqual(all.free.map(\.detail), ["~/photos", "~/garden · Garden works here"])
        XCTAssertEqual(all.folder("/Users/me/notes/")?.isTaken, true)
        XCTAssertNil(all.folder("/Users/me/elsewhere"))
    }

    /// Catches a guess that puts a project where somebody works.
    func testTheGuessIsAFreeFolder() throws {
        let all = try folders(projects: [ProjectHead(id: "a", name: "Notes", folder: "/Users/me/notes")])
        XCTAssertEqual(all.guess(name: "Pricing page", recent: ["/Users/me/photos"])?.name, "pricing-page", "the one with its name")
        XCTAssertEqual(all.guess(name: "Other", recent: ["/Users/me/notes", "/gone", "/Users/me/photos"])?.name, "photos", "else the last one that is free")
        XCTAssertEqual(all.guess(name: "Garden", recent: [])?.name, nil, "an agent works there")
        XCTAssertNil(all.guess(name: "", recent: []))
    }

    func testAPathIsShownFromTheHomeFolder() {
        XCTAssertEqual(ProjectFolders.display("/Users/me/code/garden"), "~/code/garden")
        XCTAssertEqual(ProjectFolders.display("/home/orch"), "~")
        XCTAssertEqual(ProjectFolders.display("/Volumes/work"), "/Volumes/work")
        XCTAssertEqual(ProjectFolders.display("~/code"), "~/code")
    }
}
