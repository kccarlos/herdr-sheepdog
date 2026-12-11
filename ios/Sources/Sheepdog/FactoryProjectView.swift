import SheepdogKit
import SwiftUI

struct FactoryProjectView: View {
    let initialHead: FactoryProjectHead
    let computerID: String
    var leading: AnyView? = nil
    var onDismiss: (() -> Void)? = nil
    @EnvironmentObject private var model: SessionViewModel
    @Environment(SceneUI.self) private var ui: SceneUI?
    @Environment(\.horizontalSizeClass) private var sizeClass
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @State private var loaded: Result<([FactoryTask], Bool), Error>?
    @State private var boardWidth: CGFloat = 0
    @State private var draft = FactoryCoordinatorPage.Draft()
    @State private var showsGoalSheet = false
    @State private var showDone = false

    private var computer: ComputerModel? { model.fleet.model(computerID) }
    private var head: FactoryProjectHead { computer?.factoryHeads.first { $0.id == initialHead.id } ?? initialHead }
    private var isRegular: Bool { sizeClass == .regular }
    private var boardLayout: FactoryBoardLayout {
        .init(
            isRegular: isRegular,
            isAccessibilitySize: dynamicTypeSize.isAccessibilitySize,
            availableWidth: boardWidth
        )
    }

    var body: some View {
        let snapshot = computer?.snapshot
        let item = snapshot?.factoryList.items.first { $0.id == head.id }
        let pane = snapshot?.coordinatorPane(of: head.id)
        VStack(spacing: 0) {
            if onDismiss != nil, leading != nil || pane != nil {
                DetailHeader(title: head.name, leading: { leading }, trailing: { if pane != nil { FactoryBoardButton { open(.board) } } })
            }
            if let computer, let snapshot, let item, let pane {
                FactoryCoordinatorView(head: head, pane: pane, computer: computer, status: snapshot.statusLine(of: item), draft: draft) { open(.board) }
            } else {
                boardScroll
            }
        }
        .toolbar(onDismiss == nil ? .visible : .hidden, for: .navigationBar)
        .navigationDestination(for: FactoryProjectPage.self) { page in
            Group {
                switch page {
                case .board:
                    boardScroll
                case .settings:
                    FactorySettingsView(initialHead: head, computerID: computerID, onGone: projectGone)
                case let .task(pushed):
                    let current = (try? loaded?.get())?.0.first { $0.ref == pushed.ref } ?? pushed
                    FactoryTaskView(task: current, projectName: head.name, projectState: head.state)
                }
            }
            .toolbar(.visible, for: .navigationBar)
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
            if case let .failure(error) = loaded {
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
            } else if case let .success((tasks, live)) = loaded, let computer {
                let board = FactoryProjectBoard(head: head, tasks: tasks, asks: computer.questions, computerName: name, live: live)
                VStack(alignment: .leading, spacing: 12) {
                    if let item = computer.snapshot.factoryList.items.first(where: { $0.id == head.id }) {
                        status(computer.snapshot.statusLine(of: item), on: computer)
                    }
                    FactoryHeadCard(item: board.summary, computer: computer.snapshot, dialog: nil, answer: { _, _ in }, project: board, onGone: projectGone, onGoal: { showsGoalSheet = true }, onSettings: { open(.settings) })
                    let showsGraph = isRegular && tasks.count > 1
                    let layout = boardLayout.sideBySide && showsGraph
                        ? AnyLayout(HStackLayout(alignment: .top, spacing: 16))
                        : AnyLayout(VStackLayout(alignment: .leading, spacing: 12))
                    layout {
                        tasksSection(board, on: computer)
                            .frame(width: showsGraph ? boardLayout.listWidth : nil, alignment: .leading)
                        if showsGraph {
                            FactoryTaskGraphView(tasks: tasks, asks: board.openAsks) { open(.task($0)) }
                        }
                    }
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
        .task(id: "\(computer?.factoryChanges[head.id] ?? 0):\(head.state.rawValue):\(head.goal):\(head.goalUndelivered)") { await load() }
    }

    private func tasksSection(_ board: FactoryProjectBoard, on computer: ComputerModel) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            if !board.openAsks.isEmpty {
                Text(board.asksHeading).font(.headline).foregroundStyle(Theme.blockedText)
                    .accessibilityAddTraits(.isHeader)
            }
            ForEach(board.openAsks, id: \.id) { ask in
                ApprovalCardView(card: .init(pending: ask, phase: computer.phase(ask.id)),
                                 idPrefix: "question.\(ask.id)") {
                    computer.answer(question: ask.id, option: $0)
                }
            }
            Text("Tasks").font(.headline).accessibilityAddTraits(.isHeader)
            if board.isEmptyTasks {
                Text(board.emptyTasksHeading)
                    .accessibilityIdentifier("factoryProject.emptyTasks.heading")
                Text(board.emptyTasksDetail)
                    .foregroundStyle(Theme.muted)
                    .accessibilityIdentifier("factoryProject.emptyTasks.detail")
            }
            ForEach(board.activeGroups, id: \.stage) { group in
                Text("\(group.label) \(group.tasks.count)").font(.subheadline.weight(.semibold))
                    .foregroundStyle(group.isAlert ? Theme.blockedText : Theme.muted).accessibilityAddTraits(.isHeader)
                ForEach(group.tasks, content: row)
            }
            if !board.doneTasks.isEmpty {
                Button { showDone.toggle() } label: {
                    HStack(spacing: 6) {
                        Text(board.doneFoldLabel).font(.subheadline.weight(.semibold))
                        Spacer()
                        Image(systemName: "chevron.right").font(.footnote.weight(.semibold))
                            .rotationEffect(.degrees(showDone ? 90 : 0)).accessibilityHidden(true)
                    }
                    .foregroundStyle(Theme.muted).frame(minHeight: 44).contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityValue(showDone ? "Shown" : "Hidden").accessibilityIdentifier("factoryProject.doneFold")
                if showDone { ForEach(board.doneTasks, content: row) }
            }
        }
    }

    private func row(_ row: FactoryProjectBoard.Row) -> some View {
        HStack(spacing: 8) {
            VStack(alignment: .leading, spacing: 4) {
                Text("\(row.ref) \(row.task.title)").fontWeight(.semibold).accessibilityAddTraits(.isButton).accessibilityHint("Opens task details").accessibilityAction { open(.task(row.task)) }
                Text(row.stepSummary).accessibilityValue(row.stepPosition ?? "")
                if let why = row.whyWaiting { Text(why).foregroundStyle(Theme.muted) }
                if let run = row.runLine { Text(run).foregroundStyle(Theme.muted) }
                if let decision = row.lastDecisionLine { Text(decision).foregroundStyle(Theme.muted) }
            }
            Spacer(minLength: 0)
            Image(systemName: "chevron.right").font(.footnote.weight(.semibold)).foregroundStyle(Theme.chevron).accessibilityHidden(true)
        }
        .font(.subheadline).padding(10).frame(maxWidth: .infinity, alignment: .leading)
        .background(Theme.card, in: .rect(cornerRadius: Theme.Radius.card))
        .contentShape(Rectangle())
        .onTapGesture { open(.task(row.task)) }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("factoryProject.task.\(row.ref)")
    }

    /// What the card under it does not say already.
    @ViewBuilder private func status(_ line: FactoryStatusLine, on computer: ComputerModel) -> some View {
        if [.offline, .question, .prompt].contains(line.kind) {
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
        model.notices.banner = .init(tone: .info, message: "This project is gone.")
        if let onDismiss {
            onDismiss()
        } else {
            model.navigation.path = NavigationPath()
        }
        Task { await computer?.refresh() }
    }
}
