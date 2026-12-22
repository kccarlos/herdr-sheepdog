#if os(iOS)
import XCTest

/// Siri's phrases, in the catalog (from the source tree, `#filePath`) and in
/// the built app. Siri drops a phrase without the app's name, and a catalog
/// key that no longer matches the Swift phrase translates nothing.
final class AppShortcutsCatalogTests: XCTestCase {
    private struct Catalog: Decodable {
        struct Entry: Decodable { let localizations: [String: Localization] }
        struct Localization: Decodable { let stringSet: StringSet }
        struct StringSet: Decodable { let values: [String] }
        let strings: [String: Entry]
    }

    private struct Metadata: Decodable {
        struct Shortcut: Decodable { let phraseTemplates: [Phrase] }
        struct Phrase: Decodable { let key: String }
        let autoShortcuts: [Shortcut]
    }

    private static let languages = ["en", "zh-Hans", "zh-Hant"]

    private func catalog() throws -> Catalog {
        let url = URL(fileURLWithPath: #filePath)
            .deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
            .appendingPathComponent("Sources/Sheepdog/AppShortcuts.xcstrings")
        return try JSONDecoder().decode(Catalog.self, from: Data(contentsOf: url))
    }

    func testEveryPhraseNamesTheApp() throws {
        for (key, entry) in try catalog().strings {
            for language in Self.languages {
                let phrases = try XCTUnwrap(entry.localizations[language], "\(key) has no \(language)").stringSet.values
                XCTAssertGreaterThanOrEqual(phrases.count, 3, "\(key), \(language)")
                for phrase in phrases {
                    XCTAssertTrue(phrase.contains("\${applicationName}"), "\(language): \"\(phrase)\" lacks the app name")
                }
            }
        }
    }

    func testTheBuiltAppHasEveryPhrase() throws {
        let url = Bundle.main.bundleURL.appendingPathComponent("Metadata.appintents/extract.actionsdata")
        let shortcuts = try JSONDecoder().decode(Metadata.self, from: Data(contentsOf: url)).autoShortcuts
        let catalog = try catalog()
        XCTAssertEqual(Set(shortcuts.compactMap { $0.phraseTemplates.first?.key }), Set(catalog.strings.keys))
        // The English phrases are the ones SheepdogShortcuts declares.
        XCTAssertEqual(
            shortcuts.flatMap { $0.phraseTemplates.map(\.key) }.sorted(),
            catalog.strings.values.flatMap { $0.localizations["en"]?.stringSet.values ?? [] }.sorted())
        for language in Self.languages {
            let path = try XCTUnwrap(
                Bundle.main.path(forResource: "AppShortcuts", ofType: "strings", inDirectory: nil, forLocalization: language),
                "the app has no \(language) phrases")
            let built = try XCTUnwrap(NSDictionary(contentsOfFile: path) as? [String: String])
            XCTAssertEqual(
                built.values.sorted(),
                catalog.strings.values.flatMap { $0.localizations[language]?.stringSet.values ?? [] }.sorted(), language)
        }
    }
}
#endif
