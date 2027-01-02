import Observation
import SheepdogKit
import SwiftUI

/// The background work of one agent's page: whether its list is open, and what was read of it
/// (dev/reference/ws-contract.md "What still runs"). Nothing is read while the list is closed, and nothing is
/// kept then.
@MainActor
@Observable
final class BackgroundWork {
    /// One entry, on a page of its own.
    struct Entry: Identifiable, Equatable { let id: String }

    private(set) var isOpen = false
    /// Nil until the first answer.
    private(set) var list: BackgroundList?
    /// It takes long enough to say so.
    private(set) var isReading = false
    private(set) var hasFailed = false
    /// Counts "Try again".
    private(set) var attempt = 0
    /// The page of an entry, over the open list.
    var entry: Entry?

    func open() { isOpen = true }

    func close() {
        isOpen = false
        list = nil
        isReading = false
        hasFailed = false
        entry = nil
    }

    func again() {
        hasFailed = false
        attempt += 1
    }

    /// Reads one entry, again every 5 seconds while it runs. False when the first try failed.
    func follow(_ id: String, _ read: @MainActor () async -> [RunningItem]?) async -> Bool {
        var isFirst = true
        repeat {
            let items = await read()
            guard !Task.isCancelled else { return true }
            if items == nil, isFirst { return false }
            isFirst = false
            if let items, var next = list {
                next.take(items.first { $0.id == id }, for: id)
                if next != list { list = next }
            }
            guard list?.item(id)?.state == .running else { return true }
            try? await Task.sleep(for: .seconds(5))
        } while !Task.isCancelled
        return true
    }

    /// Reads the list, and again every 5 seconds while something of it runs. The task ends with the list, when
    /// an entry lies over it, and while the app is not on the screen.
    func follow(_ read: @MainActor () async -> [RunningItem]?) async {
        repeat {
            await take(read)
            guard let list, list.counts.total > 0 else { return }
            try? await Task.sleep(for: .seconds(5))
        } while !Task.isCancelled
    }

    private func take(_ read: @MainActor () async -> [RunningItem]?) async {
        let slow = Task { [weak self] in
            try? await Task.sleep(for: .milliseconds(300))
            if !Task.isCancelled, let self, self.isOpen, self.list == nil { self.isReading = true }
        }
        let items = await read()
        slow.cancel()
        guard !Task.isCancelled, isOpen else { return }
        isReading = false
        // What was read stays when another try fails.
        guard let items else {
            if list == nil { hasFailed = true }
            return
        }
        hasFailed = false
        var next = list ?? BackgroundList(items)
        next.take(items)
        if next != list { list = next }
    }
}

/// What the bar and the list of an agent's page follow.
struct BackgroundWorkSource {
    let work: BackgroundWork
    let paneID: String
    /// Another agent in the same pane has its own.
    let firstSeen: Date?
    let state: Agent.State
    let stateSince: Date?
    /// What runs, as the list of agents has it. Nil when nothing does.
    let counts: RunningCounts?
    /// What failed after the last turn, when nothing runs.
    let failed: RunningCounts?
    let turnIsOver: Bool
    /// The computer's name.
    let computer: String
    let isOffline: Bool
    /// When its state was last live, without a connection.
    let asOf: Date?
    /// The whole list, or the entry with this id alone.
    let read: @MainActor (String?) async -> [RunningItem]?

    /// By the clock of now, or as it was last seen.
    func clock(_ date: Date) -> WordClock { WordClock(now: isOffline ? asOf ?? date : date) }

    /// Each change of it is a reason to read the list again.
    struct Moment: Equatable {
        var paneID: String
        var state: Agent.State
        var since: Date?
        var counts: RunningCounts?
        var failed: RunningCounts?
        var attempt: Int
        var isRead: Bool
    }

    @MainActor func moment(isActive: Bool) -> Moment {
        Moment(paneID: paneID, state: state, since: stateSince, counts: counts, failed: failed, attempt: work.attempt, isRead: work.isOpen && work.entry == nil && !isOffline && isActive)
    }

    /// Its part of the bar under the title.
    struct Part: Equatable {
        var words: String
        /// Beside a plan.
        var short: String
        var sign: ProjectSign
        var spoken: String { words == BackgroundWords.title ? words : "\(words). Show background work" }
    }

    /// Nil for no part. Without a connection only a list that is open stays.
    @MainActor var part: Part? {
        if isOffline {
            guard work.isOpen else { return nil }
            let words = work.list.flatMap { $0.counts.total > 0 ? $0.counts.things : nil } ?? BackgroundWords.title
            return Part(words: words, short: words, sign: .idle)
        }
        if let counts { return Part(words: counts.words(still: turnIsOver), short: counts.short(still: turnIsOver), sign: .working(0)) }
        if let failed { return Part(words: failed.failedWords, short: failed.failedShort, sign: .failed) }
        return work.isOpen ? Part(words: BackgroundWords.title, short: BackgroundWords.title, sign: .idle) : nil
    }
}

extension SessionViewModel {
    /// Whether the computer the voice is on says what an agent still runs.
    var runningAvailable: Bool {
        if let demo { return demo.board == .running }
        return DaemonFeatureSupport.has(RunningCounts.feature, handshake: linkModel.handshake,
                                        helloFeatures: linkModel.hello?.features,
                                        remembered: fleet.current?.features)
    }

    /// The same for an agent's own computer, once it has said what it has.
    func runningOffered(on computer: String) async -> Bool {
        guard computer != currentComputerID else { return runningAvailable }
        guard let other = session(computer) else { return false }
        await learnHello(other)
        return (other.hello?.features ?? other.features ?? []).contains(RunningCounts.feature)
    }

    /// `id` is another computer's, nil for the current one.
    func backgroundWorkSource(_ agent: Agent, computer id: String?, work: BackgroundWork, isOffline: Bool, asOf: Date?) -> BackgroundWorkSource {
        let pane = agent.paneID, owner = id
        return BackgroundWorkSource(work: work, paneID: pane, firstSeen: agent.firstSeen, state: agent.state, stateSince: agent.stateSince,
                                    counts: agent.shownRunning, failed: agent.shownFailed, turnIsOver: agent.turnIsOver, computer: computerName(id),
                                    isOffline: isOffline, asOf: asOf) { [weak self] id in
            guard let self else { return nil }
            let computer = owner.map { self.fleet.model($0) } ?? self.fleet.current
            return try? await computer?.request(as: DaemonClient.self) { try await $0.agentRunning(paneID: pane, id: id) }
        }
    }
}
