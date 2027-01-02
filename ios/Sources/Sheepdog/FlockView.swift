import SheepdogKit
import SwiftUI

private struct FlockInputs: Equatable {
    var factory = FactoryAgentsList(agents: [], heads: [], questions: [])
    var projects = ProjectsList()
    var approvals: (model: SessionViewModel, current: ApprovalFlow.Card?)?
    var computers: [ComputerSnapshot] = []
    var currentID = ""
    var showsHeader = false
    var voiceQuestionID: String?
    var collapsedComputers: Set<String> = []
    var question: (String) -> ApprovalFlow.Card? = { _ in nil }
    var answer: (String, [Int]) -> Void = { _, _ in }
    var onNewAgent: (() -> Void)?
    var remoteCard: (String, String) -> ApprovalFlow.Card? = { _, _ in nil }
    var retry: (String) -> Void = { _ in }
    var expandComputer: (String) -> Void = { _ in }
    /// By computer: the list as it was last seen, and why nothing of one is shown.
    var kept: [String: KeptFlock] = [:]
    var turnedDown: [String: OfflineLine] = [:]

    static func == (lhs: FlockInputs, rhs: FlockInputs) -> Bool {
        lhs.factory == rhs.factory
            && lhs.projects == rhs.projects
            && lhs.approvals?.current == rhs.approvals?.current
            && lhs.computers == rhs.computers
            && lhs.currentID == rhs.currentID
            && lhs.showsHeader == rhs.showsHeader
            && lhs.voiceQuestionID == rhs.voiceQuestionID
            && lhs.collapsedComputers == rhs.collapsedComputers
            && lhs.kept == rhs.kept
            && lhs.turnedDown == rhs.turnedDown
            && (lhs.onNewAgent != nil) == (rhs.onNewAgent != nil)
    }
}

private struct FlockInputsKey: EnvironmentKey {
    static let defaultValue = FlockInputs()
}

private extension EnvironmentValues {
    var flockInputs: FlockInputs {
        get { self[FlockInputsKey.self] }
        set { self[FlockInputsKey.self] = newValue }
    }
}

/// The Agents page: one compact card per running agent, blocked first,
/// then "Not running (N)" folded at the bottom. A waiting agent's card
/// carries its question and answer buttons and never folds; the others
/// open on a tap to show their details. Mirrors `/api/state`'s agents,
/// refreshed over `/events`.
struct FlockView: View {
    let flock: Flock
    var factory: FactoryAgentsList?
    var model: SessionViewModel?
    /// The question shown on an agent's card, if it has one open.
    let question: (String) -> ApprovalFlow.Card?
    /// A tap on an option: the question's id and the index of every option chosen.
    let answer: (String, [Int]) -> Void
    /// The cards the user opened (kept for the session).
    @Binding var expanded: Set<String>
    /// A notification tap: scroll to this agent's card, then forget it.
    @Binding var focusedAgent: AgentFocus?
    /// The empty state's New agent, when the daemon has agent actions.
    var onNewAgent: (() -> Void)?
    /// The voice's own question: its buttons keep the `approval.*` names.
    var voiceQuestionID: String?

    /// Several computers only: the other computers, each a section after
    /// this one's (app-redesign.md 5.2). Empty with one computer, and then
    /// the page is one list as it always was.
    var computers: [ComputerSnapshot] = []
    /// The current computer's id, for its header.
    var currentID = ""
    /// A computer is paired (or the demo runs): its header shows, also alone.
    var showsHeader = false
    /// Another computer's question on an agent's card: (computer, pane).
    var remoteCard: (String, String) -> ApprovalFlow.Card? = { _, _ in nil }
    var retry: (String) -> Void = { _ in }
    /// Closed computer sections, owned by `AgentsModel`.
    var collapsedComputers: Set<String> = []
    var expandComputer: (String) -> Void = { _ in }
    @Environment(SceneUI.self) private var ui: SceneUI?

    private var inputs: FlockInputs {
        FlockInputs(
            factory: factory ?? FactoryAgentsList(agents: flock.all, heads: [], questions: []),
            projects: model?.projectsList ?? ProjectsList(),
            approvals: model.map { ($0, $0.approval) },
            computers: computers,
            currentID: currentID,
            showsHeader: showsHeader,
            voiceQuestionID: voiceQuestionID,
            collapsedComputers: collapsedComputers,
            question: question,
            answer: answer,
            onNewAgent: onNewAgent,
            remoteCard: remoteCard,
            retry: retry,
            expandComputer: expandComputer,
            kept: model?.keptFlocks(computers.map(\.id) + [currentID]) ?? [:],
            turnedDown: model?.turnedDown(computers.map(\.id) + [currentID]) ?? [:]
        )
    }

    var body: some View {
        VStack(spacing: 0) {
            if let search = ui?.search, !flock.isEmpty || inputs.projects.all.count > 1 || computers.count > 1 || !search.search.isEmpty {
                AgentSearchField(search: search)
                    .padding(.horizontal, 16)
                    .padding(.top, 10)
            }
            ScrollViewReader { proxy in
                FlockScrollContent(
                    proxy: proxy,
                    expanded: $expanded,
                    focusedAgent: $focusedAgent
                )
            }
            .accessibilityIdentifier("flock.list")
        }
        .environment(\.flockInputs, inputs)
        #if DEBUG
        .onAppear { model?.demoScreenAppeared("agents") }
        #endif
    }
}

private struct FlockScrollContent: View {
    let proxy: ScrollViewProxy
    @Binding var expanded: Set<String>
    @Binding var focusedAgent: AgentFocus?
    @State private var showNotRunning = false
    @State private var openDone: Set<String> = []
    @State private var hold = ListHold()
    /// Over the first row, for "1 needs you".
    @State private var room: CGFloat = 0
    @AccessibilityFocusState private var voiceOver: String?
    @Environment(\.openAgentWindow) private var openWindow
    @Environment(\.flockInputs) private var inputs
    @Environment(SceneUI.self) private var ui: SceneUI?

    private var search: AgentSearch { ui?.search.search ?? AgentSearch("") }
    /// The list as it is now, and as it is drawn: while a finger is on it, as it stood then.
    private var live: ListShown {
        let model = inputs.approvals?.model
        let ids = inputs.computers.map(\.id) + [inputs.currentID]
        return ListShown(
            factory: inputs.factory, questions: model?.agentsModel.questions ?? [], projects: inputs.projects, computers: inputs.computers,
            approval: inputs.approvals?.current,
            plans: Dictionary(ids.map { ($0, model?.fleet.model($0)?.openPlans ?? []) }, uniquingKeysWith: { a, _ in a }),
            ended: model?.endedAgents ?? [], moved: [.later: model?.movedAgents(.later) ?? [], .putAway: model?.movedAgents(.putAway) ?? []],
            currentID: inputs.currentID, kept: inputs.kept, turnedDown: inputs.turnedDown
        )
    }
    private var shown: ListShown { hold.drawn ?? live }
    private var factory: FactoryAgentsList { shown.factory }
    private var projects: ProjectsList { shown.projects }
    private var flock: Flock { factory.agents }
    /// Not the session as an `EnvironmentObject`: the list would be drawn at each of its changes.
    private var moves: RowMoves? { inputs.approvals?.model.rowMoves }
    private var computers: [ComputerSnapshot] { shown.computers }
    private var voiceQuestionID: String? { inputs.voiceQuestionID }
    private var collapsedComputers: Set<String> { inputs.collapsedComputers }
    private var question: (String) -> ApprovalFlow.Card? { inputs.question }
    private var answer: (String, [Int]) -> Void { inputs.answer }
    private var onNewAgent: (() -> Void)? { inputs.onNewAgent }
    private var remoteCard: (String, String) -> ApprovalFlow.Card? { inputs.remoteCard }
    private var retry: (String) -> Void { inputs.retry }
    private var expandComputer: (String) -> Void { inputs.expandComputer }

    private var sectioned: Bool { computers.count > 1 }

    var body: some View {
        let live = self.live
        let _ = hold.take(live)
        ScrollView {
            LazyVStack(spacing: 8) {
                if !search.isEmpty {
                    found
                } else if sectioned {
                    if projects.isOffered {
                        projectsNeedingYou
                        ProjectsGroup(projects: projects).padding(.top, projects.needsYou.isEmpty ? 0 : 8).padding(.bottom, 8)
                    }
                    // The store's order: Talk to never moves a section.
                    ForEach(computers) { computer in
                        if computer.isCurrent {
                            currentSection
                        } else {
                            otherSection(computer)
                        }
                    }
                    MovedFoot(moved: shown.moved)
                } else {
                    if projects.isOffered {
                        // What needs the user first, a project or an agent; then the projects; then the agents.
                        if shown.kept[inputs.currentID] == nil { rows(factory, id: inputs.currentID, groups: [.needsYou]) }
                        ProjectsGroup(projects: projects).padding(.top, 8).padding(.bottom, 8)
                    }
                    currentSection
                    MovedFoot(moved: shown.moved)
                    AddComputerRow()
                }
            }
            .padding(.horizontal, 16)
            .padding(.top, 10)
            .padding(.bottom, 12)
            .closesOpenRow(moves)
            .environment(\.answersWait, moves?.hold.holds == true)
        }
        .contentMargins(.top, room, for: .scrollContent)
        .closesOpenRowBelow(moves)
        .standsStill(hold, moves: moves, drawn: shown, cards: drawnCards)
        .overlay(alignment: .top) {
            NeedsYouPill(hold: hold, room: $room) { question in
                hold.travel()
                focusedAgent = AgentFocus(computerID: question.computer, paneID: question.paneID)
            }
            .dynamicTypeSize(...DynamicTypeSize.accessibility1) // it lies over the list
        }
        .onChange(of: live.waiting, initial: true) { _, waiting in hold.waiting(waiting) }
        .onChange(of: inputs.currentID) { hold.end() }
        .onChange(of: live.turnedDown) { if !live.turnedDown.isEmpty { hold.end() } }
        .onChange(of: voiceOver) { _, row in
            if row != nil { hold.focusMoved(shown, cards: drawnCards) }
        }
        .onChange(of: hold.isHeld) { _, isHeld in
            // A row that changes its section is drawn anew: the focus goes with its agent.
            guard !isHeld, UIAccessibility.isVoiceOverRunning, let row = voiceOver else { return }
            Task {
                try? await Task.sleep(for: .milliseconds(300))
                if voiceOver == nil { voiceOver = row }
            }
        }
        .scrollDismissesKeyboard(.interactively)
        .onChange(of: moves?.voiceOver) { _, key in
            guard let key else { return }
            voiceOver = key
            moves?.voiceOver = nil
        }
        .onAppear { scrollToFocus(proxy) }
        .onChange(of: focusedAgent) { _, _ in scrollToFocus(proxy) }
        .onChange(of: renderedFocusToken) { _, _ in scrollToFocus(proxy) }
    }

    /// The questions on the rows as they are drawn.
    private func drawnCards() -> [String: ApprovalFlow.Card] {
        var cards: [String: ApprovalFlow.Card] = [:]
        for agent in flock.all { cards[agent.paneID] = question(agent.paneID) }
        for computer in computers where !computer.isCurrent {
            for agent in computer.agents { cards[RowMoves.key(agent.paneID, computer.id)] = remoteCard(computer.id, agent.paneID) }
        }
        return cards
    }

    /// While the user looks for something: the agents it finds, then the chats. Computer sections open for
    /// it, and those with nothing are left out.
    @ViewBuilder
    private var found: some View {
        let current = factory.matching(search)
        let currentID = computers.first(where: \.isCurrent)?.id ?? inputs.currentID
        let projects = shown.projects.matching(search)
        if !projects.isEmpty {
            AgentSectionHeader(group: .working, count: projects.count, title: "Projects")
            ForEach(projects) { item in
                ProjectListRow(item: item) { openWindow(.project(ProjectRoute(computerID: item.computerID, id: item.head.id))) }
                    .background(Theme.card, in: RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous))
            }
        }
        let others: [ComputerSnapshot] = sectioned ? computers.filter { !$0.isCurrent && $0.reachability.isOnline && !$0.factoryList.matching(search).isEmpty } : []
        if let kept = shown.kept[currentID] {
            if sectioned { ComputerHeaderRow(id: currentID).keepsHeight("computer.\(currentID)") }
            KeptAgentRows(kept: kept, computer: nil, search: search)
        } else if !current.isEmpty {
            if sectioned { ComputerHeaderRow(id: currentID).keepsHeight("computer.\(currentID)") }
            rows(current, id: currentID)
            cards(current.agents.moved + current.agents.notRunning, in: "moved", primary: false)
        }
        ForEach(others) { computer in
            ComputerHeaderRow(id: computer.id).keepsHeight("computer.\(computer.id)")
            rows(computer.factoryList.matching(search), id: computer.id, computer: computer)
            cards(computer.factoryList.matching(search).agents.moved, in: "moved", primary: false, computer: computer)
        }
        if current.isEmpty, shown.kept[currentID] == nil, others.isEmpty, projects.isEmpty { NoAgentFound() }
        if let model = ui?.search {
            ChatHitsSection(search: model) { $0.agent(current: factory, others: computers) }
        }
    }

    /// The current computer: its header, then its running agents and the
    /// closed Not running row.
    @ViewBuilder
    private var currentSection: some View {
        let id = computers.first(where: \.isCurrent)?.id ?? inputs.currentID
        if inputs.showsHeader {
            ComputerHeaderRow(id: id).keepsHeight("computer.\(id)")
                .padding(.top, headerTopPadding(id))
        }
        if isExpanded(id), let line = shown.turnedDown[id] {
            TurnedDownRow(line: line) { inputs.approvals?.model.perform($0, on: id) }
        } else if isExpanded(id), let kept = shown.kept[id] {
            KeptAgentRows(kept: kept, computer: nil)
        } else if isExpanded(id) {
            PlanRows(computerID: id, plans: shown.plans[id])
            if flock.running.isEmpty && flock.moved.isEmpty && !factory.hasFactoryContent {
                if sectioned, let computer = computers.first(where: \.isCurrent), let update = computer.updateMessage {
                    OfflineComputerRow(name: computer.name, lastSeen: nil, update: update) { retry(id) }
                } else if sectioned {
                    Text("No agents running here.")
                        .font(.subheadline)
                        .foregroundStyle(Theme.muted)
                        .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
                } else {
                    NoAgentsView(onNewAgent: onNewAgent)
                        .padding(.top, 40)
                }
            }
            // With projects and one computer, what needs the user stands over the projects.
            rows(factory, id: id, groups: projects.isOffered && !sectioned ? [.working, .running, .done] : Self.allGroups)
            if !flock.notRunning.isEmpty {
                notRunningRow
                if showNotRunning {
                    cards(flock.notRunning, in: AgentGroup.notRunning.rawValue, primary: false)
                }
            }
            EndedAgentsSection(listed: shown.ended)
        }
    }

    /// Space above a section header: none for the first section.
    private func headerTopPadding(_ id: String) -> CGFloat {
        computers.first?.id == id ? 0 : 14
    }

    private static let allGroups: [AgentGroup] = [.needsYou, .working, .running, .done]

    /// Several computers: the projects that need the user, over all of them.
    @ViewBuilder private var projectsNeedingYou: some View {
        let needy = projects.needsYou
        if !needy.isEmpty {
            AgentSectionHeader(group: .needsYou, count: needy.count)
            ForEach(needy) { ProjectNeedsYouCard(item: $0).keepsHeight("project.\($0.id)", grows: true) }
        }
    }

    @ViewBuilder
    private func rows(_ list: FactoryAgentsList, id: String, computer: ComputerSnapshot? = nil, groups: [AgentGroup] = FlockScrollContent.allGroups) -> some View {
        // With one computer the projects that need the user are in its own "Needs you".
        let needy = computer == nil && !sectioned && search.isEmpty && groups.contains(.needsYou) ? projects.needsYou : []
        let settled = computer == nil ? list.settledAsk(from: shown.approval) : nil
        let asks = list.factoryAsks + (settled.map { [$0] } ?? [])
        ForEach(groups, id: \.self) { group in
            let agents = list.agents.sections.first { $0.group == group }?.agents ?? []
            let heads = group == .needsYou ? list.needsYouHeads : group == .working ? list.workingHeads : group == .done ? list.finishedHeads : []
            let count = agents.count + heads.count + (group == .needsYou ? asks.count + needy.count : 0)
            if group == .done && list.hasStoppedSection {
                AgentSectionHeader(group: .working, count: list.stoppedHeads.count, title: "Stopped")
                ForEach(list.stoppedHeads, id: \.[in: Self.place("stopped", search, computer?.id)]) { head($0, computer: computer) }
            }
            if count > 0 {
                let folded = group == .done && !heads.isEmpty
                if folded {
                    SectionFoldRow(title: "Done (\(count))", expanded: openDone.contains(id),
                                   identifier: "flock.section.done") {
                        openDone.formSymmetricDifference([id])
                    }
                } else if computer == nil || list.hasFactoryContent {
                    AgentSectionHeader(group: group, count: count)
                }
                if !folded || openDone.contains(id) {
                    if group == .needsYou {
                        ForEach(needy) { ProjectNeedsYouCard(item: $0).keepsHeight("project.\($0.id)", grows: true) }
                        ForEach(asks, id: \.id) { ask in
                            let card = inputs.approvals?.model.factoryAskCard(ask, computer: computer)
                                ?? ApprovalFlow.Card(pending: ask)
                            ApprovalCardView(card: card, primary: computer == nil && ask.id == asks.first?.id,
                                             idPrefix: "factoryAsk.\(ask.id)") { answer(card.pending.id, $0) }
                                .keepsHeight("ask.\(ask.id)", grows: true)
                        }
                    }
                    ForEach(heads, id: \.[in: Self.place(group.rawValue, search, computer?.id)]) { head($0, computer: computer) }
                    cards(agents, in: group.rawValue, computer: computer)
                }
            }
        }
    }

    private func head(_ item: FactoryAgentsList.Item, computer: ComputerSnapshot?) -> some View {
        let dialog = item.coordinatorDialog.map {
            inputs.approvals?.model.factoryAskCard($0, computer: computer) ?? .init(pending: $0)
        }
        return FactoryProjectCard(item: item, computer: computer, dialog: dialog, answer: answer).keepsHeight("head.\(computer?.id ?? "").\(item.id)", grows: true)
    }

    private func cards(_ agents: [Agent], in section: String, primary: Bool? = nil, computer: ComputerSnapshot? = nil) -> some View {
        ForEach(agents, id: \.[in: Self.place(section, search, computer?.id)]) { card($0, primary: primary, computer: computer) }
    }

    /// The list and the list that a search found are two.
    private static func place(_ section: String, _ search: AgentSearch, _ computer: String?) -> String {
        [search.isEmpty ? "" : "found", section, computer ?? ""].joined(separator: " ")
    }

    private func card(_ agent: Agent, primary: Bool? = nil, computer: ComputerSnapshot? = nil) -> some View {
        let key = RowMoves.key(agent.paneID, computer?.id)
        let row = hold.row(agent, on: computer?.id)
        let (prompt, isOver) = hold.question(key, on: computer?.id, now: computer.map { remoteCard($0.id, agent.paneID) } ?? question(agent.paneID))
        return SwipeRow(agent: row.agent, computer: computer?.id, isClosed: row.isClosed, next: { neighbour(of: key) }) { touch in AgentCard(
            agent: row.agent,
            question: prompt,
            primary: primary ?? (computer == nil && factory.factoryAsks.isEmpty && factory.needsYouHeads.isEmpty && agent.paneID == firstAsking),
            voiceQuestion: prompt?.pending.id == voiceQuestionID,
            computer: computer?.id,
            row: row,
            expanded: Binding(
                get: { expanded.contains(key) },
                set: { open in
                    if open { expanded.insert(key) } else { expanded.remove(key) }
                }
            ),
            answer: { if !touch.moved, !isOver { answer($0, $1) } } // a touch that moved never answers
        ) }
        .transformEnvironment(\.answersWait) { if isOver { $0 = true } }
        .accessibilityFocused($voiceOver, equals: key)
        .tellsInView(key, hold)
    }

    /// The first agent of this computer that stands there with its question.
    private var firstAsking: String? {
        flock.running.first { hold.question($0.paneID, on: nil, now: question($0.paneID)).card != nil }?.paneID
    }

    /// The row after this one in the list, else the one before.
    private func neighbour(of key: String) -> String? {
        let keys = flock.sections.flatMap(\.agents).map(\.paneID)
            + computers.filter { !$0.isCurrent }.flatMap { computer in computer.factoryList.agents.sections.flatMap(\.agents).map { "\(computer.id)|\($0.paneID)" } }
        guard let at = keys.firstIndex(of: key) else { return nil }
        return at + 1 < keys.count ? keys[at + 1] : at > 0 ? keys[at - 1] : nil
    }

    /// Another computer: its header and voice marker, then its running agents
    /// (blocked first) with their questions, or one dashed row when it does
    /// not answer. Its last-known agents are not shown as if they were live.
    @ViewBuilder
    private func otherSection(_ computer: ComputerSnapshot) -> some View {
        let offline: Bool = { if case .offline = computer.reachability { return true }; return false }()
        ComputerHeaderRow(id: computer.id).keepsHeight("computer.\(computer.id)")
            .padding(.top, headerTopPadding(computer.id))
            .task(id: computer.reachability) { await inputs.approvals?.model.learnPlans(on: computer.id) }
        if isExpanded(computer.id) {
            if let line = shown.turnedDown[computer.id] {
                TurnedDownRow(line: line) { inputs.approvals?.model.perform($0, on: computer.id) }
            } else if let kept = shown.kept[computer.id] {
                KeptAgentRows(kept: kept, computer: computer.id)
            } else if offline {
                OfflineComputerRow(name: computer.name, lastSeen: computer.lastSeen(), update: computer.updateMessage) { retry(computer.id) }
            } else {
                PlanRows(computerID: computer.id, plans: shown.plans[computer.id])
                rows(computer.factoryList, id: computer.id, computer: computer)
            }
        }
    }

    private func isExpanded(_ id: String) -> Bool {
        !sectioned || !collapsedComputers.contains(id)
    }

    private var notRunningRow: some View {
        SectionFoldRow(title: "Not running (\(flock.notRunning.count))", expanded: showNotRunning,
                       identifier: "flock.notRunning") { showNotRunning.toggle() }
            .accessibilityHint("Agents whose pane closed or that herdr no longer reports")
    }

    private var renderedFocusToken: [String] {
        var ids = flock.all.map(\.paneID)
        for computer in computers where !computer.isCurrent {
            if case .offline = computer.reachability { continue }
            ids.append(contentsOf: Flock(computer.agents).running.map { "\(computer.id)|\($0.paneID)" })
        }
        return ids
    }

    private func scrollToFocus(_ proxy: ScrollViewProxy) {
        guard let target = focusedAgent else { return }
        hold.end()
        let currentID = computers.first(where: \.isCurrent)?.id
        let isOther = target.isOtherComputer(currentComputerID: currentID)
        if isOther, let cid = target.computerID {
            guard sectioned else { return }
            expandComputer(cid)
        } else if let currentID {
            expandComputer(currentID)
        }
        guard target.isTargetPresent(
            currentComputerID: currentID,
            sectioned: sectioned,
            currentAgents: flock.all,
            otherComputerAgents: { cid in
                guard let comp = computers.first(where: { $0.id == cid }) else { return nil }
                if case .offline = comp.reachability { return nil }
                return comp.agents
            }
        ) else { return }
        ui?.search.clear()  // it may hide the agent
        let agents = isOther ? computers.first { $0.id == target.computerID }?.agents ?? [] : flock.all
        guard let agent = agents.first(where: { $0.paneID == target.paneID }) else { return }
        let scrollID = agent[in: Self.place(agent.group.rawValue, AgentSearch(""), isOther ? target.computerID : nil)]
        if isOther, let cid = target.computerID {
            let key = "\(cid)|\(target.paneID)"
            if remoteCard(cid, target.paneID) == nil { expanded.insert(key) }
        } else {
            if flock.notRunning.contains(where: { $0.paneID == target.paneID }) { showNotRunning = true }
            if question(target.paneID) == nil { expanded.insert(target.paneID) }
        }
        DispatchQueue.main.async {
            guard focusedAgent == target else { return }
            withAnimation { proxy.scrollTo(scrollID, anchor: .top) }
            focusedAgent = nil
        }
    }
}

extension Identifiable where ID == String {
    /// The id of a row, another one in each section: with the same id in two of them a `LazyVStack` takes the row
    /// along to its next section as it was, and never draws it again.
    subscript(in section: String) -> String { "\(section) \(id)" }
}

/// Collapsible disclosure row shared by "Done (N)" and "Not running (N)".
struct SectionFoldRow: View {
    let title: String
    let expanded: Bool
    let identifier: String
    let toggle: () -> Void
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        Button {
            withAnimation(Theme.ease(reduceMotion: reduceMotion), toggle)
        } label: {
            HStack(spacing: 6) {
                Image(systemName: "chevron.right")
                    .font(.footnote.weight(.semibold))
                    .rotationEffect(.degrees(expanded ? 90 : 0))
                    .accessibilityHidden(true)
                Text(title)
                    .font(.subheadline.weight(.medium))
                Spacer()
            }
            .foregroundStyle(Theme.muted)
            .frame(minHeight: 44)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityValue(expanded ? "Shown" : "Hidden")
        .accessibilityIdentifier(identifier)
    }
}

/// "Needs you", "Working" or "Done" over its agents. VoiceOver reaches it
/// with the headings rotor.
struct AgentSectionHeader: View {
    let group: AgentGroup
    var count: Int?
    var title: String?

    var body: some View {
        HStack(spacing: 6) {
            Text(title ?? group.title)
                .font(.footnote.weight(.semibold))
                .textCase(.uppercase)
                .foregroundStyle(group == .needsYou ? Theme.blockedText : Theme.muted)
            if let count {
                Text("\(count)")
                    .font(.footnote.monospacedDigit())
                    .foregroundStyle(Theme.muted)
            }
            Spacer(minLength: 0)
        }
        .padding(.top, 6)
        .padding(.leading, 4)
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(.isHeader)
        .accessibilityIdentifier("flock.section.\(title?.lowercased() ?? group.rawValue)")
    }
}

/// No agent is running: the sleeping mascot and the one next step.
struct NoAgentsView: View {
    var onNewAgent: (() -> Void)?

    var body: some View {
        VStack(spacing: 12) {
            MascotCard(name: "MascotSleeping", width: 220)
                .frame(height: 120)
            Text("No agents running")
                .font(.title2.weight(.bold))
                .fontDesign(.rounded)
                .foregroundStyle(Theme.ink)
                .padding(.top, 8)
            Text(onNewAgent == nil
                 ? "Start one in herdr on your computer, or ask Sheepdog to start one for you."
                 : "Start one with +, or ask Sheepdog to start one for you.")
                .font(.body)
                .foregroundStyle(Theme.muted)
                .multilineTextAlignment(.center)
                .fixedSize(horizontal: false, vertical: true)
            if let onNewAgent {
                Button(action: onNewAgent) {
                    Label("New agent", systemImage: "plus")
                        .font(.body.weight(.semibold))
                        .foregroundStyle(Theme.ink)
                        .padding(.horizontal, 20)
                        .frame(minHeight: 44)
                        .overlay(Capsule().strokeBorder(Theme.ink, lineWidth: 1.5))
                        .contentShape(Capsule())
                }
                .buttonStyle(.plain)
                .padding(.top, 6)
                .accessibilityIdentifier("flock.empty.newAgent")
            }
        }
        .padding(.horizontal, 16)
        .frame(maxWidth: .infinity)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("flock.empty")
    }
}

/// One agent (canvas "AgentCard"): a dot, the name, the kind and the state
/// with its time; then the task; and the window button. A tap opens the
/// details (working on, last result, the newest journal entry, the last
/// answered question, the space). A waiting agent shows its question
/// instead and never folds.
struct AgentCard: View {
    let agent: Agent
    let question: ApprovalFlow.Card?
    var primary = true
    var voiceQuestion = true
    /// iPad: the expanded card also lists up to 3 earlier messages.
    var showsEarlier = false
    /// Another computer's daemon id; nil for the current computer.
    var computer: String? = nil
    /// How its row stood when a finger came on the list; nil for a card that is never held.
    var row: StillRow?
    @Binding var expanded: Bool
    let answer: (String, [Int]) -> Void

    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Environment(\.openAgentWindow) private var openWindow
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.sceneID) private var sceneID
    @Environment(\.rowMoveOffer) private var rowMoveOffer

    private var waiting: Bool { question != nil }
    /// Another computer's `files` feature, once its card has asked.
    @State private var filesElsewhere = false
    /// The agent's own computer has the file browser.
    private var showsFiles: Bool { computer == nil ? model.filesAvailable : filesElsewhere }
    /// Its `chat` feature, which came with the route for the whole message; as `filesElsewhere`.
    @State private var chatElsewhere = false
    private var offersWholeMessage: Bool { computer == nil ? model.chatAvailable : chatElsewhere }

    /// Under the Files sheet's title: the computer once a second one is
    /// paired (as the agent window says it), then the space.
    private var browserSubtitle: String? {
        let name = model.showsComputerLabels ? model.computerName(computer) : nil
        let line = [name, agent.workspaceLabel?.trimmedOrNil].compactMap { $0 }.joined(separator: " · ")
        return line.isEmpty ? nil : line
    }
    private var showsDetails: Bool { !waiting && expanded }

    @Environment(\.listHold) private var hold
    private var still: StillRow { row ?? StillRow(agent) }
    private var isClosed: Bool { still.isClosed }
    /// Its buttons go with the agent, but not from under the finger that is on one.
    private var hidesButtons: Bool { isClosed && hold?.isTouched != true }
    /// Open, its parts are the user's to open and close: what is in them stays while the list is held.
    private var lines: StillRow { showsDetails ? StillRow(still.was) : still }
    private var key: String { RowMoves.key(agent.paneID, computer) }
    private var opened: String { waiting ? "question" : expanded ? "details" : "" }

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack(alignment: .top, spacing: 10) {
                LimitClock(limit: agent.shownLimit) { clock in
                    Button {
                        guard !waiting else { return }
                        if !expanded { model.lookAtCode(agent, computer: computer) }
                        withAnimation(Theme.ease(reduceMotion: reduceMotion)) { expanded.toggle() }
                    } label: {
                        summary(clock)
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(summaryLabel(clock))
                    .accessibilityValue(AgentAttentionWords.value(agent))
                    .accessibilityHint(waiting ? "" : (expanded ? "Hides the details" : "Shows the details"))
                    .accessibilityAddTraits(waiting ? [] : .isButton)
                    .accessibilityIdentifier("flock.agent.\(agent.alias).toggle")
                    .accessibilityActions { if let rowMoveOffer { Button(rowMoveOffer.move.title, action: rowMoveOffer.begin) } }
                }
                Group {
                    if !showsDetails { CardTalkButton(agent: agent, computer: computer, style: .row).padding(.trailing, -10) }
                    windowButton
                }
                .opacity(hidesButtons ? 0 : 1)
                .allowsHitTesting(!hidesButtons)
                .accessibilityHidden(hidesButtons)
            }
            .keepsHeight("\(key) top", open: opened)
            if let question {
                if still.was.isMuted { heldNotice }
                ApprovalCardView(
                    card: question,
                    embedded: true,
                    primary: primary,
                    idPrefix: voiceQuestion ? "approval" : "question.\(agent.alias)",
                    computer: computer,
                    answer: { answer(question.pending.id, $0) }
                )
            }
            if !waiting, still.saysUnreadScreen { unreadNotice }
            if showsDetails {
                details(still.was)
                    .transition(reduceMotion ? .opacity : .opacity.combined(with: .move(edge: .top)))
            }
        }
        .padding(.leading, 14)
        .padding([.top, .bottom, .trailing], 12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .keepsHeight(key, open: opened, grows: waiting || showsDetails)
        .background(RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous).fill(Theme.card))
        .overlay(
            RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous)
                .strokeBorder(borderColor, lineWidth: waiting && primary ? 1.5 : 1)
        )
        // The window zooms out of the whole card.
        .zoomSource(agent.paneID)
        .contextMenu {
            if !isClosed {
                if agent.hasAttention, !agent.isViewOnly { attentionActions }
                if showsFiles { filesButton }
                if let space = linkedSpace(agent) {
                    Button { openSpace() } label: { Label("Open space \(space)", systemImage: "square.stack") }
                }
                if let rowMoveOffer {
                    Divider()
                    RowMoveItems(offer: rowMoveOffer)
                }
            }
        }
        // The card looks seen while it is open on a screen that is in front.
        .modifier(SeenWhileVisible(paneID: agent.paneID, computer: computer, visible: expanded && agent.hasAttention && !isClosed, attention: agent.attention))
        .task(id: computer) {
            // Another computer's hello is asked once for all its cards.
            guard let computer else { return }
            filesElsewhere = await model.filesAvailable(on: computer)
            chatElsewhere = await model.chatOffered(on: computer)
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("flock.agent.\(agent.alias)")
    }

    /// Pin / Unpin and Mark as unread, on the agent's own computer: the
    /// card's context menu and the expanded card's row.
    @ViewBuilder
    private var attentionActions: some View {
        Button {
            model.setPinned(agent, !agent.isPinned, computer: computer)
        } label: {
            Label(agent.isPinned ? "Unpin" : "Pin to top", systemImage: agent.isPinned ? "pin.slash" : "pin")
        }
        .accessibilityIdentifier("flock.agent.\(agent.alias).pin")
        if agent.canMarkUnread {
            Button {
                model.markUnread(agent, computer: computer)
            } label: {
                Label("Mark as unread", systemImage: "circle.fill")
            }
            .accessibilityIdentifier("flock.agent.\(agent.alias).markUnread")
        }
    }

    /// The space a link opens: voice computer only in v1 (other computers
    /// keep the plain label), and only with the agent actions (`/api/spaces`).
    private func linkedSpace(_ agent: Agent) -> String? {
        computer == nil && model.agentActionsAvailable && !agent.isViewOnly ? agent.workspaceLabel?.trimmedOrNil : nil
    }

    private func openSpace() { model.showSpace(holding: agent.paneID, from: sceneID) }

    private var filesButton: some View {
        Button { hold?.browsed = .init(agent: agent, computer: computer, subtitle: browserSubtitle, showsFiles: showsFiles) } label: { Label("Files", systemImage: "folder") }
            .accessibilityHint("Opens this agent's folder and what it changed, to read")
            .accessibilityIdentifier("flock.agent.\(agent.alias).files")
    }

    /// A question from a muted space is not announced: say so, and that
    /// answering here works as always.
    private var heldNotice: some View {
        Label("Muted space. Sheepdog did not announce this, so answer it here.", systemImage: "bell.slash")
            .font(.footnote)
            .foregroundStyle(Theme.muted)
            .fixedSize(horizontal: false, vertical: true)
            .padding(.leading, 15)
            .accessibilityIdentifier("flock.agent.\(agent.alias).held")
    }

    /// The agent waits at a screen that gave Sheepdog no question to show.
    private var unreadNotice: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(MisreadWords.unread)
                .font(.subheadline.weight(.semibold))
                .foregroundStyle(Theme.blockedText)
                .fixedSize(horizontal: false, vertical: true)
                .accessibilityIdentifier("flock.agent.\(agent.alias).unreadScreen")
            MisreadButton(paneID: agent.paneID, computer: computer, identifier: "flock.agent.\(agent.alias).misread")
        }
        .padding(.leading, 15)
    }

    private var borderColor: Color {
        guard waiting else { return Theme.line }
        return primary ? Color.accentColor : Theme.blocked
    }

    private func summaryLabel(_ clock: WordClock) -> String {
        var parts = [agent.alias]
        if let kind = agent.kind?.trimmedOrNil { parts.append(kind) }
        parts.append(isClosed ? StillRow.closed : waiting ? "waiting on you" : agent.spokenState(clock))
        if let line = agent.cardLine { parts.append(line) }
        if let plan = agent.shownPlan { parts.append(plan.spoken) }
        if !waiting, let work = agent.workLine { parts.append(work) }
        if !waiting, let failed = agent.shownFailed { parts.append(failed.failedWords) }
        if let code = agent.codeLine { parts.append(code) }
        return parts.joined(separator: ", ")
    }

    // MARK: - Collapsed

    /// Words stand in the place of the state and its time.
    private var hasStanding: Bool { !isClosed && !waiting && agent.movedWord == nil && agent.standing != .plain }

    private func summary(_ clock: WordClock) -> some View {
        VStack(alignment: .leading, spacing: 3) {
            if dynamicTypeSize.isAccessibilitySize {
                // Stacked: nothing is cut to "au…".
                HStack(spacing: 7) { dot; name }
                kindText
                stateText(clock)
            } else if hasStanding {
                // These words are always whole: the kind goes first, then the name is cut.
                ViewThatFits(in: .horizontal) {
                    HStack(alignment: .firstTextBaseline, spacing: 7) {
                        dot
                        name.fixedSize()
                        kindText.fixedSize()
                        Spacer(minLength: 4)
                        stateText(clock).fixedSize()
                    }
                    HStack(alignment: .firstTextBaseline, spacing: 7) {
                        dot
                        name
                        Spacer(minLength: 4)
                        stateText(clock).fixedSize()
                    }
                }
            } else {
                // One line while it fits; else the state goes under the
                // name rather than cutting either.
                ViewThatFits(in: .horizontal) {
                    HStack(alignment: .firstTextBaseline, spacing: 7) {
                        dot
                        name.fixedSize()
                        kindText.fixedSize()
                        Spacer(minLength: 4)
                        stateText(clock).fixedSize()
                    }
                    VStack(alignment: .leading, spacing: 2) {
                        HStack(alignment: .firstTextBaseline, spacing: 7) { dot; name; kindText }
                        stateText(clock).padding(.leading, 15)
                    }
                }
            }
            if let line = lines.task {
                HStack(spacing: 4) {
                    Text(line)
                        .font(.subheadline)
                        .foregroundStyle(Theme.muted)
                        .lineLimit(showsDetails || dynamicTypeSize.isAccessibilitySize ? 3 : 1)
                        .multilineTextAlignment(.leading)
                    if !waiting {
                        Image(systemName: showsDetails ? "chevron.up" : "chevron.down")
                            .font(.system(size: 11, weight: .bold))
                            .foregroundStyle(Theme.muted)
                    }
                }
                .padding(.leading, 15)
            }
            if let plan = lines.plan {
                PlanCardLine(words: plan.line)
            } else if !waiting, let work = lines.work {
                PlanCardLine(words: work)
            }
            if !waiting, let failed = lines.failed { PlanCardLine(words: failed, color: Theme.ink) }
            // Said by the card's VoiceOver label.
            if !lines.codeParts.isEmpty {
                // One line while it fits; else the pull request starts its own.
                ViewThatFits(in: .horizontal) {
                    Text(lines.codeParts.joined(separator: " · "))
                    VStack(alignment: .leading, spacing: 2) {
                        ForEach(lines.codeParts, id: \.self) { Text($0).fixedSize(horizontal: false, vertical: true) }
                    }
                }
                .font(.footnote)
                .foregroundStyle(Theme.muted)
                .multilineTextAlignment(.leading)
                .padding(.leading, 15)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .contentShape(Rectangle())
    }

    private var dot: some View {
        AgentDot(agent: agent, isClosed: isClosed)
            .doneFlash(agent.dotState)
            .animation(Theme.ease, value: agent.dotState)
            .alignmentGuide(.firstTextBaseline) { $0[.bottom] - 1 }
    }

    private var name: some View {
        HStack(spacing: 5) {
            Text(agent.alias)
                .font(.body.weight(agent.isUnread ? .bold : .regular))
                .foregroundStyle(isClosed ? Theme.muted : Theme.ink)
                .lineLimit(dynamicTypeSize.isAccessibilitySize ? nil : 1)
                .accessibilityIdentifier(agent.isUnread ? "flock.agent.\(agent.alias).unread" : "")
            // Said by the card's VoiceOver value, so the glyphs are silent.
            if agent.isPinned {
                Image(systemName: "pin.fill")
                    .font(.caption)
                    .foregroundStyle(Theme.muted)
                    .accessibilityHidden(true)
                    .accessibilityIdentifier("flock.agent.\(agent.alias).pinned")
            }
            if agent.isMuted {
                Image(systemName: "bell.slash.fill")
                    .font(.caption)
                    .foregroundStyle(Theme.muted)
                    .accessibilityHidden(true)
                    .accessibilityIdentifier("flock.agent.\(agent.alias).muted")
            }
        }
    }

    @ViewBuilder
    private var kindText: some View {
        if let kind = agent.kind?.trimmedOrNil {
            Text(kind)
                .font(.caption)
                .foregroundStyle(Theme.muted)
        }
    }

    @ViewBuilder
    private func stateText(_ clock: WordClock) -> some View {
        if isClosed {
            Text(StillRow.closed)
                .font(.footnote.weight(.medium))
                .foregroundStyle(Theme.muted)
                .accessibilityIdentifier("flock.agent.\(agent.alias).state")
        } else {
            CardCallState(agent: agent, computer: computer) { agentState(clock) }
        }
    }

    @ViewBuilder
    private func agentState(_ clock: WordClock) -> some View {
        if hasStanding, let words = agent.standing.words(isLong: dynamicTypeSize.isAccessibilitySize, clock) {
            Text(words)
                .font(.footnote.weight(.medium))
                .foregroundStyle(Theme.textColor(for: agent.standing, at: clock.now))
                .contentTransition(.opacity)
                .animation(Theme.ease(reduceMotion: reduceMotion), value: words)
                .lineLimit(dynamicTypeSize.isAccessibilitySize ? nil : 1)
                .fixedSize(horizontal: false, vertical: dynamicTypeSize.isAccessibilitySize)
                .accessibilityIdentifier("flock.agent.\(agent.alias).state")
        } else {
            timedState
        }
    }

    private var timedState: some View {
        // Turns with the chat's "Working for 4 min".
        TimelineView(.minutes(since: agent.stateSince)) { context in
            let since = agent.timeInState(at: DemoClock.shifted(context.date))
            let word = agent.movedWord ?? Theme.word(for: agent.shownState)
            Text(since.map { "\(word) · \($0)" } ?? word)
                .font(.footnote.weight(waiting ? .semibold : .medium))
                .foregroundStyle(Theme.textColor(for: agent.shownState))
                .contentTransition(.numericText())
                .animation(Theme.ease, value: since)
                // Wraps at the accessibility sizes, where "Blocked · just
                // now" does not fit a line; never cut there.
                .lineLimit(dynamicTypeSize.isAccessibilitySize ? nil : 1)
                .fixedSize(horizontal: false, vertical: dynamicTypeSize.isAccessibilitySize)
                .accessibilityIdentifier("flock.agent.\(agent.alias).state")
        }
    }

    /// The round window button: opens the agent's live terminal.
    private var windowButton: some View {
        Button {
            // Another agent has its pane by now: that one was not tapped.
            guard !still.isReplaced else { return }
            openWindow(computer.map { .remoteAgent(agent.paneID, computer: $0) } ?? .agent(agent.paneID))
        } label: {
            Image(systemName: "apple.terminal")
                .font(.system(size: 16, weight: .medium))
                .foregroundStyle(Theme.ink)
                .frame(width: 36, height: 36)
                .background(Circle().fill(Theme.fill))
                .overlay(Circle().strokeBorder(Theme.line, lineWidth: 1))
                .frame(width: 44, height: 44)
                .contentShape(Circle())
                .hoverEffect()
        }
        .buttonStyle(.plain)
        .padding(.top, -6)
        .padding(.trailing, -4)
        .accessibilityLabel("Open \(agent.alias)'s window")
        .accessibilityHint(agent.isViewOnly ? "Shows its conversation" : "Shows the live terminal; you can type or press keys in it")
        .accessibilityIdentifier("flock.agent.\(agent.alias).window")
    }

    // MARK: - Expanded

    /// Pin to top · Mark as unread · Files, each on the agent's own
    /// computer: side by side while they fit, else one per line.
    @ViewBuilder
    private func actions(_ agent: Agent) -> some View {
        if dynamicTypeSize.isAccessibilitySize {
            VStack(alignment: .leading, spacing: 0) { actionButtons(agent, fixed: false) }
        } else {
            ViewThatFits(in: .horizontal) {
                HStack(spacing: 14) { actionButtons(agent, fixed: true) }
                VStack(alignment: .leading, spacing: 0) { actionButtons(agent, fixed: false) }
            }
        }
        if let attention = agent.attention, !attention.shared {
            Text("Seen and pinned on \(computer == nil ? "this computer" : model.computerName(computer)) only")
                .font(.caption)
                .foregroundStyle(Theme.muted)
                .accessibilityIdentifier("flock.agent.\(agent.alias).localOnly")
        }
    }

    private func actionButtons(_ agent: Agent, fixed: Bool) -> some View {
        Group {
            if agent.hasAttention, !agent.isViewOnly {
                Button {
                    model.setPinned(agent, !agent.isPinned, computer: computer)
                } label: {
                    Label(agent.isPinned ? "Unpin" : "Pin to top", systemImage: agent.isPinned ? "pin.slash" : "pin")
                }
                .accessibilityIdentifier("flock.agent.\(agent.alias).pinButton")
                if agent.canMarkUnread {
                    Button {
                        model.markUnread(agent, computer: computer)
                    } label: {
                        Label("Mark as unread", systemImage: "circle")
                    }
                    .accessibilityIdentifier("flock.agent.\(agent.alias).markUnreadButton")
                }
            }
            if showsFiles { filesButton }
        }
        .font(.subheadline.weight(.medium))
        .fixedSize(horizontal: fixed, vertical: !fixed)
        .buttonStyle(RowLinkStyle())
        .foregroundStyle(Theme.primaryText)
    }

    /// A link in the row: the whole 44 pt line is the target, not the text.
    private struct RowLinkStyle: ButtonStyle {
        func makeBody(configuration: Configuration) -> some View {
            configuration.label
                .frame(minHeight: 44, alignment: .leading)
                .contentShape(Rectangle())
                .opacity(configuration.isPressed ? 0.5 : 1)
        }
    }

    private func details(_ agent: Agent) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            CardTalkButton(agent: agent, computer: computer, style: .details)
            if agent.state == .working, let task = agent.currentTask?.trimmedOrNil {
                labelled("Working on", task)
            }
            if let result = agent.lastResult, let spoken = result.spoken?.trimmedOrNil {
                VStack(alignment: .leading, spacing: 2) {
                    labelled(result.at.map { "Last result · \($0.appFormatted(date: .omitted, time: .shortened))" } ?? "Last result", spoken)
                    if let detail = result.detail?.trimmedOrNil {
                        DisclosureGroup("Detail") {
                            MarkdownText(detail)
                                .font(.footnote)
                                .foregroundStyle(Theme.muted)
                                .frame(maxWidth: .infinity, alignment: .leading)
                                .textSelection(.enabled)
                        }
                        .font(.footnote.weight(.semibold))
                        .tint(Theme.primaryText)
                    }
                }
            }
            journal(agent)
            if showsEarlier { earlier(agent) }
            actions(agent)
            if let answered = agent.answeredQuestion {
                VStack(alignment: .leading, spacing: 2) {
                    Text("Last question (answered)")
                        .font(.caption.weight(.semibold))
                        .foregroundStyle(Theme.muted)
                    Text(answered)
                        .font(.subheadline)
                        .foregroundStyle(Theme.muted)
                        .fixedSize(horizontal: false, vertical: true)
                }
                .accessibilityElement(children: .combine)
            }
            if let space = linkedSpace(agent) {
                Button { openSpace() } label: {
                    Label {
                        Text("Space · \(space)\u{00A0}") + Text(Image(systemName: "chevron.right")).font(.caption2)
                    } icon: { Image(systemName: "folder") }
                }
                .font(.footnote.weight(.medium))
                .buttonStyle(RowLinkStyle())
                .foregroundStyle(Theme.primaryText)
                .accessibilityLabel("Open space \(space)")
                .accessibilityIdentifier("flock.agent.\(agent.alias).space")
            } else if let place = agent.workspaceLabel?.trimmedOrNil {
                Label("Space · \(place)", systemImage: "folder")
                    .font(.caption)
                    .foregroundStyle(Theme.muted)
                    .accessibilityLabel("Space: \(place)")
            }
        }
        .padding(.top, 10)
        .padding(.leading, 15)
        .overlay(alignment: .top) { Rectangle().fill(Theme.line).frame(height: 1) }
    }

    /// The newest journal entry: what the worker wrote, the files it
    /// touched and its tools. Without one yet, say so.
    @ViewBuilder
    private func journal(_ agent: Agent) -> some View {
        if let entry = agent.lastWorkerMessage, let message = entry.lastAssistant?.trimmedOrNil {
            VStack(alignment: .leading, spacing: 0) {
                VStack(alignment: .leading, spacing: 6) {
                    Text(journalTitle(entry))
                        .font(.caption.weight(.semibold))
                        .foregroundStyle(Theme.muted)
                    MarkdownText(message)
                        .font(.subheadline)
                        .foregroundStyle(Theme.ink)
                        .fixedSize(horizontal: false, vertical: true)
                        .textSelection(.enabled)
                    let files = entry.filesTouched ?? []
                    let tools = toolsLine(entry)
                    if !files.isEmpty || tools != nil {
                        OptionFlow(spacing: 5) {
                            ForEach(files, id: \.self) { file in
                                Text((file as NSString).lastPathComponent)
                                    .font(.caption.monospaced())
                                    .foregroundStyle(Theme.muted)
                                    .padding(.horizontal, 7)
                                    .padding(.vertical, 2)
                                    .background(RoundedRectangle(cornerRadius: 6).fill(Theme.card))
                                    .overlay(RoundedRectangle(cornerRadius: 6).strokeBorder(Theme.line, lineWidth: 1))
                            }
                            if let tools {
                                Text(tools)
                                    .font(.caption)
                                    .foregroundStyle(Theme.muted)
                                    .padding(.vertical, 2)
                            }
                        }
                    }
                }
                .accessibilityElement(children: .combine)
                .accessibilityIdentifier("flock.agent.\(agent.alias).message")
                // Outside the combined message, so VoiceOver reaches it.
                if offersWholeMessage {
                    Button("Read the whole message") { model.showWholeMessage(of: agent, computer: computer, from: sceneID) }
                        .font(.footnote.weight(.medium))
                        .buttonStyle(RowLinkStyle())
                        .foregroundStyle(Theme.primaryText)
                        .accessibilityIdentifier("flock.agent.\(agent.alias).message.whole")
                }
            }
            .padding(.horizontal, 12)
            .padding(.top, 10)
            .padding(.bottom, offersWholeMessage ? 0 : 10) // the button's 44 pt are the room below
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(RoundedRectangle(cornerRadius: 12, style: .continuous).fill(Theme.fill))
        } else if agent.awaitsFirstMessage {
            Text("Nothing from \(agent.alias) yet. Its first message shows here when it stops.")
                .font(.footnote)
                .foregroundStyle(Theme.muted)
                .fixedSize(horizontal: false, vertical: true)
        }
    }

    /// iPad: the worker's messages before the newest, newest first, one
    /// line each.
    @ViewBuilder
    private func earlier(_ agent: Agent) -> some View {
        let entries = agent.earlierWorkerMessages()
        if !entries.isEmpty {
            VStack(alignment: .leading, spacing: 4) {
                Text("Earlier")
                    .font(.caption.weight(.semibold))
                    .foregroundStyle(Theme.muted)
                ForEach(Array(entries.enumerated()), id: \.offset) { _, entry in
                    HStack(alignment: .firstTextBaseline, spacing: 8) {
                        Text([entry.at?.appFormatted(date: .omitted, time: .shortened), entry.event?.trimmedOrNil].compactMap { $0 }.joined(separator: " · "))
                            .font(.footnote.monospacedDigit())
                            .foregroundStyle(Theme.muted)
                            .fixedSize()
                        Text(entry.lastAssistant?.trimmedOrNil ?? "")
                            .font(.footnote)
                            .foregroundStyle(Theme.ink)
                            .lineLimit(dynamicTypeSize.isAccessibilitySize ? 3 : 1)
                    }
                    .accessibilityElement(children: .combine)
                }
            }
            .accessibilityIdentifier("flock.agent.\(agent.alias).earlier")
        }
    }

    private func journalTitle(_ entry: Agent.JournalEntry) -> String {
        var title = "\(agent.alias) wrote"
        if let event = entry.event?.trimmedOrNil { title += " when \(event)" }
        if let at = entry.at { title += " · \(at.appFormatted(date: .omitted, time: .shortened))" }
        return title
    }

    private func toolsLine(_ entry: Agent.JournalEntry) -> String? {
        guard let tools = entry.tools, !tools.isEmpty else { return nil }
        return tools.sorted { $0.value == $1.value ? $0.key < $1.key : $0.value > $1.value }
            .map { "\($0.key) ×\($0.value)" }
            .joined(separator: " · ")
    }

    private func labelled(_ title: String, _ text: String) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(title)
                .font(.caption.weight(.semibold))
                .foregroundStyle(Theme.muted)
            MarkdownText(text)
                .font(.body)
                .foregroundStyle(Theme.ink)
                .fixedSize(horizontal: false, vertical: true)
                .textSelection(.enabled)
        }
        .accessibilityElement(children: .combine)
    }
}

extension String {
    /// Trimmed, or nil when nothing is left.
    var trimmedOrNil: String? {
        let t = trimmingCharacters(in: .whitespacesAndNewlines)
        return t.isEmpty ? nil : t
    }
}

/// What VoiceOver adds to an agent: "Unread", "Pinned", "Muted space".
enum AgentAttentionWords {
    static func value(_ agent: Agent) -> String {
        var words: [String] = []
        if agent.isUnread { words.append("Unread") }
        if agent.isPinned { words.append("Pinned") }
        if agent.isMuted { words.append("Muted space") }
        return words.joined(separator: ", ")
    }
}

/// Marks an agent seen while it is on screen: its window is open or its
/// card is expanded, and the app is in front. `SeenTracker` writes once per
/// turn, so a window left open marks each new turn as it ends.
struct SeenWhileVisible: ViewModifier {
    let paneID: String
    /// The agent's computer (nil: the current one), where the mark goes.
    var computer: String? = nil
    let visible: Bool
    /// Read so a new turn (or a mark that changed) looks again.
    let attention: AgentAttention?

    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.scenePhase) private var scenePhase

    func body(content: Content) -> some View {
        content
            .task(id: Key(visible: visible, turn: attention?.turn, seen: attention?.seen, phase: scenePhase == .active)) {
                guard visible else { return }
                model.markVisible([paneID], appActive: scenePhase == .active, computer: computer)
            }
    }

    private struct Key: Equatable {
        var visible: Bool
        var turn: Int?
        var seen: Int?
        var phase: Bool
    }
}

/// A factory project on the Agents list, in the shape of an agent's card (dev/design/0022-ios-factory-pages.md):
/// what it is, how far it is, and what is wrong. A tap opens the project.
struct FactoryProjectCard: View {
    let item: FactoryAgentsList.Item
    let computer: ComputerSnapshot?
    let dialog: ApprovalFlow.Card?
    let answer: (String, [Int]) -> Void
    /// iPad: shows the project in the detail; nil pushes it.
    var onOpen: (() -> Void)?

    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @State private var actions = FactoryProjectActions()

    private var session: ComputerModel? { model.fleet.model(computer?.id ?? model.currentComputerID) }
    private var isOffline: Bool { if case .offline = session?.reachability { true } else { false } }
    /// Under the name, past the dot.
    private static let indent: CGFloat = 15

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Group {
                if let onOpen {
                    Button(action: onOpen) { summary }
                } else {
                    NavigationLink(value: FactoryProjectRoute(head: item.head, computerID: computer?.id ?? model.currentComputerID)) { summary }
                }
            }
            .buttonStyle(.plain)
            .accessibilityLabel([item.accessibilitySummary, computer?.name.trimmedOrNil].compactMap { $0 }.joined(separator: ", "))
            .accessibilityIdentifier("flock.factory.\(item.id)")
            Group {
                if let folder = item.resumableFolder { resumeRow(folder) }
                if actions.error != nil { FactoryActionFailure(head: item.head, actions: actions, computerName: computer?.name) }
                if let cause = item.alertLine { alert(cause) }
                if item.coordinatorBlocked { stuck }
            }
            .padding(.leading, Self.indent)
        }
        .padding(EdgeInsets(top: 12, leading: 14, bottom: 12, trailing: 12))
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Theme.card, in: .rect(cornerRadius: Theme.Radius.card))
        .overlay(RoundedRectangle(cornerRadius: Theme.Radius.card)
            .strokeBorder(item.coordinatorBlocked ? Theme.blocked : Theme.line, lineWidth: item.coordinatorBlocked ? 1.5 : 1))
    }

    private var summary: some View {
        VStack(alignment: .leading, spacing: 3) {
            if dynamicTypeSize.isAccessibilitySize {
                HStack(spacing: 7) { dot; name }
                kind
                state
            } else {
                ViewThatFits(in: .horizontal) {
                    HStack(alignment: .firstTextBaseline, spacing: 7) { dot; name; kind; Spacer(minLength: 4); state }.fixedSize(horizontal: false, vertical: true)
                    VStack(alignment: .leading, spacing: 2) {
                        HStack(alignment: .firstTextBaseline, spacing: 7) { dot; name; kind }
                        state.padding(.leading, Self.indent)
                    }
                }
            }
            VStack(alignment: .leading, spacing: 3) {
                item.path.map { Text($0).font(.caption.monospaced()) }
                Text(item.head.goal).font(.subheadline)
                FactoryProgressBar(counts: item.barCounts, offline: isOffline).padding(.vertical, 5)
                if item.resumableFolder == nil { FactoryCountsLine(item: item) }
            }
            .foregroundStyle(Theme.muted)
            .multilineTextAlignment(.leading)
            .padding(.leading, Self.indent)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .contentShape(Rectangle())
    }

    private var dot: some View {
        Circle().fill(item.tone.color).frame(width: 8, height: 8).alignmentGuide(.firstTextBaseline) { $0[.bottom] - 1 }
    }

    private var name: some View { Text(item.head.name).font(.body.weight(.semibold)).foregroundStyle(Theme.ink) }
    private var kind: some View {
        Text(FactoryAgentsList.Item.mark)
            .font(.caption2.weight(.semibold))
            .foregroundStyle(Theme.muted)
            .padding(.horizontal, 6)
            .padding(.vertical, 2)
            .overlay(RoundedRectangle(cornerRadius: 5, style: .continuous).strokeBorder(Theme.outline))
            .fixedSize()
    }

    private var state: some View {
        HStack(spacing: 8) {
            Text(item.stateWord.capitalizedFirst).font(.footnote.weight(.medium)).foregroundStyle(item.tone.textColor)
            Image(systemName: "chevron.right").font(.footnote.weight(.semibold)).foregroundStyle(Theme.chevron)
        }
    }

    /// The counts are in the summary's words already.
    private func resumeRow(_ folder: String) -> some View {
        let counts = FactoryCountsLine(item: item).accessibilityHidden(true)
        let resume = FactoryResumeButton(head: item.head, folder: folder, computer: session, actions: actions)
            .buttonStyle(PillButtonStyle(fullWidth: false))
        return ViewThatFits(in: .horizontal) {
            HStack(spacing: 8) { counts.fixedSize(); Spacer(minLength: 8); resume }
            VStack(alignment: .leading, spacing: 8) { counts; resume }
        }
    }

    @ViewBuilder private func alert(_ cause: String) -> some View {
        Divider().overlay(Theme.line)
        HStack(alignment: .firstTextBaseline, spacing: 8) {
            Image(systemName: "exclamationmark.triangle").accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 2) {
                Text(cause).accessibilityIdentifier("factoryProject.alert.cause")
                item.alertFixLine.map {
                    Text($0).font(.footnote).foregroundStyle(Theme.muted).accessibilityIdentifier("factoryProject.alert.fix")
                }
            }
        }
        .font(.subheadline.weight(.semibold))
        .foregroundStyle(item.alertIsAmber ? Theme.blockedText : Theme.muted)
    }

    /// The coordinator waits at a prompt of its own.
    @ViewBuilder private var stuck: some View {
        Divider().overlay(Theme.line)
        Text(item.stuckHeading).font(.subheadline.weight(.semibold)).foregroundStyle(Theme.blockedText)
        if let dialog {
            ApprovalCardView(card: dialog, embedded: true, idPrefix: "question.\(item.id)",
                             coordinatorHint: item.stuckNoHint, computer: computer?.id) { answer(dialog.pending.id, $0) }
                .padding([.horizontal, .bottom], -12)  // the card's own padding is there already
        }
    }
}
