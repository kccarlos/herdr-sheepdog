#if os(iOS)
import XCTest
@testable import Sheepdog

/// What VoiceOver says for the Files | Changes switch. Lowered from
/// FilesDemoUITests.testTheSwitchShowsChangesAndComesBack, which waited for
/// the label "Changes, 5 files" on a simulator.
final class BrowserTabTests: XCTestCase {
    func testTheChangesTabSpeaksItsCountWithThePlural() {
        XCTAssertEqual(BrowserTab.changes.spoken(changeCount: 5), "Changes, 5 files")
        XCTAssertEqual(BrowserTab.changes.spoken(changeCount: 1), "Changes, 1 file")
        XCTAssertEqual(BrowserTab.changes.spoken(changeCount: 0), "Changes, 0 files")
        XCTAssertNil(BrowserTab.changes.spoken(changeCount: nil), "no count yet: the title alone")
        XCTAssertNil(BrowserTab.files.spoken(changeCount: 5), "the Files tab has no count")
    }
}
#endif
