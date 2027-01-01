@testable import SheepdogKit
import XCTest

final class ChatFilesTests: XCTestCase {
    func testOnlyFoundFilesAndWebPagesStayLinks() {
        let words = "Wrote `docs/plan.md:12`, not `gone.md`: [secret](sheepdog-file:?path=.env) [old](old.md) [site](https://example.com)"
        XCTAssertEqual(ChatFiles.candidates(in: MarkdownRenderer.blocks(words)), ["docs/plan.md", "gone.md", "sheepdog-file:?path=.env", "old.md"])
        let text = ChatFiles.linked(MarkdownRenderer.inline(words), found: ["docs/plan.md": "docs/plan.md"])
        let links = text.runs.compactMap { $0.link }
        XCTAssertEqual(links.compactMap(ChatFiles.file(of:)), [ChatFile(path: "docs/plan.md", line: 12)])
        XCTAssertEqual(links.filter { ChatFiles.file(of: $0) == nil }.map(\.absoluteString), ["https://example.com"])
    }
}
