import SheepdogKit
import SwiftUI
import UIKit

/// Pushed from an Agents card or the agent strip: what an agent's
/// navigation route carries. Only the pane id, so the window always shows
/// the agent's current row.
struct AgentWindowRoute: Hashable, Codable {
    let paneID: String
    var computer: String? = nil
}

/// An agent's live terminal window (dev/design/0006-phone-terminal.md
/// section 5). The terminal is the screen, edge to edge; the chrome is a
/// slim header (name, state, ⋯), at most one notice line, the approval card
/// when the agent asks, a key bar and the prompt composer.
///
/// The ⋯ menu's Switch agent replaces the window with another agent's; the
/// `/term` connection stays (`TermHub`) and only the channel changes.
struct AgentScreenView: View {
    let agent: Agent
    var computer: String? = nil
    /// On iPad: the window is a pane in the detail, with its own header.
    var pane: PaneChrome?
    var coordinator: FactoryCoordinatorPage?
    @EnvironmentObject private var model: SessionViewModel
    @State private var paneID: String?

    var body: some View {
        let remote = computer == model.currentComputerID ? nil : computer
        let current = paneID.flatMap { id in model.flock.all.first { $0.paneID == id } } ?? agent
        AgentWindowView(agent: current, computer: remote, pane: pane, coordinator: coordinator) { id in
            if let switchTo = pane?.onSwitch { switchTo(id) } else { paneID = id }
        }
        .id("\(remote ?? "")|\(current.paneID)")
    }
}

/// An agent window as an iPad pane (canvas "AgentPane"): its header is
/// drawn in the pane, not in a navigation bar, so two panes each have one.
struct PaneChrome {
    /// Before the title: Show sidebar, when the sidebar is hidden.
    var leading: AnyView?
    /// The pane's ✕ (only when there are two).
    var onClose: (() -> Void)?
    /// "Show another agent beside this one": the agents it offers.
    var splitCandidates: [Agent] = []
    var onSplit: ((String) -> Void)?
    /// The focused pane of two: a 3 pt ink line on top.
    var focused = false
    /// The window ended (closed, gone): what Back does.
    var onGone: () -> Void
    /// ⋯ ▸ Switch agent shows it in this pane.
    var onSwitch: ((String) -> Void)?
    /// The ⋯ menu's first item (Open in New Window, Close Window).
    var extraMenu: AgentWindowMenu.Extra?
    /// A tap or a key in this pane focuses it.
    var onInteract: (() -> Void)?
    /// Which of two panes (the closures act on it).
    var index = 0

    /// Everything the pane's chrome shows or acts on, without the
    /// closures: the window re-renders only when this changes.
    struct Key: Equatable {
        var index: Int
        var focused: Bool
        var closable: Bool
        var splitCandidates: [AgentWindowMenu.Other]
        var hasLeading: Bool
        var hasExtraMenu: Bool
        var interactive: Bool
    }

    var key: Key {
        Key(
            index: index,
            focused: focused,
            closable: onClose != nil,
            splitCandidates: onSplit == nil ? [] : splitCandidates.inNameOrder.map { .init(paneID: $0.paneID, name: $0.alias, blocked: $0.state == .blocked) },
            hasLeading: leading != nil,
            hasExtraMenu: extraMenu != nil,
            interactive: onInteract != nil
        )
    }
}

/// What an agent window shows from the session, as values: the window's
/// content re-renders only when one of these changes, never because the
/// session changed something else (`AgentWindowView`).
struct AgentWindowInputs: Equatable {
    /// The agent as the app lists it now.
    var live: Agent
    var approval: ApprovalFlow.Card?
    /// Its question has just been answered here; the agent goes on in a moment.
    var justAnswered = false
    /// The question the voice is on.
    var voiceQuestionID: String?
    /// "Work Mac · webapp" under the name, several computers only.
    var computerLine: String?
    var shellShown: Bool
    var actionsAvailable: Bool
    /// ⋯ ▸ Files.
    var filesAvailable: Bool
    /// ⋯ ▸ Switch agent.
    var others: [AgentWindowMenu.Other]
    var handshake: ProtocolHandshake.State
    var pane: PaneChrome.Key?
    var coordinator: FactoryCoordinatorWindow?
    /// ⋯ ▸ Show screen: the Mac the agent runs on, nil for no item.
    var showScreen: String?
    /// ⋯ ▸ View as chat / View terminal.
    var chatOffered = false
    /// ⋯ ▸ Model and Effort.
    var picks: [AgentCommand] = []
    /// "Send when done" beside Send, while the agent works.
    var holdOffered = false
    /// "Talk to it" in the empty field; nil for none.
    var call: VoiceCallOffer?
}

/// The session's side of an agent window: it observes the session and
/// passes values to `AgentWindowContent`, which observes only its own
/// controller. A session change that leaves those values equal re-renders
/// nothing in the window.
private struct AgentWindowView: View {
    let agent: Agent
    let computer: String?
    let pane: PaneChrome?
    let coordinator: FactoryCoordinatorPage?
    let onSwitch: (String) -> Void

    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.sceneID) private var sceneID
    /// Whether another computer's daemon has the chats, once it is known.
    @State private var chatElsewhere = false
    /// The commands the computer marks for the ⋯ menu; none from an older one.
    @State private var picks: [AgentCommand] = []
    /// Whether it can hold a message.
    @State private var holdElsewhere = false

    var body: some View {
        let inputs = inputs
        // From the agent shown now: the pane can get another agent while the window is open.
        let draft = coordinator?.draft ?? model.agentDrafts.draft(computer: computer ?? model.currentComputerID, agent: inputs.live)
        AgentWindowContent(agent: agent, computer: computer, pane: pane, onSwitch: onSwitch, model: model,
                           inputs: inputs, coordinatorPage: coordinator, draft: draft)
            .equatable()
            // Opening the window is looking at the agent: what it finished
            // is seen, and so is each turn that ends while it stays open.
            .modifier(CallPageReport(pane: agent.paneID, computer: computer, asker: inputs.approval?.isSettled == false ? .agent(agent.paneID) : nil, hosts: (pane?.index ?? 0) == 0))
            .modifier(SeenWhileVisible(paneID: agent.paneID, visible: coordinator == nil && computer == nil && inputs.live.hasAttention, attention: inputs.live.attention))
            .task(id: computer) {
                if coordinator == nil, let computer {
                    chatElsewhere = await model.chatOffered(on: computer)
                    holdElsewhere = await model.holdOffered(on: computer)
                }
            }
            .task(id: agent.paneID) { model.lookAtCode(agent, computer: computer) }
            // Again once the connection's features are known, and for another program in the pane.
            .task(id: [computer ?? "", agent.paneID, inputs.live.kind ?? "", String(describing: inputs.handshake)]) {
                let got = await model.agentCommands(paneID: agent.paneID, computer: computer)
                picks = got.filter { $0.menu != nil }
            }
    }

    private var inputs: AgentWindowInputs {
        let live = model.agent(for: AgentWindowRoute(paneID: agent.paneID, computer: computer)) ?? agent
        let computerName = computer.flatMap { model.session($0)?.name } ?? model.currentComputerName
        let computerLine: String? = model.showsComputerLabels
            ? [computerName, live.workspaceLabel?.trimmedOrNil].compactMap { $0 }.joined(separator: " · ")
            : nil
        // Any open question of this agent, not only the one the voice is on.
        let card = coordinator == nil
            ? (computer.map { model.remoteCard(computer: $0, paneID: agent.paneID) } ?? model.questionCard(for: agent.paneID))
            : nil
        return AgentWindowInputs(
            live: live,
            approval: card.flatMap { model.isClosed($0) ? nil : $0 },
            justAnswered: coordinator == nil && model.afterAnswer.lines[.agent(paneID: agent.paneID, computerID: computer ?? model.currentComputerID)] != nil,
            voiceQuestionID: computer == nil ? model.approval?.pending.id : nil,
            computerLine: computerLine,
            shellShown: computer == nil && model.shellEntryShown,
            actionsAvailable: computer == nil && model.agentActionsAvailable,
            filesAvailable: computer == nil && model.filesAvailable,
            others: computer == nil
                ? model.agents(beside: agent.paneID).inNameOrder
                    .map { .init(paneID: $0.paneID, name: $0.displayName, blocked: $0.state == .blocked) }
                : [],
            handshake: computer == nil ? model.linkModel.handshake : .idle,
            pane: pane?.key,
            coordinator: coordinator?.window,
            showScreen: ScreenEntry.showScreenTarget(agentComputer: computer, currentID: model.currentComputerID, computers: model.settings.computers.computers,
                                                     paneID: agent.paneID, isDemo: model.isDemo, inMainWindow: sceneID != nil),
            chatOffered: coordinator == nil && (computer == nil ? model.chatAvailable : chatElsewhere),
            picks: picks,
            holdOffered: coordinator == nil && (computer == nil ? model.holdAvailable : holdElsewhere),
            // Not yet for a project's lead.
            call: coordinator == nil ? model.calls.offer(live, computer: computer) : nil
        )
    }
}

/// An agent window's content. It observes its controller (the slow
/// state: phase, notice, sending, typing) and nothing else: terminal
/// frames go to the surface without re-rendering it, and the session
/// reaches it only as `inputs`.
private struct AgentWindowContent: View, Equatable {
    let agent: Agent
    let computer: String?
    let pane: PaneChrome?
    let onSwitch: (String) -> Void
    /// For actions only; what the window shows comes from `inputs`.
    let model: SessionViewModel
    let inputs: AgentWindowInputs
    let coordinatorPage: FactoryCoordinatorPage?
    /// The words not sent yet. The session keeps an agent's, a project's page its own, so they outlive this view.
    let draft: PromptDraft

    static func == (a: Self, b: Self) -> Bool {
        a.agent.paneID == b.agent.paneID && a.computer == b.computer && a.model === b.model && a.inputs == b.inputs
            && a.boardIsBeside == b.boardIsBeside && a.draft === b.draft
    }

    /// Nothing to go back to when the terminal ends.
    private var boardIsBeside: Bool { coordinatorPage.map { $0.onBoard == nil } ?? false }

    @State private var box: LazyWindow
    private var window: AgentWindowController { box.controller }
    @Environment(\.editActions) private var editActions
    @Environment(\.colorScheme) private var colorScheme
    @Environment(\.scenePhase) private var scenePhase
    @Environment(\.dismiss) private var dismiss
    @Environment(\.openURL) private var openURL
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Environment(\.openAgentWindow) private var openWindow
    @Environment(\.sceneID) private var sceneID
    private var prompt: String {
        get { draft.text }
        nonmutating set { draft.text = newValue }
    }
    @State private var showsMoreKeys = false
    @State private var action: AgentWindowAction?
    @State private var confirmTakeover = false
    /// A file is on its way: the message waits for its path.
    @State private var attaching = false
    @State private var browser: BrowserTab?
    /// Terminal or chat.
    @State private var choice: AgentWindowChoice
    @State private var terminalHeight = TerminalHeight()
    /// The window's height above the keyboard (`FloatingQuestions.area`).
    @State private var questionArea: CGFloat = 0
    @FocusState private var promptFocused: Bool
    /// Opened by the line after an answer: a second tap on that line must press no key here.
    @State private var arrives: Bool

    init(agent: Agent, computer: String? = nil, pane: PaneChrome?, onSwitch: @escaping (String) -> Void, model: SessionViewModel,
         inputs: AgentWindowInputs, coordinatorPage: FactoryCoordinatorPage?, draft: PromptDraft) {
        self.agent = agent
        self.computer = computer
        self.pane = pane
        self.onSwitch = onSwitch
        self.model = model
        self.inputs = inputs
        self.coordinatorPage = coordinatorPage
        self.draft = draft
        let paneID = agent.paneID
        _box = State(initialValue: LazyWindow { AgentWindowController(paneID: paneID, computer: computer) })
        _arrives = State(initialValue: model.navigation.opensNext == AgentWindowRoute(paneID: paneID, computer: computer))
        _choice = State(initialValue: AgentWindowChoice(remembered: model.settings.agentWindowMode, needsTerminal: Self.needsTerminal(inputs), viewOnly: inputs.live.isViewOnly))
    }

    /// The agent as the app lists it now.
    private var live: Agent { inputs.live }
    private var coordinator: FactoryCoordinatorWindow? { inputs.coordinator }
    private var name: String { coordinator.map { "the \($0.projectName) coordinator" } ?? live.displayName }
    private var theme: TerminalTheme { colorScheme == .dark ? .dark : .light }
    private var background: Color { Color(theme.background) }
    /// The brand's code surface, a step off the background.
    private var noticeFill: Color { Color(TerminalRGB(hex: colorScheme == .dark ? "#1F2126" : "#F1EEE7")) }
    private var state: AgentWindowState { window.state }

    private var approval: ApprovalFlow.Card? { inputs.approval }
    /// This page, for the line after an answer given here.
    private var answerPlace: AfterAnswer.Place { .agent(paneID: agent.paneID, computerID: computer ?? model.currentComputerID) }

    var body: some View {
        if coordinator != nil {
            content
        } else if let pane {
            VStack(spacing: 0) {
                paneHeader(pane)
                content
            }
            .overlay(alignment: .top) {
                if pane.focused {
                    Rectangle().fill(Theme.ink).frame(height: 3)
                        .accessibilityHidden(true)
                }
            }
            .simultaneousGesture(TapGesture().onEnded { pane.onInteract?() })
            .toolbar(.hidden, for: .navigationBar)
        } else {
            content
                .navigationTitle(name)
                .navigationBarTitleDisplayMode(.inline)
                .toolbarBackground(background, for: .navigationBar)
                .toolbarBackground(.visible, for: .navigationBar)
                .toolbar {
                    ToolbarItem(placement: .principal) { header }
                    ToolbarItem(placement: .topBarTrailing) { menu(.toolbar) }
                }
        }
    }

    /// Back: the iPhone pops the window; an iPad pane goes away.
    private func leave() {
        if let pane { pane.onGone() } else if let coordinatorPage { coordinatorPage.onBoard?() } else { dismiss() }
    }

    /// The chat covers the terminal. Never where it is not offered, whatever was chosen elsewhere.
    private var showsChat: Bool { choice.mode == .chat && (inputs.chatOffered || live.isViewOnly) }

    /// remembered: for the windows opened from now on too. The chat's own way to the terminal is for one
    /// answer there, not for good.
    private func show(_ next: AgentWindowMode, remembered: Bool) {
        pane?.onInteract?()
        choice.choose(next)
        if remembered { model.settings.agentWindowMode = next }
    }

    private var content: some View {
        VStack(spacing: 0) {
            if let notice = state.notice, !(state.phase == .ended && !window.hasScreen) {
                let endedCoordinator = state.phase == .ended ? coordinator : nil
                NoticeBar(
                    notice: notice,
                    text: endedCoordinator?.endedHeading ?? state.noticeText ?? notice.text,
                    actionTitle: endedCoordinator == nil ? nil : "Board",
                    fill: noticeFill,
                    action: endedCoordinator != nil && boardIsBeside ? nil : { act(on: notice) }
                )
                    .transition(.move(edge: .top).combined(with: .opacity))
            }
            terminalOrChat
                .overlay {
                    if coordinator == nil, !live.isViewOnly, !window.typing {
                        SlashCommandList(draft: draft, typing: promptFocused) { await model.agentCommands(paneID: agent.paneID, computer: computer) }
                    }
                }
            RowUndoBar().padding(.horizontal, 12).padding(.top, 8)
            if let approval {
                let ownerID = computer ?? model.currentComputerID
                FloatingQuestions(cards: [approval], voiceQuestionID: inputs.voiceQuestionID, area: questionArea, computer: computer) { id, indexes in
                    model.afterAnswer.answering(model.questionKey(id), at: answerPlace, block: live.lastBlock)
                    model.answer(question: id, options: indexes, on: ownerID)
                }
                    .environment(\.editActions, editActions.map { EditActions(load: $0.load) { _, _ in show(.terminal, remembered: false) } })
                    .modifier(OwnWordsAt(place: answerPlace, block: live.lastBlock))
                    .padding(.horizontal, 12)
                    .padding(.top, 8)
                    .id(approval.pending.id)
            }
            if inputs.justAnswered {
                NextLine(place: answerPlace, words: window.typing ? "typing" : prompt) { pane?.onInteract?() }
                    .padding(.horizontal, 12)
                    .padding(.vertical, 8)
            }
            if live.isViewOnly {
                callBar.padding(.horizontal, 12).padding(.vertical, 8)
                viewOnlyNote
            } else {
                controls
            }
        }
        .allowsHitTesting(!arrives)
        .task {
            guard arrives else { return }
            model.navigation.opensNext = nil
            try? await Task.sleep(for: .milliseconds(Settling.milliseconds))
            arrives = false
        }
        // The whole window, which the card's own size cannot change.
        .onGeometryChange(for: CGFloat.self) { $0.size.height.rounded() } action: { questionArea = $0 }
        .background(background.ignoresSafeArea())
        .animation(Theme.ease, value: state.notice)
        .onAppear {
            window.surface.apply(theme: theme)
            if model.navigation.opensChat == AgentWindowRoute(paneID: agent.paneID, computer: computer) {
                model.navigation.opensChat = nil
                choice.choose(.chat)
            } else if model.navigation.opensTerminal == AgentWindowRoute(paneID: agent.paneID, computer: computer) {
                model.navigation.opensTerminal = nil
                choice.choose(.terminal)
            }
            if coordinator != nil {
                let ownerID = computer ?? model.currentComputerID
                window.onEnded = { [weak model] in
                    Task { await model?.fleet.model(ownerID)?.refresh() }
                }
            }
            // A view-only session has no terminal to connect to.
            if !live.isViewOnly { window.attach(model: model) }
            window.onActivity = pane?.onInteract
            if computer == nil { model.lastAgentPane = agent.paneID }
        }
        .onDisappear {
            window.detach()
            model.afterAnswer.left(answerPlace)
        }
        .sheet(item: $browser) { tab in
            BrowserSheet(
                target: BrowserTarget(
                    title: name, subtitle: computerLine ?? live.workspaceLabel?.trimmedOrNil,
                    scope: .agent(paneID: agent.paneID), changesPane: agent.paneID, folder: live.cwd,
                    filesAvailable: inputs.filesAvailable
                ),
                services: model.browserServices(scope: .agent(paneID: agent.paneID), changesPane: agent.paneID),
                start: tab,
                comments: model.browserComments(for: live)
            )
            .presentationSizing(.page)
        }
        .onChange(of: colorScheme) { _, _ in window.surface.apply(theme: theme) }
        .onChange(of: scenePhase) { _, phase in
            switch phase {
            case .background: window.enteredBackground()
            case .active: window.becameActive()
            default: break
            }
        }
        .onChange(of: inputs.handshake) { _, _ in window.availabilityChanged() }
        .modifier(AgentActionDialogs(pending: $action, name: name, paneID: agent.paneID, window: window) { leave() })
        .sheet(isPresented: $showsMoreKeys) {
            MoreKeysSheet(window: window, interrupt: coordinator == nil) { snippet in
                if window.typing {
                    window.sendText(snippet)
                } else {
                    prompt = prompt.isEmpty ? snippet : prompt + " " + snippet
                    promptFocused = true
                }
            }
        }
        .onChange(of: window.state.takesRawInput) { _, live in
            if !live { window.setTyping(false) }
        }
        // The keyboard must not type into a terminal nobody sees.
        .onChange(of: showsChat) { _, chat in
            if chat { window.setTyping(false) }
        }
        .confirmationDialog(
            "Take control of \(name) from the other device? It can only watch until it takes control back.",
            isPresented: $confirmTakeover,
            titleVisibility: .visible
        ) {
            Button("Take over") { window.takeOver() }
                .accessibilityIdentifier("agentScreen.takeoverConfirm")
            Button("Cancel", role: .cancel) {}
        }
    }

    // MARK: - Header

    /// "Work Mac · webapp" under the name, several computers only.
    private var computerLine: String? { inputs.computerLine }

    private var header: some View {
        AgentWindowHeader(name: name, state: live.shownState, line: live.headerLine(place: computerLine), pullRequest: live.pullRequest)
            .equatable()
    }

    /// The ⋯ menu, from values only: it stays still while the screen
    /// streams (`AgentWindowMenu`).
    private func menu(_ style: AgentWindowMenu.Style) -> some View {
        let cwd = live.cwd ?? ""
        return AgentWindowMenu(
            style: style,
            observing: state.phase == .observing,
            shellCwd: inputs.shellShown && !cwd.isEmpty ? cwd : nil,
            canResetTextSize: window.fontSize != SwiftTermSurface.defaultFontSize,
            actionsAvailable: inputs.actionsAvailable,
            filesAvailable: inputs.filesAvailable,
            changesAvailable: computer == nil,
            working: live.state == .working,
            showScreen: inputs.showScreen != nil,
            showsChat: inputs.chatOffered ? showsChat : nil,
            viewOnly: live.isViewOnly,
            terminal: live.terminal,
            others: inputs.others,
            picks: inputs.picks,
            canType: window.canOperate,
            rowMove: rowMove,
            isMoved: model.laterOffered(on: computer) && live.isMovedAway,
            laterTimes: LaterTime.choices(from: Date()).map(\.kind),
            extra: pane?.extraMenu,
            perform: perform
        )
        .equatable()
    }

    /// Later or Put away, for this agent's row in the list.
    private var rowMove: RowMove? { model.rowMove(live, computer: computer) }

    private func perform(_ item: AgentWindowMenu.Item) {
        switch item {
        case .putAway: model.putAway(live, computer: computer)
        case .bringBack: model.bringBack(live, computer: computer)
        case let .later(time):
            let now = Date()
            // The menu can have stood open for a while.
            if let time = LaterTime.choices(from: now).first(where: { $0.kind == time.kind }) { model.putOff(live, until: time.until, computer: computer) }
        case .takeOver: confirmTakeover = true
        case .copy:
            UIPasteboard.general.string = window.surface.snapshotText()
            Haptics.tap()
        case .changes: browser = .changes
        case .files: browser = .files
        case let .shell(cwd): openWindow(.shell(cwd: cwd))
        case .resetTextSize: window.resetFontSize()
        case let .action(action): self.action = action
        case let .switchTo(id): onSwitch(id)
        case let .carrier(id):
            // This window switches among the current computer's agents only.
            if let computer { openWindow(.remoteAgent(id, computer: computer)) } else { onSwitch(id) }
        case let .view(mode): show(mode, remembered: true)
        case let .line(words): tell(words)
        case .showScreen: if let id = inputs.showScreen { model.showScreen(computerID: id, from: sceneID) }
        case .extra: pane?.extraMenu?.perform()
        }
    }

    // MARK: - Pane header (iPad)

    /// Canvas "AgentPane": the dot and name over the space, centred; the
    /// sidebar button before; ✕, split and ⋯ after.
    private func paneHeader(_ pane: PaneChrome) -> some View {
        HStack(spacing: 0) {
            HStack(spacing: 6) {
                if let leading = pane.leading { leading }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            VStack(spacing: 0) {
                HStack(spacing: 6) {
                    Circle().fill(Theme.color(for: live.shownState)).frame(width: 8, height: 8)
                    Text(name)
                        .font(.headline)
                        .foregroundStyle(Theme.ink)
                        .lineLimit(1)
                        .truncationMode(.middle)
                }
                AgentCodeLine(line: live.headerLine(place: computerLine ?? live.workspaceLabel), pullRequest: live.pullRequest)
            }
            .layoutPriority(1)
            .accessibilityElement(children: .combine)
            .accessibilityLabel([name, Theme.word(for: live.shownState), live.codeLine].compactMap { $0 }.joined(separator: ", "))
            .accessibilityIdentifier("agentScreen.header")
            HStack(spacing: 2) {
                if let onClose = pane.onClose {
                    paneButton("xmark", label: "Close this pane", id: "pane.close", weight: .semibold, color: Theme.muted, action: onClose)
                }
                if let onSplit = pane.onSplit, !pane.splitCandidates.isEmpty {
                    // A UIKit button: SwiftUI refreshes an open Menu on every update
                    // of the screen around it, which dims it (BarMenuButton).
                    BarMenuButton(entries: pane.key.splitCandidates.map {
                                      .button($0.paneID, title: $0.name, image: $0.blocked ? "hand.raised" : "terminal", id: "pane.split.\($0.name)")
                                  },
                                  identifier: "pane.split", image: "rectangle.split.2x1",
                                  label: "Show another agent beside this one", title: "Show beside \(name)",
                                  tint: UIColor(named: "Ink"), pointSize: 17, perform: onSplit) // 17 pt, as paneButton's ✕
                }
                menu(.pane)
            }
            .frame(maxWidth: .infinity, alignment: .trailing)
        }
        .padding(.horizontal, 10)
        .frame(minHeight: 52)
        .background(background)
        .overlay(alignment: .bottom) { Rectangle().fill(Theme.line).frame(height: 1) }
        .dynamicTypeSize(...DynamicTypeSize.xxxLarge)
    }

    private func paneButton(_ symbol: String, label: String, id: String, weight: Font.Weight = .regular, color: Color = Theme.ink, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            Image(systemName: symbol)
                .font(.system(size: 17, weight: weight))
                .foregroundStyle(color)
                .frame(width: 44, height: 44)
                .contentShape(Circle())
                .hoverEffect()
        }
        .buttonStyle(.plain)
        .accessibilityLabel(label)
        .accessibilityIdentifier(id)
    }

    // MARK: - Terminal

    /// The terminal, and the chat over it. The terminal stays connected at the size it had: another
    /// height, from the key bar or the keyboard, would resize the pane on the computer.
    private var terminalOrChat: some View {
        Color.clear
            .overlay(alignment: .top) {
                terminal
                    .frame(height: showsChat ? terminalHeight.value : nil)
                    .opacity(showsChat ? 0 : 1)
                    .allowsHitTesting(!showsChat)
            }
            .overlay {
                if showsChat {
                    AgentChatView(
                        chat: window.chat, source: model.agentChatSource(paneID: agent.paneID, computer: computer), agent: name,
                        isWorking: live.state == .working, needsTerminal: needsTerminal, terminalShows: window.hasScreen,
                        openTerminal: { show(.terminal, remembered: false) }, noChat: { choice.noChat() }, viewOnly: live.isViewOnly,
                        files: model.browserServices(scope: .agent(paneID: agent.paneID), changesPane: nil, computer: computer),
                        folderName: live.cwd.map(FilePath.name(of:)) ?? name, plan: model.agentPlanSource(live, computer: computer), quote: { quote($0) }
                    )
                }
            }
            .clipped()
            .onGeometryChange(for: CGFloat.self) { $0.size.height } action: { height in
                if height > 0, !showsChat || terminalHeight.value == nil { terminalHeight.value = height }
            }
    }

    /// A message's words into the field, ready to write under them.
    private func quote(_ words: String) {
        // Typing mode has no field to see them in.
        window.setTyping(false)
        draft.quote(words)
        promptFocused = true
    }

    /// The agent waits for something the chat cannot answer.
    private var needsTerminal: String? {
        guard Self.needsTerminal(inputs) else { return nil }
        return live.lastBlock?.unread == true ? "\(name) waits at a screen Sheepdog can't read." : "\(name) is waiting for you in its terminal."
    }

    private static func needsTerminal(_ inputs: AgentWindowInputs) -> Bool {
        !inputs.justAnswered && !inputs.live.isViewOnly && inputs.live.shownState == .blocked && inputs.approval == nil && inputs.live.lastBlock?.answered != true
    }

    private var terminal: some View {
        ZStack(alignment: .bottomTrailing) {
            TerminalHost(surface: window.surface, covered: showsChat)
                .padding(.horizontal, 6)
                .padding(.top, 4)
                .opacity(state.showsSkeleton ? 0 : 1)
            if state.showsSkeleton {
                TerminalSkeleton(name: name, reduceMotion: reduceMotion)
            } else if state.phase == .ended, !window.hasScreen {
                // Closed before anything was drawn: say so in the middle,
                // not over an empty terminal.
                ContentUnavailableView {
                    Label(coordinator?.endedHeading ?? state.noticeText ?? "This agent closed.", systemImage: "terminal")
                } description: {
                    if coordinator == nil { Text("Its pane closed, or sheepdog no longer tracks it.") }
                } actions: {
                    if !boardIsBeside {
                        Button(coordinator != nil ? "Board" : (pane == nil ? "Back to agents" : "Close")) { leave() }
                            .accessibilityIdentifier("agentScreen.ended.back")
                    }
                }
                .background(background)
            }
            if state.showsLatest {
                Button {
                    window.latest()
                } label: {
                    Label("Latest", systemImage: "arrow.down")
                        .font(.footnote.weight(.semibold))
                        .padding(.horizontal, 12)
                        .padding(.vertical, 7)
                        .background(.regularMaterial, in: Capsule())
                }
                .buttonStyle(.plain)
                .padding(12)
                .accessibilityIdentifier("agentScreen.latest")
                .transition(.opacity)
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(background)
        .animation(Theme.ease, value: state.showsLatest)
        // An agent wrote the address: it is shown whole, and opens only when asked.
        .alert("Link", isPresented: Binding(get: { window.tappedLink != nil }, set: { if !$0 { window.tappedLink = nil } }),
               presenting: window.tappedLink) { link in
            Button("Open") { openURL(link) }
            Button("Copy link") { UIPasteboard.general.string = link.absoluteString }
            Button("Cancel", role: .cancel) {}
        } message: { link in
            Text(TerminalLink.isLocal(link)
                ? "\(link.absoluteString)\n\nThis address is on the computer, not on this phone."
                : link.absoluteString)
        }
    }

    // MARK: - Controls

    /// In place of the keys and the composer, which the daemon would refuse.
    private var viewOnlyNote: some View {
        Text(live.waitsElsewhere ? Agent.waitsElsewhereSays : "You can only look at this session here. Write to it where you started it.")
            .font(.footnote)
            .foregroundStyle(.secondary)
            .multilineTextAlignment(.center)
            .fixedSize(horizontal: false, vertical: true)
            .frame(maxWidth: .infinity)
            .padding(.horizontal, 12)
            .padding(.vertical, 10)
            .overlay(alignment: .top) { Divider() }
            .accessibilityIdentifier("agentScreen.viewOnly")
    }

    /// A voice call as a row, and on iPad how the last one ended.
    private var callBar: some View {
        CallPageBar(besides: Set(inputs.approval.map { [$0.pending.id] } ?? []), first: (pane?.index ?? 0) == 0)
    }

    private var controls: some View {
        VStack(alignment: .leading, spacing: 8) {
            if !showsChat {
                KeyBar(window: window, onMore: { showsMoreKeys = true })
                    .dynamicTypeSize(...(coordinator == nil ? DynamicTypeSize.accessibility5 : .xxxLarge))
            }
            if coordinator == nil, let held = live.heldMessage {
                HeldMessageCard(held: held, busy: window.sending) { act(on: held, $0) }
            }
            callBar
            if window.typing {
                Label("Typing goes straight to \(name).", systemImage: "keyboard")
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .accessibilityIdentifier("agentScreen.typingHint")
            } else {
                if inputs.holdOffered, live.state == .working {
                    SendWhenDoneButton(draft: draft, busy: window.sending || attaching, action: hold)
                }
                TerminalComposer(
                    text: Bindable(draft).text,
                    placeholder: state.phase == .observing ? "Take over to type" : (coordinator?.promptPlaceholder ?? "Ask \(name)…"),
                    enabled: window.canOperate,
                    sending: window.sending,
                    canStop: coordinator == nil && live.state == .working,
                    focused: $promptFocused,
                    onSend: sendPrompt,
                    onStop: { window.stop(actions: inputs.actionsAvailable) },
                    fieldAccessibilityLabel: coordinator?.promptAccessibilityLabel,
                    waitsForFile: attaching,
                    talk: inputs.call.map { offer in
                        TalkToIt(can: offer.can, name: name) { model.calls.talk(to: live, computer: computer, from: sceneID) }
                    },
                    leading: {
                        if coordinator == nil {
                            // Held now: the files of one pick all go to the agent's computer.
                            let owner = computer ?? model.currentComputerID
                            AttachButton(upload: { data, fileName, type in
                                try await model.uploadAttachment(computer: owner, paneID: agent.paneID, data: data, fileName: fileName, mimeType: type)
                            }, onAttached: { reply in
                                prompt = Attachments.inserting(reply.path, into: prompt)
                            }, onBusy: { attaching = $0 })
                            .disabled(!window.canOperate)
                            .padding(.bottom, 2)
                        }
                    }
                )
            }
            if let error = window.inputError {
                Text(error)
                    .font(.caption)
                    .foregroundStyle(Color(.systemRed))
                    .fixedSize(horizontal: false, vertical: true)
                    .accessibilityIdentifier("agentScreen.inputError")
            } else if let reply = window.lastReply, !(showsChat && model.isDemo) {
                // The demo's chat has its answer in a row of its own.
                Text(reply)
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
                    .accessibilityIdentifier("agentScreen.reply")
            }
        }
        .dynamicTypeSize(...(coordinator == nil ? DynamicTypeSize.accessibility2 : .accessibility5))
        .padding(.horizontal, 12)
        .padding(.top, 8)
        .padding(.bottom, 6)
        .background(Color(.systemBackground).opacity(0.001))
        .overlay(alignment: .top) { Divider() }
        .onChange(of: window.inputError) { if let error = window.inputError { AccessibilityNotification.Announcement(error).post() } }
    }

    private var canSendPrompt: Bool { window.canOperate && !attaching && AgentScreenModel.canSend(prompt) }

    private func sendPrompt() {
        guard canSendPrompt else { return }
        tell(prompt.trimmingCharacters(in: .whitespacesAndNewlines))
    }

    /// Words the user types to the agent: from the field, or a pick in the ⋯ menu.
    private func tell(_ text: String) {
        // Held here, so a reply that comes after this view is gone still clears the words it sent.
        let draft = draft
        let coordinator = coordinator
        let computerName = computer.flatMap { model.session($0)?.name } ?? model.currentComputerName
        // The chat shows them at once, and takes them back if they did not arrive.
        let chat = showsChat ? window.chat : nil
        let shown = chat?.willSend(text)
        draft.sending(text)
        Task {
            let sent = await window.sendPrompt(text, formatError: coordinator.map { coordinator in
                { FactoryCoordinatorWindow.inputErrorMessage($0, projectName: coordinator.projectName, computerName: computerName) }
            })
            draft.finished(text, arrived: sent)
            if let chat, let shown { chat.sent(shown, arrived: sent) }
        }
    }

    /// Nothing is typed yet: the computer keeps the words until the agent is done.
    private func hold() {
        let text = prompt.trimmingCharacters(in: .whitespacesAndNewlines)
        let draft = draft
        draft.sending(text)
        Task {
            let held = await window.held { try await $0.holdMessage(paneID: agent.paneID, text: text, computer: computer) }
            draft.finished(text, arrived: held != nil)
        }
    }

    private func act(on held: HeldMessage, _ action: HeldMessageCard.Action) {
        let draft = draft
        Task {
            switch action {
            case .send:
                let chat = showsChat ? window.chat : nil
                let shown = chat?.willSend(held.text)
                let reply = await window.held { try await $0.sendHeldMessage(paneID: agent.paneID, id: held.id, computer: computer) }
                if let chat, let shown { chat.sent(shown, arrived: reply != nil) }
                if let reply { window.lastReply = reply.spoken?.trimmedOrNil }
            case .edit, .delete:
                let words = await window.held { try await $0.takeHeldMessage(paneID: agent.paneID, id: held.id, computer: computer) }
                if action == .edit, let words {
                    draft.putBack(words)
                    promptFocused = true
                }
            }
        }
    }

    private func act(on notice: AgentWindowState.Notice) {
        switch notice {
        case .otherDevice: confirmTakeover = true
        case .gone, .notTracked: leave()
        case .herdrDown, .tooMany: window.retry()
        case .snapshotOnly, .reconnecting: break
        case .shellOff, .shellFolder, .shellClosed: leave()
        }
    }
}

// MARK: - Pieces

/// The iPhone window's title: the name, the state chip and, under them, where
/// the code stands and, with several computers, the computer line. From values only, so it stays still
/// while the session or the terminal changes anything else.
private struct AgentWindowHeader: View, Equatable {
    let name: String
    let state: Agent.State
    let line: String?
    let pullRequest: Agent.PullRequest?

    var body: some View {
        VStack(spacing: 0) {
            HStack(spacing: 8) {
                Text(name)
                    .font(.headline)
                    .lineLimit(1)
                    .truncationMode(.middle)
                StateChip(state: state)
            }
            AgentCodeLine(line: line, pullRequest: pullRequest)
        }
        .dynamicTypeSize(...DynamicTypeSize.accessibility1)
        .accessibilityElement(children: .combine)
        .accessibilityIdentifier("agentScreen.header")
    }
}

/// The line under an open agent's name, and its pull request, which opens in
/// the browser. Where both do not fit, the line is cut.
private struct AgentCodeLine: View {
    let line: String?
    let pullRequest: Agent.PullRequest?

    var body: some View {
        HStack(spacing: 6) {
            if let line {
                Text(line)
                    .foregroundStyle(Theme.muted)
                    .accessibilityIdentifier("computerLabel.window")
            }
            if let pullRequest, let link = pullRequest.link {
                Link(destination: link) {
                    Text(pullRequest.line)
                        .foregroundStyle(Theme.primaryText)
                        // A finger needs more than the height of the words.
                        .padding(.vertical, 12)
                        .contentShape(Rectangle())
                }
                .padding(.vertical, -12)
                .layoutPriority(1)
                .accessibilityIdentifier("agentScreen.pullRequest")
            }
        }
        .font(.caption)
        .lineLimit(1)
    }
}

/// The state dot and word.
private struct StateChip: View {
    let state: Agent.State

    var body: some View {
        HStack(spacing: 4) {
            Circle().fill(Theme.color(for: state)).frame(width: 7, height: 7)
            Text(Theme.word(for: state))
                .font(.caption.weight(.semibold))
                .foregroundStyle(Theme.textColor(for: state))
        }
        .padding(.horizontal, 7)
        .padding(.vertical, 3)
        .background(Theme.color(for: state).opacity(0.14), in: Capsule())
        .accessibilityIdentifier("agentScreen.state")
    }
}

/// The one slim line under the header.
struct NoticeBar: View {
    let notice: AgentWindowState.Notice
    let text: String
    var actionTitle: String? = nil
    let fill: Color
    let action: (() -> Void)?

    private var symbol: String {
        switch notice {
        case .otherDevice: return "eye"
        case .gone, .notTracked: return "xmark.circle"
        case .herdrDown: return "exclamationmark.triangle"
        case .snapshotOnly: return "camera.viewfinder"
        case .tooMany: return "square.stack.3d.up"
        case .reconnecting: return "arrow.triangle.2.circlepath"
        case .shellOff: return "lock"
        case .shellFolder: return "folder.badge.questionmark"
        case .shellClosed: return "xmark.circle"
        }
    }

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: 8) {
            label
            Spacer(minLength: 4)
            button
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 8)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(fill)
        .dynamicTypeSize(...DynamicTypeSize.accessibility2)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("agentScreen.notice")
    }

    private var label: some View {
        Label(text, systemImage: symbol)
            .font(.footnote)
            .foregroundStyle(notice == .herdrDown ? Theme.blockedText : .primary)
            .fixedSize(horizontal: false, vertical: true)
            .accessibilityElement(children: .combine)
            .accessibilityIdentifier("agentScreen.notice.text")
    }

    @ViewBuilder private var button: some View {
        if let action, let title = actionTitle ?? notice.action {
            Button(title, action: action)
                .font(.footnote.weight(.semibold))
                .fixedSize()
                .foregroundStyle(Theme.primaryText)
                .accessibilityIdentifier("agentScreen.notice.action")
        }
    }
}

/// "Connecting…": a few placeholder rows where the terminal will be.
struct TerminalSkeleton: View {
    let name: String
    let reduceMotion: Bool
    var message: String?
    @State private var dim = false

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            ForEach(Array([0.7, 0.45, 0.85, 0.3, 0.6].enumerated()), id: \.offset) { _, width in
                RoundedRectangle(cornerRadius: 4, style: .continuous)
                    .fill(Color(.tertiarySystemFill))
                    .frame(height: 10)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .scaleEffect(x: width, y: 1, anchor: .leading)
            }
            Text(message ?? "Connecting to \(name)…")
                .font(.footnote)
                .foregroundStyle(.secondary)
                .padding(.top, 6)
        }
        .padding(16)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .opacity(dim ? 0.5 : 1)
        .onAppear {
            guard !reduceMotion, !debugNoAnimations else { return }
            withAnimation(.easeInOut(duration: 0.9).repeatForever(autoreverses: true)) { dim = true }
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(message ?? "Connecting to \(name)")
        .accessibilityIdentifier("agentScreen.connecting")
    }
}

/// The renderer's view in SwiftUI. Its accessibility value (the visible
/// text) is set by the window's controller, at most twice a second, not
/// through SwiftUI.
struct TerminalHost: UIViewRepresentable {
    let surface: SwiftTermSurface
    /// Hidden from VoiceOver. Not by `.accessibilityHidden`: even with false it stretched the terminal's
    /// accessibility frame under the iPad's sidebar.
    var covered = false

    func makeUIView(context: Context) -> UIView {
        let view = surface.view
        view.accessibilityIdentifier = "agentScreen.terminal"
        return view
    }

    func updateUIView(_ view: UIView, context: Context) { view.accessibilityElementsHidden = covered }

    static func dismantleUIView(_ view: UIView, coordinator: ()) {
        view.removeFromSuperview()
    }
}

extension Color {
    init(_ rgb: TerminalRGB) {
        self.init(red: Double(rgb.r) / 255, green: Double(rgb.g) / 255, blue: Double(rgb.b) / 255)
    }
}

// MARK: - The window's controller

/// The terminal's height while it is the one shown. Read only while the chat covers it, so a change
/// draws nothing anew in between.
@Observable
private final class TerminalHeight {
    var value: CGFloat?
}

/// Builds an `AgentWindowController` on first use and keeps it in the
/// view's `@State`. `@StateObject` took an autoclosure and ran it once;
/// a `@State` initial value is built on every `init` of the view, and a
/// controller owns a terminal surface, so only this small box is.
@MainActor
final class LazyWindow {
    private var make: (() -> AgentWindowController)?
    private var built: AgentWindowController?

    init(_ make: @escaping () -> AgentWindowController) { self.make = make }

    var controller: AgentWindowController {
        if let built { return built }
        let controller = make!()
        built = controller
        make = nil
        return controller
    }
}

/// Runs one window: holds the surface and the `AgentWindowState`, opens and
/// closes its `/term` channel on the shared `TermHub`, and draws the
/// `screen` snapshot in the same surface when the window cannot go live.
@MainActor
@Observable
final class AgentWindowController {
    static let fontSizeKey = "agentWindow.fontSize"

    let paneID: String
    let computer: String?
    /// A phone shell's window: opens `.newShell(cwd:)`, not an agent's pane.
    let isShell: Bool
    let shellCwd: String?
    /// The shell's pane, once the daemon opened it (for Close shell).
    private(set) var shellPane: String?
    let surface: SwiftTermSurface
    /// The agent's chat, made when it is first shown.
    @ObservationIgnored private(set) lazy var chat = AgentChatController()
    private(set) var state: AgentWindowState {
        didSet { surface.pasteEnabled = state.takesRawInput }
    }
    /// The `screen` snapshot path's model. Not published: it changes with
    /// every frame; the views read `snapshotUsable` instead.
    @ObservationIgnored private(set) var snapshot: AgentScreenModel {
        didSet {
            let usable = snapshot.screen != nil
            if usable != snapshotUsable { snapshotUsable = usable }
        }
    }
    /// The snapshot has a screen to act on (`canOperate`).
    private(set) var snapshotUsable = false
    /// The visible text, for VoiceOver's value and Copy. Not published:
    /// the surface changes up to every frame. It is read at most twice a
    /// second (`flushScreenText`), set on the terminal view directly, and
    /// the views read only whether there is any (`hasScreen`).
    @ObservationIgnored private(set) var screenText = ""
    /// Something is drawn: changes once, not per frame.
    private(set) var hasScreen = false
    private(set) var fontSize: CGFloat
    var sending = false
    var inputError: String?
    var lastReply: String?
    /// The web address tapped in the terminal, while the window asks about it.
    var tappedLink: URL?
    /// The key bar's one-shot Ctrl and Alt.
    var modifiers = KeyModifiers()
    /// Typing mode: the system keyboard types into the pane.
    var typing = false

    @ObservationIgnored weak var model: SessionViewModel?
    @ObservationIgnored private(set) var hub: TermHub?
    /// A tap, a key or a prompt in this window (iPad: focuses its pane).
    @ObservationIgnored var onActivity: (() -> Void)?
    @ObservationIgnored var onEnded: (() -> Void)?
    @ObservationIgnored private var channel: Int?
    @ObservationIgnored private var snapshotTask: Task<Void, Never>?
    @ObservationIgnored private var pushes: ScreenStreamRouter.Subscription?

    init(paneID: String, computer: String? = nil, shell: Bool = false, shellCwd: String? = nil) {
        self.paneID = paneID
        self.computer = computer
        self.isShell = shell
        self.shellCwd = shellCwd
        let saved = UserDefaults.standard.double(forKey: Self.fontSizeKey)
        let size = saved > 0 ? CGFloat(saved) : SwiftTermSurface.defaultFontSize
        fontSize = size
        surface = TerminalRenderer.makeSurface(fontSize: size)
        // No cursor until herdr's first frame places one.
        surface.feed(Array("\u{1b}[?25l".utf8))
        state = AgentWindowState(paneID: paneID, isShell: shell)
        snapshot = AgentScreenModel(paneID: paneID)
        surface.onSizeChange = { [weak self] cols, rows in self?.sizeChanged(cols: cols, rows: rows) }
        surface.onScroll = { [weak self] lines in self?.dragged(lines: lines) }
        surface.onMove = { [weak self] in self?.readBack() }
        surface.onPage = { [weak self] older in self?.paged(older: older) ?? false }
        surface.onTap = { [weak self] col, row in self?.tapped(col: col, row: row) }
        surface.onLink = { [weak self] url in self?.tappedLink = url }
        surface.onInput = { [weak self] bytes in self?.typed(bytes) }
        surface.onReply = { [weak self] bytes in self?.replied(bytes) }
        surface.onFontSizeChange = { [weak self] size in self?.fontChanged(size) }
        surface.onContentChange = { [weak self] in self?.contentChanged() }
    }

    // MARK: Lifecycle

    func attach(model: SessionViewModel) {
        guard self.model == nil else { return }
        self.model = model
        self.hub = model.termHub(for: computer)
        if computer == nil {
            pushes = model.screenRouter.subscribe(paneID: paneID) { [weak self] event in
                guard let self, self.state.snapshotRunning else { return }
                switch event {
                case let .frame(frame): self.applySnapshot(frame)
                case let .error(message, _): self.snapshot.fail(message: message)
                }
            }
        }
        // A size that arrived before the model did.
        // (Before its first layout the view still holds SwiftTerm's 80 × 24.)
        run(mutate { $0.start(model.termAvailability(for: computer), termUnavailable: model.termUnavailableReason(for: computer)) })
        if surface.view.bounds.width > 0, surface.cols > 0, surface.rows > 0, state.cols == 0 {
            run(mutate { $0.sizeChanged(cols: surface.cols, rows: surface.rows) })
        }
    }

    func detach() {
        onEnded = nil
        run(mutate { $0.disappeared() })
        // So that the window attaches again when the page pushed over it goes away; a shell would start anew.
        if !isShell { model = nil }
        pushes?.end()
        pushes = nil
    }

    func enteredBackground() {
        if model != nil { run(mutate { $0.enteredBackground() }) }  // detached: closed already, and stays so
        hub?.disconnectIfIdle()
    }

    func becameActive() { if model != nil { run(mutate { $0.becameActive() }) } }

    func availabilityChanged() {
        guard let model else { return }
        run(mutate { $0.availabilityChanged(model.termAvailability(for: computer), termUnavailable: model.termUnavailableReason(for: computer)) })
    }

    func takeOver() { run(mutate { $0.takeOver() }) }
    func retry() { run(mutate { $0.retry() }) }
    func latest() { run(mutate { $0.latest() }) }

    // MARK: Input

    var canOperate: Bool {
        guard !sending else { return false }
        if state.phase == .snapshot { return snapshotUsable }
        return state.canOperate
    }

    /// A key-bar key: raw bytes on a live channel, else the daemon's
    /// allow-listed keys.
    func send(key: AgentKey) {
        onActivity?()
        if state.takesRawInput {
            sendRaw(key.bytes)
            Haptics.tap()
            return
        }
        guard canOperate, let model else { return }
        Task {
            beginSend()
            do {
                let reply = try await model.agentInput(paneID: paneID, keys: [key], computer: computer)
                finishSend(reply)
                Haptics.answered()
            } catch {
                finishSend(error)
            }
        }
    }

    /// The composer: always `POST /input` (it guarantees submission and
    /// tells the orchestrator). True when sent.
    func sendPrompt(_ text: String, formatError: ((Error) -> String)? = nil) async -> Bool {
        onActivity?()
        guard canOperate, let model else { return false }
        run(mutate { $0.willSendInput() })
        beginSend()
        do {
            let reply = try await model.agentInput(paneID: paneID, text: text, computer: computer)
            finishSend(reply)
            Haptics.answered()
            return true
        } catch {
            finishSend(error, formatted: formatError?(error))
            return false
        }
    }

    func sendRaw(_ bytes: [UInt8]) {
        onActivity?()
        guard state.takesRawInput, let channel, let hub else { return }
        run(mutate { $0.willSendInput() })
        hub.send(input: bytes, ch: channel)
    }

    /// The terminal answered the program. Nobody typed: the view stays where it is.
    private func replied(_ bytes: [UInt8]) {
        guard state.takesRawInput, let channel else { return }
        hub?.send(input: bytes, ch: channel)
    }

    private func beginSend() {
        sending = true
        inputError = nil
    }

    private func finishSend(_ reply: AgentInputReply) {
        sending = false
        lastReply = reply.spoken?.trimmedOrNil
        snapshot.finishSend(reply: reply)
    }

    private func finishSend(_ error: Error, formatted: String? = nil) {
        sending = false
        inputError = formatted ?? (error as? DaemonError)?.message ?? error.localizedDescription
        Haptics.answerFailed()
    }

    // MARK: Surface

    func resetFontSize() {
        surface.setFontSize(SwiftTermSurface.defaultFontSize)
        fontChanged(SwiftTermSurface.defaultFontSize)
    }

    private func fontChanged(_ size: CGFloat) {
        fontSize = size
        UserDefaults.standard.set(Double(size), forKey: Self.fontSizeKey)
    }

    private func sizeChanged(cols: Int, rows: Int) {
        // Before `attach`, which reads the surface's size itself.
        guard model != nil else { return }
        // At another width herdr-core's history comes again, wrapped anew.
        if cols != state.cols { surface.scrollToBottom() }
        run(mutate { $0.sizeChanged(cols: cols, rows: rows) })
        readBack()
        // A watching window is attached anew at each size, which repaints it.
        if let channel { hub?.resize(ch: channel, cols: cols, rows: rows, repaint: surface.keepsHistory && state.mode == .control) }
        if state.phase == .snapshot, !snapshot.text.isEmpty { drawSnapshot() }
    }

    /// While earlier output shows, a drag moves it, whatever the program asked for meanwhile.
    private var scrollsHere: Bool { surface.scrollsItself || surface.readsBack }

    private func dragged(lines: Int) { run(mutate { $0.dragged(lines: lines, here: scrollsHere) }) }

    /// VoiceOver scrolls the app's own history by a screen, less a line.
    private func paged(older: Bool) -> Bool {
        guard scrollsHere else { return false }
        let before = surface.snapshotText(), lines = max(1, surface.rows - 1)
        dragged(lines: older ? lines : -lines)
        return surface.snapshotText() != before
    }

    /// The surface knows whether earlier output is on screen.
    private func readBack() { _ = mutate { $0.reads(back: surface.readsBack); return [] } }

    private func tapped(col: Int, row: Int) {
        onActivity?()
        // A line from the history is not on the program's screen.
        guard state.takesRawInput, !state.readsBack, let channel else { return }
        hub?.click(ch: channel, col: col, row: row)
    }

    /// The surface redrew. High-frequency (each frame): the text is read
    /// at most twice a second, then handed to the terminal view's
    /// accessibility value; nothing observable changes but `hasScreen`.
    private func contentChanged() {
        guard textFlush == nil else { return }
        let wait = max(0, Self.textInterval - Date().timeIntervalSince(lastTextFlush))
        textFlush = Task { [weak self] in
            if wait > 0 { try? await Task.sleep(for: .seconds(wait)) }
            self?.flushScreenText()
        }
    }

    /// VoiceOver's value and the UI tests' reading: ≤ 2 Hz.
    static let textInterval: TimeInterval = 0.5
    private var textFlush: Task<Void, Never>?
    private var lastTextFlush = Date.distantPast

    private func flushScreenText() {
        textFlush = nil
        lastTextFlush = Date()
        let text = surface.snapshotText()
        guard text != screenText else { return }
        screenText = text
        surface.view.accessibilityValue = text
        if hasScreen == text.isEmpty { hasScreen = !text.isEmpty }
    }


    // MARK: Commands

    private func mutate(_ change: (inout AgentWindowState) -> [AgentWindowState.Command]) -> [AgentWindowState.Command] {
        let wasEnded = state.phase == .ended
        var next = state
        let commands = change(&next)
        if next != state { state = next }
        if !wasEnded, state.phase == .ended { onEnded?() }
        return commands
    }

    private func run(_ commands: [AgentWindowState.Command]) {
        for command in commands {
            // A command's channel id is the one open when it was decided:
            // `.close` then `.open` replaces it in order.
            switch command {
            case let .open(mode, takeover):
                guard let hub else { continue }
                let target: TermMessage.Target = isShell ? .newShell(cwd: shellCwd) : .pane(paneID)
                let ch = hub.open(target: target, mode: mode, cols: state.cols, rows: state.rows, takeover: takeover) { [weak self] event in
                    self?.handle(event)
                }
                if let ch {
                    channel = ch
                } else {
                    run(mutate { $0.closed(.refused("too_many")) })
                }
            case .close:
                if let channel { hub?.close(ch: channel) }
                channel = nil
                surface.scrollToBottom()
                readBack()
            case .startSnapshot:
                startSnapshot()
            case .stopSnapshot:
                stopSnapshot()
            case let .scroll(dir, lines):
                if let channel { hub?.scroll(ch: channel, dir, lines: lines) }
            case let .scrollHere(lines):
                surface.scroll(lines: lines)
                readBack()
            case .bottomHere:
                surface.scrollToBottom()
            }
        }
    }

    private func handle(_ event: TermSocket.Event) {
        switch event {
        case let .state(socketState):
            if socketState == .reconnecting { run(mutate { $0.connectionLost() }) }
        case let .opened(_, opened):
            if isShell { shellPane = opened.paneID }
            // herdr-core sends the program's own output: what an earlier
            // channel left (its modes, its lines) is not part of it.
            keepHistory()
            if surface.keepsHistory { surface.reset() }
            _ = mutate { $0.opened(mode: opened.mode); return [] }
        case let .frame(frame):
            keepHistory()
            // herdr-core's first paint counts on an empty screen; the daemon
            // clears it for a control channel, not for one that watches.
            if frame.full, surface.keepsHistory { surface.feed(Array("\u{1b}[0m\u{1b}[H\u{1b}[2J".utf8)) }
            surface.feed(frame.bytes)
            run(mutate { $0.frame() })
            readBack()
        case let .closed(_, reason, canTakeOver):
            channel = nil
            surface.scrollToBottom()
            run(mutate { $0.closed(reason, canTakeOver: canTakeOver) })
        case .free:
            run(mutate { $0.controlFreed() })
        case .error, .resync:
            break
        }
    }

    /// herdr-core has no command to scroll back, so the app keeps the output
    /// itself. The computer's state may arrive after the channel opened.
    private func keepHistory() {
        if let core = model?.herdrIsCore(for: computer) { surface.keepsHistory = core }
    }

    // MARK: Snapshot path

    /// Streams the `screen` window over `/ws` when the daemon can, else
    /// polls `GET /api/agents/{pane}/screen`, and draws it in the surface.
    private func startSnapshot() {
        // It is drawn on the screen below the history, which is over now.
        surface.scrollToBottom()
        if surface.keepsHistory { surface.feed(Array("\u{1b}[3J".utf8)) }
        readBack()
        guard snapshotTask == nil, let model else { return }
        let paneID = self.paneID
        let computer = self.computer
        snapshotTask = Task { [weak self] in
            if computer == nil { model.openAgentScreen(paneID: paneID) }
            defer { if computer == nil { model.closeAgentScreen(paneID: paneID) } }
            while !Task.isCancelled {
                if computer == nil, model.agentScreenStreaming(paneID: paneID) {
                    try? await Task.sleep(nanoseconds: 500_000_000)
                    continue
                }
                guard let self else { return }
                await self.refreshSnapshot()
                try? await Task.sleep(nanoseconds: UInt64(AgentScreenModel.pollInterval * 1_000_000_000))
            }
        }
    }

    private func stopSnapshot() {
        snapshotTask?.cancel()
        snapshotTask = nil
    }

    private func refreshSnapshot() async {
        guard let model else { return }
        do {
            applySnapshot(try await model.agentScreen(paneID: paneID, hash: snapshot.hashForNextRead, computer: computer))
        } catch is CancellationError {
            return
        } catch {
            snapshot.fail(message: model.requestFailure(error, for: computer).message)
            if snapshot.text.isEmpty { feedMessage(snapshot.error ?? "No screen.") }
        }
    }

    private func applySnapshot(_ frame: AgentScreen) {
        let before = snapshot.revision
        snapshot.apply(frame)
        if snapshot.revision != before || screenText.isEmpty { drawSnapshot() }
    }

    private func drawSnapshot() {
        guard state.phase == .snapshot else { return }
        surface.feed(SnapshotScreen.bytes(text: snapshot.text, rows: surface.rows, ansi: snapshot.isANSI))
    }

    private func feedMessage(_ message: String) {
        guard state.phase == .snapshot else { return }
        surface.feed(SnapshotScreen.bytes(text: message, rows: surface.rows))
    }
}
