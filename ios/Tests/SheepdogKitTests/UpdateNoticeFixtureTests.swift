import XCTest
@testable import SheepdogKit

/// Runs the update notice's shared cases (`ios/Tests/Fixtures/update-notice.json`)
/// through `UpdateInfo.notice`. The herdr-app panel's `model/settings.js` runs
/// the same file under `node --test`, so both say the same words.
final class UpdateNoticeFixtureTests: XCTestCase {
    private final class BundleToken {}

    private struct Expect: Decodable {
        var text: String
        var command: String
        var after: String
        var action: String
    }

    private struct Case: Decodable {
        var name: String
        var update: UpdateInfo
        var notice: Expect?
    }

    private struct Fixture: Decodable {
        var cases: [Case]
    }

    func testSharedCases() throws {
        let url = try XCTUnwrap(Bundle(for: BundleToken.self).url(forResource: "update-notice", withExtension: "json"))
        let fixture = try JSONDecoder().decode(Fixture.self, from: Data(contentsOf: url))
        XCTAssertGreaterThan(fixture.cases.count, 5)
        for c in fixture.cases {
            let got = c.update.notice
            guard let want = c.notice else {
                XCTAssertNil(got, c.name)
                continue
            }
            let notice = try XCTUnwrap(got, c.name)
            XCTAssertEqual(notice.text, want.text, c.name)
            XCTAssertEqual(notice.command ?? "", want.command, c.name)
            XCTAssertEqual(notice.after ?? "", want.after, c.name)
            XCTAssertEqual(notice.action ?? "", want.action, c.name)
        }
    }
}
