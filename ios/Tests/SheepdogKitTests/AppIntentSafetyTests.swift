#if os(iOS)
import SheepdogKit
import XCTest

/// Siri, Shortcuts and every other caller of an App Intent can never answer or
/// approve an agent's request (docs/safety.md). An intent may only send a
/// route the app knows, and no route's action answers. No list of intents is
/// kept: they are found in ios/Sources, and the built app's metadata proves
/// that the search misses none.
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

        // Each intent's perform(), beside it, only sends a route.
        let route = #"SheepdogIntentBridge\.route\("((?:\\\((?:[^()]|\([^()]*\))*\)|[^"\\\n])*)"\)|AppRoute\.\w+\.url"#
        let body = #"func perform\(\)[^{]*\{\s*SheepdogIntentBridge\.send\((?:"# + route + #")\)\s*return \.result\(\)\s*\}"#
        for source in all {
            let count = try intents(in: source).count
            XCTAssertEqual(try Self.matches(#"func perform\(\)"#, source.bare).count, count, "\(source.name): perform()")
            XCTAssertEqual(try Self.matches(body, source.code).count, count, "\(source.name): perform() may only send a route")
            guard count > 0 else { continue }
            for path in try Self.matches(body, source.code, group: 1) where !path.isEmpty {
                let filled = path.replacingOccurrences(of: #"\\\((?:[^()]|\([^()]*\))*\)"#, with: "true", options: .regularExpression)
                let parsed = URL(string: "sheepdog://\(filled)").flatMap(AppRoute.init(url:))
                XCTAssertNotNil(parsed, "unknown route \(path)")
                // In every state the session can be in.
                for state in 0..<8 {
                    let actions = parsed?.actions(wantsConnection: state & 1 != 0, muted: state & 2 != 0,
                                                  talkMode: state & 4 != 0 ? .holdToTalk : .openMic) ?? []
                    XCTAssertFalse(actions.contains(where: answersARequest), "\(path) answers a request")
                }
            }
        }
    }

    /// Exhaustive on purpose: a new action does not compile until someone
    /// says here whether it answers a request. None may.
    private func answersARequest(_ action: AppRoute.Action) -> Bool {
        switch action {
        case .showConversation, .connect, .toggleMute, .toggleTalk, .stop, .disconnect, .endCall, .openAgent, .openWindow:
            return false
        }
    }
}
#endif
