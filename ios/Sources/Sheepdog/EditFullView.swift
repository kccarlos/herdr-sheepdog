import SheepdogKit
import SwiftUI

/// The whole change a question is about: every file in one scroll, and the same
/// answers, in the same words and order, under it. Closing it answers nothing.
struct EditFullView: View {
    let card: ApprovalFlow.Card
    let page: EditPage
    let load: ((String) async throws -> PendingEditFull)?
    let close: () -> Void
    let openTerminal: (() -> Void)?
    let answer: ([Int]) -> Void

    private struct Part: Identifiable {
        let id: Int
        let file: PendingEdit.File
        let lines: [DiffLine]
    }

    @State private var parts: [Part]?
    @State private var failed = false
    @State private var wrap = true
    @State private var settling = Settling()
    /// The changed lines that have been on the screen, by file and line.
    @State private var seen: Set<String> = []
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    private var pending: PendingAction { card.pending }
    private var files: [PendingEdit.File] { pending.edit?.files ?? [] }
    private var one: PendingEdit.File? { files.count == 1 ? files.first : nil }
    private var agent: String { pending.agent?.trimmedOrNil ?? "An agent" }
    private var large: Bool { dynamicTypeSize.isAccessibilitySize }

    var body: some View {
        NavigationStack {
            VStack(spacing: 0) {
                change
                Rectangle().fill(Theme.line).frame(height: 1)
                foot
            }
            .background(Theme.surface)
            .navigationBarTitleDisplayMode(.inline)
            .toolbar { bar }
        }
        .settles(SettleMark(pending), $settling)
        .task { await read() }
        .accessibilityIdentifier("edit.full")
    }

    @ToolbarContentBuilder private var bar: some ToolbarContent {
        ToolbarItem(placement: .cancellationAction) {
            Button(action: close) { Image(systemName: "xmark") }
                .accessibilityLabel("Close, answer later")
                .keyboardShortcut(.cancelAction)
                .accessibilityIdentifier("edit.close")
        }
        ToolbarItem(placement: .principal) {
            VStack(spacing: 0) {
                Text(one?.name ?? "\(files.count) files").font(.headline).lineLimit(1).truncationMode(.middle)
                if !large {
                    Text([one?.folder.trimmedOrNil, agent].compactMap { $0 }.joined(separator: " · ")).font(.caption).foregroundStyle(Theme.muted).lineLimit(1)
                }
            }
            .accessibilityElement(children: .combine)
            .accessibilityAddTraits(.isHeader)
        }
        ToolbarItemGroup(placement: .primaryAction) {
            if !large, let edit = pending.edit {
                EditCounts(added: edit.added, deleted: edit.deleted)
                    .accessibilityElement(children: .ignore)
                    .accessibilityLabel("\(edit.added) added, \(edit.deleted) removed")
            }
            Button { wrap.toggle() } label: { Image(systemName: wrap ? "arrow.left.and.right" : "text.alignleft") }
                .accessibilityLabel(wrap ? "Do not wrap lines" : "Wrap lines")
                .accessibilityIdentifier("edit.wrap")
        }
    }

    @ViewBuilder private var change: some View {
        if let parts {
            ScrollViewReader { reader in
                ScrollView(wrap ? .vertical : [.vertical, .horizontal]) {
                    LazyVStack(alignment: .leading, spacing: 0) {
                        if large { largeHead }
                        ForEach(parts) { part in
                            section(part)
                        }
                        // At the largest sizes the long answer comes after what it is about:
                        // Yes and No keep their place below.
                        if large { ForEach(long, id: \.index) { row($0) }.padding(.horizontal, 16).padding(.top, 8) }
                    }
                    .padding(.bottom, 24)
                }
                .onAppear { if page.file > 0 { reader.scrollTo("file.\(page.file)", anchor: .top) } }
                .accessibilityIdentifier("edit.lines")
                if large, left > 0 { moreRow(reader) }
            }
        } else if failed {
            ContentUnavailableView {
                Label(EditWords.lost, systemImage: "exclamationmark.triangle")
            } actions: {
                Button("Try again") { Task { await read() } }.accessibilityIdentifier("edit.retry")
                if let openTerminal { Button(EditWords.terminal, action: openTerminal) }
            }
        } else {
            ProgressView(EditWords.reading).frame(maxWidth: .infinity, maxHeight: .infinity)
        }
    }

    @ViewBuilder private func section(_ part: Part) -> some View {
        if files.count > 1 {
            EditFileHeader(path: part.file.path, file: part.file).background(Theme.surface).id("file.\(part.id)")
        }
        if let why = part.file.notShown {
            note(why)
            terminalButton
        } else {
            if part.file.masked { note(EditWords.masked) }
            ForEach(part.lines) { line in
                if line.kind == .hunk {
                    if !part.file.isNew { EditLineHeader(line: line) }
                } else {
                    DiffRow(line: line, wrap: wrap)
                        .id("\(part.id).\(line.id)")
                        .onScrollVisibilityChange { visible in
                            if visible, line.isChanged { seen.insert("\(part.id).\(line.id)") }
                        }
                }
            }
            if part.file.truncated == true {
                note(EditWords.rest(shown: part.lines.filter(\.isChanged).count, of: part.file.added + part.file.deleted))
                terminalButton
            }
        }
    }

    private var largeHead: some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(EditWords.ask(files)).font(.body.weight(.semibold)).accessibilityAddTraits(.isHeader)
            if let one {
                Text(one.path).font(.subheadline)
                EditCounts(added: one.added, deleted: one.deleted)
                    .accessibilityElement(children: .ignore)
                    .accessibilityLabel(one.spokenCounts)
            }
        }
        .foregroundStyle(Theme.ink)
        .fixedSize(horizontal: false, vertical: true)
        .padding(16)
    }

    private func note(_ text: String) -> some View {
        Text(text)
            .font(.subheadline)
            .foregroundStyle(Theme.ink)
            .fixedSize(horizontal: false, vertical: true)
            .padding(.horizontal, 16)
            .padding(.vertical, 12)
    }

    @ViewBuilder private var terminalButton: some View {
        if let openTerminal {
            Button(action: openTerminal) {
                Text(EditWords.terminal).font(.subheadline.weight(.semibold)).foregroundStyle(Theme.blockedText).frame(minHeight: 44).contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .padding(.horizontal, 16)
        }
    }

    // MARK: - The largest text

    /// The changed lines that have not been on the screen yet.
    private var left: Int {
        (parts ?? []).reduce(0) { $0 + $1.lines.filter(\.isChanged).count } - seen.count
    }

    /// "59 more changed lines ›", always there while lines are hidden: to the next of them.
    private func moreRow(_ reader: ScrollViewProxy) -> some View {
        Button {
            for part in parts ?? [] {
                if let next = part.lines.first(where: { $0.isChanged && !seen.contains("\(part.id).\($0.id)") }) {
                    return reader.scrollTo("\(part.id).\(next.id)", anchor: .top)
                }
            }
        } label: {
            HStack {
                Text(EditWords.more(left, of: left + seen.count, isNew: one?.isNew == true)).foregroundStyle(Theme.ink).frame(maxWidth: .infinity, alignment: .leading)
                Image(systemName: "chevron.right").foregroundStyle(Theme.blockedText)
            }
            .font(.body.weight(.semibold))
            .fixedSize(horizontal: false, vertical: true)
            .padding(.horizontal, 16)
            .frame(minHeight: 44)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityIdentifier("edit.more")
    }

    /// A plain Yes and No, which stand side by side at the largest sizes; empty when there are none.
    private var pair: [PendingOption] {
        let options = pending.options ?? []
        guard large, let yes = options.first, let no = options.first(where: \.isNegative), yes.index != no.index,
              [yes, no].allSatisfy({ $0.displayLabel.count <= 4 && $0.displayDetail == nil }) else { return [] }
        return [yes, no]
    }

    private var long: [PendingOption] {
        pair.isEmpty ? [] : (pending.options ?? []).filter { option in !pair.contains { $0.index == option.index } }
    }

    // MARK: - The answers

    private var foot: some View {
        VStack(alignment: .leading, spacing: 8) {
            if !large {
                HStack(spacing: 8) {
                    Circle().fill(Theme.blocked).frame(width: 7, height: 7).accessibilityHidden(true)
                    Text(EditWords.ask(files)).font(.body.weight(.semibold)).foregroundStyle(Theme.ink).fixedSize(horizontal: false, vertical: true)
                }
                .padding(.bottom, 2)
            }
            if pair.isEmpty {
                ForEach(pending.options ?? [], id: \.index) { row($0) }
            } else {
                HStack(spacing: 8) { ForEach(pair, id: \.index) { row($0) } }
            }
            if case let .open(error?) = card.phase {
                Text(error).font(.caption).foregroundStyle(Theme.danger).fixedSize(horizontal: false, vertical: true)
            }
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 12)
    }

    private func row(_ option: PendingOption) -> some View {
        let sending: PendingOption? = if case let .sending(option) = card.phase { option } else { nil }
        return OptionRow(
            option: option, sending: sending?.index == option.index,
            enabled: card.acceptsTaps && !settling.waits(for: SettleMark(pending)),
            identifier: "edit.option.\(option.index)", factory: nil, ticked: nil
        ) { answer([option.index]) }
    }

    /// The change of this very question: another hash is another change.
    private func read() async {
        failed = false
        guard let load else { failed = true; return }
        do {
            let got = try await load(pending.id)
            guard got.hash == pending.edit?.hash, !got.files.isEmpty else { failed = true; return }
            parts = got.files.enumerated().map { Part(id: $0.offset, file: $0.element, lines: DiffParser.parse($0.element.diff ?? "")) }
        } catch {
            if !(error is CancellationError) { failed = true }
        }
    }
}
