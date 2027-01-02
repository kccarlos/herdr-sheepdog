import Foundation

/// The folders of a computer as the page "Folder" of New project lists them, and the one that is chosen
/// for the owner. Two projects never work in one folder.
public struct ProjectFolders: Equatable, Sendable {
    public enum Use: Equatable, Sendable {
        case free
        /// Only an agent works there: it can be chosen, but is never guessed.
        case agent(String)
        case project(String)
        case factory
        /// It is not there yet: the computer makes it with the project, in exactly this place and by this name.
        case new(parent: String, name: String)
    }

    public struct Folder: Equatable, Identifiable, Sendable {
        public let path: String
        public let use: Use

        public init(path: String, use: Use = .free) {
            self.path = path
            self.use = use
        }

        public var id: String { path }
        public var name: String { path.split(separator: "/").last.map(String.init) ?? path }
        /// "~/code/garden"
        public var display: String { ProjectFolders.display(path) }
        public var isNew: Bool { if case .new = use { true } else { false } }
        public var isTaken: Bool {
            switch use {
            case .free, .agent, .new: false
            case .project, .factory: true
            }
        }

        /// Under its name.
        public var detail: String {
            switch use {
            case .free, .new: display
            case let .agent(name): "\(display) · \(name) works here"
            case let .project(name): "\(name) works here"
            case .factory: "A factory project runs here"
            }
        }
    }

    public let free: [Folder]
    public let taken: [Folder]

    public init(spaces: SpacesView, projects: [ProjectHead], factory: [FactoryProjectHead]) {
        var owners: [String: Use] = [:]
        for folder in factory.filter({ $0.state != .finished }).compactMap(\.folder) { owners[FactoryNewProjectForm.normalizePath(folder)] = .factory }
        for head in projects where !head.archived && !head.folder.isEmpty { owners[FactoryNewProjectForm.normalizePath(head.folder)] = .project(head.name) }
        var agents: [String: String] = [:]
        for space in spaces.spaces {
            if let agent = space.agents.first?.name { agents[FactoryNewProjectForm.normalizePath(space.path)] = agent }
        }
        // A worktree is the copy that one agent or thread works in, no place for a project.
        let paths = spaces.spaces.filter { !$0.worktree }.map(\.path) + spaces.folders.map(\.path) + owners.keys.sorted()
        var seen: Set<String> = []
        let all = paths.map(FactoryNewProjectForm.normalizePath).filter { !$0.isEmpty && seen.insert($0).inserted }.map {
            Folder(path: $0, use: owners[$0] ?? agents[$0].map(Use.agent) ?? .free)
        }
        free = all.filter { $0.use == .free } + all.filter { if case .agent = $0.use { true } else { false } }
        taken = all.filter(\.isTaken)
    }

    public func folder(_ path: String) -> Folder? {
        let path = FactoryNewProjectForm.normalizePath(path)
        return (free + taken).first { $0.path == path }
    }

    /// The folder for a project that the owner chose none for. With a name: the free one that is called so, else
    /// a new one. The one used last has nothing to do with a name, so it is only for a project without one, or
    /// where no folder can be made. Nil: the owner chooses, or the computer was not heard yet.
    public func guess(name: String, recent: [String], new: ProjectNewFolder.Offer = .none) -> Folder? {
        if let same = named(name) { return same }
        if name.trimmed.nonEmpty != nil, new.isOffered { return new.folder?.folder(name) }
        let open = free.filter { $0.use == .free }
        return recent.lazy.compactMap { path in open.first { $0.path == path } }.first
    }

    private func named(_ name: String) -> Folder? {
        let wanted = Self.plain(name)
        return wanted.isEmpty ? nil : free.first { $0.use == .free && Self.plain($0.name) == wanted }
    }

    /// The folder of a new project on one computer: guessed, until the owner chooses one or starts.
    public struct Choice: Equatable, Sendable {
        public private(set) var folder: Folder?
        /// No guess replaces it: the owner chose it, or something was started in it. A start without an
        /// answer may have made the project, and its next try must name the same folder. A new folder stays
        /// that of its name instead (`ProjectNewFolder.Pending`).
        public private(set) var isFixed = false
        /// The owner chose "New folder": it goes with the name.
        public private(set) var wantsNew = false
        private var guessedFor: String?

        public init() {}

        public mutating func pick(_ folder: Folder) { (self.folder, isFixed, wantsNew) = (folder, true, false) }
        public mutating func pickNew() { (folder, isFixed, wantsNew, guessedFor) = (nil, false, true, nil) }
        public mutating func start() { if let folder, !folder.isNew { isFixed = true } }

        /// The computer refused the start, so nothing runs in a new folder: the name decides again. Only where an
        /// agent did not start the folder stays, and is the one to use. True when the computer has to be asked again.
        public mutating func refused(folder left: String?, code: String) -> Bool {
            guard let folder, folder.isNew else { return false }
            if code == "start_failed", let left {
                pick(Folder(path: left))
                return false
            }
            isFixed = false
            return true
        }

        /// The name changed since the last guess: the next one waits until typing pauses.
        public func isTyping(_ name: String) -> Bool { !isFixed && guessedFor != nil && guessedFor != name }

        /// Is a new folder what this name leads to?
        public func needsNew(_ name: String, in all: ProjectFolders?) -> Bool {
            guard !isFixed, name.trimmed.nonEmpty != nil else { return false }
            return wantsNew || all.map { $0.named(name) == nil } ?? false
        }

        /// False while the next guess would bring another folder than the one that is shown.
        public func isSettled(_ name: String, in all: ProjectFolders?, recent: [String], new: ProjectNewFolder.Offer = .none) -> Bool {
            guard !isFixed, let all else { return true }
            return next(name, all, recent, new) == folder
        }

        /// True when it is another folder now.
        public mutating func guess(_ name: String, in all: ProjectFolders, recent: [String], new: ProjectNewFolder.Offer = .none) -> Bool {
            guard !isFixed else { return false }
            guessedFor = name
            let next = next(name, all, recent, new)
            defer { folder = next }
            return next != folder
        }

        private func next(_ name: String, _ all: ProjectFolders, _ recent: [String], _ new: ProjectNewFolder.Offer) -> Folder? {
            wantsNew ? new.folder?.folder(name) : all.guess(name: name, recent: recent, new: new)
        }
    }

    /// "Pricing page", "pricing-page" and "pricing_page" are one name.
    static func plain(_ name: String) -> String {
        name.lowercased().filter { !$0.isWhitespace && $0 != "-" && $0 != "_" }
    }

    /// The home folder of a Mac or a Linux computer as "~".
    public static func display(_ path: String) -> String {
        let parts = path.split(separator: "/", omittingEmptySubsequences: true)
        guard path.hasPrefix("/"), parts.count > 1, ["Users", "home"].contains(parts[0]) else { return path }
        return (["~"] + parts.dropFirst(2)).joined(separator: "/")
    }
}
