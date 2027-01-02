import Foundation

// The row "Computer" of the sheets that start something: which computers it lists, why one cannot be
// used, and which one a sheet begins with. Pure, so each rule is tested without a screen.

/// The sheets that start something on one of the paired computers.
public enum StartSheet: String, CaseIterable, Sendable {
    case agent, project, factory
}

/// What a computer said that it can do. Silence is never read as "too old".
public struct StartFacts: Codable, Equatable, Sendable {
    /// An `/api/state` came from it.
    public var hasAnswered = false
    public var hasProjects = false
    public var version: String?
    /// What `/api/hello` or `bot-ready` listed; nil when neither was read.
    public var features: [String]?

    public init(hasAnswered: Bool = false, hasProjects: Bool = false, version: String? = nil, features: [String]? = nil) {
        self.hasAnswered = hasAnswered
        self.hasProjects = hasProjects
        self.version = version
        self.features = features
    }

    public func offers(_ feature: String) -> Bool { features?.contains(feature) == true }

    /// What is known now, else what the computer said the last time.
    public func filled(from before: StartFacts?) -> StartFacts {
        guard let before else { return self }
        guard hasAnswered else { return features == nil ? before : before.with(features) }
        return features == nil && version == before.version ? with(before.features) : self
    }

    private func with(_ features: [String]?) -> StartFacts {
        var facts = self
        facts.features = features
        return facts
    }

    /// The first release with projects.
    private static let projectsSince = [0, 2, 38]

    /// A release from before projects. A development build or an unreadable version is never called old.
    var isBeforeProjects: Bool {
        let parts = (version ?? "").trimmingPrefix("v").split(separator: ".", omittingEmptySubsequences: false)
        let numbers = parts.compactMap { Int($0) }
        return parts.count == 3 && numbers.count == 3 && numbers.lexicographicallyPrecedes(Self.projectsSince)
    }
}

/// A paired computer in the row's list.
public struct StartComputer: Equatable, Identifiable, Sendable {
    /// Why it cannot be used now.
    public enum Reason: Equatable, Sendable {
        case noNetwork, offline, update, restart, cannotStart, newerApp, notVerified, scanAgain, connecting

        /// Under its name in the list.
        public var words: String {
            switch self {
            case .noNetwork: "No network"
            case .offline: "Offline"
            case .update: "Update Sheepdog there"
            case .restart: "Restart Sheepdog there"
            case .cannotStart: "Can't start agents there"
            case .newerApp: "Needs a newer app"
            case .notVerified: "Not verified"
            case .scanAgain: "Scan again"
            case .connecting: "Connecting…"
            }
        }

        /// Under the row, when it is the chosen one.
        public func title(_ name: String) -> String {
            switch self {
            case .noNetwork: "This phone is offline"
            case .offline: "\(name) is offline"
            case .update: "Update Sheepdog on \(name)"
            case .restart: "Restart Sheepdog on \(name)"
            case .cannotStart: "\(name) can't start agents"
            case .newerApp: "\(name) needs a newer app"
            case .notVerified: "\(name) is not verified"
            case .scanAgain: "Scan \(name) again"
            case .connecting: "Connecting to \(name)…"
            }
        }
    }

    public let id: String
    public let name: String
    /// Nil: it can be used.
    public let reason: Reason?

    public init(id: String, name: String, reason: Reason? = nil) {
        self.id = id
        self.name = name
        self.reason = reason
    }

    public init(id: String, name: String, link: ComputerLink.State, facts: StartFacts, sheet: StartSheet) {
        self.init(id: id, name: name, reason: Self.reason(link, facts, sheet))
    }

    private static func reason(_ link: ComputerLink.State, _ facts: StartFacts, _ sheet: StartSheet) -> Reason? {
        switch link {
        case .noNetwork: return .noNetwork
        case .offline: return .offline
        // The first 30 s of an outage are no reason, as everywhere in the app.
        case let .connecting(_, outage) where outage?.long == true: return .offline
        case let .incompatible(message): return message == ProtocolHandshake.daemonTooOldMessage ? .update : .newerApp
        case .untrustedAnswer: return .notVerified
        case .refused: return .scanAgain
        case .idle, .connecting, .waiting, .online, .degraded: break
        }
        guard facts.hasAnswered else { return .connecting }
        switch sheet {
        case .project:
            return facts.hasProjects ? nil : facts.isBeforeProjects ? .update : .restart
        case .agent, .factory:
            return facts.features == nil || facts.offers(AgentAction.feature) ? nil : .cannotStart
        }
    }
}

public struct StartComputers: Equatable, Sendable {
    /// Every paired computer, in the order of the Agents page.
    public let all: [StartComputer]

    public init(_ all: [StartComputer]) { self.all = all }

    /// With one paired computer there is nothing to choose.
    public var hasRow: Bool { all.count > 1 }

    public func computer(_ id: String?) -> StartComputer? { all.first { $0.id == id } }

    /// The one a sheet opens with: where it last started something, else the current one, else the first
    /// that can be used. Is there none, the current one stands there with its reason.
    public func first(lastStarted: String?, current: String?) -> String? {
        let wanted = [computer(lastStarted), computer(current)].compactMap { $0 } + all
        return (wanted.first { $0.reason == nil } ?? computer(current) ?? all.first)?.id
    }

    /// Under the row, while the chosen one cannot be used.
    public struct Note: Equatable, Sendable {
        public let title: String
        public let text: String?
        public let reason: StartComputer.Reason
    }

    /// - Parameter goesBack: the row is on the page before.
    public func note(for id: String?, goesBack: Bool = false) -> Note? {
        guard let computer = computer(id), let reason = computer.reason else { return nil }
        let title = reason.title(computer.name)
        if reason == .connecting { return Note(title: title, text: nil, reason: reason) }
        let text = !hasRow ? "Your words stay."
            : !all.contains { $0.reason == nil } ? "None of your computers can be used now. Your words stay."
            : goesBack ? "Your words stay. Wait, or go back and choose another."
            : "Your words stay. Wait, or choose another computer."
        return Note(title: title, text: text, reason: reason)
    }
}

/// What the sheets remember between two times, on this device: where each of them last started something,
/// the folders used on each computer, and what each computer said it can do.
@MainActor
public final class StartMemory {
    private struct Kept: Codable, Equatable {
        /// By sheet.
        var last: [String: String] = [:]
        /// By computer, the newest first.
        var folders: [String: [String]] = [:]
        var facts: [String: StartFacts] = [:]
        /// By computer: the new folder that a start asked for, until an answer comes. Missing in what an older app kept.
        var newFolders: [String: ProjectNewFolder.Pending]?
    }

    public nonisolated static let key = "start.memory"
    static let folderLimit = 12

    private var kept: Kept { didSet { if kept != oldValue { defaults.set(try? JSONEncoder().encode(kept), forKey: Self.key) } } }
    private let defaults: UserDefaults
    /// The key of the last start of a project without an answer, also when its sheet was left: the same start
    /// again makes no second project.
    private var attempt: (what: String, key: String)?

    public init(defaults: UserDefaults) {
        self.defaults = defaults
        kept = defaults.data(forKey: Self.key).flatMap { try? JSONDecoder().decode(Kept.self, from: $0) } ?? Kept()
    }

    /// Something was started: only this is remembered, not what was merely chosen.
    public func started(_ sheet: StartSheet, on computer: String, folder: String?) {
        var next = kept
        next.last[sheet.rawValue] = computer
        if let folder = folder.map(FactoryNewProjectForm.normalizePath), !folder.isEmpty {
            next.folders[computer] = Array(([folder] + (next.folders[computer] ?? []).filter { $0 != folder }).prefix(Self.folderLimit))
        }
        kept = next
    }

    /// A project is asked for. The key is the one of before when that was the same and got no answer.
    public func asking(_ what: String, on computer: String, newFolder: ProjectNewFolder.Pending?) -> String {
        if let newFolder { kept.newFolders = (kept.newFolders ?? [:]).merging([computer: newFolder]) { $1 } }
        if let attempt, attempt.what == what { return attempt.key }
        let key = UUID().uuidString
        attempt = (what, key)
        return key
    }

    /// The computer answered that start, with a project or a refusal.
    public func answered(_ key: String, on computer: String, newFolder: ProjectNewFolder.Pending?) {
        if attempt?.key == key { attempt = nil }
        if let newFolder, kept.newFolders?[computer] == newFolder { kept.newFolders?[computer] = nil }
    }

    public func newFolder(on computer: String) -> ProjectNewFolder.Pending? { kept.newFolders?[computer] }

    public func last(_ sheet: StartSheet) -> String? { kept.last[sheet.rawValue] }
    public func folders(on computer: String) -> [String] { kept.folders[computer] ?? [] }
    public func facts(of computer: String) -> StartFacts? { kept.facts[computer] }

    public func said(_ facts: StartFacts, by computer: String) {
        guard facts.hasAnswered else { return }
        kept.facts[computer] = facts.filled(from: kept.facts[computer])
    }

    /// The computer is not paired any more.
    public func forget(computer: String) {
        var next = kept
        next.last = next.last.filter { $0.value != computer }
        next.folders[computer] = nil
        next.facts[computer] = nil
        next.newFolders?[computer] = nil
        kept = next
    }
}
