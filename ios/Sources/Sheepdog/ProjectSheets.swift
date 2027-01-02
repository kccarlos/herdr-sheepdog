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
        Button { dismiss() } label: { ProjectCloseMark() }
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
