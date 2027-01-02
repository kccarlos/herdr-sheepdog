import SheepdogKit
import SwiftUI

/// An agent's conversation as a chat, over its terminal (`AgentScreenView`), which stays connected
/// underneath. It reads; the window's composer, Stop and approval card act.
struct AgentChatView: View {
    let chat: AgentChatController
    let source: AgentChatController.Source
    let agent: String
    let isWorking: Bool
    /// Since when, as its card says it.
    var workingSince: Date?
    /// What only the terminal can answer, in a line.
    let needsTerminal: String?
    /// The terminal has something to show.
    let terminalShows: Bool
    let openTerminal: () -> Void
    /// There is no chat to show, and the terminal could be shown instead.
    let noChat: () -> Void
    /// A session without a terminal of its own, that takes no words here.
    var viewOnly = false
    /// Reads the files the replies name, from the agent's folder, and that folder's name.
    let files: BrowserServices
    let folderName: String
    /// A project's conversation, with its lead.
    var isProject = false
    /// The agent's own plan, over the chat.
    var plan: AgentPlanSource?
    /// What the agent still has running, beside the plan.
    var work: BackgroundWorkSource?
    /// The computer cannot be used now, and its name.
    var offline: OfflineLine?
    var computer = ""
    /// The height of the line that says so.
    var offlineHeight: CGFloat = 0
    /// ⌘F looks in this chat: on iPad only in the pane that has the keyboard.
    var takesFind = false
    /// Puts a message's words into the field.
    let quote: (String) -> Void

    @Environment(\.scenePhase) private var scenePhase
    @State private var viewed: AgentChatItem.Picture?

    var body: some View {
        VStack(spacing: 0) {
            // Without a connection one line says so, over the page.
            if let stale = chat.stale, offline == nil { line(stale, id: "agentChat.stale", button: false) }
            if let used = chat.contextUsed, !isProject {
                Text(verbatim: "Context \(used)% used")
                    .font(.caption)
                    .foregroundStyle(Theme.muted)
                    .padding(.horizontal, 14)
                    .padding(.top, 6)
                    .accessibilityIdentifier("agentChat.context")
            }
            ZStack(alignment: .bottomTrailing) {
                if chat.isEmpty {
                    nothing
                } else {
                    AgentChatList(rows: chat.rows, chat: chat, agent: agent, top: offlineHeight) { viewed = $0 }
                    if isProject { fade }
                    // While something is looked for it would cover the place.
                    if chat.offersLatest, !chat.find.isOpen { if isProject { arrow } else { latest } }
                }
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .modifier(PlanLine(source: plan, work: work))
            if let needsTerminal { line(needsTerminal, id: "agentChat.needsTerminal", button: true) }
        }
        .background(Theme.surface)
        .modifier(ChatFindShortcut(find: chat.find, isOn: takesFind && !chat.isEmpty))
        .task(id: scenePhase == .active) {
            guard scenePhase == .active else { return }
            await chat.run(source)
        }
        .onChange(of: isWorking, initial: true) { chat.agentWorks(isWorking) }
        .onChange(of: workingSince, initial: true) { chat.workingSince = workingSince }
        .onChange(of: offline != nil, initial: true) { chat.isOffline = offline != nil }
        .onChange(of: viewOnly, initial: true) { chat.canQuote = !viewOnly }
        .onChange(of: chat.quoted) {
            guard let words = chat.quoted else { return }
            chat.quoted = nil
            quote(words)
        }
        .sheet(item: Bindable(chat).openedFile) { file in
            AgentChatFileSheet(file: file, folderName: folderName, services: files)
                .presentationSizing(.page)
        }
        .onChange(of: chat.phase) { if chat.phase.isWithoutChat(terminalShows: terminalShows) { noChat() } }
        // The computer answers again: the chat gets its chance before the terminal takes its place.
        .onChange(of: terminalShows) { if terminalShows, case .failed = chat.phase { chat.retry() } }
        .fullScreenCover(item: $viewed) { AgentChatPictureViewer(picture: $0, chat: chat) }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("agentChat")
    }

    // MARK: - No rows

    @ViewBuilder private var nothing: some View {
        if offline != nil, !isProject { noChatYet } else { reason }
    }

    /// Nothing of this chat was ever on this phone.
    private var noChatYet: some View {
        ScrollView {
            ContentUnavailableView {
                Label("No chat on this \(UIDevice.current.userInterfaceIdiom == .pad ? "iPad" : "phone") yet", systemImage: "bubble.left")
            } description: {
                Text("It loads when \(computer) is connected.")
            }
            .padding(.vertical, 24)
        }
        .scrollBounceBehavior(.basedOnSize)
        .defaultScrollAnchor(.center)
        .accessibilityIdentifier("agentChat.nothingKept")
    }

    @ViewBuilder private var reason: some View {
        switch chat.phase {
        case .loading:
            ProgressView("Getting the chat…")
                .frame(maxWidth: .infinity, maxHeight: .infinity)
                .accessibilityIdentifier("agentChat.loading")
        case .shown:
            state("Nothing said yet.", symbol: "bubble.left.and.bubble.right", isProject ? "What the lead says stands here." : viewOnly ? "What is said in this session shows here." : "Ask \(agent) something below, or look at its terminal.")
        case let .refused(sentence):
            state("No chat to show", symbol: "bubble.left.and.exclamationmark.bubble.right", sentence)
        case .tooOld:
            state("No chat to show", symbol: "arrow.down.circle", AgentChatProblem.tooOldSentence)
        case let .failed(message):
            state("The chat could not be read.", symbol: "exclamationmark.triangle", message, retry: true)
        }
    }

    private func state(_ title: String, symbol: String, _ message: String, retry: Bool = false) -> some View {
        ScrollView {
            ContentUnavailableView {
                Label(title, systemImage: symbol)
            } description: {
                Text(message).accessibilityIdentifier("agentChat.message")
            } actions: {
                if retry { Button("Try again") { chat.retry() }.accessibilityIdentifier("agentChat.retry") }
                if !viewOnly, !isProject { Button("Open the terminal", action: openTerminal).accessibilityIdentifier("agentChat.openTerminal") }
            }
            .padding(.vertical, 24)
        }
        .scrollBounceBehavior(.basedOnSize)
        .defaultScrollAnchor(.center)
    }

    // MARK: - Over and under the rows

    /// The rows end softly over the field.
    private var fade: some View {
        LinearGradient(colors: [Theme.surface.opacity(0), Theme.surface], startPoint: .top, endPoint: .bottom)
            .frame(height: 16)
            .allowsHitTesting(false)
            .accessibilityHidden(true)
    }

    /// To the newest words of a project: one round sign, which covers less than words would.
    private var arrow: some View {
        Button {
            chat.closed()
            chat.toLatest()
        } label: {
            Image(systemName: "arrow.down")
                .font(.system(size: 17, weight: .semibold))
                .foregroundStyle(Theme.ink)
                .frame(width: 44, height: 44)
                .background(Theme.card, in: Circle())
                .overlay(Circle().strokeBorder(Theme.outline))
                .overlay(alignment: .topTrailing) { if chat.hasNews { Circle().fill(Color.accentColor).frame(width: 10, height: 10) } }
                .contentShape(Circle())
        }
        .buttonStyle(.plain)
        .padding(12)
        .accessibilityLabel(chat.hasNews ? "Latest, new messages" : "Latest")
        .accessibilityIdentifier("agentChat.latest")
    }

    /// The terminal's own Latest, with a dot when something came meanwhile.
    private var latest: some View {
        Button { chat.toLatest() } label: {
            HStack(spacing: 6) {
                if chat.hasNews { Circle().fill(Color.accentColor).frame(width: 8, height: 8) }
                Label("Latest", systemImage: "arrow.down")
            }
            .font(.footnote.weight(.semibold))
            .padding(.horizontal, 12)
            .padding(.vertical, 7)
            .background(.regularMaterial, in: Capsule())
            .contentShape(Capsule())
        }
        .buttonStyle(.plain)
        .padding(12)
        .accessibilityLabel(chat.hasNews ? "Latest, new messages" : "Latest")
        .accessibilityIdentifier("agentChat.latest")
    }

    private func line(_ text: String, id: String, button: Bool) -> some View {
        ViewThatFits(in: .horizontal) {
            HStack(spacing: 8) {
                lineText(text, id: id).fixedSize()
                Spacer(minLength: 4)
                if button { lineButton }
            }
            VStack(alignment: .leading, spacing: 4) {
                lineText(text, id: id).fixedSize(horizontal: false, vertical: true)
                if button { lineButton }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 8)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Theme.fill)
    }

    private func lineText(_ text: String, id: String) -> some View {
        Text(text).font(.footnote).foregroundStyle(Theme.ink).accessibilityIdentifier(id)
    }

    private var lineButton: some View {
        Button(action: openTerminal) {
            Text("Open the terminal")
                .font(.footnote.weight(.semibold))
                .foregroundStyle(Theme.primaryText)
                .fixedSize()
                .frame(minHeight: 32)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityIdentifier("agentChat.needsTerminal.open")
    }
}

/// A file a reply names, in the file browser's viewer. A link in a document opens its file here too.
struct AgentChatFileSheet: View {
    let file: ChatFile
    let folderName: String
    let services: BrowserServices

    /// The file a document's link led to; nil for the one the reply names.
    @State private var linked: String?
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        let path = linked ?? file.path
        NavigationStack {
            FileViewer(
                path: path, rootName: folderName, services: services, change: nil, openDiff: { _ in },
                openPath: { linked = $0 }, onBack: linked == nil ? nil : { linked = nil }, showChanges: nil,
                line: linked == nil ? file.line : nil
            )
            .id(path)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Done") { dismiss() }
                        .accessibilityIdentifier("agentChat.file.done")
                }
            }
        }
        .tint(Theme.primaryText)
    }
}
