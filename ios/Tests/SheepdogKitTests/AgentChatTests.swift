import XCTest
@testable import SheepdogKit

final class AgentChatDecodingTests: XCTestCase {
    override func tearDown() {
        StubProtocol.handler = nil
        StubProtocol.seen = []
    }

    private func read(_ json: String) throws -> AgentChatPage {
        try DaemonClient.decoder.decode(AgentChatPage.self, from: Data(json.utf8))
    }

    func testEveryKindOfItem() throws {
        let page = try read(#"""
        {"rev":"a1.9","more":true,"items":[
          {"id":"1.0","line":1,"kind":"user","at":"2026-12-26T09:00:00Z","text":"Fix it","images":[{"ref":"1.0","name":"total.png"}]},
          {"id":"2.0","line":2,"kind":"thinking","text":"Hm"},
          {"id":"2.1","line":2,"kind":"tool","tool":{"name":"Bash","what":"run","title":"go test ./...","input":"go test ./...","output":"ok","state":"failed"}},
          {"id":"3.0","line":3,"kind":"assistant","text":"**Done**","cut":true},
          {"id":"4.0","line":4,"kind":"notice","text":"Interrupted"}
        ]}
        """#)
        XCTAssertEqual(page.rev, "a1.9")
        XCTAssertTrue(page.more)
        XCTAssertEqual(page.items.map(\.kind), [.user, .thinking, .tool, .assistant, .notice])
        XCTAssertEqual(page.items[0].at, RFC3339Date.date(from: "2026-12-26T09:00:00Z"))
        XCTAssertEqual(page.items[0].images, [.init(ref: "1.0", name: "total.png")])
        XCTAssertEqual(page.items[2].tool, AgentChatItem.Tool(name: "Bash", what: .run, title: "go test ./...", input: "go test ./...", output: "ok", state: .failed))
        XCTAssertTrue(page.items[3].cut)
        XCTAssertFalse(page.items[4].cut)
    }

    /// Catches a newer daemon's word costing the whole chat.
    func testWhatThisAppDoesNotKnowStillReads() throws {
        let page = try read(#"""
        {"rev":"r","items":[
          {"id":"1","line":1,"kind":"poll","text":"A new kind","at":"yesterday"},
          {"id":"2","line":2,"kind":"tool","tool":{"name":"Fly","what":"fly","state":"paused"}},
          {"id":"3","kind":"user","text":"no line"},
          {"id":"4","line":4,"kind":"tool","tool":{}},
          {"id":"5","line":5,"kind":"user","images":null}
        ]}
        """#)
        XCTAssertEqual(page.items.map(\.id), ["1", "2", "4", "5"], "one that cannot be placed is left out")
        XCTAssertEqual(page.items[0].kind, .notice)
        XCTAssertNil(page.items[0].at)
        XCTAssertEqual(page.items[1].tool, AgentChatItem.Tool(name: "Fly", what: .other, title: "", state: .done))
        XCTAssertEqual(page.items[2].tool, AgentChatItem.Tool(name: "", what: .other, title: "", state: .done))
        XCTAssertEqual(page.items[3].images, [])
        XCTAssertEqual(try read(#"{"rev":"r","unchanged":true}"#), AgentChatPage(rev: "r", unchanged: true))
        XCTAssertEqual(try read(#"{"rev":"r","items":null,"reset":true}"#), AgentChatPage(rev: "r", reset: true))
    }

    func testTheQuestionsAsTheDaemonReadsThem() async throws {
        StubProtocol.handler = { _ in (200, Data(#"{"rev":"r","items":[]}"#.utf8)) }
        let client = StubProtocol.client()
        _ = try await client.agentChat(paneID: "w1:p2")
        _ = try await client.agentChat(paneID: "w1:p2", .news(rev: "a+b.1", from: 18))
        _ = try await client.agentChat(paneID: "a/b", .older(rev: "r", before: 5))
        _ = try await client.agentChatImage(paneID: "w1:p2", ref: "18.0&x")
        XCTAssertEqual(StubProtocol.seen.compactMap { $0.url?.absoluteString }, [
            "http://127.0.0.1:7799/api/agents/w1:p2/chat",
            "http://127.0.0.1:7799/api/agents/w1:p2/chat?rev=a%2Bb.1&from=18",
            "http://127.0.0.1:7799/api/agents/a%2Fb/chat?rev=r&before=5",
            "http://127.0.0.1:7799/api/agents/w1:p2/chat/image?ref=18.0%26x",
        ])
    }

    /// Catches an older daemon's 404 shown as "no such chat", and a refusal without its sentence.
    func testARefusalSaysWhyAndAMissingRouteMeansTooOld() async {
        func problem(_ status: Int, _ body: String) async -> AgentChatProblem? {
            StubProtocol.handler = { _ in (status, Data(body.utf8)) }
            do {
                _ = try await StubProtocol.client().agentChat(paneID: "w1:p2")
                return nil
            } catch {
                return error as? AgentChatProblem
            }
        }
        let refused = await problem(404, #"{"error":"It has not reported its session.","reason":"not_reported"}"#)
        XCTAssertEqual(refused, .refused(reason: "not_reported", sentence: "It has not reported its session."))
        let plain = await problem(404, "404 page not found\n")
        XCTAssertEqual(plain, .tooOld)
        let unnamed = await problem(404, #"{"error":"not found"}"#)
        XCTAssertEqual(unnamed, .tooOld)
        // Else the link would take the computer for unreachable.
        XCTAssertEqual(LinkError(AgentChatProblem.tooOld), .httpOther(404))
    }

    func testAPictureThatCannotBeShownIsNamed() {
        func words(_ reason: String, _ sentence: String = "") -> String {
            AgentChatProblem.pictureWords(AgentChatProblem.refused(reason: reason, sentence: sentence), name: "total.png")
        }
        XCTAssertEqual(words("gone", "x"), "total.png is no longer there.")
        XCTAssertEqual(words("files_off", "File browsing is off."), "File browsing is off.")
        XCTAssertEqual(words("new_reason"), "total.png could not be shown.")
        XCTAssertEqual(AgentChatProblem.pictureWords(URLError(.timedOut), name: ""), "The picture could not be loaded.")
    }
}

final class AgentChatLogTests: XCTestCase {
    private let t0 = Date(timeIntervalSince1970: 1_800_000_000)

    private func item(_ line: Int64, _ kind: AgentChatItem.Kind = .assistant, _ text: String? = nil, part: Int = 0) -> AgentChatItem {
        AgentChatItem(id: "\(line).\(part)", line: line, kind: kind, text: text ?? "line \(line)")
    }

    private func tool(_ line: Int64, _ state: AgentChatItem.Tool.State) -> AgentChatItem {
        AgentChatItem(id: "\(line).0", line: line, kind: .tool, tool: .init(name: "Bash", what: .run, title: "make", state: state))
    }

    private func held(_ items: [AgentChatItem], more: Bool = false) -> AgentChatLog {
        var log = AgentChatLog()
        log.apply(AgentChatPage(rev: "r1", items: items, more: more), to: .newest)
        return log
    }

    func testNewsReplaceEverythingFromTheirLine() {
        var log = held([item(1), item(2), item(3), item(3, part: 1)])
        XCTAssertEqual(log.nextAsk, .news(rev: "r1", from: 3))
        log.apply(AgentChatPage(rev: "r2", items: [item(3, .assistant, "longer now"), item(4)]), to: log.nextAsk)
        XCTAssertEqual(log.items.map(\.id), ["1.0", "2.0", "3.0", "4.0"])
        XCTAssertEqual(log.items[2].text, "longer now")
        XCTAssertEqual(log.nextAsk, .news(rev: "r2", from: 4))
        log.apply(AgentChatPage(rev: "r3", unchanged: true), to: log.nextAsk)
        XCTAssertEqual(log.items.count, 4)
        XCTAssertEqual(log.nextAsk, .news(rev: "r3", from: 4))
    }

    /// Catches a number that goes away with news that do not say it, or stays for another conversation.
    func testHowFullTheContextIsStaysUntilTheRecordSaysAnother() throws {
        var log = AgentChatLog()
        let page = try DaemonClient.decoder.decode(AgentChatPage.self, from: Data(#"{"rev":"r1","items":[{"id":"1.0","line":1,"kind":"user","text":"Hi"}],"context_used":62}"#.utf8))
        log.apply(page, to: .newest)
        XCTAssertEqual(log.contextUsed, 62)
        log.apply(AgentChatPage(rev: "r2", items: [item(1), item(2)]), to: log.nextAsk)
        log.apply(AgentChatPage(rev: "r2", unchanged: true), to: log.nextAsk)
        XCTAssertEqual(log.contextUsed, 62)
        log.apply(AgentChatPage(rev: "r3", items: [item(3)], contextUsed: 70), to: log.nextAsk)
        XCTAssertEqual(log.contextUsed, 70)
        log.apply(AgentChatPage(rev: "r4", items: [item(1)], reset: true), to: log.nextAsk)
        XCTAssertNil(log.contextUsed)
    }

    /// Catches a tool that runs on for ever: its end comes at its own line, before newer ones.
    func testARunningToolIsAskedAboutAgain() {
        var log = held([tool(5, .running), item(6), tool(7, .running), item(8)])
        XCTAssertEqual(log.nextAsk, .news(rev: "r1", from: 5))
        log.apply(AgentChatPage(rev: "r2", items: [tool(5, .done), item(6), tool(7, .running), item(8)]), to: log.nextAsk)
        XCTAssertEqual(log.nextAsk, .news(rev: "r2", from: 7))
        let far = held([tool(1, .running)] + (2 ... 151).map { item($0) })
        XCTAssertEqual(far.nextAsk, .news(rev: "r1", from: 151), "a tool left open long ago does not cost a big answer each time")
    }

    /// Catches news lost behind an older page: its `rev` is newer than the items held.
    func testAnOlderPageGoesInFrontAndKeepsTheRev() {
        var log = held([item(10), item(11)], more: true)
        XCTAssertEqual(log.olderAsk, .older(rev: "r1", before: 10))
        log.apply(AgentChatPage(rev: "r9", items: [item(8), item(9)], more: true), to: .older(rev: "r1", before: 10))
        XCTAssertEqual(log.items.map(\.line), [8, 9, 10, 11])
        XCTAssertEqual(log.nextAsk, .news(rev: "r1", from: 11))
        log.apply(AgentChatPage(rev: "r9", items: [item(7)]), to: .older(rev: "r1", before: 8))
        XCTAssertNil(log.olderAsk, "that was the first page")
        XCTAssertEqual(log.items.first?.line, 7)
    }

    func testAResetStartsOver() {
        var log = held([item(10), item(11)], more: true)
        log.apply(AgentChatPage(rev: "n1", items: [item(1)], reset: true), to: log.nextAsk)
        XCTAssertEqual(log.items.map(\.line), [1])
        XCTAssertNil(log.olderAsk)
        log.apply(AgentChatPage(rev: "m1", items: [item(3)], more: true, reset: true), to: .older(rev: "n1", before: 1))
        XCTAssertEqual(log.items.map(\.line), [3])
        XCTAssertEqual(log.nextAsk, .news(rev: "m1", from: 3))
    }

    func testAnEmptyChatAsksForTheNewestPage() {
        let empty = held([])
        XCTAssertTrue(empty.isLoaded)
        XCTAssertEqual(empty.nextAsk, .newest)
    }

    /// Catches half a line kept: `before` would then skip its other half for ever.
    func testOldItemsGoInWholeLines() {
        var log = held((1 ... 350).flatMap { [item($0), item($0, part: 1)] })
        log.trim()
        XCTAssertEqual(log.items.count, 400)
        XCTAssertEqual(log.items.first?.id, "151.0")
        XCTAssertEqual(log.olderAsk, .older(rev: "r1", before: 151))
        log.trim()
        XCTAssertEqual(log.items.count, 400)
    }

    // MARK: Words sent

    func testSentWordsWaitForTheirOwnMessage() {
        var log = held([item(1, .user, "run the tests")])
        let id = log.send("run  the\ntests ", working: false, now: t0)
        log.delivered(id)
        log.apply(AgentChatPage(rev: "r2", unchanged: true), to: log.nextAsk, now: t0)
        XCTAssertEqual(log.sent.map(\.text), ["run  the\ntests"], "the same words said before are not these")
        XCTAssertEqual(log.pause(working: false), 1.5)
        log.apply(AgentChatPage(rev: "r3", items: [item(1, .user, "run the tests"), item(2, .user, "run the tests")]), to: log.nextAsk, now: t0)
        XCTAssertEqual(log.sent, [])
        XCTAssertEqual(log.pause(working: false), 4)
    }

    func testTheSameWordsTwiceAreTwoMessagesAndQueuedOnesCanBeOne() {
        var log = held([item(1)])
        for text in ["yes", "yes"] { log.delivered(log.send(text, working: true, now: t0)) }
        log.apply(AgentChatPage(rev: "r2", items: [item(1), item(2, .user, "yes")]), to: log.nextAsk, now: t0)
        XCTAssertEqual(log.sent.count, 1)
        log.apply(AgentChatPage(rev: "r3", items: [item(2, .user, "yes"), item(3, .user, "yes")]), to: log.nextAsk, now: t0)
        XCTAssertEqual(log.sent, [])

        for text in ["first the docs", "then the tests"] { log.delivered(log.send(text, working: true, now: t0)) }
        log.apply(AgentChatPage(rev: "r4", items: [item(3, .user, "yes"), item(4, .user, "first the docs\n\nthen the tests")]), to: log.nextAsk, now: t0)
        XCTAssertEqual(log.sent, [])
    }

    func testACommandNeverComesBackAndIsLetGo() {
        var log = held([item(1)])
        func answer(after seconds: TimeInterval) { log.apply(AgentChatPage(rev: "r", unchanged: true), to: log.nextAsk, now: t0 + seconds) }
        log.delivered(log.send("/compact", working: false, now: t0))
        answer(after: 59)
        XCTAssertEqual(log.sent.count, 1)
        answer(after: 61)
        XCTAssertEqual(log.sent.count, 0, "after a minute")

        log.delivered(log.send("/compact", working: false, now: t0))
        log.agentWorks(true)
        answer(after: 1)
        XCTAssertEqual(log.sent.count, 1)
        log.agentWorks(false)
        answer(after: 2)
        XCTAssertEqual(log.sent.count, 1, "the record may be a moment behind")
        answer(after: 4)
        XCTAssertEqual(log.sent.count, 0, "its turn is over")
    }

    /// Catches words that wait in a busy agent's queue going after a minute: they would be sent again.
    func testWordsInTheQueueOfABusyAgentStay() {
        var log = held([item(1)])
        func answer(after seconds: TimeInterval) { log.apply(AgentChatPage(rev: "r", unchanged: true), to: log.nextAsk, now: t0 + seconds) }
        log.delivered(log.send("then the docs", working: true, now: t0))
        answer(after: 600)
        XCTAssertEqual(log.sent.count, 1)
        log.agentWorks(false)
        answer(after: 601)
        XCTAssertEqual(log.sent.count, 1, "the record may be a moment behind")
        answer(after: 602)
        XCTAssertEqual(log.sent, [])
    }

    func testASecretMaskedInTheRecordIsStillTheSameMessage() {
        var log = held([item(1)])
        for text in ["use sk-ant-abc123 for it", "use the other one for it now"] { log.delivered(log.send(text, working: true, now: t0)) }
        log.apply(AgentChatPage(rev: "r2", items: [item(1), item(2, .user, "use [REDACTED] for it")]), to: log.nextAsk, now: t0)
        XCTAssertEqual(log.sent.map(\.text), ["use the other one for it now"])
    }

    func testWordsThatDidNotArriveAreTakenBack() {
        var log = held([item(1)])
        let id = log.send("hello", working: false, now: t0)
        log.failed(id)
        XCTAssertEqual(log.sent, [])
    }
}

final class AgentChatRowsTests: XCTestCase {
    private let t0 = Date(timeIntervalSince1970: 1_800_000_000)
    private var calendar: Calendar = {
        var c = Calendar(identifier: .gregorian)
        c.timeZone = TimeZone(identifier: "UTC")!
        return c
    }()

    private func said(_ line: Int64, _ kind: AgentChatItem.Kind, _ text: String, at: Date? = nil, images: [AgentChatItem.Picture] = []) -> AgentChatItem {
        AgentChatItem(id: "\(line)", line: line, kind: kind, at: at, text: text, images: images)
    }

    private func tool(_ line: Int64, _ state: AgentChatItem.Tool.State = .done, images: [AgentChatItem.Picture] = []) -> AgentChatItem {
        AgentChatItem(id: "\(line)", line: line, kind: .tool, images: images, tool: .init(name: "Bash", what: .run, title: "step \(line)", state: state))
    }

    private func ids(_ items: [AgentChatItem], more: Bool = false, open: Set<String> = [], working: Bool = false) -> [String] {
        var log = AgentChatLog()
        log.apply(AgentChatPage(rev: "r", items: items, more: more), to: .newest)
        return AgentChatRow.rows(log, open: open, working: working, calendar: calendar).map(\.id)
    }

    func testFinishedStepsFoldAndTheRunningOneStaysInView() {
        let shot = AgentChatItem.Picture(ref: "p", name: "shot.png")
        let items = [said(1, .user, "go"), said(2, .thinking, "hm"), tool(3), tool(4, .failed, images: [shot]), tool(5, .running), said(6, .assistant, "done")]
        XCTAssertEqual(ids(items, working: true), ["item.1", "steps.2", "pictures.4", "item.5", "prose.6.0", "working"])
        XCTAssertEqual(ids(items, open: ["steps.2"]), ["item.1", "steps.2", "item.2", "item.3", "item.4", "pictures.4", "item.5", "prose.6.0"])
        XCTAssertEqual(ids([tool(1), tool(2, .running)]), ["item.1", "item.2"], "one finished step is not worth a fold")
        XCTAssertEqual(ids([tool(1), said(2, .notice, "Interrupted"), tool(3)]), ["item.1", "item.2", "item.3"])
        guard case let .steps(_, count, failed, isOpen)? = AgentChatRow.rows(log(items)).dropFirst().first else { return XCTFail("a fold") }
        XCTAssertEqual(count, 2)
        XCTAssertEqual(failed, 1)
        XCTAssertFalse(isOpen)
    }

    /// Catches a fold that shuts under the reader when an older page puts steps before its first one.
    func testAnOpenFoldStaysOpenAsItGrows() {
        let items = [said(1, .user, "go"), tool(2), tool(3), tool(4), said(5, .assistant, "done")]
        let part = Array(items.dropFirst(2)), open = ["steps.3", "item.3", "item.4", "prose.5.0"]
        let opened = AgentChatRow.toggled("steps.3", in: part, open: [])
        XCTAssertEqual(ids(part, open: opened), open)
        let whole = ["item.1", "steps.2", "item.2", "item.3", "item.4", "prose.5.0"]
        XCTAssertEqual(ids(items, open: opened), whole)
        let shut = AgentChatRow.toggled("steps.2", in: items, open: opened)
        XCTAssertEqual(ids(items, open: shut), ["item.1", "steps.2", "prose.5.0"])
        // The other way round: its first step is let go.
        XCTAssertEqual(ids(part, open: AgentChatRow.toggled("steps.2", in: items, open: [])), open)
        XCTAssertEqual(AgentChatRow.toggled("item.3", in: items, open: ["item.3"]), [], "one step opens and shuts alone")
    }

    private func log(_ items: [AgentChatItem]) -> AgentChatLog {
        var log = AgentChatLog()
        log.apply(AgentChatPage(rev: "r", items: items), to: .newest)
        return log
    }

    func testATimeShowsAfterAPauseAndOnAnotherDay() {
        let items = [said(1, .user, "a", at: t0), said(2, .assistant, "b", at: t0 + 60), said(3, .user, "c", at: t0 + 60 + 601), said(4, .assistant, "d")]
        XCTAssertEqual(ids(items), ["time.1", "item.1", "prose.2.0", "time.3", "item.3", "prose.4.0"])
        XCTAssertEqual(ids(Array(items.prefix(2)), more: true), ["older", "item.1", "prose.2.0"], "not over a first row that older ones will push down")
        let midnight = calendar.startOfDay(for: t0) + 86_400
        XCTAssertEqual(ids([said(1, .user, "a", at: midnight - 60), said(2, .user, "b", at: midnight + 60)]), ["time.1", "item.1", "time.2", "item.2"])
    }

    /// Catches a sentence that names the picture being swallowed with its path.
    func testLinesThatAreOnlyThePicturesPathAreLeftOut() {
        let chart = [AgentChatItem.Picture(ref: "1", name: "my chart.png"), .init(ref: "2", name: "total.png")]
        func shown(_ text: String) -> String { AgentChatWords.withoutPictureLines(text, chart) }
        for line in ["/tmp/out/total.png", "`/tmp/total.png`", "total.png", "![The total](out/total.png)", "![](</tmp/my chart.png>)", "/tmp/my chart.png",
                     "![Chart](my%20chart.png \"A chart\")"] {
            XCTAssertEqual(shown("Here it is:\n\n\(line)\n\nAnything else?"), "Here it is:\n\n\nAnything else?", line)
        }
        for line in ["I saved it as /tmp/total.png", "See total.png", "/tmp/other.png", "![a](x.png) ![b](total.png)", "```\n/tmp/total.png\n```"] {
            XCTAssertEqual(shown("Here it is:\n\(line)"), "Here it is:\n\(line)")
        }
        XCTAssertEqual(AgentChatWords.withoutPictureLines("/tmp/total.png", []), "/tmp/total.png", "a picture that is not shown is named")
        XCTAssertEqual(ids([said(1, .user, "/tmp/total.png", images: [chart[1]])]), ["pictures.1"])
    }

    func testLongWordsFoldAndALongMessageComesInPieces() {
        XCTAssertNil(AgentChatWords.head(of: (1 ... 14).map { "\($0)" }.joined(separator: "\n")))
        let head = AgentChatWords.head(of: (1 ... 40).map { "\($0)" }.joined(separator: "\n"))
        XCTAssertEqual(head, (1 ... 12).map { "\($0)" }.joined(separator: "\n") + "…")
        XCTAssertEqual(AgentChatWords.head(of: String(repeating: "x", count: 2_000))?.count, 521)

        let long = AgentChatWords(said(1, .assistant, (1 ... 20).map { "Paragraph \($0)" }.joined(separator: "\n\n")))
        XCTAssertEqual(long.pieces.map(\.count), [8, 8, 4])
        XCTAssertEqual(long.pieces.flatMap { $0 }, MarkdownRenderer.blocks(long.text), "nothing is lost between them")
    }

    func testAStepIsReadOutWithItsState() {
        XCTAssertEqual(AgentChatItem.Tool(name: "Bash", what: .run, title: "go test").spoken, "Command go test, done")
        XCTAssertEqual(AgentChatItem.Tool(name: "deploy", what: .other, title: "", state: .running).spoken, "deploy, running")
    }

    // Catches: a swipe that goes the wrong way, wraps at an end, or counts a picture twice.
    func testTheAlbumGoesThroughThePicturesInTheChatsOrder() {
        func pictured(_ line: Int64, _ refs: [String]) -> AgentChatItem {
            AgentChatItem(id: "\(line)", line: line, kind: .assistant, text: "", images: refs.map { .init(ref: $0, name: "\($0).png") })
        }
        let album = AgentChatAlbum([pictured(1, ["a", "b"]), pictured(2, []), pictured(3, ["c", "a"])])
        XCTAssertEqual(album.pictures.map(\.ref), ["a", "b", "c"])
        XCTAssertEqual(album.picture(-1, from: "b")?.ref, "a", "older")
        XCTAssertEqual(album.picture(1, from: "b")?.ref, "c", "newer")
        XCTAssertNil(album.picture(-1, from: "a"))
        XCTAssertNil(album.picture(1, from: "c"))
        XCTAssertNil(album.picture(1, from: "gone"))
        XCTAssertEqual(album.position(of: "b"), "2 of 3")
        XCTAssertNil(album.position(of: "gone"))
        XCTAssertNil(AgentChatAlbum([pictured(1, ["a"])]).position(of: "a"), "one alone has no place to say")
    }

    func testAPictureKeepsItsShape() {
        XCTAssertEqual(AgentChatPictureSize.size(width: 1_000, height: 520), CGSize(width: 500, height: 260))
        XCTAssertEqual(AgentChatPictureSize.size(width: 40, height: 20), CGSize(width: 40, height: 20), "never enlarged")
        XCTAssertEqual(AgentChatPictureSize.size(width: 1_000, height: 100, maxWidth: 200), CGSize(width: 200, height: 20))
    }
}
