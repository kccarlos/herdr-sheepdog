import SheepdogKit
import SwiftUI

/// What the iPad detail shows (canvas "iPad — …" boards).
enum IPadDetail: Hashable {
    case conversation
    case allAgents
    case agent(String)
    /// Two agents side by side (stacked in portrait).
    case pair(String, String)
    case factoryProject(computerID: String, projectID: String)
    case project(ProjectRoute)

    /// Whether the floating voice capsule is over this detail. An agent's
    /// terminal has its own composer and key bar at the foot, and the
    /// capsule must never cover them: it waits at the sidebar's foot
    /// instead, or, with the sidebar hidden, is not there at all.
    var showsCapsule: Bool {
        switch self {
        case .conversation, .allAgents, .factoryProject: return true
        case .agent, .pair, .project: return false
        }
    }

    /// The agents on screen, in pane order.
    var panes: [String] {
        switch self {
        case let .agent(id): return [id]
        case let .pair(a, b): return [a, b]
        case .conversation, .allAgents, .factoryProject, .project: return []
        }
    }
}

/// The iPad layout at regular width (dev/design/0007-app-redesign.md
/// section 6): a `NavigationSplitView` with the sidebar (Conversation, All
/// agents, the agents by space) and the detail (an agent's window, the
/// Conversation in a 720 pt column, or All agents). The voice capsule
/// floats at the foot of the detail (`IPadDock`), centred in what the
/// sidebar leaves, as on iPhone.
struct IPadRootView: View {
    @EnvironmentObject private var model: SessionViewModel
    @Environment(SceneUI.self) private var ui
    private let scenes = SceneCoordinator.shared
    @Environment(\.sceneID) private var sceneID
    /// The orientation the split view was made for, nil before the first layout. It is set together
    /// with the columns, so the split view made for it starts with them: set after it was made, a
    /// sheet's keyboard delayed its first layout and it put back the sidebar (`.all`).
    @State private var turned: Bool?
    /// The window's width: room for a call's column or not.
    @State private var width: CGFloat = 0

    var body: some View {
        #if DEBUG
        let _ = RenderProbe.hit("ipad.root") // with ui.columns.set (SceneUI.columns): remove together
        #endif
        ZStack {
            // Not before the orientation is known. A split view made earlier is later given back the
            // sidebar a relaunched app had, over the columns set for it: in portrait, over the detail.
            if let portrait = turned {
                // One value for both columns, so they never disagree on where the capsule is.
                let sidebarShown = !(ui.columns == .detailOnly || (ui.columns == .automatic && portrait))
                HStack(spacing: 0) {
                    NavigationSplitView(columnVisibility: Bindable(ui).columns) {
                        IPadSidebar(portrait: portrait, sidebarShown: sidebarShown)
                            .navigationSplitViewColumnWidth(390)
                            .toolbar(removing: .sidebarToggle)
                            .toolbar(.hidden, for: .navigationBar)
                    } detail: {
                        NavigationStack(path: Bindable(ui).detailPath) {
                            IPadDetailView(sidebarHidden: !sidebarShown, portrait: portrait)
                                .toolbar(.hidden, for: .navigationBar)
                                .navigationDestination(for: ShellRoute.self) { route in
                                    ShellWindowView(route: route)
                                }
                                .navigationDestination(for: AgentWindowRoute.self) { route in
                                    if let agent = model.shownAgent(for: route) {
                                        AgentScreenView(agent: agent, computer: route.computer).id(route)
                                    } else {
                                        AgentGoneView()
                                    }
                                }
                        }
                        .modifier(CallPushedRow(pushed: !ui.detailPath.isEmpty || !IPadDetailView.rootTakesCapsule(ui.detail, model: model)))
                    }
                    .modifier(SplitStyle(portrait: portrait))
                    CallColumn()
                }
                .modifier(CallPlaceSetter(place: .resolve(width: width, portrait: portrait, sidebarBeside: sidebarShown && !portrait)))
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .onGeometryChange(for: Bool.self, of: \.isPortrait) { portrait in
            // Portrait opens on the detail; landscape shows both.
            turned = portrait
            ui.columns = portrait ? .detailOnly : .all
        }
        .onGeometryChange(for: CGFloat.self) { $0.size.width.rounded() } action: { width = $0 }
        .background(Theme.surface)
    }
}

extension GeometryProxy {
    /// Whether the area is taller than wide, measured with the safe area
    /// added back: the keyboard is a bottom safe-area inset and shrinks
    /// `size.height`, which on a portrait iPad made the layout look like
    /// landscape the moment the keyboard came up (the sidebar returned and
    /// the keyboard went away again).
    var isPortrait: Bool {
        size.height + safeAreaInsets.top + safeAreaInsets.bottom
            > size.width + safeAreaInsets.leading + safeAreaInsets.trailing
    }
}

/// Landscape: the sidebar beside the detail. Portrait: the detail keeps
/// the whole width and the sidebar slides over it.
private struct SplitStyle: ViewModifier {
    let portrait: Bool

    func body(content: Content) -> some View {
        if portrait {
            content.navigationSplitViewStyle(.prominentDetail)
        } else {
            content.navigationSplitViewStyle(.balanced)
        }
    }
}

// MARK: - Sidebar

/// Canvas "IPadSidebar": the title with `+` and `⋯`, Conversation and All
/// agents, then the agents under their spaces. With one computer there is
/// no computer row. The voice capsule floats over the detail, unless the
/// detail cannot take it (a terminal, a pushed page): then it waits at the
/// sidebar's foot (`IPadCapsulePlace`).
struct IPadSidebar: View {
    let portrait: Bool
    let sidebarShown: Bool
    @EnvironmentObject private var model: SessionViewModel
    @Environment(SceneUI.self) private var ui
    private let scenes = SceneCoordinator.shared
    @Environment(\.sceneID) private var sceneID
    @Environment(\.dynamicTypeSize) private var textSize
    @State private var hold = ListHold()
    @AccessibilityFocusState private var voiceOver: String?

    private var menus: SessionMenus { SessionMenus(model: model, ui: ui, scenes: scenes, sceneID: sceneID) }

    /// Every computer in the store's order, the current one in its place
    /// (several computers only; with one there is no computer level).
    private var liveSections: SidebarSections {
        SidebarSections(snapshots: model.computerSnapshots, currentID: model.currentComputerID,
                        currentName: model.currentComputerName, currentAgents: model.flock.all,
                        currentFactoryHeads: model.fleet.current?.factoryHeads ?? [],
                        currentQuestions: model.agentsModel.questions)
    }

    private var live: ListShown {
        var shown = model.listShown(model.computerSnapshots)
        shown.sidebar = liveSections
        return shown
    }
    /// The list as it is drawn: while a finger is on it, as it stood then.
    private var drawn: ListShown { hold.drawn ?? live }
    private var sections: SidebarSections { drawn.sidebar ?? liveSections }

    private var paneState: FlockPaneState {
        model.flockPaneState(hasAgents: !model.agentsModel.factoryList.isEmpty)
    }

    var body: some View {
        let _ = hold.take(live)
        VStack(spacing: 0) {
            header
            ScrollView {
                LazyVStack(alignment: .leading, spacing: 1) {
                    navRow(.conversation, title: "Conversation", symbol: "bubble.left", meta: nil, id: "sidebar.conversation")
                    navRow(.allAgents, title: "All agents", symbol: "square.grid.2x2",
                           meta: model.waitingEverywhere > 0 ? "\(model.waitingEverywhere) waiting" : nil, id: "sidebar.allAgents")
                    agentRows
                }
                .padding(.horizontal, 10)
                .padding(.vertical, 4)
            }
            .scrollBounceBehavior(.basedOnSize)
            .standsStill(hold, moves: model.rowMoves, drawn: drawn, cards: { [:] })
            .onChange(of: model.currentComputerID) { hold.end() }
            .onChange(of: live.turnedDown) { if !live.turnedDown.isEmpty { hold.end() } }
            .onChange(of: voiceOver) { _, row in
                if row != nil { hold.focusMoved(drawn, cards: { [:] }) }
            }
            // Outside the scroll view (hold to talk); it rides above the
            // terminal's keyboard and the list scrolls above it.
            if IPadCapsulePlace.sidebarDocks(rootTakesCapsule: IPadDetailView.rootTakesCapsule(ui.detail, model: model),
                                             pagePushed: !ui.detailPath.isEmpty, sidebarShown: sidebarShown) {
                FloatingDock(menus: menus, questionArea: 0, showsQuestions: false, docked: true)
                    // Its own morph: one id live in two columns leaves a ghost.
                    .environment(\.motionNamespace, nil)
                    .padding(.horizontal, 12)
                    .padding(.bottom, 8)
                    .transition(.opacity)
            }
        }
        // Clear iPadOS 26/27 floating window controls in windowed scenes
        // without cramping the sidebar title and action buttons.
        .containerCornerOffset(.top, sizeToFit: true)
        // The sidebar is a 390 pt column: it grows up to the largest
        // non-accessibility size, as the iPhone's chrome does; the detail
        // keeps scaling.
        .dynamicTypeSize(...DynamicTypeSize.xxxLarge)
        .background(Theme.fill.ignoresSafeArea())
    }

    private var header: some View {
        HStack(spacing: 2) {
            Text(model.isDemo ? "Demo" : "Sheepdog")
                .font(.title2.weight(.bold))
                .fontDesign(.rounded)
                .foregroundStyle(Theme.ink)
                .frame(maxWidth: .infinity, alignment: .leading)
            NewAndMoreMenus(menus: menus, value: menus.barValue, pointSize: 18)
            Button {
                withAnimation(Theme.ease) { ui.columns = .detailOnly }
            } label: {
                headerGlyph("sidebar.left", weight: .regular)
            }
            .buttonStyle(.plain)
            .accessibilityLabel("Hide sidebar")
            .accessibilityIdentifier("sidebar.hide")
        }
        .padding(.leading, 20)
        .padding(.trailing, 10)
        .frame(minHeight: 52)
        .dynamicTypeSize(...DynamicTypeSize.xxxLarge)
    }

    private func headerGlyph(_ symbol: String, weight: Font.Weight = .semibold) -> some View {
        Image(systemName: symbol)
            .font(.system(size: 18, weight: weight))
            .foregroundStyle(Theme.ink)
            .frame(width: 44, height: 44)
            .contentShape(Circle())
            .hoverEffect()
    }

    // MARK: Rows

    private func navRow(_ detail: IPadDetail, title: String, symbol: String, meta: String?, id: String) -> some View {
        let selected = ui.detail == detail
        return Button {
            select(detail)
        } label: {
            HStack(spacing: 10) {
                Image(systemName: symbol)
                    .font(.system(size: 17))
                    .frame(width: 22)
                Text(title)
                    .font(.body.weight(selected ? .semibold : .medium))
                    .frame(maxWidth: .infinity, alignment: .leading)
                if let meta {
                    Text(meta)
                        .font(.caption.weight(.semibold))
                        .foregroundStyle(Theme.blockedText)
                        .contentTransition(.numericText())
                }
            }
            .foregroundStyle(Theme.ink)
            .padding(.horizontal, 10)
            .frame(minHeight: 44)
            .background(RoundedRectangle(cornerRadius: 10, style: .continuous).fill(selected ? Theme.line : .clear))
            .contentShape(.hoverEffect, RoundedRectangle(cornerRadius: 10, style: .continuous))
            .contentShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
            .hoverEffect(.highlight)
        }
        .buttonStyle(.plain)
        .accessibilityAddTraits(selected ? .isSelected : [])
        .accessibilityIdentifier(id)
    }

    private var selectedProject: ProjectRoute? {
        if case let .project(route) = ui.detail { return route }
        return nil
    }

    @ViewBuilder
    private var agentRows: some View {
        let projects = drawn.projects
        if projects.isOffered {
            ProjectsSidebarSection(projects: projects, selected: selectedProject) { select(.project($0)) }
        }
        let sections = self.sections
        ForEach(sections.computers) { computer in
            let remote = computer.id != model.currentComputerID
            if model.showsComputerHeader {
                ComputerHeaderRow(id: computer.id, style: .sidebar).keepsHeight("computer.\(computer.id)")
            }
            let kept = drawn.kept[computer.id]
            if kept == nil, sections.computers.count == 1, !computer.hasContent {
                emptyRow
                    .padding(.top, model.showsComputerHeader ? 8 : 16)
            }
            if let kept, model.isComputerExpanded(computer.id) {
                ForEach(SidebarSections.Computer.computer(id: computer.id, name: computer.name, agents: kept.agents).spaces) { space in
                    spaceHeading(space, linked: false)
                    ForEach(space.agents) { keptRow($0, on: remote ? computer.id : nil, asOf: kept.asOf) }
                }
            } else if model.isComputerExpanded(computer.id) {
                if let detail = computer.factorySectionDetail {
                    HStack(spacing: 4) {
                        Text("Factory projects")
                            .fontWeight(.semibold)
                        Text(detail)
                    }
                    .font(.caption)
                    .foregroundStyle(Theme.muted)
                    .padding(.horizontal, 10)
                    .padding(.top, 12)
                    .padding(.bottom, 2)
                    .accessibilityElement(children: .combine)
                    .accessibilityLabel(computer.factorySectionAccessibilityLabel ?? "Factory projects")
                    .accessibilityAddTraits(.isHeader)
                    .accessibilityIdentifier("sidebar.factorySection")
                    ForEach(computer.factoryProjects) {
                        factoryRow($0, computerID: computer.id)
                    }
                }
                ForEach(computer.spaces) { space in
                    spaceHeading(space, linked: !remote && model.agentActionsAvailable)
                    ForEach(space.agents) { agent in
                        let row = hold.row(agent, on: remote ? computer.id : nil)
                        if remote {
                            agentRow(row, on: computer.id).contextMenu { if !row.isClosed { moveItems(row.agent, computer: computer.id) } }
                        } else {
                            agentRow(row)
                                .contextMenu { if !row.isClosed { moveItems(row.agent, computer: nil) } }
                                // Drag it beside the current pane, or out of the
                                // app for a window of its own.
                                .draggable(AgentWindowRoute(paneID: agent.paneID)) {
                                    Label(agent.alias, systemImage: "terminal")
                                        .font(.body.weight(.semibold))
                                        .padding(.horizontal, 14)
                                        .padding(.vertical, 10)
                                        .background(Capsule().fill(Theme.card))
                                }
                        }
                    }
                }
            }
        }
        MovedFoot(moved: drawn.moved, plain: true)
        if paneState != .loading, paneState != .reconnecting {
            AddComputerRow(identifier: "sidebar.addComputer").padding(.horizontal, 10).padding(.top, 12)
        }
    }

    /// A long press or right click on an agent. Without items the system shows no menu.
    @ViewBuilder private func moveItems(_ agent: Agent, computer: String?) -> some View {
        if !agent.isViewOnly, agent.hasAttention {
            Button { model.setPinned(agent, !agent.isPinned, computer: computer) } label: {
                Label(agent.isPinned ? "Unpin" : "Pin to top", systemImage: agent.isPinned ? "pin.slash" : "pin")
            }
            if agent.canMarkUnread {
                Button { model.markUnread(agent, computer: computer) } label: { Label("Mark as unread", systemImage: "circle") }
            }
        }
        if let move = model.rowMove(agent, computer: computer) {
            Divider()
            RowMoveItems(offer: RowMoveOffer(move: move, name: agent.displayName, begin: {}, putAway: { model.putAway(agent, computer: computer) },
                                             putOff: { model.putOff(agent, until: $0, computer: computer) }))
        }
    }

    /// A space's heading; on the voice computer a button that opens Spaces
    /// pushed to it (v1), its row 44 pt so it never overlaps the agent above.
    @ViewBuilder
    private func spaceHeading(_ space: SidebarSections.Space, linked: Bool) -> some View {
        let name = space.name.isEmpty ? "Other" : space.name
        let title = Text(name).font(.caption.weight(.semibold)).foregroundStyle(Theme.muted)
        if linked, !space.name.isEmpty, let pane = space.agents.first?.paneID {
            Button { model.showSpace(holding: pane, from: sceneID) } label: {
                (title + Text("\u{00A0}") + Text(Image(systemName: "chevron.right")).font(.caption2).foregroundStyle(Theme.muted))
                    .padding(.horizontal, 10)
                    .padding(.bottom, 2)
                    .frame(maxWidth: .infinity, minHeight: 44, alignment: .bottomLeading)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityLabel("Open space \(name)")
            .accessibilityAddTraits(.isHeader)
            .accessibilityIdentifier("sidebar.space.\(name)")
        } else {
            title
                .padding(.horizontal, 10)
                .padding(.top, 12)
                .padding(.bottom, 2)
                .accessibilityAddTraits(.isHeader)
        }
    }

    private func factoryRow(_ item: FactoryAgentsList.Item, computerID: String) -> some View {
        let selected = ui.detail == .factoryProject(computerID: computerID, projectID: item.id)
        let shape = RoundedRectangle(cornerRadius: 10, style: .continuous)
        return Button {
            select(.factoryProject(computerID: computerID, projectID: item.id))
        } label: {
            HStack(spacing: 10) {
                Circle()
                    .fill(item.tone.color)
                    .frame(width: 8, height: 8)
                    .padding(.horizontal, 7)
                VStack(alignment: .leading, spacing: 2) {
                    (Text(item.head.name)
                        .font(.body.weight(selected ? .semibold : .regular))
                        .foregroundStyle(Theme.ink)
                        + Text(" \(item.kindWord)")
                            .font(.caption)
                            .foregroundStyle(Theme.muted))
                    .lineLimit(2)
                    item.path.map { Text($0).font(.caption.monospaced()).foregroundStyle(Theme.muted) }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                Text(item.sidebarMeta)
                    .font(.caption.weight(item.isSidebarWaiting ? .semibold : .regular))
                    .foregroundStyle(item.isSidebarWaiting ? Theme.blockedText : Theme.muted)
                    .fixedSize()
            }
            .padding(.horizontal, 10)
            .frame(minHeight: 44)
            .background(shape.fill(selected ? Theme.line : .clear))
            .contentShape(.hoverEffect, shape)
            .contentShape(shape)
            .hoverEffect(.highlight)
        }
        .buttonStyle(.plain)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(item.sidebarAccessibilityLabel)
        .accessibilityAddTraits(selected ? [.isButton, .isSelected] : .isButton)
        .accessibilityIdentifier("sidebar.factory.\(item.id)")
    }

    /// `computer` is another computer's id.
    private func agentRow(_ row: StillRow, on computer: String? = nil) -> some View {
        let agent = row.agent, remote = computer != nil, key = RowMoves.key(agent.paneID, computer)
        let selected = !remote && ui.detail.panes.contains(agent.paneID)
        let blocked = !row.isClosed && agent.shownState == .blocked
        let onCall = !row.isClosed && model.calls.isOnCall(with: agent.paneID, computer: remote ? "" : nil)
        let step = row.isClosed ? "" : agent.shownPlan.map { ", step \($0.count)" } ?? agent.shownFailed.map { ", \($0.failedWords)" } ?? ""
        return LimitClock(limit: agent.shownLimit) { clock in
            let state = row.isClosed ? StillRow.closed : blocked ? "waiting on you" : agent.spokenState(clock)
            Button {
                // Another agent has its pane by now: that one was not tapped.
                guard !row.isReplaced else { return }
                withAnimation(Theme.ease) {
                    if remote {
                        // Another computer's agent: All agents shows it, with Talk to.
                        ui.detail = .allAgents
                    } else {
                        ui.show(agent.paneID)
                    }
                    ui.detailPath = NavigationPath()
                    if portrait { ui.columns = .detailOnly }
                }
            } label: {
                HStack(spacing: 10) {
                    if onCall {
                        AgentSquare(name: agent.displayName, size: 22)
                    } else {
                        AgentDot(agent: agent, isClosed: row.isClosed).padding(.horizontal, 7)
                    }
                    Text(agent.alias)
                        .font(.body.weight(selected || onCall ? .semibold : .regular))
                        .foregroundStyle(row.isClosed ? Theme.muted : Theme.ink)
                        .lineLimit(textSize.isAccessibilitySize ? nil : 1)
                        .frame(maxWidth: .infinity, alignment: .leading)
                    if row.isClosed {
                        Text(StillRow.closed).font(.caption).foregroundStyle(Theme.muted)
                    } else if onCall {
                        Text(VoiceCallWords.onACall.lowercased())
                            .font(.caption)
                            .foregroundStyle(Theme.muted)
                    } else if blocked {
                        Image(systemName: "hand.raised")
                            .font(.system(size: 13, weight: .semibold))
                            .foregroundStyle(Theme.blockedText)
                        Text("waiting")
                            .font(.caption.weight(.semibold))
                            .foregroundStyle(Theme.blockedText)
                    } else if let words = agent.standing.words(isLong: textSize.isAccessibilitySize, clock) {
                        Text(words)
                            .font(.caption)
                            .foregroundStyle(Theme.textColor(for: agent.standing, at: clock.now))
                            .fixedSize(horizontal: !textSize.isAccessibilitySize, vertical: true)
                            .contentTransition(.opacity)
                    } else {
                        if let plan = agent.shownPlan { Text(plan.count).font(.caption).foregroundStyle(Theme.muted) }
                        TimelineView(.minutes(since: agent.stateSince)) { context in
                            Text([agent.shownFailed?.failedShort, agent.timeInState(at: DemoClock.shifted(context.date)) ?? Theme.word(for: agent.shownState)]
                                .compactMap { $0 }.joined(separator: " · "))
                                .font(.caption)
                                .foregroundStyle(Theme.muted)
                                .contentTransition(.numericText())
                        }
                    }
                }
                .padding(.horizontal, 10)
                .frame(minHeight: 44)
                .keepsHeight("agent.\(key)")
                .background(RoundedRectangle(cornerRadius: 10, style: .continuous).fill(onCall ? Theme.Call.ground : selected ? Theme.line : .clear))
                .contentShape(.hoverEffect, RoundedRectangle(cornerRadius: 10, style: .continuous))
                .contentShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                .hoverEffect(.highlight)
                .transformEnvironment(\.colorScheme) { if onCall { $0 = .dark } }
            }
            .buttonStyle(.plain)
            .accessibilityElement(children: .ignore)
            .accessibilityLabel("\(agent.alias), \(onCall ? "on a call, " : "")\(state)\(step)")
            .accessibilityAddTraits(selected ? [.isButton, .isSelected] : .isButton)
            .accessibilityIdentifier(remote ? "computerLabel.sidebarAgent.\(agent.alias)" : "sidebar.agent.\(agent.alias)")
            .accessibilityFocused($voiceOver, equals: key)
        }
    }

    /// An agent as it was last seen (`KeptFlock`): to look at.
    private func keptRow(_ agent: Agent, on computer: String?, asOf: Date) -> some View {
        let remote = computer != nil, key = RowMoves.key(agent.paneID, computer)
        let selected = !remote && ui.detail.panes.contains(agent.paneID)
        let standing = agent.standing.words(WordClock(now: asOf))
        let word = agent.shownState == .blocked ? "waiting" : standing ?? Theme.word(for: agent.shownState).lowercased()
        let shape = RoundedRectangle(cornerRadius: 10, style: .continuous)
        return Button {
            guard !hold.row(agent, on: computer).isReplaced else { return }
            withAnimation(Theme.ease) {
                if remote { ui.detail = .allAgents } else { ui.show(agent.paneID) }
                ui.detailPath = NavigationPath()
                if portrait { ui.columns = .detailOnly }
            }
        } label: {
            HStack(spacing: 10) {
                HollowDot().padding(.horizontal, 7)
                Text(agent.alias)
                    .font(.body.weight(selected ? .semibold : .regular))
                    .lineLimit(textSize.isAccessibilitySize ? nil : 1)
                    .frame(maxWidth: .infinity, alignment: .leading)
                Text(word).font(.caption)
            }
            .foregroundStyle(Theme.muted)
            .padding(.horizontal, 10)
            .frame(minHeight: 44)
            .keepsHeight("agent.\(key)")
            .background(shape.fill(selected ? Theme.line : .clear))
            .contentShape(shape)
            .hoverEffect(.highlight)
        }
        .buttonStyle(.plain)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("Offline. \(agent.alias), was \(word.lowercased()).")
        .accessibilityAddTraits(selected ? [.isButton, .isSelected] : .isButton)
        .accessibilityIdentifier("sidebar.kept.\(agent.alias)")
        .accessibilityFocused($voiceOver, equals: key)
    }

    private func emptyMessage(_ text: String) -> some View {
        Text(text)
            .accessibilityIdentifier("sidebar.empty.message")
    }

    /// No agent to list: why, in one line, with the one action that helps.
    @ViewBuilder
    private var emptyRow: some View {
        VStack(alignment: .leading, spacing: 4) {
            switch paneState {
            case .loading, .reconnecting:
                emptyMessage(paneState == .loading ? "Connecting…" : "Reconnecting…")
            case .empty, .content:
                emptyMessage("No agents running.")
                if model.agentActionsAvailable {
                    Button("New agent") {
                        scenes.request(from: sceneID)
                        model.presentation.present(.newAgent)
                    }
                    .fontWeight(.semibold)
                    .foregroundStyle(Theme.primaryText)
                    .frame(minHeight: 44)
                    .accessibilityIdentifier("sidebar.newAgent")
                }
            case .notConnected:
                emptyMessage(model.isConfigured ? "Not connected." : "Pair your computer to see its agents.")
                Button(model.isConfigured ? "Connect" : "Pair") {
                    if model.isConfigured {
                        model.connect()
                    } else {
                        scenes.request(from: sceneID)
                        model.presentation.present(.settings)
                    }
                }
                .fontWeight(.semibold)
                .foregroundStyle(Theme.primaryText)
                .frame(minHeight: 44)
            case .tokenRefused:
                emptyMessage((model.notices.pairingProblem ?? .revoked).title)
                Button("Scan again") { model.needsNewScan(model.notices.pairingProblem ?? .revoked) }
                    .fontWeight(.semibold)
                    .foregroundStyle(Theme.primaryText)
                    .frame(minHeight: 44)
                    .accessibilityIdentifier("sidebar.scan")
            case .unreachable, .noNetwork, .untrusted, .updateNeeded:
                // The link's own words, the same as the chip's sheet.
                emptyMessage(model.linkModel.presentation.inline?.message ?? "Can't reach the computer.")
                if paneState != .noNetwork {
                    Button("Try again") { model.retryLink() }
                        .fontWeight(.semibold)
                        .foregroundStyle(Theme.primaryText)
                        .frame(minHeight: 44)
                        .accessibilityIdentifier("sidebar.retry")
                }
            }
        }
        .font(.subheadline)
        .foregroundStyle(Theme.muted)
        .padding(.horizontal, 10)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("sidebar.empty")
    }

    private func select(_ detail: IPadDetail) {
        withAnimation(Theme.ease) {
            ui.detail = detail
            ui.detailPath = NavigationPath()
            // The overlay sidebar (portrait) gets out of the way.
            if portrait { ui.columns = .detailOnly }
        }
    }
}

// MARK: - Detail

struct IPadDetailView: View {
    /// The sidebar is not beside the detail: the header shows Show
    /// sidebar.
    let sidebarHidden: Bool
    let portrait: Bool
    @EnvironmentObject private var model: SessionViewModel
    @Environment(SceneUI.self) private var ui
    private let scenes = SceneCoordinator.shared
    @Environment(\.sceneID) private var sceneID
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    /// The detail's height above the keyboard (`FloatingQuestions.area`).
    @State private var questionArea: CGFloat = 0

    private var menus: SessionMenus { SessionMenus(model: model, ui: ui, scenes: scenes, sceneID: sceneID) }

    var body: some View {
        VStack(spacing: 0) {
            if model.isDemo {
                DemoHeader()
                    .dynamicTypeSize(...DynamicTypeSize.xxxLarge)
            }
            switch ui.detail {
            case .conversation:
                IPadConversationDetail(leading: leading)
            case .allAgents:
                AllAgentsView(leading: leading)
            case let .project(route):
                ProjectPageView(route: route, detail: ProjectPageView.Detail(leading: leading, sidebarHasVoice: !sidebarHidden, leave: {
                    guard ui.detail == .project(route) else { return }
                    ui.detailPath = NavigationPath()
                    ui.detail = .allAgents
                }))
                .id(route)
            case .agent, .pair:
                AgentPanes(panes: ui.detail.panes, leading: leading)
            case let .factoryProject(computerID, projectID):
                if let head = model.fleet.model(computerID)?.factoryHeads.first(where: { $0.id == projectID }) {
                    FactoryProjectView(initialHead: head, computerID: computerID, leading: leading, onDismiss: {
                        guard ui.detail == .factoryProject(computerID: computerID, projectID: projectID) else { return }
                        ui.detailPath = NavigationPath()
                        ui.detail = .allAgents
                    }, dock: sidebarHidden ? AnyView(dock) : nil, draft: ui.coordinatorDraft)  // else the sidebar has it
                        .id("\(computerID)|\(projectID)")
                } else {
                    Color.clear.onAppear {
                        model.notices.banner = .init(tone: .info, message: "This project is gone.")
                        ui.detailPath = NavigationPath()
                        ui.detail = .allAgents
                    }
                }
            }
        }
        // Clear iPadOS 26/27 floating window controls when the detail column
        // occupies the window's top-leading corner (e.g. sidebar hidden).
        .containerCornerOffset(.top, sizeToFit: true)
        .background(Theme.surface)
        // The question, the coach mark and the capsule float over the
        // detail, which scrolls under them.
        .safeAreaInset(edge: .bottom, spacing: 0) {
            if Self.rootTakesCapsule(ui.detail, model: model) {
                dock
            }
        }
        // The composer gives way for good: coming back by itself it would
        // take the keyboard, and words for the terminal would go to Sheepdog.
        .onChange(of: terminalIsInFront) { if terminalIsInFront { ui.typing = false } }
        // The detail above the keyboard, outside the floating stack: what
        // the questions decide inline or compact against.
        .onGeometryChange(for: CGFloat.self) { $0.size.height.rounded() } action: { questionArea = $0 }
        .animation(Theme.ease(reduceMotion: reduceMotion), value: model.floatingQuestions.map(\.pending.id))
    }

    private var dock: some View {
        IPadDock(
            menus: menus,
            questionArea: questionArea,
            showsQuestions: ui.detail == .conversation,
            // In portrait the sidebar slides over the detail
            // instead of beside it.
            sidebarOverlays: portrait && ui.columns != .detailOnly
        )
    }

    /// Not over a project's terminal either, which has its own keys.
    static func rootTakesCapsule(_ detail: IPadDetail, model: SessionViewModel) -> Bool {
        guard case let .factoryProject(computerID, projectID) = detail else { return detail.showsCapsule }
        return model.fleet.model(computerID)?.snapshot.coordinatorPane(of: projectID) == nil
    }

    /// A terminal with its own keys is in front, no page over it.
    private var terminalIsInFront: Bool { !Self.rootTakesCapsule(ui.detail, model: model) && ui.detailPath.isEmpty }

    /// Show sidebar, when the sidebar is not beside the detail.
    private var leading: AnyView? {
        guard sidebarHidden else { return nil }
        return AnyView(HStack(spacing: 6) {
            Button {
                withAnimation(Theme.ease) { ui.columns = .all }
            } label: {
                Image(systemName: "sidebar.left")
                    .font(.system(size: 18))
                    .foregroundStyle(Theme.ink)
                    .frame(width: 44, height: 44)
                    .contentShape(Circle())
            }
            .buttonStyle(.plain)
            .accessibilityLabel("Show sidebar")
            .accessibilityIdentifier("sidebar.show")
        })
    }
}

/// The detail's 52 pt header: something before, a centred title (and a
/// line under it), something after.
struct DetailHeader<Leading: View, Trailing: View>: View {
    let title: String
    var subtitle: String?
    @ViewBuilder let leading: () -> Leading
    @ViewBuilder let trailing: () -> Trailing

    var body: some View {
        HStack(spacing: 0) {
            HStack(spacing: 6) { leading() }
                .frame(maxWidth: .infinity, alignment: .leading)
            VStack(spacing: 0) {
                Text(title)
                    .font(.headline)
                    .foregroundStyle(Theme.ink)
                if let subtitle {
                    Text(subtitle)
                        .font(.caption)
                        .foregroundStyle(Theme.muted)
                }
            }
            .lineLimit(1)
            .layoutPriority(1)
            .accessibilityElement(children: .combine)
            .accessibilityAddTraits(.isHeader)
            HStack(spacing: 2) { trailing() }
                .frame(maxWidth: .infinity, alignment: .trailing)
        }
        .padding(.horizontal, 10)
        .frame(minHeight: 52)
        .overlay(alignment: .bottom) { Rectangle().fill(Theme.line).frame(height: 1) }
        .dynamicTypeSize(...DynamicTypeSize.xxxLarge)
    }
}

/// Canvas "iPad — Conversation": the conversation in a 720 pt centred
/// column. The open questions and the composer are the floating dock's
/// (`IPadDock`), as on iPhone.
struct IPadConversationDetail: View {
    let leading: AnyView?
    @EnvironmentObject private var model: SessionViewModel
    @Environment(SceneUI.self) private var ui

    static let column: CGFloat = 720

    var body: some View {
        VStack(spacing: 0) {
            DetailHeader(title: "Conversation") {
                if let leading { leading }
            } trailing: {
                Button {
                    ui.confirmNewConversation = true
                } label: {
                    Image(systemName: "arrow.counterclockwise")
                        .font(.system(size: 17, weight: .medium))
                        .foregroundStyle(Theme.ink)
                        .frame(width: 44, height: 44)
                        .contentShape(Circle())
                }
                .buttonStyle(.plain)
                .accessibilityLabel("New conversation")
                .accessibilityIdentifier("conversation.new")
            }
            SessionBanners()
                .frame(maxWidth: Self.column)
                .padding(.top, 8)
            ConversationPane()
                .frame(maxWidth: Self.column)
                .frame(maxWidth: .infinity)
        }
        .animation(Theme.ease, value: model.notices.banner)
    }
}

/// The selected agent is gone (its pane closed).
struct IPadAgentGone: View {
    let leading: AnyView?
    let back: () -> Void

    var body: some View {
        VStack(spacing: 0) {
            DetailHeader(title: "") {
                if let leading { leading }
            } trailing: {
                EmptyView()
            }
            ContentUnavailableView {
                Label("That agent is gone", systemImage: "terminal")
            } description: {
                Text("Its pane closed or herdr no longer reports it.")
            } actions: {
                Button("Close") { back() }
                    .accessibilityIdentifier("agentGone.back")
            }
            .frame(maxHeight: .infinity)
        }
    }
}
