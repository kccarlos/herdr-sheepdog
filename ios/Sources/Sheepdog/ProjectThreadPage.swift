import SheepdogKit
import SwiftUI

/// One thread: what it was asked, where it is, what it brought back. Its chat and its real terminal are
/// always one tap away.
struct ProjectThreadPage: View {
    let page: ProjectPageModel
    let threadID: String
    let look: ProjectPageLook
    /// Opens the thread's window; a sheet closes first.
    let open: (AgentWindowMode) -> Void
    /// Closes the page: what needs the owner stands on the project's.
    let close: () -> Void
    /// Brings this thread's question over the field of the conversation beside it.
    var showQuestion: () -> Void = {}
    @State private var stopping = false
    @State private var error: String?
    @EnvironmentObject private var model: SessionViewModel
    @State private var file: ChatFile?
    /// Its computer can show files.
    @State private var hasFiles = false
    /// It can take the place of its suggestion, with Stop where "Start this one" was.
    @State private var settling = Settling()
    /// Which list under the title is open on a sheet; an iPad's place keeps its own.
    @State private var sheetList: ProjectDetailPlace.List?

    private var thread: ProjectThread? { page.detail?.thread(threadID) }

    var body: some View {
        ProjectPageFrame(look: look, title: thread?.title ?? "Thread", id: "project.threadSheet.\(threadID)") {
            if let thread {
                let question = question(thread)
                VStack(alignment: .leading, spacing: 10) {
                    headline(thread, question)
                    if let result = thread.result { ProjectResultPills(result: result, list: list, canOpen: canOpenFiles) { file = ChatFile(path: $0) } }
                }
                .padding(.top, -18)
                if let question, !look.isBeside { card(question, thread) }
                if let result = thread.result {
                    returned(result, thread)
                    asked(thread)
                } else if question != nil, !look.isBeside {
                    // With a question, where it is comes before what it was asked.
                    steps(thread)
                    asked(thread)
                } else {
                    asked(thread)
                    steps(thread)
                    why(thread)
                }
                copy(thread)
                if isClosed(thread) { Text("Its terminal is closed.").font(.subheadline).foregroundStyle(Theme.muted) }
            } else if page.detail == nil {
                Text(page.problem ?? "Reading the project…").font(.subheadline).foregroundStyle(Theme.muted)
            } else {
                VStack(alignment: .leading, spacing: 4) {
                    Text("This thread is not here any more.").font(.subheadline).foregroundStyle(Theme.muted)
                    if !look.isSheet { ProjectTextButton("Back to the project", action: close).accessibilityIdentifier("project.detail.gone") }
                }
            }
        } foot: {
            if let thread, !isClosed(thread) || thread.endNote != nil { buttons(thread) }
        }
        .sheet(item: $file) { file in
            AgentChatFileSheet(file: file, folderName: rootName, services: services).presentationSizing(.page)
        }
        .task { hasFiles = await model.filesAvailable(on: page.route.computerID) }
    }

    private var list: Binding<ProjectDetailPlace.List?> {
        if let place = look.place { Bindable(place).list } else { $sheetList }
    }

    private func headline(_ thread: ProjectThread, _ question: PendingAction?) -> some View {
        let words = thread.headline
        let needsYou = thread.status == .waiting && !stopping
        let asked = needsYou ? question?.createdAt.map { Agent.duration(Date().timeIntervalSince($0)) } : nil
        let rest = [words.rest.trimmedOrNil, asked].compactMap { $0 }.joined(separator: " · ")
        return VStack(alignment: .leading, spacing: 4) {
            // On iPad the card is beside this page, or the way back says it.
            if !needsYou, look.isSheet { other }
            HStack(alignment: .firstTextBaseline, spacing: 10) {
                ProjectSignView(sign: stopping ? .stopped : ProjectSign(thread)).alignmentGuide(.firstTextBaseline) { $0[.bottom] - 3 }
                (Text(stopping ? "Stopping…" : words.strong).fontWeight(needsYou ? .semibold : .medium).foregroundStyle(needsYou ? Theme.blockedText : Theme.ink)
                    + Text(rest.isEmpty || stopping ? "" : " · \(rest)").foregroundStyle(Theme.muted))
                    .font(.subheadline)
                    .fixedSize(horizontal: false, vertical: true)
            }
            .accessibilityElement(children: .combine)
            .accessibilityIdentifier("project.thread.status")
            if question != nil, look.isBeside {
                ProjectTextButton("Answer it in the conversation", color: Theme.blockedText, action: showQuestion)
                    .padding(.vertical, -6)
                    .accessibilityIdentifier("project.thread.toQuestion")
            }
            if let error {
                Text(error).font(.subheadline).foregroundStyle(Theme.danger).accessibilityIdentifier("project.thread.error")
            }
        }
    }

    // MARK: - What needs the owner

    private func question(_ thread: ProjectThread) -> PendingAction? {
        thread.questionID.isEmpty ? nil : page.computer?.questions.first { $0.id == thread.questionID }
    }

    /// The same card as on the project's page: an answer here takes it away there.
    private func card(_ question: PendingAction, _ thread: ProjectThread) -> some View {
        let card = model.projectCard(question, name: thread.title, on: page.route.computerID)
        let current = model.currentComputerID
        return ApprovalCardView(
            card: card, idPrefix: "project.thread.permission", hidesHead: true, computer: model.other(than: page.route.computerID),
            answer: { model.answer(question: card.pending.id, options: $0, on: current) }
        )
        .modifier(StandsStill(mark: SettleMark(id: question.id)))
        .padding(.horizontal, -8)
    }

    /// Something else waits for the owner, on the page behind this one.
    @ViewBuilder private var other: some View {
        if let ask = page.queue.first {
            let words = switch ask {
            case let .permission(_, run, title): run == nil ? "The lead needs you" : "\(title ?? "A thread") needs you"
            case .decision: "The lead needs you"
            }
            Button(action: close) {
                HStack(alignment: .firstTextBaseline, spacing: 10) {
                    ProjectSignView(sign: .needsYou).alignmentGuide(.firstTextBaseline) { $0[.bottom] - 3 }
                    Text(words).font(.subheadline.weight(.semibold)).multilineTextAlignment(.leading)
                    Image(systemName: "chevron.right").font(.caption2.weight(.semibold))
                }
                .foregroundStyle(Theme.blockedText)
                .frame(minHeight: 44)
                .contentShape(Rectangle())
            }
            .buttonStyle(UndimmedButtonStyle())
            .padding(.vertical, -8)
            .accessibilityHint("Closes this view and shows it")
            .accessibilityIdentifier("project.thread.other")
        }
    }

    @ViewBuilder private func asked(_ thread: ProjectThread) -> some View {
        if !thread.brief.isEmpty {
            ProjectSection(title: "What the lead asked for") {
                text(thread.brief)
                ProjectPoints(points: thread.points)
            }
        }
    }

    @ViewBuilder private func steps(_ thread: ProjectThread) -> some View {
        if !thread.steps.isEmpty {
            let now = thread.steps.firstIndex { !$0.done }
            ProjectSection(title: "Steps") {
                ForEach(Array(thread.steps.enumerated()), id: \.offset) { index, step in
                    HStack(alignment: .firstTextBaseline, spacing: 10) {
                        ProjectSignView(sign: step.done ? .checked : index == now && thread.status == .waiting ? .needsYou : .idle)
                            .alignmentGuide(.firstTextBaseline) { $0[.bottom] - 3 }
                        Text(step.text)
                            .font(.subheadline.weight(index == now ? .semibold : .regular))
                            .foregroundStyle(step.done || index == now ? Theme.ink : Theme.muted)
                    }
                    .padding(.vertical, 3)
                    .accessibilityElement(children: .combine)
                    .accessibilityValue(step.done ? "Done" : index == now ? "Now" : "Not started")
                }
            }
        }
    }

    /// What it asked the lead, or why it is stuck or failed.
    @ViewBuilder private func why(_ thread: ProjectThread) -> some View {
        if !thread.why.isEmpty {
            ProjectSection(title: thread.status == .asked ? "It asked the lead" : thread.status == .failed ? "What happened" : "It is stuck") { text(thread.why) }
        }
    }

    @ViewBuilder private func returned(_ result: ProjectResult, _ thread: ProjectThread) -> some View {
        ProjectSection(title: "It says") {
            Text(result.text).font(.body).foregroundStyle(Theme.ink).textSelection(.enabled).fixedSize(horizontal: false, vertical: true)
                .accessibilityIdentifier("project.result.text")
            ProjectPoints(points: result.points)
        }
        if !result.question.isEmpty { ProjectSection(title: "It asks the lead") { text(result.question) } }
        if !result.notDone.isEmpty {
            ProjectSection(title: "It did not do") {
                ForEach(Array(result.notDone.enumerated()), id: \.offset) { text($0.element) }
            }
        }
        if let checked = thread.checked {
            ProjectSection(title: "Checked by the lead") { text(checked.text.isEmpty ? "Yes" : checked.text) }
        }
        links(result)
    }

    /// What is no pull request. An agent wrote them: each says its whole address, and only web pages open.
    @ViewBuilder private func links(_ result: ProjectResult) -> some View {
        let links = ProjectPull.among(result.links).rest.filter { $0.trimmedOrNil != nil }
        if !links.isEmpty {
            ProjectSection(title: "Links") {
                ForEach(Array(links.enumerated()), id: \.offset) { _, link in
                    if let url = URL(string: link), ["http", "https"].contains(url.scheme?.lowercased() ?? "") {
                        Link(link, destination: url).font(.subheadline).frame(minHeight: 44).multilineTextAlignment(.leading)
                    } else {
                        text(link)
                    }
                }
            }
        }
    }

    @ViewBuilder private func copy(_ thread: ProjectThread) -> some View {
        let git = thread.result?.git
        if !thread.branch.isEmpty || git != nil {
            ProjectSection(title: thread.status.isOpen ? "Works on its own copy" : "Its own copy") {
                if !thread.branch.isEmpty {
                    Label(thread.branch, systemImage: "arrow.triangle.branch")
                        .font(.footnote.monospaced())
                        .foregroundStyle(Theme.muted)
                        .textSelection(.enabled)
                }
                if let git {
                    text(git.commits == 1 ? "1 commit" : "\(git.commits) commits")
                    if git.uncommitted { text("Some changes are not committed.") }
                    if !git.outside.isEmpty { text("Also changed: \(git.outside.joined(separator: ", "))") }
                }
            }
        }
    }

    private func text(_ words: String, color: Color = Theme.ink) -> some View {
        Text(words).font(.subheadline).foregroundStyle(color).fixedSize(horizontal: false, vertical: true).textSelection(.enabled)
    }

    // MARK: - Its files

    private var agent: Agent? { page.computer?.agents.first { $0.paneID == thread?.paneID } }

    /// They are read through its agent, in the folder it works in; when that is gone, through the lead's, which
    /// works in the same folder unless the thread had a copy of its own.
    private var reader: Agent? { agent ?? (thread?.branch.isEmpty == true ? page.lead : nil) }
    private var canOpenFiles: Bool { reader != nil && hasFiles }
    private var rootName: String { reader?.cwd.map(FilePath.name(of:)) ?? thread?.title ?? "" }
    private var services: BrowserServices {
        model.browserServices(scope: .agent(paneID: reader?.paneID ?? ""), changesPane: nil, computer: model.other(than: page.route.computerID))
    }

    // MARK: - Buttons

    /// It is over and its agent is gone. While the computer cannot be reached nobody knows.
    private func isClosed(_ thread: ProjectThread) -> Bool { agent == nil && !thread.status.isOpen && !page.isShut }

    private func buttons(_ thread: ProjectThread) -> some View {
        let mark = SettleMark(id: thread.id)
        return ProjectSheetFoot(note: thread.endNote) {
            if !isClosed(thread) {
                // Each in one line: beside each other, or where that is too wide below each other.
                ViewThatFits(in: .horizontal) {
                    HStack(spacing: 8) { pills(thread) }
                    VStack(spacing: 8) { pills(thread) }
                }
                .buttonStyle(ProjectPillStyle(isTight: true))
            }
        }
        .allowsHitTesting(!settling.waits(for: mark))
        .settles(mark, $settling)
    }

    private func pills(_ thread: ProjectThread) -> some View {
        Group {
            Button { open(.chat) } label: { Label("Chat", systemImage: "bubble.left") }
                .disabled(agent == nil)
                .accessibilityIdentifier("project.thread.chat")
            Button { open(.terminal) } label: { Label("Terminal", systemImage: "apple.terminal") }
                .disabled(agent == nil)
                .accessibilityIdentifier("project.thread.terminal")
            if thread.status.isOpen {
                Button { stop(thread) } label: { Label("Stop", systemImage: "stop") }
                    .disabled(stopping)
                    .accessibilityIdentifier("project.thread.stop")
            }
        }
    }

    private func stop(_ thread: ProjectThread) {
        guard let store = page.store else { return }
        stopping = true
        error = nil
        Haptics.stop()
        Task {
            do {
                try await store.act(page.route.id, .stopThread(thread.id))
                // A turn that was not seen to end keeps its status: the line says what is true.
                if store.details[page.route.id]?.thread(thread.id)?.status.isOpen == true {
                    error = "It is still working. Its command does not end by itself: look at its terminal."
                }
            } catch {
                self.error = store.words(error)
                Haptics.answerFailed()
            }
            stopping = false
        }
    }
}
