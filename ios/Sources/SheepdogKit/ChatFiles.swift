import Foundation

// The files an agent names in a reply. The app only guesses which words could be a path; the daemon
// says which are files it would show (`GET …/files?check=`), and only those become links.

/// A file of the agent's folder to open.
public struct ChatFile: Hashable, Identifiable, Sendable {
    /// From the agent's folder.
    public let path: String
    public let line: Int?
    public var id: String { line.map { "\(path):\($0)" } ?? path }

    public init(path: String, line: Int? = nil) {
        self.path = path
        self.line = line
    }
}

public enum ChatFiles {
    /// The daemon looks at this many paths in one request.
    public static let checkLimit = 50
    private static let scheme = "sheepdog-file"

    /// "docs/a.md:12" is the path "docs/a.md" at line 12 ("…:12:5" and "…#L12" too). Nil for what cannot
    /// be a file's path. Only a link's address may have spaces.
    static func split(_ words: String, spaces: Bool = false) -> (path: String, line: Int?)? {
        var path = words.hasPrefix("file://") ? String(words.dropFirst(7)) : words
        var line: Int?
        if let place = path.range(of: #"(:[0-9]+(:[0-9]+)?|#L[0-9]+(-L?[0-9]+)?)$"#, options: .regularExpression) {
            line = Int(path[place].drop { !$0.isNumber }.prefix { $0.isNumber })
            path.removeSubrange(place)
        }
        guard !path.isEmpty, path.utf8.count <= 300, !path.contains("://"), !path.hasPrefix("#"), !path.hasPrefix("mailto:"),
              spaces || !path.contains(where: \.isWhitespace), path.contains(where: { $0.isLetter || $0.isNumber }) else { return nil }
        return (path, line)
    }

    private static func isWeb(_ url: URL) -> Bool { ["http", "https"].contains(url.scheme?.lowercased() ?? "") }

    /// The path a run of the text names: a link's address, or else the words of inline code.
    private static func named(_ run: AttributedString.Runs.Run, in text: AttributedString) -> (path: String, line: Int?)? {
        if let url = run.link {
            return isWeb(url) ? nil : split(url.absoluteString.removingPercentEncoding ?? url.absoluteString, spaces: true)
        }
        guard run.inlinePresentationIntent?.contains(.code) == true else { return nil }
        return split(String(text[run.range].characters))
    }

    /// Every path a message could be naming, each once, in its order. Code blocks are left as they are.
    public static func candidates(in blocks: [MarkdownRenderer.Block]) -> [String] {
        var seen = Set<String>()
        return texts(of: blocks).flatMap { words -> [String] in
            let text = MarkdownRenderer.inline(words)
            return text.runs.compactMap { named($0, in: text)?.path }
        }.filter { seen.insert($0).inserted }
    }

    private static func texts(of blocks: [MarkdownRenderer.Block]) -> [String] {
        blocks.flatMap { block -> [String] in
            switch block {
            case let .paragraph(text), let .heading(text): [text]
            case let .list(items): items.map(\.text)
            case let .table(table): table.header + table.rows.flatMap { $0 }
            case let .quote(inner): texts(of: inner)
            case .code, .image, .rule: []
            }
        }
    }

    /// `text` with a link on each path the daemon found (`found`: as written → from the folder). A link
    /// that is neither a web page nor such a file is taken off, so an agent cannot write the app's own.
    public static func linked(_ text: AttributedString, found: [String: String]) -> AttributedString {
        var out = text
        for run in text.runs {
            if let url = run.link, isWeb(url) { continue }
            let link = named(run, in: text).flatMap { named in
                found[named.path].flatMap { url(for: ChatFile(path: $0, line: named.line)) }
            }
            if link != nil || run.link != nil { out[run.range].link = link }
        }
        return out
    }

    private static func url(for file: ChatFile) -> URL? {
        var parts = URLComponents()
        parts.scheme = scheme
        parts.queryItems = [URLQueryItem(name: "path", value: file.path)]
            + (file.line.map { [URLQueryItem(name: "line", value: String($0))] } ?? [])
        return parts.url
    }

    /// The file behind a link `linked` made.
    public static func file(of url: URL) -> ChatFile? {
        guard url.scheme == scheme, let items = URLComponents(url: url, resolvingAgainstBaseURL: false)?.queryItems,
              let path = items.first(where: { $0.name == "path" })?.value else { return nil }
        return ChatFile(path: path, line: items.first { $0.name == "line" }?.value.flatMap { Int($0) })
    }
}
