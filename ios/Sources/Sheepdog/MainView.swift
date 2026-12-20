import SheepdogKit
import SwiftUI

/// The app's one screen, per window. It picks the layout (the iPhone
/// layout; on iPad at regular width the split view) and wraps it in what
/// every layout shares: the session's sheets, its dialogs and its
/// lifecycle (`SessionChrome`).
struct MainView: View {
    @EnvironmentObject private var model: SessionViewModel
    @State private var ui = SceneUI()
    @Environment(\.horizontalSizeClass) private var sizeClass
    private let scenes = SceneCoordinator.shared
    @Environment(\.sceneID) private var sceneID
    /// The question collapse, the window zoom and the capsule morph.
    @Namespace private var motion
    /// MEASUREMENT BRANCH ONLY (`-sheepdogMenuExpEnv`).
    @State private var stable = StableActions()

    private var split: Bool { sizeClass == .regular }

    /// The Conversation is in front, nothing over it.
    private var voiceScreen: Bool {
        split
            ? ui.detail == .conversation && ui.detailPath.isEmpty
            : model.navigation.pane == .conversation && model.navigation.path.isEmpty
    }

    /// The Agents / All agents view is in front, nothing over it.
    private var agentsScreen: Bool {
        split
            ? ui.detail == .allAgents && ui.detailPath.isEmpty
            : model.navigation.pane == .flock && model.navigation.path.isEmpty
    }

    var body: some View {
        #if DEBUG
        let _ = RenderProbe.hit("root.main")
        #endif
        Group {
            if split {
                IPadRootView()
            } else {
                PhoneRootView()
            }
        }
            .modifier(SessionChrome(ui: ui, voiceScreen: voiceScreen, agentsScreen: agentsScreen))
            .onChange(of: model.navigation.focusedAgent, initial: true) { _, target in
                guard target != nil, split, scenes.isPresenter(sceneID) else { return }
                ui.detailPath = NavigationPath()
                ui.detail = .allAgents
            }
            .onChange(of: model.navigation.windowRequest) { _, request in
                // The window that showed the sheet opens it, once.
                guard let request, scenes.isPresenter(sceneID) else { return }
                model.navigation.windowRequest = nil
                open(request)
            }
            .background { KeyboardShortcuts(commands: commands) }
            // Outside the chrome, so its sheets (New agent, Spaces) see them.
            .environment(ui)
            .environment(\.motionNamespace, motion)
            .environment(\.openAgentWindow, DebugLaunch.menuExpEnv ? stable.openWindow { open($0) } : OpenWindowAction { open($0) })
    }

    /// ⌘N, ⌘⇧M and ⌘1…9 (SheepdogCommands) in this window.
    private var commands: SessionCommands {
        SessionCommands(
            newAgent: model.agentActionsAvailable ? {
                scenes.request(from: sceneID)
                model.presentation.present(.newAgent)
            } : nil,
            toggleMute: VoiceBarModel(state: model.voice.state, talkMode: model.voice.talkMode).muteAvailability == .enabled
                ? { model.voice.toggleMute() } : nil,
            muted: model.voice.isMuted,
            agents: SidebarSections(computers: [.computer(
                id: model.currentComputerID, name: model.currentComputerName, agents: model.flock.all,
                factoryHeads: model.fleet.current?.factoryHeads ?? [], questions: model.agentsModel.questions
            )]).agents,
            openAgent: { open(.agent($0)) },
            talkToNext: model.showsComputerLabels ? { model.talkToNext() } : nil
        )
    }

    /// The iPhone layout pushes a window on the main stack; the iPad
    /// shows it in the detail.
    private func open(_ request: WindowRequest) {
        if split {
            switch request {
            case let .agent(paneID):
                ui.detailPath = NavigationPath()
                ui.show(paneID)
            case let .remoteAgent(paneID, computer):
                ui.detailPath.append(AgentWindowRoute(paneID: paneID, computer: computer))
            case let .newAgent(paneID):
                // A new agent opens beside the current pane.
                ui.detailPath = NavigationPath()
                ui.beside(paneID)
            case let .shell(cwd):
                ui.detailPath.append(ShellRoute(cwd: cwd))
            case let .factoryProject(head, computerID):
                ui.detailPath = NavigationPath()
                ui.detail = .factoryProject(computerID: computerID, projectID: head.id)
            }
            return
        }
        switch request {
        case let .agent(paneID), let .newAgent(paneID):
            model.navigation.path.append(AgentWindowRoute(paneID: paneID))
        case let .remoteAgent(paneID, computer):
            model.navigation.path.append(AgentWindowRoute(paneID: paneID, computer: computer))
        case let .shell(cwd):
            model.navigation.path.append(ShellRoute(cwd: cwd))
        case let .factoryProject(head, computerID):
            model.navigation.path.append(FactoryProjectRoute(head: head, computerID: computerID))
        }
    }
}

/// The iPhone layout: the top bar (Conversation | Agents, + and ⋯), the
/// agent strip, the conversation or the Agents pane, and the floating voice
/// capsule over them, which turns into the composer — everything in thumb
/// reach. iPad uses it too at compact width (Slide Over, a narrow split).
struct PhoneRootView: View {
    @EnvironmentObject private var model: SessionViewModel
    @Environment(SceneUI.self) private var ui
    private let scenes = SceneCoordinator.shared
    @Environment(\.sceneID) private var sceneID
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Environment(\.motionNamespace) private var motionNamespace
    @Namespace private var fallbackNamespace
    private var motion: Namespace.ID { motionNamespace ?? fallbackNamespace }
    /// The screen's height above the keyboard (`FloatingQuestions.area`).
    @State private var questionArea: CGFloat = 0

    private var paneState: FlockPaneState {
        model.flockPaneState(hasAgents: !model.agentsModel.factoryList.isEmpty)
    }

    private var menus: SessionMenus { SessionMenus(model: model, ui: ui, scenes: scenes, sceneID: sceneID) }

    /// MEASUREMENT BRANCH ONLY: the content inside `PhoneStackHost`'s stack.
    var inHost = false

    var body: some View {
        #if DEBUG
        let _ = RenderProbe.hit(inHost ? "root.content" : "root.phone")
        #endif
        if inHost {
            rootStack
        } else if DebugLaunch.menuExpRoot {
            PhoneStackHost(model: model)
        } else {
            NavigationStack(path: Bindable(model.navigation).path) {
                rootStack
                .navigationDestination(for: ShellRoute.self) { route in
                    #if DEBUG
                    let _ = RenderProbe.hit("dest.shell")
                    #endif
                    if DebugLaunch.menuExpDest {
                        ShellWindowContent(route: route, model: model).equatable()
                    } else {
                        ShellWindowView(route: route)
                    }
                }
                .navigationDestination(for: FactoryProjectRoute.self) {
                    FactoryProjectView(initialHead: $0.head, computerID: $0.computerID)
                }
                .navigationDestination(for: AgentWindowRoute.self) { route in
                    #if DEBUG
                    let _ = RenderProbe.hit("dest.agent")
                    #endif
                    Group {
                        if let agent = model.agent(for: route) {
                            AgentScreenView(agent: agent, computer: route.computer)
                        } else {
                            AgentGoneView()
                        }
                    }
                    // The window zooms out of the chip or card it came from (a
                    // plain push under Reduce Motion, or with no source).
                    .modifier(WindowZoom(paneID: route.paneID, namespace: motion, reduceMotion: reduceMotion))
                }
            }
        }
    }

    /// MEASUREMENT BRANCH ONLY: the stack's root, as it was.
    private var rootStack: some View {
            VStack(spacing: 0) {
                if model.isDemo {
                    DemoHeader()
                        .dynamicTypeSize(...DynamicTypeSize.xxxLarge)
                }

                TopBar(
                    pane: Bindable(model.navigation).pane,
                    waiting: model.waitingEverywhere,
                    menus: menus
                )

                SessionBanners()

                if model.navigation.pane == .conversation, !model.flock.running.isEmpty || paneState == .empty || !model.blockedElsewhere.isEmpty {
                    // Another computer's chip names it (several computers only).
                    AgentStrip(agents: model.flock.running, pending: model.agentsModel.pendingAction, computers: model.computerCount,
                               elsewhere: model.blockedElsewhere, showElsewhere: { model.navigation.pane = .flock })
                        // Chrome: the chips grow up to the first
                        // accessibility size, then the strip stays one row.
                        .dynamicTypeSize(...DynamicTypeSize.accessibility1)
                        .padding(.bottom, 2)
                }

                Rectangle().fill(Theme.line).frame(height: 1)

                Group {
                    switch model.navigation.pane {
                    case .conversation:
                        ConversationPane()
                    case .flock where paneState != .content && model.otherSnapshots.isEmpty:
                        // The header stays above every state (UI reach pass A).
                        VStack(spacing: 0) {
                            if model.showsComputerHeader {
                                ComputerHeaderRow(id: model.currentComputerID).padding(.horizontal, 16).padding(.top, 10)
                            }
                            FlockUnavailableView(state: paneState)
                        }
                    case .flock:
                        let ownerID = model.currentComputerID
                        FlockView(
                            flock: model.flock,
                            factory: model.agentsModel.factoryList,
                            model: model,
                            question: { model.questionCard(for: $0) },
                            answer: { model.answer(question: $0, option: $1, on: ownerID) },
                            expanded: Bindable(model.agentsModel).expandedAgents,
                            focusedAgent: Bindable(model.navigation).focusedAgent,
                            onNewAgent: model.agentActionsAvailable ? { model.presentation.present(.newAgent) } : nil,
                            voiceQuestionID: model.approval?.pending.id,
                            computers: model.sectionSnapshots,
                            currentID: model.currentComputerID,
                            showsHeader: model.showsComputerHeader,
                            remoteCard: { model.remoteCard(computer: $0, paneID: $1) },
                            retry: { model.session($0)?.retry() },
                            collapsedComputers: model.agentsModel.collapsedComputers,
                            expandComputer: { model.agentsModel.expandComputer($0) }
                        )
                    }
                }
                .frame(maxHeight: .infinity)
                bottomStack
            }
            // Clear iPadOS 26/27 floating window controls in compact windowed
            // scenes without cramping the top bar or overlapping its divider.
            .containerCornerOffset(.top, sizeToFit: true)
            .background(Theme.surface)
            // The whole screen above the keyboard, outside the floating
            // stack: what the questions decide inline or compact against.
            .onGeometryChange(for: CGFloat.self) { $0.size.height.rounded() } action: { questionArea = $0 }
            .animation(Theme.ease, value: model.notices.banner)
            .animation(Theme.ease(reduceMotion: reduceMotion), value: model.floatingQuestions.map(\.pending.id))
            .animation(Theme.ease, value: model.voice.showMuteHint)
            .animation(Theme.ease, value: model.voice.showCoachMark)
            .animation(Theme.ease, value: model.navigation.pane)
            .toolbar(.hidden, for: .navigationBar)
            .navigationTitle(model.voiceName)
    }

    // MARK: - Bottom: the question, the coach mark, the capsule

    private var bottomStack: some View {
        FloatingDock(menus: menus, questionArea: questionArea, showsQuestions: model.navigation.pane != .flock)
            .padding(.horizontal, 12)
            .padding(.bottom, 4)
    }
}

/// MEASUREMENT BRANCH ONLY (`-sheepdogMenuExpRoot`): the iPhone's stack in
/// a view that does not observe the session, so a session change re-renders
/// the root's content (`PhoneRootView(inHost: true)`) but not the stack.
private struct PhoneStackHost: View {
    let model: SessionViewModel
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Environment(\.motionNamespace) private var motionNamespace
    @Namespace private var fallbackNamespace
    private var motion: Namespace.ID { motionNamespace ?? fallbackNamespace }

    var body: some View {
        #if DEBUG
        let _ = RenderProbe.hit("root.host")
        #endif
        NavigationStack(path: Bindable(model.navigation).path) {
            Group {
                if DebugLaunch.menuExpBlank, !model.navigation.path.isEmpty {
                    Color.clear
                } else {
                    PhoneRootView(inHost: true)
                }
            }
            .navigationDestination(for: ShellRoute.self) { route in
                #if DEBUG
                let _ = RenderProbe.hit("dest.shell")
                #endif
                if DebugLaunch.menuExpDest {
                    ShellWindowContent(route: route, model: model).equatable()
                } else {
                    ShellWindowView(route: route)
                }
            }
            .navigationDestination(for: FactoryProjectRoute.self) {
                FactoryProjectView(initialHead: $0.head, computerID: $0.computerID)
            }
            .navigationDestination(for: AgentWindowRoute.self) { route in
                #if DEBUG
                let _ = RenderProbe.hit("dest.agent")
                #endif
                Group {
                    if let agent = model.agent(for: route) {
                        AgentScreenView(agent: agent, computer: route.computer)
                    } else {
                        AgentGoneView()
                    }
                }
                // The window zooms out of the chip or card it came from (a
                // plain push under Reduce Motion, or with no source).
                .modifier(WindowZoom(paneID: route.paneID, namespace: motion, reduceMotion: reduceMotion))
            }
        }
    }
}

/// The Conversation with the feedback flag and its notice: the same on
/// iPhone and in the iPad detail.
struct ConversationPane: View {
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @AppStorage(TechnicalEvents.key) private var showTechnical = false

    /// Rows that fold to a pointer while their question floats.
    private var pointerIDs: Set<String> {
        let open = model.openQuestionIDs
        return QuestionOrder.pointerRowIDs(rows: model.conversationModel.rows, open: model.agentsModel.questions.filter { open.contains($0.id) })
    }

    var body: some View {
        ConversationView(
            rows: model.conversationModel.rows,
            voiceName: model.voiceName,
            canLoadOlder: model.conversationModel.canLoadOlder,
            loadingOlder: model.conversationModel.loadingOlder,
            openPendingIDs: model.openQuestionIDs,
            pointerIDs: pointerIDs,
            loadOlder: { await model.loadOlder() },
            followToken: model.conversationModel.typedSent,
            ask: model.isConfigured ? { text in Task { _ = await model.sendTyped(text) } } : nil,
            showTechnical: showTechnical,
            replySender: model.isConfigured ? model.replySender : nil,
            computer: model.currentComputerID,
            sendingTyped: model.conversationModel.sendingTyped
        )
        // One scroll view per computer: a switch swaps the rows under it,
        // and the old computer's offset and "scrolled up" state would leave
        // the new conversation's rows off screen (a blank page with only
        // Jump to latest). A fresh view starts at the latest row.
        .id(model.currentComputerID)
        // Mark this moment for debugging ("that paused"); only with a
        // daemon that takes marks.
        .overlay(alignment: .topTrailing) {
            if model.feedbackSupported {
                FeedbackButton { tag, note, at in
                    model.markFeedback(tag, note: note, at: at)
                }
                .padding(.top, 4)
                .padding(.trailing, 10)
            }
        }
        .overlay(alignment: .top) {
            if let notice = model.notices.feedbackNotice {
                FeedbackNoticeView(text: notice)
                    .padding(.top, 8)
                    .transition(reduceMotion ? .opacity : .move(edge: .top).combined(with: .opacity))
            }
        }
        .animation(Theme.ease, value: model.notices.feedbackNotice)
    }
}

/// The error banner or the update notice, under the top bar.
struct SessionBanners: View {
    @EnvironmentObject private var model: SessionViewModel
    /// The update notice the user put off ("Later"): hidden until the
    /// daemon reports a different one. Settings keeps showing it.
    @AppStorage("update.dismissedNotice") private var dismissedUpdate = ""
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        if let banner = model.notices.banner {
            BannerView(banner: banner, retry: { model.bannerAction() }, dismiss: { model.notices.banner = nil })
                // Chrome stops growing at the largest non-accessibility
                // size: at AX5 a banner alone filled the screen. The
                // conversation keeps scaling.
                .dynamicTypeSize(...DynamicTypeSize.xxxLarge)
                .padding(.horizontal, 16)
                .padding(.bottom, 8)
                .transition(reduceMotion ? .opacity : .move(edge: .top).combined(with: .opacity))
        } else if let notice = model.notices.update?.notice, notice.text != dismissedUpdate {
            UpdateBanner(notice: notice, update: model.installUpdate) {
                withAnimation(Theme.ease(reduceMotion: reduceMotion)) { dismissedUpdate = notice.text }
            }
            .dynamicTypeSize(...DynamicTypeSize.xxxLarge)
            .padding(.horizontal, 16)
            .padding(.bottom, 8)
            .transition(reduceMotion ? .opacity : .move(edge: .top).combined(with: .opacity))
        }
    }
}

/// The full voice capsule, wired to the session.
struct SessionCapsule: View {
    let menus: SessionMenus
    var showsType = true
    @EnvironmentObject private var model: SessionViewModel
    @Environment(SceneUI.self) private var ui
    @Environment(\.sceneID) private var sceneID
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    private let scenes = SceneCoordinator.shared

    var body: some View {
        VoiceCapsule(
            state: model.voice.state,
            meter: model.voice.meter,
            muted: model.voice.isMuted,
            name: model.capsuleName,
            talkMode: model.voice.talkMode,
            holding: model.voice.holding,
            noSignal: model.voice.noMicSignal,
            // One accent per screen: any open question quiets the orb.
            questionOpen: !model.openQuestionIDs.isEmpty,
            // The one-time Mute caption takes the status line's place.
            statusText: model.voice.showMuteHint ? model.muteCaption : model.statusLine,
            route: model.voice.audioRoute,
            canType: model.isConfigured,
            showsType: showsType,
            computerUnreachable: model.linkModel.presentation.computerUnreachable,
            audioElsewhere: !scenes.isOwner(sceneID) || model.voiceElsewhere,
            elsewhereLabel: model.voiceElsewhere ? model.voiceElsewhereStatus : "In another window",
            onConnect: { model.connect() },
            onStop: { model.voice.stop() },
            onMute: {
                model.voice.dismissCoachMark()
                model.voice.toggleMute()
            },
            onResume: { model.resumeAudio() },
            onPress: { model.voice.pressToTalk() },
            onRelease: { model.voice.releaseToTalk() },
            onType: { withAnimation(Theme.ease(reduceMotion: reduceMotion)) { ui.typing = true } },
            onUseHere: {
                scenes.claimAudio(for: sceneID)
                if model.voiceElsewhere { model.connect() }
            },
            menuValue: menus.voiceValue,
            menu: { menus.voiceItems($0) }
        )
    }
}

// MARK: - Menus

/// The session's menus, the same in every layout: the capsule's voice
/// menu, `+` and `⋯`. A menu item that opens a session sheet asks for it
/// in this window (`SceneCoordinator.request`).
@MainActor
struct SessionMenus {
    let model: SessionViewModel
    let ui: SceneUI
    let scenes: SceneCoordinator
    let sceneID: UUID?

    private func here(_ open: () -> Void) {
        scenes.request(from: sceneID)
        open()
    }

    /// What the capsule's menu shows. With one computer: this computer's
    /// connection, Manage computers…, then the voice session's controls
    /// (`controls`). Talk to (the other computers) arrives with several
    /// computers.
    struct VoiceValue: Equatable {
        struct Computer: Equatable, Identifiable {
            var id: String
            var name: String
            var isCurrent: Bool
            var offline: Bool
            var summary: String
        }

        var connectionWord: String
        var endpoint: String
        var connectionSymbol: String
        /// Empty with one computer.
        var computers: [Computer]
        var wantsConnection: Bool
        var isConfigured: Bool
        var resetSupported: Bool
        var voiceName: String

        enum Control: Hashable { case newConversation, stop, end, start }

        /// The voice session's controls, after Manage computers…: New
        /// conversation needs only the daemon; Stop and End only while
        /// the session runs, Start once it has ended.
        var controls: [Control] {
            (resetSupported ? [.newConversation] : []) + (wantsConnection ? [.stop, .end] : [.start])
        }
    }

    var voiceValue: VoiceValue {
        VoiceValue(
            connectionWord: model.linkModel.presentation.chip,
            endpoint: model.endpointDisplay,
            connectionSymbol: connectionSymbol,
            computers: model.showsComputerLabels ? model.computerSnapshots.map { computer in
                // Not offline yet (the quiet period still reads
                // "Connecting…"), but backing off: not picked either.
                .init(id: computer.id, name: computer.name, isCurrent: computer.isCurrent, offline: !computer.canTalkTo, summary: computer.summary())
            } : [],
            wantsConnection: model.voice.wantsConnection,
            isConfigured: model.isConfigured,
            resetSupported: model.conversationResetSupported,
            voiceName: model.voiceName
        )
    }

    /// The capsule's menu items, drawn from `voiceValue` only, so an open
    /// menu stays still while the session re-renders (`StableMenu`).
    @ViewBuilder
    func voiceItems(_ value: VoiceValue) -> some View {
        Button {
            here { model.presentation.present(.connection) }
        } label: {
            Label {
                Text(value.connectionWord)
                Text(value.endpoint)
            } icon: {
                Image(systemName: value.connectionSymbol)
            }
        }
        .accessibilityLabel("Connection: \(value.connectionWord)")
        .accessibilityIdentifier("chip.connection")
        if !value.computers.isEmpty {
            // Talk to: every computer, the current one checked; one that
            // does not answer is disabled with its last-seen time.
            Divider()
            Group {
                ForEach(value.computers) { computer in
                    Button {
                        model.talk(to: computer.id)
                    } label: {
                        Label {
                            Text(computer.isCurrent ? computer.name : "Talk to \(computer.name)")
                            Text(computer.isCurrent ? "Talking here · \(computer.summary)" : computer.summary)
                        } icon: {
                            Image(systemName: computer.isCurrent ? "checkmark" : (computer.offline ? "wifi.slash" : "desktopcomputer"))
                                .foregroundStyle(computer.isCurrent ? Theme.ink : Theme.muted)
                        }
                    }
                    .disabled(computer.offline && !computer.isCurrent)
                    .tint(Theme.ink)
                    .accessibilityLabel(computer.isCurrent ? "\(computer.name), talking here, \(computer.summary)" : "Talk to \(computer.name), \(computer.summary)")
                    .accessibilityIdentifier("voice.talkTo.\(computer.id)")
                }
            }
        }
        Button {
            here { model.presentation.present(.settings) }
        } label: {
            Label("Manage computers…", systemImage: "desktopcomputer")
        }
        .accessibilityIdentifier("voice.manageComputers")
        Divider()
        ForEach(value.controls, id: \.self) { control in
            switch control {
            case .newConversation:
                Button {
                    ui.confirmNewConversation = true
                } label: {
                    Label("New conversation", systemImage: "arrow.counterclockwise")
                }
                .accessibilityIdentifier("voice.newConversation")
            case .stop:
                // The orb stops the voice while it talks; this is the same
                // Stop, reachable whatever the orb is doing.
                Button {
                    model.voice.stop()
                } label: {
                    Label {
                        Text("Stop \(value.voiceName)")
                        Text("Stops it talking or thinking")
                    } icon: {
                        Image(systemName: "stop.circle")
                    }
                }
                .accessibilityIdentifier("voice.stop")
            case .end:
                Button(role: .destructive) {
                    model.disconnect()
                } label: {
                    Label {
                        Text("End voice session")
                        Text("Your agents keep working.")
                    } icon: {
                        Image(systemName: "phone.down")
                    }
                }
                .accessibilityIdentifier("controls.end")
            case .start:
                Button {
                    model.connect()
                } label: {
                    Label("Start voice session", systemImage: "waveform")
                }
                .disabled(!value.isConfigured)
                .accessibilityIdentifier("voice.start")
            }
        }
    }

    private var connectionSymbol: String { model.linkModel.presentation.tint.symbol }

    /// What `+` and `⋯` show.
    struct BarValue: Equatable {
        var actionsAvailable: Bool
        var shellShown: Bool
    }

    var barValue: BarValue {
        BarValue(
            actionsAvailable: model.agentActionsAvailable,
            shellShown: model.shellEntryShown
        )
    }

    /// `+`: make something on this computer.
    @ViewBuilder
    func newItems(_ value: BarValue) -> some View {
        Button {
            here { model.presentation.present(.newAgent) }
        } label: {
            Label("New agent", systemImage: "plus.square")
        }
        .disabled(!value.actionsAvailable)
        .accessibilityIdentifier("new.agent")
        Button {
            here { model.presentation.present(.newFactoryProject) }
        } label: {
            Label("New factory project", systemImage: "point.3.connected.trianglepath.dotted")
        }
        .disabled(!value.actionsAvailable)
        .accessibilityIdentifier("new.factoryProject")
        // With the agent actions (`/api/spaces`) it asks where first.
        NewShellButton(shown: value.shellShown, askWhere: value.actionsAvailable ? { here { model.presentation.present(.newShell) } } : nil)
    }

    /// `⋯`: places only, Spaces and Settings. The voice session's
    /// controls are in the capsule's menu (`voiceItems`).
    @ViewBuilder
    func moreItems(_ value: BarValue) -> some View {
        Button {
            here {
                model.navigation.spacePane = nil // the list, not a space link left over
                model.presentation.present(.spaces)
            }
        } label: {
            Label("Spaces", systemImage: "square.stack")
        }
        .disabled(!value.actionsAvailable)
        .accessibilityIdentifier("toolbar.spaces")
        Button {
            here { model.presentation.present(.settings) }
        } label: {
            Label("Settings", systemImage: "gearshape")
        }
        .accessibilityIdentifier("toolbar.settings")
    }
}

/// `+` ▸ New shell: opens in this layout's way (`openAgentWindow`).
private struct NewShellButton: View {
    /// The daemon offers the shell (`shellEntryShown`).
    let shown: Bool
    /// Opens New shell ▸ Where; nil opens the first project folder at once.
    let askWhere: (() -> Void)?
    @Environment(\.openAgentWindow) private var openWindow

    var body: some View {
        Button {
            if let askWhere { askWhere() } else { openWindow(.shell(cwd: nil)) }
        } label: {
            if shown {
                Label("New shell", systemImage: "apple.terminal")
            } else {
                Label {
                    Text("New shell")
                    Text("The shell is off on this computer.")
                } icon: {
                    Image(systemName: "apple.terminal")
                }
            }
        }
        .disabled(!shown)
        .accessibilityIdentifier("new.shell")
    }
}

// MARK: - What every layout shares

/// The session's sheets, dialogs and lifecycle, around either layout.
/// Session sheets show in one window only (`SceneCoordinator.presenter`);
/// the audio owner reports the screen and runs the session's foreground
/// and background.
struct SessionChrome: ViewModifier {
    let ui: SceneUI
    /// The layout shows the Conversation with nothing over it.
    let voiceScreen: Bool
    /// The layout shows Agents / All agents with nothing over it.
    var agentsScreen: Bool = false

    @EnvironmentObject private var model: SessionViewModel
    private let scenes = SceneCoordinator.shared
    @Environment(\.sceneID) private var sceneID
    @Environment(\.appPhase) private var appPhase
    @Environment(\.splashShowing) private var splashShowing
    /// MEASUREMENT BRANCH ONLY (`-sheepdogMenuExpEnv`).
    @State private var stable = StableActions()

    private var presents: Bool { scenes.isPresenter(sceneID) }
    private var owns: Bool { scenes.isOwner(sceneID) }

    /// What the daemon is told for cards (`visibility`): the app is in
    /// the foreground, and the voice screen is in front — the
    /// conversation, nothing pushed, no sheet or cover over it. A card's
    /// own sheet counts as the voice screen, so the next card can replace
    /// it.
    private var screenReport: ScreenReport {
        let uncovered = !model.showSettings
            && !model.demoActive
            && model.agentsModel.screenCovers.isEmpty
        return ScreenReport(
            owns: owns,
            visible: appPhase == .active,
            voiceScreen: voiceScreen && uncovered,
            agentsScreen: agentsScreen && uncovered
        )
    }

    private var presentation: PresentationCoordinator { model.presentation }

    /// The coordinator's item for this window: only the presenter shows
    /// it, and Settings waits for the splash to fade instead of sliding
    /// over it. A swipe or an in-sheet Done is a dismissal intent.
    private func binding(covers: Bool) -> Binding<Presentation?> {
        Binding(
            get: {
                guard presents, let item = presentation.current, item.isCover == covers else { return nil }
                if item == .settings, splashShowing { return nil }
                return item
            },
            set: { value in
                if value == nil, let item = presentation.current, item.isCover == covers {
                    presentation.dismiss(item)
                }
            }
        )
    }

    @ViewBuilder
    private func presented(_ item: Presentation) -> some View {
        switch item {
        case .settings:
            SettingsView(meter: model.voice.meter)
                .environmentObject(model)
                // A form sheet on iPad; the iPhone ignores it.
                .presentationSizing(.form)
        case let .pairing(stage):
            // A pairing code from outside the app (asked about first), or
            // "Please scan again".
            PairingFlowView(stage: stage)
                .environmentObject(model)
        case let .card(card):
            CardSheet(card: card)
                .environmentObject(model)
        case .newAgent:
            NewAgentSheet().presentationSizing(.form)
        case .newShell:
            NewShellSheet().presentationSizing(.form)
        case .newFactoryProject:
            FactoryNewProjectSheet().presentationSizing(.form)
        case .spaces:
            SpacesSheet().presentationSizing(.form)
        case .connection:
            ConnectionDetailView(
                showSettings: {
                    scenes.request(from: sceneID)
                    presentation.presentInstead(.settings)
                },
                showModels: {
                    scenes.request(from: sceneID)
                    model.navigation.settingsRoute = .models
                    presentation.presentInstead(.settings)
                }
            )
            .environmentObject(model)
            .coversVoiceScreen("connection")
            // One detent: a multi-detent sheet over a Form hung the
            // main thread ("onChange(of: Bool) … multiple times per
            // frame") during manual testing.
            .presentationDetents([.large])
        case let .primer(primer):
            PermissionPrimerView(primer: primer) { model.answerPrimer($0) }
        case .consent:
            AIConsentView(model: model)
        case .demo:
            // The offline demo: a second view model on a scripted daemon
            // inside the app, over the real one.
            DemoShell(close: { model.demoClosed() })
        }
    }

    func body(content: Content) -> some View {
        content
            .confirmationDialog(
                "Start a new conversation?",
                isPresented: Bindable(ui).confirmNewConversation,
                titleVisibility: .visible
            ) {
                Button("Start fresh") { model.startNewConversation() }
                Button("Cancel", role: .cancel) {}
            } message: {
                Text("Sheepdog and the orchestrator forget this conversation; your agents, open questions and 'tell me when…' reminders stay.")
            }
            // Every session sheet and cover, one at a time
            // (`PresentationCoordinator`): the next one shows once this
            // one has finished closing.
            .sheet(item: binding(covers: false), onDismiss: { presentation.didDismiss() }) { item in
                presented(item)
                    .onAppear { presentation.appeared(item) }
            }
            .fullScreenCover(item: binding(covers: true), onDismiss: { presentation.didDismiss() }) { item in
                presented(item)
                    .onAppear { presentation.appeared(item) }
            }
            .onChange(of: screenReport, initial: true) { _, report in
                guard report.owns else { return }
                model.setScreen(visible: report.visible, voiceScreen: report.voiceScreen, agentsScreen: report.agentsScreen)
            }
            .onAppear {
                model.start()
                if owns, appPhase == .active, model.appPhase != .active {
                    model.becameActive()
                }
            }
            .onChange(of: owns) { _, isOwner in
                if isOwner, appPhase == .active, model.appPhase != .active {
                    model.becameActive()
                }
            }
            .onDisappear {
                if scenes.scenes.filter({ $0 != sceneID }).isEmpty {
                    model.setScreen(visible: appPhase == .active, voiceScreen: false, agentsScreen: false)
                }
            }
            .onChange(of: appPhase) { _, phase in
                guard owns else { return }
                switch phase {
                case .active: model.becameActive()
                case .background: model.enteredBackground()
                default: break
                }
            }
            .onChange(of: model.navigation.pane) { _, _ in model.warmUpTerm() }
            .environment(\.openCard, DebugLaunch.menuExpEnv ? stable.openCard(model) : { card in model.openCard(card) })
            // Only the window that shows the session's sheets shows it.
            .overlay { if presents { CardLabelOverlay(model: model.cardLabel) { model.openCard($0) } } }
            #if DEBUG
            // Over the layout and any pushed window (the demo's too).
            .overlay(alignment: .topLeading) { RenderProbeReadout() }
            #endif
            .environment(\.reportScreenCover, DebugLaunch.menuExpEnv ? stable.reportCover(model) : { name, covering in model.setScreenCover(name, covering) })
    }
}

/// The top bar (canvas "TopBar"): `Conversation | Agents` with the waiting
/// badge, and the `+` and `⋯` (Spaces, Settings) menus in one pill. No title, no connection
/// chip: the connection lives in the capsule.
struct TopBar: View {
    @Binding var pane: MainPane
    let waiting: Int
    let menus: SessionMenus

    var body: some View {
        HStack(spacing: 8) {
            PaneSwitcher(pane: $pane, waiting: waiting)
                .fixedSize(horizontal: true, vertical: false)
            Spacer(minLength: 0)
            HStack(spacing: 0) {
                // From values only (`StableMenu`): an open menu stays
                // still while the session re-renders.
                stableMenu(menus.barValue, probe: "new", content: { menus.newItems($0) }) { _ in
                    Image(systemName: "plus")
                        .font(.system(size: 17, weight: .semibold))
                        .frame(width: 44, height: 44)
                        .contentShape(Rectangle())
                }
                .accessibilityLabel("New")
                .accessibilityIdentifier("toolbar.new")
                stableMenu(menus.barValue, probe: "more", content: { menus.moreItems($0) }) { _ in
                    Image(systemName: "ellipsis")
                        .font(.system(size: 17, weight: .semibold))
                        .frame(width: 44, height: 44)
                        .contentShape(Rectangle())
                }
                .accessibilityLabel("More")
                .accessibilityIdentifier("toolbar.more")
            }
            .foregroundStyle(Theme.ink)
            .background(Capsule().fill(Theme.card))
            .overlay(Capsule().strokeBorder(Theme.line, lineWidth: 1))
        }
        // Chrome stops at the largest non-accessibility size.
        .dynamicTypeSize(...DynamicTypeSize.xxxLarge)
        .padding(.leading, 16)
        .padding(.trailing, 12)
        .padding(.vertical, 6)
    }
}

/// The screen as `visibility` reports it.
private struct ScreenReport: Equatable {
    var owns: Bool
    var visible: Bool
    var voiceScreen: Bool
    var agentsScreen: Bool = false
}

/// The first-run coach mark: a bubble pointing down at the mic button.
struct CoachMarkView: View {
    let text: String
    let dismiss: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(alignment: .top, spacing: 10) {
                Image(systemName: "waveform")
                    .font(.body.weight(.semibold))
                    .foregroundStyle(.white)
                    .padding(.top, 1)
                Text(text)
                    .font(.subheadline.weight(.medium))
                    .foregroundStyle(.white)
                    .fixedSize(horizontal: false, vertical: true)
                Spacer(minLength: 0)
                Button(action: dismiss) {
                    Text("Got it")
                        .font(.caption.weight(.bold))
                        .foregroundStyle(.white)
                        .frame(minWidth: 44, minHeight: 44)
                        .contentShape(Rectangle())
                }
                    .buttonStyle(.plain)
                    .padding(.vertical, -10)
                    .accessibilityIdentifier("controls.coachMark.dismiss")
            }
            .padding(12)
            .background(RoundedRectangle(cornerRadius: 14, style: .continuous).fill(Theme.done))
            // The pointer, over the mic button (the first slot of the bar).
            Triangle()
                .fill(Theme.done)
                .frame(width: 18, height: 9)
                .padding(.leading, 17)
        }
        .accessibilityElement(children: .combine)
        .accessibilityIdentifier("controls.coachMark")
        .onTapGesture(perform: dismiss)
    }
}

private struct Triangle: Shape {
    func path(in rect: CGRect) -> Path {
        var p = Path()
        p.move(to: CGPoint(x: rect.minX, y: rect.minY))
        p.addLine(to: CGPoint(x: rect.maxX, y: rect.minY))
        p.addLine(to: CGPoint(x: rect.midX, y: rect.maxY))
        p.closeSubpath()
        return p
    }
}

/// The offline demo's label, its way out, and the questions it understands
/// (also by typing, and by voice where on-device recognition is available).
struct DemoHeader: View {
    @EnvironmentObject private var model: SessionViewModel

    private var demoLabel: some View {
        Label("Demo", systemImage: "play.circle.fill")
            .font(.subheadline.weight(.semibold))
            .foregroundStyle(Theme.primaryText)
    }

    private var demoNote: some View {
        Text("Scripted agents, on this device only")
            .font(.caption)
            .foregroundStyle(.secondary)
    }

    private var leaveButton: some View {
        Button("Leave") { model.leaveDemo() }
            .font(.subheadline.weight(.medium))
            .tint(Theme.primaryText)
            .accessibilityIdentifier("demo.leave")
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            // One line while the sentence fits; else the label and Leave
            // share the first line and the sentence wraps in full below.
            ViewThatFits(in: .horizontal) {
                HStack(spacing: 8) {
                    demoLabel
                    demoNote.lineLimit(1).fixedSize()
                    Spacer(minLength: 4)
                    leaveButton
                }
                VStack(alignment: .leading, spacing: 2) {
                    HStack(spacing: 8) {
                        demoLabel
                        Spacer(minLength: 4)
                        leaveButton
                    }
                    demoNote.fixedSize(horizontal: false, vertical: true)
                }
            }
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: 8) {
                    // While a worker asks, the way to answer it aloud: what
                    // on-device recognition would hand the demo when you say it.
                    if let card = model.approval, !card.isSettled {
                        Button(DemoWorld.sayYes) { model.askDemo(DemoWorld.sayYes) }
                            .font(.footnote.weight(.medium))
                            .buttonStyle(.borderedProminent)
                            .buttonBorderShape(.capsule)
                            .tint(Theme.primaryText)
                            .disabled(model.conversationModel.sendingTyped)
                            .accessibilityIdentifier("demo.sayYes")
                    }
                    ForEach(Array(DemoWorld.suggestedQuestions.enumerated()), id: \.offset) { index, question in
                        Button(question) { model.askDemo(question) }
                            .font(.footnote.weight(.medium))
                            .buttonStyle(.bordered)
                            .buttonBorderShape(.capsule)
                            .tint(Theme.primaryText)
                            .disabled(model.conversationModel.sendingTyped)
                            .accessibilityIdentifier("demo.question.\(index)")
                    }
                }
            }
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 8)
        .background(Color.accentColor.opacity(0.08))
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("demo.header")
    }
}

/// The capsule and the composer share one frame, so one morphs into the
/// other (its size and corners) while their contents cross-fade. A fade
/// only under Reduce Motion.
struct MorphSurface: ViewModifier {
    let namespace: Namespace.ID
    let reduceMotion: Bool

    func body(content: Content) -> some View {
        if reduceMotion {
            content
        } else {
            content.matchedGeometryEffect(id: "capsule", in: namespace)
        }
    }
}

/// The agent window zooms out of its source (a plain push under Reduce
/// Motion).
private struct WindowZoom: ViewModifier {
    let paneID: String
    let namespace: Namespace.ID
    let reduceMotion: Bool

    func body(content: Content) -> some View {
        if reduceMotion {
            content
        } else {
            content.navigationTransition(.zoom(sourceID: "window." + paneID, in: namespace))
        }
    }
}

/// MEASUREMENT BRANCH ONLY (`-sheepdogMenuExpEnv`): the environment's
/// actions made once per view, so a re-render writes the same values. The
/// window action calls the latest `open` the view handed over.
@MainActor
final class StableActions {
    private var run: (WindowRequest) -> Void = { _ in }
    private lazy var window = OpenWindowAction { [unowned self] in self.run($0) }
    private var card: ((ScreenCard) -> Void)?
    private var cover: ((String, Bool) -> Void)?

    func openWindow(_ run: @escaping (WindowRequest) -> Void) -> OpenWindowAction {
        self.run = run
        return window
    }

    func openCard(_ model: SessionViewModel) -> (ScreenCard) -> Void {
        if let card { return card }
        let made: (ScreenCard) -> Void = { [weak model] in model?.openCard($0) }
        card = made
        return made
    }

    func reportCover(_ model: SessionViewModel) -> (String, Bool) -> Void {
        if let cover { return cover }
        let made: (String, Bool) -> Void = { [weak model] in model?.setScreenCover($0, $1) }
        cover = made
        return made
    }
}
