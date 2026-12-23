#if os(iOS)
import XCTest

/// Siri's phrases as the built app ships them: one table and one trained
/// model for each language. Siri in Chinese reads only the Chinese ones.
final class SheepdogShortcutsTests: XCTestCase {
    /// The English phrases are written twice, in Swift and in the table Siri
    /// reads: a change to one of them alone would go unnoticed.
    func testTheEnglishTableHasTheSwiftPhrases() throws {
        struct Metadata: Decodable {
            struct Shortcut: Decodable { let phraseTemplates: [Phrase] }
            struct Phrase: Decodable { let key: String }
            let autoShortcuts: [Shortcut]
        }
        let url = Bundle.main.bundleURL.appendingPathComponent("Metadata.appintents/extract.actionsdata")
        let swift = try JSONDecoder().decode(Metadata.self, from: Data(contentsOf: url))
            .autoShortcuts.flatMap { $0.phraseTemplates.map(\.key) }
        let table = Bundle.main.bundleURL.appendingPathComponent("en.lproj/AppShortcuts.strings")
        let english = try XCTUnwrap(NSDictionary(contentsOf: table) as? [String: String]).values
        XCTAssertFalse(swift.isEmpty)
        XCTAssertEqual(Set(english), Set(swift))
    }

    func testEachSiriLanguageShipsItsPhrases() throws {
        let expected = [
            "en": "Talk to ${applicationName}",
            "zh-Hans": "跟 ${applicationName} 说话",
            "zh-Hant": "跟 ${applicationName} 說話",
        ]
        for (language, phrase) in expected {
            let lproj = Bundle.main.bundleURL.appendingPathComponent("\(language).lproj")
            let table = NSDictionary(contentsOf: lproj.appendingPathComponent("AppShortcuts.strings"))
            let phrases = try XCTUnwrap(table as? [String: String], language).values
            XCTAssertTrue(phrases.contains(phrase), "\(language): \(phrase)")
            for shipped in phrases {
                XCTAssertTrue(shipped.contains("${applicationName}"), "\(language): \(shipped)")
            }
            let model = lproj.appendingPathComponent("nlu.appintents/nlu.lzfse")
            XCTAssertTrue(FileManager.default.fileExists(atPath: model.path), "\(language): no Siri model")
        }
    }
}
#endif
