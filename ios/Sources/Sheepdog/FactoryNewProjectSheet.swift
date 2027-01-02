import SheepdogKit
import SwiftUI

/// New factory project: where, and what to work on; then only what stops Start.
struct FactoryNewProjectSheet: View {
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.dismiss) private var dismiss
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    /// Nil after its computer was unpaired.
    @State private var computerID: String?
    @State private var wasOpened = false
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

    /// The iPad's sheet is short.
    private var isTight: Bool { UIDevice.current.userInterfaceIdiom == .pad && !dynamicTypeSize.isAccessibilitySize }

    /// Start stays in view at the bottom. Not at the largest text, which needs the whole page, and not under
    /// checks that have something to say: a foot would cover them and **Check again** above the keyboard.
    private var startIsFoot: Bool { !dynamicTypeSize.isAccessibilitySize && form.shownChecks.isEmpty }

    private var computer: ComputerModel? { computerID.flatMap { model.fleet.model($0) } }
    private var host: String { computer?.name ?? model.currentComputerName }
    private var isUsable: Bool { model.startComputers(.factory).computer(computerID).map { $0.reason == nil } ?? false }
    private var canStart: Bool { isUsable && form.canStart && !starting }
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
        let reading = Reading(computer: computerID, isUsable: isUsable)
        return NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: isTight ? 8 : 12) {
                    if dynamicTypeSize.isAccessibilitySize {
                        Text("New factory project").font(.title2.weight(.bold)).fontDesign(.rounded)
                            .accessibilityAddTraits(.isHeader)
                    }
                    HStack(spacing: 14) {
                        if !dynamicTypeSize.isAccessibilitySize { Image("LogoColor").resizable().scaledToFit().frame(width: 56).accessibilityHidden(true) }
                        Text(FactoryNewProjectForm.intro).font(.subheadline).foregroundStyle(Theme.muted)
                    }
                    VStack(alignment: .leading, spacing: 8) {
                        StartComputerRow(sheet: .factory, chosen: $computerID, isLocked: starting)
                        if unavailable { unavailableCard } else if computerID != nil { folderSection }
                    }
                    .padding(.top, isTight ? 0 : 4)
                    if !unavailable {
                        SheetLabel("What do you want to work on?").accessibilityHidden(true).padding(.top, 4).padding(.bottom, isTight ? 0 : -4)
                        TextField("", text: $goal, prompt: Text(FactoryNewProjectForm.goalHint).foregroundStyle(Theme.muted), axis: .vertical)
                            .font(.body).lineLimit((isTight ? 2 : 3)...5).padding(14).focused($goalFocused)
                            .background(Theme.pillFill, in: .rect(cornerRadius: Theme.Radius.card))
                            .overlay(RoundedRectangle(cornerRadius: Theme.Radius.card).strokeBorder(Theme.line))
                            .disabled(starting)
                            .accessibilityLabel("What do you want to work on?")
                            .accessibilityIdentifier("factoryNewProject.goal")
                            .id(Self.goalAnchor)
                        problemsCard
                        if !startIsFoot { startArea }
                    }
                }
                .frame(maxWidth: 660, alignment: .leading).padding(.horizontal, 20).padding(.vertical, 16)
            }
            .scrollPosition($scroll)
            .scrollDismissesKeyboard(.interactively)
            .safeAreaInset(edge: .bottom, spacing: 0) {
                if startIsFoot, !unavailable { SheetFoot { startArea } }
            }
            .sheetPaper()
            // The keyboard covers what is below the goal: the checks that fail, Start and its hint.
            .onReceive(NotificationCenter.default.publisher(for: UIResponder.keyboardDidShowNotification)) { _ in
                showBelowGoal()
            }
            .onChange(of: form.shownChecks) { showBelowGoal() }
            .navigationTitle(dynamicTypeSize.isAccessibilitySize ? "" : "New factory project")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { dismiss() }.tint(Theme.primaryText)
                }
            }
            .accessibilityElement(children: .contain).accessibilityIdentifier("factoryNewProject.sheet")
        }
        // A drag down that puts the keyboard away must not close the sheet and lose the goal.
        .interactiveDismissDisabled(goal.trimmedOrNil != nil)
        .onChange(of: goal) { actionError = nil }
        .onAppear {
            guard !wasOpened else { return }
            wasOpened = true
            computerID = model.firstComputer(.factory)
        }
        .onChange(of: computerID) { old, new in if old != nil, old != new { leave() } }
        .task(id: reading) {
            // The folders that were read stay while the computer is away.
            if case .success = spaces { return }
            if reading.isUsable { await loadSpaces() }
        }
        .onDisappear { recheck?.cancel() }
        .task(id: unavailable || !isUsable ? nil : form.folderToCheck) {
            if !unavailable, isUsable, let folder = form.folderToCheck, checks[folder] == nil {
                await check(folder)
            }
        }
    }

    /// Start and what it costs, in view without a scroll.
    @ViewBuilder private var startArea: some View {
        if let actionError {
            Text(actionError).font(.footnote.weight(.semibold)).foregroundStyle(Theme.danger)
                .fixedSize(horizontal: false, vertical: true).frame(maxWidth: .infinity, alignment: .leading)
        }
        Button(starting ? "Starting…" : "Start", action: start)
            .buttonStyle(StartButtonStyle(isBusy: starting)).disabled(!canStart)
            .accessibilityHint(form.canStart ? "" : form.startHint)
            .accessibilityIdentifier("factoryNewProject.start")
        // Why it is off while the computer is away stands at the computer.
        if isUsable {
            Text(checking && form.canStart ? "Checking the folder…" : form.startHint)
                .font(.footnote).foregroundStyle(Theme.muted).multilineTextAlignment(.center)
                .fixedSize(horizontal: false, vertical: true).frame(maxWidth: .infinity)
        }
    }

    private struct Reading: Equatable { var computer: String?, isUsable: Bool }

    /// Another computer was chosen, or this one is not paired any more. The words stay; the folder and its
    /// checks were the other one's.
    private func leave() {
        recheck?.cancel()
        spaces = nil
        selectedFolder = nil
        checks = [:]
        unanswered = nil
        unavailable = false
        actionError = nil
        startAttempt = nil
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
                .buttonStyle(PillButtonStyle(fullWidth: false)).disabled(checking || starting || !isUsable)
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
        switch spaces {
        case nil:
            // Nothing is on its way from a computer that cannot be used.
            if isUsable { card { ProgressView("Loading folders…") } }
        case .failure, .success where form.isEmptyFolders:
            card(border: Theme.muted) {
                Text(FactoryNewProjectForm.spacesFailureMessage(
                    spaces, computerName: host, linkUsable: computer?.link.isUsable == true
                ))
                .font(.subheadline)
                Button("Try again") {
                    Task { await loadSpaces() }
                }
                .buttonStyle(PillButtonStyle(fullWidth: false)).disabled(!isUsable)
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
        let isOn = option.isSelectable && isUsable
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
                    Text(option.name).fontWeight(selected && isOn ? .semibold : .regular)
                        .foregroundStyle(isOn ? Theme.ink : Theme.muted)
                    option.shownPath.map { Text($0).font(.footnote.monospaced()).foregroundStyle(Theme.muted) }
                    option.mark.map { Text($0).font(.footnote).foregroundStyle(isOn ? Theme.danger : Theme.muted) }
                }
                Spacer(minLength: 8)
                Image(systemName: "checkmark").font(.subheadline.weight(.bold)).foregroundStyle(isOn ? Theme.primaryText : Theme.muted)
                    .opacity(selected ? 1 : 0).accessibilityHidden(true)
            }
            .padding(.horizontal, 14).padding(.vertical, 8).frame(maxWidth: .infinity, minHeight: 52).contentShape(.rect)
        }
        .buttonStyle(UndimmedButtonStyle()).disabled(!isOn || starting)
        .accessibilityLabel(option.accessibilityLabel).accessibilityAddTraits(selected ? .isSelected : [])
    }

    private func card<Content: View>(
        spacing: CGFloat = 8, padding: CGFloat = 14, border: Color = Theme.line, @ViewBuilder content: () -> Content
    ) -> some View {
        VStack(alignment: .leading, spacing: spacing, content: content).padding(padding)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(Theme.pillFill, in: .rect(cornerRadius: Theme.Radius.card))
            .overlay(RoundedRectangle(cornerRadius: Theme.Radius.card).strokeBorder(border))
    }

    private func loadSpaces() async {
        unavailable = false
        spaces = nil
        guard let computer else { return }
        let read: Result<SpacesView, Error>
        do {
            read = .success(try await computer.request(as: DaemonClient.self) { try await $0.spaces() })
        } catch {
            read = .failure(error)
        }
        // A late answer of a computer that is not the chosen one any more says nothing here.
        if computer.id == computerID, !Task.isCancelled { spaces = read }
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
            guard computer.id == computerID else { return true }
            // A refused Start meanwhile is newer.
            if checks[folder] == before {
                checks[folder] = results
                if form.selectedFolder == folder, !Task.isCancelled {
                    announce(form.checksAnnouncement)
                }
            }
            return true
        } catch where FactoryNewProjectForm.isFactoryUnavailable(error) {
            if computer.id == computerID { showUnavailable() }
        } catch {
            // Start checks again and says what is wrong; only Check again needs an answer here.
        }
        return false
    }

    private func start() {
        guard let computer, let folder = form.selectedFolder, canStart else { return }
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
                model.starts.started(.factory, on: computer.id, folder: folder)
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
