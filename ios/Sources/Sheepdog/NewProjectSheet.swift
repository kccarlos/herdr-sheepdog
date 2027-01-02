import SheepdogKit
import SwiftUI

/// New project: a name, what to work on, and where. Only the folder is needed: without words nothing starts
/// yet, and the project's page takes the first message. A refusal stands at the field that caused it, with
/// the way out; what was written stays.
struct NewProjectSheet: View {
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.dismiss) private var dismiss
    @Environment(\.dynamicTypeSize) private var textSize

    private enum Page: Hashable { case folders, browse }
    private enum Field { case name, goal }

    @State private var path = NavigationPath()
    @State private var computerID: String?
    @State private var wasOpened = false
    /// The words: of the computer the sheet opened on, also when another one is chosen. Only an empty
    /// field shows what was left unsent for the other one.
    @State private var draft: PromptDraft?
    @State private var name = ""
    @State private var folder: ProjectFolders.Folder?
    /// The owner chose it: no guess replaces it.
    @State private var isPicked = false
    /// The computer on which a folder was chosen before.
    @State private var folderWasOn: String?
    /// The name of the last guess: a new name is looked up when typing pauses.
    @State private var guessedFor: String?
    @State private var spaces: SpacesView?
    @State private var spacesFailure: String?
    @State private var kind = "claude"
    @State private var modelName = ""
    @State private var effort = ""
    @State private var changes = false
    @State private var starting = false
    @State private var refusal: ProjectRefusal?
    @State private var failure: String?
    /// One key for the same choices: a start that got no answer does not start a second lead.
    @State private var attempt: (what: String, key: String)?
    @FocusState private var focus: Field?

    private var computer: ComputerModel? { computerID.flatMap { model.fleet.model($0) } }
    private var isUsable: Bool { model.startComputers(.project).computer(computerID).map { $0.reason == nil } ?? false }
    private var goal: String { draft?.text ?? "" }
    private var hasGoal: Bool { goal.trimmedOrNil != nil }
    private var goalIsTooLong: Bool { goal.count > Projects.goalLimit }
    /// An older Sheepdog starts a project only with a goal. Nil until it is known.
    private var goalIsOptional: Bool? {
        computerID.flatMap { model.startFacts($0).features == nil ? nil : model.offers(Projects.optionalGoalFeature, on: $0) }
    }
    private var kinds: [SpacesView.Kind] { spaces?.kinds.filter { ["claude", "codex"].contains($0.kind) } ?? [] }
    private var canStart: Bool { isUsable && folder != nil && !starting && !goalIsTooLong && (hasGoal || goalIsOptional == true) }

    /// Once the computer said what is in use.
    private var folders: ProjectFolders? {
        guard let spaces, let computer, computer.projects.isOffered else { return nil }
        return ProjectFolders(spaces: spaces, projects: computer.projects.heads, factory: computer.factoryHeads)
    }

    var body: some View {
        let reading = Reading(computer: computerID, isUsable: isUsable)
        return NavigationStack(path: $path) {
            ScrollView {
                VStack(alignment: .leading, spacing: 20) {
                    // Between two buttons there is no room for it.
                    if textSize.isAccessibilitySize {
                        Text("New project").font(.title2.weight(.bold)).fontDesign(.rounded).accessibilityAddTraits(.isHeader)
                    }
                    VStack(alignment: .leading, spacing: 8) {
                        SheetLabel("Name").accessibilityHidden(true)
                        nameField
                    }
                    VStack(alignment: .leading, spacing: 8) {
                        SheetLabel("What do you want to work on?", aside: goalIsOptional == false ? nil : "(optional)").accessibilityHidden(true)
                        if let draft { goalField(draft) }
                        if goalIsTooLong { problem("This is too long by \(goal.count - Projects.goalLimit) characters.") }
                        if goalIsOptional == false, let computer {
                            hint("Needed on \(computer.name) until its Sheepdog is updated.").accessibilityIdentifier("newProject.goalNeeded")
                        }
                    }
                    VStack(alignment: .leading, spacing: 8) {
                        SheetLabel("Where")
                        StartComputerRow(sheet: .project, chosen: $computerID, isLocked: starting)
                        if computerID != nil { folderRow }
                        if let refusal, refusal.isAboutFolder { folderRefusal(refusal) }
                        if let folderWasOn, folder == nil, folders != nil {
                            hint("The folder was on \(folderWasOn). Choose one here.").accessibilityIdentifier("newProject.folderWas")
                        }
                    }
                    VStack(alignment: .leading, spacing: 8) {
                        agentRow
                        if let refusal, refusal.code == "not_kind" { problem(refusal.sentence) }
                        if changes { choices }
                        if let failure { problem(failure).accessibilityIdentifier("newProject.error") }
                        hint(whatStarts).padding(.top, 4).accessibilityIdentifier("newProject.hint")
                    }
                }
                .disabled(starting)
                .padding(.horizontal, 20)
                .padding(.vertical, 16)
                .frame(maxWidth: 660, alignment: .leading)
                .frame(maxWidth: .infinity)
            }
            .scrollDismissesKeyboard(.interactively)
            .sheetPaper()
            .navigationTitle(textSize.isAccessibilitySize ? "" : "New project")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { dismiss() }.accessibilityIdentifier("newProject.cancel")
                }
                // In the bar: always over the keyboard.
                ToolbarItem(placement: .confirmationAction) {
                    Button(starting ? (hasGoal ? "Starting…" : "Creating…") : hasGoal ? "Start" : "Create", action: start)
                        .fontWeight(.semibold)
                        .disabled(!canStart)
                        .accessibilityLabel(hasGoal ? "Start project" : "Create project")
                        .accessibilityHint(missing)
                        .accessibilityIdentifier("newProject.start")
                }
            }
            .navigationDestination(for: Page.self) { page in
                switch page {
                case .folders:
                    ProjectFolderPage(
                        folders: folders, computerName: computer?.name ?? "", failure: spacesFailure,
                        choose: { pick($0) },
                        browse: { path.append(Page.browse) },
                        tryAgain: { Task { await readSpaces() } }
                    )
                case .browse:
                    FolderPickerView(purpose: .project, computerID: computerID) { pick(ProjectFolders.Folder(path: $0.path, use: .free)) }
                }
            }
        }
        .tint(Theme.primaryText)
        // A drag down that puts the keyboard away must not close the sheet.
        .interactiveDismissDisabled(starting || hasGoal || name.trimmedOrNil != nil)
        .onAppear {
            guard !wasOpened else { return }
            wasOpened = true
            computerID = model.firstComputer(.project)
            draft = model.agentDrafts.newProject(computer: computerID ?? model.currentComputerID)
            focus = .name
        }
        .onChange(of: computerID) { old, new in if let old, old != new { leave(old) } }
        .task(id: reading) { if reading.isUsable { await readSpaces() } }
        .task(id: Guess(name: name, folders: folders)) { await guess() }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("newProject.sheet")
    }

    private var missing: String {
        if !isUsable { return "" }
        return folder == nil ? "Choose a folder first" : !hasGoal && goalIsOptional == false ? "Write what you want to work on first" : ""
    }

    /// The last line: what the button does.
    private var whatStarts: String {
        guard hasGoal || goalIsOptional == false else {
            return "No agent starts yet. Your first message starts one\(folder.map { " in \($0.name)" } ?? "")."
        }
        return "Up to 3 agents, called threads, work side by side on your own \(ProjectHead.program(kind)) subscription. Anything that needs a permission still asks you."
    }

    // MARK: - What

    private var nameField: some View {
        let isFocused = focus == .name
        return TextField("", text: $name, prompt: Text(folder?.name ?? "The folder's name").foregroundStyle(Theme.muted))
            .font(.body)
            .focused($focus, equals: .name)
            .submitLabel(.next)
            .onSubmit { focus = .goal }
            .onChange(of: name) {
                // As the computer counts them.
                while name.unicodeScalars.count > Projects.nameLimit { name.removeLast() }
            }
            .padding(.horizontal, 14)
            .frame(minHeight: 50)
            .modifier(FieldFrame(isFocused: isFocused, isWrong: false))
            .accessibilityLabel("Name")
            .accessibilityIdentifier("newProject.name")
    }

    private func goalField(_ draft: PromptDraft) -> some View {
        TextField("", text: Bindable(draft).text, prompt: Text("For example: Move the garden site to the new theme and check every page.").foregroundStyle(Theme.muted), axis: .vertical)
            .font(.body)
            // It shrinks with the keyboard up, so that "Where" stays in view.
            .lineLimit((textSize.isAccessibilitySize && goal.isEmpty ? 6 : 2) ... (focus == nil || textSize.isAccessibilitySize ? 10 : 4))
            .focused($focus, equals: .goal)
            .padding(14)
            .modifier(FieldFrame(isFocused: focus == .goal, isWrong: goalIsTooLong))
            .accessibilityLabel("What do you want to work on?")
            .accessibilityIdentifier("newProject.goal")
    }

    private struct FieldFrame: ViewModifier {
        let isFocused: Bool
        let isWrong: Bool

        func body(content: Content) -> some View {
            let shape = RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous)
            content.background(shape.fill(Theme.pillFill)).overlay(shape.strokeBorder(isWrong ? Theme.danger : isFocused ? Theme.ink : Theme.line))
        }
    }

    private func problem(_ text: String) -> some View {
        Text(text).font(.subheadline).foregroundStyle(Theme.danger).fixedSize(horizontal: false, vertical: true)
    }

    private func hint(_ text: String) -> some View {
        Text(text).font(.footnote).foregroundStyle(Theme.muted).fixedSize(horizontal: false, vertical: true)
    }

    // MARK: - Where

    private var folderRow: some View {
        Button {
            focus = nil
            path.append(Page.folders)
        } label: {
            PlaceRow(symbol: "folder", title: folder?.name ?? "Choose a folder", detail: folder?.display ?? "", chevron: isUsable ? "chevron.right" : nil,
                     isWrong: refusal?.isAboutFolder == true, isOff: !isUsable)
        }
        .buttonStyle(UndimmedButtonStyle())
        .disabled(!isUsable)
        .accessibilityLabel(folder.map { "Folder \($0.name), \($0.display)" } ?? "Choose a folder")
        .accessibilityIdentifier("newProject.folder")
    }

    private func pick(_ chosen: ProjectFolders.Folder) {
        folder = chosen
        isPicked = true
        forget()
        path = NavigationPath()
    }

    /// Another computer was chosen, or the one of before is not paired any more. The words stay; what
    /// belonged to that computer goes.
    private func leave(_ old: String) {
        if folder != nil { folderWasOn = model.fleet.model(old)?.name ?? "another computer" }
        folder = nil
        isPicked = false
        guessedFor = nil
        spaces = nil
        spacesFailure = nil
        modelName = ""
        effort = ""
        forget()
        path = NavigationPath()
        if let computerID, !hasGoal { draft = model.agentDrafts.newProject(computer: computerID) }
    }

    private struct Reading: Equatable { var computer: String?, isUsable: Bool }

    /// Its folders and programs. Without an answer the sheet still works: with Claude Code and its own settings.
    private func readSpaces() async {
        guard let computer else { return }
        spacesFailure = nil
        do {
            let read = try await computer.request(as: DaemonClient.self) { try await $0.spaces() }
            guard !Task.isCancelled, computer.id == computerID else { return }
            spaces = read
            if !kinds.isEmpty, !kinds.contains(where: { $0.kind == kind }) { kind = kinds[0].kind }
        } catch {
            guard !Task.isCancelled, computer.id == computerID else { return }
            spacesFailure = model.requestFailure(error, for: computer.id).message
        }
    }

    private struct Guess: Equatable { var name: String, folders: ProjectFolders? }

    /// A free folder for the owner, until they choose one.
    private func guess() async {
        guard !isPicked, !starting, let folders, let computerID else { return }
        if let guessedFor, guessedFor != name {
            try? await Task.sleep(for: .milliseconds(600))
            guard !Task.isCancelled else { return }
        }
        guessedFor = name
        let next = folders.guess(name: name, recent: model.starts.folders(on: computerID))
        if next != folder {
            folder = next
            forget()
        }
    }

    /// Why this folder cannot be used, and the way out.
    private func folderRefusal(_ refusal: ProjectRefusal) -> some View {
        // The project that has it: one tap away.
        let owner = refusal.code == "folder_taken" ? computer?.projects.heads.first { $0.folder == folder?.path } : nil
        return HStack(alignment: .firstTextBaseline, spacing: 10) {
            ProjectSignView(sign: .failed).alignmentGuide(.firstTextBaseline) { $0[.bottom] - 3 }
            VStack(alignment: .leading, spacing: 2) {
                Text(refusal.message).font(.subheadline.weight(.semibold)).foregroundStyle(Theme.ink)
                Text(refusal.code == "folder_taken" ? "Two leads in one folder would undo each other's work." : refusal.fix ?? "Choose another folder.")
                    .font(.subheadline).foregroundStyle(Theme.ink)
                if let owner, let computerID {
                    ProjectTextButton("Open \(owner.name)") {
                        model.presentation.dismiss(then: .openWindow(.project(ProjectRoute(computerID: computerID, id: owner.id))))
                    }
                    .accessibilityIdentifier("newProject.openOther")
                }
            }
            .fixedSize(horizontal: false, vertical: true)
        }
        .padding(.horizontal, 4)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("newProject.error")
    }

    // MARK: - Who

    private var agentRow: some View {
        HStack(spacing: 8) {
            Text(ProjectHead.program(kind)).font(.subheadline).foregroundStyle(Theme.ink).accessibilityIdentifier("newProject.agent")
            Spacer(minLength: 8)
            ProjectTextButton(changes ? "Done" : "Change") {
                focus = nil
                changes.toggle()
            }
            .accessibilityLabel(changes ? "Done" : "Change agent or model")
            .accessibilityIdentifier("newProject.change")
        }
    }

    private var choices: some View {
        let chosen = kinds.first { $0.kind == kind }
        return VStack(alignment: .leading, spacing: 0) {
            choice("Agent") {
                Picker("Agent", selection: $kind) {
                    if kinds.isEmpty { Text(ProjectHead.program(kind)).tag(kind) }
                    ForEach(kinds, id: \.kind) { Text($0.name).tag($0.kind) }
                }
            }
            if let models = chosen?.models, !models.isEmpty {
                choice("Model") {
                    Picker("Model", selection: $modelName) {
                        Text("Default").tag("")
                        ForEach(models, id: \.self) { Text($0).tag($0) }
                    }
                }
            }
            if let efforts = chosen?.efforts, !efforts.isEmpty {
                choice("Effort") {
                    Picker("Effort", selection: $effort) {
                        Text("As set on the computer").tag("")
                        ForEach(efforts, id: \.self) { Text($0).tag($0) }
                    }
                }
            }
        }
        .padding(.horizontal, 14)
        .background(Theme.pillFill, in: RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous))
        .overlay(RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous).strokeBorder(Theme.line))
        .onChange(of: kind) {
            modelName = ""
            effort = ""
            forget()
        }
    }

    private func choice<Control: View>(_ title: String, @ViewBuilder control: () -> Control) -> some View {
        HStack(spacing: 12) {
            Text(title).font(.body).foregroundStyle(Theme.ink)
            Spacer(minLength: 8)
            control().labelsHidden().tint(Theme.muted)
        }
        .frame(minHeight: 48)
    }

    // MARK: - Start

    private func forget() {
        refusal = nil
        failure = nil
    }

    private func start() {
        guard canStart, let computerID, let store = computer?.projects, let folder, let draft else { return }
        focus = nil
        forget()
        starting = true
        let text = goal.trimmedOrNil ?? ""
        let asked = ProjectStart(folder: folder.path, goal: text, name: name, kind: kind, model: modelName, effort: effort)
        let what = [computerID, asked.folder, asked.goal, asked.name, asked.kind, asked.model, asked.effort].joined(separator: "\u{1F}")
        if attempt?.what != what { attempt = (what, UUID().uuidString) }
        let key = attempt?.key ?? UUID().uuidString
        let turn = model.presentation.turn
        draft.sending(text)
        Task {
            do {
                let head = try await store.start(asked, key: key)
                draft.finished(text, arrived: true)
                model.starts.started(.project, on: computerID, folder: folder.path)
                Haptics.answered()
                model.presentation.finish(.newProject, turn: turn, then: .project(ProjectRoute(computerID: computerID, id: head.id)))
            } catch {
                draft.finished(text, arrived: false)
                // A refusal is an answer: the next start is a new one. No answer keeps the key.
                if !ActionRunner.isTransport(error) { attempt = nil }
                if let refused = error as? ProjectRefusal, refused.isAboutFolder || refused.code == "not_kind" { refusal = refused } else { failure = store.words(error) }
                Haptics.answerFailed()
                AccessibilityNotification.Announcement(store.words(error)).post()
            }
            starting = false
        }
    }
}
