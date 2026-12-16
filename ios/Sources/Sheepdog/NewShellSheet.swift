import SheepdogKit
import SwiftUI

/// + ▸ New shell ▸ Where: the spaces on the voice computer, the one the
/// user was last in first and marked, and "Choose another folder…" (the
/// folder picker). One tap opens the shell in its own window. Shells on
/// other computers come later: a shell window has no computer yet.
struct NewShellSheet: View {
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.dismiss) private var dismiss
    @Environment(\.dynamicTypeSize) private var typeSize

    private enum Load: Equatable {
        case loading
        case failed(RequestFailure)
        case loaded(SpacesView)
    }

    @State private var load: Load = .loading
    @State private var choosing = false
    @ScaledMetric(relativeTo: .body) private var iconWidth: CGFloat = 26

    var body: some View {
        NavigationStack {
            content
                .navigationTitle("New shell")
                .navigationSubtitle("Where")
                .navigationBarTitleDisplayMode(.inline)
                .toolbar {
                    ToolbarItem(placement: .cancellationAction) { Button("Cancel") { dismiss() } }
                }
                .navigationDestination(isPresented: $choosing) {
                    FolderPickerView(purpose: .shell, spacePaths: spacePaths) { open($0.path) }
                }
        }
        .task { await fetch() }
    }

    @ViewBuilder private var content: some View {
        switch load {
        case .loading:
            ProgressView("Loading spaces…")
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        case let .failed(failure):
            ContentUnavailableView {
                Label(failure.title, systemImage: failure.isSlow ? "hourglass" : "wifi.slash")
            } description: {
                Text(failure.message)
            } actions: {
                Button("Try again") { Task { await fetch() } }
                Button("Open in the first project folder") { open(nil) }
                    .accessibilityIdentifier("newShell.anyway")
            }
            .accessibilityIdentifier("newShell.failed")
        case let .loaded(view):
            let rows = ShellWhere.rows(view, lastPane: model.lastAgentPane)
            List {
                Section {
                    ForEach(rows) { row in
                        Button { open(row.path) } label: { place(row) }
                            .listRowBackground(row.isDefault ? Theme.accentSoft : nil)
                            .accessibilityIdentifier(row.isDefault ? "newShell.default" : "newShell.space.\(row.name)")
                    }
                } header: {
                    if !view.spaces.isEmpty { Text("Spaces") }
                } footer: {
                    if !model.foldersAvailable { Text("Tap a space to open a shell there. The default is the space you were last in.") }
                }
                if model.foldersAvailable {
                    Section {
                        Button { choosing = true } label: {
                            Label("Choose another folder…", systemImage: "folder")
                                .foregroundStyle(Theme.primaryText)
                                .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
                        }
                        .accessibilityIdentifier("newShell.chooseFolder")
                    } header: {
                        Text("Elsewhere")
                    } footer: {
                        Text("Tap a space to open a shell there. The default is the space you were last in.")
                    }
                }
            }
            .accessibilityIdentifier("newShell.where")
        }
    }

    private func place(_ row: ShellWhere.Row) -> some View {
        // At accessibility sizes: no icon, and DEFAULT goes under the name.
        let ax = typeSize.isAccessibilitySize
        let stack = ax ? AnyLayout(VStackLayout(alignment: .leading, spacing: 4)) : AnyLayout(HStackLayout(alignment: .firstTextBaseline, spacing: 12))
        return stack {
            if !ax {
                Image(systemName: "apple.terminal")
                    .foregroundStyle(Theme.muted)
                    .frame(width: iconWidth)
                    .accessibilityHidden(true)
            }
            VStack(alignment: .leading, spacing: 2) {
                Text(row.name).font(.body.weight(.semibold)).foregroundStyle(Theme.ink)
                Text(row.detail).font(.footnote).foregroundStyle(Theme.muted)
            }
            if !ax { Spacer(minLength: 8) }
            if row.isDefault {
                Text("DEFAULT").font(.caption.weight(.bold)).foregroundStyle(Theme.primaryText)
            }
        }
        .frame(minHeight: 44)
        .contentShape(Rectangle())
        .accessibilityElement(children: .combine)
        .accessibilityLabel(row.isDefault ? "\(row.name), \(row.detail), default" : "\(row.name), \(row.detail)")
        .accessibilityHint("Opens a shell here")
    }

    private var spacePaths: Set<String> {
        if case let .loaded(view) = load { return Set(view.spaces.map(\.path)) }
        return []
    }

    /// The sheet closes, then the shell's window opens (a push under a
    /// closing sheet is lost). nil: the first project folder.
    private func open(_ path: String?) {
        model.presentation.dismiss(then: .openWindow(.shell(cwd: path)))
    }

    private func fetch() async {
        load = .loading
        do {
            let view = try await model.daemon { try await $0.spaces() }
            load = .loaded(view)
        } catch {
            load = .failed(model.requestFailure(error))
        }
    }
}
