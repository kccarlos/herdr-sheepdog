#if os(iOS)
import XCTest

/// Siri's phrases as the built app declares them.
final class SheepdogShortcutsTests: XCTestCase {
    private struct Metadata: Decodable {
        struct Shortcut: Decodable { let phraseTemplates: [Phrase] }
        struct Phrase: Decodable { let key: String }
        let autoShortcuts: [Shortcut]
    }

    func testChinesePhrasesShipWithoutAChineseApp() throws {
        let url = Bundle.main.bundleURL.appendingPathComponent("Metadata.appintents/extract.actionsdata")
        let phrases = try JSONDecoder().decode(Metadata.self, from: Data(contentsOf: url))
            .autoShortcuts.flatMap { $0.phraseTemplates.map(\.key) }
        for phrase in phrases {
            XCTAssertTrue(phrase.contains("${applicationName}"), phrase)
        }
        for phrase in ["跟 ${applicationName} 说话", "跟 ${applicationName} 說話"] {
            XCTAssertTrue(phrases.contains(phrase), phrase)
        }
        // A zh localization would format dates and system words in Chinese
        // inside the English interface.
        XCTAssertEqual(Bundle.main.localizations.filter { $0.hasPrefix("zh") }, [])
    }
}
#endif
