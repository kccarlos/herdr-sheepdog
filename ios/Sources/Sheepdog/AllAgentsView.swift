import SheepdogKit
import SwiftUI

/// iPad ▸ All agents (canvas "iPad — All agents"): every running agent as
/// an `AgentCard` in two columns, the filters All / Waiting / Working, and
/// Expand all. Expanded cards also list up to 3 earlier messages. A
/// waiting card carries its question and answer buttons, as on iPhone.
/// With one computer there are no computer sections.
struct AllAgentsView: View {
    private enum CardItem: Identifiable {
        case ask(PendingAction)
        case head(FactoryAgentsList.Item)
        case agent(Agent)

        var id: String {
            switch self {
            case let .ask(a): return "ask:\(a.id)"
            case let .head(h): return "head:\(h.id)"
            case let .agent(a): return "agent:\(a.paneID)"
            }
        }
    }

    let leading: AnyView?
    @EnvironmentObject private var model: SessionViewModel
    @Environment(SceneUI.self) private var ui
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @State private var filter: AgentFilter = .all
    @State private var openDone: Set<String> = []
    @State private var hold = ListHold()
    @AccessibilityFocusState private var voiceOver: String?

    private var search: AgentSearch { ui.search.search }
    /// The list as it is now, and as it is drawn: while a finger is on it, as it stood then.
    private var live: ListShown { model.listShown(model.sectionSnapshots) }
    private var drawn: ListShown { hold.drawn ?? live }
    private var everyAgent: FactoryAgentsList { drawn.factory }
    /// The current computer's list, as the search leaves it.
    private var factoryList: FactoryAgentsList { everyAgent.matching(search) }
    private var paneState: FlockPaneState { model.flockPaneState(hasAgents: !everyAgent.isEmpty || !model.endedAgents.isEmpty) }
    private var shown: [Agent] { factoryList.shown(filter) }

    private var settledFactoryAsk: PendingAction? { search.isEmpty ? everyAgent.settledAsk(from: drawn.approval) : nil }

    private var currentHasMatches: Bool { factoryList.hasMatches(filter, settled: settledFactoryAsk) }

    private var showsPlans: Bool { search.isEmpty && filter != .working && drawn.plans[model.currentComputerID]?.isEmpty == false }

    private var showsEnded: Bool { search.isEmpty && filter == .all && (!drawn.ended.isEmpty || model.earlierAgentsAvailable) }

    private var expandAll: ExpandAll { ExpandAll(shown: shown) { model.questionCard(for: $0) != nil } }

    private var allExpanded: Bool { expandAll.allExpanded(model.agentsModel.expandedAgents) }

    private var kept: KeptFlock? { drawn.kept[model.currentComputerID] }

    private var subtitle: String { ComputerSnapshot.allAgentsSummary(current: everyAgent, away: kept != nil, others: model.otherSnapshots) }

    var body: some View {
        let _ = hold.take(live)
        VStack(spacing: 0) {
            header
            if model.notices.banner != nil {
                SessionBanners()
                    .padding(.top, 8)
            }
            if paneState == .content || !model.otherSnapshots.isEmpty {
                AgentSearchField(search: ui.search)
                    .padding(.horizontal, 24)
                    .padding(.top, 10)
            }
            if paneState != .content, model.otherSnapshots.isEmpty {
                if model.showsComputerHeader {
                    ComputerHeaderRow(id: model.currentComputerID).padding(.horizontal, 24).padding(.top, 14)
                }
                FlockUnavailableView(state: paneState, addsComputer: false)
            } else if kept == nil, search.isEmpty, !currentHasMatches, !showsPlans, !showsEnded, model.otherSnapshots.isEmpty {
                ContentUnavailableView {
                    Label(filter.emptyText, systemImage: filter == .waiting ? "hand.raised" : "square.grid.2x2")
                } actions: {
                    if filter != .all {
                        Button("Show all") { filter = .all }
                            .accessibilityIdentifier("allAgents.showAll")
                    }
                }
                .frame(maxHeight: .infinity)
                // Centred in the whole detail, not above the dock: when the
                // dock's coach mark goes, Show all stays under the finger.
                .ignoresSafeArea(.container, edges: .bottom)
                // A container, so Show all keeps its own identifier.
                .accessibilityElement(children: .contain)
                .accessibilityIdentifier("allAgents.empty")
            } else {
                grid
            }
        }
        .animation(Theme.ease, value: model.notices.banner)
        .animation(Theme.ease(reduceMotion: reduceMotion), value: filter)
        .onChange(of: model.navigation.focusedAgent, initial: true) { _, _ in
            ensureFocusedAgentVisible()
        }
    }

    // MARK: Header

    private var header: some View {
        HStack(spacing: 12) {
            if let leading { leading }
            VStack(alignment: .leading, spacing: 0) {
                Text("All agents")
                    .font(.headline)
                    .foregroundStyle(Theme.ink)
                    .lineLimit(1)
                Text(subtitle)
                    .font(.caption)
                    .foregroundStyle(Theme.muted)
                    .lineLimit(2)
                    .fixedSize(horizontal: false, vertical: true)
                    .contentTransition(.numericText())
            }
            .accessibilityElement(children: .combine)
            .accessibilityAddTraits(.isHeader)
            .accessibilityIdentifier("allAgents.title")
            Spacer(minLength: 8)
            filterControl
            Button {
                withAnimation(Theme.ease(reduceMotion: reduceMotion)) { toggleAll() }
            } label: {
                Text(allExpanded ? "Collapse all" : "Expand all")
                    .font(.footnote.weight(.medium))
                    .foregroundStyle(Theme.ink)
                    .padding(.horizontal, 12)
                    .frame(minHeight: 34)
                    .background(Capsule().fill(Theme.card))
                    .overlay(Capsule().strokeBorder(Theme.line, lineWidth: 1))
                    .frame(minHeight: 44)
                    .contentShape(Capsule())
                    .hoverEffect()
            }
            .buttonStyle(.plain)
            .accessibilityIdentifier("allAgents.expandAll")
        }
        .padding(.leading, leading == nil ? 24 : 10)
        .padding(.trailing, 12)
        .frame(minHeight: 52)
        .overlay(alignment: .bottom) { Rectangle().fill(Theme.line).frame(height: 1) }
        .dynamicTypeSize(...DynamicTypeSize.xxLarge)
    }

    private var filterControl: some View {
        HStack(spacing: 2) {
            ForEach(AgentFilter.allCases) { option in
                let on = option == filter
                Button {
                    filter = option
                } label: {
                    Text(option.title)
                        .font(.footnote.weight(on ? .semibold : .regular))
                        .foregroundStyle(Theme.ink)
                        .padding(.horizontal, 12)
                        .frame(minHeight: 28)
                        .background(RoundedRectangle(cornerRadius: 8, style: .continuous).fill(on ? Theme.selected : .clear))
                        .shadow(color: .black.opacity(on ? 0.1 : 0), radius: 1, y: 1)
                        .contentShape(Rectangle())
                        .hoverEffect(.highlight)
                }
                .buttonStyle(.plain)
                .accessibilityAddTraits(on ? .isSelected : [])
                .accessibilityIdentifier("allAgents.filter.\(option.rawValue)")
            }
        }
        .padding(3)
        .background(RoundedRectangle(cornerRadius: 11, style: .continuous).fill(Theme.track))
        .frame(minHeight: 44)
        .accessibilityElement(children: .contain)
        .accessibilityLabel("Filter")
    }

    private func toggleAll() {
        model.agentsModel.expandedAgents = expandAll.toggled(model.agentsModel.expandedAgents)
    }

    // MARK: Grid

    @ViewBuilder
    private var grid: some View {
        ScrollViewReader { proxy in
            ScrollView {
                VStack(alignment: .leading, spacing: 14) {
                    let sections = drawn.computers
                    if !search.isEmpty {
                        found(sections)
                    } else if sections.isEmpty {
                        ComputerHeaderRow(id: model.currentComputerID).keepsHeight("computer")
                        if let kept {
                            lastSeen(kept, computer: nil)
                        } else {
                            if filter != .working { PlanRows(computerID: model.currentComputerID, plans: drawn.plans[model.currentComputerID]) }
                            sectioned(factoryList, computer: nil)
                            if showsEnded { EndedAgentsSection(listed: drawn.ended) }
                        }
                    } else {
                        ForEach(sections) { computer in
                            let offline: Bool = { if case .offline = computer.reachability { return true }; return false }()
                            ComputerHeaderRow(id: computer.id)
                                .keepsHeight("computer.\(computer.id)")
                                .padding(.top, computer.id == sections.first?.id ? 0 : 10)
                                .task(id: computer.reachability) { await model.learnPlans(on: computer.id) }
                            if model.isComputerExpanded(computer.id) {
                                if filter != .working, !offline { PlanRows(computerID: computer.id, plans: drawn.plans[computer.id]) }
                                if let line = drawn.turnedDown[computer.id] {
                                    TurnedDownRow(line: line) { model.perform($0, on: computer.id) }
                                } else if let kept = drawn.kept[computer.id] {
                                    lastSeen(kept, computer: computer.isCurrent ? nil : computer.id)
                                } else if computer.isCurrent {
                                    sectioned(factoryList, computer: nil)
                                    if showsEnded { EndedAgentsSection(listed: drawn.ended) }
                                } else if offline {
                                    OfflineComputerRow(name: computer.name, lastSeen: computer.lastSeen(), update: computer.updateMessage) { model.session(computer.id)?.retry() }
                                } else {
                                    sectioned(computer.factoryList, computer: computer)
                                }
                            }
                        }
                    }
                    if search.isEmpty, filter == .all { MovedFoot(moved: drawn.moved) }
                }
                .padding(.horizontal, 24)
                .padding(.vertical, 14)
                .closesOpenRow(model.rowMoves)
                .environment(\.answersWait, model.rowMoves.hold.holds)
            }
            .closesOpenRowBelow(model.rowMoves)
            .standsStill(hold, moves: model.rowMoves, drawn: drawn, cards: drawnCards)
            .onChange(of: model.currentComputerID) { hold.end() }
            .onChange(of: live.turnedDown) { if !live.turnedDown.isEmpty { hold.end() } }
            .onChange(of: voiceOver) { _, row in
                if row != nil { hold.focusMoved(drawn, cards: drawnCards) }
            }
            .onChange(of: hold.isHeld) { _, isHeld in
                // A row that changes its section is drawn anew: the focus goes with its agent.
                guard !isHeld, UIAccessibility.isVoiceOverRunning, let row = voiceOver else { return }
                Task {
                    try? await Task.sleep(for: .milliseconds(300))
                    if voiceOver == nil { voiceOver = row }
                }
            }
            .onChange(of: model.rowMoves.voiceOver) { _, key in
                guard let key else { return }
                voiceOver = key
                model.rowMoves.voiceOver = nil
            }
            .scrollDismissesKeyboard(.interactively)
            .accessibilityIdentifier("allAgents.grid")
            .onAppear { scrollToFocus(proxy) }
            .onChange(of: model.navigation.focusedAgent) { _, _ in scrollToFocus(proxy) }
            .onChange(of: renderedFocusToken) { _, _ in scrollToFocus(proxy) }
        }
    }

    /// The questions on the cards as they are drawn.
    private func drawnCards() -> [String: ApprovalFlow.Card] {
        var cards: [String: ApprovalFlow.Card] = [:]
        for agent in everyAgent.agents.all { cards[agent.paneID] = model.questionCard(for: agent.paneID) }
        for computer in drawn.computers where !computer.isCurrent {
            for agent in computer.agents { cards[RowMoves.key(agent.paneID, computer.id)] = model.remoteCard(computer: computer.id, paneID: agent.paneID) }
        }
        return cards
    }

    /// While the user looks for something: the agents it finds that the filter shows, then the chats.
    /// Computer sections open for it, and those with nothing are left out.
    @ViewBuilder
    private func found(_ sections: [ComputerSnapshot]) -> some View {
        let others = sections.filter { !$0.isCurrent && $0.reachability.isOnline && !found(in: $0.factoryList.matching(search)).isEmpty }
        let moved = factoryList.agents.moved.filter(filter.matches)
        if let kept {
            if !sections.isEmpty { ComputerHeaderRow(id: model.currentComputerID) }
            lastSeen(kept, computer: nil)
        } else if !shown.isEmpty || !moved.isEmpty {
            if !sections.isEmpty { ComputerHeaderRow(id: model.currentComputerID) }
            sectioned(factoryList, computer: nil)
            columns(moved.map(CardItem.agent), computer: nil, firstAskID: nil)
        }
        ForEach(others) { computer in
            ComputerHeaderRow(id: computer.id)
            sectioned(computer.factoryList.matching(search), computer: computer)
            columns(computer.factoryList.matching(search).agents.moved.filter(filter.matches).map(CardItem.agent), computer: computer, firstAskID: nil)
        }
        if kept == nil, shown.isEmpty, moved.isEmpty, others.isEmpty { NoAgentFound() }
        ChatHitsSection(search: ui.search) { hit in
            hit.agent(current: everyAgent, others: sections).flatMap { $0.group != .notRunning && filter.matches($0) ? $0 : nil }
        }
    }

    /// A computer's list without a connection.
    private func lastSeen(_ kept: KeptFlock, computer: String?) -> some View {
        LazyVGrid(columns: Array(repeating: GridItem(.flexible(), spacing: 14, alignment: .top), count: dynamicTypeSize.isAccessibilitySize ? 1 : 2), spacing: 12) {
            KeptAgentRows(kept: kept, computer: computer, search: search)
        }
    }

    /// What a search finds in a list: also what was put away or put off.
    private func found(in list: FactoryAgentsList) -> [Agent] { list.shown(filter) + list.agents.moved.filter(filter.matches) }

    /// Agents and factory project heads under Needs you / Working / Stopped / Done.
    @ViewBuilder
    private func sectioned(_ list: FactoryAgentsList, computer: ComputerSnapshot?) -> some View {
        let agents = list.shown(filter)
        if computer != nil, !list.hasFactoryContent {
            columns(agents.map(CardItem.agent), computer: computer, firstAskID: nil)
        } else {
            let id = computer?.id ?? model.currentComputerID
            let settled = computer == nil ? settledFactoryAsk : nil
            let asks = list.asks(filter, settled: settled)
            let needsHeads = filter == .working ? [] : list.needsYouHeads
            let workHeads = filter == .waiting ? [] : list.workingHeads
            let stopHeads = filter == .all ? list.stoppedHeads : []
            let doneHeads = filter == .all ? list.finishedHeads : []
            let groups: [(AgentGroup, [CardItem])] = [
                (.needsYou, asks.map(CardItem.ask) + needsHeads.map(CardItem.head)
                    + agents.filter { $0.group == .needsYou }.map(CardItem.agent)),
                (.working, workHeads.map(CardItem.head) + agents.filter { $0.group == .working }.map(CardItem.agent)),
                (.running, agents.filter { $0.group == .running }.map(CardItem.agent)),
                (.done, doneHeads.map(CardItem.head) + agents.filter { $0.group == .done }.map(CardItem.agent)),
            ]
            ForEach(groups, id: \.0) { group, items in
                if group == .done && !stopHeads.isEmpty {
                    AgentSectionHeader(group: .working, count: stopHeads.count, title: "Stopped")
                    columns(stopHeads.map(CardItem.head), computer: computer, firstAskID: nil)
                }
                if !items.isEmpty {
                    let folded = group == .done && !doneHeads.isEmpty
                    if folded {
                        SectionFoldRow(title: "Done (\(items.count))", expanded: openDone.contains(id),
                                       identifier: "flock.section.done") { openDone.formSymmetricDifference([id]) }
                    } else {
                        AgentSectionHeader(group: group, count: items.count)
                    }
                    if !folded || openDone.contains(id) {
                        columns(items, computer: computer, firstAskID: asks.first?.id)
                    }
                }
            }
        }
    }

    /// Two columns of independent heights (no row gaps), one at the
    /// accessibility sizes.
    @ViewBuilder
    private func columns(_ items: [CardItem], computer: ComputerSnapshot?, firstAskID: String?) -> some View {
        let split = AgentFilter.columns(items, accessibilitySize: dynamicTypeSize.isAccessibilitySize)
        if split.count == 1 {
            column(items, computer: computer, firstAskID: firstAskID)
        } else {
            HStack(alignment: .top, spacing: 14) {
                column(split[0], computer: computer, firstAskID: firstAskID)
                column(split[1], computer: computer, firstAskID: firstAskID)
            }
        }
    }

    /// `computer` is another computer's snapshot, nil for the current one.
    private func column(_ items: [CardItem], computer: ComputerSnapshot?, firstAskID: String?) -> some View {
        let first = computer == nil && factoryList.factoryAsks.isEmpty && factoryList.needsYouHeads.isEmpty
            ? shown.first { hold.question($0.paneID, on: nil, now: model.questionCard(for: $0.paneID)).card != nil }?.paneID : nil
        let ownerID = computer?.id ?? model.currentComputerID
        return LazyVStack(spacing: 12) {
            ForEach(items) { item in
                switch item {
                case let .ask(ask):
                    let card = model.factoryAskCard(ask, computer: computer)
                    ApprovalCardView(card: card, primary: computer == nil && ask.id == firstAskID,
                                     idPrefix: "factoryAsk.\(ask.id)") {
                        model.answer(question: card.pending.id, options: $0, on: ownerID)
                    }
                    .keepsHeight("ask.\(ask.id)", grows: true)
                case let .head(headItem):
                    let dialog = headItem.coordinatorDialog.map { model.factoryAskCard($0, computer: computer) }
                    FactoryProjectCard(item: headItem, computer: computer, dialog: dialog,
                                       answer: { model.answer(question: $0, options: $1, on: ownerID) },
                                       onOpen: {
                                           ui.detail = .factoryProject(computerID: ownerID, projectID: headItem.id)
                                           ui.detailPath = NavigationPath()
                                       })
                                       .keepsHeight("head.\(computer?.id ?? "").\(headItem.id)", grows: true)
                case let .agent(agent):
                    let key = RowMoves.key(agent.paneID, computer?.id)
                    let row = hold.row(agent, on: computer?.id)
                    let (question, isOver) = hold.question(key, on: computer?.id, now: computer.map { model.remoteCard(computer: $0.id, paneID: agent.paneID) }
                        ?? model.questionCard(for: agent.paneID))
                    SwipeRow(agent: row.agent, computer: computer?.id, isClosed: row.isClosed, next: { neighbour(of: key, on: computer) }) { touch in AgentCard(
                        agent: row.agent, question: question, primary: agent.paneID == first,
                        voiceQuestion: computer == nil && question?.pending.id == model.approval?.pending.id,
                        showsEarlier: true, computer: computer?.id, row: row,
                        expanded: Binding(
                            get: { model.agentsModel.expandedAgents.contains(key) },
                            set: { open in
                                if open { model.agentsModel.expandedAgents.insert(key) }
                                else { model.agentsModel.expandedAgents.remove(key) }
                            }
                        ),
                        answer: { if !touch.moved, !isOver { model.answer(question: $0, options: $1, on: ownerID) } } // a touch that moved never answers
                    ) }
                    .transformEnvironment(\.answersWait) { if isOver { $0 = true } }
                    .accessibilityFocused($voiceOver, equals: key)
                    .id(key)
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .top)
    }

    /// The card after this one in its computer's list, else the one before.
    private func neighbour(of key: String, on computer: ComputerSnapshot?) -> String? {
        let list = computer?.factoryList.matching(search) ?? factoryList
        let keys = list.shown(filter).map { RowMoves.key($0.paneID, computer?.id) }
        guard let at = keys.firstIndex(of: key) else { return nil }
        return at + 1 < keys.count ? keys[at + 1] : at > 0 ? keys[at - 1] : nil
    }

    private func ensureFocusedAgentVisible() {
        if model.navigation.focusedAgent != nil { hold.end() }
        guard let target = model.navigation.focusedAgent, filter != .all else { return }
        let isOther = target.isOtherComputer(currentComputerID: model.currentComputerID)
        let matchingAgent: Agent?
        if isOther, let cid = target.computerID {
            guard model.showsComputerLabels else { return }
            let agents = model.sectionSnapshots.first(where: { $0.id == cid })?.factoryList.agents.running ?? []
            matchingAgent = agents.first(where: { $0.paneID == target.paneID })
        } else {
            matchingAgent = everyAgent.agents.running.first(where: { $0.paneID == target.paneID })
        }
        if matchingAgent == nil || !filter.matches(matchingAgent!) {
            filter = .all
        }
    }

    private var renderedFocusToken: [String] {
        var ids = everyAgent.agents.running.map(\.paneID)
        for computer in model.sectionSnapshots where !computer.isCurrent {
            if case .offline = computer.reachability { continue }
            ids.append(contentsOf: computer.factoryList.agents.running.map { "\(computer.id)|\($0.paneID)" })
        }
        return ids
    }

    private func scrollToFocus(_ proxy: ScrollViewProxy) {
        guard let target = model.navigation.focusedAgent else { return }
        ensureFocusedAgentVisible()
        let isOther = target.isOtherComputer(currentComputerID: model.currentComputerID)
        if isOther, let cid = target.computerID {
            guard model.showsComputerLabels else { return }
            model.agentsModel.expandComputer(cid)
        } else {
            model.agentsModel.expandComputer(model.currentComputerID)
        }
        guard target.isTargetPresent(
            currentComputerID: model.currentComputerID,
            sectioned: model.showsComputerLabels,
            currentAgents: everyAgent.agents.running,
            otherComputerAgents: { cid in
                guard let comp = model.sectionSnapshots.first(where: { $0.id == cid }) else { return nil }
                if case .offline = comp.reachability { return nil }
                return comp.factoryList.agents.running
            }
        ) else { return }
        ui.search.clear()  // it may hide the agent
        let scrollID: String
        if isOther, let cid = target.computerID {
            let key = "\(cid)|\(target.paneID)"
            if model.remoteCard(computer: cid, paneID: target.paneID) == nil {
                model.agentsModel.expandedAgents.insert(key)
            }
            scrollID = key
        } else {
            if model.questionCard(for: target.paneID) == nil {
                model.agentsModel.expandedAgents.insert(target.paneID)
            }
            scrollID = target.paneID
        }
        DispatchQueue.main.async {
            guard model.navigation.focusedAgent == target else { return }
            withAnimation(Theme.ease(reduceMotion: reduceMotion)) {
                proxy.scrollTo(scrollID, anchor: .top)
            }
            model.navigation.focusedAgent = nil
        }
    }
}
