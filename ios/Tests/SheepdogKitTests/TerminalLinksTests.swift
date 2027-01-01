@testable import SheepdogKit
import XCTest

final class TerminalLinksTests: XCTestCase {
    private func rows(_ lines: [String]) -> [TerminalLink.Row] {
        lines.map { TerminalLink.Row(text: $0, widths: Array(repeating: 1, count: 20)) }
    }

    func testWholeAddressAcrossRowsAndNothingElse() {
        // The first row is 20 columns, so the address goes on in the second.
        let screen = rows(["see https://exam.io/", "a/b). or ftp://x.y"])
        XCTAssertEqual(TerminalLink.url(col: 2, row: 1, in: screen)?.absoluteString, "https://exam.io/a/b")
        XCTAssertEqual(TerminalLink.url(col: 5, row: 0, in: screen)?.absoluteString, "https://exam.io/a/b")
        XCTAssertNil(TerminalLink.url(col: 1, row: 0, in: screen))
        XCTAssertNil(TerminalLink.url(col: 12, row: 1, in: screen))
    }

    func testAddressesOfTheComputer() {
        for local in ["http://localhost:3000", "http://127.0.0.1/x", "http://[::1]:8080", "http://app.localhost"] {
            XCTAssertTrue(TerminalLink.isLocal(URL(string: local)!), local)
        }
        XCTAssertFalse(TerminalLink.isLocal(URL(string: "https://localhost.example.com")!))
    }
}
