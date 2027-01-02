import XCTest
@testable import SheepdogKit

/// The names of threads in the lead's words, on the cases the web page has too (`testdata/links.json`).
final class ThreadLinksTests: XCTestCase {
    private struct Cases: Decodable {
        struct Case: Decodable {
            struct Run: Decodable { var id: String; var title: String }
            struct Link: Decodable, Equatable { var run: String; var before: String; var text: String; var after: String }
            var name: String
            var text: String
            var runs: [Run]
            var links: [Link]
        }
        var names: [Case]
    }

    private func oneSpace(_ text: String) -> String { text.replacing(#/\s+/#, with: " ") }

    /// The links of a message with the words around them in their block, as they stand on the screen.
    private func shown(_ text: String, _ names: [ThreadLinks.Name]) -> [Cases.Case.Link] {
        let blocks = MarkdownRenderer.blocks(text), found = ThreadLinks(in: blocks, names: names)
        return ThreadLinks.texts(of: blocks).enumerated().flatMap { n, source -> [Cases.Case.Link] in
            let words = Array(MarkdownRenderer.inline(source).unicodeScalars), links = found.links(in: n, source: source)
            func part(_ range: Range<Int>) -> String { String(String.UnicodeScalarView(words[range])) }
            func join(_ links: ArraySlice<ThreadLinks.Link>, _ from: Int, _ to: Int) -> String {
                var out = "", at = from
                for link in links {
                    out += part(at ..< link.range.lowerBound) + part(link.title)
                    at = link.range.upperBound
                }
                return out + part(at ..< to)
            }
            return links.enumerated().map { i, link in
                .init(run: link.run, before: oneSpace(join(links[..<i], 0, link.range.lowerBound)), text: oneSpace(part(link.title)),
                      after: oneSpace(join(links[(i + 1)...], link.range.upperBound, words.count)))
            }
        }
    }

    /// Catches a rule that is another one here than on the web page.
    func testTheSharedCases() throws {
        let cases = try JSONDecoder().decode(Cases.self, from: ProjectSamples.data("links")).names
        XCTAssertGreaterThan(cases.count, 70)
        for one in cases {
            let want = one.links.map { link in
                Cases.Case.Link(run: link.run, before: oneSpace(link.before), text: oneSpace(link.text), after: oneSpace(link.after))
            }
            XCTAssertEqual(shown(one.text, one.runs.map { .init(id: $0.id, title: $0.title) }), want, one.name)
        }
    }

    /// Catches a place that is used in other words than it was found in: a range past their end is a crash.
    func testPlacesAreOnlyForTheWordsTheyWereFoundIn() {
        let links = ThreadLinks(in: [.paragraph("It is in New header.")], names: [.init(id: "t3", title: "New header")])
        XCTAssertEqual(links.links(in: 0, source: "It is in New header.").count, 1)
        XCTAssertEqual(links.runs, ["t3"])
        XCTAssertEqual(links.links(in: 0, source: "New"), [])
        XCTAssertEqual(links.links(in: 1, source: "It is in New header."), [])
    }

    /// Catches a number of a text that is another one where it is drawn: a name in the wrong cell, or none.
    func testEachTextHasItsNumber() {
        let blocks = MarkdownRenderer.blocks("""
        # Head

        - one
        - two

        ```
        code
        ```

        > quoted
        >
        > - in it

        | a | b |
        | --- | --- |
        | c | d |

        ---

        New header
        """)
        let texts = ThreadLinks.texts(of: blocks)
        XCTAssertEqual(texts, ["Head", "one", "two", "quoted", "in it", "a", "b", "c", "d", "New header"])
        XCTAssertEqual(ThreadLinks.count(of: blocks), texts.count)
        XCTAssertEqual(ThreadLinks(in: blocks, names: [.init(id: "t3", title: "New header")]).links(in: 9, source: "New header").map(\.run), ["t3"])
    }

    /// Catches an address that opens a thread of no project, or of another one.
    func testOnlyAThreadOfTheProjectOpens() throws {
        let threads = [ProjectThread(id: "t2", title: "Check the links")]
        XCTAssertEqual(ThreadLinks.thread(of: try XCTUnwrap(ThreadLinks.url(for: "t2")), in: threads), "t2")
        for address in ["sheepdog-thread:t9", "sheepdog-thread://t2", "sheepdog-thread:", "https:t2", "sheepdog-file:t2", "https://example.com/t2"] {
            XCTAssertNil(ThreadLinks.thread(of: try XCTUnwrap(URL(string: address)), in: threads), address)
        }
        // And an agent cannot write one: it is taken off before the names are looked for.
        let written = ChatFiles.linked(MarkdownRenderer.inline("[here](sheepdog-thread:t2)"), found: [:])
        XCTAssertTrue(written.runs.allSatisfy { $0.link == nil })
    }

    /// Catches a sign that turns in the middle of a text, and a state that is another word than on the web page.
    func testTheSignStandsStillAndTheStateIsSaid() {
        func thread(_ status: ProjectThread.Status, result: Bool = false, checked: Bool = false) -> ProjectThread {
            var thread = ProjectThread(id: "t1", title: "New header", status: status)
            if result { thread.result = ProjectResult(text: "Done.") }
            if checked { thread.checked = .init() }
            return thread
        }
        XCTAssertEqual(ProjectSign(thread(.working)), .turning)
        XCTAssertEqual(ProjectSign(thread(.working)).still, .working(0))
        XCTAssertEqual(ProjectSign.working(0.5).still, .working(0.5))
        XCTAssertEqual(ProjectSign.checked.still, .checked)
        let says: [(ProjectThread, String)] = [
            (thread(.starting), "starting"), (thread(.working), "working"), (thread(.waiting), "needs you"), (thread(.asked), "waits for the lead"),
            (thread(.blocked), "waits for the lead"), (thread(.silent), "quiet, no result"), (thread(.failed), "stopped with an error"),
            (thread(.stopped), "stopped"), (thread(.returned, result: true), "returned"), (thread(.returned, result: true, checked: true), "done"),
            (thread(.closed), "closed"), (thread(.closed, result: true), "returned"), (thread(.closed, result: true, checked: true), "done"),
        ]
        for (thread, word) in says { XCTAssertEqual(thread.spokenState, word) }
    }

    /// Catches a look at every place for every title: 200 that begin alike took seconds.
    func testALongMessageIsQuick() {
        let names = (0 ..< 200).map { ThreadLinks.Name(id: "t\($0)", title: String(repeating: "aa ", count: 20) + "\($0)") }
        let text = AttributedString(String(repeating: "aa aa the lead writes about pages ", count: 3000) + names[7].title)
        let finder = ThreadNameFinder(names)
        var linked = Set<Int>(), links: [ThreadLinks.Link] = []
        let took = ContinuousClock().measure { links = finder.links(in: text, linked: &linked) }
        print("ThreadLinks: \(text.unicodeScalars.count) letters, 200 titles: \(took)")
        XCTAssertEqual(links.map(\.run), ["t7"])
        XCTAssertLessThan(took, .seconds(1), "not optimized here; 20 ms is for the app")
    }
}

#if os(iOS)
import SwiftUI
import UIKit
@testable import Sheepdog

/// The names as the chat draws them.
@MainActor
final class ThreadLinksDrawTests: XCTestCase {
    private let source = "I gave t3 \"New header\" the menu and the header is fine."

    /// Where the place the reader is at stands, in a text so wide; nil when nothing is marked as that place.
    private func place(of word: String, at n: Int, width: CGFloat) -> CGRect? {
        let links = ThreadLinks(in: [.paragraph(source)], names: [.init(id: "t3", title: "New header")])
        let names = ChatNames(links: links, looks: ["t3": .init(sign: sign, drop: 2, state: "done")])
        let text = Text(MarkdownRenderer.inline(source), finding: ChatFound(want: ChatFind.wanted(word), at: n), names: names, source: source, isBold: false)
        var found: CGRect?
        let view = text.font(.body).fixedSize(horizontal: false, vertical: true).frame(width: width, alignment: .leading)
            .overlayPreferenceValue(Text.LayoutKey.self) { texts in
                GeometryReader { proxy in
                    let _ = (found = FoundHere.place(texts, proxy))
                    Color.clear
                }
            }
        XCTAssertNotNil(ImageRenderer(content: view).cgImage)
        return found
    }

    private var sign: Image {
        Image(uiImage: UIGraphicsImageRenderer(size: CGSize(width: 19, height: 15)).image { $0.fill(CGRect(x: 0, y: 0, width: 15, height: 15)) })
    }

    /// Catches a sign at the end of a line with its name on the next one.
    func testTheSignStaysWithTheFirstWord() throws {
        for width in stride(from: CGFloat(90), through: 400, by: 3) {
            let name = try XCTUnwrap(place(of: "new", at: 0, width: width), "\(width)")
            XCTAssertGreaterThan(name.minX, 18, "at \(width) the name begins a line without its sign")
        }
    }

    /// Catches find that counts the signs, and a place in the words a link takes away, which is then nowhere.
    func testFindStillHasItsPlaces() throws {
        let first = try XCTUnwrap(place(of: "header", at: 0, width: 2000)), second = try XCTUnwrap(place(of: "header", at: 1, width: 2000))
        XCTAssertLessThan(first.maxX + 50, second.minX)
        let number = try XCTUnwrap(place(of: "t3", at: 0, width: 2000)), name = try XCTUnwrap(place(of: "new header", at: 0, width: 2000))
        XCTAssertEqual(number.minX, name.minX, accuracy: 0.5, "the number went into the link")
    }
}
#endif
