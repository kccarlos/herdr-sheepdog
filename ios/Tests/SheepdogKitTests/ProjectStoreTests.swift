import XCTest
@testable import SheepdogKit

/// A computer with projects: what it answers is set by the test, and what it is asked is written down.
private final class FakeProjects: ComputerRequests, ProjectRequests, @unchecked Sendable {
    private let lock = NSLock()
    private var _heads: [ProjectHead]?
    private var _detail: ProjectDetail
    private var _archived: [ProjectHead] = []
    private var _failure: Error?
    private var _asked: [String] = []
    private var _holds = false
    private var held: [CheckedContinuation<Void, Never>] = []
    private var stream: AsyncThrowingStream<SSEParser.Output, Error>.Continuation?

    init(_ detail: ProjectDetail) {
        _detail = detail
        _heads = [detail.head]
    }

    var heads: [ProjectHead]? { get { lock.withLock { _heads } } set { lock.withLock { _heads = newValue } } }
    var detail: ProjectDetail { get { lock.withLock { _detail } } set { lock.withLock { _detail = newValue } } }
    var archived: [ProjectHead] { get { lock.withLock { _archived } } set { lock.withLock { _archived = newValue } } }
    var failure: Error? { get { lock.withLock { _failure } } set { lock.withLock { _failure = newValue } } }
    var asked: [String] { lock.withLock { _asked } }
    var isStreaming: Bool { lock.withLock { stream != nil } }
    /// Reads of a project wait for `letGo`.
    var holdsReads: Bool { get { lock.withLock { _holds } } set { lock.withLock { _holds = newValue } } }
    var waitingReads: Int { lock.withLock { held.count } }

    func letGo() {
        let waiting = lock.withLock { defer { held = [] }; return held }
        for one in waiting { one.resume() }
    }

    func count(_ what: String) -> Int { asked.filter { $0 == what }.count }

    private func note(_ what: String) throws {
        try lock.withLock {
            _asked.append(what)
            if let _failure { throw _failure }
        }
    }

    func state() async throws -> DaemonState {
        DaemonState(agents: [], voice: .init(mode: "off", status: "idle"), projects: heads)
    }

    func projects() async throws -> ProjectList {
        try note("list")
        return ProjectList(projects: heads ?? [], archived: archived)
    }

    func project(_ id: String) async throws -> ProjectDetail {
        try note("read \(id)")
        let answer = detail
        if holdsReads {
            await withCheckedContinuation { next in lock.withLock { held.append(next) } }
        }
        return answer
    }

    func startProject(_ start: ProjectStart) async throws -> ProjectHead {
        try note("start \(start.folder)")
        return ProjectHead(id: "new", name: "New")
    }

    func say(project id: String, text: String) async throws -> ProjectSaid {
        try note("say \(text) \(DaemonClient.idempotencyKey ?? "without a key")")
        return ProjectSaid()
    }

    func act(project id: String, _ act: ProjectAct) async throws -> ProjectDetail {
        if case let .opened(ready) = act { try note("opened \(Int(ready.timeIntervalSince1970))") } else { try note(act.key) }
        return detail
    }

    func answerPending(id: String, option: Int) async throws -> String { "" }
    func answerPending(id: String, options: [Int]) async throws -> String { "" }
    func answerPending(id: String, text: String) async throws -> String { "" }

    func events(since: UInt64, onOpen: (@Sendable () -> Void)?) -> AsyncThrowingStream<SSEParser.Output, Error> {
        AsyncThrowingStream { next in
            lock.withLock { stream = next }
            onOpen?()
        }
    }

    func push(_ type: String, _ payload: [String: JSONValue]) {
        _ = lock.withLock { stream }?.yield(.event(DaemonEvent(seq: 1, source: "test", type: type, payload: payload)))
    }

    func invalidate() {}
}

/// One computer's projects on a scripted computer and a clock that the test moves.
@MainActor
final class ProjectStoreTests: XCTestCase {
    private var clock: ManualLinkClock!
    private var daemon: FakeProjects!
    private var model: ComputerModel!
    private var store: ProjectStore { model.projects }

    override func setUp() async throws {
        clock = ManualLinkClock()
        daemon = FakeProjects(ProjectDetail(head: ProjectHead(id: "p", name: "Garden site", line: "The lead is working")))
        let daemon = daemon!
        model = ComputerModel(id: "home", name: "Home Mac", addresses: ["home"], certExpires: nil,
                              connection: ComputerConnection(computerID: "home", address: "home", makeRequests: { _ in daemon }),
                              scheduler: clock, demand: LinkDemand(isCurrent: false), random: LinkRandom(seed: 7))
    }

    override func tearDown() async throws {
        daemon.holdsReads = false
        daemon.letGo()
        model.stop()
    }

    private func online() async {
        model.start()
        await eventually("online with a stream") { model.link.isUsable && daemon.isStreaming }
    }

    /// Catches the start of a second sheet that joins the one of a closed sheet, and opens its project.
    func testTwoSheetsStartTwoProjects() async throws {
        await online()
        async let first = store.start(ProjectStart(folder: "/a", goal: ""), key: "1")
        async let second = store.start(ProjectStart(folder: "/b", goal: ""), key: "2")
        _ = try await (first, second)
        XCTAssertEqual([daemon.count("start /a"), daemon.count("start /b")], [1, 1])
    }

    /// Catches a Projects section on a computer whose Sheepdog has none, and projects that stay after it lost them.
    func testWithoutTheFeatureThereIsNothing() async {
        daemon.heads = nil
        await online()
        XCTAssertFalse(store.isOffered)
        daemon.heads = [ProjectHead(id: "p", name: "Garden site")]
        await model.refresh()
        XCTAssertTrue(store.isOffered)
        XCTAssertEqual(store.heads.map(\.id), ["p"])
        daemon.heads = nil
        await model.refresh()
        XCTAssertFalse(store.isOffered)
        XCTAssertEqual(store.heads, [])
    }

    /// Catches a New project sheet that calls a computer too old, or able, that has not said anything.
    func testTheComputerSaysWhatItCanStart() async {
        XCTAssertEqual(model.facts, StartFacts())
        var told: [StartFacts] = []
        model.onFacts = { told.append($0) }
        await online()
        XCTAssertTrue(model.facts.hasAnswered && model.facts.hasProjects)
        XCTAssertFalse(model.facts.offers(Projects.optionalGoalFeature))
        model.features = [Projects.optionalGoalFeature]
        XCTAssertTrue(model.facts.offers(Projects.optionalGoalFeature))
        XCTAssertEqual(told.last, model.facts)
        let count = told.count
        await model.refresh()
        XCTAssertEqual(told.count, count, "the same answer tells nothing")
        daemon.heads = nil
        await model.refresh()
        XCTAssertFalse(model.facts.hasProjects)
        XCTAssertTrue(model.facts.offers(Projects.optionalGoalFeature), "its features stay known")
    }

    /// Catches a page that stays as it was opened, and one that reads the project again for every event.
    func testAnOpenProjectFollowsItsEventsOnceASecond() async {
        await online()
        let page = Task { await store.follow("p") }
        defer { page.cancel() }
        await eventually("read") { store.details["p"] != nil }
        daemon.detail.head.line = "2 working"
        for _ in 0 ..< 5 { daemon.push("project.changed", ["project": .string("p")]) }
        daemon.push("project.changed", ["project": .string("other")])
        await settle()
        clock.advance(0.5)
        await settle()
        XCTAssertEqual(daemon.count("read p"), 1)
        clock.advance(0.5)
        await eventually("read again") { store.details["p"]?.head.line == "2 working" }
        XCTAssertEqual(daemon.count("read p"), 2)
        XCTAssertEqual(daemon.count("read other"), 0)
        XCTAssertEqual(store.heads.first?.line, "2 working", "the list and the page say the same")
    }

    /// Catches an answer that is undone for a moment by a read that began before it.
    func testAnOlderReadDoesNotUndoAnAct() async throws {
        await online()
        daemon.holdsReads = true
        let page = Task { await store.follow("p") }
        defer { page.cancel() }
        await eventually("a read is out") { daemon.waitingReads == 1 }
        daemon.detail.goal = "Answered"
        try await store.act("p", .choose(1, option: 0))
        daemon.letGo()
        await settle()
        XCTAssertEqual(store.details["p"]?.goal, "Answered")
    }

    func testArchivingMovesItAndUndoBringsItBack() async throws {
        await online()
        daemon.detail.head.archived = true
        daemon.heads = []
        try await store.act("p", .archive(true))
        XCTAssertEqual(store.heads.map(\.id), [])
        XCTAssertEqual(store.archived.map(\.id), ["p"])
        daemon.detail.head.archived = false
        daemon.heads = [daemon.detail.head]
        try await store.act("p", .archive(false))
        XCTAssertEqual(store.heads.map(\.id), ["p"])
        XCTAssertEqual(store.archived, [])
    }

    /// Catches a refusal that shows a code, or takes the computer for one that is out of reach.
    func testARefusalSaysWhatToDo() async throws {
        await online()
        daemon.failure = ProjectRefusal(status: 409, code: "lead_gone", message: "The lead is not running.", fix: "Open it again or start a fresh one.")
        do {
            _ = try await store.say("p", "Hello", key: "k")
            XCTFail("it was refused")
        } catch {
            XCTAssertEqual(store.words(error), "The lead is not running. Open it again or start a fresh one.")
        }
        XCTAssertTrue(model.link.isUsable)
        XCTAssertEqual(store.words(ProjectRefusal(status: 403, code: "proof_required", message: "proof_required")),
                       "Home Mac no longer knows this device. Pair it again in Settings ▸ Home Mac, then try again.")
    }

    /// Catches Try again with a new key after a reply that was lost: the computer took the words, and the
    /// lead gets them twice.
    func testWordsWithoutAnAnswerAreTriedAgainWithTheSameKey() async throws {
        await online()
        var outbox = ProjectOutbox()
        let key = outbox.key(for: "Hello")
        daemon.failure = DaemonError.timedOut(endpoint: "home")
        do {
            _ = try await store.say("p", "Hello", key: key)
            XCTFail("there was no answer")
        } catch {
            outbox.failed(1, "Hello", key: key, after: 0, error: error, why: store.words(error))
        }
        daemon.failure = nil
        let words = try XCTUnwrap(outbox.unsent.first)
        _ = try await store.say("p", words.text, key: outbox.again(words))
        XCTAssertEqual(Set(daemon.asked.filter { $0.hasPrefix("say") }), ["say Hello \(key)"])
        XCTAssertEqual(outbox.unsent, [])
    }

    /// Catches a start that goes out again by itself after a lost answer: two agents would do the same work.
    func testAStartWithoutAnAnswerIsNeverSentAgain() async throws {
        await online()
        // A daemon that honours the keys: every other act is tried once more there.
        var hello = Hello(name: "sheepdog", version: "test", auth: "device", ws: "/ws", audio: .init(inHz: 16000, outHz: 24000, format: "pcm16le mono"))
        hello.idempotencyKeys = true
        model.hello = hello
        daemon.failure = DaemonError.timedOut(endpoint: "home")
        do {
            try await store.act("p", .startSuggested(card: 2, ["s4", "s5"]))
            XCTFail("there was no answer")
        } catch {
            XCTAssertTrue(ProjectCardState.isLost(error))
        }
        XCTAssertEqual(daemon.count("suggested.2"), 1)
        let answered = await store.read("p")
        XCTAssertFalse(answered, "nobody knows yet what became of it")
        daemon.failure = nil
        let again = await store.read("p")
        XCTAssertTrue(again)
        XCTAssertEqual(daemon.count("suggested.2"), 1)
    }

    // MARK: - Starts of suggested threads

    private func suggested(_ change: (inout ProjectSuggestions) -> Void = { _ in }) -> ProjectDetail {
        var card = ProjectSuggestions(n: 2, at: Date(timeIntervalSince1970: 0), items: [
            ProjectSuggestion(id: "s4", title: "A", begin: true), ProjectSuggestion(id: "s5", title: "B", begin: true),
        ])
        change(&card)
        var detail = daemon.detail
        detail.suggestions = [card]
        return detail
    }

    private func starts(_ events: @escaping (ProjectStarts.Event) -> Void = { _ in }) -> ProjectStarts {
        let model = model!
        let made = ProjectStarts(project: "p", pause: .milliseconds(1), store: { model.projects }, tell: events)
        made.shows(true)
        return made
    }

    /// Catches a refused start that says nothing, takes the ticks away, or leaves the card locked.
    func testARefusedStartSaysWhyAndCanBeTappedAgain() async throws {
        await online()
        daemon.detail = suggested()
        let card = daemon.detail.suggestions[0]
        var events: [ProjectStarts.Event] = []
        let starts = starts { events.append($0) }
        starts.tick(card, "s5")
        daemon.failure = ProjectRefusal(status: 409, code: "not_started", message: "That did not start.")
        starts.start(card)
        starts.start(card)
        starts.tick(card, "s5")
        XCTAssertEqual(starts.cards[2], .init(kept: ["s4"], going: ["s4"]), "locked until the answer")
        XCTAssertEqual(starts.here, ["s4"])
        await eventually("the refusal stands on the card") { starts.cards[2]?.going == [] }
        XCTAssertEqual(starts.cards[2]?.kept, ["s4"])
        XCTAssertEqual(starts.cards[2]?.says, "That did not start.")
        XCTAssertEqual(ProjectCardRow(card, state: starts.cards[2]!, in: daemon.detail).start?.isOn, true)
        XCTAssertEqual(starts.here, [], "its page stays the suggestion's")
        XCTAssertEqual(events, [.ticked, .sent, .refused("That did not start.")])
        XCTAssertEqual(daemon.count("suggested.2"), 1)
    }

    /// Catches a card that can start again while the computer is still at the first start: both would run.
    func testAStartWithoutAnAnswerStaysLockedUntilTheProjectSaysIt() async throws {
        await online()
        // An old failure is no answer to this start.
        daemon.detail = suggested { $0.items[1].failed = .init(at: Date(timeIntervalSince1970: 1), why: "no room") }
        let card = daemon.detail.suggestions[0]
        let starts = starts()
        daemon.failure = DaemonError.timedOut(endpoint: "home")
        starts.start(card)
        await eventually("the computer is asked, and is away") { daemon.count("read p") > ProjectStarts.mostReads }
        XCTAssertEqual(starts.cards[2], .init(kept: ["s4", "s5"], going: ["s4", "s5"], says: ProjectCardState.noAnswer))
        daemon.detail = suggested { $0.items[0].run = "t4" }
        daemon.detail.suggestions[0].items[1].failed = .init(at: Date(timeIntervalSince1970: 9), why: "no room")
        daemon.failure = nil
        await eventually("the project said both") { starts.cards[2]?.going == [] }
        XCTAssertEqual(starts.cards[2]?.says, "")
        XCTAssertEqual(starts.here, ["s4"])
        XCTAssertEqual(daemon.count("suggested.2"), 1)
    }

    /// Catches a card that opens without a word after a lost start, and one that stays locked for ever.
    func testAStartNobodyKnowsOfIsSaidAfterSomeReads() async throws {
        await online()
        daemon.detail = suggested()
        let starts = starts()
        daemon.failure = DaemonError.timedOut(endpoint: "home")
        starts.start(daemon.detail.suggestions[0])
        await eventually("no answer") { starts.cards[2]?.says == ProjectCardState.noAnswer }
        let before = daemon.count("read p")
        daemon.failure = nil
        await eventually("it is said") { starts.cards[2]?.going == [] }
        XCTAssertEqual(starts.cards[2]?.says, "They did not start, as far as Home Mac says.")
        XCTAssertGreaterThanOrEqual(daemon.count("read p") - before, ProjectStarts.mostReads)
        XCTAssertEqual(ProjectCardState.notStarted(1, of: 1, computer: "Home Mac"), "It did not start, as far as Home Mac says.")
        XCTAssertEqual(ProjectCardState.notStarted(1, of: 2, computer: "Home Mac"), "Not all of them started, as far as Home Mac says.")
    }

    /// Catches a page that was left and asks a computer that is away for ever, and one that never asks again.
    func testALostStartIsLookedForOnlyWhileThePageIsShown() async throws {
        await online()
        daemon.detail = suggested()
        let starts = starts()
        daemon.failure = DaemonError.timedOut(endpoint: "home")
        starts.start(daemon.detail.suggestions[0])
        await eventually("no answer") { starts.cards[2]?.says == ProjectCardState.noAnswer }
        starts.shows(false)
        await settle(30)
        let asked = daemon.count("read p")
        await settle(30)
        XCTAssertEqual(daemon.count("read p"), asked)
        XCTAssertEqual(starts.cards[2]?.going, ["s4", "s5"], "nobody knows yet")
        daemon.detail = suggested { $0.items[0].run = "t4"; $0.items[1].run = "t5" }
        daemon.failure = nil
        starts.shows(true)
        await eventually("the page is back, and says it") { starts.cards[2]?.going == [] }
    }

    func testAProjectThatWentAwayIsSaidToBeGone() async {
        await online()
        daemon.failure = ProjectRefusal(status: 404, code: "unknown_project", message: "That project is not here any more.")
        await store.read("p")
        XCTAssertEqual(store.gone, ["p"])
    }

    /// Catches a result that stays new on the other devices, and a computer that is asked again and again.
    func testTheComputerIsToldOnceWhatWasOpened() async {
        await online()
        var head = ProjectHead(id: "p", name: "Garden site", lineKind: .ready, readyAt: Date(timeIntervalSince1970: 60))
        daemon.failure = DaemonError.timedOut(endpoint: "home")
        await store.opened(head)
        daemon.failure = nil
        await store.opened(head)
        await store.opened(head)
        XCTAssertEqual(daemon.count("opened 60"), 2, "again after it did not answer, then never")
        head.readyAt = Date(timeIntervalSince1970: 120)
        daemon.failure = DaemonError.rejected(status: 404, message: "")
        await store.opened(head)
        await store.opened(head)
        XCTAssertEqual(daemon.count("opened 120"), 1, "an older Sheepdog does not know it")
        head.readyAt = Date(timeIntervalSince1970: 150)
        for status in [429, 503] {
            daemon.failure = DaemonError.rejected(status: status, message: "")
            await store.opened(head)
        }
        daemon.failure = nil
        await store.opened(head)
        XCTAssertEqual(daemon.count("opened 150"), 3, "a computer that had no time is told again")
        head.readyAt = Date(timeIntervalSince1970: 180)
        head.opened = true
        await store.opened(head)
        XCTAssertEqual(daemon.count("opened 180"), 0, "another device was first")
    }
}
