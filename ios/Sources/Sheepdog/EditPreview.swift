import SheepdogKit
import SwiftUI
import UIKit

/// What the card of a change needs from the app: the whole change, by the card's
/// question id, and the agent's terminal (its computer: nil for the current one).
struct EditActions {
    let load: (String) async throws -> PendingEditFull
    let terminal: (String, String?) -> Void

    /// The same from a sheet, which has to close before a window opens.
    func opening(_ after: @escaping (@escaping () -> Void) -> Void) -> EditActions {
        EditActions(load: load) { pane, computer in after { terminal(pane, computer) } }
    }
}

private struct EditActionsKey: EnvironmentKey {
    static let defaultValue: EditActions? = nil
}

private struct EditGiveKey: EnvironmentKey {
    static let defaultValue: CGFloat = 0
}

extension EnvironmentValues {
    /// How many points the lines of a change leave, so that its answers are in view (`FloatingQuestions`).
    var editGive: CGFloat {
        get { self[EditGiveKey.self] }
        set { self[EditGiveKey.self] = newValue }
    }

    /// Nil where no agent is real (the demo).
    var editActions: EditActions? {
        get { self[EditActionsKey.self] }
        set { self[EditActionsKey.self] = newValue }
    }
}

/// The whole change is open, from this file on.
struct EditPage: Identifiable, Hashable {
    let file: Int
    var id: Int { file }
}

/// The change a question is about, between the question and its answers: as many
/// whole lines as leave the answers on the screen, or why there are none.
struct EditPreview: View {
    let question: PendingAction
    let edit: PendingEdit
    let idPrefix: String
    let openTerminal: (() -> Void)?
    /// Set where the card scrolls and has the way to the hidden lines under that (`EditMoreRow`):
    /// takes how many they are.
    var hidden: ((Int) -> Void)?
    /// Opens the whole change, at a file.
    let seeAll: (Int) -> Void

    @State private var width: CGFloat = 0
    @Environment(\.horizontalSizeClass) private var sizeClass
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @Environment(\.editGive) private var give

    var body: some View {
        if edit.state == .unknown || (edit.state != .reading && edit.files.isEmpty) {
            unknown
        } else {
            VStack(alignment: .leading, spacing: 0) {
                if edit.state == .reading {
                    if let name = question.editFileName { EditFileHeader(path: name) }
                    note(EditWords.reading).foregroundStyle(Theme.muted)
                } else if edit.files.count > 1 {
                    ForEach(Array(edit.files.enumerated()), id: \.offset) { index, file in
                        if index > 0 { Rectangle().fill(Theme.line).frame(height: 1) }
                        row(file, index: index)
                    }
                } else if let file = edit.files.first {
                    EditFileHeader(path: file.path, file: file)
                    if let why = file.notShown {
                        Rectangle().fill(Theme.line).frame(height: 1)
                        note(why)
                        terminalButton.padding(.horizontal, 12)
                    } else {
                        lines(file)
                    }
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(Theme.card)
            .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
            .overlay(RoundedRectangle(cornerRadius: 12, style: .continuous).strokeBorder(Theme.line))
            .onGeometryChange(for: CGFloat.self) { $0.size.width.rounded() } action: { width = $0 }
            .accessibilityElement(children: .contain)
            .accessibilityIdentifier("\(idPrefix).edit")
        }
    }

    private var unknown: some View {
        HStack(alignment: .top, spacing: 10) {
            Image(systemName: "doc").foregroundStyle(Theme.ink).accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 0) {
                Text(EditWords.unknown).foregroundStyle(Theme.ink).fixedSize(horizontal: false, vertical: true)
                terminalButton
            }
        }
        .font(.subheadline)
        .padding(.horizontal, 12)
        .padding(.top, 10)
        .padding(.bottom, openTerminal == nil ? 10 : 0)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Theme.fill, in: RoundedRectangle(cornerRadius: 12, style: .continuous))
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("\(idPrefix).edit")
    }

    private func note(_ text: String) -> some View {
        Text(text)
            .font(.subheadline)
            .fixedSize(horizontal: false, vertical: true)
            .padding(12)
            .frame(maxWidth: .infinity, alignment: .leading)
    }

    @ViewBuilder private var terminalButton: some View {
        if let openTerminal {
            Button(action: openTerminal) {
                Text(EditWords.terminal)
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(Theme.blockedText)
                    .frame(minHeight: 44)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityIdentifier("\(idPrefix).edit.terminal")
        }
    }

    private func row(_ file: PendingEdit.File, index: Int) -> some View {
        SteadyButton { seeAll(index) } label: {
            EditFileHeader(path: file.path, file: file, opens: true)
        }
        .buttonStyle(.plain)
        .accessibilityHint("Shows the whole change")
        .accessibilityIdentifier("\(idPrefix).edit.file.\(index)")
    }

    /// At the accessibility sizes two or three lines would fill the card: there the
    /// change is read in full, one tap away, or in a card that scrolls.
    private var most: Int {
        if dynamicTypeSize.isAccessibilitySize { return hidden == nil ? 0 : EditFit.phone }
        return sizeClass == .regular ? EditFit.pad : EditFit.phone
    }

    private func lines(_ file: PendingEdit.File) -> some View {
        let all = DiffParser.parse(edit.head ?? "")
        let font = UIFont.monospacedSystemFont(ofSize: UIFont.preferredFont(forTextStyle: .footnote).pointSize, weight: .regular)
        let letter = ("0" as NSString).size(withAttributes: [.font: font]).width
        let isNarrow = width <= EditFit.narrow
        let columns = Int((width - 30) / max(letter, 1))
        let most = self.most, mostChanged = isNarrow ? EditFit.narrowChanged : .max
        var count = width > 0 ? EditFit.count(all, columns: columns, most: most, mostChanged: mostChanged, slack: most > 0 ? EditFit.slack : 0) : 0
        if give > 0, count > 0 {
            // `DiffRow` has a point over and under its letters.
            let fits = EditFit.rows(of: all.prefix(count), columns: columns, rowHeight: font.lineHeight.rounded(.up) + 2, give: give, more: count == all.count ? 45 : 0)
            count = EditFit.count(all, columns: columns, most: min(most, fits), mostChanged: mostChanged)
        }
        let shown = Array(all.prefix(count))
        let left = file.added + file.deleted - shown.filter(\.isChanged).count
        return VStack(alignment: .leading, spacing: 0) {
            ForEach(shown) { line in
                if line.kind == .hunk {
                    if !file.isNew { EditLineHeader(line: line) }
                } else {
                    DiffRow(line: line, wrap: true)
                }
            }
            if left > 0, hidden == nil {
                Rectangle().fill(Theme.line).frame(height: 1)
                EditMoreRow(file: file, left: left, idPrefix: idPrefix) { seeAll(0) }
            }
            if file.masked {
                Rectangle().fill(Theme.line).frame(height: 1)
                note(EditWords.masked)
            }
        }
        .onChange(of: left, initial: true) { _, left in hidden?(left) }
    }
}

/// "59 more changed lines   See all ›": to the lines that do not stand on the card. At the
/// accessibility sizes the words need the whole row, and the arrow says the rest.
struct EditMoreRow: View {
    let file: PendingEdit.File
    let left: Int
    let idPrefix: String
    let action: () -> Void
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    private var isLarge: Bool { dynamicTypeSize.isAccessibilitySize }
    private var words: String { EditWords.more(left, of: file.added + file.deleted, isNew: file.isNew) }

    var body: some View {
        SteadyButton(action: action) {
            HStack(spacing: 6) {
                Text(words)
                    .fontWeight(isLarge ? .semibold : .regular)
                    .foregroundStyle(Theme.ink)
                    .frame(maxWidth: .infinity, alignment: .leading)
                if !isLarge { Text("See all").fontWeight(.semibold).foregroundStyle(Theme.blockedText).fixedSize() }
                Image(systemName: "chevron.right").font(.caption.weight(.semibold)).foregroundStyle(Theme.blockedText)
            }
            .font(.subheadline)
            .multilineTextAlignment(.leading)
            .fixedSize(horizontal: false, vertical: true)
            .padding(.horizontal, 12)
            .padding(.vertical, 8)
            .frame(minHeight: 44)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("\(words). See all")
        .accessibilityAddTraits(.isButton)
        .accessibilityIdentifier("\(idPrefix).edit.all")
    }
}

/// "src/webhook.ts   +41 −23": a file of a change.
struct EditFileHeader: View {
    let path: String
    var file: PendingEdit.File?
    /// It leads to the whole change.
    var opens = false
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    var body: some View {
        ViewThatFits(in: .horizontal) {
            HStack(spacing: 8) { name(path).fixedSize(); Spacer(minLength: 8); counts }
            VStack(alignment: .leading, spacing: 2) { name(path).fixedSize(); counts }
            // The folder over the file, so that no word is broken.
            VStack(alignment: .leading, spacing: 2) { name(EditWords.folded(path)).fixedSize(); counts }
            VStack(alignment: .leading, spacing: 2) { name(EditWords.breakable(path)).fixedSize(horizontal: false, vertical: true); counts }
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 8)
        .frame(maxWidth: .infinity, minHeight: opens ? 44 : 36, alignment: .leading)
        .contentShape(Rectangle())
        .accessibilityElement(children: .ignore)
        .accessibilityLabel([path, file?.isNew == true ? "new file" : nil, file?.state == .shown || file == nil ? nil : "not shown", file?.spokenCounts].compactMap { $0 }.joined(separator: ", "))
    }

    private func name(_ words: String) -> some View {
        HStack(spacing: 8) {
            // At the accessibility sizes the name needs its room.
            if !dynamicTypeSize.isAccessibilitySize { Image(systemName: "doc").font(.footnote) }
            Text(words).font(.system(.footnote, design: .monospaced).weight(.semibold)).multilineTextAlignment(.leading)
        }
        .foregroundStyle(Theme.ink)
    }

    @ViewBuilder private var counts: some View {
        if let file {
            HStack(spacing: 6) {
                if file.isNew { Text("New file").foregroundStyle(Theme.muted) }
                if file.state != .shown, opens { Text("not shown").foregroundStyle(Theme.muted) }
                EditCounts(added: file.added, deleted: file.deleted)
                if opens { Image(systemName: "chevron.right").font(.caption.weight(.semibold)).foregroundStyle(Theme.muted) }
            }
            .font(.footnote)
        }
    }
}

struct EditCounts: View {
    let added: Int
    let deleted: Int

    var body: some View {
        HStack(spacing: 6) {
            if added > 0 { Text("+\(added)").foregroundStyle(DiffColors.added) }
            if deleted > 0 { Text("−\(deleted)").foregroundStyle(DiffColors.removed) }
        }
        .font(.system(.footnote, design: .monospaced).weight(.semibold))
    }
}

/// "Line 42", over the lines that begin there.
struct EditLineHeader: View {
    let line: DiffLine

    var body: some View {
        Text("Line \(DiffParser.firstLine(line.text))")
            .font(.system(.caption, design: .monospaced))
            .foregroundStyle(Theme.muted)
            .padding(.horizontal, 12)
            .padding(.vertical, 6)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(Theme.fill)
    }
}
