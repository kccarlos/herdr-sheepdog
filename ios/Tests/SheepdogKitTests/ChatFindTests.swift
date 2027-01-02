@testable import SheepdogKit
import XCTest

/// Find in a chat against the table the web page reads too (Terminal/chat-find.json; web/voice/find.test.mjs).
final class ChatFindTests: XCTestCase {
    private struct Shared: Decodable {
        struct Match: Decodable { var words, typed: String; var marks: [String] }
        struct Item: Decodable { var item: AgentChatItem; var typed: String; var hits: Int; var app: Int? }
        struct Walk: Decodable { var name: String; var has: [String: Int]; var steps: [Step] }
        struct Step: Decodable {
            // What is done.
            var look, again: String?
            var step: Int?
            var older, items: [Int64]?
            var before: Int64?
            var more: Bool?
            // What must be so then. A null is not the same as nothing said.
            var shown, said, here: String?
            var at, wants: Int64??
            var nth: Int?
            var canOlder, canNewer: Bool?

            enum CodingKeys: String, CodingKey {
                case look, again, step, older, items, before, more, shown, said, here, at, wants, nth
                case canOlder = "older?", canNewer = "newer?"
            }

            init(from decoder: Decoder) throws {
                let c = try decoder.container(keyedBy: CodingKeys.self)
                look = try c.decodeIfPresent(String.self, forKey: .look)
                again = try c.decodeIfPresent(String.self, forKey: .again)
                step = try c.decodeIfPresent(Int.self, forKey: .step)
                older = try c.decodeIfPresent([Int64].self, forKey: .older)
                items = try c.decodeIfPresent([Int64].self, forKey: .items)
                before = try c.decodeIfPresent(Int64.self, forKey: .before)
                more = try c.decodeIfPresent(Bool.self, forKey: .more)
                shown = try c.decodeIfPresent(String.self, forKey: .shown)
                said = try c.decodeIfPresent(String.self, forKey: .said)
                here = try c.decodeIfPresent(String.self, forKey: .here)
                at = c.contains(.at) ? .some(try c.decodeIfPresent(Int64.self, forKey: .at)) : nil
                wants = c.contains(.wants) ? .some(try c.decodeIfPresent(Int64.self, forKey: .wants)) : nil
                nth = try c.decodeIfPresent(Int.self, forKey: .nth)
                canOlder = try c.decodeIfPresent(Bool.self, forKey: .canOlder)
                canNewer = try c.decodeIfPresent(Bool.self, forKey: .canNewer)
            }
        }

        var matches: [Match]
        var items: [Item]
        var walks: [Walk]
    }

    private func shared() throws -> Shared {
        let url = try XCTUnwrap(Bundle(for: Self.self).url(forResource: "chat-find", withExtension: "json"))
        return try JSONDecoder().decode(Shared.self, from: Data(contentsOf: url))
    }

    private func words(_ text: String, _ range: Range<Int>) -> String {
        var part = String.UnicodeScalarView()
        part.append(contentsOf: text.unicodeScalars.dropFirst(range.lowerBound).prefix(range.count))
        return String(part)
    }

    /// Catches: a mark that is a letter off behind an accent or an emoji, and a search that minds capitals.
    func testCapitalsAndAccentsDoNotMatterAndWhatIsMarkedIsWhatWasWritten() throws {
        for it in try shared().matches {
            XCTAssertEqual(ChatFind.places(of: ChatFind.wanted(it.typed), in: it.words).map { words(it.words, $0) }, it.marks, "\(it.words) / \(it.typed)")
        }
    }

    /// Catches: a hit that no row shows (an address, an edit's lines, a thought), or one from two list items.
    func testOnlyWhatAPersonCanSeeIsLookedIn() throws {
        for it in try shared().items {
            XCTAssertEqual(ChatFindReading(it.item).hits(ChatFind.wanted(it.typed)), it.app ?? it.hits, "item \(it.item.id)")
        }
    }

    /// Catches, case by case: a count without its "+", a hit lost with the 600 items, a place that moves with the news.
    func testThePlacesAsTheChatIsRead() throws {
        for walk in try shared().walks {
            func items(_ lines: [Int64]?) -> [ChatFindReading] {
                guard let lines, lines.count == 2 else { return [] }
                return (lines[0] ... lines[1]).map { line in
                    let text = "line" + String(repeating: " cap", count: walk.has["\(line)"] ?? 0)
                    return ChatFindReading(AgentChatItem(id: "\(line).0", line: line, kind: .user, text: text))
                }
            }
            var finder = ChatFinder()
            for (index, step) in walk.steps.enumerated() {
                let more = step.more ?? false
                if let typed = step.look {
                    finder.look(typed, items(step.items), more: more)
                } else if let typed = step.again {
                    finder.again(typed, items(step.items), more: more)
                } else if let way = step.step {
                    finder.step(way)
                } else if let older = step.older {
                    finder.older(items(older), more: more, before: try XCTUnwrap(step.before ?? older.last.map { $0 + 1 }))
                } else {
                    finder.take(items(step.items), more: more)
                }
                let here = "\(walk.name), step \(index + 1)"
                if let shown = step.shown { XCTAssertEqual(finder.count.shown, shown, here) }
                if let said = step.said { XCTAssertEqual(finder.count.said, said, here) }
                if let words = step.here { XCTAssertEqual(finder.counted(here: true).said, words, here) }
                if let at = step.at { XCTAssertEqual(finder.at?.line, at, here) }
                if let wants = step.wants { XCTAssertEqual(finder.wants, wants, here) }
                if let nth = step.nth { XCTAssertEqual(finder.at?.n, nth, here) }
                if let can = step.canOlder { XCTAssertEqual(finder.can(1), can, here) }
                if let can = step.canNewer { XCTAssertEqual(finder.can(-1), can, here) }
            }
        }
    }

    /// Catches: an arrow that promises an older place which cannot be read without a connection.
    func testWithoutAConnectionOnlyWhatIsKnownIsOffered() {
        var finder = ChatFinder()
        finder.look("cap", [ChatFindReading(AgentChatItem(id: "9", line: 9, kind: .user, text: "the cap"))], more: true)
        XCTAssertTrue(finder.can(1))
        XCTAssertFalse(finder.can(1, reading: false))
    }

    /// Catches: the wrong one of two places in ink, when the message is drawn in several pieces.
    func testThePlaceInAMessageDrawnInPieces() {
        let want = ChatFind.wanted("cap"), pieces = [["the cap", "no"], ["a cap and a cap"]]
        XCTAssertEqual((0 ..< 3).map { ChatFind.place($0, of: want, in: pieces).piece }, [0, 1, 1])
        XCTAssertGreaterThan(ChatFind.place(2, of: want, in: pieces).part, ChatFind.place(1, of: want, in: pieces).part)
        let second = ChatFound(want: want, at: 2).after(pieces[0])
        XCTAssertEqual(second.places(in: pieces[1][0]).map(\.isHere), [false, true])
        XCTAssertEqual(ChatFound(want: want, at: 0).after(pieces[0]).places(in: pieces[1][0]).map(\.isHere), [false, false])
    }

    /// Catches: a hole or a line twice where a part further up comes down to the newest items, and news asked
    /// for with the wrong `rev` after that.
    func testAPartFurtherUpClosesUpWithTheNewestItems() throws {
        func items(_ lines: ClosedRange<Int64>) -> [AgentChatItem] { lines.map { AgentChatItem(id: "\($0)", line: $0, kind: .user, text: "\($0)") } }
        XCTAssertEqual(AgentChatPart.end(for: 50, marks: [41, 121, 81], first: 161), 121)
        XCTAssertEqual(AgentChatPart.end(for: 130, marks: [41, 121, 81], first: 161), 161)
        var log = AgentChatLog()
        log.apply(AgentChatPage(rev: "r1", items: items(161 ... 200), more: true), to: .newest)
        var part = try XCTUnwrap(AgentChatPart(AgentChatPage(rev: "", items: items(41 ... 120), more: true), till: 121))
        XCTAssertTrue(part.holds(41) && part.holds(120) && !part.holds(121) && !part.holds(40))
        XCTAssertFalse(log.join(part), "there is a page between")
        part.add(newer: items(101 ... 160), till: 161)
        part.add(older: AgentChatPage(rev: "", items: items(1 ... 40)))
        XCTAssertTrue(log.join(part))
        XCTAssertEqual(log.items.map(\.line), Array(1 ... 200))
        XCTAssertFalse(log.hasOlder)
        XCTAssertEqual(log.nextAsk, .news(rev: "r1", from: 200))
    }

    /// Catches: a hit in a folded step that stays shut.
    func testAStepWithAHitOpensWithItsFold() {
        let steps = (1 ... 3).map { AgentChatItem(id: "\($0)", line: $0, kind: .tool, tool: .init(name: "Bash", what: .run, title: "go test", input: "go test && echo cap")) }
        let open = AgentChatRow.opened("2", in: steps, open: [])
        XCTAssertEqual(AgentChatRow.opened("3", in: steps, open: open), open, "open stays open")
        var log = AgentChatLog()
        log.apply(AgentChatPage(rev: "r", items: steps), to: .newest)
        XCTAssertEqual(AgentChatRow.rows(log, open: open).map(\.id), ["steps.1", "item.1", "item.2", "item.3"])
        XCTAssertTrue(ChatFind.opens(steps[1].tool!, for: ChatFind.wanted("cap")))
        XCTAssertFalse(ChatFind.opens(steps[1].tool!, for: ChatFind.wanted("go test")), "its title has it, and is shown whole")
        let edit = AgentChatItem.Tool(name: "Edit", what: .edit, title: "ios/Sources/Sheepdog/Find.swift", input: "+ Sheepdog")
        XCTAssertFalse(ChatFind.opens(edit, for: ChatFind.wanted("sheepdog")))
        // One mark: in the command when only that has the words, else in the line.
        XCTAssertNil(ChatFind.lineMark(steps[1].tool!, for: ChatFind.wanted("cap")))
        XCTAssertEqual(ChatFind.lineMark(steps[1].tool!, for: ChatFind.wanted("test")), 3 ..< 7)
    }

    /// Catches: a place read aloud without the words around it, or with a whole page of them.
    func testAPlaceIsReadAloudWithAFewWordsAroundIt() {
        let text = "One cap.\n\n" + String(repeating: "Then all three tries fail and the order waits. ", count: 3)
            + "The **cap** is 14 seconds in all, so the order is kept and sent later."
        let item = AgentChatItem(id: "1", line: 1, kind: .assistant, text: text), want = ChatFind.wanted("cap")
        XCTAssertEqual(ChatFind.around(item, want: want, n: 0), "One cap.")
        XCTAssertEqual(ChatFind.around(item, want: want, n: 1), "tries fail and the order waits. The cap is 14 seconds in all, so the order is")
        XCTAssertEqual(ChatFind.around(item, want: want, n: 2), "")
    }
}
