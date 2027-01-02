import Foundation
import Observation

/// What the page Usage shows of one computer. It is kept with the computer, so that the numbers from
/// before stand there while new ones are read. It asks only when the page opens or the user taps; the
/// daemon starts each program once in 5 minutes at most.
@MainActor
@Observable
public final class PlanUsageBoard {
    public struct Source {
        public var programs: @MainActor () async throws -> [UsageProgram]
        public var read: @MainActor (String) async throws -> PlanUsage

        public init(programs: @escaping @MainActor () async throws -> [UsageProgram], read: @escaping @MainActor (String) async throws -> PlanUsage) {
            self.programs = programs
            self.read = read
        }
    }

    /// One program's block.
    public enum Block: Equatable {
        case reading
        /// `asOf`: the numbers are an hour old or more.
        case limits([PlanUsage.Limit], asOf: String?)
        /// No numbers, and why, in a sentence.
        case words(String)
        case failed
    }

    private struct Entry {
        var usage: PlanUsage?
        var readAt: Date?
        var reading = false
        var failed = false
    }

    /// Nil until the computer has said them.
    public private(set) var programs: [UsageProgram]?
    /// The list itself could not be read.
    public private(set) var failed = false
    private var entries: [String: Entry] = [:]
    /// Counts `forget`: an answer from before it is dropped.
    @ObservationIgnored private var turn = 0

    public init() {}

    /// The page opens. It goes on when the page closes: the daemon keeps the answer anyway.
    public func load(from source: Source, now: @escaping () -> Date = Date.init) {
        Task { await open(source, now: now) }
    }

    public func retry(_ kind: String, from source: Source, now: @escaping () -> Date = Date.init) {
        Task { await read(kind, source, now: now) }
    }

    /// Another computer answers from now on.
    public func forget() {
        turn += 1
        programs = nil
        failed = false
        entries = [:]
    }

    func open(_ source: Source, now: @escaping () -> Date = Date.init) async {
        let turn = turn
        failed = false
        let found = try? await source.programs()
        guard turn == self.turn else { return }
        guard let found else {
            failed = programs == nil
            return
        }
        programs = found
        let reads = found.map { program in Task { await self.read(program.kind, source, now: now) } }
        for read in reads { await read.value }
    }

    func read(_ kind: String, _ source: Source, now: @escaping () -> Date = Date.init) async {
        guard entries[kind]?.reading != true else { return }
        let turn = turn
        entries[kind, default: Entry()].reading = true
        let got = try? await source.read(kind)
        guard turn == self.turn else { return }
        var entry = entries[kind] ?? Entry()
        entry.reading = false
        if let got, got.failed != true {
            entry = Entry(usage: got, readAt: now())
        } else {
            entry.failed = true // the numbers from before stay
        }
        entries[kind] = entry
    }

    /// `computer` is its name. `offline`: it cannot be reached now.
    public func block(_ program: UsageProgram, computer: String, offline: Bool, clock: UsageClock) -> Block {
        let entry = entries[program.kind]
        if let usage = entry?.usage {
            let limits = usage.limits(clock)
            if !limits.isEmpty { return .limits(limits, asOf: usage.asOf(clock, read: entry?.readAt)) }
        }
        if offline { return .words(Self.waits(computer)) }
        guard let entry, !entry.reading else { return .reading }
        if entry.failed { return .failed }
        return .words(program.kind == "agy" ? "Not known. To see it here, install CodexBar on \(computer)." : "\(program.name) does not say what is left.")
    }

    public static func waits(_ computer: String) -> String { "Loads when \(computer) is connected." }
}
