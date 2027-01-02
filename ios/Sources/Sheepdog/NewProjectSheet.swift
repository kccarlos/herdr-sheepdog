import SheepdogKit
import SwiftUI

/// New project: one question, one place, one button, all above the keyboard. The rest has a good default
/// behind "Change". A refusal stands at the field that caused it, with the way out; what was written stays.
struct NewProjectSheet: View {
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.dismiss) private var dismiss
    @Environment(\.dynamicTypeSize) private var textSize

    private struct FolderRoute: Hashable {}
    private struct Folder: Equatable { var path: String; var display: String; var name: String }

    @State private var path = NavigationPath()
    @State private var computerID = ""
    /// Of the computer the sheet opened on: the goal stays when another one is picked.
    @State private var draft: PromptDraft?
    @State private var folder: Folder?
    @State private var kinds: [SpacesView.Kind] = []
    @State private var kind = "claude"
    @State private var name = ""
    @State private var modelName = ""
    @State private var effort = ""
    @State private var changes = false
    @State private var starting = false
    @State private var refusal: ProjectRefusal?
    @State private var failure: String?
    /// One key for the same choices: a start that got no answer does not start a second lead.
    @State private var attempt: (what: String, key: String)?
    @FocusState private var goalFocused: Bool

    private var computer: ComputerModel? { model.fleet.model(computerID) }
    private var goal: String { draft?.text ?? "" }
    private var goalIsTooLong: Bool { goal.count > Projects.goalLimit }
    private var projectName: String { name.trimmedOrNil ?? folder?.name ?? "" }
    private var canStart: Bool {
        goal.trimmedOrNil != nil && !goalIsTooLong && folder != nil && !starting && projectName.count <= Projects.nameLimit
    }

    var body: some View {
        NavigationStack(path: $path) {
            ScrollView {
                VStack(alignment: .leading, spacing: 16) {
                    VStack(alignment: .leading, spacing: 8) {
                        Text("What should be done?")
                            .font(.title2.weight(.bold)).fontDesign(.rounded).foregroundStyle(Theme.ink)
                            .accessibilityAddTraits(.isHeader)
                        if let draft { goalField(draft) }
                        if goalIsTooLong { problem("The goal is too long by \(goal.count - Projects.goalLimit) characters.") }
                    }
                    VStack(alignment: .leading, spacing: 8) {
                        Text("Where").font(.subheadline.weight(.semibold)).foregroundStyle(Theme.ink).accessibilityAddTraits(.isHeader)
                        if model.projectComputers.count > 1 { computerRow }
                        folderRow
                        if let refusal, refusal.isAboutFolder { folderRefusal(refusal) }
                    }
                    VStack(alignment: .leading, spacing: 8) {
                        agentRow
                        if let refusal, refusal.code == "not_kind" { problem(refusal.sentence) }
                        if changes { choices }
                    }
                    if let failure { problem(failure).accessibilityIdentifier("newProject.error") }
                    Text("Up to 3 agents, called threads, work side by side on your own \(ProjectHead.program(kind)) subscription. Anything that needs a permission still asks you.")
                        .font(.footnote)
                        .foregroundStyle(Theme.muted)
                        .fixedSize(horizontal: false, vertical: true)
                }
                .padding(.horizontal, 20)
                .padding(.vertical, 16)
                .frame(maxWidth: 660, alignment: .leading)
                .frame(maxWidth: .infinity)
            }
            .scrollDismissesKeyboard(.interactively)
            .background(Theme.surface)
            .navigationTitle("New project")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { dismiss() }.accessibilityIdentifier("newProject.cancel")
                }
                // In the bar: always over the keyboard.
                ToolbarItem(placement: .confirmationAction) {
                    Button(starting ? "Starting…" : "Start", action: start)
                        .fontWeight(.semibold)
                        .disabled(!canStart)
                        .accessibilityHint(hint)
                        .accessibilityIdentifier("newProject.start")
                }
            }
            .navigationDestination(for: FolderRoute.self) { _ in
                FolderPickerView(purpose: .project, computerID: computerID) { listing in
                    folder = Folder(path: listing.path, display: listing.display, name: listing.name)
                    forget()
                    path = NavigationPath()
                }
            }
        }
        .tint(Theme.primaryText)
        // A drag down that puts the keyboard away must not close the sheet.
        .interactiveDismissDisabled(goal.trimmedOrNil != nil)
        .onAppear {
            guard draft == nil else { return }
            let offered = model.projectComputers
            computerID = offered.first { $0.id == model.currentComputerID }?.id ?? offered.first?.id ?? model.currentComputerID
            draft = model.agentDrafts.newProject(computer: computerID)
            goalFocused = true
        }
        .task(id: computerID) { await readKinds() }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("newProject.sheet")
    }

    private var hint: String {
        if goal.trimmedOrNil == nil { return "Write what should be done first" }
        return folder == nil ? "Choose a folder first" : ""
    }

    // MARK: - What, and where

    private func goalField(_ draft: PromptDraft) -> some View {
        TextField("", text: Bindable(draft).text, prompt: Text("For example: Move the garden site to the new theme and check every page.").foregroundStyle(Theme.muted), axis: .vertical)
            .font(.body)
            // It shrinks with the keyboard up, so that "Where" stays in view.
            .lineLimit(goalFocused ? 3 ... 5 : 3 ... 10)
            .focused($goalFocused)
            .padding(14)
            .background(Theme.pillFill, in: RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous))
            .overlay(RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous).strokeBorder(goalIsTooLong ? Theme.danger : Theme.line))
            .accessibilityLabel("What should be done?")
            .accessibilityIdentifier("newProject.goal")
    }

    private var computerRow: some View {
        Menu {
            Picker("Computer", selection: $computerID) {
                ForEach(model.projectComputers, id: \.id) { Text($0.name).tag($0.id) }
            }
        } label: {
            place(symbol: "desktopcomputer", title: "Computer", detail: computer?.name ?? "", chevron: "chevron.up.chevron.down", isWrong: false)
        }
        .accessibilityLabel("Computer, \(computer?.name ?? "")")
        .accessibilityIdentifier("newProject.computer")
        .onChange(of: computerID) { old, _ in
            guard !old.isEmpty else { return }
            // A folder is of one computer, and so are the models and efforts it lists.
            folder = nil
            kinds = []
            modelName = ""
            effort = ""
            forget()
        }
    }

    private var folderRow: some View {
        Button {
            goalFocused = false
            path.append(FolderRoute())
        } label: {
            place(symbol: "folder", title: folder?.name ?? "Choose a folder", detail: folder?.display ?? "", chevron: "chevron.right", isWrong: refusal?.isAboutFolder == true)
        }
        .buttonStyle(UndimmedButtonStyle())
        .accessibilityLabel(folder.map { "Folder \($0.name), \($0.display)" } ?? "Choose a folder")
        .accessibilityIdentifier("newProject.folder")
    }

    private func place(symbol: String, title: String, detail: String, chevron: String, isWrong: Bool) -> some View {
        let shape = RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous)
        let layout = textSize.isAccessibilitySize ? AnyLayout(VStackLayout(alignment: .leading, spacing: 4)) : AnyLayout(HStackLayout(spacing: 8))
        return HStack(spacing: 12) {
            Image(systemName: symbol).foregroundStyle(Theme.ink).frame(minWidth: 20)
            layout {
                Text(title).foregroundStyle(Theme.ink)
                if !textSize.isAccessibilitySize { Spacer(minLength: 8) }
                Text(detail).foregroundStyle(Theme.muted).lineLimit(textSize.isAccessibilitySize ? 2 : 1).truncationMode(.head)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            Image(systemName: chevron).font(.footnote.weight(.semibold)).foregroundStyle(Theme.chevron)
        }
        .font(.body)
        .padding(.horizontal, 14)
        .frame(minHeight: 50)
        .background(shape.fill(Theme.pillFill))
        .overlay(shape.strokeBorder(isWrong ? Theme.danger : Theme.line))
        .contentShape(shape)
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
                if let owner {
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

    private func problem(_ text: String) -> some View {
        Text(text).font(.subheadline).foregroundStyle(Theme.danger).fixedSize(horizontal: false, vertical: true)
    }

    // MARK: - Who

    private var agentRow: some View {
        let words = projectName.isEmpty ? ProjectHead.program(kind) : "\(ProjectHead.program(kind)), named \(projectName)"
        return HStack(spacing: 8) {
            Text(words).font(.subheadline).foregroundStyle(Theme.ink).accessibilityIdentifier("newProject.agent")
            Spacer(minLength: 8)
            ProjectTextButton(changes ? "Done" : "Change") {
                goalFocused = false
                changes.toggle()
            }
            .accessibilityLabel(changes ? "Done" : "Change the agent or the name")
            .accessibilityIdentifier("newProject.change")
        }
    }

    private var choices: some View {
        let chosen = kinds.first { $0.kind == kind }
        return VStack(alignment: .leading, spacing: 0) {
            if kinds.count > 1 {
                choice("Agent") {
                    Picker("Agent", selection: $kind) { ForEach(kinds, id: \.kind) { Text($0.name).tag($0.kind) } }
                }
            }
            choice("Name") {
                TextField(folder?.name ?? "The folder's name", text: $name).multilineTextAlignment(.trailing).accessibilityIdentifier("newProject.name")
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
            if projectName.count > Projects.nameLimit { problem("The name has at most \(Projects.nameLimit) characters.").padding(.vertical, 8) }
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

    /// Without an answer the sheet still works: with Claude Code and its own settings.
    private func readKinds() async {
        guard let computer, let view = try? await computer.request(as: DaemonClient.self, { try await $0.spaces() }), !Task.isCancelled else { return }
        kinds = view.kinds.filter { ["claude", "codex"].contains($0.kind) }
        if !kinds.isEmpty, !kinds.contains(where: { $0.kind == kind }) { kind = kinds[0].kind }
    }

    // MARK: - Start

    private func forget() {
        refusal = nil
        failure = nil
    }

    private func start() {
        guard canStart, let store = computer?.projects, let folder, let draft else { return }
        goalFocused = false
        forget()
        starting = true
        let text = goal.trimmedOrNil ?? ""
        let asked = ProjectStart(folder: folder.path, goal: text, name: name, kind: kind, model: modelName, effort: effort)
        let what = [computerID, asked.folder, asked.goal, asked.name, asked.kind, asked.model, asked.effort].joined(separator: "\u{1F}")
        if attempt?.what != what { attempt = (what, UUID().uuidString) }
        let key = attempt?.key ?? UUID().uuidString
        let turn = model.presentation.turn
        let on = computerID
        draft.sending(text)
        Task {
            do {
                let head = try await store.start(asked, key: key)
                draft.finished(text, arrived: true)
                Haptics.answered()
                model.presentation.finish(.newProject, turn: turn, then: .project(ProjectRoute(computerID: on, id: head.id)))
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
