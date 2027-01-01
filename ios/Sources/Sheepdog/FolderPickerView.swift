import SheepdogKit
import SwiftUI

/// "Choose a folder" (dev/reference/ws-contract.md "Folders"): New space, New
/// agent, New project and New shell browse the computer's project roots one level at a
/// time, paste or type a path, and make a new folder. Pushed inside the
/// sheet that asks; the daemon decides what can be used, and every path
/// sent back is one it gave or the user typed.
struct FolderPickerView: View {
    let purpose: FolderPicker.Purpose
    /// Folders that already have a space, tagged "space".
    var spacePaths: Set<String> = []
    /// The computer to browse; nil for the current one.
    var computerID: String?
    let choose: (FolderListing) -> Void

    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.dynamicTypeSize) private var typeSize
    @State private var nav = FolderNavigator()
    @State private var started = false
    @State private var typed = ""
    /// The New folder name being typed; nil while the row is closed.
    @State private var naming: String?
    @State private var creating = false
    @State private var createError: String?
    @FocusState private var nameFocused: Bool
    @ScaledMetric(relativeTo: .body) private var iconWidth: CGFloat = 26

    private var computer: String { model.computerName(computerID) }

    private func daemon<T>(_ body: @escaping @Sendable (DaemonClient) async throws -> T) async throws -> T {
        guard let computerID else { return try await model.daemon(body) }
        guard let other = model.fleet.model(computerID) else { throw ComputerFleet.Moved() }
        return try await other.request(as: DaemonClient.self, body)
    }

    var body: some View {
        List {
            Section { pasteBox }
                .listRowBackground(Color.clear)
                .listRowInsets(EdgeInsets(top: 4, leading: 0, bottom: 4, trailing: 0))
            switch nav.screen {
            case .loading:
                ProgressView("Reading \(computer)…")
                    .frame(maxWidth: .infinity, minHeight: 88)
                    .listRowBackground(Color.clear)
            case let .roots(roots):
                rootsList(roots)
            case let .folder(listing):
                folderList(listing)
            case let .failed(title, message):
                Section {
                    notice(title, message, action: "Try again") { reload() }
                        .accessibilityIdentifier("folders.failed")
                }
                if nav.lastBrowse != .roots {
                    Button("Project folders") { Task { await load(.roots) } }.frame(minHeight: 44)
                }
            }
        }
        .safeAreaInset(edge: .bottom) {
            if case let .folder(listing) = nav.screen, !listing.path.isEmpty { useBar(listing) }
        }
        .navigationTitle("Choose a folder")
        .navigationSubtitle("\(purpose.title) · \(computer)")
        .navigationBarTitleDisplayMode(.inline)
        .task {
            guard !started else { return }
            started = true
            await load(.roots)
        }
    }

    private var pasteBox: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 10) {
                TextField("Paste or type a path", text: $typed)
                    .font(.body.monospaced())
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
                    .submitLabel(.go)
                    .onSubmit(openTyped)
                    .padding(.horizontal, 12)
                    .frame(minHeight: 44)
                    .background(RoundedRectangle(cornerRadius: 12, style: .continuous).fill(Theme.card))
                    .overlay(RoundedRectangle(cornerRadius: 12, style: .continuous).strokeBorder(nav.pasteError == nil ? Theme.line : Theme.danger))
                    .accessibilityLabel("Folder path on \(computer)")
                    .accessibilityIdentifier("folders.path")
                    .onChange(of: typed) { nav.clearPasteError() }
                    // Only with VoiceOver on: under UI tests an announcement keeps an iPad busy for a minute.
                    .onChange(of: nav.pasteError) { if let error = $1, UIAccessibility.isVoiceOverRunning { AccessibilityNotification.Announcement(error).post() } }
                // The system button: no "Allow Paste" alert on every tap.
                PasteButton(payloadType: String.self) { strings in
                    Task { @MainActor in
                        typed = strings.first?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
                        openTyped()
                    }
                }
                .labelStyle(.iconOnly)
                .buttonBorderShape(.roundedRectangle(radius: 12))
                .accessibilityIdentifier("folders.paste")
            }
            if let error = nav.pasteError {
                Text(error).font(.footnote).foregroundStyle(Theme.danger).accessibilityIdentifier("folders.pasteError")
            }
        }
    }

    private func openTyped() {
        let text = typed.trimmingCharacters(in: .whitespacesAndNewlines)
        if !text.isEmpty { Task { await load(.paste(text)) } }
    }

    @ViewBuilder
    private func rootsList(_ roots: FolderRoots) -> some View {
        if let blocked = roots.needsAccess, !blocked.isEmpty { banner(blocked) }
        if roots.roots.isEmpty {
            Section {
                notice("No project folders are set on \(computer)", "Add one to supervisor.project_roots in its config, then try again.", action: "Try again") { reload() }
                    .accessibilityIdentifier("folders.noRoots")
            }
        } else {
            Section {
                ForEach(roots.roots) { root in
                    Button { Task { await load(.open(root.path)) } } label: {
                        row(root.display, detail: root.isMissing ? "Not found on \(computer)" : nil, tags: [], chevron: !root.isMissing)
                    }
                    .disabled(root.isMissing)
                    .accessibilityIdentifier("folders.root.\(root.name)")
                }
            } header: {
                Text("Project folders on \(computer)")
            } footer: {
                Text("Set in supervisor.project_roots on \(computer). Sheepdog opens folders only inside these.")
            }
        }
    }

    @ViewBuilder
    private func folderList(_ listing: FolderListing) -> some View {
        // Up (to the parent, or the roots at a root) and where the user is.
        let up = listing.parent == nil ? "Roots" : ((listing.display as NSString).deletingLastPathComponent as NSString).lastPathComponent
        // At accessibility sizes the path goes under Up, so neither breaks mid-word.
        let crumb = typeSize.isAccessibilitySize ? AnyLayout(VStackLayout(alignment: .leading, spacing: 6)) : AnyLayout(HStackLayout(spacing: 10))
        crumb {
            Button { Task { await load(listing.parent.map { .open($0) } ?? .roots) } } label: {
                Label(up, systemImage: "chevron.left")
                    .font(.subheadline.weight(.semibold))
                    .padding(.horizontal, 14)
                    .frame(minHeight: 44)
                    .background(Capsule().fill(Theme.fill))
            }
            .buttonStyle(.plain)
            .keyboardShortcut(.upArrow, modifiers: .command)
            .accessibilityLabel(listing.parent == nil ? "Back to the project folders" : "Up to \(up)")
            .accessibilityIdentifier("folders.up")
            Text(listing.display).font(.footnote.monospaced()).foregroundStyle(Theme.muted).accessibilityIdentifier("folders.current")
        }
        .listRowBackground(Color.clear)
        .listRowInsets(EdgeInsets())
        if !listing.needsAccess.isEmpty {
            banner(listing.needsAccess)
        } else if listing.entries.isEmpty {
            Section {
                notice("No folders inside", FolderPicker.canUse(listing, purpose) ? "Use this folder, or go up." : "Make one with New folder here, or go up.")
                    .accessibilityIdentifier("folders.empty")
            }
        } else {
            Section {
                ForEach(listing.entries) { entry in
                    Button { Task { await load(.open(entry.path)) } } label: {
                        row(entry.name, detail: nil, tags: (entry.isRepo ? ["repo"] : []) + (spacePaths.contains(entry.path) ? ["space"] : []), chevron: true)
                    }
                    .accessibilityIdentifier("folders.entry.\(entry.name)")
                }
            } header: {
                Text("Folders")
            } footer: {
                if listing.truncated { Text("More folders than shown. Paste the path instead.").accessibilityIdentifier("folders.truncated") }
            }
        }
        if FolderPicker.showsNewFolder(listing) {
            Section {
                newFolder(listing)
                    .padding(.horizontal, 16)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(RoundedRectangle(cornerRadius: 12, style: .continuous).strokeBorder(Theme.line, style: StrokeStyle(lineWidth: 1, dash: [4, 3])))
                    .listRowBackground(Color.clear)
                    .listRowInsets(EdgeInsets())
            }
        }
    }

    private func row(_ name: String, detail: String?, tags: [String], chevron: Bool) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: 12) {
            Image(systemName: "folder").foregroundStyle(Theme.muted).frame(width: iconWidth).accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 2) {
                Text(name).foregroundStyle(Theme.ink)
                if let detail { Text(detail).font(.footnote).foregroundStyle(Theme.muted) }
            }
            Spacer(minLength: 8)
            ForEach(tags, id: \.self) { tag in
                Text(tag).font(.caption2.weight(.semibold)).foregroundStyle(Theme.muted)
                    .padding(.horizontal, 6).padding(.vertical, 2).background(Capsule().fill(Theme.fill))
            }
            if chevron { Image(systemName: "chevron.right").font(.footnote.weight(.semibold)).foregroundStyle(Theme.chevron) }
        }
        .frame(minHeight: 44)
        .contentShape(Rectangle())
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(([name] + tags.map { $0 == "repo" ? "repository" : $0 } + [detail].compactMap { $0 }).joined(separator: ", "))
    }

    private func banner(_ items: [SpacesView.NeedsAccess]) -> some View {
        NeedsAccessBanner(items: items) { reload() }
            .listRowBackground(Color.clear)
            .accessibilityIdentifier("folders.needsAccess")
    }

    private func notice(_ title: String, _ message: String, action: String? = nil, perform: @escaping () -> Void = {}) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(title).font(.body.weight(.semibold)).foregroundStyle(Theme.ink)
            Text(message).font(.footnote).foregroundStyle(Theme.muted)
            if let action { Button(action, action: perform).buttonStyle(PillButtonStyle(fullWidth: false)).padding(.top, 4) }
        }
        .padding(.vertical, 4)
    }

    @ViewBuilder
    private func newFolder(_ listing: FolderListing) -> some View {
        if let name = naming {
            VStack(alignment: .leading, spacing: 8) {
                Text("New folder in \(listing.display)").font(.footnote).foregroundStyle(Theme.muted)
                HStack(spacing: 10) {
                    TextField("Name", text: Binding(get: { naming ?? "" }, set: { naming = $0; createError = nil }))
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                        .focused($nameFocused)
                        .onSubmit { Task { await create(in: listing) } }
                        .frame(minHeight: 44)
                        .onAppear { nameFocused = true }
                        .accessibilityLabel("New folder name")
                        .accessibilityIdentifier("folders.newName")
                    Button("Create") { Task { await create(in: listing) } }
                        .buttonStyle(PillButtonStyle(prominent: true, fullWidth: false))
                        .disabled(!FolderPicker.validName(name) || creating)
                        .accessibilityIdentifier("folders.create")
                }
                if let error = createError ?? FolderPicker.nameProblem(name) {
                    Text(error).font(.footnote).foregroundStyle(Theme.danger).accessibilityIdentifier("folders.newError")
                }
            }
            .padding(.vertical, 4)
        } else {
            Button { naming = ""; createError = nil } label: {
                Label("New folder here", systemImage: "folder.badge.plus").foregroundStyle(Theme.primaryText).frame(minHeight: 44)
            }
            .accessibilityIdentifier("folders.new")
        }
    }

    private func create(in listing: FolderListing) async {
        guard let name = naming, FolderPicker.validName(name), !creating else { return }
        creating = true
        defer { creating = false }
        do {
            let parent = listing.path
            let made = try await daemon { try await $0.newFolder(parent: parent, name: name) }
            await load(.open(made.path))
            if UIAccessibility.isVoiceOverRunning { AccessibilityNotification.Announcement("Created and opened \(name)").post() }
        } catch let failure as FolderFailure {
            createError = FolderPicker.createError(failure, name: name, parent: listing.display, computer: computer)
        } catch {
            createError = model.requestFailure(error, for: computerID).message
        }
    }

    private func useBar(_ listing: FolderListing) -> some View {
        // New space on a folder that has one already would make a second.
        let taken = purpose == .space && spacePaths.contains(listing.path)
        return VStack(spacing: 6) {
            if let hint = taken ? "\(listing.name) already has a space." : FolderPicker.useHint(listing, purpose) {
                Text(hint).font(.footnote).foregroundStyle(Theme.muted).multilineTextAlignment(.center)
            }
            Button(FolderPicker.useLabel(listing, purpose)) { choose(listing) }
                .buttonStyle(PillButtonStyle(prominent: true))
                .disabled(taken || !FolderPicker.canUse(listing, purpose))
                .accessibilityIdentifier("folders.use")
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 10)
        .background(.bar)
    }

    private func reload() { Task { await load(nav.lastBrowse) } }

    private func load(_ request: FolderNavigator.Request) async {
        // A browse closes the New folder row: its name and error were for the old folder.
        if case .paste = request {} else { naming = nil; createError = nil }
        let ticket = nav.begin(request)
        let answer: FolderNavigator.Answer
        do {
            switch request {
            case .roots: answer = .roots(try await daemon { try await $0.folderRoots() })
            case let .open(path), let .paste(path): answer = .folder(try await daemon { try await $0.folder(path: path) })
            }
        } catch let failure as FolderFailure {
            answer = .refused(failure)
        } catch {
            let failure = model.requestFailure(error, for: computerID)
            answer = .failed(title: failure.title, message: failure.message)
        }
        nav.finish(ticket, answer)
    }
}
