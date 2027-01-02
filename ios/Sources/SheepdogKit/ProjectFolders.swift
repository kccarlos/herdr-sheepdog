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
        public var isTaken: Bool {
            switch use {
            case .free, .agent: false
            case .project, .factory: true
            }
        }

        /// Under its name.
        public var detail: String {
            switch use {
            case .free: display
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

    /// The folder for a project that the owner chose none for: the free one with the project's name, else the
    /// free one used last. Nil: the owner chooses.
    public func guess(name: String, recent: [String]) -> Folder? {
        let open = free.filter { $0.use == .free }
        let wanted = Self.plain(name)
        if !wanted.isEmpty, let same = open.first(where: { Self.plain($0.name) == wanted }) { return same }
        return recent.lazy.compactMap { path in open.first { $0.path == path } }.first
    }

    /// The folder of a new project on one computer: guessed, until the owner chooses one or starts.
    public struct Choice: Equatable, Sendable {
        public private(set) var folder: Folder?
        /// No guess replaces it: the owner chose it, or something was started in it. A start without an
        /// answer may have made the project, and its next try must name the same folder.
        public private(set) var isFixed = false
        private var guessedFor: String?

        public init() {}

        public mutating func pick(_ folder: Folder) { (self.folder, isFixed) = (folder, true) }
        public mutating func start() { isFixed = folder != nil }

        /// The name changed since the last guess: the next one waits until typing pauses.
        public func isTyping(_ name: String) -> Bool { !isFixed && guessedFor != nil && guessedFor != name }

        /// False while the next guess would bring another folder than the one that is shown.
        public func isSettled(_ name: String, in all: ProjectFolders?, recent: [String]) -> Bool {
            guard !isFixed, let all else { return true }
            return all.guess(name: name, recent: recent) == folder
        }

        /// True when it is another folder now.
        public mutating func guess(_ name: String, in all: ProjectFolders, recent: [String]) -> Bool {
            guard !isFixed else { return false }
            guessedFor = name
            let next = all.guess(name: name, recent: recent)
            defer { folder = next }
            return next != folder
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
