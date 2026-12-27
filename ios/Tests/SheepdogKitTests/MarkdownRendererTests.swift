@testable import SheepdogKit
import XCTest

final class MarkdownRendererTests: XCTestCase {
    private func intents(_ s: AttributedString, of substring: String) -> InlinePresentationIntent? {
        guard let range = s.range(of: substring) else { return nil }
        return s[range].runs.first?.inlinePresentationIntent
    }

    func testInlineStyles() {
        let s = MarkdownRenderer.render("Run **this** and *that* with `make test`, see [docs](https://example.com).")
        XCTAssertEqual(String(s.characters), "Run this and that with make test, see docs.")
        XCTAssertEqual(intents(s, of: "this"), .stronglyEmphasized)
        XCTAssertEqual(intents(s, of: "that"), .emphasized)
        XCTAssertEqual(intents(s, of: "make test"), .code)
        let docs = s.range(of: "docs")!
        XCTAssertEqual(s[docs].link, URL(string: "https://example.com"))
    }

    func testBoldBesideChinesePunctuationShowsBoldWithoutStars() {
        func bold(_ text: String) -> [String] {
            let parsed = MarkdownRenderer.inline(text)
            return parsed.runs.filter { $0.inlinePresentationIntent?.contains(.stronglyEmphasized) == true }
                .map { String(parsed[$0.range].characters) }
        }
        func shown(_ text: String) -> String { String(MarkdownRenderer.inline(text).characters) }

        XCTAssertEqual(shown("**#1340 已合并，Mac 上的检查全部通过。**中间重跑了"), "#1340 已合并，Mac 上的检查全部通过。中间重跑了")
        XCTAssertEqual(bold("**#1340 已合并，Mac 上的检查全部通过。**中间重跑了"), ["#1340 已合并，Mac 上的检查全部通过。"])
        XCTAssertEqual(shown("**等苹果：**0.2.30 和 **等你顺手处理：**在 Claude"), "等苹果：0.2.30 和 等你顺手处理：在 Claude")
        XCTAssertEqual(bold("**等苹果：**0.2.30 和 **等你顺手处理：**在 Claude"), ["等苹果：", "等你顺手处理："])
        XCTAssertEqual(bold("他说**“可以”**了"), ["“可以”"])
        // Pairs CommonMark reads already, code and English are left as they were.
        XCTAssertEqual(bold("**通过**了，**done.** ok"), ["通过", "done."])
        XCTAssertEqual(shown("`**不动。**中` 和 2 ** 3"), "**不动。**中 和 2 ** 3")
        XCTAssertEqual(shown("a **b.**c"), "a **b.**c")
        XCTAssertEqual(shown("**等苹果：**0.2.30 和 0.2.31 的外部测试审核。"), "等苹果：0.2.30 和 0.2.31 的外部测试审核。")
        XCTAssertEqual(shown("看**“这里”**，**完成(3/3)**后"), "看“这里”，完成(3/3)后")
        XCTAssertEqual(shown("*注意：*别动，***重要。***再说，~~旧的。~~新的"), "注意：别动，重要。再说，旧的。新的")
        for text in ["rm -rf build/* now", "2 * 3 = 6", "看*.go 和*.md", "删**/*.ts 和**/*.js"] {
            XCTAssertEqual(MarkdownRenderer.markingWideDelimiters(text), text)
        }
    }

    /// Catches the stars left around a code span whose backtick stands between them and a Chinese letter.
    func testBoldCodeBesideChineseShowsNoStars() {
        for (text, shown, code) in [("**`foo`**是新的", "foo是新的", "foo"), ("运行**`make test`**。", "运行make test。", "make test"),
                                    ("用**`a`**和**`b`**吧", "用a和b吧", "b"), ("看*`foo`*的", "看foo的", "foo")] {
            let parsed = MarkdownRenderer.inline(text)
            XCTAssertEqual(String(parsed.characters), shown)
            let style: InlinePresentationIntent = text.contains("**") ? .stronglyEmphasized : .emphasized
            XCTAssertEqual(intents(parsed, of: code), [.code, style], text)
        }
    }

    /// Catches a footnote's or a file name's single star being taken for italics: these show as written.
    func testSingleStarsThatAreNotItalicsBesideChineseStay() {
        for text in ["价格*，数量*均不含税", "价格*（含税），数量*均不含税", "用 *.go、*md", "用 *_test.go，*md 不要", "只看 *.go。*md 不看"] {
            XCTAssertEqual(MarkdownRenderer.markingWideDelimiters(text), text)
            let parsed = MarkdownRenderer.inline(text)
            XCTAssertEqual(String(parsed.characters), text)
            XCTAssertTrue(parsed.runs.allSatisfy { $0.inlinePresentationIntent == nil }, text)
        }
        for (text, shown) in [("*注意：*see below", "注意：see below"), ("*首先，*我们看", "首先，我们看"), ("他说*“可以”*了", "他说“可以”了")] {
            XCTAssertEqual(String(MarkdownRenderer.inline(text).characters), shown)
        }
    }

    func testHeadingIsBoldBodyTextNotATitle() {
        XCTAssertEqual(MarkdownRenderer.blocks("## Summary\nAll done."), [.heading("Summary"), .paragraph("All done.")])
        let s = MarkdownRenderer.render("# Big *news* #\n\nbody")
        XCTAssertEqual(String(s.characters), "Big news\n\nbody")
        XCTAssertTrue(intents(s, of: "Big")?.contains(.stronglyEmphasized) ?? false)
        XCTAssertEqual(intents(s, of: "news"), [.stronglyEmphasized, .emphasized])
        // No presentation intent survives that a Text would draw large.
        for run in s.runs { XCTAssertNil(run.presentationIntent) }
        // "#hashtag" is not a heading.
        XCTAssertEqual(MarkdownRenderer.blocks("#1 priority"), [.paragraph("#1 priority")])
    }

    func testBulletAndNumberedListsWithNesting() {
        let text = """
        Changes:
        - added tests
          and fixtures
        - fixed **auth**
            - nested item
        1. build
        2) ship
        """
        XCTAssertEqual(MarkdownRenderer.blocks(text), [
            .paragraph("Changes:"),
            .list([
                .init(marker: "•", depth: 0, text: "added tests and fixtures"),
                .init(marker: "•", depth: 0, text: "fixed **auth**"),
                .init(marker: "•", depth: 2, text: "nested item"),
                .init(marker: "1.", depth: 0, text: "build"),
                .init(marker: "2.", depth: 0, text: "ship"),
            ]),
        ])
        let s = MarkdownRenderer.render(text)
        XCTAssertEqual(String(s.characters), "Changes:\n\n• added tests and fixtures\n• fixed auth\n        • nested item\n1. build\n2. ship")
        XCTAssertEqual(intents(s, of: "auth"), .stronglyEmphasized)
    }

    func testFencedCodeIsAMonospacedBlockKeptVerbatim() {
        let text = "Try:\n```sh\nls *.go | grep -v _test\n  indented **not bold**\n```\nthen push."
        XCTAssertEqual(MarkdownRenderer.blocks(text), [
            .paragraph("Try:"),
            .code("ls *.go | grep -v _test\n  indented **not bold**"),
            .paragraph("then push."),
        ])
        let s = MarkdownRenderer.render(text)
        XCTAssertTrue(String(s.characters).contains("indented **not bold**"))
        XCTAssertEqual(intents(s, of: "ls *.go"), .code)
    }

    func testAnUnclosedFenceStillShowsItsCode() {
        XCTAssertEqual(MarkdownRenderer.blocks("```\nmake build"), [.code("make build")])
    }

    func testABareAsteriskInAShellCommandDoesNotVanish() {
        let s = MarkdownRenderer.render("rm -rf build/* now")
        XCTAssertEqual(String(s.characters), "rm -rf build/* now")
        XCTAssertEqual(MarkdownRenderer.plain("2 * 3 = 6"), "2 * 3 = 6")
    }

    func testParagraphsKeepTheirLineBreaksAndPlainTextPassesThrough() {
        XCTAssertEqual(MarkdownRenderer.plain("one\ntwo\n\nthree"), "one\ntwo\n\nthree")
        XCTAssertEqual(MarkdownRenderer.plain("Nothing special here."), "Nothing special here.")
        XCTAssertEqual(MarkdownRenderer.plain(""), "")
    }

    func testTaskListItems() {
        XCTAssertEqual(MarkdownRenderer.plain("- [ ] write\n- [x] test"), "☐ write\n☑ test")
    }

    /// Catches a quote shown with its ">", its paragraphs run together, or a list, code or quote in it lost.
    func testAQuoteKeepsItsParagraphsAndWhatStandsInIt() {
        let text = "He said:\n> one **bold**\n> more\n>\n> two\n> - item\n> ```\n>   x > y\n> ```\n>> inner\nafter"
        XCTAssertEqual(MarkdownRenderer.blocks(text), [
            .paragraph("He said:"),
            .quote([
                .paragraph("one **bold**\nmore"),
                .paragraph("two"),
                .list([.init(marker: "•", depth: 0, text: "item")]),
                .code("  x > y"),
                .quote([.paragraph("inner")]),
            ]),
            .paragraph("after"),
        ])
        XCTAssertEqual(MarkdownRenderer.blocks("a > b\n```\n> x\n```"), [.paragraph("a > b"), .code("> x")])
    }

    /// Catches a bubble or a VoiceOver label with the ">" or the dashes in it, and a lost inline style.
    func testAQuoteAndARuleInOneText() {
        let s = MarkdownRenderer.render("a\n\n---\n\n> one **bold**\n> more\n>\n> two")
        XCTAssertEqual(String(s.characters), "a\n\n    one bold\n    more\n\n    two")
        XCTAssertEqual(intents(s, of: "bold"), .stronglyEmphasized)
    }

    /// Catches a crash: each quote in a quote is a call, and a line can hold thousands of ">".
    func testThousandsOfQuotesInEachOtherDoNotUseUpTheStack() {
        XCTAssertTrue(MarkdownRenderer.plain(String(repeating: ">", count: 50_000) + "end").hasSuffix(">end"))
    }

    /// Catches a rule shown as its marks, or `* * *` read as a list item.
    func testARuleAloneOnItsLine() {
        for rule in ["---", "***", "___", "- - -", "* * *", "  -----  "] {
            XCTAssertEqual(MarkdownRenderer.blocks("a\n\n\(rule)\n\nb"), [.paragraph("a"), .rule, .paragraph("b")], rule)
        }
        XCTAssertEqual(MarkdownRenderer.blocks("a\n***\nb"), [.paragraph("a"), .rule, .paragraph("b")])
        XCTAssertEqual(MarkdownRenderer.blocks("- a\n---"), [.list([.init(marker: "•", depth: 0, text: "a")]), .rule])
    }

    /// Catches a table's separator, YAML front matter in code or a heading's underline drawn as a rule.
    func testWhatOnlyLooksLikeARuleIsNone() {
        XCTAssertEqual(MarkdownRenderer.blocks("a|b\n---|---\n1|2"), [.table(.init(header: ["a", "b"], rows: [["1", "2"]]))])
        XCTAssertEqual(MarkdownRenderer.blocks("| a |\n---\n| 1 |"), [.table(.init(header: ["a"], rows: [["1"]]))])
        XCTAssertEqual(MarkdownRenderer.blocks("```yaml\n---\nname: x\n---\n```"), [.code("---\nname: x\n---")])
        for text in ["Title\n---", "--", "**bold**", "--- a", "|---|---|"] {
            XCTAssertEqual(MarkdownRenderer.blocks(text), [.paragraph(text)])
        }
    }
}
