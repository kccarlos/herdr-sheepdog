import Foundation
import XCTest
@testable import SheepdogKit

/// What the several-computers UI says about a computer, and how another
/// computer's questions are labelled, routed and ordered.
final class ComputersTests: XCTestCase {
    private var utc: Calendar {
        var c = Calendar(identifier: .gregorian)
        c.timeZone = TimeZone(identifier: "UTC")!
        return c
    }

    private func agent(_ alias: String, _ state: Agent.State) -> Agent {
        Agent(paneID: "p-\(alias)", alias: alias, state: state)
    }

    /// The current computer's row reads its link, the same truth as the
    /// chip: a blip inside the quiet period is "connecting", past it the
    /// computer is offline since it last answered.
    func testTheCurrentComputerFollowsItsLink() {
        var d = LinkDriver()
        XCTAssertEqual(Reachability(d.link), .connecting, "idle")
        d.online()
        XCTAssertEqual(Reachability(d.link), .online)
        let seen = d.now
        d.advance(1)
        d.send(.channelLost(.events, .transport))
        d.fail("lan:7777")
        XCTAssertEqual(Reachability(d.link), .connecting, "a blip")
        d.advance(31)
        d.fire(.quiet)
        XCTAssertEqual(Reachability(d.link), .offline(since: seen))
        d.send(.retryTapped)
        XCTAssertEqual(Reachability(d.link), .offline(since: seen), "a retry past the quiet period stays offline")
        d.succeed("lan:7777")
        XCTAssertEqual(Reachability(d.link), .online)
    }

    func testTheSummaryLine() {
        let now = ISO8601DateFormatter().date(from: "2026-10-23T12:00:00Z")!
        var c = ComputerSnapshot(id: "h", name: "Home Mac", isCurrent: false, reachability: .online,
                                 agents: [agent("a", .working), agent("b", .blocked), agent("c", .working), agent("d", .idle), agent("e", .exited)])
        XCTAssertEqual(c.summary(now: now, calendar: utc), "4 agents · 1 waiting")
        c.agents = [agent("a", .working)]
        XCTAssertEqual(c.summary(now: now, calendar: utc), "1 agent")
        c.agents = []
        XCTAssertEqual(c.summary(now: now, calendar: utc), "No agents")
        c.reachability = .connecting
        XCTAssertEqual(c.summary(now: now, calendar: utc), "Connecting…")
        c.reachability = .offline(since: ISO8601DateFormatter().date(from: "2026-10-23T09:12:00Z"))
        XCTAssertEqual(c.summary(now: now, calendar: utc), "Offline since 9:12")
        c.reachability = .offline(since: nil)
        XCTAssertEqual(c.summary(now: now, calendar: utc), "Offline")
        XCTAssertNil(c.updateMessage)
    }

    /// A computer that is too old says so instead of "Offline".
    func testATooOldComputerIsNotCalledOffline() {
        var d = LinkDriver()
        d.online()
        d.send(.requestFailed(.incompatible("Update it.")))
        let c = ComputerSnapshot(id: "h", name: "Home Mac", isCurrent: false, reachability: Reachability(d.link))
        XCTAssertEqual(c.summary(), "Update needed")
        XCTAssertEqual(c.updateMessage, "Update it.")
        XCTAssertFalse(c.canTalkTo)
    }

    /// UI reach pass A: the header names the computer with one computer
    /// too (plain text then, not a fold button), marks only the voice
    /// computer, greys that mark when the voice cannot be there (offline)
    /// or the session ended, keeps every summary, and offers Show screen
    /// only for a saved `.mac` outside the demo. Catches a header that
    /// hides with one computer, a "Voice is here" line replacing the
    /// summary, an accent mark while the voice is gone, and Show screen
    /// for Linux, an unprobed computer or the demo.
    func testTheComputerHeader() {
        let now = ISO8601DateFormatter().date(from: "2026-10-23T12:00:00Z")!
        let nine = ISO8601DateFormatter().date(from: "2026-10-23T09:12:00Z")!
        let agents = [agent("a", .working), agent("b", .blocked)]
        let work = ComputerSnapshot(id: "w", name: "Work Mac", isCurrent: true, reachability: .online, agents: agents)
        let home = ComputerSnapshot(id: "h", name: "Home Mac", isCurrent: false, reachability: .online, agents: agents)
        func header(_ s: ComputerSnapshot, running: Bool = true, count: Int = 2, screen: ScreenSharingResult? = .mac, demo: Bool = false) -> ComputerHeader {
            ComputerHeader(s, voiceRunning: running, computerCount: count, screenSharing: screen, isDemo: demo, now: now, calendar: utc)
        }

        let one = header(work, count: 1)
        XCTAssertEqual(one.name, "Work Mac")
        XCTAssertFalse(one.foldable, "one computer: nothing to fold")
        XCTAssertEqual(one.voice, .here)
        XCTAssertEqual(one.summary, "2 agents · 1 waiting", "the voice computer keeps its summary")
        XCTAssertEqual(one.accessibilityLabel, "Work Mac, voice is here, 2 agents, 1 waiting")
        XCTAssertTrue(header(work).foldable)

        XCTAssertEqual(header(home).voice, .none)
        XCTAssertEqual(header(home).accessibilityLabel, "Home Mac, 2 agents, 1 waiting")

        XCTAssertEqual(header(work, running: false).voice, .idle)
        XCTAssertEqual(header(work, running: false).accessibilityLabel, "Work Mac, voice is here, ended, 2 agents, 1 waiting")
        var offline = work
        offline.reachability = .offline(since: nine)
        XCTAssertEqual(header(offline).voice, .idle, "the voice cannot reach an offline computer")
        XCTAssertEqual(header(offline).accessibilityLabel, "Work Mac, voice is here, offline since 9:12")
        XCTAssertTrue(header(offline).showsScreen, "Screen Sharing may answer while sheepdog is down")

        XCTAssertTrue(header(home).showsScreen)
        for screen: ScreenSharingResult? in [nil, .otherServer, .notFound, .unreachable, .localNetworkDenied] {
            XCTAssertFalse(header(home, screen: screen).showsScreen, "\(String(describing: screen))")
        }
        let demo = header(work, count: 1, demo: true)
        XCTAssertEqual(demo.name, "Demo Mac")
        XCTAssertFalse(demo.showsScreen, "the demo has no screen to show")
    }

    /// With one computer the fold state is ignored: `collapsedComputers`
    /// may still hold a fold from when two were paired, and with no
    /// chevron it could never be undone. Catches a lone computer whose
    /// agents stay hidden.
    func testOneComputerIgnoresAnOldFold() {
        XCTAssertTrue(ComputerHeader.isExpanded("w", collapsed: ["w"], computerCount: 1))
        XCTAssertFalse(ComputerHeader.isExpanded("w", collapsed: ["w"], computerCount: 2))
        XCTAssertTrue(ComputerHeader.isExpanded("h", collapsed: ["w"], computerCount: 2))
    }

    // ScreenEntry lives in SheepdogKit/Screen, which the Mac kit excludes.
    #if os(iOS)
    /// The header probes Screen Sharing on connect only over a local
    /// address, which proves the Local Network prompt was answered; a
    /// tailnet (100.64/10, Tailscale's fd7a::/48) or a name that is not
    /// `.local` waits for the Settings page. Catches a probe that would
    /// raise the Local Network prompt or reach over a tailnet unasked.
    func testProbeOnConnectOnlyOverALocalAddress() {
        for local in ["192.168.1.20:7777", "10.0.0.5:7777", "172.16.4.1:7777", "172.31.255.1:7777", "169.254.3.3:7777",
                      "[fe80::1]:7777", "studio.local:7777", "Studio.LOCAL.:7777"] {
            XCTAssertTrue(ScreenEntry.probesOnConnect(address: local), local)
        }
        for other in [nil, "100.101.1.1:7777", "100.64.0.1:7777", "[fd7a:115c:a1e0::1]:7777", "172.32.0.1:7777",
                      "mac.tailnet.ts.net:7777", "relay.example.com:443", "127.0.0.1:7777", "8.8.8.8:7777"] {
            XCTAssertFalse(ScreenEntry.probesOnConnect(address: other), other ?? "nil")
        }
        XCTAssertFalse(ScreenEntry.probesOnConnect(address: "10.0.0.1.nip.io:7777"), "a name that starts like an address")
        let lan = "192.168.1.20:7777"
        XCTAssertEqual(ScreenEntry.probeOnConnect(onlineAddress: lan, saved: .otherServer, isDemo: false), lan, "nothing found yet")
        XCTAssertNil(ScreenEntry.probeOnConnect(onlineAddress: nil, saved: nil, isDemo: false), "not before it answers")
        XCTAssertNil(ScreenEntry.probeOnConnect(onlineAddress: "100.101.1.1:7777", saved: nil, isDemo: false), "it answers over the tailnet")
        XCTAssertNil(ScreenEntry.probeOnConnect(onlineAddress: lan, saved: .mac, isDemo: false), "a Mac already found")
        XCTAssertNil(ScreenEntry.probeOnConnect(onlineAddress: lan, saved: nil, isDemo: true), "never in the demo")
    }
    #endif

    func testARemoteQuestionIsLabelledAndRoutedToItsComputer() {
        let q = PendingAction(id: "pa-3", paneID: "h1:p1", kind: "answer_prompt", options: [PendingOption(index: 1, label: "Yes")], agent: "writer")
        let remote = RemoteQuestion(computerID: "home", computerName: "Home Mac", place: "blog", pending: q)
        XCTAssertEqual(remote.label, "Home Mac · blog")
        XCTAssertNotEqual(remote.namespaced.id, "pa-3", "never the same id as the current computer's pa-3")
        let parsed = RemoteQuestion.parse(remote.namespaced.id)
        XCTAssertEqual(parsed?.computer, "home")
        XCTAssertEqual(parsed?.question, "pa-3")
        XCTAssertNil(RemoteQuestion.parse("pa-3"), "the current computer's")
        XCTAssertEqual(RemoteQuestion(computerID: "h", computerName: "Home Mac", place: "", pending: q).label, "Home Mac")
    }

    func testOtherComputersQuestionsGoByAgeAcrossComputers() {
        func r(_ id: String, _ computer: String, _ time: String?) -> RemoteQuestion {
            RemoteQuestion(computerID: computer, computerName: computer, place: "",
                           pending: PendingAction(id: id, paneID: id, kind: "answer_prompt", createdAt: time.flatMap { ISO8601DateFormatter().date(from: $0) }))
        }
        let list = [r("h2", "home", "2026-10-23T09:10:00Z"), r("h1", "home", "2026-10-23T09:00:00Z"),
                    r("s1", "studio", "2026-10-23T09:05:00Z"), r("x", "studio", nil)]
        XCTAssertEqual(QuestionOrder.others(list).map(\.pending.id), ["h1", "s1", "h2", "x"])
    }

    func testTheQuestionsTimeIsDecoded() throws {
        let json = #"{"id":"q","pane_id":"p","kind":"answer_prompt","created_at":"2026-10-23T09:00:00.123456789Z"}"#
        let q = try DaemonClient.decoder.decode(PendingAction.self, from: Data(json.utf8))
        XCTAssertNotNil(q.createdAt)
    }
}
