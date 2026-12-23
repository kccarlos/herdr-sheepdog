#if os(iOS)
import XCTest

/// Siri's phrases as the built app ships them: one table and one trained
/// model for each language. Siri in Chinese reads only the Chinese ones.
final class SheepdogShortcutsTests: XCTestCase {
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
