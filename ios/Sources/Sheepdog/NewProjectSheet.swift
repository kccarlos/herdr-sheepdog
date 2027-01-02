import SheepdogKit
import SwiftUI

/// New project: a name, what to work on, and where. Only the folder is needed: without words nothing starts
/// yet, and the project's page takes the first message. A refusal stands at the field that caused it, with
/// the way out; what was written stays.
struct NewProjectSheet: View {
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.dismiss) private var dismiss
    @Environment(\.dynamicTypeSize) private var textSize

    private enum Page: Hashable { case folders, browse, places }
    private enum Field { case name, goal }

    @State private var path = NavigationPath()
    @State private var computerID: String?
    @State private var wasOpened = false
    /// The words: of the computer the sheet opened on, also when another one is chosen. Only an empty
    /// field shows what was left unsent for the other one.
    @State private var draft: PromptDraft?
    @State private var name = ""
    @State private var place = ProjectFolders.Choice()
    /// The new folder that the name would make, on a computer that can make one.
    @State private var offer = ProjectNewFolder.Offer.none
    /// The name of the start that was refused: its refusal stays while only the folder changes.
    @State private var refusedName: String?
    /// The computer on which a folder was chosen before.
    @State private var folderWasOn: String?
    @State private var spaces: SpacesView?
    @State private var spacesFailure: String?
    @State private var kind = "claude"
    @State private var modelName = ""
    @State private var effort = ""
    @State private var changes = false
    @State private var starting = false
    @State private var refusal: ProjectRefusal?
    @State private var failure: String?
    @FocusState private var focus: Field?

    private var computer: ComputerModel? { computerID.flatMap { model.fleet.model($0) } }
    private var isUsable: Bool { model.startComputers(.project).computer(computerID).map { $0.reason == nil } ?? false }
    private var folder: ProjectFolders.Folder? { place.folder }
    private var recent: [String] { computerID.map { model.starts.folders(on: $0) } ?? [] }
    private var goal: String { draft?.text ?? "" }
    private var hasGoal: Bool { goal.trimmedOrNil != nil }
    private var goalIsTooLong: Bool { goal.count > Projects.goalLimit }
    /// An older Sheepdog starts a project only with a goal. Nil until it is known.
    private var goalIsOptional: Bool? {
        computerID.flatMap { model.startFacts($0).features == nil ? nil : model.offers(Projects.optionalGoalFeature, on: $0) }
    }
    private var kinds: [SpacesView.Kind] { spaces?.kinds.filter { ["claude", "codex"].contains($0.kind) } ?? [] }
    /// The folder that is shown is the one it starts in, also right after the name was typed.
    private var canStart: Bool {
        isUsable && folder != nil && !starting && !goalIsTooLong && (hasGoal || goalIsOptional == true)
            && place.isSettled(name, in: folders, recent: recent, new: offer)
    }
    private var makesFolders: Bool { computerID.map { model.offers(Projects.newFolderFeature, on: $0) } ?? false }
    /// The row is about a new folder, which may not be known yet.
    private var isNewFolder: Bool { folder?.isNew ?? (place.wantsNew || offer.isOffered && place.needsNew(name, in: folders)) }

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
                        StartComputerRow(sheet: .project, chosen: $computerID, isLocked: starting)
                        if computerID != nil { folderRow }
                        if computerID != nil, isNewFolder { newFolderLine }
                        if let refusal, refusal.isAboutFolder { folderRefusal(refusal) }
                        if let folderWasOn, folder == nil, folders != nil, !isNewFolder {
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
                    Button(action: start) {
                        Text(starting ? (hasGoal ? "Starting…" : "Creating…") : hasGoal ? "Start" : "Create")
                            .fontWeight(.semibold)
                            .foregroundStyle(canStart ? Theme.primaryText : Theme.mutedOnFill)
                    }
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
                        new: offer, projectName: name,
                        choose: { pick($0) },
                        chooseNew: { pickNew(nil) },
                        choosePlace: { pickNew($0) },
                        browsePlaces: { path.append(Page.places) },
                        browse: { path.append(Page.browse) },
                        tryAgain: { Task { await readSpaces() } }
                    )
                case .browse:
                    FolderPickerView(purpose: .project, computerID: computerID) { pick(ProjectFolders.Folder(path: $0.path, use: .free)) }
                case .places:
                    FolderPickerView(purpose: .project, computerID: computerID) { pickNew(.init(path: $0.path, display: $0.display)) }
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
        .task(id: Guess(name: name, folders: folders, offer: offer, choice: place.wantsNew)) { await guess() }
        .task(id: [computerID ?? "", "\(isUsable && makesFolders)"]) { await readPlaces() }
        .task(id: question) { await askForFolder() }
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
            PlaceRow(symbol: isNewFolder ? "folder.badge.plus" : "folder", title: folder?.name ?? (isNewFolder ? "New folder" : "Choose a folder"),
                     detail: folder.map { $0.isNew ? "New folder" : $0.display } ?? "", chevron: isUsable ? "chevron.right" : nil,
                     isWrong: refusal?.isAboutFolder == true, isOff: !isUsable)
        }
        .buttonStyle(UndimmedButtonStyle())
        .disabled(!isUsable)
        .accessibilityLabel(folder.map { "\($0.isNew ? "New folder" : "Folder") \($0.name), \($0.display)" } ?? (isNewFolder ? "New folder" : "Choose a folder"))
        .accessibilityIdentifier("newProject.folder")
    }

    private func pick(_ chosen: ProjectFolders.Folder) {
        place.pick(chosen)
        forget()
        path = NavigationPath()
    }

    /// Before anything is made: the whole path, or what is missing.
    private var newFolderLine: some View {
        let wrong = folder == nil ? offer.folder?.problem(name) : nil
        return Group {
            if let wrong { problem(wrong) } else if let folder { hint(offer.folder?.isUsed(name) == true ? "Sheepdog uses the folder \(folder.display), which is empty." : "Sheepdog makes the folder \(folder.display).") } else {
                hint(name.trimmedOrNil == nil ? "Give the project a name. The folder gets the same." : "Looking for a place…")
            }
        }
        .padding(.horizontal, 4)
        .accessibilityIdentifier("newProject.newFolder")
    }

    /// "New folder", in the place that is chosen, or in another one.
    private func pickNew(_ place: ProjectNewFolder.Place?) {
        guard case var .ready(new) = offer else { return }
        if let place { new.choose(place) } else { new.forget() } // as it is now
        offer = .ready(new)
        self.place.pickNew()
        forget()
        path = NavigationPath()
        if name.trimmedOrNil == nil { focus = .name }
    }

    /// Another computer was chosen, or the one of before is not paired any more. The words stay; what
    /// belonged to that computer goes.
    private func leave(_ old: String) {
        if folder != nil { folderWasOn = model.fleet.model(old)?.name ?? "another computer" }
        place = ProjectFolders.Choice()
        offer = .none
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

    /// Where a new folder can go. Without an answer the sheet is as with an older Sheepdog.
    private func readPlaces() async {
        guard let computer, isUsable, makesFolders else { return }
        if case var .ready(new) = offer { // it was away: what it said may not hold any more
            new.forget()
            offer = .ready(new)
            return
        }
        offer = .reading
        let read = try? await computer.request(as: DaemonClient.self) { try await $0.newFolderSpot() }
        guard !Task.isCancelled, computer.id == computerID else { return }
        offer = read.map(ProjectNewFolder.Offer.init) ?? ProjectNewFolder.Offer.none
        // A start got no answer, here or before the sheet was left: its folder stays the one of its name.
        if let pending = model.starts.newFolder(on: computer.id) { wait(for: pending) }
    }

    private func wait(for pending: ProjectNewFolder.Pending?) {
        guard case var .ready(new) = offer else { return }
        new.wait(for: pending)
        offer = .ready(new)
    }

    /// What the computer has to be asked now; nil when it was, or when the name leads to another folder.
    private var question: ProjectNewFolder.Ask? {
        guard isUsable, let new = offer.folder, !new.isAnswered(name), place.needsNew(name, in: folders) else { return nil }
        return new.ask(name)
    }

    private func askForFolder() async {
        guard let ask = question, let computer else { return }
        try? await Task.sleep(for: .milliseconds(250)) // until typing pauses
        guard !Task.isCancelled else { return }
        let answer: Result<NewFolderSpot, Error>
        do {
            answer = .success(try await computer.request(as: DaemonClient.self) { try await $0.newFolderSpot(ask) })
        } catch {
            answer = .failure(error)
        }
        guard !Task.isCancelled, computer.id == computerID, case var .ready(new) = offer else { return }
        switch answer {
        case let .success(spot): new.take(spot, for: ask)
        case let .failure(error as FolderFailure): new.fail(ProjectNewFolder.words(error, computer: computer.name), for: ask)
        case let .failure(error): new.fail(model.requestFailure(error, for: computer.id).message, for: ask)
        }
        offer = .ready(new)
    }

    private struct Guess: Equatable { var name: String, folders: ProjectFolders?, offer: ProjectNewFolder.Offer, choice: Bool }

    /// A folder for the owner, until they choose one.
    private func guess() async {
        guard let folders else { return }
        if place.isTyping(name), offer.folder?.isAnswered(name) != true {
            try? await Task.sleep(for: .milliseconds(600))
            guard !Task.isCancelled else { return }
        }
        if place.guess(name, in: folders, recent: recent, new: offer), name != refusedName { forget() }
    }

    /// Why this folder cannot be used, and the way out.
    private func folderRefusal(_ refusal: ProjectRefusal) -> some View {
        // The project that has it: one tap away.
        let owner = refusal.code == "folder_taken" ? computer?.projects.heads.first { $0.folder == refusal.folder ?? folder?.path } : nil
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
            ProjectTextButton(changes ? "Done" : "Change", alignment: .trailing) {
                focus = nil
                changes.toggle()
            }
            .accessibilityLabel(changes ? "Done" : "Change agent or model")
            .accessibilityIdentifier("newProject.change")
        }
    }

    private var choices: some View {
        let chosen = kinds.first { $0.kind == kind }
        return SheetCard {
            ChoiceRow(title: "Agent", options: kinds.isEmpty ? [.init(value: kind, name: ProjectHead.program(kind))] : kinds.map { .init(value: $0.kind, name: $0.name) },
                      chosen: $kind, identifier: "newProject.kind")
            if let models = chosen?.models, !models.isEmpty {
                ChoiceRow(title: "Model", options: ChoiceRow.list(models), chosen: $modelName, identifier: "newProject.model")
            }
            if let efforts = chosen?.efforts, !efforts.isEmpty {
                ChoiceRow(title: "Effort", options: ChoiceRow.list(efforts), chosen: $effort, identifier: "newProject.effort")
            }
        }
        .onChange(of: kind) {
            modelName = ""
            effort = ""
            forget()
        }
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
        place.start()
        let pending = folder.isNew ? offer.folder?.asks(name) : nil
        if pending != nil { wait(for: pending) }
        starting = true
        let text = goal.trimmedOrNil ?? ""
        let asked = ProjectStart(folder: folder.path, goal: text, name: name, kind: kind, model: modelName, effort: effort, use: folder.use)
        let what = [computerID, folder.isNew ? "new" : "", asked.folder, asked.goal, asked.name, asked.kind, asked.model, asked.effort].joined(separator: "\u{1F}")
        let key = model.starts.asking(what, on: computerID, newFolder: pending)
        let turn = model.presentation.turn
        draft.sending(text)
        Task {
            do {
                let head = try await store.start(asked, key: key)
                draft.finished(text, arrived: true)
                model.starts.answered(key, on: computerID, newFolder: pending)
                model.starts.started(.project, on: computerID, folder: head.folder.isEmpty ? folder.path : head.folder)
                Haptics.answered()
                model.presentation.finish(.newProject, turn: turn, then: .project(ProjectRoute(computerID: computerID, id: head.id)))
            } catch {
                draft.finished(text, arrived: false)
                // A refusal is an answer: the next start is a new one. No answer keeps the key.
                if !ActionRunner.isTransport(error) {
                    model.starts.answered(key, on: computerID, newFolder: pending)
                    if pending != nil { wait(for: nil) }
                }
                if let refused = error as? ProjectRefusal { newFolderRefused(refused) }
                if let refused = error as? ProjectRefusal, refused.isAboutFolder || refused.code == "not_kind" { refusal = refused } else { failure = store.words(error) }
                Haptics.answerFailed()
                AccessibilityNotification.Announcement(store.words(error)).post()
            }
            starting = false
        }
    }

    /// Another start may ask for another new folder: this one was refused, or its name is taken by now.
    private func newFolderRefused(_ refused: ProjectRefusal) {
        refusedName = name
        guard place.refused(folder: refused.folder, code: refused.code), case var .ready(new) = offer else { return }
        new.forget()
        offer = .ready(new)
    }
}
