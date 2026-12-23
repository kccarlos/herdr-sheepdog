import SheepdogKit
import SwiftUI

struct FactoryNewProjectSheet: View {
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.dismiss) private var dismiss
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    @State private var computerID: String?
    @State private var spaces: Result<SpacesView, Error>?
    @State private var selectedFolder: String?
    @State private var goal = ""
    @State private var checks: [String: [FactoryStartCheck]] = [:]
    @State private var unanswered: String?
    @State private var recheck: Task<Void, Never>?
    @State private var starting = false
    @State private var actionError: String?
    @State private var unavailable = false
    @State private var startAttempt: (target: String, key: String)?
    @FocusState private var goalFocused: Bool
    @State private var scroll = ScrollPosition(idType: String.self)
    /// The goal field's place in the form, for `showBelowGoal`.
    private static let goalAnchor = "factoryNewProject.goalAnchor"

    /// The iPad's sheet is short: what Start costs must show under it without a scroll.
    private var isTight: Bool { UIDevice.current.userInterfaceIdiom == .pad && !dynamicTypeSize.isAccessibilitySize }

    private var computer: ComputerModel? { computerID.map(model.fleet.model) ?? model.fleet.current }
    private var host: String { computer?.name ?? model.currentComputerName }
    private var checking: Bool {
        form.selectedFolder.map { computer?.actions.isInFlight(checkKey($0)) == true } ?? false
    }
    private var form: FactoryNewProjectForm {
        FactoryNewProjectForm(
            spaces: try? spaces?.get(), heads: computer?.factoryHeads ?? [],
            selectedFolder: selectedFolder, goal: goal, checks: checks
        )
    }

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: isTight ? 8 : 12) {
                    if dynamicTypeSize.isAccessibilitySize {
                        Text("New project").font(.title2.weight(.bold)).fontDesign(.rounded)
                            .accessibilityAddTraits(.isHeader)
                    }
                    HStack(spacing: 14) {
                        if !dynamicTypeSize.isAccessibilitySize { Image("LogoColor").resizable().scaledToFit().frame(width: 56).accessibilityHidden(true) }
                        Text(FactoryNewProjectForm.intro).font(.subheadline).foregroundStyle(Theme.muted)
                    }
                    if unavailable {
                        unavailableCard
                    } else {
                        folderSection
                        AgentSectionHeader(group: .working, title: "What do you want?").accessibilityHidden(true)
                        TextField("", text: $goal, prompt: Text(FactoryNewProjectForm.goalHint).foregroundStyle(Theme.muted), axis: .vertical)
                            .font(.body).lineLimit((isTight ? 2 : 3)...5).padding(14).focused($goalFocused)
                            .background(Theme.card, in: .rect(cornerRadius: Theme.Radius.card))
                            .overlay(RoundedRectangle(cornerRadius: Theme.Radius.card).strokeBorder(Theme.line))
                            .accessibilityLabel("What do you want?")
                            .accessibilityIdentifier("factoryNewProject.goal")
                            .id(Self.goalAnchor)
                        problemsCard
                        if let actionError {
                            Text(actionError).font(.footnote.weight(.semibold)).foregroundStyle(Theme.danger)
                        }
                        Button(starting ? "Starting…" : "Start", action: start)
                            .buttonStyle(PillButtonStyle(prominent: true)).disabled(!form.canStart || starting)
                            .accessibilityHint(form.canStart ? "" : form.startHint)
                            .accessibilityIdentifier("factoryNewProject.start")
                        Text(checking && form.canStart ? "Checking the folder…" : form.startHint)
                            .font(.footnote).foregroundStyle(Theme.muted).multilineTextAlignment(.center).frame(maxWidth: .infinity)
                    }
                }
                .frame(maxWidth: 660, alignment: .leading).padding(16)
            }
            .scrollPosition($scroll)
            .scrollDismissesKeyboard(.interactively).background(Theme.surface)
            // The keyboard covers what is below the goal: the checks that fail, Start and its hint.
            .onReceive(NotificationCenter.default.publisher(for: UIResponder.keyboardDidShowNotification)) { _ in
                showBelowGoal()
            }
            .onChange(of: form.shownChecks) { showBelowGoal() }
            .navigationTitle(dynamicTypeSize.isAccessibilitySize ? "" : "New project")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { dismiss() }
                }
            }
            .accessibilityElement(children: .contain).accessibilityIdentifier("factoryNewProject.sheet")
        }
        // A drag down that puts the keyboard away must not close the sheet and lose the goal.
        .interactiveDismissDisabled(goal.trimmedOrNil != nil)
        .onChange(of: goal) { actionError = nil }
        .task {
            computerID = computerID ?? model.fleet.currentID
            await loadSpaces()
        }
        .onDisappear { recheck?.cancel() }
        .task(id: unavailable ? nil : form.folderToCheck) {
            if let folder = form.folderToCheck, checks[folder] == nil {
                await check(folder)
            }
        }
    }

    /// With the keyboard up, moves the goal field to the top so the most of what follows it shows
    /// above the keyboard; the field itself, and the caret in it, stay on screen. Not at the
    /// accessibility sizes: there the field alone can fill the room above the keyboard, and its
    /// top at the top would put the caret on its last line under the keyboard.
    private func showBelowGoal() {
        guard goalFocused, !dynamicTypeSize.isAccessibilitySize else { return }
        withAnimation(Theme.ease(reduceMotion: reduceMotion)) { scroll.scrollTo(id: Self.goalAnchor, anchor: .top) }
    }

    @ViewBuilder
    private var problemsCard: some View {
        if let folder = form.folderToCheck, !form.shownChecks.isEmpty {
            card(border: form.problems.isEmpty ? Theme.line : Theme.danger.opacity(0.45)) {
                if unanswered == folder {
                    Text(FactoryNewProjectForm.checkFailureMessage).font(.footnote)
                }
                ForEach(form.shownChecks.indices, id: \.self) { index in
                    if index > 0 {
                        Divider().overlay(Theme.line)
                    }
                    FactoryStartCheckRow(check: form.shownChecks[index], computerName: host, framed: false)
                }
                Button(checking ? "Checking the folder…" : "Check again") {
                    recheck = Task {
                        let answered = await check(folder)
                        unanswered = answered || unavailable ? nil : folder
                        guard form.selectedFolder == folder, !Task.isCancelled else { return }
                        if unanswered == folder {
                            announce(FactoryNewProjectForm.checkFailureMessage)
                        } else if form.canStart {
                            announce(form.canStartAnnouncement)
                        }
                    }
                }
                .buttonStyle(PillButtonStyle(fullWidth: false)).disabled(checking || starting)
            }
        }
    }

    private var unavailableCard: some View {
        card {
            Text("The factory is not available on \(host)").font(.headline).accessibilityAddTraits(.isHeader)
            Text("It needs sheepdog on herdr-core. \(host)'s sheepdog runs on herdr-tui, "
                + "or herdr-core does not answer.")
                .font(.subheadline).foregroundStyle(Theme.muted)
            Text("Fix, on \(host):").font(.footnote.weight(.semibold))
            Text("Open herdr-app, or start herdr-core in a terminal:").font(.subheadline)
            FactoryCommandCopyRow(command: "hc server start")
            Button("Check again") {
                Task { await loadSpaces() }
            }
            .buttonStyle(PillButtonStyle(fullWidth: false))
        }
    }

    @ViewBuilder
    private var folderSection: some View {
        AgentSectionHeader(group: .working, title: "Folder on \(host)")
        switch spaces {
        case nil:
            card { ProgressView("Loading folders…") }
        case .failure, .success where form.isEmptyFolders:
            card(border: Theme.muted) {
                Text(FactoryNewProjectForm.spacesFailureMessage(
                    spaces, computerName: host, linkUsable: computer?.link.isUsable == true
                ))
                .font(.subheadline)
                Button("Try again") {
                    Task { await loadSpaces() }
                }
                .buttonStyle(PillButtonStyle(fullWidth: false))
            }
        case .success:
            card(spacing: 0, padding: 0) {
                ForEach(form.folders, content: folderRow)
            }
        }
    }

    @ViewBuilder
    private func folderRow(_ option: FactoryNewProjectForm.FolderOption) -> some View {
        let selected = form.selectedFolder == option.path
        if option.id != form.folders.first?.id {
            Divider().overlay(Theme.line).padding(.leading, 14)
        }
        Button {
            selectedFolder = option.path
            actionError = nil
            if !option.git {
                announce(FactoryNewProjectForm.notGitText)
            }
        } label: {
            HStack(spacing: 10) {
                VStack(alignment: .leading, spacing: 2) {
                    Text(option.name).fontWeight(selected ? .semibold : .regular)
                        .foregroundStyle(option.isSelectable ? Theme.ink : Theme.muted)
                    option.shownPath.map { Text($0).font(.footnote.monospaced()).foregroundStyle(Theme.muted) }
                    option.mark.map { Text($0).font(.footnote).foregroundStyle(option.isSelectable ? Theme.danger : Theme.muted) }
                }
                Spacer(minLength: 8)
                Image(systemName: "checkmark").font(.subheadline.weight(.bold)).foregroundStyle(Theme.primaryText)
                    .opacity(selected ? 1 : 0).accessibilityHidden(true)
            }
            .padding(.horizontal, 14).padding(.vertical, 8).frame(maxWidth: .infinity, minHeight: 52).contentShape(.rect)
        }
        .buttonStyle(UndimmedButtonStyle()).disabled(!option.isSelectable)
        .accessibilityLabel(option.accessibilityLabel).accessibilityAddTraits(selected ? .isSelected : [])
    }

    private func card<Content: View>(
        spacing: CGFloat = 8, padding: CGFloat = 14, border: Color = Theme.line, @ViewBuilder content: () -> Content
    ) -> some View {
        VStack(alignment: .leading, spacing: spacing, content: content).padding(padding)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(Theme.card, in: .rect(cornerRadius: Theme.Radius.card))
            .overlay(RoundedRectangle(cornerRadius: Theme.Radius.card).strokeBorder(border))
    }

    private func loadSpaces() async {
        unavailable = false
        spaces = nil
        guard let computer else {
            spaces = .failure(ComputerFleet.Moved())
            return
        }
        do {
            spaces = .success(try await computer.request(as: DaemonClient.self) { try await $0.spaces() })
        } catch {
            spaces = .failure(error)
        }
    }

    private func checkKey(_ folder: String) -> String { "check:\(folder)" }

    /// Whether the daemon answered.
    @discardableResult
    private func check(_ folder: String) async -> Bool {
        guard let computer else { return false }
        do {
            let before = checks[folder]
            let results = try await computer.actions.run(
                checkKey(folder), .init(timeout: 45, keyed: false), as: DaemonClient.self
            ) { try await $0.checkFactory(folder: folder) }
            // A refused Start meanwhile is newer.
            if checks[folder] == before {
                checks[folder] = results
                if form.selectedFolder == folder, !Task.isCancelled {
                    announce(form.checksAnnouncement)
                }
            }
            return true
        } catch where FactoryNewProjectForm.isFactoryUnavailable(error) {
            showUnavailable()
        } catch {
            // Start checks again and says what is wrong; only Check again needs an answer here.
        }
        return false
    }

    private func start() {
        guard let computer, let folder = form.selectedFolder, !starting, form.canStart else { return }
        goalFocused = false
        starting = true
        actionError = nil
        let trimmedGoal = goal.trimmedOrNil ?? ""
        let target = "\(folder)\u{1F}\(trimmedGoal)"
        if startAttempt?.target != target {
            startAttempt = (target, UUID().uuidString)
        }
        let key = startAttempt?.key
        let turn = model.presentation.turn
        Task {
            defer { starting = false }
            do {
                try await computer.actions.run(
                    "new:\(folder)", .init(timeout: 60, keyed: true), as: DaemonClient.self, idempotencyKey: key
                ) { try await $0.startFactory(folder: folder, goal: trimmedGoal) }
                startAttempt = nil
                await computer.refresh()
                let head = computer.factoryHeads.first { $0.folder.map(FactoryNewProjectForm.normalizePath) == folder }
                if head == nil { model.notices.banner = .init(tone: .info, message: FactoryNewProjectForm.startedMessage) }
                model.presentation.finish(.newFactoryProject, turn: turn, then: head.map { .factoryProject($0, computerID: computer.id) })
            } catch where FactoryNewProjectForm.isFactoryUnavailable(error) {
                startAttempt = nil
                showUnavailable()
            } catch let err as FactoryStartChecksError {
                startAttempt = nil
                checks[folder] = err.results
                unanswered = nil
                announce(form.checksAnnouncement)
            } catch {
                if !ActionRunner.isTransport(error) {
                    startAttempt = nil
                }
                actionError = FactoryNewProjectForm.startErrorMessage(
                    error, computerName: host, linkUsable: computer.link.isUsable)
                announce(actionError)
            }
        }
    }

    private func showUnavailable() {
        checks = [:]
        unavailable = true
        announce("The factory is not available on \(host)")
    }

    private func announce(_ text: String?) {
        if let text, !text.isEmpty {
            AccessibilityNotification.Announcement(text).post()
        }
    }
}
