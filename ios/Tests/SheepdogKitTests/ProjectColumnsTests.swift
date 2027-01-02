import XCTest
@testable import SheepdogKit

final class ProjectColumnsTests: XCTestCase {
    private func of(_ width: CGFloat, large: Bool = false, open: Bool = true, aside: Bool = true) -> ProjectColumns {
        .of(width: width, isLarge: large, isOpen: open, wantsAside: aside)
    }

    /// Catches an 11-inch iPad that never shows both, across beside its sidebar (804) or upright (834).
    func testAnOpenThreadStandsBesideTheConversationWhereBothFit() {
        XCTAssertEqual(of(683), .detail, "half of a 13-inch iPad")
        XCTAssertEqual(of(779.5), .detail)
        XCTAssertEqual(of(780), .beside(380))
        XCTAssertEqual(of(804), .beside(380))
        XCTAssertEqual(of(834), .beside(380))
        XCTAssertEqual(of(986), .beside(414))
        XCTAssertEqual(of(1024), .beside(430))
        XCTAssertEqual(of(1376), .beside(520))
        for width in stride(from: CGFloat(780), through: 1400, by: 1) {
            let detail = of(width).detailWidth ?? 0
            XCTAssertTrue((380 ... 520).contains(detail) && width - detail >= 400, "at \(width): \(detail)")
        }
    }

    func testWithTheLargestTextOnlyOneStandsThere() {
        XCTAssertEqual(of(1376, large: true), .detail)
        XCTAssertEqual(of(1376, large: true, open: false), .conversation)
    }

    /// Catches an aside that stays beside a detail, or comes where its owner has hidden it.
    func testTheAsideMakesRoomForTheDetail() {
        XCTAssertEqual(of(960, open: false), .aside)
        XCTAssertEqual(of(959, open: false), .conversation)
        XCTAssertEqual(of(1376, open: false, aside: false), .conversation)
        XCTAssertEqual(of(1376, aside: false), .beside(520))
        XCTAssertTrue(ProjectColumns.beside(400).hasLineInHeader)
        XCTAssertFalse(ProjectColumns.conversation.hasLineInHeader)
    }
}

final class ProjectPullTests: XCTestCase {
    private struct Case: Decodable {
        struct Pull: Decodable, Equatable { var number, repo, host, words, address: String }
        var name: String
        var links: [String]
        var pulls: [Pull]
        var rest: [String]
    }

    private struct Cases: Decodable { var pulls: [Case] }

    /// The same cases as the web page's. Catches an address that only looks like one of GitHub's.
    func testPullRequestsAreReadFromTheirAddresses() throws {
        let cases = try JSONDecoder().decode(Cases.self, from: ProjectSamples.data("links")).pulls
        XCTAssertGreaterThan(cases.count, 20)
        for one in cases {
            let (pulls, rest) = ProjectPull.among(one.links)
            XCTAssertEqual(pulls.map { .init(number: $0.number, repo: $0.repo, host: $0.host, words: $0.words, address: $0.address.absoluteString) }, one.pulls, one.name)
            XCTAssertEqual(rest, one.rest, one.name)
        }
    }

    func testAPullRequestSaysWhereItIs() throws {
        let other = try XCTUnwrap(ProjectPull("https://git.example.com/garden/forms/pull/8"))
        XCTAssertEqual(other.wordsInList, "PR #8 in garden/forms · git.example.com")
        XCTAssertEqual(try XCTUnwrap(ProjectPull("https://github.com/garden/forms/pull/8")).spoken, "PR #8, garden/forms, github.com")
        XCTAssertNil(ProjectPull("https://github.com/garden/../pull/8"))
    }

    func testEachFileCountsOnce() throws {
        var result = try XCTUnwrap(ProjectSamples.detail().results.first?.result)
        result.paths = ["a.html", "b.css", "a.html"]
        XCTAssertEqual(result.files, ["a.html", "b.css"])
        XCTAssertEqual(result.filesWords, "2 files")
        result.paths = ["a.html", "a.html"]
        XCTAssertEqual(result.filesWords, "1 file")
    }
}
