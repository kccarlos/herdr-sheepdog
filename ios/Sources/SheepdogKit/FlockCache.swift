import Foundation

/// A computer's agents as the phone last saw them. To look at only: nothing is answered, sent or announced
/// from it.
public struct KeptFlock: Codable, Equatable, Sendable {
    /// When the computer last answered.
    public var asOf: Date
    public var agents: [Agent]

    public init(asOf: Date, agents: [Agent]) {
        self.asOf = asOf
        self.agents = agents
    }

    /// Those the list showed, in its order.
    public var shown: [Agent] { Flock(agents).running }

    /// Without what the list and an agent's page do not show while nothing answers.
    fileprivate var slim: KeptFlock {
        KeptFlock(asOf: asOf, agents: agents.map {
            var agent = $0
            agent.journal = nil
            agent.lastResult = nil
            agent.pullRequest = nil
            agent.call = nil
            agent.plan = nil
            return agent
        })
    }
}

/// One small file for each computer, under the same rules as `AgentChatCache`.
public final class FlockCache: @unchecked Sendable {
    private let directory: URL
    private let now: @Sendable () -> Date
    private let disk = DispatchQueue(label: "sheepdog.flock-cache")

    public init(directory: URL, now: @escaping @Sendable () -> Date = { Date() }) {
        self.directory = directory
        self.now = now
    }

    /// Application Support/AgentLists.
    public static var standardDirectory: URL? { KeptFiles.folder("AgentLists") }

    public func load(_ computer: String) -> KeptFlock? {
        disk.sync {
            guard let data = try? PrivateFile.read(file(computer)), let kept = try? JSONDecoder().decode(KeptFlock.self, from: data) else { return nil }
            guard now().timeIntervalSince(kept.asOf) < AgentChatCache.maxAge else {
                try? PrivateFile.write(nil, to: file(computer))
                return nil
            }
            return kept
        }
    }

    public func save(_ flock: KeptFlock, computer: String) {
        disk.async { [self] in
            // A time of its own for each date, not rounded: `Agent.firstSeen` tells two agents apart.
            guard let data = try? JSONEncoder().encode(flock.slim) else { return }
            try? PrivateFile.write(data, to: file(computer))
        }
    }

    public func forget(computer: String) {
        disk.async { [self] in try? PrivateFile.write(nil, to: file(computer)) }
    }

    public func flush() { disk.sync {} }

    private func file(_ computer: String) -> URL { directory.appendingPathComponent(KeptFiles.name(computer) + ".json") }
}

/// Each computer's list, for while it does not answer: in memory, and now and then on the disk.
@MainActor
public final class KeptFlocks {
    /// An agent can change each second: what came since is written when the app leaves the screen.
    static let writeEvery: TimeInterval = 60

    private let cache: FlockCache?
    private var kept: [String: KeptFlock] = [:]
    private var onDisk: [String: KeptFlock] = [:]
    /// The disk has none.
    private var missing: Set<String> = []

    public init(cache: FlockCache?) { self.cache = cache }

    public func flock(_ computer: String) -> KeptFlock? {
        if let flock = kept[computer] { return flock }
        guard !missing.contains(computer) else { return nil }
        guard let flock = cache?.load(computer) else {
            missing.insert(computer)
            return nil
        }
        kept[computer] = flock
        onDisk[computer] = flock
        return flock
    }

    /// The app is on the screen: what could not be read while the phone was locked can be now.
    public func opened() { missing = [] }

    /// The computer answered.
    public func answered(_ computer: String, agents: [Agent], at now: Date) {
        let next = KeptFlock(asOf: now, agents: agents)
        kept[computer] = next
        if let last = onDisk[computer], abs(now.timeIntervalSince(last.asOf)) < Self.writeEvery { return }
        write(next, computer)
    }

    /// The app leaves the screen: the time on the disk is the last one.
    public func flush() {
        for (computer, flock) in kept where onDisk[computer] != flock { write(flock, computer) }
    }

    /// What was asked for is on the disk.
    public func written() { cache?.flush() }

    public func forget(computer: String) {
        kept[computer] = nil
        onDisk[computer] = nil
        cache?.forget(computer: computer)
    }

    private func write(_ flock: KeptFlock, _ computer: String) {
        onDisk[computer] = flock
        cache?.save(flock, computer: computer)
    }
}
