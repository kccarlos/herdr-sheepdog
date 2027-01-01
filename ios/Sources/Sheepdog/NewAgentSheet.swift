import SheepdogKit
import SwiftUI

/// New agent, the herdr way (dev/design/0007-app-redesign.md 5.6), on
/// `GET /api/spaces`:
///
/// 1. **Where:** the open spaces with their agents, then New space (the
///    project folders with no space yet).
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
    /// One column for the row icons, growing with the text.
    @ScaledMetric(relativeTo: .body) private var iconWidth: CGFloat = 26
    @State private var path = NavigationPath()
    /// The computer whose spaces are listed: the first prompt and its files are for it.
    @State private var computer = ""

    /// "Choose another folder…": the folder picker, or a typed path on a
    /// daemon without it.
    private struct ChooseFolderRoute: Hashable {}

    var body: some View {
        NavigationStack(path: $path) {
            content
                .navigationTitle("New agent")
                .navigationBarTitleDisplayMode(.inline)
                .toolbar {
                    ToolbarItem(placement: .cancellationAction) {
                        Button("Cancel") { dismiss() }
                    }
                }
                .navigationDestination(for: NewAgentOptions.Project.self) { project in
                    if case let .loaded(view) = load {
                        NewAgentKindStep(project: project, spaces: view, computer: computer) { paneID in
                            // The sheet closes, then the agent's window
                            // opens (a push under a closing sheet is lost).
                            if let paneID {
                                model.presentation.dismiss(then: .openWindow(.newAgent(paneID)))
                            } else {
                                dismiss()
                            }
                        }
                    }
                }
                .navigationDestination(for: ChooseFolderRoute.self) { _ in
                    if case let .loaded(view) = load {
                        FolderPickerView(purpose: .agent, spacePaths: Set(view.spaces.map(\.path))) { listing in
                            path.append(NewAgentOptions.project(for: listing, in: view))
                        }
                    }
                }
        }
        .task { await fetch() }
    }

    @ViewBuilder private var content: some View {
        switch load {
        case .loading:
            ProgressView("Loading spaces…")
                .frame(maxWidth: .infinity, maxHeight: .infinity)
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
            .accessibilityIdentifier(failure.isSlow ? "newAgent.slow" : "newAgent.offline")
        case let .loaded(view) where view.kinds.isEmpty:
            ContentUnavailableView {
                Label("No agent found", systemImage: "questionmark.app.dashed")
            } description: {
                Text("No coding agent is installed on your computer. Install Claude Code or Codex there, then try again.")
            } actions: {
                Button("Try again") { Task { await fetch() } }
            }
            .needsAccessAbove(view.needsAccess) { Task { await fetch() } }
            .accessibilityIdentifier("newAgent.noKinds")
        case let .loaded(view) where view.spaces.isEmpty && view.folders.isEmpty:
            ContentUnavailableView {
                Label("No projects yet", systemImage: "folder")
            } description: {
                Text("Open a workspace in herdr, or list your code folders in supervisor.project_roots in sheepdog's config on your computer.")
            } actions: {
                NavigationLink("Choose a folder…", value: ChooseFolderRoute()).accessibilityIdentifier("newAgent.chooseFolder")
            }
            .needsAccessAbove(view.needsAccess) { Task { await fetch() } }
            .accessibilityIdentifier("newAgent.empty")
        case let .loaded(view):
            whereList(view)
        }
    }

    private func whereList(_ view: SpacesView) -> some View {
        let options = NewAgentOptions(spaces: view)
        let spaces = options.projects.filter(\.open)
        let folders = options.projects.filter { !$0.open }
        return List {
            if !view.needsAccess.isEmpty {
                Section {
                    NeedsAccessBanner(items: view.needsAccess) { Task { await fetch() } }
                        .listRowBackground(Color.clear)
                        .listRowInsets(EdgeInsets(top: 8, leading: 16, bottom: 8, trailing: 16))
                }
            }
            Section {
                Text("Step 1 of 2 · Where")
                    .font(.footnote.weight(.semibold))
                    .foregroundStyle(Theme.muted)
                    .listRowBackground(Color.clear)
                    .listRowInsets(EdgeInsets(top: 0, leading: 4, bottom: 0, trailing: 0))
            }
            if !spaces.isEmpty {
                Section("Spaces") {
                    ForEach(spaces) { project in
                        NavigationLink(value: project) {
                            placeRow(project, detail: spaceDetail(view, project))
                        }
                        .accessibilityIdentifier("newAgent.space.\(project.name)")
                    }
                }
            }
            Section {
                ForEach(folders) { project in
                    NavigationLink(value: project) {
                        placeRow(project, detail: (project.path as NSString).abbreviatingWithTildeInPath)
                    }
                    .accessibilityIdentifier("newAgent.folder.\(project.name)")
                }
                NavigationLink(value: ChooseFolderRoute()) {
                    HStack(alignment: .firstTextBaseline, spacing: 12) {
                        Image(systemName: "folder.badge.plus")
                            .foregroundStyle(Theme.muted)
                            .frame(width: 24)
                            .accessibilityHidden(true)
                        Text("Choose another folder…")
                            .font(.body)
                            .foregroundStyle(Theme.ink)
                    }
                    .frame(minHeight: 44)
                }
                .accessibilityIdentifier("newAgent.chooseFolder")
            } header: {
                Text("New space")
            } footer: {
                Text(folders.isEmpty
                     ? "Any folder inside your project roots."
                     : "Folders under your project roots that have no space yet. Picking one makes a space there.")
            }
        }
        .accessibilityIdentifier("newAgent.where")
    }

    private func placeRow(_ project: NewAgentOptions.Project, detail: String) -> some View {
        // The icon sits on the name's line at every text size, not in the
        // middle of a tall, wrapped row.
        HStack(alignment: .firstTextBaseline, spacing: 12) {
            Image(systemName: project.open ? "square.stack" : "folder")
                .font(.body)
                .foregroundStyle(Theme.muted)
                .frame(width: iconWidth)
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 2) {
                Text(project.name)
                    .font(.body.weight(.semibold))
                    .foregroundStyle(Theme.ink)
                if !detail.isEmpty {
                    Text(detail)
                        .font(.footnote)
                        .foregroundStyle(Theme.muted)
                        .lineLimit(2)
                }
            }
        }
        .frame(minHeight: 44)
        .accessibilityElement(children: .combine)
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
        load = .loading
        computer = model.currentComputerID
        do {
            let view = try await model.daemon { try await $0.spaces() }
            load = .loaded(view)
        } catch {
            load = .failed(model.requestFailure(error))
        }
    }
}

/// Step 2: which agent, the worktree, the first prompt, and Start; then
/// the starting and failure states.
private struct NewAgentKindStep: View {
    let project: NewAgentOptions.Project
    let spaces: SpacesView
    let computer: String
    /// Started: the new pane to open (nil in the demo or without one).
    let started: (String?) -> Void

    @EnvironmentObject private var model: SessionViewModel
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

    /// The first prompt, kept until it is sent (`AgentDrafts`).
    private var draft: PromptDraft { model.agentDrafts.newAgent(computer: computer) }
    private var prompt: String { draft.text }
    private var options: NewAgentOptions { NewAgentOptions(spaces: spaces) }
    private var kindName: String { options.kindName(kind) }
    private var space: SpacesView.Space? { spaces.spaces.first { $0.id == project.space } }
    private var worktreePossible: Bool { options.worktreePossible(project) }
    private var listedModels: [String] { spaces.kinds.first { $0.kind == kind }?.models ?? [] }
    /// None from a daemon that takes no effort.
    private var listedEfforts: [String] { spaces.kinds.first { $0.kind == kind }?.efforts ?? [] }
    /// The model to send; nil on a daemon that takes none.
    private var pickedModel: String? { model.agentModelAvailable ? modelChoice.model : nil }

    private var canStart: Bool {
        guard !kind.isEmpty, !attaching, phase == .editing || isFailure else { return false }
        guard AgentAction.validModel(pickedModel ?? "") else { return false }
        return !inWorktree || AgentAction.validBranch(branch)
    }

    private var isFailure: Bool {
        if case .failed = phase { return true }
        return false
    }

    var body: some View {
        Form {
            Section {
                Text("Step 2 of 2 · Which agent")
                    .font(.footnote.weight(.semibold))
                    .foregroundStyle(Theme.muted)
                    .listRowBackground(Color.clear)
                    .listRowInsets(EdgeInsets(top: 0, leading: 4, bottom: 0, trailing: 0))
            }
            Section {
                LazyVGrid(columns: [GridItem(.adaptive(minimum: 140), spacing: 8)], spacing: 8) {
                    ForEach(spaces.kinds, id: \.kind) { k in
                        kindTile(k)
                    }
                }
                .padding(.vertical, 4)
            } footer: {
                VStack(alignment: .leading, spacing: 4) {
                    Text("Installed on this computer.")
                    if let line = usage[kind]?.line(model: pickedModel ?? "", now: Date()) {
                        Text(line).accessibilityIdentifier("newAgent.usage")
                    }
                }
            }
            if worktreePossible {
                Section {
                    Toggle(isOn: $inWorktree) {
                        VStack(alignment: .leading, spacing: 2) {
                            Text("New worktree")
                            Text("Its own branch and folder")
                                .font(.footnote)
                                .foregroundStyle(Theme.muted)
                        }
                    }
                    .accessibilityIdentifier("newAgent.worktree")
                    if inWorktree {
                        TextField("Branch, like fix-login", text: $branch)
                            .textInputAutocapitalization(.never)
                            .autocorrectionDisabled()
                            .font(.body.monospaced())
                            .accessibilityIdentifier("newAgent.branch")
                    }
                } footer: {
                    if inWorktree, !branch.isEmpty, !AgentAction.validBranch(branch) {
                        Text("Use letters, digits and . _ / - only.").foregroundStyle(Theme.danger)
                    } else if case let .failed(error, _) = phase, error?.reason == .branchExists {
                        Text("That branch is checked out elsewhere. Pick another name.").foregroundStyle(Theme.danger)
                    } else if let hint = worktreeHint {
                        Text(hint)
                    }
                }
            } else if project.git == false {
                Section {
                    Label("\(project.name) isn't a git repository, so the agent works in the folder itself.", systemImage: "info.circle")
                        .font(.footnote)
                        .foregroundStyle(Theme.muted)
                        .accessibilityIdentifier("newAgent.notGit")
                }
            }
            if model.agentModelAvailable {
                modelSection
            }
            if !listedEfforts.isEmpty {
                Section {
                    Picker("Effort", selection: $effort) {
                        Text("As set on the computer").tag("")
                        ForEach(listedEfforts, id: \.self) { Text($0).tag($0) }
                    }
                    .accessibilityIdentifier("newAgent.effort")
                } footer: {
                    Text("How hard the model thinks.")
                }
            }
            Section {
                HStack(alignment: .bottom, spacing: 8) {
                    if model.newAgentAttachAvailable {
                        attachButton
                    }
                    TextField("Optional. Sent once the agent is ready.", text: Bindable(draft).text, axis: .vertical)
                        .lineLimit(3 ... 8)
                        .accessibilityIdentifier("newAgent.prompt")
                }
            } header: {
                Text("First prompt")
            }
            phaseSection
        }
        .navigationTitle(project.name)
        .navigationBarTitleDisplayMode(.inline)
        .safeAreaInset(edge: .bottom) { startButton }
        .onAppear {
            if kind.isEmpty {
                kind = spaces.kinds.contains { $0.kind == lastKind } ? lastKind : spaces.kinds.first?.kind ?? ""
            }
        }
        // Nothing waits for it, and a failure only means no line.
        .task(id: kind) {
            let asked = kind
            guard asked == "claude" || asked == "codex", usage[asked] == nil, model.planUsageAvailable else { return }
            let got = try? await model.daemon { try await $0.planUsage(kind: asked) }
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
            onAttached: { reply in draft.text = Attachments.inserting(reply.path, into: draft.text) },
            onBusy: { attaching = $0 },
            identifier: "newAgent.attach"
        )
        .buttonStyle(.borderless) // in a form's row, only the clip takes its tap
        .disabled(phase == .starting)
    }

    private var modelSection: some View {
        Section {
            Picker("Model", selection: $modelChoice.selection) {
                Text("Default").tag("")
                ForEach(listedModels, id: \.self) { Text($0).tag($0) }
                Text("Another name").tag(AgentModelChoice.typing)
            }
            .accessibilityIdentifier("newAgent.model")
            if modelChoice.selection == AgentModelChoice.typing {
                TextField("Model name", text: $modelChoice.typed)
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
                    .font(.body.monospaced())
                    .accessibilityIdentifier("newAgent.modelName")
            }
        } footer: {
            if !AgentAction.validModel(modelChoice.model) {
                Text("Use letters, digits and . _ : / - only.").foregroundStyle(Theme.danger)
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
                    .foregroundStyle(selected ? Theme.onAccent : Theme.ink)
                    .frame(width: 32, height: 32)
                    .background(Circle().fill(selected ? Color.accentColor : Theme.fill))
                Text(k.name)
                    .font(.body.weight(selected ? .semibold : .regular))
                    .foregroundStyle(Theme.ink)
                    .lineLimit(2)
                Spacer(minLength: 0)
                if selected {
                    Image(systemName: "checkmark")
                        .font(.footnote.weight(.bold))
                        .foregroundStyle(Theme.ink)
                }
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
            Section {
                HStack(spacing: 12) {
                    ProgressView()
                    Text("Starting \(kindName) in \(project.name)…")
                        .foregroundStyle(Theme.ink)
                }
                .frame(minHeight: 44)
                .accessibilityElement(children: .combine)
                .accessibilityIdentifier("newAgent.starting")
            } footer: {
                Text("Its window opens when it's ready.")
            }
        case let .started(line):
            Section {
                Label(line, systemImage: "checkmark.circle")
                    .foregroundStyle(Theme.done)
                    .accessibilityIdentifier("newAgent.started")
            }
        case let .failed(error, message):
            Section {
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
                .padding(.vertical, 4)
                .accessibilityElement(children: .combine)
                .accessibilityIdentifier("newAgent.error")
                if let pane = error?.paneID {
                    Button("Open the pane") { started(pane) }
                        .accessibilityIdentifier("newAgent.openPane")
                }
            }
        }
    }

    private var startButton: some View {
        Button(action: start) {
            HStack(spacing: 8) {
                if phase == .starting { ProgressView().tint(Theme.onAccent) }
                Text(phase == .starting ? "Starting…" : (isFailure ? "Try again" : "Start \(kindName)"))
                    .font(.body.weight(.semibold))
            }
            .foregroundStyle(Theme.onAccent)
            .frame(maxWidth: .infinity, minHeight: 50)
            .background(Capsule().fill(Color.accentColor.opacity(canStart || phase == .starting ? 1 : 0.4)))
        }
        .buttonStyle(.plain)
        .disabled(!canStart)
        // A hardware keyboard: ⌘↩ starts.
        .keyboardShortcut(.return, modifiers: .command)
        .padding(.horizontal, 16)
        .padding(.vertical, 8)
        .background(.bar)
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
                phase = .started(reply.spoken ?? "Started.")
                Haptics.answered()
                try? await Task.sleep(for: .milliseconds(reply.paneID?.isEmpty == false ? 300 : 1400))
                started(reply.paneID?.isEmpty == false ? reply.paneID : nil)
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
                phase = .failed(nil, model.requestFailure(error).message)
                Haptics.answerFailed()
            }
        }
    }
}
