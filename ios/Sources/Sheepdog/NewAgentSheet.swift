import SheepdogKit
import SwiftUI

/// New agent, the herdr way (dev/design/0007-app-redesign.md 5.6), on
/// `GET /api/spaces`:
///
/// 1. **Where:** the computer, when several are paired (`StartComputerRow`), its open spaces
///    with their agents, then New space (the project folders with no space yet).
/// 2. **Which agent:** the kinds installed on the computer; New worktree
///    (off; hidden when the folder is not a git repository; a hint when
///    agents already work in that space); Model (a daemon with
///    `agent-model`: Default, the kind's short choices, or a typed name);
///    Effort (when the kind lists `efforts`: as set on the computer, or a level);
///    under Claude Code and Codex what is left of the subscription (`plan-usage`);
///    an optional first prompt.
/// 3. **Start:** "Starting Claude in webapp…" until the agent is ready
///    (`POST /api/agents` answers then), and its window opens. A failure
///    stays on the sheet with the reason, the fix and Open the pane.
struct NewAgentSheet: View {
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.dismiss) private var dismiss

    private enum Load: Equatable {
        case loading
        case failed(RequestFailure)
        case loaded(SpacesView)
    }

    @State private var load: Load = .loading
    @State private var path = NavigationPath()
    /// The computer it starts on: its spaces are listed. Nil after that one was unpaired.
    @State private var computer: String?
    /// The first prompt: of the computer the sheet opened on, also when another one is chosen. Only an
    /// empty field shows what was left unsent for the other one.
    @State private var draft: PromptDraft?

    /// "Choose another folder…": the folder picker, or a typed path on a
    /// daemon without it.
    private struct ChooseFolderRoute: Hashable {}

    private var isUsable: Bool { model.startComputers(.agent).computer(computer).map { $0.reason == nil } ?? false }

    var body: some View {
        let reading = Reading(computer: computer, isUsable: isUsable)
        return NavigationStack(path: $path) {
            ScrollView {
                VStack(alignment: .leading, spacing: 8) {
                    // The offline words stand below, in place of the spaces.
                    StartComputerRow(sheet: .agent, step: "Step 1 of 2", chosen: $computer, showsNote: false)
                    content.padding(.top, 12)
                }
                .padding(.horizontal, 20)
                .padding(.vertical, 16)
                .frame(maxWidth: 660, alignment: .leading)
                .frame(maxWidth: .infinity)
                .accessibilityElement(children: .contain)
                .accessibilityIdentifier("newAgent.where")
            }
            .sheetPaper()
            .navigationTitle("New agent")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { dismiss() }.tint(Theme.primaryText)
                }
            }
            .navigationDestination(for: NewAgentOptions.Project.self) { project in
                if case let .loaded(view) = load, let computer, let draft {
                    NewAgentKindStep(project: project, spaces: view, computer: computer, draft: draft) { paneID, turn in
                        // The sheet closes, then the agent's window
                        // opens (a push under a closing sheet is lost).
                        // A sheet that came up since stays.
                        let window: WindowRequest? = paneID.map { computer == model.currentComputerID ? .newAgent($0) : .remoteAgent($0, computer: computer) }
                        model.presentation.finish(.newAgent, turn: turn, then: window)
                    }
                }
            }
            .navigationDestination(for: ChooseFolderRoute.self) { _ in
                if case let .loaded(view) = load {
                    FolderPickerView(purpose: .agent, spacePaths: Set(view.spaces.map(\.path)), computerID: computer) { listing in
                        path.append(NewAgentOptions.project(for: listing, in: view))
                    }
                }
            }
        }
        .onAppear {
            guard draft == nil else { return }
            computer = model.firstComputer(.agent)
            draft = model.agentDrafts.newAgent(computer: computer ?? model.currentComputerID)
        }
        .onChange(of: computer) { if let draft, draft.target != computer { leave(draft) } }
        .task(id: reading) {
            // Spaces that were read stay while the computer is away. `reading`: what it was started for, not
            // what came since, which has a task of its own.
            if case .loaded = load { return }
            if reading.isUsable { await fetch() }
        }
    }

    private struct Reading: Equatable { var computer: String?, isUsable: Bool }

    /// Another computer was chosen, or this one is not paired any more: the words stay, without the files
    /// that only the other one has.
    private func leave(_ words: PromptDraft) {
        path = NavigationPath()
        load = .loading
        draft = model.agentDrafts.newAgent(words, for: computer)
    }

    @ViewBuilder private var content: some View {
        let computers = model.startComputers(.agent)
        if computer == nil {
            EmptyView()
        } else if let note = computers.note(for: computer), !isLoaded {
            ContentUnavailableView {
                Label(note.title, systemImage: TroubleNote.symbol(note.reason))
            } description: {
                if note.reason != .connecting { Text(computers.hasRow ? "Wait, or choose another computer." : "Your spaces show here when it is back.") }
            }
            .frame(minHeight: 320)
            .accessibilityIdentifier("newAgent.offline")
        } else {
            loaded
        }
    }

    private var isLoaded: Bool { if case .loaded = load { true } else { false } }

    @ViewBuilder private var loaded: some View {
        switch load {
        case .loading:
            ProgressView("Loading spaces…")
                .frame(maxWidth: .infinity, minHeight: 320)
        case let .failed(failure):
            // A slow answer while the computer is online is "try again",
            // not "couldn't reach" (`RequestFailure`).
            ContentUnavailableView {
                Label(failure.title, systemImage: failure.isSlow ? "hourglass" : "wifi.slash")
            } description: {
                Text(failure.message)
            } actions: {
                Button("Try again") { Task { await fetch() } }
                    .accessibilityIdentifier("newAgent.retry")
            }
            .frame(minHeight: 320)
            .accessibilityIdentifier(failure.isSlow ? "newAgent.slow" : "newAgent.offline")
        case let .loaded(view) where view.kinds.isEmpty:
            ContentUnavailableView {
                Label("No agent found", systemImage: "questionmark.app.dashed")
            } description: {
                Text("No coding agent is installed on \(computerName). Install Claude Code or Codex there, then try again.")
            } actions: {
                Button("Try again") { Task { await fetch() } }
            }
            .needsAccessAbove(view.needsAccess) { Task { await fetch() } }
            .frame(minHeight: 320)
            .accessibilityIdentifier("newAgent.noKinds")
        case let .loaded(view) where view.spaces.isEmpty && view.folders.isEmpty:
            ContentUnavailableView {
                Label("No projects yet", systemImage: "folder")
            } description: {
                Text("Open a workspace in herdr, or list your code folders in supervisor.project_roots in sheepdog's config on \(computerName).")
            } actions: {
                NavigationLink("Choose a folder…", value: ChooseFolderRoute()).accessibilityIdentifier("newAgent.chooseFolder")
            }
            .needsAccessAbove(view.needsAccess) { Task { await fetch() } }
            .frame(minHeight: 320)
            .accessibilityIdentifier("newAgent.empty")
        case let .loaded(view):
            places(view)
        }
    }

    private var computerName: String { computer.flatMap { model.fleet.model($0)?.name } ?? "your computer" }

    /// The spaces, then the folders without one. Grey while the computer is away.
    private func places(_ view: SpacesView) -> some View {
        let options = NewAgentOptions(spaces: view)
        let spaces = options.projects.filter(\.open)
        let folders = options.projects.filter { !$0.open }
        return VStack(alignment: .leading, spacing: 8) {
            if let note = model.startComputers(.agent).note(for: computer) {
                TroubleNote(note).padding(.horizontal, 4).padding(.bottom, 8).accessibilityIdentifier("start.computer.note")
            }
            if !view.needsAccess.isEmpty {
                NeedsAccessBanner(items: view.needsAccess) { Task { await fetch() } }.padding(.bottom, 8)
            }
            if !spaces.isEmpty {
                SheetLabel("Spaces")
                SheetCard {
                    ForEach(spaces) { project in
                        if project.id != spaces.first?.id { FolderRow.divider }
                        NavigationLink(value: project) {
                            FolderRow(symbol: "square.stack", name: project.name, detail: spaceDetail(view, project), isOff: !isUsable, leadsOn: isUsable)
                        }
                        .accessibilityIdentifier("newAgent.space.\(project.name)")
                    }
                }
                .padding(.bottom, 12)
            }
            SheetLabel("New space")
            SheetCard {
                ForEach(folders) { project in
                    NavigationLink(value: project) {
                        FolderRow(name: project.name, detail: ProjectFolders.display(project.path), isOff: !isUsable, leadsOn: isUsable)
                    }
                    .accessibilityIdentifier("newAgent.folder.\(project.name)")
                    FolderRow.divider
                }
                NavigationLink(value: ChooseFolderRoute()) { FolderRow(name: "Choose another folder…", isPlain: true, isOff: !isUsable, leadsOn: isUsable) }
                    .accessibilityIdentifier("newAgent.chooseFolder")
            }
            Text(folders.isEmpty
                 ? "Any folder inside your project roots."
                 : "Folders under your project roots that have no space yet. Picking one makes a space there.")
                .font(.footnote)
                .foregroundStyle(Theme.muted)
                .fixedSize(horizontal: false, vertical: true)
        }
        .buttonStyle(UndimmedButtonStyle())
        .disabled(!isUsable)
    }

    private func spaceDetail(_ view: SpacesView, _ project: NewAgentOptions.Project) -> String {
        guard let space = view.spaces.first(where: { $0.id == project.space }) else { return "" }
        var parts: [String] = []
        if let branch = space.branch, !branch.isEmpty { parts.append(branch) }
        let names = space.agents.map(\.name)
        parts.append(names.isEmpty ? "No agents" : names.joined(separator: ", "))
        return parts.joined(separator: " · ")
    }

    private func fetch() async {
        guard let asked = computer, let target = model.fleet.model(asked) else { return }
        load = .loading
        do {
            let view = try await target.request(as: DaemonClient.self) { try await $0.spaces() }
            guard asked == computer, !Task.isCancelled else { return }
            load = .loaded(view)
        } catch {
            guard asked == computer, !Task.isCancelled else { return }
            load = .failed(model.requestFailure(error, for: asked))
        }
    }
}

/// Step 2: which agent, the worktree, the first prompt, and Start; then
/// the starting and failure states.
private struct NewAgentKindStep: View {
    let project: NewAgentOptions.Project
    let spaces: SpacesView
    let computer: String
    /// The first prompt, kept until it is sent (`AgentDrafts`).
    let draft: PromptDraft
    /// Started: the new pane to open (nil in the demo or without one), and the turn of the sheet
    /// (`PresentationCoordinator`) that started it.
    let started: (String?, Int) -> Void

    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.dynamicTypeSize) private var textSize
    @AppStorage("newAgent.lastKind") private var lastKind = "claude"
    @State private var kind = ""
    @State private var modelChoice = AgentModelChoice()
    /// "" for what is set on the computer; each sheet and each kind start there.
    @State private var effort = ""
    /// What is left of the subscription, by kind, once it is known.
    @State private var usage: [String: PlanUsage] = [:]
    @State private var inWorktree = false
    @State private var branch = ""
    /// Files of the first prompt are on their way.
    @State private var attaching = false
    @State private var phase: Phase = .editing
    /// The sheet's dedup key, and the idempotency key of this start: kept
    /// across Start again only after no reply came (a timeout).
    @State private var sheetID = UUID().uuidString
    @State private var attempt: (choices: String, key: String)?

    private enum Phase: Equatable {
        case editing
        case starting
        case started(String)
        case failed(AgentStartError?, String)
    }

    private var computerName: String { model.fleet.model(computer)?.name ?? "this computer" }
    private var note: StartComputers.Note? { model.startComputers(.agent).note(for: computer, goesBack: true) }
    private var isUsable: Bool { model.startComputers(.agent).computer(computer).map { $0.reason == nil } ?? false }
    private var prompt: String { draft.text }
    private var options: NewAgentOptions { NewAgentOptions(spaces: spaces) }
    private var kindName: String { options.kindName(kind) }
    private var space: SpacesView.Space? { spaces.spaces.first { $0.id == project.space } }
    private var worktreePossible: Bool { options.worktreePossible(project) }
    private var listedModels: [String] { spaces.kinds.first { $0.kind == kind }?.models ?? [] }
    /// None from a daemon that takes no effort.
    private var listedEfforts: [String] { spaces.kinds.first { $0.kind == kind }?.efforts ?? [] }
    /// The model to send; nil on a daemon that takes none.
    private var pickedModel: String? { model.offers(AgentAction.modelFeature, on: computer) ? modelChoice.model : nil }

    private var canStart: Bool {
        guard isUsable, !kind.isEmpty, !attaching, phase == .editing || isFailure else { return false }
        guard AgentAction.validModel(pickedModel ?? "") else { return false }
        return !inWorktree || AgentAction.validBranch(branch)
    }

    /// It is being started here: nothing can be chosen for a second one until the answer.
    private var isBusy: Bool {
        switch phase {
        case .starting, .started: true
        case .editing, .failed: false
        }
    }

    private var isFailure: Bool {
        if case .failed = phase { return true }
        return false
    }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 20) {
                VStack(alignment: .leading, spacing: 8) {
                    ComputerLine(computerName)
                    SheetLabel("Which agent", step: "Step 2 of 2")
                    LazyVGrid(columns: [GridItem(.adaptive(minimum: textSize.isAccessibilitySize ? 260 : 140), spacing: 8)], spacing: 8) {
                        ForEach(spaces.kinds, id: \.kind) { k in
                            kindTile(k)
                        }
                    }
                    hint("Installed on \(computerName).")
                    if let line = usage[kind]?.line(model: pickedModel ?? "", now: Date()) {
                        hint(line).accessibilityIdentifier("newAgent.usage")
                    }
                }
                worktreeSection
                if model.offers(AgentAction.modelFeature, on: computer) || !listedEfforts.isEmpty { modelSection }
                promptSection
                phaseSection
                if textSize.isAccessibilitySize { startArea }
            }
            .padding(.horizontal, 20)
            .padding(.vertical, 16)
            .frame(maxWidth: 660, alignment: .leading)
            .frame(maxWidth: .infinity)
        }
        .scrollDismissesKeyboard(.interactively)
        // The largest text leaves no room for a foot: the button is then the end of the page.
        .safeAreaInset(edge: .bottom, spacing: 0) { if !textSize.isAccessibilitySize { SheetFoot { startArea } } }
        .sheetPaper()
        .navigationTitle(project.name)
        .computerUnderTitle(computerName)
        .navigationBarTitleDisplayMode(.inline)
        .navigationBarBackButtonHidden(isBusy)
        .toolbar {
            if isBusy {
                ToolbarItem(placement: .cancellationAction) {
                    // It starts all the same, and is in the list then.
                    Button("Close") { model.presentation.dismiss(.newAgent) }.tint(Theme.primaryText).accessibilityIdentifier("newAgent.close")
                }
            }
        }
        .onAppear {
            if kind.isEmpty {
                kind = spaces.kinds.contains { $0.kind == lastKind } ? lastKind : spaces.kinds.first?.kind ?? ""
            }
        }
        // Nothing waits for it, and a failure only means no line.
        .task(id: kind) {
            let asked = kind
            guard asked == "claude" || asked == "codex", usage[asked] == nil, model.offers(AgentAction.usageFeature, on: computer) else { return }
            let got = try? await model.fleet.model(computer)?.request(as: DaemonClient.self) { try await $0.planUsage(kind: asked) }
            usage[asked] = got
        }
        .onChange(of: kind) { _, kind in
            let last = UserDefaults.standard.string(forKey: AgentAction.lastModelKey(kind)) ?? ""
            modelChoice = AgentModelChoice(last: last, listed: listedModels)
            effort = ""
        }
        .onChange(of: prompt) { _, text in
            if inWorktree, branch.isEmpty { branch = AgentAction.suggestedBranch(from: text) }
        }
        .onChange(of: inWorktree) { _, on in
            if on, branch.isEmpty { branch = AgentAction.suggestedBranch(from: prompt) }
        }
    }

    private var attachButton: some View {
        let draft = draft
        return AttachButton(
            upload: { data, fileName, type in
                try await model.uploadAttachment(computer: computer, paneID: nil, data: data, fileName: fileName, mimeType: type)
            },
            onAttached: { reply in draft.attach(reply.path, on: computer) },
            onBusy: { attaching = $0 },
            identifier: "newAgent.attach", color: Theme.muted, side: 44
        )
        .disabled(phase == .starting)
    }

    private func hint(_ text: String, isWrong: Bool = false) -> some View {
        Text(text).font(.footnote).foregroundStyle(isWrong ? Theme.danger : Theme.muted).fixedSize(horizontal: false, vertical: true)
    }

    private var divider: some View { Rectangle().fill(Theme.line).frame(height: 1).padding(.leading, 14) }

    private func typed(_ prompt: String, _ text: Binding<String>, id: String) -> some View {
        TextField("", text: text, prompt: Text(prompt).foregroundStyle(Theme.muted))
            .textInputAutocapitalization(.never)
            .autocorrectionDisabled()
            .font(.body.monospaced())
            .padding(.horizontal, 14)
            .frame(minHeight: 50)
            .accessibilityLabel(prompt)
            .accessibilityIdentifier(id)
    }

    @ViewBuilder private var worktreeSection: some View {
        if worktreePossible {
            VStack(alignment: .leading, spacing: 8) {
                SheetCard {
                    Toggle(isOn: $inWorktree) {
                        VStack(alignment: .leading, spacing: 2) {
                            Text("New worktree").foregroundStyle(Theme.ink)
                            Text("Its own branch and folder").font(.footnote).foregroundStyle(Theme.muted)
                        }
                    }
                    .padding(.horizontal, 14)
                    .padding(.vertical, 8)
                    .frame(minHeight: 56)
                    .accessibilityIdentifier("newAgent.worktree")
                    if inWorktree {
                        divider
                        typed("Branch, like fix-login", $branch, id: "newAgent.branch")
                    }
                }
                if inWorktree, !branch.isEmpty, !AgentAction.validBranch(branch) {
                    hint("Use letters, digits and . _ / - only.", isWrong: true)
                } else if case let .failed(error, _) = phase, error?.reason == .branchExists {
                    hint("That branch is checked out elsewhere. Pick another name.", isWrong: true)
                } else if let worktreeHint {
                    hint(worktreeHint)
                }
            }
        } else if project.git == false {
            Label("\(project.name) isn't a git repository, so the agent works in the folder itself.", systemImage: "info.circle")
                .font(.footnote)
                .foregroundStyle(Theme.muted)
                .accessibilityIdentifier("newAgent.notGit")
        }
    }

    private var modelSection: some View {
        VStack(alignment: .leading, spacing: 8) {
            SheetCard {
                if model.offers(AgentAction.modelFeature, on: computer) {
                    ChoiceRow(title: "Model", options: ChoiceRow.list(listedModels, last: .init(value: AgentModelChoice.typing, name: "Another name")),
                              chosen: $modelChoice.selection, identifier: "newAgent.model")
                    if modelChoice.selection == AgentModelChoice.typing {
                        divider
                        typed("Model name", $modelChoice.typed, id: "newAgent.modelName")
                    }
                    if !listedEfforts.isEmpty { divider }
                }
                if !listedEfforts.isEmpty {
                    ChoiceRow(title: "Effort", options: ChoiceRow.list(listedEfforts), chosen: $effort, identifier: "newAgent.effort")
                }
            }
            if !AgentAction.validModel(modelChoice.model) { hint("Use letters, digits and . _ : / - only.", isWrong: true) }
            if !listedEfforts.isEmpty { hint("Effort is how hard the model thinks.") }
        }
    }

    private var promptSection: some View {
        VStack(alignment: .leading, spacing: 8) {
            SheetLabel("First prompt", aside: "(optional)")
            SheetCard {
                TextField("", text: Bindable(draft).text, prompt: Text("Sent once the agent is ready.").foregroundStyle(Theme.muted), axis: .vertical)
                    .lineLimit(2 ... 8)
                    .padding(14)
                    .accessibilityLabel("First prompt, optional")
                    .accessibilityIdentifier("newAgent.prompt")
                // Its symbol stands under the words, its touch area around it.
                if model.offers(AgentAction.attachFeature, on: computer) { attachButton.padding(.leading, 5).padding(.bottom, 4) }
            }
        }
    }

    /// "auth-fix and payments already work in webapp. A worktree keeps
    /// their changes apart."
    private var worktreeHint: String? {
        guard let names = space?.agents.map(\.name), !names.isEmpty else { return nil }
        let who = names.count == 1 ? "\(names[0]) already works" : "\(names.dropLast().joined(separator: ", ")) and \(names.last!) already work"
        return "\(who) in \(project.name). A worktree keeps their changes apart."
    }

    private func kindTile(_ k: SpacesView.Kind) -> some View {
        let selected = k.kind == kind
        return Button {
            kind = k.kind
        } label: {
            HStack(spacing: 10) {
                Text(String(k.name.prefix(1)))
                    .font(.headline.weight(.bold))
                    .fontDesign(.rounded)
                    .dynamicTypeSize(...DynamicTypeSize.xxxLarge)
                    .foregroundStyle(selected ? Theme.onAccent : Theme.ink)
                    .frame(width: 32, height: 32)
                    .background(Circle().fill(selected ? Color.accentColor : Theme.fill))
                Text(k.name)
                    .font(.body.weight(selected ? .semibold : .regular))
                    .foregroundStyle(Theme.ink)
                    .lineLimit(textSize.isAccessibilitySize ? nil : 1)
                    .minimumScaleFactor(textSize.isAccessibilitySize ? 1 : 0.8)
                    .multilineTextAlignment(.leading)
                Spacer(minLength: 0)
            }
            .padding(10)
            .frame(maxWidth: .infinity, minHeight: 52)
            .background(RoundedRectangle(cornerRadius: 12, style: .continuous).fill(Theme.card))
            .overlay(RoundedRectangle(cornerRadius: 12, style: .continuous).strokeBorder(selected ? Theme.ink : Theme.line, lineWidth: selected ? 1.5 : 1))
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityAddTraits(selected ? .isSelected : [])
        .accessibilityIdentifier("newAgent.kind.\(k.kind)")
    }

    @ViewBuilder
    private var phaseSection: some View {
        switch phase {
        case .editing:
            EmptyView()
        case .starting:
            VStack(alignment: .leading, spacing: 8) {
                HStack(spacing: 12) {
                    ProgressView()
                    Text("Starting \(kindName) in \(project.name)…").foregroundStyle(Theme.ink)
                }
                .accessibilityElement(children: .combine)
                .accessibilityIdentifier("newAgent.starting")
                hint("Its window opens when it's ready.")
            }
        case let .started(line):
            Label(line, systemImage: "checkmark.circle")
                .foregroundStyle(Theme.done)
                .accessibilityIdentifier("newAgent.started")
        case let .failed(error, message):
            SheetCard {
                VStack(alignment: .leading, spacing: 6) {
                    Label(error?.title(kind: kindName, place: project.name) ?? "\(kindName) didn't start", systemImage: "exclamationmark.triangle.fill")
                        .font(.body.weight(.semibold))
                        .foregroundStyle(Theme.blockedText)
                    Text(error?.fix ?? message)
                        .font(.footnote)
                        .foregroundStyle(Theme.muted)
                    if let error, !error.message.isEmpty {
                        Text(error.message)
                            .font(.footnote.monospaced())
                            .foregroundStyle(Theme.muted)
                    }
                }
                .padding(14)
                .accessibilityElement(children: .combine)
                .accessibilityIdentifier("newAgent.error")
                if let pane = error?.paneID {
                    ProjectTextButton("Open the pane") { started(pane, model.presentation.turn) }
                        .padding(.horizontal, 14)
                        .padding(.bottom, 6)
                        .accessibilityIdentifier("newAgent.openPane")
                }
            }
        }
    }

    @ViewBuilder private var startArea: some View {
        if let note, phase != .starting { TroubleNote(note).accessibilityIdentifier("newAgent.computerGone") }
        startButton
    }

    private var startButton: some View {
        Button(action: start) {
            HStack(spacing: 8) {
                if phase == .starting { ProgressView().tint(Theme.onAccent) }
                Text(phase == .starting ? "Starting…" : (isFailure ? "Try again" : "Start \(kindName)"))
            }
        }
        .buttonStyle(StartButtonStyle(isBusy: phase == .starting))
        .disabled(!canStart)
        // A hardware keyboard: ⌘↩ starts.
        .keyboardShortcut(.return, modifiers: .command)
        .accessibilityIdentifier("newAgent.start")
    }

    private func start() {
        guard canStart else { return }
        // Keyboard down, so the starting line and any failure show.
        UIApplication.shared.sendAction(#selector(UIResponder.resignFirstResponder), to: nil, from: nil, for: nil)
        phase = .starting
        lastKind = kind
        let text = prompt.trimmingCharacters(in: .whitespacesAndNewlines)
        let worktree = inWorktree ? branch : nil
        let picked = pickedModel
        let pickedEffort = effort
        if let picked { UserDefaults.standard.set(picked, forKey: AgentAction.lastModelKey(kind)) }
        // The same choices again after no reply keep the key; any change
        // is a new start.
        let choices = [kind, project.path, worktree ?? "", text, picked ?? "", pickedEffort].joined(separator: "\u{1F}")
        if attempt?.choices != choices { attempt = (choices, UUID().uuidString) }
        let attemptKey = attempt?.key
        let draft = draft
        let turn = model.presentation.turn
        draft.sending(text)
        Task {
            do {
                // One sheet starts one agent at a time; Start again after a
                // timeout keeps the key, so the daemon does not start a
                // second one if the first did start.
                let reply = try await model.action({ ActionRunner.Key.newAgent($0, sheetID) }, .newAgent, idempotencyKey: attemptKey,
                                                   computer: computer) {
                    try await $0.newAgent(kind: kind, project: project, worktree: worktree, text: text, model: picked, effort: pickedEffort)
                }
                attempt = nil
                draft.finished(text, arrived: true)
                model.starts.started(.agent, on: computer, folder: project.path)
                phase = .started(reply.spoken ?? "Started.")
                Haptics.answered()
                try? await Task.sleep(for: .milliseconds(reply.paneID?.isEmpty == false ? 300 : 1400))
                started(reply.paneID?.isEmpty == false ? reply.paneID : nil, turn)
            } catch let error as AgentStartError {
                draft.finished(text, arrived: false)
                attempt = nil
                phase = .failed(error, error.message)
                Haptics.answerFailed()
            } catch {
                // A reply (even a refusal) is final: a new start gets a new
                // key. No reply keeps it.
                draft.finished(text, arrived: false)
                if !ActionRunner.isTransport(error) { attempt = nil }
                phase = .failed(nil, model.requestFailure(error, for: computer).message)
                Haptics.answerFailed()
            }
        }
    }
}
