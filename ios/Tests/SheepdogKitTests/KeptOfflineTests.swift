import XCTest
@testable import SheepdogKit

/// What the phone keeps to read without a connection: chats (`AgentChatCache`), lists (`FlockCache`), and
/// the line that says so (`OfflineLine`).
final class KeptOfflineTests: XCTestCase {
    private var directory: URL!
    private let now = Date(timeIntervalSince1970: 1_800_000_000)

    override func setUp() {
        super.setUp()
        directory = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString, isDirectory: true)
    }

    override func tearDown() {
        try? FileManager.default.removeItem(at: directory)
        super.tearDown()
    }

    private func item(_ line: Int64, _ text: String? = nil) -> AgentChatItem {
        AgentChatItem(id: "i\(line)", line: line, kind: .assistant, at: now, text: text ?? "line \(line)", images: [.init(ref: "r", name: "a.png")])
    }

    private func place(_ pane: String = "w1:p1", _ computer: String = "work", firstSeen: Double = 1.123456789) -> OutboxPlace {
        OutboxPlace(computer: computer, paneID: pane, firstSeen: Date(timeIntervalSinceReferenceDate: firstSeen))
    }

    private func files() -> Int {
        (FileManager.default.enumerator(at: directory, includingPropertiesForKeys: nil)?.allObjects as? [URL])?.filter { $0.pathExtension == "json" }.count ?? 0
    }

    // MARK: - Chats

    /// Catches a chat that does not read back (a date in the wrong form), and pictures or too much kept.
    func testAChatComesBackWithoutPicturesAndNotTooLong() throws {
        let cache = AgentChatCache(directory: directory, now: { [now] in now })
        cache.save(KeptChat(place: place(), asOf: now, items: (1 ... 130).map { item($0) }))
        let kept = try XCTUnwrap(cache.load(place()))
        XCTAssertEqual(kept.items.map(\.line), Array(31 ... 130))
        XCTAssertEqual(kept.items[0].images, [])
        XCTAssertEqual(kept.items[0].at, now)
        XCTAssertEqual(kept.asOf, now)
    }

    /// Catches the chat of an earlier agent shown for the one in its pane now.
    func testALaterAgentInThePaneHasNoChatYet() {
        let cache = AgentChatCache(directory: directory, now: { [now] in now })
        cache.save(KeptChat(place: place(), asOf: now, items: [item(1)]))
        XCTAssertNil(cache.load(place(firstSeen: 2)))
        XCTAssertNil(cache.load(place("w1:p2")))
        XCTAssertNil(cache.load(place("w1:p1", "home")))
        XCTAssertNotNil(cache.load(place()))
    }

    func testAChatGoesAfterFourteenDays() {
        let cache = AgentChatCache(directory: directory, now: { [now] in now })
        cache.save(KeptChat(place: place(), asOf: now, items: [item(1)]))
        cache.flush()
        let day: TimeInterval = 24 * 60 * 60
        XCTAssertNotNil(AgentChatCache(directory: directory, now: { [now] in now + 13 * day }).load(place()))
        XCTAssertNil(AgentChatCache(directory: directory, now: { [now] in now + 14 * day }).load(place()))
    }

    /// Catches private words that stay on the phone because nothing new was written.
    func testOldFilesGoAtTheStart() {
        let cache = AgentChatCache(directory: directory)
        cache.save(KeptChat(place: place(), asOf: Date(), items: [item(1)]))
        cache.flush()
        let later = AgentChatCache(directory: directory, now: { Date() + 15 * 24 * 60 * 60 })
        later.clean()
        later.flush()
        XCTAssertEqual(files(), 0)
    }

    func testTwentyAgentsAreKeptAndARemovedComputerLeavesNothing() {
        let cache = AgentChatCache(directory: directory)
        for n in 1 ... 23 { cache.save(KeptChat(place: place("p\(n)"), asOf: Date(), items: [item(1)])) }
        cache.flush()
        XCTAssertEqual(files(), 20)
        cache.save(KeptChat(place: place("p1", "home"), asOf: Date(), items: [item(1)]))
        // Right after a save: what is being written must not come back.
        cache.forget(computer: "home")
        cache.forget(computer: "work")
        cache.flush()
        XCTAssertEqual(files(), 0)
    }

    // MARK: - Lists

    /// Catches a rounded `first_seen`: the chat and the waiting messages of the agent would be another's.
    func testAListKeepsWhoItsAgentsAre() throws {
        let json = #"{"pane_id":"p1","alias":"payments","kind":"claude","state":"working","first_seen":"2026-10-21T09:00:00.123456789Z","current_task":"Add retries"}"#
        let agent = try DaemonClient.decoder.decode(Agent.self, from: Data(json.utf8))
        let cache = FlockCache(directory: directory, now: { [now] in now })
        cache.save(KeptFlock(asOf: now, agents: [agent]), computer: "work")
        let kept = try XCTUnwrap(cache.load("work"))
        XCTAssertEqual(kept.agents.map { OutboxPlace(computer: "work", agent: $0) }, [OutboxPlace(computer: "work", agent: agent)])
        XCTAssertEqual(kept.agents[0].cardLine, "Add retries")
        XCTAssertEqual(kept.asOf, now)
        cache.forget(computer: "work")
        XCTAssertNil(cache.load("work"))
        cache.flush()
        XCTAssertEqual(files(), 0)
    }

    /// The time shown after a start without network is that of the last answer, also of one without news.
    @MainActor
    func testTheTimeOfTheLastAnswerIsKept() async {
        let cache = FlockCache(directory: directory, now: { [now] in now })
        let flocks = KeptFlocks(cache: cache)
        let agents = [Agent(paneID: "p1", alias: "payments", state: .working)]
        flocks.answered("work", agents: agents, at: now)
        flocks.answered("work", agents: agents + [Agent(paneID: "p2", alias: "api", state: .working)], at: now + 30)
        XCTAssertEqual(KeptFlocks(cache: cache).flock("work")?.asOf, now, "not written every time")
        XCTAssertEqual(flocks.flock("work")?.asOf, now + 30)
        flocks.flush()
        XCTAssertEqual(KeptFlocks(cache: cache).flock("work")?.asOf, now + 30)
        flocks.forget(computer: "work")
        XCTAssertNil(flocks.flock("work"))
        XCTAssertNil(KeptFlocks(cache: cache).flock("work"))
    }

    // MARK: - From kept to live

    private func page(_ lines: ClosedRange<Int64>, more: Bool = true) -> AgentChatPage {
        AgentChatPage(rev: "r1", items: lines.map { item($0) }, more: more)
    }

    /// Catches the line being read that goes when the computer answers with a shorter page.
    func testAReaderFurtherUpKeepsTheLinesOverTheFirstPage() {
        var log = AgentChatLog()
        log.restore((1 ... 100).map { item($0) })
        XCTAssertFalse(log.isLoaded)
        XCTAssertEqual(log.nextAsk, .newest)
        var up = log
        up.apply(page(61 ... 110), to: .newest, keepsAbove: true)
        XCTAssertEqual(up.items.map(\.line), Array(1 ... 110))
        XCTAssertFalse(up.isKept)
        log.apply(page(61 ... 110), to: .newest)
        XCTAssertEqual(log.items.map(\.line), Array(61 ... 110), "at the end, only what is live")
    }

    /// Catches two conversations put together, or a hole between them that nobody sees.
    func testAnotherConversationTakesTheWholePlace() {
        var log = AgentChatLog()
        log.restore((1 ... 30).map { item($0) })
        var gap = log
        gap.apply(page(61 ... 110), to: .newest, keepsAbove: true)
        XCTAssertEqual(gap.items.map(\.line), Array(61 ... 110))
        log.apply(AgentChatPage(rev: "r2", items: [item(5, "another one")]), to: .newest, keepsAbove: true)
        XCTAssertEqual(log.items.map(\.text), ["another one"])
    }

    // MARK: - The line

    private func link(_ change: (inout LinkDriver) -> Void) -> ComputerLink {
        var driver = LinkDriver()
        driver.online()
        change(&driver)
        return driver.link
    }

    private var utc: Calendar {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = TimeZone(identifier: "UTC")!
        return calendar
    }

    func testTheLineForEachStateOfTheLink() {
        let asOf = now - 60
        func line(_ link: ComputerLink) -> OfflineLine? { OfflineLine(link, name: "Work Mac") }
        func text(_ link: ComputerLink, _ asOf: Date?) -> String? { line(link)?.text(asOf: asOf, now: now, calendar: utc) }
        let time = OfflineLine.time(asOf, now: now, calendar: utc)
        XCTAssertNil(line(link { _ in }))

        let offline = link { $0.send(.requestFailed(.transport)); $0.fail("lan:7777"); $0.advance(31); $0.fire(.quiet); }
        XCTAssertEqual(text(offline, asOf), "Offline · as of \(time)")
        XCTAssertEqual(line(offline)?.actions, [.tryNow])
        XCTAssertEqual(text(offline, nil), "Offline")

        let noNetwork = link { $0.send(.pathChanged(NetworkPath(satisfied: false))) }
        XCTAssertEqual(text(noNetwork, asOf), "This phone is offline · as of \(time)")
        XCTAssertEqual(line(noNetwork)?.actions, [])

        let old = link { $0.send(.requestFailed(.incompatible("Update the app."))) }
        XCTAssertEqual(text(old, asOf), "Update the app.")
        XCTAssertEqual(OutboxSituation.Link(old), .shut)

        var refused = LinkDriver()
        refused.send(.demandChanged(refused.link.demand))
        refused.fail("lan:7777", .unauthorized(.revoked))
        XCTAssertEqual(line(refused.link)?.hidesKept, true)
        XCTAssertEqual(line(refused.link)?.actions, [.scan])

        var untrusted = LinkDriver()
        untrusted.send(.demandChanged(untrusted.link.demand))
        untrusted.fail("lan:7777", .tlsUntrusted)
        XCTAssertEqual(text(untrusted.link, asOf), "Something on this network answered instead of Work Mac, so Sheepdog didn't connect.")
        XCTAssertEqual(line(untrusted.link)?.hidesKept, false)
    }

    /// The first 30 s belong to the title ("Reconnecting…"); a message written then waits already.
    func testInTheFirstSecondsThereIsNoLineAndAMessageWaits() {
        let waiting = link { $0.send(.requestFailed(.transport)); $0.fail("lan:7777") }
        XCTAssertNil(OfflineLine(waiting, name: nil))
        XCTAssertTrue(OfflineLine.isReconnecting(waiting))
        XCTAssertEqual(OutboxSituation.Link(waiting), .away)
    }

    func testAnotherDayNamesTheDay() {
        let locale = Locale(identifier: "en_GB")
        let at = now + 6.5 * 60 * 60
        XCTAssertEqual(OfflineLine.time(at, now: at + 60, calendar: utc, locale: locale), "14:30")
        let other = OfflineLine.time(at, now: at + 86_400, calendar: utc, locale: locale)
        XCTAssertTrue(other.contains("15 Jan") && other.contains("14:30"), other)
    }
}
