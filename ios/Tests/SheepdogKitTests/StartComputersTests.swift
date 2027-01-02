import XCTest
@testable import SheepdogKit

/// The row "Computer" of New agent, New project and New factory project.
@MainActor
final class StartComputersTests: XCTestCase {
    private let now = Date(timeIntervalSince1970: 1_800_000_000)
    private var online: ComputerLink.State { .online(address: "a", since: now) }
    private let able = StartFacts(hasAnswered: true, hasProjects: true, version: "0.2.41", features: [AgentAction.feature])

    private func reason(_ link: ComputerLink.State, _ facts: StartFacts, _ sheet: StartSheet = .project) -> StartComputer.Reason? {
        StartComputer(id: "a", name: "Work Mac", link: link, facts: facts, sheet: sheet).reason
    }

    /// Catches a computer that is called offline in its first seconds, and one that can be used while it is not there.
    func testWhatTheLinkSays() {
        let short = ComputerLink.Outage(since: now, lastError: .transport), long = ComputerLink.Outage(since: now, lastError: .transport, long: true)
        XCTAssertNil(reason(online, able))
        XCTAssertNil(reason(.waiting(retryAt: now, attempt: 1, outage: short), able), "a short outage is no reason")
        XCTAssertNil(reason(.connecting(attempt: 1, outage: short), able))
        XCTAssertEqual(reason(.connecting(attempt: 9, outage: long), able), .offline)
        XCTAssertEqual(reason(.offline(retryAt: now, attempt: 9, outage: long), able), .offline)
        XCTAssertEqual(reason(.noNetwork, able), .noNetwork)
        XCTAssertEqual(reason(.untrustedAnswer(addresses: []), able), .notVerified)
        XCTAssertEqual(reason(.incompatible(message: ProtocolHandshake.daemonTooOldMessage), able), .update)
        XCTAssertEqual(reason(.incompatible(message: "Update the app"), able), .newerApp)
        XCTAssertEqual(reason(.connecting(attempt: 0, outage: nil), StartFacts()), .connecting)
        XCTAssertNil(reason(.idle, able), "what it said the last time")
    }

    /// Catches "update Sheepdog" on a computer that has the newest, or that has only not answered yet.
    func testWhatTheComputerSays() {
        func facts(_ version: String?, projects: Bool = false, features: [String]? = nil) -> StartFacts {
            StartFacts(hasAnswered: true, hasProjects: projects, version: version, features: features)
        }
        XCTAssertEqual(reason(online, facts("0.2.37")), .update)
        XCTAssertEqual(reason(online, facts("v0.1.99")), .update)
        for version in ["0.2.38", "0.3.0", "1.0.0", "dev", "0.2.37-3-gabc", nil] {
            XCTAssertEqual(reason(online, facts(version)), .restart, version ?? "none")
        }
        XCTAssertNil(reason(online, facts("0.2.37"), .agent), "nothing heard of its features is no reason")
        XCTAssertEqual(reason(online, facts("0.2.41", projects: true, features: []), .agent), .cannotStart)
        XCTAssertEqual(reason(online, facts("0.2.41", projects: true, features: []), .factory), .cannotStart)
        XCTAssertNil(reason(online, able, .agent))
    }

    func testEveryReasonHasWords() {
        let all: [StartComputer.Reason] = [.noNetwork, .offline, .update, .restart, .cannotStart, .newerApp, .notVerified, .scanAgain, .connecting]
        XCTAssertEqual(all.map(\.words), ["No network", "Offline", "Update Sheepdog there", "Restart Sheepdog there", "Can't start agents there",
                                          "Needs a newer app", "Not verified", "Scan again", "Connecting…"])
        XCTAssertEqual(Set(all.map { $0.title("Work Mac") }).count, all.count)
    }

    /// Catches a sheet that starts on another computer than the owner last used, or on one that is off.
    func testTheComputerASheetOpensWith() {
        let all = StartComputers([.init(id: "off", name: "Off", reason: .offline), .init(id: "a", name: "A"), .init(id: "b", name: "B")])
        XCTAssertEqual(all.first(lastStarted: "b", current: "a"), "b")
        XCTAssertEqual(all.first(lastStarted: nil, current: "b"), "b")
        XCTAssertEqual(all.first(lastStarted: "gone", current: "b"), "b", "one that is not paired any more")
        XCTAssertEqual(all.first(lastStarted: "off", current: "b"), "b")
        XCTAssertEqual(all.first(lastStarted: "off", current: "off"), "a")
        let none = StartComputers([.init(id: "x", name: "X", reason: .offline), .init(id: "y", name: "Y", reason: .update)])
        XCTAssertEqual(none.first(lastStarted: "x", current: "y"), "y", "none can be used: the current one, with its reason")
        XCTAssertNil(StartComputers([]).first(lastStarted: nil, current: nil))
        XCTAssertFalse(StartComputers([.init(id: "a", name: "A")]).hasRow)
        XCTAssertTrue(all.hasRow)
    }

    func testTheNoteUnderTheRow() {
        let off = StartComputer(id: "off", name: "Work Mac", reason: .offline), on = StartComputer(id: "a", name: "A")
        let both = StartComputers([off, on])
        XCTAssertNil(both.note(for: "a"))
        XCTAssertEqual(both.note(for: "off"), .init(title: "Work Mac is offline", text: "Your words stay. Wait, or choose another computer.", reason: .offline))
        XCTAssertEqual(both.note(for: "off", goesBack: true)?.text, "Your words stay. Wait, or go back and choose another.")
        XCTAssertEqual(StartComputers([off]).note(for: "off")?.text, "Your words stay.")
        XCTAssertEqual(StartComputers([off, .init(id: "b", name: "B", reason: .update)]).note(for: "off")?.text,
                       "None of your computers can be used now. Your words stay.")
        XCTAssertNil(StartComputers([.init(id: "c", name: "C", reason: .connecting), on]).note(for: "c")?.text)
    }

    /// Catches one sheet that changes the default of another, and a memory of a computer that was removed.
    func testWhatIsRemembered() throws {
        let name = "start-memory-\(UUID().uuidString)"
        let defaults = try XCTUnwrap(UserDefaults(suiteName: name))
        defer { defaults.removePersistentDomain(forName: name) }
        let memory = StartMemory(defaults: defaults)
        memory.started(.project, on: "a", folder: "/f/one/")
        memory.started(.project, on: "a", folder: "/f/two")
        memory.started(.agent, on: "b", folder: "/f/one")
        memory.started(.project, on: "a", folder: "/f/one")
        memory.said(able, by: "a")
        memory.said(StartFacts(features: ["x"]), by: "b")

        let later = StartMemory(defaults: defaults)
        XCTAssertEqual([later.last(.project), later.last(.agent), later.last(.factory)], ["a", "b", nil])
        XCTAssertEqual(later.folders(on: "a"), ["/f/one", "/f/two"])
        XCTAssertEqual(later.facts(of: "a"), able)
        XCTAssertNil(later.facts(of: "b"), "it has not answered")
        for number in 0 ..< 20 { later.started(.factory, on: "b", folder: "/g/\(number)") }
        XCTAssertEqual(later.folders(on: "b").count, StartMemory.folderLimit)

        later.forget(computer: "a")
        XCTAssertNil(later.last(.project))
        XCTAssertEqual(later.folders(on: "a"), [])
        XCTAssertNil(later.facts(of: "a"))
        XCTAssertEqual(later.last(.agent), "b")
    }

    /// Catches a feature that goes away while the app has only not read it again.
    func testNewFactsKeepWhatIsNotReadYet() {
        XCTAssertEqual(StartFacts().filled(from: able), able)
        XCTAssertEqual(StartFacts(hasAnswered: true, hasProjects: true, version: "0.2.41").filled(from: able), able)
        let newer = StartFacts(hasAnswered: true, hasProjects: true, version: "0.2.42")
        XCTAssertEqual(newer.filled(from: able), newer, "another version may have other features")
        XCTAssertEqual(able.filled(from: nil), able)
    }

    /// Catches a path of one computer in the words for another.
    func testFilesOfAnotherComputerLeaveTheWords() {
        XCTAssertEqual(Attachments.withoutNewUploads("Look at /var/x/attachments/new/ab/photo.png and /src/a.txt"), "Look at and /src/a.txt")
        XCTAssertEqual(Attachments.withoutNewUploads("Nothing here"), "Nothing here")
    }
}
