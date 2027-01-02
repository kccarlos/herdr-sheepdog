import SheepdogKit
import SwiftUI

/// A heading, and what stands under it, on a project's sheets and in its side column.
struct ProjectSection<Content: View>: View {
    let title: String
    var symbol: String?
    var add: (() -> Void)?
    @ViewBuilder let content: () -> Content

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack {
                Text(title)
                    .font(.footnote.weight(.semibold))
                    .foregroundStyle(Theme.muted)
                    .accessibilityAddTraits(.isHeader)
                Spacer(minLength: 8)
                if let add {
                    Button(action: add) {
                        Label("Add", systemImage: "plus")
                            .font(.subheadline.weight(.medium))
                            .foregroundStyle(Theme.primaryText)
                            .frame(minWidth: 44, minHeight: 44, alignment: .trailing)
                            .contentShape(Rectangle())
                    }
                    .buttonStyle(UndimmedButtonStyle())
                    .padding(.vertical, -12)
                    .accessibilityLabel("Add a note")
                    .accessibilityIdentifier("project.note.add")
                }
            }
            content()
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

/// The title and the round ✕ of a project's sheet.
struct ProjectSheetFrame<Content: View, Foot: View>: View {
    let title: String
    let id: String
    @ViewBuilder let content: () -> Content
    @ViewBuilder let foot: () -> Foot
    @Environment(\.dismiss) private var dismiss

    @Environment(\.dynamicTypeSize) private var textSize

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 24) {
                // In the text, so that the longest name with the largest text is not cut.
                Text(title)
                    .font(.title2.weight(.bold))
                    .fontDesign(.rounded)
                    .foregroundStyle(Theme.ink)
                    .fixedSize(horizontal: false, vertical: true)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(.trailing, textSize.isAccessibilitySize ? 0 : 44)
                    .accessibilityAddTraits(.isHeader)
                content()
            }
            .padding(.horizontal, 20)
            .padding(.top, textSize.isAccessibilitySize ? 8 : 24)
            .padding(.bottom, 24)
            .frame(maxWidth: .infinity, alignment: .leading)
            if textSize.isAccessibilitySize { foot() }
        }
        .scrollDismissesKeyboard(.interactively)
        .background(Theme.surface)
        .safeAreaInset(edge: .bottom, spacing: 0) {
            // With large text it would cover half of the sheet: there it is the end of the text.
            if !textSize.isAccessibilitySize { foot() }
        }
        // Large words would run under the ✕ and the handle: they end at a strip of its own.
        .safeAreaInset(edge: .top, spacing: 0) {
            if textSize.isAccessibilitySize {
                close.padding(.top, 8).frame(maxWidth: .infinity, minHeight: 56, alignment: .trailing).background(Theme.surface)
            }
        }
        .overlay(alignment: .topTrailing) { if !textSize.isAccessibilitySize { close.padding(.top, 16) } }
        .tint(Theme.primaryText)
        .presentationDragIndicator(.visible)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier(id)
    }

    private var close: some View {
        Button { dismiss() } label: {
            Image(systemName: "xmark")
                .font(.system(size: 13, weight: .bold))
                .foregroundStyle(Theme.ink)
                .frame(width: 30, height: 30)
                .background(Theme.fill, in: Circle())
                .frame(width: 44, height: 44)
                .contentShape(Circle())
        }
        .buttonStyle(.plain)
        .keyboardShortcut(.cancelAction)
        .padding(.trailing, 10)
        .accessibilityLabel("Close this view")
        .accessibilityIdentifier("project.sheet.close")
    }
}

/// The buttons of a project's sheet, and the sentence over them that says why.
struct ProjectSheetFoot<Buttons: View>: View {
    var note: String?
    /// It says that something failed.
    var isBad = false
    @ViewBuilder let buttons: () -> Buttons

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            if let note {
                Text(note)
                    .font(.subheadline)
                    .foregroundStyle(isBad ? Theme.danger : Theme.muted)
                    .fixedSize(horizontal: false, vertical: true)
                    .accessibilityIdentifier("project.sheet.note")
            }
            buttons()
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.horizontal, 20)
        .padding(.vertical, 12)
        .background(Theme.surface)
        .overlay(alignment: .top) { Rectangle().fill(Theme.line).frame(height: 1) }
    }
}

// MARK: - A thread

/// One thread: what it was asked, where it is, what it brought back. Its chat and its real terminal are
/// always one tap away.
struct ProjectThreadSheet: View {
    let page: ProjectPageModel
    let threadID: String
    /// Closes the sheet and opens the thread's window.
    let open: (AgentWindowMode) -> Void
    /// Closes the sheet: what needs the owner stands on the project's page.
    let close: () -> Void
    @State private var stopping = false
    @State private var error: String?
    @EnvironmentObject private var model: SessionViewModel
    @State private var file: ChatFile?
    /// Its computer can show files.
    @State private var hasFiles = false
    /// It can take the place of its suggestion, with Stop where "Start this one" was.
    @State private var settling = Settling()
    @Environment(\.dynamicTypeSize) private var textSize

    private var thread: ProjectThread? { page.detail?.thread(threadID) }

    var body: some View {
        ProjectSheetFrame(title: thread?.title ?? "Thread", id: "project.threadSheet.\(threadID)") {
            if let thread {
                headline(thread).padding(.top, -18)
                if let question = question(thread) { card(question, thread) }
                if let result = thread.result {
                    returned(result, thread)
                    asked(thread)
                } else if question(thread) != nil {
                    // With a question, where it is comes before what it was asked.
                    steps(thread)
                    asked(thread)
                } else {
                    asked(thread)
                    steps(thread)
                    why(thread)
                }
                copy(thread)
            } else {
                Text("This thread is not here any more.").font(.subheadline).foregroundStyle(Theme.muted)
            }
        } foot: {
            if let thread { buttons(thread) }
        }
        .sheet(item: $file) { file in
            AgentChatFileSheet(file: file, folderName: rootName, services: services).presentationSizing(.page)
        }
        .task { hasFiles = await model.filesAvailable(on: page.route.computerID) }
    }

    private func headline(_ thread: ProjectThread) -> some View {
        let words = thread.headline
        let needsYou = thread.status == .waiting && !stopping
        let asked = needsYou ? question(thread)?.createdAt.map { Agent.duration(Date().timeIntervalSince($0)) } : nil
        let rest = [words.rest.trimmedOrNil, asked].compactMap { $0 }.joined(separator: " · ")
        return VStack(alignment: .leading, spacing: 4) {
            if !needsYou { other }
            HStack(alignment: .firstTextBaseline, spacing: 10) {
                ProjectSignView(sign: stopping ? .stopped : ProjectSign(thread)).alignmentGuide(.firstTextBaseline) { $0[.bottom] - 3 }
                (Text(stopping ? "Stopping…" : words.strong).fontWeight(needsYou ? .semibold : .medium).foregroundStyle(needsYou ? Theme.blockedText : Theme.ink)
                    + Text(rest.isEmpty || stopping ? "" : " · \(rest)").foregroundStyle(Theme.muted))
                    .font(.subheadline)
                    .fixedSize(horizontal: false, vertical: true)
            }
            .accessibilityElement(children: .combine)
            .accessibilityIdentifier("project.thread.status")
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
        files(result)
        links(result)
    }

    @ViewBuilder private func files(_ result: ProjectResult) -> some View {
        if !result.paths.isEmpty {
            ProjectSection(title: "Files") {
                ForEach(result.paths, id: \.self) { path in
                    let isMissing = result.isMissing(path)
                    Button { file = ChatFile(path: path) } label: {
                        let missing = Text("not found").font(.footnote).foregroundStyle(Theme.danger)
                        HStack(spacing: 10) {
                            Image(systemName: "doc").font(.subheadline)
                            VStack(alignment: .leading, spacing: 2) {
                                Text(path).font(.subheadline).multilineTextAlignment(.leading)
                                if isMissing, textSize.isAccessibilitySize { missing }
                            }
                            Spacer(minLength: 8)
                            if isMissing {
                                if !textSize.isAccessibilitySize { missing }
                            } else if canOpenFiles {
                                Image(systemName: "chevron.right").font(.footnote.weight(.semibold)).foregroundStyle(Theme.chevron)
                            }
                        }
                        .foregroundStyle(isMissing ? Theme.muted : Theme.ink)
                        .frame(minHeight: 44)
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(UndimmedButtonStyle())
                    .disabled(isMissing || !canOpenFiles)
                    .accessibilityElement(children: .combine)
                }
            }
        }
    }

    /// An agent wrote them: only web pages open.
    @ViewBuilder private func links(_ result: ProjectResult) -> some View {
        let links = result.links.compactMap { link in URL(string: link).flatMap { ["http", "https"].contains($0.scheme?.lowercased() ?? "") ? $0 : nil } }
        if !links.isEmpty {
            ProjectSection(title: "Links") {
                ForEach(links, id: \.self) { link in
                    Link(link.absoluteString, destination: link).font(.subheadline).frame(minHeight: 44).multilineTextAlignment(.leading)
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

    /// They are read through its agent, in the folder it works in.
    private var agent: Agent? { page.computer?.agents.first { $0.paneID == thread?.paneID } }
    private var canOpenFiles: Bool { agent != nil && hasFiles }
    private var rootName: String { agent?.cwd.map(FilePath.name(of:)) ?? thread?.title ?? "" }
    private var services: BrowserServices {
        model.browserServices(scope: .agent(paneID: thread?.paneID ?? ""), changesPane: nil, computer: model.other(than: page.route.computerID))
    }

    // MARK: - Buttons

    private func buttons(_ thread: ProjectThread) -> some View {
        // Ended, and its agent is gone: there is nothing to open any more.
        let isClosed = !thread.status.isOpen && agent == nil && !page.isShut
        let mark = SettleMark(id: thread.id)
        return ProjectSheetFoot(note: [thread.endNote, isClosed ? "Its terminal is closed." : nil].compactMap { $0 }.joined(separator: " ").trimmedOrNil) {
            if !isClosed {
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

// MARK: - Results and notes

/// Where the project stands, what came back, and the facts that all threads share.
struct ProjectNotesSheet: View {
    let page: ProjectPageModel
    let openThread: (String) -> Void
    @State private var writes = false

    var body: some View {
        ProjectSheetFrame(title: "Results and notes", id: "project.results") {
            if let detail = page.detail {
                ProjectStanding(detail: detail)
                ProjectSection(title: "Results") {
                    if detail.results.isEmpty {
                        Text("No results yet. They come here when a thread returns.").font(.subheadline).foregroundStyle(Theme.muted)
                    }
                    ForEach(detail.results) { thread in result(thread) }
                }
                ProjectNotesSection(page: page, detail: detail, writes: $writes)
            } else {
                ProgressView("Reading the project…").frame(maxWidth: .infinity)
            }
        } foot: {
            EmptyView()
        }
    }

    private func result(_ thread: ProjectThread) -> some View {
        Button { openThread(thread.id) } label: {
            HStack(alignment: .top, spacing: 10) {
                ProjectSignView(sign: thread.checked == nil ? .returned : .checked).padding(.top, 1)
                VStack(alignment: .leading, spacing: 2) {
                    Text(thread.title).font(.subheadline.weight(.semibold)).foregroundStyle(Theme.ink)
                    Text(thread.result?.text ?? "").font(.subheadline).foregroundStyle(Theme.ink).lineLimit(3)
                }
                .multilineTextAlignment(.leading)
                Spacer(minLength: 8)
                if let at = thread.result?.at { Text(ProjectHead.when(at)).font(.caption).foregroundStyle(Theme.muted) }
            }
            .padding(.vertical, 8)
            .frame(minHeight: 44)
            .contentShape(Rectangle())
        }
        .buttonStyle(UndimmedButtonStyle())
        .accessibilityElement(children: .combine)
        .accessibilityIdentifier("project.results.\(thread.id)")
    }
}

/// The lead's word on where the project stands.
struct ProjectStanding: View {
    let detail: ProjectDetail

    var body: some View {
        ProjectSection(title: "Where it stands") {
            if let note = detail.stateNote {
                Text(note.text).font(.body).foregroundStyle(Theme.ink).fixedSize(horizontal: false, vertical: true).textSelection(.enabled)
                Text(["The lead", note.at.map { ProjectHead.when($0) }].compactMap { $0 }.joined(separator: ", ")).font(.footnote).foregroundStyle(Theme.muted)
            } else {
                Text("The lead has not said it yet.").font(.subheadline).foregroundStyle(Theme.muted)
            }
        }
    }
}

/// The facts every thread gets, with the ways to add, pin and delete one.
struct ProjectNotesSection: View {
    let page: ProjectPageModel
    let detail: ProjectDetail
    @Binding var writes: Bool
    @State private var words = ""
    @State private var sending = false
    @FocusState private var focused: Bool

    private var left: Int { Projects.noteLimit - words.count }

    var body: some View {
        ProjectSection(title: "Notes every thread gets", add: writes ? nil : {
            writes = true
            focused = true
        }) {
            if writes { field }
            if let error = page.actError { Text(error).font(.footnote).foregroundStyle(Theme.danger).accessibilityIdentifier("project.note.error") }
            if detail.notes.isEmpty, !writes {
                Text("No notes yet. Add a fact that every thread must know.").font(.subheadline).foregroundStyle(Theme.muted)
            }
            ForEach(detail.notes.filter(\.pinned) + detail.notes.filter { !$0.pinned }) { note($0) }
        }
    }

    private var field: some View {
        VStack(alignment: .leading, spacing: 6) {
            TextField("A fact that every thread must know", text: $words, axis: .vertical)
                .lineLimit(2 ... 6)
                .focused($focused)
                .padding(12)
                .background(Theme.pillFill, in: RoundedRectangle(cornerRadius: 12, style: .continuous))
                .overlay(RoundedRectangle(cornerRadius: 12, style: .continuous).strokeBorder(left < 0 ? Theme.danger : Theme.line))
                .accessibilityIdentifier("project.note.field")
            HStack(spacing: 16) {
                ProjectTextButton("Save") { save() }
                    .disabled(words.trimmedOrNil == nil || left < 0 || sending)
                    .accessibilityIdentifier("project.note.save")
                ProjectTextButton("Cancel", color: Theme.muted) {
                    writes = false
                    words = ""
                    page.forgetError()
                }
                Spacer(minLength: 0)
                if left < 40 { Text("\(left)").font(.footnote.monospacedDigit()).foregroundStyle(left < 0 ? Theme.danger : Theme.muted).accessibilityLabel("\(left) characters left") }
            }
        }
    }

    private func save() {
        sending = true
        Task {
            if await page.act(.addNote(words, pinned: false)) {
                words = ""
                writes = false
            }
            sending = false
        }
    }

    private func note(_ note: ProjectNote) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: 10) {
            Image(systemName: note.pinned ? "pin" : "bubble.left").font(.footnote).foregroundStyle(Theme.ink).frame(minWidth: 18).accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 2) {
                Text(note.text).font(.subheadline).foregroundStyle(Theme.ink).fixedSize(horizontal: false, vertical: true)
                Text([detail.author(of: note.by), note.at.map { ProjectHead.when($0) }].compactMap { $0 }.joined(separator: ", ") + (note.pinned ? " · pinned" : ""))
                    .font(.footnote).foregroundStyle(Theme.muted)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .accessibilityElement(children: .combine)
            Menu {
                Button(note.pinned ? "Unpin" : "Pin", systemImage: note.pinned ? "pin.slash" : "pin") { Task { await page.act(.pinNote(note.n, !note.pinned)) } }
                Button("Delete", systemImage: "trash", role: .destructive) { Task { await page.act(.deleteNote(note.n)) } }
            } label: {
                Image(systemName: "ellipsis").font(.footnote.weight(.semibold)).foregroundStyle(Theme.muted).frame(width: 44, height: 44).contentShape(Rectangle())
            }
            .padding(.vertical, -10)
            .accessibilityLabel("Change this note")
            .accessibilityIdentifier("project.note.\(note.n)")
        }
        .padding(.vertical, 6)
    }
}

/// iPad: what the line opens, always there beside the conversation.
struct ProjectSideColumn: View {
    let page: ProjectPageModel
    let openThread: (String) -> Void
    let openNotes: () -> Void
    @State private var writes = false

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 24) {
                if let detail = page.detail {
                    ProjectStanding(detail: detail)
                    ProjectSection(title: "Threads") { ProjectThreadRows(page: page, open: openThread) }
                    ProjectNotesSection(page: page, detail: detail, writes: $writes)
                    if !detail.results.isEmpty {
                        ProjectTextButton("All results", action: openNotes).accessibilityIdentifier("project.notes")
                    }
                } else {
                    ProgressView("Reading the project…").frame(maxWidth: .infinity)
                }
            }
            .padding(20)
        }
        .scrollDismissesKeyboard(.interactively)
        .accessibilityElement(children: .contain)
        .accessibilityLabel("Threads, results and notes")
        .accessibilityIdentifier("project.threads")
    }
}

// MARK: - Settings

/// The project's name, and how many agents work side by side.
struct ProjectSettingsSheet: View {
    let page: ProjectPageModel
    @Environment(\.dismiss) private var dismiss
    @State private var name = ""
    @State private var atOnce = 3
    @State private var saving = false

    private var detail: ProjectDetail? { page.detail }
    private var isChanged: Bool { name.trimmedOrNil != detail?.head.name || atOnce != detail?.atOnce }
    private var isValid: Bool { name.trimmedOrNil.map { $0.count <= Projects.nameLimit } ?? false }

    var body: some View {
        NavigationStack {
            Form {
                Section("Name") {
                    TextField("Name", text: $name).accessibilityIdentifier("project.settings.name")
                }
                Section {
                    Stepper("Up to \(atOnce) at once", value: $atOnce, in: 1 ... max(1, detail?.limits.atOnceMax ?? 5))
                        .accessibilityIdentifier("project.settings.atOnce")
                } header: {
                    Text("Threads")
                } footer: {
                    if let limits = detail?.limits {
                        Text("More threads use your subscription faster. \(limits.today) of \(limits.perDay) were started in the last 24 hours.")
                    }
                }
                if let folder = detail?.head.folder {
                    Section("Folder") { Text(folder).font(.footnote.monospaced()).foregroundStyle(Theme.muted).textSelection(.enabled) }
                }
                if let error = page.actError {
                    Text(error).font(.footnote).foregroundStyle(Theme.danger).accessibilityIdentifier("project.settings.error")
                }
            }
            .navigationTitle("Project settings")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("Cancel") { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Save", action: save).disabled(!isChanged || !isValid || saving).accessibilityIdentifier("project.settings.save")
                }
            }
        }
        .tint(Theme.primaryText)
        .onAppear {
            page.forgetError()
            name = detail?.head.name ?? ""
            atOnce = detail?.atOnce ?? 3
        }
    }

    private func save() {
        saving = true
        Task {
            if await page.act(.settings(name: name, atOnce: atOnce)) { dismiss() }
            saving = false
        }
    }
}
