import SheepdogKit
import SwiftUI

// Cards (dev/ws-contract.md "Cards"): what the orchestrator's `show` tool
// put on the screen. A new one opens once by itself as a sheet; the
// conversation keeps it as a row that opens it again. Display only: an
// approval card never answers, the pinned approval card does.

// MARK: - Environment

private struct OpenCardKey: EnvironmentKey {
    static let defaultValue: (ScreenCard) -> Void = { _ in }
}

private struct ScreenCoverKey: EnvironmentKey {
    static let defaultValue: (String, Bool) -> Void = { _, _ in }
}

extension EnvironmentValues {
    /// Opens a card as a sheet (a tap on its row).
    var openCard: (ScreenCard) -> Void {
        get { self[OpenCardKey.self] }
        set { self[OpenCardKey.self] = newValue }
    }

    /// Reports a sheet over the voice screen, by name: while one is up, the
    /// daemon is told the voice screen is not in front, and shows no card.
    var reportScreenCover: (String, Bool) -> Void {
        get { self[ScreenCoverKey.self] }
        set { self[ScreenCoverKey.self] = newValue }
    }
}

extension View {
    /// Marks this view (a sheet's content) as covering the voice screen
    /// while it is on screen.
    func coversVoiceScreen(_ name: String) -> some View {
        modifier(CoversVoiceScreen(name: name))
    }
}

private struct CoversVoiceScreen: ViewModifier {
    let name: String
    @Environment(\.reportScreenCover) private var report

    func body(content: Content) -> some View {
        content
            .onAppear { report(name, true) }
            .onDisappear { report(name, false) }
    }
}

// MARK: - Words

extension ScreenCard {
    /// What kind of card it is, in a word or two.
    var kindWord: String {
        switch kind {
        case .card, .unknown: return "Card"
        case .agent: return "Agent window"
        case .excerpt: return "Screen"
        case .approval: return "Question"
        }
    }
}

// MARK: - The conversation row

/// A card in the conversation: an object you open, so a square well with
/// the card's own symbol, its title and agent. A tap opens it again. A card
/// the daemon no longer stores shows its words in a dashed well. Always its
/// own card, never in a ledger run.
struct CardRow: View {
    let card: ScreenCard?
    /// The item's text: the title, or the daemon's "no longer stored".
    let text: String
    let at: Date

    @Environment(\.openCard) private var openCard

    private var title: String { card?.displayTitle ?? text }
    private var time: String { ConversationTimeline.defaultTimeFormatter.string(from: at) }

    private var subtitle: String {
        var parts = [card?.kindWord ?? "Card"]
        if let agent = card?.agentName { parts.append(agent) }
        parts.append(time)
        return parts.joined(separator: " · ")
    }

    var body: some View {
        if let card {
            Button { openCard(card) } label: { content(card: card) }
                .buttonStyle(CardRowButtonStyle())
                .accessibilityElement(children: .ignore)
                .accessibilityLabel("\(card.kindWord), \(title)" + (card.agentName.map { ", from \($0)" } ?? "") + ", \(time)")
                .accessibilityHint("Opens the card")
                .accessibilityAddTraits(.isButton)
                .accessibilityIdentifier("bubble.card")
        } else {
            content(card: nil)
                .accessibilityElement(children: .combine)
                .accessibilityLabel("A card was shown; it is no longer stored.")
                .accessibilityIdentifier("bubble.cardMissing")
        }
    }

    private func content(card: ScreenCard?) -> some View {
        LedgerCard {
            if let card {
                LedgerLine(look: .card(card.symbol), text: title, weight: .semibold, sub: subtitle, disclosure: .push)
            } else {
                LedgerLine(look: .cardGone, text: title, color: Theme.muted, sub: "Card · \(time)")
            }
        }
        // Not part of a run: its own card.
        .environment(\.ledgerPosition, .single)
    }
}

/// A row that dims a little under the finger, like a list cell.
private struct CardRowButtonStyle: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .opacity(configuration.isPressed ? 0.6 : 1)
            .animation(Theme.ease, value: configuration.isPressed)
    }
}

// MARK: - The sheet

/// A card on its own: what it is and when, its title, and its content.
struct CardSheet: View {
    let card: ScreenCard
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.dismiss) private var dismiss

    private var meta: String {
        var parts = [card.kindWord]
        if let agent = card.agentName { parts.append(agent) }
        if let at = card.at { parts.append(ConversationTimeline.defaultTimeFormatter.string(from: at)) }
        return parts.joined(separator: " · ")
    }

    var body: some View {
        // A system navigation bar: its scroll-edge effect separates the
        // header from content scrolling under it, in light and dark.
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 16) {
                    content
                        .foregroundStyle(Theme.ink)
                }
                .padding(.horizontal, 20)
                .padding(.top, 8)
                .padding(.bottom, 24)
                .frame(maxWidth: .infinity, alignment: .leading)
            }
            .scrollBounceBehavior(.basedOnSize)
            .background(Theme.surface)
            .navigationBarTitleDisplayMode(.inline)
            .navigationTitle(card.displayTitle)
            .toolbar {
                ToolbarItem(placement: .principal) { titleBlock }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Done") { dismiss() }
                        .fontWeight(.semibold)
                        .accessibilityIdentifier("card.done")
                }
            }
        }
        .presentationDetents([.medium, .large])
        .presentationDragIndicator(.visible)
        // Scrolling up at the top of the content grows the sheet; the
        // navigation bar and the grabber drag it too.
        .presentationContentInteraction(.resizes)
        .presentationBackground(Theme.surface)
    }

    /// The title, and under it what the card is and when.
    private var titleBlock: some View {
        VStack(spacing: 1) {
            Text(card.displayTitle)
                .font(.headline)
                .foregroundStyle(Theme.ink)
                .lineLimit(2)
                .multilineTextAlignment(.center)
                .accessibilityAddTraits(.isHeader)
                .accessibilityIdentifier("card.title")
            Text(meta)
                .font(.caption)
                .foregroundStyle(Theme.muted)
                .lineLimit(1)
        }
        .dynamicTypeSize(...DynamicTypeSize.accessibility2)
    }

    @ViewBuilder
    private var content: some View {
        switch card.kind {
        case .card:
            if let markdown = card.markdown?.trimmingCharacters(in: .whitespacesAndNewlines), !markdown.isEmpty {
                MarkdownBlocksView(markdown)
                    .textSelection(.enabled)
            } else {
                Text("This card is empty.")
                    .foregroundStyle(Theme.muted)
            }
        case .agent:
            Text("See \(card.agentName ?? "the agent")'s terminal, and send it keys or a prompt.")
                .foregroundStyle(Theme.muted)
                .fixedSize(horizontal: false, vertical: true)
            openWindowButton(prominent: true)
        case .excerpt:
            if let text = card.text, !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                CodeBlockView(text: text)
            } else {
                Text("The screen was empty.")
                    .foregroundStyle(Theme.muted)
            }
            openWindowButton(prominent: false)
        case .approval:
            approval
        case .unknown:
            if let markdown = card.markdown?.trimmingCharacters(in: .whitespacesAndNewlines), !markdown.isEmpty {
                MarkdownBlocksView(markdown)
            } else if let text = card.text, !text.isEmpty {
                CodeBlockView(text: text)
            } else {
                Text("This version of the app can't show this kind of card. Update the app to see it.")
                    .foregroundStyle(Theme.muted)
                    .fixedSize(horizontal: false, vertical: true)
            }
            openWindowButton(prominent: false)
        }
    }

    /// The question, read-only. The pinned approval card answers it.
    @ViewBuilder
    private var approval: some View {
        let isOpen = card.pendingID.map { model.openQuestionIDs.contains($0) } ?? false
        if let question = card.question?.trimmingCharacters(in: .whitespacesAndNewlines), !question.isEmpty {
            Text(question.prefix(1).uppercased() + question.dropFirst())
                .font(.body)
                .fixedSize(horizontal: false, vertical: true)
        }
        if let command = card.command?.trimmingCharacters(in: .whitespacesAndNewlines), !command.isEmpty {
            CodeBlockView(text: command)
        }
        if let options = card.options, !options.isEmpty {
            VStack(alignment: .leading, spacing: 6) {
                Text("Choices")
                    .font(.footnote.weight(.semibold))
                    .foregroundStyle(Theme.muted)
                FlowOptions(options: options.map(\.label))
            }
        }
        if isOpen {
            Button {
                dismiss()
            } label: {
                Label("Go to the question", systemImage: "arrow.down.circle")
            }
            .buttonStyle(PillButtonStyle(prominent: true))
            .accessibilityHint("Closes this card. Answer on the card below the conversation.")
            .accessibilityIdentifier("card.goToQuestion")
        } else {
            Label("This question is no longer open.", systemImage: "checkmark.circle")
                .font(.footnote)
                .foregroundStyle(Theme.muted)
                .fixedSize(horizontal: false, vertical: true)
        }
        openWindowButton(prominent: false)
    }

    @ViewBuilder
    private func openWindowButton(prominent: Bool) -> some View {
        if let pane = card.windowPaneID {
            Button { model.openAgentWindow(paneID: pane) } label: {
                Label("Open \(card.agentName ?? "agent") window", systemImage: "macwindow")
            }
            .buttonStyle(PillButtonStyle(prominent: prominent))
            .accessibilityIdentifier("card.openWindow")
        }
    }
}

// MARK: - Blocks

/// Markdown as separate views, for a card: paragraphs, headings, lists,
/// code that scrolls sideways, real tables, quotes and rules. (`MarkdownText` is the
/// one-`Text` version for rows and bubbles.)
struct MarkdownBlocksView: View {
    private let blocks: [MarkdownRenderer.Block]
    /// Draws a picture block (alt text, source). Without one, a picture is
    /// its alt text, as in a card or a bubble.
    private let image: ((String, String) -> AnyView)?
    /// Blocks are drawn as they scroll into view (a long document), not all
    /// at once (a card).
    private let lazy: Bool
    /// A path such as `/login` is not broken across two lines.
    private let keepsPathsWhole: Bool

    init(_ source: String, image: ((String, String) -> AnyView)? = nil) {
        self.init(blocks: MarkdownRenderer.blocks(source), image: image)
    }

    /// For blocks made already (off the main actor, for a document).
    init(
        blocks: [MarkdownRenderer.Block], lazy: Bool = false, keepsPathsWhole: Bool = false,
        image: ((String, String) -> AnyView)? = nil
    ) {
        self.blocks = blocks
        self.lazy = lazy
        self.keepsPathsWhole = keepsPathsWhole
        self.image = image
    }

    /// In an agent's chat: the paths that are files (`ChatFiles.linked`).
    @Environment(\.chatFiles) private var chatFiles
    /// In an agent's chat: what find marks (`ChatFindBar`).
    @Environment(\.chatFound) private var chatFound
    /// In a project: the threads its lead names.
    @Environment(\.chatNames) private var chatNames

    var body: some View {
        Group {
            if lazy {
                LazyVStack(alignment: .leading, spacing: 14) { items }
            } else {
                VStack(alignment: .leading, spacing: 14) { items }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private var items: some View {
        ForEach(blocks.indices, id: \.self) { index in
            view(for: blocks[index], found: chatFound?.after(ChatFind.texts(Array(blocks[..<index]))),
                 names: chatNames?.after(ThreadLinks.count(of: blocks[..<index])))
        }
    }

    private func inline(_ text: String, _ found: ChatFound?, _ names: ChatNames? = nil, isBold: Bool = false) -> Text {
        let out = MarkdownRenderer.inline(text, keepingPaths: keepsPathsWhole)
        return Text(chatFiles.map { ChatFiles.linked(out, found: $0) } ?? out, finding: found, names: names, source: text, isBold: isBold)
    }

    @ViewBuilder
    private func view(for block: MarkdownRenderer.Block, found: ChatFound?, names: ChatNames?) -> some View {
        switch block {
        case let .paragraph(text):
            inline(text, found, names)
                .fixedSize(horizontal: false, vertical: true)
        case let .heading(text):
            inline(text, found, names, isBold: true)
                .font(.headline)
                .fixedSize(horizontal: false, vertical: true)
                .padding(.top, 4)
                .accessibilityAddTraits(.isHeader)
        case let .list(items):
            VStack(alignment: .leading, spacing: 8) {
                ForEach(Array(items.enumerated()), id: \.offset) { index, item in
                    HStack(alignment: .firstTextBaseline, spacing: 8) {
                        Text(item.marker)
                            .monospacedDigit()
                            .foregroundStyle(Theme.muted)
                        inline(item.text, found?.after(items.prefix(index).map { ChatFind.drawn($0.text) }), names?.after(index))
                            .fixedSize(horizontal: false, vertical: true)
                    }
                    .padding(.leading, CGFloat(item.depth) * 18)
                    .accessibilityElement(children: .combine)
                }
            }
        case let .code(text):
            CodeBlockView(text: text, found: found)
        case let .table(table):
            MarkdownTableView(table: table).environment(\.chatFound, found).environment(\.chatNames, names)
        case let .image(alt, source):
            if let image {
                image(alt, source)
            } else {
                inline("![\(alt)](\(source))", found)
                    .fixedSize(horizontal: false, vertical: true)
            }
        case let .quote(blocks):
            MarkdownBlocksView(blocks: blocks, keepsPathsWhole: keepsPathsWhole, image: image)
                .environment(\.chatFound, found)
                .environment(\.chatNames, names)
                .foregroundStyle(Theme.mutedOnFill) // code in it stands on `fill`
                .padding(.leading, 14)
                .overlay(alignment: .leading) {
                    Rectangle().fill(Theme.line).frame(width: 3).accessibilityHidden(true)
                }
        case .rule:
            Divider().overlay(Theme.line).accessibilityHidden(true)
        }
    }
}

/// Monospaced text that keeps its lines and scrolls sideways.
struct CodeBlockView: View {
    let text: String
    var found: ChatFound?

    var body: some View {
        SidewaysText(text: Text(AttributedString(text), finding: found).font(.footnote.monospaced()), inset: 12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Theme.fill, in: RoundedRectangle(cornerRadius: 8, style: .continuous))
    }
}

extension EnvironmentValues {
    /// The files an agent's chat links to, as written → from its folder; nil outside a chat.
    @Entry var chatFiles: [String: String]? = nil
}

/// A table that never truncates: a grid when it fits the width, else one
/// small card per row with each value under its column's name (a narrow
/// phone, a wide table, or the accessibility text sizes).
struct MarkdownTableView: View {
    let table: MarkdownRenderer.Table
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @Environment(\.chatFiles) private var chatFiles
    @Environment(\.chatFound) private var chatFound
    @Environment(\.chatNames) private var chatNames

    /// `row`: -1 for the header. `repeats`: the same cell stands further up.
    private func inline(_ text: String, row: Int, column: Int, isBold: Bool = false, repeats: Bool = false) -> Text {
        let out = MarkdownRenderer.inline(text)
        var before: [String] = []
        if chatFound != nil {
            if row >= 0 { before = table.header + table.rows.prefix(row).joined() }
            before += (row < 0 ? table.header : table.rows[row]).prefix(column)
        }
        let found = chatFound?.after(before.map(ChatFind.drawn))
        let cells = row < 0 ? 0 : table.header.count + table.rows.prefix(row).reduce(0) { $0 + $1.count }
        return Text(chatFiles.map { ChatFiles.linked(out, found: $0) } ?? out, finding: found,
                    names: repeats ? nil : chatNames?.after(cells + column), source: text, isBold: isBold)
    }

    var body: some View {
        Group {
            if dynamicTypeSize.isAccessibilitySize {
                stacked
            } else {
                ViewThatFits(in: .horizontal) {
                    grid
                    stacked
                }
            }
        }
        .accessibilityIdentifier("card.table")
    }

    private func alignment(_ column: Int) -> HorizontalAlignment {
        guard column < table.alignments.count else { return .leading }
        switch table.alignments[column] {
        case .leading: return .leading
        case .center: return .center
        case .trailing: return .trailing
        }
    }

    private func frameAlignment(_ column: Int) -> Alignment {
        switch alignment(column) {
        case .center: return .center
        case .trailing: return .trailing
        default: return .leading
        }
    }

    private var grid: some View {
        Grid(alignment: .leading, horizontalSpacing: 0, verticalSpacing: 0) {
            GridRow {
                ForEach(Array(table.header.enumerated()), id: \.offset) { column, title in
                    inline(title, row: -1, column: column, isBold: true)
                        .font(.footnote.weight(.semibold))
                        .foregroundStyle(Theme.muted)
                        .fixedSize()
                        .padding(.horizontal, 12)
                        .padding(.vertical, 8)
                        .frame(maxWidth: .infinity, alignment: frameAlignment(column))
                        .background(Theme.fill.padding(.horizontal, -1))
                        .gridColumnAlignment(alignment(column))
                }
            }
            .accessibilityAddTraits(.isHeader)
            ForEach(Array(table.rows.enumerated()), id: \.offset) { index, row in
                if index > 0 {
                    Divider().gridCellUnsizedAxes(.horizontal)
                }
                GridRow {
                    ForEach(Array(row.enumerated()), id: \.offset) { column, value in
                        inline(value, row: index, column: column)
                            .font(.subheadline)
                            .fontWeight(column == 0 ? .medium : .regular)
                            .fixedSize()
                            .padding(.horizontal, 12)
                            .padding(.vertical, 9)
                            .frame(maxWidth: .infinity, alignment: frameAlignment(column))
                    }
                }
            }
        }
        .overlay(
            RoundedRectangle(cornerRadius: 14, style: .continuous)
                .strokeBorder(Theme.line, lineWidth: 1)
        )
        .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
    }

    /// One card per row: the first column as its title, the others under
    /// their column's name.
    private var stacked: some View {
        VStack(alignment: .leading, spacing: 8) {
            ForEach(Array(table.rows.enumerated()), id: \.offset) { index, row in
                VStack(alignment: .leading, spacing: 6) {
                    ForEach(Array(row.enumerated()), id: \.offset) { column, value in
                        if column == 0 {
                            inline(value.isEmpty ? "—" : value, row: index, column: column, isBold: true)
                                .font(.subheadline.weight(.semibold))
                                .fixedSize(horizontal: false, vertical: true)
                        } else if !value.isEmpty {
                            VStack(alignment: .leading, spacing: 1) {
                                inline(column < table.header.count ? table.header[column] : "", row: -1, column: column, repeats: index > 0)
                                    .font(.caption.weight(.medium))
                                    .foregroundStyle(Theme.muted)
                                inline(value, row: index, column: column)
                                    .font(.subheadline)
                                    .fixedSize(horizontal: false, vertical: true)
                            }
                        }
                    }
                }
                .padding(12)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(Theme.fill, in: RoundedRectangle(cornerRadius: 14, style: .continuous))
                .accessibilityElement(children: .combine)
            }
        }
    }
}
