import Foundation

/// `GET /api/folders/new`: where a new folder for a project can go, and what it would be for one name.
/// The computer alone knows which names are free, so the app never makes one itself.
public struct NewFolderSpot: Decodable, Equatable, Sendable {
    public struct Place: Decodable, Equatable, Hashable, Identifiable, Sendable {
        public let path: String
        /// "~/code"
        public let display: String
        public var id: String { path }

        public init(path: String, display: String) { (self.path, self.display) = (path, display) }
    }

    /// The best first. Only without a parent in the question.
    public var parents: [Place]?
    /// The folder's own name, and its whole path. Nil without a name in the question.
    public var name: String?
    public var path: String?
    /// It is there already, empty: it is used, not made.
    public var exists: Bool?
    /// In a few words, with empty `parents`: why no folder can be made.
    public var why: String?
}

/// "New folder" of New project on one computer: the place, and the folder that the project's name makes there.
public struct ProjectNewFolder: Equatable, Sendable {
    public typealias Place = NewFolderSpot.Place

    /// What the computer is asked.
    public struct Ask: Codable, Hashable, Sendable {
        public let name: String
        public let parent: String
    }

    /// A folder that a start asked for. Until the computer answers it may be there, so no other one is asked
    /// for under the same name.
    public struct Pending: Codable, Equatable, Sendable {
        fileprivate let ask: Ask
        fileprivate let name: String
        fileprivate let path: String
    }

    public private(set) var places: [Place]
    public private(set) var place: Place
    private var asked: Ask?
    private var folder: ProjectFolders.Folder?
    private var problem: String?
    private var isThere = false
    private var pending: Pending?

    /// Nil when the computer has no place for one.
    public init?(_ spot: NewFolderSpot) {
        guard let places = spot.parents, let first = places.first else { return nil }
        (self.places, place) = (places, first)
    }

    public mutating func choose(_ place: Place) {
        if !places.contains(where: { $0.path == place.path }) { places.append(place) }
        self.place = place
    }

    /// The question for this name; nil without one.
    public func ask(_ name: String) -> Ask? { name.trimmed.nonEmpty.map { Ask(name: $0, parent: place.path) } }

    /// The folder of this name, once the computer said it for the place that is chosen now.
    public func folder(_ name: String) -> ProjectFolders.Folder? {
        if let pending, pending.ask == ask(name) { return Self.folder(pending.path, pending.name, in: pending.ask.parent) }
        return isAnswered(name) ? folder : nil
    }

    private static func folder(_ path: String, _ name: String, in parent: String) -> ProjectFolders.Folder {
        ProjectFolders.Folder(path: path, use: .new(parent: parent, name: name))
    }

    /// An empty folder has the name: it is used.
    public func isUsed(_ name: String) -> Bool { isAnswered(name) && isThere }

    /// What a start with this name asks for.
    public func asks(_ name: String) -> Pending? {
        guard let ask = self.ask(name), let folder = self.folder(name), case let .new(_, made) = folder.use else { return nil }
        return Pending(ask: ask, name: made, path: folder.path)
    }

    /// The folder of a start without an answer so far; nil once it came.
    public mutating func wait(for pending: Pending?) {
        self.pending = pending
        if let parent = pending?.ask.parent, parent != place.path { choose(places.first { $0.path == parent } ?? Place(path: parent, display: ProjectFolders.display(parent))) }
    }

    /// Why this name makes no folder.
    public func problem(_ name: String) -> String? { folder(name) == nil && isAnswered(name) ? problem : nil }

    public func isAnswered(_ name: String) -> Bool { ask(name).map { $0 == asked || $0 == pending?.ask } ?? false }

    public mutating func take(_ spot: NewFolderSpot, for ask: Ask) {
        guard let name = spot.name, let path = spot.path else { return fail("The computer named no folder. Choose one.", for: ask) }
        (asked, problem, isThere) = (ask, nil, spot.exists == true)
        folder = Self.folder(path, name, in: ask.parent)
    }

    public mutating func fail(_ problem: String, for ask: Ask) { (asked, folder, self.problem, isThere) = (ask, nil, problem, false) }

    /// The disk has changed, or may have: ask again.
    public mutating func forget() { (asked, folder, problem, isThere) = (nil, nil, nil, false) }

    /// The computer's refusal in words for below the folder.
    public static func words(_ failure: FolderFailure, computer: String) -> String {
        switch failure.reason {
        case .badName: "A folder can't be called that. The name needs a letter or a digit."
        case .exists: "Folders with this name are there already. Take another name, or choose one of them."
        case .needsAccess: "\(computer) has not let Sheepdog use that place yet. Choose another one."
        case .outside: "That place is outside your project folders. Choose another one."
        case .inRepository: "That place is in a Git repository. Choose another one."
        case .badPath, .notAFolder, .failed: "No folder can be made there. Choose another place."
        }
    }

    /// Whether the computer can make one.
    public enum Offer: Equatable, Sendable {
        /// Its Sheepdog is older, or did not answer.
        case none
        /// It has no place, for this reason.
        case off(String)
        /// It is being asked. Nothing is guessed for a name meanwhile.
        case reading
        case ready(ProjectNewFolder)

        public init(_ spot: NewFolderSpot) {
            if let new = ProjectNewFolder(spot) { self = .ready(new) } else if let why = spot.why?.trimmed.nonEmpty { self = .off(why) } else { self = .none }
        }

        /// A name can make a folder there.
        public var isOffered: Bool {
            switch self {
            case .none, .off: false
            case .reading, .ready: true
            }
        }

        public var folder: ProjectNewFolder? { if case let .ready(new) = self { new } else { nil } }
    }
}

extension DaemonClient {
    /// Without `ask`: the places. It makes nothing.
    public func newFolderSpot(_ ask: ProjectNewFolder.Ask? = nil) async throws -> NewFolderSpot {
        let query = ask.map { [("parent", $0.parent), ("name", $0.name)] } ?? []
        return try await folderReply(NewFolderSpot.self, try filesRequest(encodedPath: "/api/folders/new", query: query))
    }
}
