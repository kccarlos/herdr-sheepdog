import Foundation
import Observation

/// Which ready projects were opened: a green tick until then, a grey ring after. The computer keeps it for
/// all devices (`ProjectHead.opened`); what this one opened is kept here too, for a computer with an older
/// Sheepdog and one that did not answer.
@MainActor
@Observable
public final class ProjectsSeen {
    public static let shared = ProjectsSeen()
    static let key = "projects.readySeen"

    private var at: [String: Double]
    @ObservationIgnored private let defaults: UserDefaults

    public init(defaults: UserDefaults = .standard) {
        self.defaults = defaults
        at = defaults.dictionary(forKey: Self.key) as? [String: Double] ?? [:]
    }

    /// It is ready, and was not opened since, here or on another device.
    public func isNew(_ head: ProjectHead, on computer: String) -> Bool {
        guard head.isReady, !head.opened, let ready = head.readyAt else { return false }
        return (at["\(computer)|\(head.id)"] ?? 0) < ready.timeIntervalSince1970
    }

    public func opened(_ head: ProjectHead, on computer: String) {
        guard isNew(head, on: computer), let ready = head.readyAt else { return }
        at["\(computer)|\(head.id)"] = ready.timeIntervalSince1970
        defaults.set(at, forKey: Self.key)
    }
}

/// One computer's projects: the list from `/api/state`, the archive, and the whole of each project that
/// is open somewhere. A computer without the feature has none, and nothing of them is shown.
@MainActor
@Observable
public final class ProjectStore {
    /// The computer's Sheepdog has projects.
    public private(set) var isOffered = false
    /// Not archived, in the daemon's order.
    public private(set) var heads: [ProjectHead] = []
    public private(set) var archived: [ProjectHead] = []
    public private(set) var details: [String: ProjectDetail] = [:]
    /// Why a project could not be read, until it can be.
    public private(set) var problems: [String: String] = [:]
    /// Projects the computer no longer has.
    public private(set) var gone: Set<String> = []

    /// The least time between two reads of one project.
    static let pause: TimeInterval = 1
    /// Without an event for this long, an open project is read again.
    static let fallback: TimeInterval = 60

    @ObservationIgnored private weak var model: ComputerModel?
    @ObservationIgnored private let scheduler: LinkScheduler
    @ObservationIgnored private var readers: [String: Int] = [:]
    @ObservationIgnored private var lastRead: [String: Date] = [:]
    @ObservationIgnored private var planned: [String: LinkHandle] = [:]
    /// Counts the acts of each project: a read that began before one ended can be older than its answer.
    @ObservationIgnored private var acts: [String: Int] = [:]
    @ObservationIgnored private var knownIDs: Set<String>?
    /// The `readyAt` of each project that the computer was told is opened.
    @ObservationIgnored private var toldOpened: [String: Date] = [:]

    init(model: ComputerModel, scheduler: LinkScheduler) {
        self.model = model
        self.scheduler = scheduler
    }

    /// From the list, the archive, or its page.
    public func head(_ id: String) -> ProjectHead? {
        heads.first { $0.id == id } ?? archived.first { $0.id == id } ?? details[id]?.head
    }

    var computerName: String { model?.name ?? "your computer" }

    public var needsYou: [ProjectHead] { heads.filter(\.asksYou) }

    // MARK: - What the computer says

    /// `projects` of `/api/state`: nil without the feature.
    func apply(_ next: [ProjectHead]?) {
        guard let next else { return reset() }
        set(\.isOffered, true)
        let before = Dictionary(heads.map { ($0.id, $0) }, uniquingKeysWith: { first, _ in first })
        set(\.heads, next)
        for head in next where gone.contains(head.id) { gone.remove(head.id) }
        // A change that came without its event: the stream was down, or is closed to save data.
        for head in next where before[head.id] != nil && before[head.id] != head && details[head.id]?.head != head { changed(head.id) }
        let ids = Set(next.map(\.id))
        if ids != knownIDs {
            knownIDs = ids
            Task { await readArchive() }
        }
    }

    func reset() {
        for handle in planned.values { handle.cancel() }
        planned = [:]
        lastRead = [:]
        knownIDs = nil
        set(\.isOffered, false)
        set(\.heads, [])
        set(\.archived, [])
        set(\.details, [:])
        set(\.problems, [:])
        set(\.gone, [])
    }

    public func readArchive() async {
        guard isOffered, let list = try? await model?.request(as: ProjectRequests.self, { try await $0.projects() }), isOffered else { return }
        set(\.archived, list.archived)
    }

    /// `project.changed`. Only an open project is read, and at most once a second.
    func changed(_ id: String) {
        guard readers[id] != nil, planned[id] == nil else { return }
        let due = max(scheduler.now, (lastRead[id] ?? .distantPast).addingTimeInterval(Self.pause))
        planned[id] = scheduler.schedule(at: due) { [weak self] in
            self?.planned[id] = nil
            Task { await self?.read(id) }
        }
    }

    /// Keeps a project up to date until the task is cancelled: its page is on the screen.
    public func follow(_ id: String) async {
        readers[id, default: 0] += 1
        defer {
            let left = (readers[id] ?? 1) - 1
            readers[id] = left > 0 ? left : nil
            if left <= 0 { planned.removeValue(forKey: id)?.cancel() }
        }
        while !Task.isCancelled {
            await read(id)
            try? await Task.sleep(for: .seconds(Self.fallback))
        }
    }

    /// - Returns: whether what the page shows now is the computer's answer to this.
    @discardableResult
    public func read(_ id: String) async -> Bool {
        guard let model else { return false }
        lastRead[id] = scheduler.now
        let act = acts[id] ?? 0
        do {
            let detail = try await model.request(as: ProjectRequests.self) { try await $0.project(id) }
            guard act == acts[id] ?? 0 else {
                changed(id)
                return false
            }
            take(detail)
            return true
        } catch let refusal as ProjectRefusal where refusal.code == "unknown_project" {
            gone.insert(id)
            details[id] = nil
            return true
        } catch is CancellationError {
        } catch is ComputerModel.Stale {
        } catch {
            // What is shown stays, and the page says that it is not the newest only when it has nothing.
            if details[id] == nil { problems[id] = words(error) }
            if readers[id] != nil { planLater(id) }
        }
        return false
    }

    /// The computer did not answer: the link finds it again by itself, and then the page is read.
    private func planLater(_ id: String) {
        guard planned[id] == nil else { return }
        planned[id] = scheduler.schedule(at: scheduler.now.addingTimeInterval(4)) { [weak self] in
            self?.planned[id] = nil
            Task { await self?.read(id) }
        }
    }

    private func take(_ detail: ProjectDetail) {
        let id = detail.head.id
        if details[id] != detail { details[id] = detail }
        if problems[id] != nil { problems[id] = nil }
        place(detail.head)
    }

    /// The list and the page say the same: what a page learned first goes into the list.
    private func place(_ head: ProjectHead) {
        guard isOffered else { return }
        if head.archived {
            set(\.heads, heads.filter { $0.id != head.id })
            if let index = archived.firstIndex(where: { $0.id == head.id }) {
                if archived[index] != head { archived[index] = head }
            } else {
                archived.insert(head, at: 0)
            }
        } else {
            set(\.archived, archived.filter { $0.id != head.id })
            if let index = heads.firstIndex(where: { $0.id == head.id }) {
                if heads[index] != head { heads[index] = head }
            } else {
                heads.insert(head, at: 0)
            }
        }
    }

    // MARK: - What the owner does

    /// Runs one act on this computer, whatever the app shows meanwhile. Throws what `words(_:)` can say.
    public func act(_ id: String, _ act: ProjectAct) async throws {
        guard let model else { throw ComputerModel.Stale() }
        let detail = try await model.actions.run(key(id, act), .init(timeout: act.timeout, keyed: true, repeats: act.repeats), as: ProjectRequests.self) {
            try await $0.act(project: id, act)
        }
        acts[id, default: 0] += 1
        take(detail)
        Task { await model.refresh() }
    }

    /// The project is on the screen: what is ready there is not new on another device. Nobody waits for it.
    public func opened(_ head: ProjectHead) async {
        guard head.isReady, !head.opened, let ready = head.readyAt, toldOpened[head.id] != ready else { return }
        toldOpened[head.id] = ready
        do {
            try await act(head.id, .opened(ready))
        } catch {
            // An older Sheepdog does not know it, and is not asked again. Any other time may go better.
            let status: Int? = if case let .rejected(status, _)? = error as? DaemonError { status } else { (error as? ProjectRefusal)?.status }
            if status == 404 || status == 405 { return }
            toldOpened[head.id] = nil
        }
    }

    /// The act, or another answer to the same question, is on its way.
    public func isActing(_ id: String, _ act: ProjectAct) -> Bool {
        model?.actions.isInFlight(key(id, act)) == true
    }

    private func key(_ id: String, _ act: ProjectAct) -> String { "project:\(model?.id ?? ""):\(id):\(act.key)" }

    /// - Parameter key: one for each message, used again for its Try again: the lead does not get it twice.
    public func say(_ id: String, _ text: String, key: String) async throws -> ProjectSaid {
        guard let model else { throw ComputerModel.Stale() }
        // The first message starts the lead, and is answered when it runs.
        let timeout: TimeInterval = head(id)?.notStarted == true ? 100 : 30
        let said = try await model.actions.run("project:\(model.id):\(id):say:\(text)", .init(timeout: timeout, keyed: true), as: ProjectRequests.self, idempotencyKey: key) {
            try await $0.say(project: id, text: text)
        }
        changed(id)
        Task { await model.refresh() }
        return said
    }

    /// - Parameter key: one for each sheet, used again for its Try again: no second lead is started.
    public func start(_ start: ProjectStart, key: String) async throws -> ProjectHead {
        guard let model else { throw ComputerModel.Stale() }
        let head = try await model.actions.run("project:\(model.id):start:\(key)", .newAgent, as: ProjectRequests.self, idempotencyKey: key) {
            try await $0.startProject(start)
        }
        place(head)
        knownIDs?.insert(head.id)
        Task { await model.refresh() }
        return head
    }

    /// A failed act in words for where it was tapped.
    public func words(_ error: Error) -> String {
        ProjectRefusal.words(error, linkUsable: model?.link.isUsable ?? false, computer: model?.name ?? "Your computer")
    }

    private func set<Value: Equatable>(_ key: ReferenceWritableKeyPath<ProjectStore, Value>, _ value: Value) {
        if self[keyPath: key] != value { self[keyPath: key] = value }
    }
}
