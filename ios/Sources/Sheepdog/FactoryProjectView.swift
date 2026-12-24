import SheepdogKit
import SwiftUI

struct FactoryProjectView: View {
    let initialHead: FactoryProjectHead
    let computerID: String
    var leading: AnyView? = nil
    var onDismiss: (() -> Void)? = nil
    /// iPad: the voice capsule, which a pushed Board would cover; only while
    /// the sidebar is hidden (shown, the capsule waits at its foot).
    var dock: AnyView? = nil
    @State var draft = FactoryCoordinatorPage.Draft()
    @EnvironmentObject private var model: SessionViewModel
    @Environment(SceneUI.self) private var ui: SceneUI?
    @Environment(\.horizontalSizeClass) private var sizeClass
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @State private var loaded: Result<([FactoryTask], Bool), Error>?
    @State private var boardWidth: CGFloat = 0
    @State private var pageWidth: CGFloat = 0
    @State private var showsGoalSheet = false
    @State private var showsGraph = false
    @State private var confirmingStop = false
    @State private var actions = FactoryProjectActions()
    /// nil until the owner opens or closes the fold.
    @State private var showNotStarted: Bool?
    @State private var showDone: Bool?

    private var computer: ComputerModel? { model.fleet.model(computerID) }
    private var head: FactoryProjectHead { computer?.factoryHeads.first { $0.id == initialHead.id } ?? initialHead }
    private var tasks: [FactoryTask] { (try? loaded?.get())?.0 ?? [] }
    private var loadID: String { "\(computer?.factoryChanges[head.id] ?? 0):\(head.state.rawValue):\(head.goal):\(head.goalUndelivered)" }
    private var isOffline: Bool { if case .offline = computer?.reachability { true } else { false } }
    private var board: FactoryProjectBoard {
        .init(head: head, tasks: tasks, asks: computer?.questions ?? [], live: (try? loaded?.get())?.1 ?? false)
    }
    private var isLarge: Bool { dynamicTypeSize.isAccessibilitySize }
    private var isRegular: Bool { sizeClass == .regular }
    private var boardLayout: FactoryBoardLayout {
        .init(
            isRegular: isRegular,
            isAccessibilitySize: dynamicTypeSize.isAccessibilitySize,
            availableWidth: boardWidth
        )
    }

    private var boardIsBeside: Bool { FactoryBoardLayout.isBesideTerminal(isRegular: isRegular, pageWidth: pageWidth) }

    var body: some View {
        let snapshot = computer?.snapshot
        let item = snapshot?.factoryList.items.first { $0.id == head.id }
        let pane = snapshot?.coordinatorPane(of: head.id)
        VStack(spacing: 0) {
            if onDismiss != nil {
                DetailHeader(title: head.name, leading: { leading },
                             trailing: { if pane != nil, !boardIsBeside { FactoryBoardButton { open(.board) } } else { boardMenu } })
            }
            if let computer, let snapshot, let item, let pane {
                FactoryCoordinatorView(head: head, pane: pane, computer: computer, status: snapshot.statusLine(of: item), draft: draft,
                                       onBoard: boardIsBeside ? nil : { open(.board) }, board: boardIsBeside ? AnyView(boardScroll) : nil)
            } else {
                boardScroll
            }
        }
        .onGeometryChange(for: CGFloat.self) { $0.size.width.rounded() } action: { pageWidth = $0 }
        .onChange(of: computer?.factoryHeads.contains { $0.id == initialHead.id }) { _, listed in
            if listed == false, computer?.lastState != nil { projectGone() }  // paired again: nothing is listed yet
        }
        .toolbar(onDismiss == nil ? .visible : .hidden, for: .navigationBar)
        .navigationDestination(for: FactoryProjectPage.self) { page in
            Group {
                switch page {
                case .board:
                    boardScroll.safeAreaInset(edge: .bottom, spacing: 0) { dock }
                case .settings:
                    FactorySettingsView(initialHead: head, computerID: computerID, onGone: projectGone)
                case let .task(pushed):
                    let current = tasks.first { $0.ref == pushed.ref } ?? pushed
                    FactoryTaskView(task: current, head: head, computer: computer)
                }
            }
            .toolbar(.visible, for: .navigationBar)
        }
        .fullScreenCover(isPresented: $showsGraph) {
            FactoryGraphWindow(head: head, tasks: tasks, asks: board.openAsks, computer: computer,
                               unreachableComputer: isOffline ? computer?.name : nil)
                .task(id: loadID) { await load() }  // the terminal may be under it
        }
        .sheet(isPresented: $showsGoalSheet) {
            if let computer {
                FactoryGoalSheet(head: head, computer: computer, onGone: projectGone)
            }
        }
    }

    private enum MenuAction { case goal, settings, stop }

    private var boardMenu: some View {
        let board = board
        var entries: [MenuEntry<MenuAction>] = []
        if board.canChangeGoal, head.state != .finished { entries.append(.button(.goal, title: board.goalActionLabel, image: "flag", id: "factoryProject.newGoal")) }
        entries.append(.button(.settings, title: "Settings", image: "gearshape", id: "factoryProject.settings"))
        if board.canStop {
            entries += [.divider, .button(.stop, title: board.stopConfirm.confirmLabel, image: "stop", id: "factoryProject.stop",
                                          enabled: computer?.actions.isInFlight("stop:\(head.id)") != true, destructive: true)]
        }
        return BarMenuButton(entries: entries, identifier: "factoryProject.menu", image: "ellipsis", tint: UIColor(named: "Ink"), pointSize: 17, weight: .semibold) {
            switch $0 {
            case .goal: showsGoalSheet = true
            case .settings: open(.settings)
            case .stop: confirmingStop = true
            }
        }
    }

    private var boardScroll: some View {
        ScrollView {
            let board = board, graph = FactoryGraphPlacement(tasks: tasks, regularWidth: isRegular)
            VStack(alignment: .leading, spacing: 12) {
                header(board, graph: graph)
                notices(board)
                controls(board)
                if (try? loaded?.get()) != nil {
                    let layout = boardLayout.sideBySide && graph == .card
                        ? AnyLayout(HStackLayout(alignment: .top, spacing: 16))
                        : AnyLayout(VStackLayout(alignment: .leading, spacing: 12))
                    layout {
                        tasksSection(board)
                            .frame(width: graph == .card ? boardLayout.listWidth : nil, alignment: .leading)
                        if graph == .card {
                            FactoryTaskGraphView(tasks: tasks, asks: board.openAsks, paused: head.isPaused, offline: isOffline, onSelect: { open(.task($0)) }, onFullScreen: { showsGraph = true })
                        }
                    }
                } else if loaded == nil, !isOffline {
                    ProgressView(FactoryProjectBoard.loadingMessage(projectName: head.name, computerName: computerName)).frame(maxWidth: .infinity).padding()
                }
            }
            .frame(maxWidth: isRegular ? .infinity : 660, alignment: .leading)
            .padding(16)
            .accessibilityElement(children: .contain).accessibilityIdentifier("factoryProject.board")
        }
        .scrollDismissesKeyboard(.interactively)
        .background(Theme.surface)
        .navigationTitle(head.name)
        .navigationBarTitleDisplayMode(.inline)
        .toolbar { ToolbarItem(placement: .topBarTrailing) { boardMenu } }
        // Not in the menu, which has closed by then, and not on the terminal's page, which a pushed Board covers.
        .alert(board.stopConfirm.title, isPresented: $confirmingStop) {
            Button(board.stopConfirm.keepLabel, role: .cancel) {}
            Button(board.stopConfirm.confirmLabel, role: .destructive) { actions.stop(head, on: computer, onGone: projectGone) }
        } message: { Text(board.stopConfirm.message) }
        .onGeometryChange(for: CGFloat.self) { $0.size.width.rounded() } action: { boardWidth = $0 }
        .task(id: loadID) { await load() }
    }

    private var computerName: String { computer?.name ?? "your computer" }

    @ViewBuilder private func header(_ board: FactoryProjectBoard, graph: FactoryGraphPlacement) -> some View {
        FactoryPageHeader(state: isOffline ? "Not connected" : board.stateWord, tone: isOffline ? .quiet : board.summary.tone,
                          place: computerName, title: head.goal)
        if board.summary.barCounts.contains(where: { $0 > 0 }) {
            FactoryProgressBar(counts: board.summary.barCounts, offline: isOffline, height: 8)
            (isLarge ? AnyLayout(VStackLayout(alignment: .leading, spacing: 4)) : AnyLayout(HStackLayout(spacing: 8))) {
                FactoryCountsLine(item: board.summary).frame(maxWidth: .infinity, alignment: .leading)
                if graph == .button {
                    Button("Graph", systemImage: "point.3.connected.trianglepath.dotted") { showsGraph = true }
                        .font(.footnote.weight(.semibold)).foregroundStyle(Theme.primaryText)
                        .frame(minHeight: 44).contentShape(Rectangle()).buttonStyle(.plain)
                        .accessibilityLabel("Open the task graph").accessibilityIdentifier("factoryProject.graphButton")
                }
            }
        }
    }

    /// What is wrong, before the tasks.
    @ViewBuilder private func notices(_ board: FactoryProjectBoard) -> some View {
        if isOffline, let computer {
            FactoryNotice(icon: "wifi.slash", text: "Can't reach \(computer.name). This may be out of date.", identifier: "factoryProject.boardStatus") {
                Button("Try again") { computer.retry() }
                    .buttonStyle(PillButtonStyle(fullWidth: false)).accessibilityIdentifier("factoryProject.reconnect")
            }
        }
        if let cause = board.summary.alertLine {
            FactoryNotice(text: cause, detail: board.summary.alertFixLine, isAmber: board.summary.alertIsAmber,
                          identifier: "factoryProject.alert.cause", detailIdentifier: "factoryProject.alert.fix") {}
        }
        if let note = board.goalUndeliveredNote {
            FactoryNotice(text: note, isAmber: true, identifier: "factoryProject.goalUndelivered") {
                Button("Give it the goal again") { showsGoalSheet = true }
                    .buttonStyle(PillButtonStyle(fullWidth: false)).accessibilityIdentifier("factoryProject.goalAgain")
            }
        }
        if let error = FactoryProjectBoard.shownLoadError(loaded, isOffline: isOffline) {
            let failure = FactoryProjectBoard.loadFailure(projectName: head.name, computerName: computerName, error: error, linkUsable: computer?.link.isUsable == true)
            FactoryNotice(text: failure.heading, detail: failure.detail, identifier: "factoryProject.loadError.heading",
                          detailIdentifier: "factoryProject.loadError.detail") {
                Button(failure.retryLabel) { Task { await load() } }
                    .buttonStyle(PillButtonStyle(fullWidth: false)).accessibilityIdentifier("factoryProject.retry")
            }
        }
    }

    /// The one thing to do with a project that does not run, and why the last Stop or Resume failed.
    @ViewBuilder private func controls(_ board: FactoryProjectBoard) -> some View {
        let beside = isRegular && !isLarge
        if !board.canStop || board.barNote != nil { (beside ? AnyLayout(HStackLayout(spacing: 16)) : AnyLayout(VStackLayout(alignment: .leading, spacing: 10))) {
            if !board.canStop, let folder = board.summary.resumableFolder {
                FactoryResumeButton(head: head, folder: folder, computer: computer, actions: actions, label: board.resumeAccessibilityLabel, onGone: projectGone)
                    .buttonStyle(PillButtonStyle(prominent: true, fullWidth: !beside)).accessibilityIdentifier("factoryProject.resume")
            }
            if head.state == .finished, board.canChangeGoal {
                Button(board.goalActionLabel) { showsGoalSheet = true }
                    .buttonStyle(PillButtonStyle(prominent: true, fullWidth: !beside)).accessibilityIdentifier("factoryProject.reopen")
            }
            board.barNote.map { Text($0).font(.footnote).foregroundStyle(Theme.muted).fixedSize(horizontal: false, vertical: true) }
        } }
        if actions.error != nil { FactoryActionFailure(head: head, actions: actions, computerName: computer?.name) }
    }

    @ViewBuilder private func tasksSection(_ board: FactoryProjectBoard) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            let mine = board.activeGroups.first { $0.status == .needsYou }?.tasks ?? []
            if !mine.isEmpty || !board.openAsks.isEmpty {
                AgentSectionHeader(group: .needsYou, count: max(mine.count, board.openAsks.count))
                if let computer { FactoryAskCards(asks: board.openAsks, computer: computer) }
                rows(mine)
            }
            ForEach(board.activeGroups.filter { $0.status != .needsYou }) { group in
                AgentSectionHeader(group: .working, count: group.tasks.count, title: group.title)
                rows(group.tasks)
            }
            if !board.notStartedTasks.isEmpty {
                let shown = showNotStarted ?? board.opensNotStarted
                SectionFoldRow(title: board.notStartedFoldLabel, expanded: shown, identifier: "factoryProject.notStartedFold") { showNotStarted = !shown }
                if shown { rows(board.notStartedTasks) }
            }
            if !board.doneTasks.isEmpty {
                let shown = showDone ?? (head.state == .finished)
                SectionFoldRow(title: board.doneFoldLabel, expanded: shown, identifier: "factoryProject.doneFold") { showDone = !shown }
                if shown { rows(board.doneTasks) }
            }
            if board.isEmptyTasks {
                VStack(spacing: 6) {
                    MascotCard(name: "MascotSleeping", width: 190)
                    Text(board.emptyTasksHeading).font(.title3.weight(.bold)).accessibilityIdentifier("factoryProject.emptyTasks.heading")
                    Text(board.emptyTasksDetail).foregroundStyle(Theme.muted).accessibilityIdentifier("factoryProject.emptyTasks.detail")
                }
                .multilineTextAlignment(.center).frame(maxWidth: .infinity).padding(.top, 24)
            }
        }
    }

    @ViewBuilder private func rows(_ tasks: [FactoryProjectBoard.Row]) -> some View {
        if !tasks.isEmpty {
            VStack(spacing: 0) {
                ForEach(tasks) { row in
                    if row.id != tasks.first?.id { Rectangle().fill(Theme.line).frame(height: 1).padding(.leading, 14) }
                    self.row(row)
                }
            }
            .background(Theme.card, in: .rect(cornerRadius: Theme.Radius.card))
            .overlay(RoundedRectangle(cornerRadius: Theme.Radius.card).strokeBorder(Theme.line))
        }
    }

    private func row(_ row: FactoryProjectBoard.Row) -> some View {
        // Offline a time would go on counting.
        let time = isOffline ? nil : row.status == .done ? row.task.endedAt?.factoryTime : row.time
        return Button { open(.task(row.task)) } label: {
            HStack(spacing: 12) {
                VStack(alignment: .leading, spacing: 6) {
                    HStack(alignment: .firstTextBaseline, spacing: 8) {
                        Text(row.task.title).foregroundStyle(Theme.ink).frame(maxWidth: .infinity, alignment: .leading)
                        if !isLarge, let time { Text(time).font(.footnote).foregroundStyle(Theme.muted) }
                    }
                    (isLarge ? AnyLayout(VStackLayout(alignment: .leading, spacing: 4)) : AnyLayout(HStackLayout(alignment: .firstTextBaseline, spacing: 8))) {
                        if !row.marks.isEmpty { FactoryStepTrack(marks: row.marks, offline: isOffline) }
                        Text([row.ref, row.text, isLarge ? time : nil].compactMap { $0 }.joined(separator: " · "))
                            .font(.footnote.weight(row.status == .needsYou ? .semibold : .regular))
                            .foregroundStyle(row.status == .needsYou ? Theme.blockedText : Theme.muted)
                    }
                }
                Image(systemName: "chevron.right").font(.footnote.weight(.semibold)).foregroundStyle(Theme.chevron)
            }
            .multilineTextAlignment(.leading)
            .fixedSize(horizontal: false, vertical: true)
            .padding(.horizontal, 14).padding(.vertical, 12)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityLabel([row.ref, row.task.title, row.text, time].compactMap { $0 }.joined(separator: ", "))
        .accessibilityHint("Opens task details")
        .accessibilityIdentifier("factoryProject.task.\(row.ref)")
    }

    private func load() async {
        if case .failure = loaded { loaded = nil }
        let head = head
        guard let computer else { return }
        do {
            let result = try await computer.request(as: DaemonClient.self) { client in
                let tasks = try await client.factoryGraph(projectID: head.id).tasks
                guard head.state == .finished else { return (tasks, false) }
                return (tasks, try await client.factoryProjects().contains { $0.id == head.id && $0.live == true })
            }
            if !Task.isCancelled { loaded = .success(result) }
        } catch {
            if Task.isCancelled { return }
            if FactoryProjectBoard.isProjectGone(error) { projectGone() }
            else { loaded = FactoryProjectBoard.afterFailedLoad(loaded, error) }
        }
    }

    private func open(_ page: FactoryProjectPage) {
        if onDismiss != nil { ui?.detailPath.append(page) } else { model.navigation.path.append(page) }
    }

    private func projectGone() {
        showsGraph = false
        model.notices.banner = .init(tone: .info, message: "This project is gone.")
        if let onDismiss {
            onDismiss()
        } else {
            model.navigation.path = NavigationPath()
        }
        Task { await computer?.refresh() }
    }
}
