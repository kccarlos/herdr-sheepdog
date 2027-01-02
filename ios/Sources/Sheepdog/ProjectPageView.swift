import SheepdogKit
import SwiftUI

/// A project's page: a conversation with its lead. One line under the title says how it stands and opens
/// the threads; a result is the only card in the text; what needs the owner stands over the field, one
/// at a time. On iPad the threads and notes stand beside it where there is room.
struct ProjectPageView: View {
    let route: ProjectRoute
    /// On iPad the page is the detail, with a header of its own; nil on iPhone.
    var detail: Detail?

    struct Detail {
        /// Show sidebar, when the sidebar is hidden.
        var leading: AnyView?
        /// The sidebar has the voice bar.
        var sidebarHasVoice: Bool
        /// The project is gone, or was archived.
        var leave: () -> Void
    }

    enum Sheet: Identifiable, Hashable {
        case thread(String), suggestion(String), notes, settings

        var id: Self { self }
    }

    @EnvironmentObject private var model: SessionViewModel
    @Environment(SceneUI.self) private var ui
    @Environment(\.sceneID) private var sceneID
    @Environment(\.scenePhase) private var scenePhase
    @Environment(\.dynamicTypeSize) private var textSize
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Environment(\.openAgentWindow) private var openWindow
    @Environment(\.reportMisread) private var reportMisread
    @Environment(\.editActions) private var editActions
    @Environment(\.ownWords) private var ownWords
    @Environment(\.dismiss) private var dismiss
    /// The reader wants the side column, where there is room for it.
    @AppStorage("project.sideColumn") private var wantsColumn = true
    /// What this window had open on the last project.
    @SceneStorage("project.detail") private var remembered = ""
    @State private var threadsOpen = false
    @State private var sheet: Sheet?
    /// Runs when the sheet has closed: a push under a closing sheet is lost.
    @State private var afterSheet: (() -> Void)?
    @State private var confirmsFresh = false
    @State private var voiceBar = false
    /// A picture or a file is on its way: the message waits for its path.
    @State private var attaching = false
    @State private var size = CGSize.zero
    @State private var askHeight: CGFloat = 0
    @State private var threadsHeight: CGFloat = 0
    @FocusState private var focused: Bool
    @AccessibilityFocusState private var titleFocused: Bool
    @AccessibilityFocusState private var cardFocused: Bool

    private var page: ProjectPageModel { model.projectPages.page(route, model) }
    private var inText: Bool { textSize.isAccessibilitySize }
    /// What this window has open: iPad only, on iPhone it is a sheet.
    private var place: ProjectDetailPlace { page.place(sceneID) }
    private var columns: ProjectColumns {
        // Before its width is known nothing stands beside it.
        guard detail != nil, size.width > 0 else { return .conversation }
        return .of(width: size.width, isLarge: inText, isOpen: place.item != nil, wantsAside: wantsColumn && !page.isEmpty)
    }
    private var name: String { page.head?.name ?? "Project" }

    var body: some View {
        Group {
            if page.isGone {
                gone
            } else if let detail {
                let columns = columns
                ZStack(alignment: .topTrailing) {
                    // Always the same view, only narrower or covered: it keeps its place, its words and the keyboard.
                    VStack(spacing: 0) {
                        header(detail).modifier(ProjectGoneUnder(isOn: columns == .detail))
                        HStack(spacing: 0) {
                            conversation
                            if columns == .aside {
                                Rectangle().fill(Theme.line).frame(width: 1)
                                ProjectSideColumn(page: page, openThread: { show(.thread($0)) }, openNotes: { sheet = .notes })
                                    .frame(width: ProjectColumns.asideWidth)
                            }
                        }
                    }
                    .padding(.trailing, columns.detailWidth ?? 0)
                    .modifier(ProjectCovered(isOn: columns == .detail))
                    if size.width > 0, let item = place.item { opened(item, detail) }
                }
            } else {
                conversation
                    .navigationTitle(name)
                    .navigationBarTitleDisplayMode(.inline)
                    .toolbar { ToolbarItem(placement: .topBarTrailing) { menu(size: nil) } }
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Theme.surface)
        .onGeometryChange(for: CGSize.self) { $0.size } action: { size = $0 }
        .modifier(CallPageReport(pane: page.head?.lead.paneID ?? "", computer: model.other(than: route.computerID), asker: page.asker, hosts: !page.isGone))
        .modifier(ProjectPageLife(page: page, route: route, inText: inText, hasColumn: columns == .aside, isInFront: scenePhase == .active))
        .onChange(of: inText, initial: true) { page.chat.projectActions = rowActions }
        .onChange(of: route, initial: true) { remember() }
        .onChange(of: place.item) { if detail != nil { remembered = ProjectDetailMemory(route, place.item).text } }
        .onChange(of: columns == .detail) { if columns == .detail { focused = false } }
        .onChange(of: model.voice.wantsConnection) { if !model.voice.wantsConnection { voiceBar = false } }
        .sheet(item: $sheet, onDismiss: { afterSheet?(); afterSheet = nil }) { sheet in
            presented(sheet).presentationSizing(.form)
        }
        .confirmationDialog("Start a fresh lead?", isPresented: $confirmsFresh, titleVisibility: .visible) {
            Button("Start a fresh lead") { Task { await page.act(.freshLead) } }.accessibilityIdentifier("project.fresh.confirm")
            Button("Cancel", role: .cancel) {}
        } message: {
            Text("The lead of now ends. A new one reads the goal, the results and the notes, and goes on from here. The threads keep working.")
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("project.page.\(route.id)")
    }

    // MARK: - What is open on iPad

    /// A thread or a suggestion: a sheet on iPhone, on iPad beside the conversation or in its place.
    private func show(_ item: ProjectDetailPlace.Item) {
        guard detail != nil else {
            sheet = switch item {
            case let .thread(id): .thread(id)
            case let .suggestion(id): .suggestion(id)
            }
            return
        }
        threadsOpen = false
        place.open(item)
        // Its question is the one over the field then, but not in the middle of an answer.
        if case let .thread(id) = page.shown(item), page.writesTo == nil { page.bringForward(id) }
    }

    /// Turning the iPad makes this view anew, the app can have been closed, and another project can have been open.
    private func remember() {
        guard detail != nil else { return }
        let last = ProjectDetailMemory(remembered)
        if last?.route != route {
            place.restore(nil)
            remembered = ProjectDetailMemory(route, nil).text
        } else if place.item == nil, !DebugLaunch.resetState {
            place.restore(last?.item)
        }
    }

    private func opened(_ item: ProjectDetailPlace.Item, _ detail: Detail) -> some View {
        let width = columns.detailWidth, shown = page.shown(item)
        let fade = AnyTransition.opacity.animation(reduceMotion ? nil : .easeOut(duration: 0.15))
        return VStack(spacing: 0) {
            if width == nil {
                ProjectBackBar(name: name, leading: detail.leading, needsYou: page.asksBesides(item)) { place.close() }
                if model.notices.banner != nil { SessionBanners().padding(.vertical, 8) }
                offlineBar
            }
            ZStack {
                itemPage(shown, width == nil ? .alone(place) : .beside(place)).id(shown).transition(fade)
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            if width == nil { CallPageBar(besides: shownAsks).padding(.horizontal, 12).padding(.bottom, 6) }
        }
        .background(Theme.surface)
        .background { ProjectEscape(act: escape) }
        .overlay(alignment: .leading) { if width != nil { Rectangle().fill(Theme.line).frame(width: 1) } }
        .frame(width: width)
        .gesture(ProjectEdgePan(isOn: width == nil) { place.close() })
        .transition(fade)
    }

    /// The nearest thing first.
    private func escape() {
        if columns.detailWidth != nil, page.writesTo != nil { page.stopWriting() } else { place.close() }
    }

    /// Its page, in a sheet or in the place on iPad.
    @ViewBuilder private func itemPage(_ item: ProjectDetailPlace.Item, _ look: ProjectPageLook) -> some View {
        switch item {
        case let .thread(id):
            ProjectThreadPage(page: page, threadID: id, look: look, open: { mode in leavePage { open(id, mode) } }, close: closePage) {
                page.stopWriting()
                page.bringForward(id)
                cardFocused = true
            }
        case let .suggestion(id):
            ProjectBriefPage(page: page, itemID: id, look: look, write: { words in
                // Beside the conversation it can stay.
                if columns.detailWidth != nil { begin(words) } else { leavePage(closing: true) { begin(words) } }
            }, openThread: { show(.thread($0)) })
        }
    }

    private func closePage() {
        if detail == nil { sheet = nil } else { place.close() }
    }

    /// Does this where the page is out of the way: a push or the keyboard under a closing sheet is lost.
    private func leavePage(closing: Bool = false, _ act: @escaping () -> Void) {
        if detail == nil {
            afterSheet = act
            sheet = nil
        } else if closing {
            place.close()
            Task {
                // The field takes no keyboard while it is covered.
                try? await Task.sleep(for: .milliseconds(100))
                act()
            }
        } else {
            act()
        }
    }

    // MARK: - The header on iPad

    private func header(_ detail: Detail) -> some View {
        let lineInHeader = columns.hasLineInHeader
        return HStack(spacing: 12) {
            if let leading = detail.leading { leading }
            Text(name)
                .font(.headline)
                .foregroundStyle(Theme.ink)
                .lineLimit(1)
                .accessibilityAddTraits(.isHeader)
                .accessibilityFocused($titleFocused)
                .onChange(of: place.returnsTo) { if place.returnsTo == ProjectDetailPlace.title { titleFocused = true } }
            // Offline the line over the conversation says more than what was true last.
            if lineInHeader, model.offlineLine(route.computerID) == nil, let head = page.head {
                ProjectLineWords(head: head, stopping: page.stoppingLine)
                    .accessibilityElement(children: .combine)
                    .accessibilityIdentifier("project.status")
            }
            Spacer(minLength: 8)
            if size.width >= ProjectColumns.withAside, !inText, !page.isEmpty, place.item == nil {
                Button {
                    withAnimation(reduceMotion ? nil : Theme.ease) { wantsColumn.toggle() }
                    threadsOpen = false
                } label: {
                    Image(systemName: "sidebar.right")
                        .font(.system(size: 18))
                        .foregroundStyle(Theme.ink)
                        .frame(width: 44, height: 44)
                        .contentShape(Circle())
                        .hoverEffect()
                }
                .buttonStyle(.plain)
                .accessibilityLabel(wantsColumn ? "Hide the side column" : "Show the side column")
                .accessibilityIdentifier("project.column")
            }
            menu(size: 18)
        }
        .padding(.leading, detail.leading == nil ? 20 : 10)
        .padding(.trailing, 10)
        .frame(minHeight: 52)
        .overlay(alignment: .bottom) { Rectangle().fill(Theme.line).frame(height: 1) }
        .dynamicTypeSize(...DynamicTypeSize.xxxLarge)
    }

    // MARK: - The conversation

    private var conversation: some View {
        VStack(spacing: 0) {
            if model.notices.banner != nil { SessionBanners().padding(.top, 8) }
            if !page.isEmpty, model.offlineLine(route.computerID) != nil {
                offlineBar
            } else if !columns.hasLineInHeader, !page.isEmpty {
                line
            }
            ZStack(alignment: .top) {
                Group {
                    if page.isEmpty, let head = page.head {
                        EmptyProjectView(head: head, computerName: page.computer?.name ?? "", canSend: trouble == nil) { page.begin($0) }
                    } else {
                        text
                    }
                }
                .accessibilityHidden(threadsOpen)
                .environment(\.chatIsCovered, threadsOpen || columns == .detail)
                if threadsOpen { threads }
            }
            .frame(maxHeight: .infinity)
            .clipped()
            VStack(spacing: 8) {
                if !inText { waiting.padding(.horizontal, 10) }
                CallPageBar(besides: shownAsks).padding(.horizontal, 12)
                beginNote
                foot
            }
            .frame(maxWidth: 708)
            .frame(maxWidth: .infinity)
            .padding(.top, 8)
            .modifier(ProjectGoneUnder(isOn: columns == .detail))
        }
        .frame(maxWidth: .infinity)
    }

    @ViewBuilder private var offlineBar: some View {
        if let offline = model.offlineLine(route.computerID) {
            OfflineBar(line: offline, asOf: model.offline.flock(route.computerID)?.asOf,
                       open: route.computerID == model.currentComputerID ? { model.presentation.present(.connection) } : nil) { model.perform($0, on: route.computerID) }
        }
    }

    /// What of a call's list stands on this page: one at a time, the rest behind "1 of 2".
    private var shownAsks: Set<String> {
        let other = model.other(than: route.computerID)
        return Set(page.queue.map { ask in
            switch ask {
            case let .permission(question, _, _): other.map { RemoteQuestion.id(computer: $0, question: question.id) } ?? question.id
            case let .decision(decision): VoiceCallAsk.decisionID(computerID: route.computerID, projectID: route.id, decision.n)
            }
        })
    }

    /// Why the first message cannot be sent now. Later ones wait in the conversation, as everywhere.
    private var trouble: StartComputer? {
        guard page.isEmpty, let computer = model.startComputers(.project).computer(route.computerID), computer.reason != nil else { return nil }
        return computer
    }

    /// Over the field of a project that has not started.
    @ViewBuilder private var beginNote: some View {
        if page.isEmpty, page.head?.archived == false {
            if let trouble, let reason = trouble.reason {
                TroubleNote(symbol: TroubleNote.symbol(reason), title: reason.title(trouble.name),
                            text: reason == .connecting ? nil : "You can write now and send when it is back.")
                    .modifier(OverField())
                    .accessibilityIdentifier("project.begin.offline")
            } else if let why = page.startError {
                TroubleNote(symbol: "exclamationmark.triangle", title: page.startTitle, text: why)
                    .modifier(OverField())
                    .accessibilityIdentifier("project.begin.failed")
            }
        }
    }

    private struct OverField: ViewModifier {
        func body(content: Content) -> some View {
            content
                .padding(.horizontal, 16)
                .padding(.top, 10)
                .overlay(alignment: .top) { Rectangle().fill(Theme.line).frame(height: 1) }
        }
    }

    @ViewBuilder private var text: some View {
        // While the computer is still being reached, the chat says that it is on its way.
        if page.detail == nil, let problem = page.problem, page.computer?.reachability != .connecting {
            ContentUnavailableView {
                Label("The project could not be read", systemImage: "exclamationmark.triangle")
            } description: {
                Text(problem)
            } actions: {
                Button("Try again") { Task { await page.store?.read(route.id) } }.accessibilityIdentifier("project.retry")
            }
        } else {
            AgentChatView(
                chat: page.chat, source: model.projectChatSource(route), agent: "The lead", isWorking: page.head?.lead.state == .working,
                needsTerminal: nil, terminalShows: false, openTerminal: {}, noChat: {},
                files: model.browserServices(scope: .agent(paneID: page.head?.lead.paneID ?? ""), changesPane: nil, computer: model.other(than: route.computerID)),
                folderName: page.head.map { FilePath.name(of: $0.folder) } ?? name, isProject: true, offline: model.offlineLine(route.computerID), quote: quote
            )
        }
    }

    private func quote(_ words: String) {
        page.stopWriting()
        page.draft?.quote(words)
        focused = true
    }

    /// Once: what it needs is read when a row is tapped or drawn, never kept.
    private var rowActions: ProjectRowActions {
        let page = page, place = place
        return ProjectRowActions(
            openThread: { show(.thread($0)) },
            openSuggestion: { show(.suggestion($0)) },
            isOpen: { item in place.item.map { page.isSame($0, item) } ?? false },
            comesFrom: { place.tapped = $0 },
            returnsTo: { place.returnsTo },
            tick: { page.tick($0, $1) },
            start: { page.start($0) },
            openTerminal: { openTerminal(of: $0) },
            leadTerminal: {
                guard let run = page.head?.lead.run, page.pane(of: run) != nil else { return nil }
                return { openTerminal(of: run) }
            },
            openNotes: { sheet = .notes },
            held: { page.held($0) },
            heldError: { page.heldError },
            tryAgain: { page.tryAgain($0) },
            promise: { PushCoordinator.shared.promise },
            turnOn: { Task { await PushCoordinator.shared.turnOn() } },
            ask: {
                AnyView(waiting
                    .modifier(CallCardSays())
                    .environmentObject(model)
                    .environment(\.reportMisread, reportMisread)
                    .environment(\.editActions, editActions)
                    .environment(\.ownWords, ownWords))
            }
        )
    }

    // MARK: - The line, and the threads under it

    private var line: some View {
        Button { showThreads(!threadsOpen) } label: {
            HStack(spacing: 10) {
                if let head = page.head { ProjectLineWords(head: head, stopping: page.stoppingLine) }
                Spacer(minLength: 8)
                Image(systemName: "chevron.down")
                    .font(.footnote.weight(.semibold))
                    .foregroundStyle(Theme.muted)
                    .rotationEffect(.degrees(threadsOpen ? 180 : 0))
            }
            .padding(.horizontal, 16)
            .frame(maxWidth: .infinity, minHeight: 46)
            .contentShape(Rectangle())
        }
        .buttonStyle(UndimmedButtonStyle())
        .overlay(alignment: .bottom) { Rectangle().fill(Theme.line).frame(height: 1) }
        .accessibilityElement(children: .combine)
        .accessibilityValue(threadsOpen ? "Open" : "Closed")
        .accessibilityHint(threadsOpen ? "Hides the threads" : "Shows the threads")
        .accessibilityAddTraits(.isButton)
        .accessibilityIdentifier("project.status")
    }

    private func showThreads(_ open: Bool) {
        focused = false
        withAnimation(reduceMotion ? nil : Theme.ease) { threadsOpen = open }
    }

    /// Over the text, so that the place the reader was at does not move.
    private var threads: some View {
        ZStack(alignment: .top) {
            Color.black.opacity(0.001)
                .contentShape(Rectangle())
                .onTapGesture { showThreads(false) }
                .accessibilityHidden(true)
            ScrollView {
                VStack(spacing: 0) {
                    ProjectThreadRows(page: page) { id in
                        showThreads(false)
                        show(.thread(id))
                    }
                    Button {
                        showThreads(false)
                        sheet = .notes
                    } label: {
                        HStack(spacing: 10) {
                            Image(systemName: "doc.text").font(.subheadline).frame(minWidth: 18)
                            Text("Results and notes").font(.subheadline)
                            Spacer(minLength: 8)
                            Image(systemName: "chevron.right").font(.footnote.weight(.semibold)).foregroundStyle(Theme.chevron)
                        }
                        .foregroundStyle(Theme.muted)
                        .frame(minHeight: 52)
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(UndimmedButtonStyle())
                    .accessibilityIdentifier("project.notes")
                }
                .padding(.horizontal, 16)
                .padding(.vertical, 4)
                .frame(maxWidth: 712)
                .frame(maxWidth: .infinity)
                .onGeometryChange(for: CGFloat.self) { $0.size.height.rounded(.up) } action: { threadsHeight = $0 }
            }
            .scrollBounceBehavior(.basedOnSize)
            .frame(height: min(max(threadsHeight, 60), max(200, size.height * 0.62)))
            .background(Theme.surface.shadow(.drop(color: .black.opacity(0.14), radius: 12, y: 6)))
            // In the dark nobody sees the shadow.
            .overlay(alignment: .bottom) { Rectangle().fill(Theme.line).frame(height: 1) }
            .accessibilityElement(children: .contain)
            .accessibilityIdentifier("project.threads")
        }
        .transition(reduceMotion ? .identity : .move(edge: .top).combined(with: .opacity))
        .accessibilityAction(.escape) { showThreads(false) }
    }

    // MARK: - What waits for the owner

    /// One question, or why the project does not go on. The question wins.
    @ViewBuilder private var waiting: some View {
        let queue = page.queue
        let front = ProjectFront(writing: page.writesTo, asked: page.asked(queue),
                                 notice: page.detail.flatMap { ProjectNotice($0, notifies: PushCoordinator.shared.promise == .tells) })
        // Nothing takes no room, not even the space over the field.
        if front != .nothing || page.actError != nil {
            VStack(spacing: 8) {
                if let error = page.actError, !front.saysFailedActItself { failedAct(error) }
                card(front, queue)
            }
        }
    }

    /// An act of the menu that did not work.
    private func failedAct(_ error: String) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: 8) {
            Text(error).font(.footnote).foregroundStyle(Theme.danger).fixedSize(horizontal: false, vertical: true)
                .accessibilityIdentifier("project.error")
            Spacer(minLength: 8)
            ProjectTextButton("OK") { page.forgetError() }
        }
        .padding(.horizontal, 10)
    }

    @ViewBuilder private func card(_ front: ProjectFront, _ queue: [ProjectAsk]) -> some View {
        switch front {
        case let .writing(decision):
            ProjectAnswerBar(question: decision.text, error: answerError(decision)) {
                page.stopWriting()
                focused = false
            }
        case let .ask(ask, place):
            let showNext: (() -> Void)? = queue.count > 1
                ? {
                    withAnimation(Theme.ease(reduceMotion: reduceMotion)) { page.showNext(queue) }
                    if inText { page.chat.show(.question) }
                }
                : nil
            capped {
                switch ask {
                case let .decision(decision):
                    ProjectDecisionCard(
                        decision: decision, meta: place, answering: page.answering, error: answerError(decision), next: showNext,
                        writeOwn: {
                            page.write(to: decision)
                            focused = true
                        },
                        dismiss: { page.dismiss(decision) },
                        choose: { page.choose(decision, option: $0) }
                    )
                case let .permission(question, run, title):
                    let card = model.projectCard(question, name: title ?? "The lead", on: route.computerID)
                    let current = model.currentComputerID
                    ApprovalCardView(
                        card: card, idPrefix: "project.permission", meta: place ?? question.createdAt.map { Agent.duration(Date().timeIntervalSince($0)) },
                        questionLines: inText ? nil : QuestionPresentation.questionLines, computer: model.other(than: route.computerID),
                        openAsker: run.map { run in { show(.thread(run)) } }, askerLabel: title.map { "Open the thread \($0)" }, showNext: showNext,
                        answer: { model.answer(question: card.pending.id, options: $0, on: current) }
                    )
                }
            }
            .modifier(StandsStill(mark: SettleMark(id: ask.id)))
            .id(ask.id)
            .accessibilityFocused($cardFocused)
            .transition(reduceMotion ? .opacity : .offset(y: 16).combined(with: .opacity))
            .onAppear { announce(ask) }
        case let .notice(notice):
            ProjectNoticeCard(notice: notice, busy: page.isActing, error: page.actError, act: act)
                .transition(.opacity)
        case .nothing:
            EmptyView()
        }
    }

    /// A long question scrolls; the text above keeps its room.
    @ViewBuilder private func capped<Card: View>(@ViewBuilder _ card: () -> Card) -> some View {
        if inText {
            card()
        } else {
            let most = max(180, size.height * 0.58)
            ScrollView {
                card()
                    .onGeometryChange(for: CGFloat.self) { $0.size.height.rounded(.up) } action: { askHeight = $0 }
                    .padding(.vertical, 2)
            }
            .scrollBounceBehavior(.basedOnSize)
            .scrollClipDisabled(askHeight <= most)
            .frame(height: min(max(askHeight, 1) + 4, most))
        }
    }

    private func answerError(_ decision: ProjectDecision) -> String? {
        page.answerError.flatMap { $0.n == decision.n ? $0.text : nil }
    }

    private func announce(_ ask: ProjectAsk) {
        switch ask {
        case let .decision(decision): AccessibilityNotification.Announcement("The lead asks you. \(decision.text)").post()
        case let .permission(question, _, title): AccessibilityNotification.Announcement("\(title ?? "The lead") needs your answer. \(question.displaySummary)").post()
        }
    }

    private func act(_ action: ProjectNotice.Action) {
        switch action {
        case .goOn: Task { await page.act(.goOn) }
        case .reopen: Task { await page.act(.reopenLead) }
        case .fresh: Task { await page.act(.freshLead) }
        case .unarchive: Task { await page.act(.archive(false)) }
        case let .terminal(run): openTerminal(of: run)
        }
    }

    // MARK: - The field

    /// The voice bar takes the field's place while it is used; its keyboard button brings the field back.
    private var showsVoiceBar: Bool {
        // In a call Sheepdog is on hold: the call's row stands over the field instead.
        voiceBar && model.voice.wantsConnection && detail?.sidebarHasVoice != true && !model.calls.core.isActive
    }

    @ViewBuilder private var foot: some View {
        Group {
            if showsVoiceBar {
                SessionCapsule(menus: SessionMenus(model: model, ui: ui, scenes: .shared, sceneID: sceneID), onType: {
                    voiceBar = false
                    focused = true
                })
                .padding(.horizontal, 12)
            } else if let decision = page.writesTo {
                composer(page.answerDraft, placeholder: "Your answer", sending: page.answering?.n == decision.n, attaches: false) { page.answerInOwnWords() }
            } else if case let .closed(words) = page.field {
                Text(words)
                    .foregroundStyle(Theme.mutedOnFill)
                    .frame(maxWidth: .infinity, minHeight: 46, alignment: .leading)
                    .padding(.horizontal, 17)
                    .background(Theme.fill, in: RoundedRectangle(cornerRadius: 23, style: .continuous))
                    .padding(.horizontal, 12)
                    .accessibilityIdentifier("project.composer.closed")
            } else if let draft = page.draft {
                composer(draft, placeholder: inText || page.isEmpty ? "Message" : ProjectField.placeholder, sending: false, attaches: true,
                         // The first message is the goal, and as long as one.
                         sendOff: trouble != nil || (page.isEmpty && draft.text.trimmingCharacters(in: .whitespacesAndNewlines).count > Projects.goalLimit)) { page.send(draft.text) }
            }
        }
        .dynamicTypeSize(...DynamicTypeSize.accessibility2)
        .padding(.bottom, 6)
    }

    private func composer(_ draft: PromptDraft, placeholder: String, sending: Bool, attaches: Bool, sendOff: Bool = false, send: @escaping () -> Void) -> some View {
        TerminalComposer(
            text: Bindable(draft).text, placeholder: placeholder, enabled: !sending, sending: sending, canStop: false,
            focused: $focused, onSend: send, onStop: {}, look: .page,
            onVoice: attaches && !model.calls.core.isActive ? { voiceBar = ProjectVoice.start(on: route, model) } : nil, waitsForFile: attaches && attaching, sendOff: sendOff,
            leading: {
                if attaches, canAttach { attachButton(draft) } else { Color.clear.frame(width: 8, height: 1) }
            }
        )
        .padding(.leading, 4)
        .padding(.trailing, 12)
    }

    /// Before there is a lead, files go the way of New agent's.
    private var canAttach: Bool { !page.isEmpty || model.offers(AgentAction.attachFeature, on: route.computerID) }

    /// Files go to the lead's computer, and their paths into the words, as in an agent's window.
    private func attachButton(_ draft: PromptDraft) -> some View {
        let computerID = route.computerID
        let pane = page.head?.lead.paneID.trimmedOrNil
        return AttachButton(
            upload: { data, name, type in
                try await model.uploadAttachment(computer: computerID, paneID: pane, data: data, fileName: name, mimeType: type)
            },
            onAttached: { draft.text = Attachments.inserting($0.path, into: draft.text) },
            onBusy: { attaching = $0 },
            identifier: "project.attach", symbol: "plus", label: "Add a picture or a file", color: Theme.ink, side: 46
        )
    }

    // MARK: - Away from here

    private func openTerminal(of run: String) { open(run, .terminal) }

    /// An agent's window, pushed over the page: Back is the project again.
    private func open(_ run: String, _ mode: AgentWindowMode) {
        guard let pane = page.pane(of: run) else { return }
        let window = AgentWindowRoute(paneID: pane, computer: model.other(than: route.computerID))
        if mode == .terminal { model.navigation.opensTerminal = window } else { model.navigation.opensChat = window }
        if detail != nil {
            ui.detailPath.append(window)
        } else {
            openWindow(window.computer.map { .remoteAgent(pane, computer: $0) } ?? .agent(pane))
        }
    }

    @ViewBuilder private func presented(_ sheet: Sheet) -> some View {
        switch sheet {
        case let .thread(id): itemPage(page.shown(.thread(id)), .sheet)
        // Started from here, its page becomes the thread's.
        case let .suggestion(id): itemPage(page.shown(.suggestion(id)), .sheet)
        case .notes:
            ProjectNotesSheet(page: page) { id in
                if detail != nil { self.sheet = nil }
                show(.thread(id))
            }
        case .settings:
            ProjectSettingsSheet(page: page)
        }
    }

    /// A message about a suggestion: the words before what is in the field already.
    private func begin(_ words: String) {
        page.stopWriting()
        voiceBar = false
        if let draft = page.draft { draft.text = words + draft.text }
        focused = true
    }

    private var gone: some View {
        ContentUnavailableView {
            Label("This project is gone", systemImage: "questionmark.folder")
        } description: {
            Text("Its computer does not have it any more.")
        } actions: {
            Button("Close", action: leave).accessibilityIdentifier("project.gone.close")
        }
    }

    private func leave() {
        if let detail { detail.leave() } else { dismiss() }
    }

    // MARK: - The menu

    private enum MenuItem: Equatable { case stopAll, notes, terminal, fresh, settings, archive }

    /// Stop all is first and asks nothing. What is rare stands last.
    private func menu(size: CGFloat?) -> some View {
        let head = page.head
        let threads = head?.threads ?? .init()
        let isBusy = threads.working + threads.waiting > 0 || head?.lead.state == .working || head?.lead.state == .waiting
        let archive = MenuEntry<MenuItem>.button(.archive, title: head?.archived == true ? "Take out of the archive" : "Archive", image: "archivebox",
                                                 id: "project.menu.archive", enabled: head != nil)
        let settings = MenuEntry<MenuItem>.button(.settings, title: "Project settings", image: "slider.horizontal.3", id: "project.menu.settings",
                                                  enabled: page.detail != nil)
        let canStop = isBusy && page.stoppingLine == nil && head?.hold != .stopped && head?.archived != true
        // Without a lead there is nothing to stop, to read or to open.
        let entries: [MenuEntry<MenuItem>] = page.isEmpty ? [settings, archive] : [
            .button(.stopAll, title: "Stop all", image: "stop.circle", id: "project.stopAll", enabled: canStop, subtitle: head?.workingWords),
            .divider,
            .button(.notes, title: "Results and notes", image: "doc.text", id: "project.menu.notes"),
            .button(.terminal, title: "The lead's terminal", image: "apple.terminal", id: "project.menu.terminal", enabled: page.lead != nil),
            .divider,
            .button(.fresh, title: "Start a fresh lead", image: "arrow.clockwise", id: "project.menu.fresh", enabled: head?.archived == false),
            settings,
            archive,
        ]
        return BarMenuButton(entries: entries, identifier: "project.menu", image: "ellipsis", label: "More", tint: UIColor(named: "Ink"),
                             pointSize: size, weight: .semibold, order: .fixed, perform: perform)
    }

    private func perform(_ item: MenuItem) {
        switch item {
        case .stopAll: page.stopAll()
        case .notes: sheet = .notes
        case .terminal: if let run = page.head?.lead.run { openTerminal(of: run) }
        case .fresh: confirmsFresh = true
        case .settings: sheet = .settings
        case .archive:
            let name = name, archives = page.head?.archived != true
            Task {
                guard await page.act(.archive(archives)), archives else { return }
                model.projectPages.didArchive(route, name: name)
                leave()
            }
        }
    }
}

/// What a page does while it is on the screen: it follows its project, tells the chat what happened
/// between the messages, and keeps the words that did not arrive.
private struct ProjectPageLife: ViewModifier {
    let page: ProjectPageModel
    let route: ProjectRoute
    let inText: Bool
    let hasColumn: Bool
    let isInFront: Bool
    @State private var id = UUID()

    func body(content: Content) -> some View {
        content
            .task(id: isInFront) {
                guard isInFront else { return }
                // What the first minute and a notice can promise.
                if PushCoordinator.shared.daemonStatus == nil { Task { await PushCoordinator.shared.loadDaemonStatus() } }
                await page.store?.follow(route.id)
            }
            .onChange(of: page.detail, initial: true) {
                page.tellChat(inText: inText, hasColumn: hasColumn)
                page.checkAnswer()
                page.takeDraft()
            }
            .onChange(of: page.story) { page.tellChat(inText: inText, hasColumn: hasColumn) }
            .onChange(of: [inText, hasColumn]) { page.tellChat(inText: inText, hasColumn: hasColumn) }
            .onChange(of: isInFront, initial: true) {
                page.view(id, isInFront: isInFront)
                if !isInFront { page.keepUnsent() }
            }
            .onAppear {
                if !page.isShown(besides: id) { page.opened(inText: inText) }
                page.view(id, isInFront: isInFront)
            }
            .onChange(of: page.head == nil) { page.opened(inText: inText) }
            .onChange(of: page.head?.isReady == true) { if isInFront { page.seen() } }
            .onChange(of: isInFront ? page.head?.readyAt : nil, initial: true) { if isInFront { page.tellOpened() } }
            .onDisappear { page.view(id, isInFront: nil) }
    }
}

/// The sign and the words of the line, the important part in bold. A page that is open is not new any more.
struct ProjectLineWords: View {
    let head: ProjectHead
    /// While Stop all runs.
    var stopping: String?
    @Environment(\.dynamicTypeSize) private var textSize
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        let parts = stopping.map { (strong: "", rest: $0) } ?? head.lineParts
        HStack(spacing: 10) {
            ProjectSignView(sign: stopping == nil ? ProjectSign(head, isNew: false) : .stopped)
            (Text(parts.strong).fontWeight(.semibold).foregroundStyle(Theme.ink)
                + Text(parts.rest).foregroundStyle(parts.strong.isEmpty ? Theme.ink : Theme.muted))
                .font(.subheadline)
                .lineLimit(textSize.isAccessibilitySize ? nil : 1)
                .multilineTextAlignment(.leading)
                // The words fade over; nothing below the line moves.
                .contentTransition(.opacity)
                .animation(Theme.ease(reduceMotion: reduceMotion), value: parts.strong + parts.rest)
        }
    }
}

/// Every thread with its step: under the line, and in the side column.
struct ProjectThreadRows: View {
    let page: ProjectPageModel
    let open: (String) -> Void

    var body: some View {
        let threads = page.detail?.listed ?? []
        if threads.isEmpty {
            Text(page.detail == nil ? "Reading the project…" : "No threads yet. The lead starts them when it splits the work.")
                .font(.subheadline)
                .foregroundStyle(Theme.muted)
                .frame(maxWidth: .infinity, minHeight: 52, alignment: .leading)
        }
        ForEach(threads) { thread in
            Button { open(thread.id) } label: {
                HStack(spacing: 10) {
                    ProjectSignView(sign: ProjectSign(thread))
                    VStack(alignment: .leading, spacing: 1) {
                        Text(thread.title).font(.subheadline.weight(.semibold)).foregroundStyle(Theme.ink)
                        Text(thread.line)
                            .font(.footnote.weight(thread.status == .waiting ? .medium : .regular))
                            .foregroundStyle(thread.status == .waiting ? Theme.blockedText : Theme.muted)
                    }
                    .multilineTextAlignment(.leading)
                    Spacer(minLength: 8)
                    Image(systemName: "chevron.right").font(.footnote.weight(.semibold)).foregroundStyle(Theme.chevron)
                }
                .padding(.vertical, 6)
                .frame(minHeight: 52)
                .contentShape(Rectangle())
            }
            .buttonStyle(UndimmedButtonStyle())
            .accessibilityElement(children: .combine)
            .accessibilityLabel("Open the thread \(thread.title)")
            .accessibilityValue(thread.line)
            .accessibilityIdentifier("project.thread.\(thread.id)")
        }
    }
}
