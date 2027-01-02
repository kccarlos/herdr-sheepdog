import Foundation
import SheepdogKit

/// What the app keeps for the time a computer cannot be reached: the messages that wait, and the last
/// list and chats, which are only looked at. Kept data never reaches the icon, the Live Activity or the
/// voice: those read the computers' models.
@MainActor
@Observable
final class OfflineKeeper {
    let outboxes: AgentOutboxes
    @ObservationIgnored let chats: AgentChatCache?
    @ObservationIgnored private let flocks: KeptFlocks
    /// Where each link is. The link itself is not observed (`ComputerModel.link`).
    private var states: [String: ComputerLink.State] = [:]
    /// The computers that answered since the app started.
    private var answered: Set<String> = []
    /// Agents that closed while messages waited for them.
    private var closed: [OutboxPlace: Agent] = [:]

    /// Only in memory: the demo, and a UI test's clean slate.
    init() {
        outboxes = AgentOutboxes()
        flocks = KeptFlocks(cache: nil)
        chats = nil
    }

    private init(outbox: URL?, chats: URL?, lists: URL?) {
        outboxes = AgentOutboxes(disk: outbox.map { AgentOutboxes.Disk($0) })
        flocks = KeptFlocks(cache: lists.map { FlockCache(directory: $0) })
        self.chats = chats.map { AgentChatCache(directory: $0) }
        self.chats?.clean()
    }

    static func onDisk() -> OfflineKeeper {
        OfflineKeeper(outbox: AgentOutboxes.standardFile, chats: AgentChatCache.standardDirectory, lists: FlockCache.standardDirectory)
    }

    func start(_ fleet: ComputerFleet) {
        outboxes.courier = OutboxCourier(fleet)
        outboxes.onTried = { [weak fleet] place in
            Task { await fleet?.model(place.computer)?.refresh() }
        }
        // The lines say how old a message is.
        Task { [weak self] in
            while self?.tick() != nil { try? await Task.sleep(for: .seconds(15)) }
        }
    }

    private func tick() { if !outboxes.isEmpty { outboxes.tick() } }

    #if DEBUG
    /// The demo that starts without its computer (`DemoBoard.offline`): its list, as of a while ago.
    func lastSaw(_ agents: [Agent], on id: String) { flocks.answered(id, agents: agents, at: Date().addingTimeInterval(-240)) }
    #endif

    /// Follows a computer, current or not.
    func watch(_ model: ComputerModel) {
        let id = model.id
        model.onAnswered = { [weak self] state in
            guard let self else { return }
            if !answered.contains(id) { answered.insert(id) }
            remember(id, whoIsGoneFrom: state.agents)
            flocks.answered(id, agents: state.agents, at: Date())
            outboxes.answered(id, agents: state.agents, questions: state.questions ?? state.pendingAction.map { [$0] } ?? [])
        }
        model.onReach = { [weak self] in self?.reached(id, $0) }
        reached(id, model.link)
    }

    private func remember(_ id: String, whoIsGoneFrom agents: [Agent]) {
        let here = Set(agents.map { OutboxPlace(computer: id, agent: $0) })
        for agent in flocks.flock(id)?.agents ?? [] {
            let place = OutboxPlace(computer: id, agent: agent)
            if !here.contains(place), closed[place] == nil, outboxes.hasMessages(at: place) { closed[place] = agent }
        }
    }

    /// An agent that closed, as long as a message to it is left.
    func gone(_ id: String, pane: String) -> Agent? {
        guard var agent = closed.first(where: { $0.key.computer == id && $0.key.paneID == pane && outboxes.hasMessages(at: $0.key) })?.value else { return nil }
        // Its last state is over: it does not work, ask or follow a plan any more.
        agent.state = .exited
        agent.attention = nil
        agent.plan = nil
        return agent
    }

    private func reached(_ id: String, _ link: ComputerLink) {
        if states[id] != link.state { states[id] = link.state }
        outboxes.link(id, is: OutboxSituation.Link(link))
    }

    /// The computer's runtime is gone: it was removed.
    func unwatch(_ id: String) {
        states[id] = nil
        answered.remove(id)
        closed = closed.filter { $0.key.computer != id }
        outboxes.link(id, is: .away)
    }

    func open(_ open: Bool) {
        outboxes.open(open)
        guard !open else { return flocks.opened() }
        flocks.flush()
        // The app can be stopped from now on.
        flocks.written()
        chats?.flush()
    }

    /// The computer was removed from the app: nothing of it stays.
    func forget(_ id: String) {
        unwatch(id)
        outboxes.forget(computer: id)
        flocks.forget(computer: id)
        chats?.forget(computer: id)
    }

    // MARK: - What the screens ask

    /// Requests can go out, and the computer's state came since.
    func isOnline(_ id: String) -> Bool {
        switch states[id] {
        case .online?, .degraded?: true
        default: false
        }
    }

    /// Nothing came from the computer since the app started: what it can do is not known.
    func isUnheard(_ id: String) -> Bool { !answered.contains(id) }

    /// The last list, whatever the link says.
    func flock(_ id: String) -> KeptFlock? {
        _ = states[id]
        _ = answered
        return flocks.flock(id)
    }

    /// The link's own copy, read again whenever its state changes.
    func follows(_ id: String) { _ = states[id] }
}

extension SessionViewModel {
    /// The computer's link; the view that asks is drawn again when its state changes.
    private func observedLink(_ id: String) -> ComputerLink? {
        offline.follows(id)
        return fleet.model(id)?.link
    }

    /// The line over the pages of this computer while it cannot be used.
    func offlineLine(_ id: String) -> OfflineLine? { observedLink(id).flatMap { OfflineLine($0, name: computerName(id)) } }

    /// The first 30 s of an outage.
    func isReconnecting(_ id: String) -> Bool { observedLink(id).map(OfflineLine.isReconnecting) ?? false }

    /// The list to show in place of a live one: without a connection, and after a start until the first
    /// answer. Nil while the list is live, in the first seconds of an outage, and where nothing may be seen.
    func keptFlock(_ id: String) -> KeptFlock? {
        let line = offlineLine(id)
        guard line?.hidesKept != true, line != nil || offline.isUnheard(id),
              let kept = offline.flock(id), !kept.shown.isEmpty else { return nil }
        return kept
    }

    /// The same for several computers, and why nothing of one is shown.
    func keptFlocks(_ ids: [String]) -> [String: KeptFlock] {
        Dictionary(ids.compactMap { id in keptFlock(id).map { (id, $0) } }, uniquingKeysWith: { a, _ in a })
    }

    func turnedDown(_ ids: [String]) -> [String: OfflineLine] {
        Dictionary(ids.compactMap { id in offlineLine(id).flatMap { $0.hidesKept ? (id, $0) : nil } }, uniquingKeysWith: { a, _ in a })
    }

    /// Keys, Stop and answers can arrive: what is pressed without a connection is never sent later.
    func isReachable(_ id: String) -> Bool { offlineLine(id) == nil && !isReconnecting(id) }

    /// The agent of a page: as it is now, else as it was last seen.
    func shownAgent(for route: AgentWindowRoute) -> Agent? {
        if let live = agent(for: route) { return live }
        let id = route.computer ?? currentComputerID
        // It closed with messages left: they are shown on its page until the user decides.
        if let gone = offline.gone(id, pane: route.paneID) { return gone }
        guard offlineLine(id) != nil || offline.isUnheard(id) else { return nil }
        return offline.flock(id)?.agents.first { $0.paneID == route.paneID }
    }

    /// The agent's chat, with what the phone keeps of it.
    func keptChatSource(_ agent: Agent, computer: String?) -> AgentChatController.Source {
        var source = agentChatSource(paneID: agent.paneID, computer: computer)
        let id = computer ?? currentComputerID
        let place = OutboxPlace(computer: id, agent: agent)
        source.kept = { [weak self] in
            guard let self, offlineLine(id)?.hidesKept != true else { return nil }
            return offline.chats?.load(place)
        }
        source.keep = { [weak self] items, asOf in
            // A late answer of a computer that was removed meanwhile.
            guard let self, fleet.model(id) != nil else { return }
            offline.chats?.save(KeptChat(place: place, asOf: asOf, items: items))
        }
        return source
    }

    /// What a button of `OfflineLine` does.
    func perform(_ action: LinkPresentation.Action, on id: String) {
        switch action {
        case .tryNow, .tryAgain:
            if id == currentComputerID { retryLink() } else { session(id)?.retry() }
        case .useAnotherAddress:
            navigation.settingsRoute = .daemon
            presentation.present(.settings)
        case .scan:
            needsNewScan(notices.pairingProblem ?? .revoked)
        }
    }
}

extension LinkPresentation.Action {
    var title: String {
        switch self {
        case .tryNow: "Try now"
        case .tryAgain: "Try again"
        case .useAnotherAddress: "Use another address"
        case .scan: "Scan again"
        }
    }
}
