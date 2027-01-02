import Foundation
import SheepdogKit

/// Several computers (dev/design/0007-app-redesign.md sections 3 and 4,
/// option A, and dev/design/0009-ios-state-architecture.md 3.1): every
/// paired computer is a `ComputerModel` in `fleet`, the current one
/// included. The session attaches to the current one (its conversation,
/// its `/events`, the voice); each other one shows its agents and
/// questions and answers them by tap. Nothing from another computer
/// reaches the current daemon or the voice.
extension SessionViewModel {
    /// Keeps one model per paired computer, in the store's order, plus one
    /// for a bare address or the demo (a computer without a record). Called
    /// on launch and whenever the list, the current computer or its address
    /// changes. A computer whose address or pairing changed keeps its model
    /// and starts a new epoch, so nothing asked before lands; a removed one
    /// stops.
    func syncFleet() {
        var next: [ComputerModel] = []
        let store = settings.computers
        if demo == nil {
            for computer in store.computers {
                guard let endpoint = store.endpoint(for: computer.daemonID) else { continue }
                next.append(fleetModel(id: computer.daemonID, name: computer.displayName, endpoint: endpoint,
                                       addresses: Self.raceAddresses(preferred: store.address(for: computer.daemonID), computer.addresses),
                                       certExpires: computer.certExpires, fingerprint: Self.fingerprint(computer, endpoint: endpoint)))
            }
        }
        if let endpoint = settings.endpoint, !next.contains(where: { $0.id == currentComputerID }) {
            next.insert(fleetModel(id: currentComputerID, name: currentComputerName, endpoint: endpoint,
                                   addresses: [endpoint.display], certExpires: endpoint.credentials?.computer?.certExpires,
                                   fingerprint: "\(endpoint.display)|\(endpoint.secure)"), at: 0)
        }
        for gone in fleet.models where !next.contains(where: { $0 === gone }) {
            dropRemoteHub(gone.id)
            fingerprints[gone.id] = nil
            offline.unwatch(gone.id)
            endpoints[gone.id] = nil
        }
        fleet.set(next)
        if started { updateDemands() }
    }

    /// The model for one computer: the existing one (renamed, renewed when
    /// its pairing changed, given its addresses when only they changed) or a
    /// new one, started once the app has started.
    private func fleetModel(id: String, name: String, endpoint: DaemonEndpoint, addresses: [String], certExpires: Date?,
                            fingerprint: String) -> ComputerModel {
        endpoints[id] = endpoint
        defer { fingerprints[id] = fingerprint }
        if let existing = fleet.model(id) {
            existing.rename(name)
            if fingerprints[id] != fingerprint {
                dropRemoteHub(id)
                existing.renew(addresses: addresses, certExpires: certExpires)
            } else {
                existing.setAddresses(addresses)
            }
            return existing
        }
        let made = makeComputerModel(id: id, name: name, endpoint: endpoint, addresses: addresses, certExpires: certExpires)
        if started { made.start() }
        return made
    }

    /// What a computer's runtime depends on: its pairing. Not the pin (a
    /// promoted pin is a normal event, `certificateChanged`), and not its
    /// addresses: the pin, not the address, is the computer, so a new
    /// address, a removed one or Prefer goes to the link (`setAddresses`,
    /// `prefer`) without a new epoch.
    private static func fingerprint(_ computer: PairedComputer, endpoint: DaemonEndpoint) -> String {
        "\(endpoint.secure)|\(computer.deviceID)|\(computer.pairedAt.timeIntervalSince1970)"
    }

    /// The addresses a computer's link races: the preferred one first (the
    /// store's address, set by Prefer), then the rest in the pairing's order
    /// (dev/design/0009-ios-state-architecture.md 3.3).
    static func raceAddresses(preferred: String, _ addresses: [String]) -> [String] {
        var order = preferred.isEmpty ? [] : [preferred]
        for address in addresses where !order.contains(address) { order.append(address) }
        return order
    }

    /// One computer's runtime: its connection (one client per address,
    /// made from the computer's endpoint when first used) and its model.
    /// The demo's clients answer from `DemoDaemon` inside the app and never
    /// open a network connection.
    private func makeComputerModel(id: String, name: String, endpoint: DaemonEndpoint, addresses: [String], certExpires: Date?) -> ComputerModel {
        let endpoints = self.endpoints
        let demoSession = demo == nil ? nil : DemoDaemon.session()
        let connection = ComputerConnection(computerID: id, address: addresses.first ?? endpoint.display) { address in
            guard let endpoint = endpoints[id] else { return nil }
            let target = address == endpoint.display ? endpoint : DaemonEndpoint(text: address, secure: endpoint.secure, credentials: endpoint.credentials)
            guard let target else { return nil }
            return demoSession.map { DaemonClient(endpoint: target, session: $0) } ?? DaemonClient(endpoint: target)
        }
        let isCurrent = id == currentComputerID
        let model = ComputerModel(id: id, name: name, addresses: addresses, certExpires: certExpires,
                                  connection: connection, scheduler: LinkClock(), demand: isCurrent ? currentDemand : otherDemand,
                                  path: fleet.path,
                                  winners: demo == nil ? LinkWinnerDefaults(defaults: settings.defaults) : nil)
        model.onAnswerFeedback = { feedback in
            switch feedback {
            case .tapped: Haptics.tap()
            case .answered: Haptics.answered()
            case .failed: Haptics.answerFailed()
            }
        }
        model.onAnswerTaken = { [weak self] question, option in self?.answerTaken(question, option, on: id) }
        model.onRenewTicket = { endpoints[id]?.credentials?.dropTicket() }
        model.onOnline = { [weak self] in
            guard let self, self.demo == nil, PushCoordinator.shared.model === self else { return }
            let pairedID = self.settings.computers.computer(id) != nil ? id : nil
            PushCoordinator.shared.computerCameOnline(id: pairedID, endpoint: self.endpoints[id])
        }
        offline.watch(model)
        model.onFacts = { [weak self] in if self?.demo == nil { self?.starts.said($0, by: id) } }
        model.onQuestionsChanged = { [weak self] closed in if self?.demo == nil { self?.onQuestionsChanged?(id, closed) } }
        return model
    }

    /// Who needs another computer's link: the app in front (it streams
    /// `/events` there and stops in the background, decision 2); it backs
    /// off further while the voice runs on the current computer.
    var otherDemand: LinkDemand {
        LinkDemand(isCurrent: false, phase: appPhase, voiceOn: false, keepListening: settings.keepListeningWhenLocked,
                   voiceOnAnotherComputer: wantsConnection)
    }


    /// A computer's certificate changed under its credentials (a promoted
    /// pin, a newly learned expiry): its link hears it, so the rotation
    /// window is current without a relaunch.
    func certificateChanged(daemonID: String, certExpires: Date?) {
        if daemonID == currentComputerID {
            currentCertificateChanged(certExpires: certExpires)
        } else {
            session(daemonID)?.certificateChanged(certExpires: certExpires)
        }
    }

    /// Another computer's model (nil for the current one).
    func session(_ id: String) -> ComputerModel? { others.first { $0.id == id } }

    func termHub(for computer: String? = nil) -> TermHub {
        guard let id = computer, !id.isEmpty, id != currentComputerID else { return termHub }
        if let existing = remoteHubs[id] { return existing }
        guard let session = session(id), let base = endpoints[id] ?? settings.computers.endpoint(for: id) else {
            let disabled = TermHub(endpoint: DaemonEndpoint(host: "127.0.0.1"))
            disabled.socket.allow(false, reporter: nil)
            return disabled
        }
        let hub = TermHub(endpoint: base.at(session.link.addressInUse))
        remoteHubs[id] = hub
        session.attach(.term, hub)
        return hub
    }

    func dropRemoteHub(_ id: String) {
        guard let hub = remoteHubs.removeValue(forKey: id) else { return }
        fleet.model(id)?.attach(.term, nil)
        hub.disconnect()
    }

    func agent(for route: AgentWindowRoute) -> Agent? {
        if let id = route.computer, id != currentComputerID { return session(id)?.agents.first { $0.paneID == route.paneID } }
        return flock.all.first { $0.paneID == route.paneID }
    }

    /// The capsule's name: the voice's with one computer, the current
    /// computer's with several (the voice itself never names one).
    var capsuleName: String { showsComputerLabels ? currentComputerName : voiceName }

    /// Every paired computer, in the store's order, the current one as the
    /// session sees it.
    var computerSnapshots: [ComputerSnapshot] {
        let store = settings.computers
        return store.computers.map { computer in
            if computer.daemonID == store.currentID {
                return ComputerSnapshot(id: computer.daemonID, name: computer.displayName, isCurrent: true,
                                        reachability: Reachability(link),
                                        agents: agentsModel.agents, questions: agentsModel.questions,
                                        factoryHeads: fleet.model(computer.daemonID)?.factoryHeads ?? [])
            }
            // Another computer's agents with the user's own marks over them.
            return session(computer.daemonID).map { other in
                var snapshot = other.snapshot
                snapshot.agents = agentsModel.agents(on: other.id, snapshot.agents)
                return snapshot
            } ?? ComputerSnapshot(id: computer.daemonID, name: computer.displayName, isCurrent: false, reachability: .connecting)
        }
    }

    /// A computer's header shows once one is paired, and in the demo.
    var showsComputerHeader: Bool { isConfigured || isDemo }

    /// A computer's header (`ComputerHeader`); the current computer's from
    /// the session when the store has no record of it (a bare address).
    func computerHeader(_ id: String) -> ComputerHeader {
        _ = linkModel.presentation  // the link itself is not published
        let snapshot = computerSnapshots.first { $0.id == id }
            ?? ComputerSnapshot(id: id, name: currentComputerName, isCurrent: true, reachability: Reachability(link), agents: agentsModel.agents)
        var header = ComputerHeader(snapshot, voiceRunning: voice.wantsConnection, computerCount: computerCount,
                                    screenSharing: settings.computers.computer(id)?.screenSharing?.result, isDemo: isDemo)
        if let line = offlineLine(id), line.hasTime, let kept = keptFlock(id) {
            header.summary = line.text(asOf: kept.asOf)
            header.retries = line.actions.contains(.tryNow)
        }
        return header
    }

    /// A computer's agents are shown: the fold is ignored with one computer.
    func isComputerExpanded(_ id: String) -> Bool {
        ComputerHeader.isExpanded(id, collapsed: agentsModel.collapsedComputers, computerCount: computerCount)
    }

    /// Probe Screen Sharing now: the computer answers over a local address
    /// and no Mac was seen there yet (the probe throttles itself).
    func screenProbeOnConnect(_ id: String) -> String? {
        _ = linkModel.presentation  // the link itself is not published
        let address = id == currentComputerID ? link.onlineAddress : session(id)?.link.onlineAddress
        return ScreenEntry.probeOnConnect(onlineAddress: address, saved: settings.computers.computer(id)?.screenSharing?.result, isDemo: isDemo)
    }

    /// Every computer for the Agents page's sections, in the store's order
    /// (the current one included, in its place); none with one computer.
    var sectionSnapshots: [ComputerSnapshot] {
        showsComputerLabels ? computerSnapshots : []
    }

    /// The other computers' snapshots for their sections; none with one
    /// computer.
    var otherSnapshots: [ComputerSnapshot] {
        guard showsComputerLabels else { return [] }
        return computerSnapshots.filter { !$0.isCurrent }
    }

    /// Another computer's question on its agent's card, with a namespaced
    /// id so a tap routes to that computer.
    func remoteCard(computer: String, paneID: String) -> ApprovalFlow.Card? {
        guard let session = session(computer),
              let remote = session.remoteQuestions.first(where: { $0.pending.paneID == paneID }) else { return nil }
        return ApprovalFlow.Card(pending: remote.namespaced, phase: session.phase(remote.pending.id))
    }

    /// A factory ask or coordinator dialog card on the current or another computer.
    func factoryAskCard(_ ask: PendingAction, computer: ComputerSnapshot?) -> ApprovalFlow.Card {
        guard let computer else {
            return ApprovalFlow.Card(pending: ask, phase: questionPhase(ask.id))
        }
        var pending = ask
        pending.id = RemoteQuestion.id(computer: computer.id, question: ask.id)
        let phase = session(computer.id)?.phase(ask.id) ?? .open(error: nil)
        return ApprovalFlow.Card(pending: pending, phase: phase)
    }

    /// The other computers' open questions, oldest first; none with one
    /// computer.
    var remoteQuestions: [RemoteQuestion] {
        guard showsComputerLabels else { return [] }
        // What was put off is on its agent's card only (`remoteCard`).
        return QuestionOrder.others(others.flatMap { session in
            let agents = agentsModel.agents(on: session.id, session.agents)
            return session.remoteQuestions.filter { !agents.putsOff($0.pending) }
        })
    }

    /// The label of a floating card from another computer (by its
    /// namespaced id), nil for the current computer's.
    func remoteQuestion(_ cardID: String) -> RemoteQuestion? {
        guard RemoteQuestion.parse(cardID) != nil else { return nil }
        return remoteQuestions.first { $0.namespaced.id == cardID }
    }

    /// Without a connection nothing of this computer can be answered: what is kept of it is only looked
    /// at, and never counts as an agent that needs the user.
    func isAway(_ id: String) -> Bool { offlineLine(id) != nil || keptFlock(id) != nil }

    /// The Agents badge: waiting agents on every computer that can be reached.
    var waitingEverywhere: Int {
        (isAway(currentComputerID) ? 0 : agentsModel.factoryList.waitingCount) + (showsComputerLabels ? others.filter { !isAway($0.id) }.reduce(0) {
            $0 + FactoryAgentsList(agents: agentsModel.agents(on: $1.id, $1.agents), heads: $1.factoryHeads, questions: $1.questions).waitingCount
        } : 0)
    }

    /// Blocked agents on other computers, for the agent strip, with the
    /// computer's name.
    var blockedElsewhere: [(agent: Agent, computer: String)] {
        guard showsComputerLabels else { return [] }
        return others.filter { !isAway($0.id) }.flatMap { session in
            session.agents.filter { $0.state == .blocked && $0.project == nil && !$0.isPutOff }.map { ($0, session.name) }
        }
    }

    /// Talk to: makes another computer the current one. A computer that
    /// does not answer stays where it is and says why.
    func talk(to id: String) {
        guard id != currentComputerID else { return }
        // A computer that is backing off is not switched to, even while it
        // still reads "Connecting…".
        if let other = session(id), !other.canTalkTo {
            notices.banner = other.snapshot.updateMessage.map { Banner(.protocolMismatch($0)) } ?? Banner(tone: .warning, message: "Can't reach \(other.name).",
                            hint: "Still talking to \(currentComputerName). Is \(other.name) awake with sheepdog running (`sheepdog status`), and is this phone on a network that reaches it?", retryTitle: nil)
            other.retry()
            return
        }
        switchComputer(to: id)
    }

    /// ⌘K: the next computer that answers, in the list's order.
    func talkToNext() {
        let all = computerSnapshots
        guard all.count > 1, let index = all.firstIndex(where: \.isCurrent) else { return }
        for step in 1 ..< all.count {
            let next = all[(index + step) % all.count]
            if !next.canTalkTo { continue }
            talk(to: next.id)
            return
        }
    }

    /// Settings ▸ Computers ▸ a computer ▸ Name.
    func renameComputer(_ id: String, to name: String?) {
        settings.computers.rename(id, to: name)
        computersChanged()
    }
}

/// Each computer's endpoint, read by its connection off the main actor
/// when it makes a client, and written when the store changes.
final class EndpointBook: @unchecked Sendable {
    private let lock = NSLock()
    private var endpoints: [String: DaemonEndpoint] = [:]

    subscript(id: String) -> DaemonEndpoint? {
        get { lock.withLock { endpoints[id] } }
        set { lock.withLock { endpoints[id] = newValue } }
    }
}
