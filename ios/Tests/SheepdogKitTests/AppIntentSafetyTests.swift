#if os(iOS)
import XCTest

/// Siri, Shortcuts and every other caller of an App Intent can never answer or
/// approve an agent's request (docs/safety.md). No list of intents is kept:
/// the files that declare one are found in ios/Sources, and the built app's
/// metadata proves that the search misses none.
final class AppIntentSafetyTests: XCTestCase {
    private struct Source {
        let name: String
        /// Without comments, and without string literals too.
        let code, bare: String
    }

    private static func matches(_ pattern: String, _ text: String, group: Int = 0) throws -> [String] {
        let regex = try NSRegularExpression(pattern: pattern, options: .anchorsMatchLines)
        return regex.matches(in: text, range: NSRange(text.startIndex..., in: text))
            .compactMap { Range($0.range(at: group), in: text).map { String(text[$0]) } }
    }

    private func sources() throws -> [Source] {
        let root = URL(fileURLWithPath: #filePath)
            .deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
            .appendingPathComponent("Sources")
        let files = try XCTUnwrap(FileManager.default.enumerator(at: root, includingPropertiesForKeys: nil))
        return try files.compactMap { $0 as? URL }.filter { $0.pathExtension == "swift" }.map { url in
            let text = try String(contentsOf: url, encoding: .utf8)
            // One pass over literals and comments, so "sheepdog://" is not a comment.
            let code = text.replacingOccurrences(
                of: #"("(?:\\.|[^"\\\n])*")|//[^\n]*|/\*[\s\S]*?\*/"#, with: "$1", options: .regularExpression)
            let bare = code.replacingOccurrences(of: #""(?:\\.|[^"\\\n])*""#, with: "\"\"", options: .regularExpression)
            return Source(name: url.lastPathComponent, code: code, bare: bare)
        }
    }

    /// Types that conform to a `…Intent` protocol.
    private func intents(in source: Source) throws -> [String] {
        try Self.matches(
            #"\b(?:struct|class|enum|actor|extension|protocol)\s+(\w+)(?:<[^>{]*>)?\s*:[^{]*?\w*Intent\b[^{]*\{"#,
            source.bare, group: 1)
    }

    func testNoAppIntentCanAnswerARequest() throws {
        let all = try sources()
        let declaring = try all.filter { try !intents(in: $0).isEmpty }

        // The search sees every intent the built app really has.
        let url = Bundle.main.bundleURL.appendingPathComponent("Metadata.appintents/extract.actionsdata")
        let metadata = try XCTUnwrap(JSONSerialization.jsonObject(with: Data(contentsOf: url)) as? [String: Any])
        let built = Set(try XCTUnwrap(metadata["actions"] as? [String: Any]).keys)
        XCTAssertFalse(built.isEmpty)
        let found = Set(try declaring.flatMap { try intents(in: $0) })
        XCTAssertEqual(built.subtracting(found), [], "intents the source search missed")

        // A file that declares an intent names no top-level type of any other
        // file: it can only send a `sheepdog://` route, not reach the daemon
        // client or the session.
        let names = Set(declaring.map(\.name))
        let elsewhere = Set(try all.filter { !names.contains($0.name) }.flatMap {
            try Self.matches(
                #"^(?:@\w+\s+)?(?:(?:public|internal|private|fileprivate|final|indirect)\s+)*(?:struct|class|enum|actor|protocol|typealias)\s+(\w+)"#,
                $0.bare, group: 1)
        })
        XCTAssertTrue(elsewhere.contains("DaemonClient"))
        for source in declaring {
            let used = Set(try Self.matches(#"\b[A-Z]\w*"#, source.bare))
            XCTAssertEqual(used.intersection(elsewhere), [], "\(source.name) reaches into the app")
            // And neither its names nor its routes speak of answering.
            XCTAssertEqual(try Self.matches("(?i)answer|approv|declin|reject", source.code), [], source.name)
        }
    }
}
#endif
