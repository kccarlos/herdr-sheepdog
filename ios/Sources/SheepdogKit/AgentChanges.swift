import Foundation
import Observation
import UniformTypeIdentifiers

// Phase 4 of dev/design/0006-phone-terminal.md: attachments and the
// read-only changes view. Wire shapes are in dev/reference/ws-contract.md
// ("Attachments", "Changes").

/// One changed file (`GET /api/agents/{pane}/changes`).
public struct ChangedFile: Codable, Equatable, Hashable, Identifiable, Sendable {
    public var path: String
    public var oldPath: String?
    /// modified, added, deleted, renamed, typechange, untracked, conflicted.
    public var status: String
    public var added: Int
    public var deleted: Int
    public var binary: Bool?
    /// Changes when the file's diff does; nil from an older daemon.
    public var diffHash: String?

    public var id: String { path }
    public var isBinary: Bool { binary == true }

    /// The status in the words the list uses: "new" for a file git does not
    /// know yet, "conflict" for a merge in the way.
    public var statusWord: String {
        switch status {
        case "untracked", "added": "new"
        case "conflicted": "conflict"
        default: status
        }
    }

    /// The line under the name: "auth · modified", "docs/reports · new",
    /// "from web/signin.tsx" for a rename, just the status at the top level.
    public var detailLine: String {
        if let oldPath { return "from \(oldPath)" }
        return [folder, statusWord].filter { !$0.isEmpty }.joined(separator: " · ")
    }

    /// The last path component.
    public var fileName: String { path.split(separator: "/").last.map(String.init) ?? path }
    /// The folder, "" at the top level.
    public var folder: String {
        guard let slash = path.lastIndex(of: "/") else { return "" }
        return String(path[..<slash])
    }

    public init(path: String, oldPath: String? = nil, status: String, added: Int = 0, deleted: Int = 0, binary: Bool? = nil, diffHash: String? = nil) {
        self.path = path
        self.oldPath = oldPath
        self.status = status
        self.added = added
        self.deleted = deleted
        self.binary = binary
        self.diffHash = diffHash
    }

    enum CodingKeys: String, CodingKey {
        case path, status, added, deleted, binary
        case oldPath = "old_path"
        case diffHash = "hash"
    }
}

/// The body of `GET /api/agents/{pane}/changes`.
public struct AgentChanges: Codable, Equatable, Sendable {
    public var repo: Bool
    /// no_cwd, not_repo or no_git when `repo` is false.
    public var reason: String?
    public var root: String?
    public var branch: String?
    public var files: [ChangedFile]
    public var added: Int
    public var deleted: Int
    public var truncated: Bool?
    public var hidden: Int
    /// The branch that "This branch" is against; nil when there is no such choice.
    public var base: String?

    enum CodingKeys: String, CodingKey { case repo, reason, root, branch, files, added, deleted, truncated, hidden, base }
    public init(from decoder: Decoder) throws {
        let values = try decoder.container(keyedBy: CodingKeys.self)
        repo = try values.decode(Bool.self, forKey: .repo)
        reason = try values.decodeIfPresent(String.self, forKey: .reason)
        root = try values.decodeIfPresent(String.self, forKey: .root)
        branch = try values.decodeIfPresent(String.self, forKey: .branch)
        files = try values.decodeIfPresent([ChangedFile].self, forKey: .files) ?? []
        added = try values.decodeIfPresent(Int.self, forKey: .added) ?? 0
        deleted = try values.decodeIfPresent(Int.self, forKey: .deleted) ?? 0
        truncated = try values.decodeIfPresent(Bool.self, forKey: .truncated)
        hidden = try values.decodeIfPresent(Int.self, forKey: .hidden) ?? 0
        base = try values.decodeIfPresent(String.self, forKey: .base)
    }

    public init(repo: Bool, reason: String? = nil, root: String? = nil, branch: String? = nil, files: [ChangedFile] = [], added: Int = 0, deleted: Int = 0, truncated: Bool? = nil, hidden: Int = 0, base: String? = nil) {
        self.repo = repo
        self.reason = reason
        self.root = root
        self.branch = branch
        self.files = files
        self.added = added
        self.deleted = deleted
        self.truncated = truncated
        self.hidden = hidden
        self.base = base
    }

    /// "fix-login · 3 files"
    public var summary: String {
        let count = files.count == 1 ? "1 file" : "\(files.count) files"
        if let branch, !branch.isEmpty { return "\(branch) · \(count)" }
        return count
    }

    /// The plain words for a folder without a repository.
    public var noRepoMessage: String {
        switch reason {
        case "no_git": return "git is not installed on your computer."
        case "no_cwd": return "This agent's folder is not known or no longer exists."
        default: return "This folder is not a git repository."
        }
    }
}

/// The two lists of Changes.
public enum ChangesScope: String, CaseIterable, Identifiable, Hashable, Sendable {
    case uncommitted, branch

    public var id: String { rawValue }
    public var title: String { self == .branch ? "This branch" : "Not committed" }

    var query: [URLQueryItem] { self == .branch ? [URLQueryItem(name: "view", value: "branch")] : [] }
}

/// What one reading of Changes got: what is not committed, and where the daemon names a base,
/// everything since the branch left it.
public struct ChangesRead: Equatable, Sendable {
    public var uncommitted: AgentChanges
    public var branch: AgentChanges?
    /// Why the branch's list could not be read.
    public var failure: String?

    public init(uncommitted: AgentChanges, branch: AgentChanges? = nil, failure: String? = nil) {
        self.uncommitted = uncommitted
        self.branch = branch
        self.failure = failure
    }

    @MainActor
    public static func read(_ fetch: @MainActor (ChangesScope) async throws -> AgentChanges) async throws -> ChangesRead {
        var got = ChangesRead(uncommitted: try await fetch(.uncommitted))
        guard got.base != nil else { return got }
        do {
            got.branch = try await fetch(.branch)
        } catch is CancellationError {
            throw CancellationError()
        } catch {
            got.failure = (error as? DaemonError)?.message ?? error.plainWords
        }
        return got
    }

    /// nil: there is no choice to show (no base, the base branch itself, or an older daemon).
    public var base: String? { uncommitted.repo ? uncommitted.base : nil }

    /// This branch's only when there is nothing not committed and the branch has something.
    public var opening: ChangesScope {
        base != nil && uncommitted.files.isEmpty && branch?.files.isEmpty == false ? .branch : .uncommitted
    }

    public func list(_ scope: ChangesScope) -> AgentChanges {
        scope == .branch ? branch ?? AgentChanges(repo: true, branch: uncommitted.branch) : uncommitted
    }

    public func emptyTitle(_ scope: ChangesScope) -> String {
        if base == nil { return "No changes yet" }
        if list(scope).hidden > 0 { return "No file to show" }
        return scope == .branch ? "No changes on this branch" : "Nothing to commit"
    }

    /// The words of a list with no file; each must be true of its case.
    public func emptyMessage(_ scope: ChangesScope) -> String {
        let shown = list(scope)
        let name = shown.branch.flatMap { $0.isEmpty ? nil : $0 }
        func hidden(_ count: Int) -> String { "\(count) hidden files excluded for safety." }
        guard let base else {
            return (name.map { "Nothing has changed on \($0) since the last commit." } ?? "Nothing has changed since the last commit.")
                + (shown.hidden > 0 ? " " + hidden(shown.hidden) : "")
        }
        if shown.hidden > 0 { return "No file to show. " + hidden(shown.hidden) }
        let here = name.map { " on \($0)" } ?? " here"
        if scope == .branch { return "Nothing\(here) differs from where it left \(base)." }
        let waiting = "Nothing\(here) is waiting to be committed."
        guard let branch else { return waiting }
        if !branch.files.isEmpty { return waiting + " What changed since it left \(base) is under This branch." }
        if branch.hidden > 0 { return waiting + " " + hidden(branch.hidden) }
        return "Nothing\(here) differs from where it left \(base), and nothing is waiting to be committed."
    }
}

/// The files marked as viewed, each with its diff's hash then: the mark goes when the diff
/// changes. In memory only.
@MainActor
@Observable
public final class ViewedFiles {
    private var marks: [[String]: String] = [:]

    public init() {}

    /// `place`: what tells this list from others (the computer, the repository, the base).
    public func contains(_ file: ChangedFile, at place: [String]) -> Bool {
        file.diffHash != nil && marks[place + [file.path]] == file.diffHash
    }

    public func toggle(_ file: ChangedFile, at place: [String]) {
        marks[place + [file.path]] = contains(file, at: place) ? nil : file.diffHash
    }
}

/// The body of `GET /api/agents/{pane}/changes/{path}`.
public struct FileDiff: Codable, Equatable, Sendable {
    public var path: String
    public var status: String
    public var binary: Bool?
    public var diff: String
    public var truncated: Bool?

    public init(path: String, status: String, binary: Bool? = nil, diff: String, truncated: Bool? = nil) {
        self.path = path
        self.status = status
        self.binary = binary
        self.diff = diff
        self.truncated = truncated
    }
}

/// The body of `POST /api/agents/{pane}/attachments`.
public struct AttachmentReply: Codable, Equatable, Sendable {
    /// The file's path on the computer, put into the prompt.
    public var path: String
    public var name: String
    public var bytes: Int
    public var type: String
}

public enum Attachments {
    /// The daemon's cap.
    public static let maxBytes = 20 << 20
    public static let tooBigMessage = "Too big (max 20 MB)"

    public struct LoadedFile: Equatable, Sendable {
        public let data: Data
        public let name: String
        public let mimeType: String

        public init(data: Data, name: String, mimeType: String) {
            self.data = data
            self.name = name
            self.mimeType = mimeType
        }
    }

    public enum LoadError: Error, Equatable, Sendable {
        case tooLarge
        case unreadable

        public var message: String {
            switch self {
            case .tooLarge: return Attachments.tooBigMessage
            case .unreadable: return "Could not read that file."
            }
        }
    }

    public static func loadFile(at url: URL, maxBytes: Int = Attachments.maxBytes) async -> Result<LoadedFile, LoadError> {
        await Task.detached(priority: .userInitiated) {
            let scoped = url.startAccessingSecurityScopedResource()
            defer { if scoped { url.stopAccessingSecurityScopedResource() } }
            if let values = try? url.resourceValues(forKeys: [.fileSizeKey]),
               let fileSize = values.fileSize,
               fileSize > maxBytes {
                return .failure(.tooLarge)
            }
            guard let data = try? Data(contentsOf: url, options: .mappedIfSafe) else {
                return .failure(.unreadable)
            }
            guard data.count <= maxBytes else {
                return .failure(.tooLarge)
            }
            let mime = UTType(filenameExtension: url.pathExtension)?.preferredMIMEType ?? "application/octet-stream"
            return .success(LoadedFile(data: data, name: url.lastPathComponent, mimeType: mime))
        }.value
    }

    /// `draft` with `path` added where a prompt reads it: after the text,
    /// on its own word.
    public static func inserting(_ path: String, into draft: String) -> String {
        if draft.isEmpty { return path + " " }
        let sep = draft.last?.isWhitespace == true ? "" : " "
        return draft + sep + path + " "
    }

    /// The words without the files that were uploaded for an agent that is not started yet
    /// (`attachments/new` on that computer): another computer does not have them.
    public static func withoutNewUploads(_ words: String) -> String {
        words.replacing(#/\S*/attachments/new/\S+[ ]?/#, with: "")
    }

    /// A multipart/form-data body with one `file` field.
    public static func multipartBody(data: Data, fileName: String, mimeType: String, boundary: String) -> Data {
        let safeName = fileName.replacingOccurrences(of: "\"", with: "").replacingOccurrences(of: "\r", with: "").replacingOccurrences(of: "\n", with: "")
        var body = Data()
        body.append(Data("--\(boundary)\r\n".utf8))
        body.append(Data("Content-Disposition: form-data; name=\"file\"; filename=\"\(safeName)\"\r\n".utf8))
        body.append(Data("Content-Type: \(mimeType)\r\n\r\n".utf8))
        body.append(data)
        body.append(Data("\r\n--\(boundary)--\r\n".utf8))
        return body
    }
}

extension DaemonClient {
    /// `GET /api/agents/{pane}/changes`.
    public func agentChanges(paneID: String, scope: ChangesScope = .uncommitted) async throws -> AgentChanges {
        let request = try request(encodedPath: DaemonClient.agentPath(paneID: paneID, suffix: "changes"), query: scope.query)
        let (data, response) = try await perform(request)
        try throwChangesRefusal(data: data, response: response)
        return try decodeAgentReply(AgentChanges.self, data: data, response: response, what: "the changes")
    }

    /// `GET /api/agents/{pane}/changes/{path}`.
    public func agentDiff(paneID: String, path: String, scope: ChangesScope = .uncommitted) async throws -> FileDiff {
        let escaped = Self.escapedFilePath(path)
        let request = try request(encodedPath: DaemonClient.agentPath(paneID: paneID, suffix: "changes/" + escaped), query: scope.query)
        let (data, response) = try await perform(request)
        try throwChangesRefusal(data: data, response: response)
        return try decodeAgentReply(FileDiff.self, data: data, response: response, what: "the diff")
    }

    /// `POST /api/agents/{pane}/attachments`, or `POST /api/attachments` for an agent that is not
    /// started yet (feature `new-agent-attachments`).
    public func uploadAttachment(paneID: String?, data: Data, fileName: String, mimeType: String) async throws -> AttachmentReply {
        guard data.count <= Attachments.maxBytes else {
            throw DaemonError.rejected(status: 413, message: Attachments.tooBigMessage)
        }
        let boundary = "sheepdog-\(UUID().uuidString)"
        let path = paneID.map { DaemonClient.agentPath(paneID: $0, suffix: "attachments") } ?? "/api/attachments"
        var request = try request(encodedPath: path, method: "POST")
        request.httpBody = Attachments.multipartBody(data: data, fileName: fileName, mimeType: mimeType, boundary: boundary)
        request.setValue("multipart/form-data; boundary=\(boundary)", forHTTPHeaderField: "Content-Type")
        request.timeoutInterval = 120
        let (body, response) = try await perform(request)
        if (response as? HTTPURLResponse)?.statusCode == 413 {
            throw DaemonError.rejected(status: 413, message: Attachments.tooBigMessage)
        }
        return try decodeAgentReply(AttachmentReply.self, data: body, response: response, what: "the upload reply")
    }
}

extension ComputerFleet {
    /// The file goes to the computer named, as the words to its agent do: never to the current one
    /// because that computer is gone.
    public func uploadAttachment(computer: String, paneID: String?, data: Data, fileName: String, mimeType: String) async throws -> AttachmentReply {
        guard let target = model(computer) else { throw DaemonError.malformed("that computer is not paired any more") }
        return try await target.request(as: DaemonClient.self) {
            try await $0.uploadAttachment(paneID: paneID, data: data, fileName: fileName, mimeType: mimeType)
        }
    }
}

private extension DaemonClient {
    func throwChangesRefusal(data: Data, response: URLResponse) throws {
        guard let http = response as? HTTPURLResponse, http.statusCode == 403,
              let object = (try? JSONSerialization.jsonObject(with: data)) as? [String: Any],
              let message = object["error"] as? String else { return }
        let problem = FileProblem(reason: object["reason"] as? String)
        throw FilesRefusal(status: http.statusCode, problem: problem, message: message)
    }
}

// MARK: - Diff

/// One line of a unified diff, ready to draw.
public struct DiffLine: Equatable, Identifiable, Sendable {
    public enum Kind: Equatable, Sendable {
        case hunk, context, added, removed, meta
    }

    /// A run of text; `changed` marks the words that differ from the
    /// paired line (the word highlight).
    public struct Segment: Equatable, Sendable {
        public var text: String
        public var changed: Bool
        public init(_ text: String, changed: Bool = false) {
            self.text = text
            self.changed = changed
        }
    }

    public var id: Int
    public var kind: Kind
    public var oldNumber: Int?
    public var newNumber: Int?
    /// Of a removed line: the new side's line it stood before.
    public var before: Int?
    public var segments: [Segment]

    public var text: String { segments.map(\.text).joined() }
}

public enum DiffParser {
    /// Parses git's unified diff for one file: the file header lines are
    /// dropped, hunk headers kept, and each removed line paired with the
    /// added line at the same place in its run gets word highlights.
    public static func parse(_ diff: String) -> [DiffLine] {
        var lines: [DiffLine] = []
        var oldNo = 0, newNo = 0
        var inHunk = false
        var removed: [Int] = [], added: [Int] = []

        func flushPairs() {
            for (r, a) in zip(removed, added) {
                let (old, new) = wordHighlights(lines[r].text, lines[a].text)
                lines[r].segments = old
                lines[a].segments = new
            }
            removed.removeAll()
            added.removeAll()
        }

        // By scalars: a joiner or an accent at the start of a line makes one letter with
        // its sign, and "\r\n" is one too, so that a line would be lost.
        for raw in diff.unicodeScalars.split(separator: "\n", omittingEmptySubsequences: false) {
            var line = String(raw)
            if line.unicodeScalars.last == "\r" { line.unicodeScalars.removeLast() }
            var text = line
            if !text.isEmpty { text.unicodeScalars.removeFirst() }
            if line.hasPrefix("@@") {
                flushPairs()
                inHunk = true
                (oldNo, newNo) = hunkStarts(line)
                lines.append(DiffLine(id: lines.count, kind: .hunk, segments: [.init(line)]))
                continue
            }
            guard inHunk else { continue }
            switch line.unicodeScalars.first {
            case "+":
                lines.append(DiffLine(id: lines.count, kind: .added, newNumber: newNo, segments: [.init(text)]))
                added.append(lines.count - 1)
                newNo += 1
            case "-":
                if !added.isEmpty { flushPairs() }
                lines.append(DiffLine(id: lines.count, kind: .removed, oldNumber: oldNo, before: newNo, segments: [.init(text)]))
                removed.append(lines.count - 1)
                oldNo += 1
            case " ":
                flushPairs()
                lines.append(DiffLine(id: lines.count, kind: .context, oldNumber: oldNo, newNumber: newNo, segments: [.init(text)]))
                oldNo += 1
                newNo += 1
            case "\\":
                lines.append(DiffLine(id: lines.count, kind: .meta, segments: [.init(String(line.dropFirst(2)))]))
            default:
                // The empty string after the final newline, or a new file
                // header in a multi-file diff.
                flushPairs()
                if line.hasPrefix("diff ") { inHunk = false }
            }
        }
        flushPairs()
        return lines
    }

    /// "@@ -88,6 +88,8 @@" → (88, 88).
    static func hunkStarts(_ header: String) -> (Int, Int) {
        var old = 0, new = 0
        for part in header.split(separator: " ") {
            if part.hasPrefix("-"), let n = Int(part.dropFirst().split(separator: ",").first ?? "") { old = n }
            if part.hasPrefix("+"), let n = Int(part.dropFirst().split(separator: ",").first ?? "") { new = n }
        }
        return (old, new)
    }

    /// The line that a hunk header's part begins at, in the new file when it has one.
    public static func firstLine(_ header: String) -> Int {
        let (old, new) = hunkStarts(header)
        return new > 0 ? new : old
    }

    /// Splits into words and the runs between them.
    static func tokens(_ s: String) -> [String] {
        var out: [String] = []
        var current = ""
        var currentIsWord: Bool?
        for ch in s {
            let isWord = ch.isLetter || ch.isNumber || ch == "_"
            if isWord, currentIsWord == true {
                current.append(ch)
            } else {
                if !current.isEmpty { out.append(current) }
                current = String(ch)
                currentIsWord = isWord
            }
        }
        if !current.isEmpty { out.append(current) }
        return out
    }

    /// The changed middle of two lines, by tokens: the common prefix and
    /// suffix stay plain, the rest is highlighted. Lines with nothing in
    /// common are left plain (the whole-line tint says enough).
    public static func wordHighlights(_ old: String, _ new: String) -> ([DiffLine.Segment], [DiffLine.Segment]) {
        let a = tokens(old), b = tokens(new)
        var prefix = 0
        while prefix < a.count, prefix < b.count, a[prefix] == b[prefix] { prefix += 1 }
        var suffix = 0
        while suffix < a.count - prefix, suffix < b.count - prefix, a[a.count - 1 - suffix] == b[b.count - 1 - suffix] { suffix += 1 }
        if prefix == 0 && suffix == 0 { return ([.init(old)], [.init(new)]) }
        func split(_ t: [String]) -> [DiffLine.Segment] {
            let head = t[..<prefix].joined()
            let mid = t[prefix ..< (t.count - suffix)].joined()
            let tail = t[(t.count - suffix)...].joined()
            return [DiffLine.Segment(head), DiffLine.Segment(mid, changed: true), DiffLine.Segment(tail)].filter { !$0.text.isEmpty }
        }
        return (split(a), split(b))
    }
}
