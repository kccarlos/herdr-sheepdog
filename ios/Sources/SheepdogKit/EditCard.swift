import Foundation

/// What an answer says of the change that its card showed: the daemon takes it for
/// that change only.
public struct EditSeen: Equatable, Sendable {
    /// Nil: the card said that it cannot show it.
    public var hash: String?

    public init(_ edit: PendingEdit) { hash = edit.hash }

    var fields: [String: Any] { hash.map { ["edit_hash": $0] } ?? ["edit_seen": "unknown"] }
}

/// The words about a change, the same as on the web page (web/voice/edit.js).
public enum EditWords {
    public static let reading = "Reading the change…"
    public static let unknown = "Sheepdog can’t see this change here."
    public static let sensitive = "This file may hold passwords, so its lines are not shown here."
    public static let binary = "This file is not text, so there are no lines to show."
    public static let masked = "Something that looks like a key is hidden."
    public static let terminal = "Look in the terminal"
    public static let lost = "The change did not come."
    public static let changedRest = "The change is not the one you saw. This is the new one."
    public static let changed = "Nothing was sent. " + changedRest
    public static let unreadNow = "Nothing was sent. The change could not be read just now. Answer again."

    /// "59 more changed lines", "19 more lines" of a new file; without "more" when none of `all`
    /// stands above.
    public static func more(_ count: Int, of all: Int, isNew: Bool) -> String {
        "\(count.formatted()) \(count < all ? "more " : "")\(isNew ? "" : "changed ")line\(count == 1 ? "" : "s")"
    }

    /// A path with its folder on a line of its own.
    public static func folded(_ path: String) -> String {
        guard let slash = path.lastIndex(of: "/") else { return path }
        return "\(path[...slash])\n\(path[path.index(after: slash)...])"
    }

    /// A path that may end its line at any letter: broken as a word it gets a hyphen that is not in its name.
    public static func breakable(_ path: String) -> String { path.map(String.init).joined(separator: "\u{200B}") }

    /// The end of a change that is too long.
    public static func rest(shown: Int, of all: Int) -> String {
        "The rest is too long to show here. \(shown.formatted()) of \(all.formatted()) lines."
    }

    /// "Make this edit to webhook.ts?"
    public static func ask(_ files: [PendingEdit.File]) -> String {
        guard files.count == 1, let file = files.first else { return "Make these edits to \(files.count) files?" }
        return file.isNew ? "Create \(file.name)?" : "Make this edit to \(file.name)?"
    }
}

extension PendingEdit.File {
    public var name: String { path.split(separator: "/").last.map(String.init) ?? path }
    /// "src", empty at the top.
    public var folder: String { path.split(separator: "/").dropLast().joined(separator: "/") }
    public var isNew: Bool { status == "added" }

    /// Why its lines are not shown.
    public var notShown: String? {
        switch state {
        case .shown: nil
        case .sensitive: EditWords.sensitive
        case .binary: EditWords.binary
        }
    }

    /// "41 added, 23 removed", read aloud.
    public var spokenCounts: String {
        [added > 0 ? "\(added) added" : nil, deleted > 0 ? "\(deleted) removed" : nil].compactMap { $0 }.joined(separator: ", ")
    }
}

extension DiffLine {
    public var isChanged: Bool { kind == .added || kind == .removed }
}

/// How much of a change stands in its card: whole lines only, so that the answers
/// stay on the screen.
public enum EditFit {
    public static let phone = 8
    public static let pad = 14
    /// The change's width on the narrowest phones (375 points and less), and how many
    /// changed lines stand there.
    public static let narrow = 325.0
    public static let narrowChanged = 4
    /// Two rows are lower than the row that would lead to them.
    public static let slack = 2

    /// How many of `lines` fit: each takes as many rows as it wraps to at `columns`
    /// letters, a heading none. A heading with nothing under it does not stand.
    /// When all that is left takes `slack` rows or fewer, it stands there too: the row that leads
    /// to it ("1 more changed line") would be higher.
    public static func count(_ lines: [DiffLine], columns: Int, most: Int, mostChanged: Int = .max, slack: Int = 0) -> Int {
        var rows = 0, changed = 0, end = 0
        for (index, line) in lines.enumerated() {
            if line.kind != .hunk {
                rows += Self.rows(line, columns: columns)
                if line.isChanged { changed += 1 }
                if rows > most || changed > mostChanged { break }
                end = index + 1
            }
        }
        guard lines.prefix(end).contains(where: \.isChanged) else { return 0 }
        let rest = lines.dropFirst(end)
        let isShort = !rest.contains { $0.kind == .hunk } && rest.reduce(0) { $0 + Self.rows($1, columns: columns) } <= slack
        return isShort ? lines.count : end
    }

    private static func rows(_ line: DiffLine, columns: Int) -> Int {
        line.kind == .hunk ? 0 : max(1, (line.text.count + max(columns, 1) - 1) / max(columns, 1))
    }

    /// The rows left of `shown` lines when the change has to give `give` points. `more`: the height
    /// of the row "See all", which comes when they were all there.
    public static func rows(of shown: ArraySlice<DiffLine>, columns: Int, rowHeight: Double, give: Double, more: Double) -> Int {
        guard give.isFinite, rowHeight > 0 else { return 0 }
        let all = shown.reduce(0) { $0 + rows($1, columns: columns) }
        return max(0, Int(((Double(all) * rowHeight - give - more) / rowHeight).rounded(.down)))
    }
}

extension PendingAction {
    /// The question on its card. Of a change the daemon's sentence has the counts,
    /// which stand under it: here it is what the agent asks.
    public var cardQuestion: String {
        guard edit != nil, let question = question?.trimmed, let first = question.first else { return displaySummary }
        return "\(first.uppercased())\(question.dropFirst())\(question.hasSuffix("?") ? "" : "?")"
    }

    /// The file's name in the question, while its path is not known.
    public var editFileName: String? {
        guard let question else { return nil }
        for lead in ["this edit to ", "want to create ", "want to overwrite "] {
            if let range = question.range(of: lead) {
                let name = question[range.upperBound...].trimmingCharacters(in: CharacterSet(charactersIn: "? "))
                return name.isEmpty ? nil : name
            }
        }
        return nil
    }
}
