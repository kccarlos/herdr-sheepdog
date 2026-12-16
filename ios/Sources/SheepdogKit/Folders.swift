import Foundation

// The folder picker (docs/dev/ws-contract.md "Folders"): New space, New
// agent and New shell browse the project roots one level at a time, check a
// pasted path, and make a new folder. The daemon decides what can be listed,
// used or made; the app only shows its answers and sends back the paths it
// gave (never a path built from a row).

/// `GET /api/folders`: the project roots.
public struct FolderRoots: Decodable, Equatable, Sendable {
    public struct Root: Decodable, Equatable, Sendable, Identifiable {
        public var name: String
        /// The real path; empty for a missing root.
        public var path: String
        /// "~/code".
        public var display: String
        /// The root does not resolve to a folder.
        public var missing: Bool?
        public var id: String { display }
        public var isMissing: Bool { missing == true }
    }

    public var roots: [Root]
    /// The phone shell is on.
    public var shell: Bool
    public var needsAccess: [SpacesView.NeedsAccess]?

    enum CodingKeys: String, CodingKey {
        case roots, shell
        case needsAccess = "needs_access"
    }
}

/// `GET /api/folders?path=`: one folder and its child folders. Every field
/// is optional: when macOS blocks the read, only `entries`, `truncated`
/// and `needs_access` come.
public struct FolderListing: Decodable, Equatable, Sendable {
    public struct Entry: Decodable, Equatable, Sendable, Identifiable {
        public var name: String
        /// The real path (a link's target, inside a root).
        public var path: String
        public var link: Bool?
        public var git: String?
        public var id: String { path }
        /// "repo" or "worktree".
        public var isRepo: Bool { git == "repo" || git == "worktree" }
    }

    public var path: String
    public var display: String
    public var name: String
    public var root: String
    /// nil at a root: Up goes back to the roots.
    public var parent: String?
    public var git: String?
    public var canStart: Bool
    public var canShell: Bool
    public var truncated: Bool
    public var needsAccess: [SpacesView.NeedsAccess]
    public var entries: [Entry]

    public var isRepo: Bool { git == "repo" || git == "worktree" }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        path = try c.decodeIfPresent(String.self, forKey: .path) ?? ""
        display = try c.decodeIfPresent(String.self, forKey: .display) ?? path
        name = try c.decodeIfPresent(String.self, forKey: .name) ?? ""
        root = try c.decodeIfPresent(String.self, forKey: .root) ?? ""
        parent = try c.decodeIfPresent(String.self, forKey: .parent)
        git = try c.decodeIfPresent(String.self, forKey: .git)
        canStart = try c.decodeIfPresent(Bool.self, forKey: .canStart) ?? false
        canShell = try c.decodeIfPresent(Bool.self, forKey: .canShell) ?? false
        truncated = try c.decodeIfPresent(Bool.self, forKey: .truncated) ?? false
        needsAccess = try c.decodeIfPresent([SpacesView.NeedsAccess].self, forKey: .needsAccess) ?? []
        entries = try c.decodeIfPresent([Entry].self, forKey: .entries) ?? []
    }

    enum CodingKeys: String, CodingKey {
        case path, display, name, root, parent, git, truncated, entries
        case canStart = "can_start"
        case canShell = "can_shell"
        case needsAccess = "needs_access"
    }
}

/// `POST /api/folders`'s answer.
public struct NewFolder: Decodable, Equatable, Sendable {
    public var path: String
    public var display: String
}

/// A refusal from the folder routes, by its fixed `reason`.
public struct FolderFailure: Error, Equatable, Sendable {
    public enum Reason: String, Sendable {
        case badPath = "bad_path"
        case badName = "bad_name"
        case badBody = "bad_body"
        case outside = "outside_projects"
        case needsAccess = "needs_access"
        case notAFolder = "not_a_folder"
        case exists
        case failed
    }

    public var reason: Reason
    public var status: Int
    public var message: String

    public init(reason: Reason, status: Int, message: String) {
        self.reason = reason
        self.status = status
        self.message = message
    }
}

/// The picker's rules and words.
public enum FolderPicker {
    public static let feature = "folders"
    public static let createFeature = "folders.create"

    /// What the chosen folder is for.
    public enum Purpose: String, Sendable, Hashable {
        case space, agent, shell

        public var title: String {
            switch self {
            case .space: "New space"
            case .agent: "New agent"
            case .shell: "New shell"
            }
        }
    }

    /// The daemon's rule for a new folder's name (`validFolderName`): one
    /// component, no / or \\, no control characters, no leading dot, at most
    /// 255 bytes. Checked on bytes and scalars, as Go does, not on Swift's
    /// characters (".\u{301}" starts with a dot there too).
    public static func validName(_ name: String) -> Bool {
        guard !name.isEmpty, name.utf8.count <= 255, name.utf8.first != UInt8(ascii: ".") else { return false }
        return !name.unicodeScalars.contains { $0 == "/" || $0 == "\\" || $0.properties.generalCategory == .control }
    }

    public static let nameHint = "Any name without / or \\, not starting with a dot."

    /// Why a typed name cannot be used; nil while empty or fine.
    public static func nameProblem(_ name: String) -> String? {
        guard !name.isEmpty, !validName(name) else { return nil }
        return name.utf8.count > 255 ? "A name is at most 255 bytes." : "A name can't contain / or \\ or start with a dot."
    }

    /// The daemon allows this folder for the purpose.
    public static func canUse(_ listing: FolderListing, _ purpose: Purpose) -> Bool {
        guard !listing.path.isEmpty else { return false }
        return purpose == .shell ? listing.canShell : listing.canStart
    }

    /// The bottom button: "Use blog-engine", "Open shell in ~/code".
    public static func useLabel(_ listing: FolderListing, _ purpose: Purpose) -> String {
        let label = listing.parent == nil ? listing.display : listing.name
        if purpose == .shell { return canUse(listing, purpose) ? "Open shell in \(label)" : "Open shell here" }
        return canUse(listing, purpose) ? "Use \(listing.name)" : "Use this folder"
    }

    /// The line above a button that is off.
    public static func useHint(_ listing: FolderListing, _ purpose: Purpose) -> String? {
        guard !listing.path.isEmpty, !canUse(listing, purpose) else { return nil }
        if purpose == .shell { return "The shell is off on this computer." }
        return listing.parent == nil ? "Pick a project inside \(listing.display)." : "This computer can't start agents here."
    }

    /// "New folder here": at a root or inside one, when the daemon makes
    /// folders and could read this one.
    public static func showsNewFolder(_ listing: FolderListing, create: Bool) -> Bool {
        create && !listing.path.isEmpty && listing.needsAccess.isEmpty
    }

    /// "~/code and ~/Documents", "~/code and 3 more".
    public static func rootsPhrase(_ roots: [FolderRoots.Root]) -> String {
        let names = roots.filter { !$0.isMissing }.map(\.display)
        switch names.count {
        case 0: return "your project folders"
        case 1: return names[0]
        case 2: return "\(names[0]) and \(names[1])"
        default: return "\(names[0]) and \(names.count - 1) more"
        }
    }

    /// Under the paste box, for a path the daemon would not open.
    public static func pasteError(_ failure: FolderFailure, roots: [FolderRoots.Root]) -> String {
        switch failure.reason {
        case .outside: return "That path is outside your project folders. Sheepdog only opens folders inside \(rootsPhrase(roots))."
        case .notAFolder: return "No folder at that path."
        case .badPath: return "Paste a full path starting with / or ~/."
        default: return "Couldn't check that path. Try again."
        }
    }

    /// A folder that could not be opened from the list.
    public static func browseError(_ failure: FolderFailure) -> (title: String, message: String) {
        switch failure.reason {
        case .notAFolder: return ("That folder is gone", "Go up and try again.")
        case .outside: return ("Not inside your project folders", "Sheepdog only opens folders inside your project folders.")
        default: return ("Couldn't open that folder", "Try again in a moment.")
        }
    }

    /// Under the new folder's name, when the daemon refused it.
    public static func createError(_ failure: FolderFailure, name: String, parent: String, computer: String) -> String {
        switch failure.reason {
        case .exists: return "\(name) already exists here. Open it, or pick another name."
        case .badName: return "A name can't contain / or \\ or start with a dot."
        case .outside: return "\(computer) refused: \(parent) is no longer inside your project folders there (settings changed). Nothing was created."
        case .notAFolder: return "That folder is gone. Go up and try again."
        case .needsAccess: return "macOS hasn't let Sheepdog into \(parent) on \(computer). Nothing was created."
        default: return "Couldn't make the folder. Try again."
        }
    }
}

/// Which answer the picker shows: only the latest request's. A paste is
/// checked while the list stays; it opens the folder when the daemon
/// accepts it and leaves an error under the box when not.
public struct FolderNavigator: Equatable, Sendable {
    public enum Request: Equatable, Sendable {
        case roots
        case open(String)
        case paste(String)
    }

    public enum Answer: Equatable, Sendable {
        case roots(FolderRoots)
        case folder(FolderListing)
        case refused(FolderFailure)
        /// Offline or slow, in the session's words.
        case failed(title: String, message: String)
    }

    public enum Screen: Equatable, Sendable {
        case loading
        case roots(FolderRoots)
        case folder(FolderListing)
        case failed(title: String, message: String)
    }

    public private(set) var screen: Screen = .loading
    public private(set) var pasteError: String?
    /// The roots last read, for the paste error's words.
    public private(set) var roots: [FolderRoots.Root] = []
    /// The last browse, for Try again.
    public private(set) var lastBrowse: Request = .roots
    private var count = 0
    private var browse = 0
    private var paste = 0
    private var pasted = ""

    public init() {}

    /// Starts a request; its answer goes to `finish` with this ticket.
    public mutating func begin(_ request: Request) -> Int {
        count += 1
        if case let .paste(path) = request {
            paste = count
            pasted = path
        } else {
            browse = count
            paste = 0
            lastBrowse = request
            screen = .loading
            pasteError = nil
        }
        return count
    }

    /// Applies an answer; false when a newer request replaced it.
    @discardableResult
    public mutating func finish(_ ticket: Int, _ answer: Answer) -> Bool {
        let isPaste = ticket == paste
        guard isPaste || ticket == browse else { return false }
        switch answer {
        case let .roots(r):
            roots = r.roots
            screen = .roots(r)
        case let .folder(listing):
            screen = .folder(listing)
            pasteError = nil
            // Retry and Try again now reload the pasted folder.
            if isPaste { browse = 0; lastBrowse = .open(listing.path.isEmpty ? pasted : listing.path) }
        case let .refused(failure) where isPaste:
            pasteError = FolderPicker.pasteError(failure, roots: roots)
        case let .refused(failure):
            let words = FolderPicker.browseError(failure)
            screen = .failed(title: words.title, message: words.message)
        case let .failed(title, message) where isPaste:
            pasteError = "\(title). \(message)"
        case let .failed(title, message):
            screen = .failed(title: title, message: message)
        }
        if isPaste { paste = 0 }
        return true
    }

    /// The user edited the path: its old error goes.
    public mutating func clearPasteError() { pasteError = nil }
}

/// + ▸ New shell ▸ Where: the spaces, the one the user was last in first.
public enum ShellWhere {
    public struct Row: Equatable, Sendable, Identifiable {
        public var name: String
        /// nil: the first project folder (the shell's old default).
        public var path: String?
        public var detail: String
        public var isDefault: Bool
        /// The space's id ("" for the project folder row).
        public var id: String
    }

    /// The default is the space of the last agent window opened, else the
    /// first space; with no space, one row for the first project folder.
    public static func rows(_ view: SpacesView, lastPane: String?) -> [Row] {
        let spaces = view.spaces.filter { !$0.path.isEmpty }
        guard !spaces.isEmpty else {
            return [Row(name: "Project folder", path: nil, detail: "Your first project folder", isDefault: true, id: "")]
        }
        let last = lastPane.flatMap { pane in spaces.firstIndex { $0.agents.contains { $0.paneID == pane } } }
        let first = last ?? 0
        let ordered = [spaces[first]] + spaces.enumerated().filter { $0.offset != first }.map(\.element)
        return ordered.enumerated().map { i, space in
            let where_ = display(space.path)
            return Row(name: space.name, path: space.path, detail: i == 0 && last != nil ? "\(where_) · you were last here" : where_, isDefault: i == 0, id: space.id)
        }
    }

    /// A computer's path with its home as ~ ("/Users/me/code" → "~/code").
    /// For reading only; the path sent is the daemon's.
    public static func display(_ path: String) -> String {
        let parts = path.split(separator: "/", omittingEmptySubsequences: false)
        guard parts.count >= 3, parts[0].isEmpty, parts[1] == "Users" || parts[1] == "home", !parts[2].isEmpty else { return path }
        return (["~"] + parts.dropFirst(3)).joined(separator: "/")
    }
}

extension NewAgentOptions {
    /// The folder the picker chose: its space when it has one, so the
    /// agent joins it instead of opening a second space there.
    public static func project(for listing: FolderListing, in view: SpacesView) -> Project {
        if let space = view.spaces.first(where: { $0.path == listing.path }) {
            return Project(name: space.name, path: space.path, open: true, git: space.git, space: space.id)
        }
        return Project(name: listing.name, path: listing.path, git: listing.isRepo)
    }
}

extension DaemonClient {
    /// `GET /api/folders` (nil) or `GET /api/folders?path=`.
    func folderRequest(path: String?) throws -> URLRequest {
        try filesRequest(encodedPath: "/api/folders", query: path.map { [("path", $0)] } ?? [])
    }

    /// `GET /api/folders`: the project roots.
    public func folderRoots() async throws -> FolderRoots {
        try await folderReply(FolderRoots.self, try folderRequest(path: nil))
    }

    /// `GET /api/folders?path=`: a path the daemon gave, or one typed in.
    public func folder(path: String) async throws -> FolderListing {
        try await folderReply(FolderListing.self, try folderRequest(path: path))
    }

    /// `POST /api/folders`: a new empty folder in `parent`.
    public func newFolder(parent: String, name: String) async throws -> NewFolder {
        let body = try JSONSerialization.data(withJSONObject: ["parent": parent, "name": name])
        return try await folderReply(NewFolder.self, try request(encodedPath: "/api/folders", method: "POST", body: body))
    }

    private func folderReply<T: Decodable>(_ type: T.Type, _ request: URLRequest) async throws -> T {
        let (data, response) = try await perform(request)
        guard let http = response as? HTTPURLResponse else { throw DaemonError.malformed("no HTTP response") }
        if http.statusCode == 401 { throw DaemonError.unauthorized(endpoint: endpoint.display) }
        guard (200 ..< 300).contains(http.statusCode) else {
            let object = (try? JSONSerialization.jsonObject(with: data)) as? [String: Any]
            let reason = (object?["reason"] as? String).flatMap(FolderFailure.Reason.init(rawValue:)) ?? .failed
            throw FolderFailure(reason: reason, status: http.statusCode, message: object?["error"] as? String ?? "")
        }
        do {
            return try DaemonClient.decoder.decode(T.self, from: data)
        } catch {
            throw DaemonError.malformed("the daemon's answer did not decode")
        }
    }
}
