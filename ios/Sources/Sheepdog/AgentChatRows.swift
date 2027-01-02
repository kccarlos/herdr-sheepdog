import SheepdogKit
import SwiftUI

/// One row of an agent's chat, in a cell of `AgentChatList`.
struct AgentChatRowView: View {
    let row: AgentChatRow
    let agent: String
    /// For what a tap does and the pictures; its rows are not read here.
    let chat: AgentChatController
    let show: (AgentChatItem.Picture) -> Void

    var body: some View {
        content
            .frame(maxWidth: .infinity, alignment: .leading)
            .overlayPreferenceValue(Text.LayoutKey.self) { texts in
                if let hit = chat.find.marks?.at, row.itemID == hit.id {
                    GeometryReader { proxy in
                        let stands = FoundHere.place(texts, proxy).map { Stands(hit: hit, from: $0.minY.rounded(), to: $0.maxY.rounded()) }
                        Color.clear.onChange(of: stands, initial: true) { if let stands { chat.list?.stands(stands, in: row.id) } }
                    }
                    .allowsHitTesting(false)
                    .accessibilityHidden(true)
                }
            }
    }

    /// Where the place the reader is at stands in its row, from the row's top.
    struct Stands: Equatable {
        var hit: ChatFinder.Hit
        var from, to: CGFloat
    }

    @ViewBuilder private var content: some View {
        switch row {
        case .older:
            ProgressView().controlSize(.small)
                .frame(maxWidth: .infinity, minHeight: 44)
                .accessibilityLabel("Getting earlier messages")
                .accessibilityIdentifier("agentChat.older")
        case let .time(_, at):
            Text(Self.time(at))
                .font(.caption)
                .foregroundStyle(Theme.muted)
                .frame(maxWidth: .infinity)
                .padding(.top, chat.gap(over: row.id) ?? 18)
        case let .user(item, text, isOpen):
            UserWords(text: text, whole: item.text ?? text, label: "You: \(text)", id: "agentChat.user", isOpen: isOpen, isCut: item.cut,
                      toggle: { chat.toggle(row.id) }, chat: chat, found: chat.find.found(in: item))
                .padding(.top, chat.gap(over: row.id) ?? 18)
        case let .sent(words):
            UserWords(text: words.text, whole: words.text, label: "You: \(words.text), sending", id: "agentChat.sent", isOpen: nil, isCut: false, toggle: {}, chat: chat)
                .lineLimit(12)
                .opacity(0.6)
                .padding(.top, chat.gap(over: row.id) ?? 18)
        case let .prose(_, item, blocks, isFirst, isLast):
            prose(item, blocks, isLast: isLast)
                .modifier(ChatNamesIn(item: item, piece: row.piece, chat: chat))
                .environment(\.chatFound, chat.find.found(in: item, piece: row.piece))
                .accessibilityElement(children: .contain)
                .accessibilityLabel(isFirst ? "\(agent):" : "\(agent), continued:")
                .accessibilityIdentifier("agentChat.assistant")
                .padding(.top, chat.gap(over: row.id) ?? (isFirst ? 16 : 14))
        case let .thought(item, isOpen):
            thought(item, isOpen: isOpen)
        case let .tool(item, tool, isOpen):
            step(item, tool, isOpen: isOpen)
        case let .steps(_, count, failed, isOpen):
            steps(count, failed: failed, isOpen: isOpen)
        case let .pictures(item):
            AgentChatPictureStrip(images: item.images, pictures: chat.pictures, trailing: item.kind == .user, show: show)
                .padding(.top, 8)
        case let .notice(item):
            notice(item)
        case .working:
            AgentChatWorking(since: chat.workingSince)
        case let .waiting(row):
            OutboxBubble(row: row, chat: chat)
                .padding(.top, 18)
        case let .project(part):
            if let actions = chat.projectActions {
                ProjectRowView(row: part, actions: actions) { chat.toggle(row.id) }
                    .padding(.top, chat.gap(over: row.id) ?? 16)
            }
        }
    }

    private func prose(_ item: AgentChatItem, _ blocks: [MarkdownRenderer.Block], isLast: Bool) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            MarkdownBlocksView(blocks: blocks)
                .foregroundStyle(Theme.ink)
                .textSelection(.enabled)
            if isLast, item.cut { AgentChatCutNote() }
        }
        .contentShape(Rectangle())
        .contextMenu { AgentChatMessageMenu(text: item.text ?? "", chat: chat) }
        .environment(\.chatFiles, chat.found)
        // An agent wrote the links: only web pages, the files the computer found and the threads of this
        // project open, not the app's own links (`ChatFiles.linked` takes those off).
        .environment(\.openURL, OpenURLAction { url in
            if let file = ChatFiles.file(of: url) {
                chat.openedFile = file
                return .handled
            }
            if let thread = ThreadLinks.thread(of: url, in: chat.story?.detail.threads ?? []) {
                chat.projectActions?.openThread(thread)
                return .handled
            }
            return ["http", "https"].contains(url.scheme?.lowercased() ?? "") ? .systemAction : .discarded
        })
    }

    private func thought(_ item: AgentChatItem, isOpen: Bool) -> some View {
        AgentChatFold(symbol: "brain", title: "Thought", isOpen: isOpen, label: "Thought", id: "agentChat.thought") {
            chat.toggle(row.id)
        } inside: {
            Text(item.text ?? "")
                .font(.footnote)
                .foregroundStyle(Theme.muted)
                .fixedSize(horizontal: false, vertical: true)
                .textSelection(.enabled)
        }
    }

    private func step(_ item: AgentChatItem, _ tool: AgentChatItem.Tool, isOpen: Bool) -> some View {
        // Marked only when this step has the words.
        let found = chat.find.stepFound(item)
        return AgentChatFold(symbol: tool.symbol, title: tool.line, isCode: true, state: tool.state, isOpen: isOpen, label: tool.spoken,
                             id: "agentChat.tool.\(item.id)", marked: Text.step(tool, found), isWhole: found?.at != nil) {
            chat.toggle(row.id)
        } inside: {
            // One ink mark: where the line has the words, those of the command are grey.
            AgentChatToolDetails(tool: tool, found: found?.after([tool.line]))
        }
    }

    private func steps(_ count: Int, failed: Int, isOpen: Bool) -> some View {
        let red: String? = failed > 0 ? "\(failed) failed" : nil
        let label = red.map { "\(count) steps, \($0)" } ?? "\(count) steps"
        return AgentChatFold(symbol: "list.bullet", title: "\(count) steps", detail: red, isOpen: isOpen, label: label, id: "agentChat.steps") {
            chat.toggle(row.id)
        } inside: {
            EmptyView()
        }
    }

    private func notice(_ item: AgentChatItem) -> some View {
        Text(AttributedString(item.text?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""), finding: chat.find.found(in: item))
            .font(.caption)
            .foregroundStyle(Theme.muted)
            .multilineTextAlignment(.center)
            .fixedSize(horizontal: false, vertical: true)
            .frame(maxWidth: .infinity)
            .padding(.top, 14)
            .accessibilityIdentifier("agentChat.notice")
    }

    /// "9:41 AM", and the day before it when it is not today.
    static func time(_ at: Date) -> String {
        let time = ConversationTimeline.defaultTimeFormatter.string(from: at)
        return Calendar.current.isDateInToday(at) ? time : "\(ConversationTimeline.dayTitle(at)), \(time)"
    }
}

/// The names of threads in a text of the lead, with the sign and the state each has now.
struct ChatNames: Equatable {
    struct Look: Equatable {
        /// With the gap to the name.
        var sign: Image
        /// So far its foot stands under the line of the text.
        var drop: CGFloat
        var state: String
    }

    var links: ThreadLinks
    /// By the id of the thread.
    var looks: [String: Look]
    /// The number in the message of the text that is drawn.
    var text = 0

    func after(_ texts: Int) -> ChatNames {
        var next = self
        next.text += texts
        return next
    }
}

extension EnvironmentValues {
    /// Only in the words of a project's lead.
    @Entry var chatNames: ChatNames? = nil
}

/// Puts the names of a project's threads into the environment of a piece of its lead's message.
private struct ChatNamesIn: ViewModifier {
    let item: AgentChatItem
    let piece: Int
    let chat: AgentChatController
    @Environment(\.colorScheme) private var scheme
    @Environment(\.displayScale) private var scale
    @ScaledMetric(relativeTo: .body) private var side: CGFloat = 15

    func body(content: Content) -> some View { content.environment(\.chatNames, names) }

    private var names: ChatNames? {
        guard item.kind == .assistant, let threads = chat.story?.detail.threads, !threads.isEmpty else { return nil }
        let message = ChatNamesMessage.of(item, chat.words[item.id], threads.map { .init(id: $0.id, title: $0.title) })
        guard !message.links.isEmpty, message.starts.indices.contains(piece) else { return nil }
        let looks = threads.filter { message.runs.contains($0.id) }.map { thread in
            (thread.id, ChatNames.Look(sign: ThreadSignImage.of(ProjectSign(thread).still, side: side, scheme: scheme, scale: scale), drop: side * 0.14, state: thread.spokenState))
        }
        return ChatNames(links: message.links, looks: Dictionary(looks) { first, _ in first }, text: message.starts[piece])
    }
}

/// What was found in a message, kept: a project changes often, its messages and titles do not.
@MainActor
private struct ChatNamesMessage {
    let words: String
    let names: [ThreadLinks.Name]
    let links: ThreadLinks
    let runs: Set<String>
    /// The number of the first text in each piece.
    let starts: [Int]

    private static var kept: [String: ChatNamesMessage] = [:]

    static func of(_ item: AgentChatItem, _ made: AgentChatWords?, _ names: [ThreadLinks.Name]) -> ChatNamesMessage {
        if let one = kept[item.id], one.words == item.text ?? "", one.names == names { return one }
        let pieces = (made?.item == item ? made : nil)?.pieces ?? AgentChatWords(item).pieces
        let links = ThreadLinks(in: pieces.flatMap { $0 }, names: names)
        var starts: [Int] = [], count = 0
        for piece in pieces {
            starts.append(count)
            count += ThreadLinks.count(of: piece)
        }
        let one = ChatNamesMessage(words: item.text ?? "", names: names, links: links, runs: links.runs, starts: starts)
        if kept.count >= 300 { kept = [:] }
        kept[item.id] = one
        return one
    }
}

/// The sign of a thread as a picture, which can stand in a `Text`.
@MainActor
private enum ThreadSignImage {
    private static var made: [String: Image] = [:]

    static func of(_ sign: ProjectSign, side: CGFloat, scheme: ColorScheme, scale: CGFloat) -> Image {
        let key = "\(sign) \(side) \(scheme) \(scale)"
        if let image = made[key] { return image }
        // The sign is 18 wide with the text size of the picture.
        let renderer = ImageRenderer(content: ProjectSignView(sign: sign)
            .scaleEffect(side / 18)
            .frame(width: side, height: side)
            .padding(.trailing, side * 0.28)
            .environment(\.dynamicTypeSize, .large)
            .environment(\.colorScheme, scheme))
        renderer.scale = scale
        guard let picture = renderer.cgImage else { return Image(systemName: "circle") }
        let image = Image(decorative: picture, scale: scale).renderingMode(.original)
        if made.count >= 100 { made = [:] }
        made[key] = image
        return image
    }
}

private struct AgentChatMessageMenu: View {
    let text: String
    let chat: AgentChatController

    var body: some View {
        if chat.canQuote {
            Button("Quote", systemImage: "text.quote") { chat.quoted = text }
        }
        Button("Copy message", systemImage: "doc.on.doc") { UIPasteboard.general.string = text }
    }
}

private struct AgentChatCutNote: View {
    var body: some View {
        Text("The message is longer than shown here. The rest is in its terminal.")
            .font(.footnote)
            .foregroundStyle(Theme.muted)
            .fixedSize(horizontal: false, vertical: true)
    }
}

/// The person's words, plain, in the conversation's own bubble.
private struct UserWords: View {
    let text: String
    let whole: String
    let label: String
    let id: String
    /// Nil when all of them are shown anyway.
    let isOpen: Bool?
    let isCut: Bool
    let toggle: () -> Void
    let chat: AgentChatController
    /// What find marks in them.
    var found: ChatFound?
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @Environment(\.horizontalSizeClass) private var sizeClass

    private var fraction: CGFloat {
        if dynamicTypeSize.isAccessibilitySize { return 1 }
        return sizeClass == .regular ? 0.7 : 0.8
    }

    var body: some View {
        BubbleWidth(fraction: fraction, trailing: true) {
            VStack(alignment: .leading, spacing: 6) {
                Text(AttributedString(text), finding: found)
                    .font(.body)
                    .foregroundStyle(Theme.ink)
                    .fixedSize(horizontal: false, vertical: true)
                    .textSelection(.enabled)
                    .accessibilityLabel(label)
                    .accessibilityIdentifier(id)
                if let isOpen {
                    Button(action: toggle) {
                        Text(isOpen ? "Show less" : "Show more")
                            .font(.footnote.weight(.semibold))
                            .foregroundStyle(Theme.primaryText)
                            .frame(minHeight: 32)
                            .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .accessibilityIdentifier("agentChat.user.more")
                }
                if isCut, isOpen != false { AgentChatCutNote() }
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 9)
            .background(bubbleShape(you: true).fill(Theme.bubble))
            .contextMenu { AgentChatMessageMenu(text: whole, chat: chat) }
        }
    }
}

/// A quiet line that opens: a step, a thought, a run of steps.
private struct AgentChatFold<Inside: View>: View {
    let symbol: String
    let title: String
    var isCode = false
    var state = AgentChatItem.Tool.State.done
    /// In red after the title.
    var detail: String?
    let isOpen: Bool
    let label: String
    let id: String
    /// The title with what find marks in it.
    var marked: Text?
    /// Not cut: the reader was taken to it, and the word can be anywhere in it.
    var isWhole = false
    let toggle: () -> Void
    @ViewBuilder var inside: () -> Inside
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Button(action: toggle) {
                HStack(spacing: 8) {
                    mark
                        .font(.footnote)
                        .foregroundStyle(Theme.muted)
                        .frame(minWidth: 20)
                    (marked ?? Text(verbatim: title))
                        .font(isCode ? Font.footnote.monospaced() : Font.footnote)
                        .foregroundStyle(Theme.muted)
                        .lineLimit(isWhole ? nil : dynamicTypeSize.isAccessibilitySize ? 3 : 1)
                        .truncationMode(.middle)
                        .multilineTextAlignment(.leading)
                    if state == .failed {
                        Image(systemName: "xmark.circle.fill").font(.footnote).foregroundStyle(DiffColors.removed)
                    }
                    if let detail { Text(detail).font(.footnote).foregroundStyle(DiffColors.removed).fixedSize() }
                    Image(systemName: isOpen ? "chevron.down" : "chevron.right")
                        .font(.caption2.weight(.semibold))
                        .foregroundStyle(Theme.chevron)
                    Spacer(minLength: 0)
                }
                .frame(minHeight: 36)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityLabel(label)
            .accessibilityValue(isOpen ? "Open" : "Closed")
            .accessibilityIdentifier(id)
            if isOpen { inside().padding(.leading, dynamicTypeSize.isAccessibilitySize ? 0 : 28).padding(.bottom, 6) }
        }
        .padding(.top, 4)
    }

    @ViewBuilder private var mark: some View {
        if state == .running, !reduceMotion {
            ProgressView().controlSize(.mini)
        } else {
            Image(systemName: state == .running ? "ellipsis" : symbol)
        }
    }
}

/// What went into a step and what came out. An edit's lines wear the diff's colours.
private struct AgentChatToolDetails: View {
    let tool: AgentChatItem.Tool
    /// What find marks in the command.
    var found: ChatFound?

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            if let input = tool.input, !input.isEmpty { block(tool.what == .edit ? Text(Self.diff(input)) : Text(AttributedString(input), finding: tool.what == .run ? found : nil), "Input") }
            if let output = tool.output, !output.isEmpty { block(Text(verbatim: output), "Output") }
            if (tool.input ?? "").isEmpty, (tool.output ?? "").isEmpty {
                Text(tool.state == .running ? "Nothing to show yet." : "Nothing more to show.").font(.footnote).foregroundStyle(Theme.muted)
            }
        }
    }

    private func block(_ text: Text, _ name: String) -> some View {
        SidewaysText(text: text.font(.caption.monospaced()).foregroundStyle(Theme.ink), inset: 10)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Theme.fill, in: RoundedRectangle(cornerRadius: Theme.Radius.small, style: .continuous))
        .accessibilityElement(children: .contain)
        .accessibilityLabel(name)
        .accessibilityIdentifier("agentChat.tool.\(name.lowercased())")
    }

    private static func diff(_ text: String) -> AttributedString {
        var out = AttributedString()
        for (n, line) in text.split(separator: "\n", omittingEmptySubsequences: false).enumerated() {
            var part = AttributedString((n == 0 ? "" : "\n") + String(line))
            if line.hasPrefix("+") {
                part.foregroundColor = DiffColors.added
            } else if line.hasPrefix("-") {
                part.foregroundColor = DiffColors.removed
            }
            out += part
        }
        return out
    }
}

/// The agent is at it: a quiet row that stays the last one.
private struct AgentChatWorking: View {
    let since: Date?
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        // Turns with the time on the agent's card.
        TimelineView(.minutes(since: since)) { context in
            line(Agent.workingWords(since: since, now: DemoClock.shifted(context.date)))
        }
    }

    private func line(_ words: String) -> some View {
        HStack(spacing: 8) {
            Group {
                if reduceMotion { Image(systemName: "ellipsis") } else { ProgressView().controlSize(.mini) }
            }
            .frame(minWidth: 20)
            Text(words)
        }
        .font(.footnote)
        .foregroundStyle(Theme.muted)
        .frame(minHeight: 36)
        .padding(.top, 4)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(words)
        .accessibilityIdentifier("agentChat.working")
    }
}
