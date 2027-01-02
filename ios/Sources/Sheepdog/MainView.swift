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
        Group {
            if split {
                IPadRootView()
            } else {
                PhoneRootView()
            }
        }
            .modifier(CallLayer())
            .modifier(SessionChrome(ui: ui, voiceScreen: voiceScreen, agentsScreen: agentsScreen))
            .onChange(of: model.navigation.focusedAgent, initial: true) { _, target in
                guard target != nil, split, scenes.isPresenter(sceneID) else { return }
                ui.detailPath = NavigationPath()
                ui.detail = .allAgents
            }
            // The agent is a project's: its page is where it is.
            .onChange(of: model.focusedProject, initial: true) { _, project in
                guard let project, scenes.isPresenter(sceneID) else { return }
                model.navigation.focusedAgent = nil
                open(.project(project))
            }
            // Also one that was there before this window: the app was started by a notification.
            .onChange(of: model.navigation.windowRequest, initial: true) { _, request in
                // The window that showed the sheet opens it, once.
                guard let request, scenes.isPresenter(sceneID) else { return }
                model.navigation.windowRequest = nil
                open(request)
            }
            .background { KeyboardShortcuts(commands: commands) }
            .background { ChatFindKey(ui: ui) }
            // Outside the chrome, so its sheets (New agent, Spaces) see them.
            .environment(ui)
            .environment(\.motionNamespace, motion)
            .environment(\.openAgentWindow, OpenWindowAction { open($0) })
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
            case let .project(route):
                ui.detailPath = NavigationPath()
                ui.detail = .project(route)
            case let .next(route):
                guard let computer = route.computer else { return open(.agent(route.paneID)) }
                // Another computer's page lies over the detail: no agent stays under it.
                if !ui.detailPath.isEmpty { ui.detailPath.removeLast() } else if case .agent = ui.detail { ui.detail = .allAgents }
                open(.remoteAgent(route.paneID, computer: computer))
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
        case let .project(route):
            model.navigation.path.append(route)
        case let .next(route):
            // Empty in the conversation; on an agent's page, that page is the last.
            if !model.navigation.path.isEmpty { model.navigation.path.removeLast() }
            model.navigation.path.append(route)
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
        model.flockPaneState(hasAgents: !model.agentsModel.factoryList.isEmpty || !model.endedAgents.isEmpty || model.projectsOffered)
    }

    /// Nothing runs at all: the Conversation says how to begin.
    private var showsNoAgents: Bool {
        model.projectsList.isEmpty && model.flockPaneState(hasAgents: !model.agentsModel.factoryList.isEmpty || !model.endedAgents.isEmpty) == .empty
    }

    /// Those of a project stand in the project.
    private var ownAgents: [Agent] { model.flock.running.filter { $0.project == nil } }

    private var menus: SessionMenus { SessionMenus(model: model, ui: ui, scenes: scenes, sceneID: sceneID) }

    var body: some View {
        NavigationStack(path: Bindable(model.navigation).path) {
            VStack(spacing: 0) {
                if model.isDemo {
                    DemoHeader()
                        .dynamicTypeSize(...DynamicTypeSize.xxxLarge)
                }

                TopBar(
                    pane: Bindable(model.navigation).pane,
                    waiting: model.waitingEverywhere + model.projectsList.needsYou.count,
                    menus: menus
                )

                SessionBanners()

                if model.navigation.pane == .conversation, !ownAgents.isEmpty || showsNoAgents || !model.blockedElsewhere.isEmpty {
                    // Another computer's chip names it (several computers only).
                    AgentStrip(agents: ownAgents, isOffline: model.isAway(model.currentComputerID), pending: model.agentsModel.pendingAction, computers: model.computerCount,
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
                            answer: { model.answer(question: $0, options: $1, on: ownerID) },
                            expanded: Bindable(model.agentsModel).expandedAgents,
                            focusedAgent: Bindable(model.navigation).focusedAgent,
                            onNewAgent: model.agentActionsAvailable ? { model.presentation.present(.newAgent) } : nil,
                            voiceQuestionID: model.approval?.pending.id,
                            computers: model.sectionSnapshots,
                            currentID: model.currentComputerID,
                            showsHeader: model.showsComputerHeader,
                            remoteCard: { model.remoteCard(computer: $0, paneID: $1) },
                            retry: { id in
                                if let other = model.session(id) { other.retry() } else { model.retryLink() }
                            },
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
            .navigationDestination(for: ShellRoute.self) { route in
                ShellWindowView(route: route)
            }
            .navigationDestination(for: FactoryProjectRoute.self) {
                FactoryProjectView(initialHead: $0.head, computerID: $0.computerID)
            }
            .navigationDestination(for: ProjectRoute.self) { ProjectPageView(route: $0).id($0) }
            .navigationDestination(for: AgentWindowRoute.self) { route in
                Group {
                    if let agent = model.shownAgent(for: route) {
                        // Another route in the same place (`.next`) is another window, with no state of this one.
                        AgentScreenView(agent: agent, computer: route.computer).id(route)
                    } else {
                        AgentGoneView()
                    }
                }
                // The window zooms out of the chip or card it came from (a
                // plain push under Reduce Motion, or with no source).
                .modifier(WindowZoom(paneID: route.paneID, namespace: motion, reduceMotion: reduceMotion))
            }
        }
        .modifier(CallPushedRow(pushed: !model.navigation.path.isEmpty))
        .modifier(CallPlaceSetter(place: .phone))
    }

    // MARK: - Bottom: the question, the coach mark, the capsule

    private var bottomStack: some View {
        FloatingDock(menus: menus, questionArea: questionArea, showsQuestions: model.navigation.pane != .flock)
            .padding(.horizontal, 12)
            .padding(.bottom, 4)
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
            noVoice: model.showsNoVoice,
            canAddVoice: model.voiceNotChosen,
            canAsk: model.canAsk,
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

    /// In a voice call the orb is not there, and the call has Resume.
    private func shown(_ banner: SessionViewModel.Banner) -> SessionViewModel.Banner {
        guard model.calls.core.isActive, let hint = banner.hint else { return banner }
        var out = banner
        out.hint = VoiceCallWords.bannerHint(hint)
        return out
    }

    /// The update notice the user put off ("Later"): hidden until the
    /// daemon reports a different one. Settings keeps showing it.
    @AppStorage("update.dismissedNotice") private var dismissedUpdate = ""
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        if let banner = model.notices.banner {
            BannerView(banner: shown(banner), retry: { model.bannerAction() }, dismiss: { model.notices.banner = nil })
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
    /// What the keyboard button does elsewhere than over the Conversation.
    var onType: (() -> Void)?
    @EnvironmentObject private var model: SessionViewModel
    @Environment(SceneUI.self) private var ui
    @Environment(\.sceneID) private var sceneID
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    private let scenes = SceneCoordinator.shared

    /// This window offers "Use here" in place of the keyboard. With no voice
    /// there is nothing to move here.
    static func audioElsewhere(noVoice: Bool, ownsAudio: Bool, heldElsewhere: Bool) -> Bool {
        !noVoice && (!ownsAudio || heldElsewhere)
    }

    var body: some View {
        VoiceCapsule(
            state: model.shownVoiceState,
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
            showsType: onType != nil || (showsType && model.canAsk),
            computerUnreachable: model.linkModel.presentation.computerUnreachable,
            noVoice: model.showsNoVoice,
            canAddVoice: model.voiceNotChosen,
            audioElsewhere: Self.audioElsewhere(noVoice: model.noVoice, ownsAudio: scenes.isOwner(sceneID), heldElsewhere: model.voiceElsewhere),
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
            onType: { withAnimation(Theme.ease(reduceMotion: reduceMotion)) { if let onType { onType() } else { ui.typing = true } } },
            onUseHere: {
                scenes.claimAudio(for: sceneID)
                if model.voiceElsewhere { model.connect() }
            },
            menuEntries: SessionMenus.voiceEntries(menus.voiceValue),
            onMenuItem: { menus.perform($0) }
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
        var connectionSymbol: String
        /// Empty with one computer.
        var computers: [Computer]
        var wantsConnection: Bool
        var isConfigured: Bool
        var voiceName: String
        var noVoice = false
        var canAddVoice = false

        enum Control: Hashable { case newConversation, stop, end, start, addVoice }

        /// The voice session's controls, after Manage computers…: New
        /// conversation needs only the daemon; Stop and End only while
        /// the session runs, Start once it has ended.
        var controls: [Control] {
            [.newConversation] + (wantsConnection ? [.stop, .end] : noVoice ? (canAddVoice ? [.addVoice] : []) : [.start])
        }
    }

    var voiceValue: VoiceValue {
        VoiceValue(
            connectionWord: model.linkModel.presentation.chip,
            connectionSymbol: connectionSymbol,
            computers: model.showsComputerLabels ? model.computerSnapshots.map { computer in
                // Not offline yet (the quiet period still reads
                // "Connecting…"), but backing off: not picked either.
                .init(id: computer.id, name: computer.name, isCurrent: computer.isCurrent, offline: !computer.canTalkTo, summary: computer.summary())
            } : [],
            wantsConnection: model.voice.wantsConnection,
            isConfigured: model.isConfigured,
            voiceName: model.voiceName,
            noVoice: model.showsNoVoice,
            canAddVoice: model.voiceNotChosen
        )
    }

    enum VoiceItem: Equatable {
        case connection, talkTo(String), manageComputers
        case control(VoiceValue.Control)
    }

    /// The capsule's menu items (`BarMenuButton`), from `voiceValue` only.
    static func voiceEntries(_ value: VoiceValue) -> [MenuEntry<VoiceItem>] {
        var entries: [MenuEntry<VoiceItem>] = [
            .button(.connection, title: value.connectionWord, image: value.connectionSymbol, id: "chip.connection",
                    spoken: "Connection: \(value.connectionWord)"),
        ]
        if !value.computers.isEmpty {
            // Talk to: every computer, the current one checked; one that
            // does not answer is disabled (VoiceOver adds its last-seen time).
            entries.append(.divider)
            entries += value.computers.map { computer in
                let current = computer.isCurrent
                return .button(.talkTo(computer.id), title: current ? computer.name : "Talk to \(computer.name)",
                               image: current ? "checkmark" : (computer.offline ? "wifi.slash" : "desktopcomputer"),
                               id: "voice.talkTo.\(computer.id)", enabled: current || !computer.offline,
                               spoken: current ? "\(computer.name), talking here, \(computer.summary)" : "Talk to \(computer.name), \(computer.summary)")
            }
        }
        entries += [.button(.manageComputers, title: "Manage computers…", image: "desktopcomputer", id: "voice.manageComputers"), .divider]
        entries += value.controls.map { control in
            switch control {
            case .newConversation:
                .button(.control(control), title: "New conversation", image: "arrow.counterclockwise", id: "voice.newConversation")
            case .stop:
                // The orb stops the voice while it talks; this is the same
                // Stop, reachable whatever the orb is doing.
                .button(.control(control), title: "Stop \(value.voiceName)", image: "stop.circle", id: "voice.stop")
            case .end:
                .button(.control(control), title: "End voice session", image: "phone.down", id: "controls.end", destructive: true)
            case .start:
                .button(.control(control), title: "Start voice session", image: "waveform", id: "voice.start", enabled: value.isConfigured)
            case .addVoice:
                .button(.control(control), title: "Add a voice…", image: "mic.slash", id: "voice.add")
            }
        }
        return entries
    }

    func perform(_ item: VoiceItem) {
        switch item {
        case .connection: here { model.presentation.present(.connection) }
        case let .talkTo(id): model.talk(to: id)
        case .manageComputers: here { model.presentation.present(.settings) }
        case .control(.newConversation): ui.confirmNewConversation = true
        case .control(.stop): model.voice.stop()
        case .control(.end): model.disconnect()
        case .control(.start): model.connect()
        case .control(.addVoice): model.showNoVoice()
        }
    }

    private var connectionSymbol: String { model.linkModel.presentation.tint.symbol }

    /// What `+` and `⋯` show.
    struct BarValue: Equatable {
        var actionsAvailable: Bool
        var shellShown: Bool
        /// The computer has the page Usage.
        var usageShown = false
        /// The current computer, when several are paired: New shell opens there, and the sheets of the
        /// others let the owner choose.
        var computerName: String?
        var project = Project.on

        /// With one computer, why it has no projects. Hidden in the demo.
        enum Project: Equatable { case on, off(String), hidden }
    }

    var barValue: BarValue {
        BarValue(
            actionsAvailable: model.agentActionsAvailable,
            shellShown: model.shellEntryShown,
            usageShown: model.usagePageAvailable,
            computerName: model.fleet.models.count > 1 ? model.currentComputerName : nil,
            project: newProject
        )
    }

    private var newProject: BarValue.Project {
        if model.demo != nil { return model.projectsOffered ? .on : .hidden }
        let computers = model.startComputers(.project).all
        guard computers.count == 1, let reason = computers[0].reason else { return .on }
        return .off(reason.words)
    }

    enum NewItem: Equatable { case agent, project, factoryProject, shell }
    enum MoreItem: Equatable { case spaces, usage, settings }

    /// `+`: make something on this computer.
    static func newEntries(_ value: BarValue) -> [MenuEntry<NewItem>] {
        // With several computers the sheet says what the chosen one can do.
        let several = value.computerName != nil
        var entries: [MenuEntry<NewItem>] = [
            .button(.agent, title: "New agent", image: "plus.square", id: "new.agent", enabled: several || value.actionsAvailable),
        ]
        switch value.project {
        case .on: entries.append(.button(.project, title: "New project", image: "flag", id: "new.project", subtitle: "Talk to one lead agent as you go."))
        case let .off(reason): entries.append(.button(.project, title: "New project", image: "flag", id: "new.project", enabled: false, subtitle: reason))
        case .hidden: break
        }
        entries += [
            .button(.factoryProject, title: "New factory project", image: "point.3.connected.trianglepath.dotted", id: "new.factoryProject",
                    enabled: several || value.actionsAvailable, subtitle: "Agree on a plan, then agents build it."),
            .button(.shell, title: "New shell", image: "apple.terminal", id: "new.shell", enabled: value.shellShown,
                    subtitle: value.shellShown ? value.computerName.map { "On \($0)" } : "The shell is off on \(value.computerName ?? "this computer")."),
        ]
        return entries
    }

    /// `⋯`: places only, Spaces, Usage and Settings. The voice session's
    /// controls are in the capsule's menu (`voiceEntries`).
    static func moreEntries(_ value: BarValue) -> [MenuEntry<MoreItem>] {
        var entries: [MenuEntry<MoreItem>] = [
            .button(.spaces, title: "Spaces", image: "square.stack", id: "toolbar.spaces", enabled: value.actionsAvailable),
        ]
        if value.usageShown { entries.append(.button(.usage, title: "Usage", image: "gauge.with.needle", id: "toolbar.usage")) }
        entries.append(.button(.settings, title: "Settings", image: "gearshape", id: "toolbar.settings"))
        return entries
    }

    /// New shell opens in this layout's way (`openAgentWindow`); with the
    /// agent actions (`/api/spaces`) it asks where first.
    func perform(_ item: NewItem, openWindow: OpenWindowAction) {
        switch item {
        case .agent: here { model.presentation.present(.newAgent) }
        case .project: here { model.presentation.present(.newProject) }
        case .factoryProject: here { model.presentation.present(.newFactoryProject) }
        case .shell:
            if model.agentActionsAvailable { here { model.presentation.present(.newShell) } } else { openWindow(.shell(cwd: nil)) }
        }
    }

    func perform(_ item: MoreItem) {
        switch item {
        case .spaces:
            here {
                model.navigation.spacePane = nil // the list, not a space link left over
                model.presentation.present(.spaces)
            }
        case .usage: here { model.presentation.present(.usage) }
        case .settings: here { model.presentation.present(.settings) }
        }
    }
}

/// `+` and `⋯`, in the iPhone's top bar and the iPad's sidebar: UIKit
/// buttons (`BarMenuButton`), since SwiftUI refreshes an open `Menu` on
/// every update around it, which dims it.
struct NewAndMoreMenus: View {
    let menus: SessionMenus
    /// From the parent, so a change re-renders this view.
    let value: SessionMenus.BarValue
    var pointSize: CGFloat = 17
    @Environment(\.openAgentWindow) private var openWindow

    var body: some View {
        let ink = UIColor(named: "Ink")
        BarMenuButton(entries: SessionMenus.newEntries(value), identifier: "toolbar.new", image: "plus", label: "New",
                      tint: ink, pointSize: pointSize, weight: .semibold) { [openWindow] in menus.perform($0, openWindow: openWindow) }
        BarMenuButton(entries: SessionMenus.moreEntries(value), identifier: "toolbar.more", image: "ellipsis", label: "More",
                      tint: ink, pointSize: pointSize, weight: .semibold) { menus.perform($0) }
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
        case .newProject:
            NewProjectSheet().presentationSizing(.form)
        case .archivedProjects:
            ArchivedProjectsSheet().presentationSizing(.form)
        case let .movedAgents(page):
            MovedAgentsSheet(page: page).presentationSizing(.form)
        case let .plan(id, computerID):
            PlanSheet(planID: id, computerID: computerID).presentationSizing(.page)
        case let .misread(pane, computerID):
            MisreadSheet(paneID: pane, computerID: computerID).presentationSizing(.page)
        case let .wholeMessage(pane, alias, computerID):
            WholeMessageSheet(paneID: pane, alias: alias, computerID: computerID).presentationSizing(.page)
        case .spaces:
            SpacesSheet().presentationSizing(.form)
        case .usage:
            UsageSheet().presentationSizing(.form)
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
        case let .call(sheet):
            CallSheetView(sheet: sheet).presentationSizing(.form)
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
            .environment(\.openCard) { card in model.openCard(card) }
            .environment(\.reportMisread, model.isDemo ? nil : { pane, computer in
                scenes.request(from: sceneID)
                presentation.present(.misread(pane, computerID: computer ?? model.currentComputerID))
            })
            .environment(\.editActions, model.isDemo ? nil : EditActions(load: { try await model.pendingEdit(question: $0) }, terminal: { pane, computer in
                scenes.request(from: sceneID)
                model.openTerminal(paneID: pane, computer: computer)
            }))
            .environment(\.ownWords, model.isDemo ? nil : OwnWordsSender(drafts: model.ownWords) { model.sendOwnWords(question: $0) })
            // Only the window that shows the session's sheets shows it.
            .overlay { if presents { CardLabelOverlay(model: model.cardLabel) { model.openCard($0) } } }
            #if DEBUG
            // Over the layout and any pushed window (the demo's too).
            .overlay(alignment: .topLeading) { RenderProbeReadout() }
            #endif
            .environment(\.reportScreenCover) { name, covering in model.setScreenCover(name, covering) }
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
                NewAndMoreMenus(menus: menus, value: menus.barValue)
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
