@testable import SheepdogKit
import XCTest

/// Comments on the lines of a diff, sent to the agent as one message.
@MainActor
final class DiffCommentsTests: XCTestCase {
    private final class BundleToken {}

    private struct Fixture: Decodable {
        struct Case: Decodable {
            var name: String
            var comments: [Line]
            var general: String
            var text: String
        }

        struct Line: Decodable {
            var path: String
            var number: Int
            var place: Int
            var deleted: Bool
            var text: String
            var comment: String
            var base: String?
        }

        var cases: [Case]
    }

    /// Catches the app and the web page (`comments.test.mjs` reads the same cases) telling the agent different words.
    func testTheMessageIsTheWebPagesWordForWord() throws {
        let url = try XCTUnwrap(Bundle(for: BundleToken.self).url(forResource: "diff-comments", withExtension: "json"),
                                "missing fixture diff-comments.json in the test bundle")
        let cases = try JSONDecoder().decode(Fixture.self, from: Data(contentsOf: url)).cases
        XCTAssertFalse(cases.isEmpty)
        for c in cases {
            let comments = c.comments.map {
                DiffComment(path: $0.path, number: $0.number, place: $0.place, deleted: $0.deleted, text: $0.text, comment: $0.comment, base: $0.base)
            }
            XCTAssertEqual(DiffCommentsText.message(comments, general: c.general), c.text, c.name)
        }
    }

    /// Catches a deleted line that is given the new side's number, or that sorts away from where it stood.
    func testALineOfTheDiffKnowsItsSideAndPlace() {
        let lines = DiffParser.parse("@@ -40,3 +41,3 @@ start\n a\n-old\n+new\n\\ No newline at end of file\n")
        let comments = lines.compactMap { DiffComment(path: "x", line: $0) }
        XCTAssertEqual(comments.map(\.lineName), ["line 41", "deleted line 41", "line 42"], "the header and git's own line take none")
        XCTAssertEqual(comments.map(\.place), [41, 42, 42])
    }

    /// Catches a comment on "This branch" that shows on the same line of what is not committed,
    /// where an old line number means another version.
    func testACommentStaysInTheViewItWasWrittenIn() throws {
        let line = try XCTUnwrap(DiffParser.parse("@@ -4 +4 @@\n-old\n").last)
        let comments = DiffComments()
        let onBranch = try XCTUnwrap(DiffComment(path: "x", line: line, base: "main"))
        let uncommitted = try XCTUnwrap(DiffComment(path: "x", line: line))
        comments.save(onBranch)
        XCTAssertNil(comments.on(uncommitted))
        XCTAssertNotNil(comments.on(onBranch))
    }

    /// Catches comments lost with a send that failed, sent ones that stay, and one written
    /// while the send was on its way going with them.
    func testOnlyWhatWasSentIsDropped() async {
        let comments = DiffComments()
        let first = DiffComment(path: "a", number: 1, place: 1, deleted: false, text: "x", comment: "One")
        let second = DiffComment(path: "a", number: 2, place: 2, deleted: false, text: "y", comment: "Two")
        comments.save(first)
        comments.general = "Be brief."

        await comments.send { _ in throw DaemonError.rejected(status: 409, message: "auth waits at a prompt") }
        XCTAssertEqual(comments.list, [first])
        XCTAssertEqual(comments.general, "Be brief.")
        XCTAssertEqual(comments.failure, "Not sent. The daemon refused: auth waits at a prompt")

        await comments.send { _ in
            comments.save(second)
            return "Sent to auth."
        }
        XCTAssertEqual(comments.list, [second])
        XCTAssertEqual(comments.general, "")
        XCTAssertNil(comments.failure)
    }
}
