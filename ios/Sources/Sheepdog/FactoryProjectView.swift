import SheepdogKit
import SwiftUI

struct FactoryProjectView: View {
    let initialHead: FactoryProjectHead
    let computerID: String
    var leading: AnyView? = nil
    var onDismiss: (() -> Void)? = nil
    /// iPad: the voice capsule, which a pushed Board would cover.
    var dock: AnyView? = nil
    @EnvironmentObject private var model: SessionViewModel
    @Environment(SceneUI.self) private var ui: SceneUI?
    @Environment(\.horizontalSizeClass) private var sizeClass
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @State private var loaded: Result<([FactoryTask], Bool), Error>?
    @State private var boardWidth: CGFloat = 0
    @State private var pageWidth: CGFloat = 0
    @State private var draft = FactoryCoordinatorPage.Draft()
    @State private var showsGoalSheet = false
    @State private var showsGraph = false
    /// nil until the owner opens or closes the fold.
    @State private var showNotStarted: Bool?
    @State private var showDone = false

    private var computer: ComputerModel? { model.fleet.model(computerID) }
    private var head: FactoryProjectHead { computer?.factoryHeads.first { $0.id == initialHead.id } ?? initialHead }
    private var tasks: [FactoryTask] { (try? loaded?.get())?.0 ?? [] }
    private var loadID: String { "\(computer?.factoryChanges[head.id] ?? 0):\(head.state.rawValue):\(head.goal):\(head.goalUndelivered)" }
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
            if onDismiss != nil, leading != nil || pane != nil {
                DetailHeader(title: head.name, leading: { leading }, trailing: { if pane != nil, !boardIsBeside { FactoryBoardButton { open(.board) } } })
            }
            if let computer, let snapshot, let item, let pane {
                HStack(spacing: 0) {
                    FactoryCoordinatorView(head: head, pane: pane, computer: computer, status: snapshot.statusLine(of: item), draft: draft,
                                           onBoard: boardIsBeside ? nil : { open(.board) })
                        .frame(maxWidth: .infinity)
                    if boardIsBeside {
                        Rectangle().fill(Theme.line).frame(width: 1).ignoresSafeArea(edges: .bottom)
                        boardScroll.frame(maxWidth: .infinity)  // half, whatever it shows: the terminal keeps its size
                    }
                }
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
                    FactoryTaskView(task: current, projectName: head.name, projectState: head.state)
                }
            }
            .toolbar(.visible, for: .navigationBar)
        }
        .fullScreenCover(isPresented: $showsGraph) {
            let offline = if case .offline = computer?.reachability { true } else { false }
            FactoryGraphWindow(head: head, tasks: tasks, asks: (computer?.questions ?? []).filter { $0.factory?.project == head.id },
                               unreachableComputer: offline ? computer?.name : nil)
                .task(id: loadID) { await load() }  // the terminal may be under it
        }
        .sheet(isPresented: $showsGoalSheet) {
            if let computer {
                FactoryGoalSheet(head: head, computer: computer, onGone: projectGone)
            }
        }
    }

    private var boardScroll: some View {
        ScrollView {
            let name = computer?.name ?? "your computer"
            let line = computer.flatMap { c in c.snapshot.factoryList.items.first { $0.id == head.id }.map(c.snapshot.statusLine) }
            let result = try? loaded?.get(), isOffline = line?.kind == .offline
            if case let .failure(error) = loaded, !isOffline {
                let failure = FactoryProjectBoard.loadFailure(projectName: head.name, computerName: name, error: error, linkUsable: computer?.link.isUsable == true)
                VStack(spacing: 12) {
                    Text(failure.heading)
                        .font(.headline)
                        .accessibilityIdentifier("factoryProject.loadError.heading")
                    Text(failure.detail)
                        .foregroundStyle(Theme.muted)
                        .accessibilityIdentifier("factoryProject.loadError.detail")
                    Button(failure.retryLabel) { Task { await load() } }
                        .buttonStyle(PillButtonStyle(fullWidth: false)).accessibilityIdentifier("factoryProject.retry")
                }.multilineTextAlignment(.center).padding()
            } else if result != nil || isOffline, let computer {
                let (tasks, live) = result ?? ([], false)
                let board = FactoryProjectBoard(head: head, tasks: tasks, asks: computer.questions, computerName: name, live: live)
                VStack(alignment: .leading, spacing: 12) {
                    if let line { status(line, on: computer) }
                    let graph = FactoryGraphPlacement(tasks: tasks, regularWidth: isRegular)
                    FactoryHeadCard(item: board.summary, computer: computer.snapshot, dialog: nil, answer: { _, _ in }, project: board, onGone: projectGone, onGoal: { showsGoalSheet = true },
                                    onSettings: { open(.settings) }, onGraph: graph == .button ? { showsGraph = true } : nil)
                    let layout = boardLayout.sideBySide && graph == .card
                        ? AnyLayout(HStackLayout(alignment: .top, spacing: 16))
                        : AnyLayout(VStackLayout(alignment: .leading, spacing: 12))
                    if result != nil { layout {
                        tasksSection(board, on: computer)
                            .frame(width: graph == .card ? boardLayout.listWidth : nil, alignment: .leading)
                        if graph == .card {
                            FactoryTaskGraphView(tasks: tasks, asks: board.openAsks, onSelect: { open(.task($0)) }, onFullScreen: { showsGraph = true })
                        }
                    } }
                }
                .frame(maxWidth: isRegular ? .infinity : 660, alignment: .leading)
                .padding(16)
                .accessibilityElement(children: .contain).accessibilityIdentifier("factoryProject.board")
            } else {
                ProgressView(FactoryProjectBoard.loadingMessage(projectName: head.name, computerName: name)).padding()
            }
        }
        .scrollDismissesKeyboard(.interactively)
        .background(Theme.surface)
        .navigationTitle(head.name)
        .navigationBarTitleDisplayMode(.inline)
        .onGeometryChange(for: CGFloat.self) { $0.size.width.rounded() } action: { boardWidth = $0 }
        .task(id: loadID) { await load() }
    }

    private func tasksSection(_ board: FactoryProjectBoard, on computer: ComputerModel) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            if !board.openAsks.isEmpty {
                Text(board.asksHeading).font(.headline).foregroundStyle(Theme.blockedText)
                    .accessibilityAddTraits(.isHeader)
            }
            FactoryAskCards(asks: board.openAsks, computer: computer)
            Text("Tasks").font(.headline).accessibilityAddTraits(.isHeader)
            if board.isEmptyTasks {
                Text(board.emptyTasksHeading)
                    .accessibilityIdentifier("factoryProject.emptyTasks.heading")
                Text(board.emptyTasksDetail)
                    .foregroundStyle(Theme.muted)
                    .accessibilityIdentifier("factoryProject.emptyTasks.detail")
            } else {
                taskCard(board)
            }
        }
    }

    /// One card: the tasks under way by stage, then the two folds.
    private func taskCard(_ board: FactoryProjectBoard) -> some View {
        VStack(alignment: .leading, spacing: 0) {
            ForEach(board.activeGroups, id: \.stage) { group in
                if group.stage != board.activeGroups.first?.stage { Divider() }
                Text("\(group.label) \(group.tasks.count)").font(.subheadline.weight(.semibold))
                    .foregroundStyle(group.isAlert ? Theme.blockedText : Theme.muted).accessibilityAddTraits(.isHeader)
                    .padding(.horizontal, 12).padding(.top, 10)
                ForEach(group.tasks, content: row)
            }
            if !board.notStartedTasks.isEmpty {
                if !board.activeGroups.isEmpty { Divider() }
                let shown = showNotStarted ?? board.opensNotStarted
                SectionFoldRow(title: board.notStartedFoldLabel, expanded: shown, identifier: "factoryProject.notStartedFold") { showNotStarted = !shown }
                    .padding(.horizontal, 12)
                if shown { ForEach(board.notStartedTasks, content: row) }
            }
            if !board.doneTasks.isEmpty {
                if !board.activeGroups.isEmpty || !board.notStartedTasks.isEmpty { Divider() }
                SectionFoldRow(title: board.doneFoldLabel, expanded: showDone, identifier: "factoryProject.doneFold") { showDone.toggle() }
                    .padding(.horizontal, 12)
                if showDone { ForEach(board.doneTasks, content: row) }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Theme.card, in: .rect(cornerRadius: Theme.Radius.card))
        .overlay(RoundedRectangle(cornerRadius: Theme.Radius.card).strokeBorder(Theme.line))
    }

    private func row(_ row: FactoryProjectBoard.Row) -> some View {
        Button { open(.task(row.task)) } label: {
            HStack(spacing: 8) {
                VStack(alignment: .leading, spacing: 2) {
                    Text("\(Text(row.ref).font(.footnote.monospaced()).foregroundStyle(Theme.muted)) \(Text(row.task.title).fontWeight(.semibold))")
                    Text(row.reason).font(.footnote)
                }
                .multilineTextAlignment(.leading)
                Spacer(minLength: 0)
                Image(systemName: "chevron.right").font(.footnote.weight(.semibold)).foregroundStyle(Theme.chevron).accessibilityHidden(true)
            }
            .font(.subheadline).padding(.horizontal, 12).padding(.vertical, 8).frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityHint("Opens task details")
        .accessibilityIdentifier("factoryProject.task.\(row.ref)")
    }

    /// What the card under it does not say already.
    @ViewBuilder private func status(_ line: FactoryStatusLine, on computer: ComputerModel) -> some View {
        if [.offline, .question].contains(line.kind) {
            Text(line.text).font(.subheadline.weight(.semibold))
                .foregroundStyle(line.isAmber ? Theme.blockedText : Theme.muted)
                .accessibilityIdentifier("factoryProject.boardStatus")
        }
        if line.kind == .offline {
            Button("Try again") { computer.retry() }
                .buttonStyle(PillButtonStyle(fullWidth: false)).accessibilityIdentifier("factoryProject.reconnect")
        }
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
            else if (try? loaded?.get()) == nil { loaded = .failure(error) }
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
