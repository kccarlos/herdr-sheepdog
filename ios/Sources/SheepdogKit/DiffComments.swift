import Foundation
import Observation

/// A comment on one line of an agent's diff, not sent yet. It keeps the line as it was when the
/// comment was written: the diff can be another one by now.
public struct DiffComment: Codable, Equatable, Identifiable, Sendable {
    public let id: UUID
    public var path: String
    /// The new side's line, or the old side's of a deleted line.
    public var number: Int
    /// Where the line is on the new side: a deleted line stood before this one.
    public var place: Int
    public var deleted: Bool
    public var text: String
    public var comment: String
    /// Of a line of "This branch", the branch it is against: the old side is another one there.
    public var base: String?

    public init(path: String, number: Int, place: Int, deleted: Bool, text: String, comment: String, base: String? = nil) {
        id = UUID()
        self.path = path
        self.number = number
        self.place = place
        self.deleted = deleted
        self.text = text
        self.comment = comment
        self.base = base
    }

    /// An empty comment on this line; nil for what is no line of the file, such as a section's header.
    public init?(path: String, line: DiffLine, base: String? = nil) {
        guard let number = line.newNumber ?? line.oldNumber else { return nil }
        self.init(path: path, number: number, place: line.newNumber ?? line.before ?? number,
                  deleted: line.kind == .removed, text: line.text, comment: "", base: base)
    }

    /// "line 12" or "deleted line 12".
    public var lineName: String { (deleted ? "deleted line " : "line ") + String(number) }
}

/// All comments as the one message the agent gets. Word for word the web page's (`comments.js`):
/// `ios/Tests/Fixtures/diff-comments.json` holds both to it.
public enum DiffCommentsText {
    static let intro = "Comments on the changes that are not committed. Paths start at the top of the repository."
    static let textMax = 80

    static func firstLine(of base: String) -> String {
        if base.isEmpty { return intro }
        return "Comments on the changes of this branch since it left \(base), committed or not. Paths start at the top of the repository. Old line numbers are those of the file where the branch left \(base)."
    }

    /// Those of each view under their own first line.
    public static func message(_ comments: [DiffComment], general: String) -> String {
        var parts = Set(comments.map { $0.base ?? "" }).sorted().flatMap { base -> [String] in
            [firstLine(of: base)] + inOrder(comments.filter { ($0.base ?? "") == base }).map { heading($0) + "\n" + $0.comment.trimmed }
        }
        if !general.trimmed.isEmpty { parts.append("In general:\n" + general.trimmed) }
        return parts.joined(separator: "\n\n")
    }

    /// "auth/token.go, old line 41 (deleted): return nil"
    public static func heading(_ comment: DiffComment) -> String {
        let line = comment.deleted ? "old line \(comment.number) (deleted)" : "line \(comment.number)"
        return "\(comment.path), \(line): \(short(comment.text))"
    }

    /// The text of a line on one line of the message, shortened. By scalars, as the web page counts.
    static func short(_ text: String) -> String {
        let words = text.unicodeScalars.split { $0.properties.isWhitespace || $0.properties.generalCategory == .control }
        let line = words.map { String($0) }.joined(separator: " ")
        if line.isEmpty { return "(blank line)" }
        let scalars = line.unicodeScalars
        return scalars.count > textMax ? String(scalars.prefix(textMax)) + "…" : line
    }

    /// By file and by place in the file, a deleted line before the one that replaced it.
    public static func inOrder(_ comments: [DiffComment]) -> [DiffComment] {
        comments.sorted { a, b in
            if a.path != b.path { return a.path.utf16.lexicographicallyPrecedes(b.path.utf16) }
            if a.place != b.place { return a.place < b.place }
            if a.deleted != b.deleted { return a.deleted }
            return a.number < b.number
        }
    }
}

/// The comments written for one agent and not sent yet. They live with the agent's unsent words
/// (`PromptDraft`), and are kept as they are (`AgentDrafts`).
@MainActor
@Observable
public final class DiffComments {
    public private(set) var list: [DiffComment] = [] {
        didSet { if list != oldValue { changed?(false) } }
    }
    /// What is said about all the changes.
    public var general = "" {
        didSet { if general != oldValue { changed?(false) } }
    }
    public private(set) var sending = false
    /// Why the last send did not go, in words.
    public private(set) var failure: String?
    /// What the daemon said to the last send that went.
    public private(set) var said: String?
    @ObservationIgnored var changed: ((_ now: Bool) -> Void)?
    @ObservationIgnored private var onTheWay: (list: [DiffComment], general: String)?

    public init() {}

    /// What the file may keep: never what is on its way.
    var kept: (list: [DiffComment], general: String) {
        guard let onTheWay else { return (list, general) }
        return (list.filter { !onTheWay.list.contains($0) }, general == onTheWay.general ? "" : general)
    }

    /// From the file.
    func restore(_ comments: [DiffComment], general words: String) {
        list = comments
        general = words
    }

    /// "2 comments"
    public var title: String { list.count == 1 ? "1 comment" : "\(list.count) comments" }

    /// The comment on this line of a file in the same view, if it has one. A line that changed is another one.
    public func on(_ line: DiffComment) -> DiffComment? {
        list.first { $0.path == line.path && $0.number == line.number && $0.deleted == line.deleted && $0.text == line.text && $0.base == line.base }
    }

    public func save(_ comment: DiffComment) {
        said = nil
        if let index = list.firstIndex(where: { $0.id == comment.id }) {
            list[index] = comment
        } else {
            list.append(comment)
        }
    }

    public func remove(_ id: DiffComment.ID) {
        list.removeAll { $0.id == id }
    }

    /// The screen closed: "Sent" is old news when it opens again.
    public func closed() {
        said = nil
    }

    /// Gives `deliver` the message. Only once it went are its comments dropped, and what was
    /// written or changed meanwhile stays.
    public func send(_ deliver: @MainActor (String) async throws -> String?) async {
        guard !sending, !list.isEmpty else { return }
        let sent = list, words = general
        sending = true
        failure = nil
        onTheWay = (sent, words)
        changed?(true)
        do {
            said = try await deliver(DiffCommentsText.message(sent, general: words)) ?? "Sent."
            list.removeAll { sent.contains($0) }
            if general == words { general = "" }
        } catch {
            failure = "Not sent. " + ((error as? DaemonError)?.message ?? error.localizedDescription)
        }
        onTheWay = nil
        changed?(true)
        sending = false
    }
}
