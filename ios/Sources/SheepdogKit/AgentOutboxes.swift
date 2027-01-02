import Foundation
import Observation

/// How a message travels to its agent. The app's goes through the computer's `ActionRunner`
/// (`ComputerModel.courier`).
public struct OutboxCourier {
    /// The chat's last line now; nil when it cannot be read.
    public var lastLine: @MainActor (OutboxPlace) async -> Int64?
    /// One request, with the message's id as its key.
    public var send: @MainActor (OutboxPlace, OutboxMessage) async throws -> Void
    /// The chat has the words, after this line.
    public var hasArrived: @MainActor (OutboxPlace, OutboxMessage, Int64) async -> Bool

    public init(lastLine: @escaping @MainActor (OutboxPlace) async -> Int64?,
                send: @escaping @MainActor (OutboxPlace, OutboxMessage) async throws -> Void,
                hasArrived: @escaping @MainActor (OutboxPlace, OutboxMessage, Int64) async -> Bool) {
        self.lastLine = lastLine
        self.send = send
        self.hasArrived = hasArrived
    }
}

extension OutboxCourier {
    /// Each message on its own computer, whichever is current.
    @MainActor
    public init(_ fleet: ComputerFleet) {
        func log(_ place: OutboxPlace) async -> AgentChatLog? {
            guard let model = fleet.model(place.computer) else { return nil }
            let pane = place.paneID
            guard let page = try? await model.actions.run("waited.chat:\(place.computer):\(pane)", ActionRunner.Kind(timeout: 3), as: DaemonClient.self, {
                try await $0.agentChat(paneID: pane)
            }) else { return nil }
            var log = AgentChatLog()
            log.apply(page, to: .newest)
            return log
        }
        self.init(
            lastLine: { await log($0)?.lastLine },
            send: { place, message in
                guard let model = fleet.model(place.computer) else { throw ComputerModel.Stale() }
                let (pane, text, seen) = (place.paneID, message.text, place.firstSeen)
                _ = try await model.actions.run(ActionRunner.Key.waited(place.computer, pane, message.id), .waited,
                                                as: DaemonClient.self, idempotencyKey: message.id) { try await $0.agentInput(paneID: pane, text: text, firstSeen: seen) }
            },
            hasArrived: { place, message, line in await log(place)?.hasWords(message.text, after: line) ?? false }
        )
    }
}

/// Every message that waits for a computer, on the disk and on its way. It decides when one goes: in
/// order for each agent, only while the app is open, only after a fresh answer of the computer, and
/// never twice. The words can be private: the file has complete protection and is left out of backups.
/// A message stays until it arrived or the user deletes it, or its computer is removed.
@MainActor
@Observable
public final class AgentOutboxes {
    /// The file, or a stand-in for the tests.
    public struct Disk {
        /// Nil: there is no file yet. Throws while the phone is locked.
        public var read: () throws -> Data?
        /// Nil removes the file.
        public var write: (Data?) throws -> Void

        public init(read: @escaping () throws -> Data?, write: @escaping (Data?) throws -> Void) {
            self.read = read
            self.write = write
        }

        public init(_ file: URL) {
            self.init(read: { try PrivateFile.read(file) }, write: { try PrivateFile.write($0, to: file) })
        }
    }

    /// Why a message was not taken: its words stay in the field.
    public enum Refusal: Error, Equatable {
        case notKept, full
        /// A command or a picture, also as the changed words of a message.
        case needs(OutboxNeeds)
    }

    private struct Entry: Codable, Equatable {
        var place: OutboxPlace
        var message: OutboxMessage
    }

    private struct Kept: Codable {
        /// A clock that is behind this went back.
        var at: Date
        var entries: [Entry]
    }

    private struct Answer: Equatable {
        var agents: [Agent]
        var questions: [PendingAction]
    }

    private var entries: [Entry] = []
    /// The last answer of each computer that is connected; none counts from before a break.
    private var answers: [String: Answer] = [:]
    private var links: [String: OutboxSituation.Link] = [:]
    private var editing: [OutboxPlace: String] = [:]
    /// The minute, for the lines that say how old a message is.
    private var minute: Date
    /// The app is open.
    @ObservationIgnored private var isOpen = true
    @ObservationIgnored private var loaded = false
    @ObservationIgnored private var unwritten = false
    @ObservationIgnored private var forgotten: Set<String> = []
    @ObservationIgnored private var latest: Date
    @ObservationIgnored private var onTheWay: [OutboxPlace: Task<Void, Never>] = [:]
    @ObservationIgnored private let disk: Disk?
    @ObservationIgnored private let now: () -> Date
    @ObservationIgnored public var courier: OutboxCourier?
    /// The computer's state is worth reading again.
    @ObservationIgnored public var onTried: ((OutboxPlace) -> Void)?

    /// Application Support/outbox.json.
    public static var standardFile: URL? {
        let folder = try? FileManager.default.url(for: .applicationSupportDirectory, in: .userDomainMask, appropriateFor: nil, create: true)
        return folder?.appendingPathComponent("outbox.json")
    }

    /// Without a disk, the messages last as long as this object.
    public init(disk: Disk? = nil, now: @escaping () -> Date = Date.init) {
        self.disk = disk
        self.now = now
        latest = now()
        minute = now()
        load()
    }

    // MARK: - What the chat shows

    public func outbox(at place: OutboxPlace, computer name: String) -> AgentOutbox {
        let here = entries.filter { $0.place.computer == place.computer && $0.place.paneID == place.paneID }
        return AgentOutbox(here.filter { $0.place == place }.map(\.message), closed: here.filter { $0.place != place }.map(\.message),
                           situation: situation(at: place), computer: name, editing: editing[place], now: minute)
    }

    private func situation(at place: OutboxPlace) -> OutboxSituation {
        let link = links[place.computer] ?? .away
        guard link == .online else { return OutboxSituation(link: link) }
        guard let answer = answers[place.computer] else { return .away }
        return OutboxSituation(place, agents: answer.agents, questions: answer.questions)
    }

    /// Messages wait for this agent: the next one goes behind them.
    public func hasMessages(at place: OutboxPlace) -> Bool { entries.contains { $0.place == place } }

    public var isEmpty: Bool { entries.isEmpty }

    // MARK: - What the user does

    /// Keeps the words, and sends them as soon as it may. Throws when they could not be kept.
    public func add(_ text: String, to place: OutboxPlace) throws {
        load()
        // Without its own moment the agent could be any that the pane ever has.
        guard loaded, place.firstSeen != nil else { throw Refusal.notKept }
        if let needs = OutboxNeeds(text) { throw Refusal.needs(needs) }
        guard entries.filter({ $0.place == place }).count < AgentOutbox.limit else { throw Refusal.full }
        let before = entries
        entries.append(Entry(place: place, message: OutboxMessage(text: text.trimmed, written: now())))
        guard write() else {
            entries = before
            throw Refusal.notKept
        }
        // The lines never know less than the message: one from the future counts as old.
        minute = now()
        look()
    }

    /// False when the phone could not write it down: then it would come back.
    @discardableResult
    public func delete(_ id: String) -> Bool {
        guard let i = index(id), entries[i].message.state != .going else { return false }
        let before = entries
        entries.remove(at: i)
        guard write() else {
            entries = before
            return false
        }
        look()
        return true
    }

    /// Send, Send again, Try again: this one message, now. Only where its button stands.
    public func send(_ id: String) {
        guard let i = index(id) else { return }
        let place = entries[i].place
        tick()
        guard isOpen, onTheWay[place] == nil,
              let row = outbox(at: place, computer: "").waiting.first(where: { $0.id == id }), row.canSend,
              row.above.contains(where: { $0 != .terminal }) else { return }
        guard case .refused = entries[i].message.state else { return run(id, at: place, byUser: true) }
        // The computer typed nothing, and would repeat its old answer to the old id.
        let new = UUID().uuidString
        entries[i].message.id = new
        run(new, at: place, byUser: true)
    }

    /// The words of a message go back into the field; it keeps its place. Nil when it cannot be changed now.
    public func edit(_ id: String) -> String? {
        guard let i = index(id) else { return nil }
        let entry = entries[i]
        switch entry.message.state {
        case .waits, .refused: break
        case .going, .unsure: return nil
        }
        editing[entry.place] = id
        return entry.message.text
    }

    public func isEditing(at place: OutboxPlace) -> Bool { editing[place] != nil }

    /// The changed words, in the same place among the others: another message, written now.
    public func finishEdit(_ text: String, at place: OutboxPlace) throws {
        guard let id = editing[place], let i = index(id) else {
            editing[place] = nil
            return try add(text, to: place)
        }
        if let needs = OutboxNeeds(text) { throw Refusal.needs(needs) }
        let before = entries
        entries[i].message = OutboxMessage(text: text.trimmed, written: now())
        guard write() else {
            entries = before
            throw Refusal.notKept
        }
        editing[place] = nil
        minute = now()
        look()
    }

    /// It is as it was.
    public func cancelEdit(at place: OutboxPlace) {
        guard editing[place] != nil else { return }
        editing[place] = nil
        look()
    }

    /// The computer was removed from the app.
    public func forget(computer: String) {
        load()
        forgotten.insert(computer)
        entries.removeAll { $0.place.computer == computer }
        editing = editing.filter { $0.key.computer != computer }
        answers[computer] = nil
        links[computer] = nil
        write()
    }

    // MARK: - What the app hears

    /// The link of a computer. What it said before a break decides nothing after it.
    public func link(_ computer: String, is next: OutboxSituation.Link) {
        if next != .online, answers[computer] != nil { answers[computer] = nil }
        if links[computer] != next { links[computer] = next }
        look()
    }

    /// The computer answered with its state now.
    public func answered(_ computer: String, agents: [Agent], questions: [PendingAction]) {
        forgotten.remove(computer)
        let answer = Answer(agents: agents, questions: questions)
        if answers[computer] != answer { answers[computer] = answer }
        look()
    }

    /// The app is on the screen, or left it. An answer from before it left is not fresh.
    public func open(_ open: Bool) {
        isOpen = open
        if !open {
            if !answers.isEmpty { answers = [:] }
            if unwritten { write() }
        }
        load()
        look()
    }

    /// Time went by: the lines say how old a message is, and one can get too old to go by itself.
    public func tick() {
        let time = now()
        // A little is the phone putting its clock right.
        let wentBack = time < latest.addingTimeInterval(-60)
        latest = time
        var changed = false
        for i in entries.indices where entries[i].message.state == .waits && !entries[i].message.isLate {
            if wentBack || entries[i].message.isOld(time) {
                entries[i].message.isLate = true
                changed = true
            }
        }
        if changed { write() }
        if !entries.isEmpty, changed || abs(time.timeIntervalSince(minute)) >= 10 { minute = time }
    }

    // MARK: - On its way

    private func look() {
        tick()
        guard isOpen else { return }
        for place in Set(entries.map(\.place)) where onTheWay[place] == nil {
            if let next = nextMessage(at: place) { run(next.id, at: place) }
        }
    }

    private func nextMessage(at place: OutboxPlace) -> OutboxMessage? {
        var box = outbox(at: place, computer: "")
        box.now = now()
        return box.next
    }

    private func run(_ id: String, at place: OutboxPlace, byUser: Bool = false) {
        guard let courier, let was = message(id)?.state, begin(id) else { return }
        onTheWay[place] = Task { [weak self] in
            await self?.carry(id, at: place, courier, was: was, byUser: byUser)
            self?.onTheWay[place] = nil
            self?.onTried?(place)
            self?.look()
        }
    }

    /// Written down as going before anything leaves the phone. What cannot be written does not go.
    private func begin(_ id: String) -> Bool {
        guard let i = index(id) else { return false }
        let before = entries[i].message.state
        entries[i].message.state = .going
        if write() { return true }
        entries[i].message.state = before
        return false
    }

    /// `was`: what it is again when nothing left the phone, so that one which asked does not go by itself.
    private func carry(_ id: String, at place: OutboxPlace, _ courier: OutboxCourier, was: OutboxMessage.State, byUser: Bool) async {
        guard let message = message(id) else { return }
        let line = await courier.lastLine(place)
        // That took a moment: the connection can have gone, the app have left the screen, or the agent
        // have closed, and another one can be in its pane. The daemon looks once more (`first_seen`).
        let now = situation(at: place)
        guard isOpen, now.link == .online, now.isHere, byUser || !(now.asks || now.holds) else { return end(id, was) }
        do {
            try await courier.send(place, message)
            end(id, nil)
        } catch {
            switch Self.outcome(of: error) {
            case .unsure:
                if let line, await courier.hasArrived(place, message, line) { end(id, nil) } else { end(id, .unsure) }
            case let other:
                // Nothing left the phone. Not again before the computer has said something new.
                if other == .waits { answers[place.computer] = nil }
                end(id, other == .waits ? was : other)
            }
        }
    }

    /// Nil: it arrived. A computer removed meanwhile took the message along.
    private func end(_ id: String, _ state: OutboxMessage.State?) {
        guard let i = index(id) else { return }
        if let state { entries[i].message.state = state } else { entries.remove(at: i) }
        // Not written: the disk still says going, and the next start of the app that it may have arrived.
        write()
    }

    /// What a failed try says about the message. Only a refusal is sure: with a 5xx the words can have been
    /// typed before something failed.
    nonisolated static func outcome(of error: Error) -> OutboxMessage.State {
        switch error as? DaemonError {
        case let .rejected(status, why)? where status < 500 && !why.trimmed.isEmpty: .refused(why: why.trimmed, status: status)
        // The connection ended before the request was made.
        case .untrusted?, .unauthorized?, .pairing?: .waits
        default: .unsure
        }
    }

    /// Nothing is on its way any more, for the tests.
    func settled() async {
        while let task = onTheWay.values.first { await task.value }
    }

    // MARK: - On the disk

    private func index(_ id: String) -> Int? { entries.firstIndex { $0.message.id == id } }
    private func message(_ id: String) -> OutboxMessage? { index(id).map { entries[$0].message } }

    /// A file that cannot be read may only be locked: until it can, nothing is written over it.
    private func load() {
        guard !loaded else { return }
        guard let disk else {
            loaded = true
            return
        }
        let data: Data?
        do { data = try disk.read() } catch { return }
        loaded = true
        guard let data, let kept = try? JSONDecoder().decode(Kept.self, from: data) else { return }
        latest = max(latest, kept.at)
        entries = kept.entries.filter { !forgotten.contains($0.place.computer) }
        // The app ended between the request and its reply.
        for i in entries.indices where entries[i].message.state == .going { entries[i].message.state = .unsure }
        if entries.count != kept.entries.count { write() }
    }

    @discardableResult
    private func write() -> Bool {
        unwritten = true
        guard loaded else { return false }
        do {
            try disk?.write(entries.isEmpty ? nil : try JSONEncoder().encode(Kept(at: now(), entries: entries)))
            unwritten = false
            return true
        } catch {
            return false
        }
    }
}

/// A file with the user's words: only readable while the phone is unlocked, and in no backup.
enum PrivateFile {
    /// Nil when there is none. Throws while it is locked.
    static func read(_ file: URL) throws -> Data? {
        do {
            return try Data(contentsOf: file)
        } catch let error as CocoaError where error.code == .fileReadNoSuchFile {
            return nil
        }
    }

    static func write(_ data: Data?, to file: URL) throws {
        guard let data else {
            if FileManager.default.fileExists(atPath: file.path) { try FileManager.default.removeItem(at: file) }
            return
        }
        try FileManager.default.createDirectory(at: file.deletingLastPathComponent(), withIntermediateDirectories: true)
        try data.write(to: file, options: [.atomic, .completeFileProtection])
        // An atomic write makes a new file: say it again each time.
        var file = file
        var values = URLResourceValues()
        values.isExcludedFromBackup = true
        try? file.setResourceValues(values)
    }
}
