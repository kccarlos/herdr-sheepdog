import ImageIO
import PhotosUI
import SheepdogKit
import SwiftUI
import UniformTypeIdentifiers

/// What is there of a plan's files, below the assistant's words, and the ways to add and remove them.
/// The rules are in `PlanCard` (PlanFiles.swift).
struct PlanFilesSection: View {
    @Binding var card: PlanCard?
    @Binding var busy: String?
    let computer: ComputerModel?
    /// Reads the plan again; the number is of a file that was removed here.
    let reload: @MainActor (Int?) async -> Void
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.dynamicTypeSize) private var typeSize
    @State private var entry: Int?
    @State private var showPhotos = false
    @State private var photos: [PhotosPickerItem] = []
    @State private var showFiles = false
    /// The upload on its way: one at a time, so that one that fails leaves the others alone.
    @State private var sending: Task<Void, Never>?
    @State private var reading: Task<Void, Never>?

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            if let card, card.takesFiles || !card.fileRows.isEmpty {
                Text("Files").font(.headline).accessibilityAddTraits(.isHeader)
                ForEach(card.fileRows) { row($0, takesFiles: card.takesFiles) }
                if let problem = card.fileProblem {
                    Text(verbatim: problem).font(.footnote.weight(.semibold)).foregroundStyle(Theme.danger)
                }
                if card.takesFiles, card.room > 0 {
                    addMenu(card.addTitle, entry: nil, label: card.addTitle)
                } else if card.takesFiles {
                    Text("A plan takes at most \(PlanCard.maxFiles) files.").font(.footnote).foregroundStyle(Theme.muted)
                }
            }
        }
        .photosPicker(isPresented: $showPhotos, selection: $photos, maxSelectionCount: entry == nil ? max(1, card?.room ?? 1) : 1, matching: .images,
                      preferredItemEncoding: .current) // as it is, so that its SHA-256 can match the list's
        .onChange(of: photos) { _, items in
            guard !items.isEmpty else { return }
            photos = []
            let exact = card?.isExact(entry) == true
            take(items.count == 1 ? "1 photo" : "\(items.count) photos") { await Self.read(items, exact: exact) }
        }
        .fileImporter(isPresented: $showFiles, allowedContentTypes: [.data], allowsMultipleSelection: entry == nil) { result in
            guard case let .success(picked) = result, let room = card?.room else { return }
            let urls = Array(picked.prefix(room))
            take(urls.map(\.lastPathComponent).joined(separator: ", ")) {
                let (files, problem) = await Self.read(urls)
                return (files, urls.count < picked.count ? "Only \(urls.count) of \(picked.count) were taken. A plan takes at most \(PlanCard.maxFiles) files." : problem)
            }
        }
        .onDisappear(perform: close)
    }

    private func row(_ row: PlanFileRow, takesFiles: Bool) -> some View {
        var stacked = typeSize.isAccessibilitySize
        if case .failed = row.what { stacked = true } // two buttons
        let layout = stacked ? AnyLayout(VStackLayout(alignment: .leading, spacing: 10)) : AnyLayout(HStackLayout(spacing: 10))
        return layout {
            VStack(alignment: .leading, spacing: 2) {
                Text(verbatim: row.title).font(.body.weight(.semibold)).foregroundStyle(Theme.ink)
                if let detail = row.detail { Text(verbatim: detail).font(.footnote).foregroundStyle(Theme.muted) }
                if let problem = row.problem { Text(verbatim: problem).font(.footnote).foregroundStyle(Theme.danger) }
                if let note = row.note { Text(verbatim: note).font(.footnote).foregroundStyle(Theme.muted) }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .accessibilityElement(children: .combine)
            if takesFiles { buttons(row) }
        }
        .padding(12)
        .background(Theme.card, in: .rect(cornerRadius: Theme.Radius.card))
        .overlay(RoundedRectangle(cornerRadius: Theme.Radius.card).strokeBorder(Theme.line))
    }

    @ViewBuilder
    private func buttons(_ row: PlanFileRow) -> some View {
        let name = row.detail ?? ""
        switch row.what {
        case let .missing(entry):
            addMenu("Add", entry: entry, label: "Add file \(entry)")
        case let .added(n):
            button("Remove", label: "Remove \(name)") { remove(n) }
        case let .adding(id):
            button("Cancel", label: "Cancel adding \(name)") { drop(id) }
        case let .failed(id, canRetry):
            let pair = typeSize.isAccessibilitySize ? AnyLayout(VStackLayout(alignment: .leading, spacing: 10)) : AnyLayout(HStackLayout(spacing: 10))
            pair {
                if canRetry {
                    button("Try again", label: "Try again to add \(name)") {
                        card?.retryUpload(id)
                        send()
                    }
                }
                button("Remove", label: "Remove \(name)") { drop(id) }
            }
        }
    }

    private func button(_ title: String, label: String, action: @escaping () -> Void) -> some View {
        Button(title, action: action).buttonStyle(PillButtonStyle(fullWidth: false)).disabled(busy != nil)
            .accessibilityLabel(label)
    }

    private func addMenu(_ title: String, entry: Int?, label: String) -> some View {
        stableMenu(title, probe: "plan.file") { _ in
            Button { self.entry = entry; showPhotos = true } label: { Label("Photo", systemImage: "photo") }
            Button { pickFile(entry) } label: { Label("File", systemImage: "doc") }.accessibilityIdentifier("plan.file.pick")
        } label: { Text($0) }
            .menuStyle(.button).buttonStyle(PillButtonStyle(fullWidth: false)).disabled(busy != nil || card?.reading != nil || card?.room == 0)
            .accessibilityLabel(label).accessibilityIdentifier("plan.file.add.\(entry ?? 0)")
    }

    private func pickFile(_ entry: Int?) {
        self.entry = entry
        #if DEBUG
        if let made = DebugLaunch.planFile { return take(made.name) { ([made], nil) } }
        #endif
        showFiles = true
    }

    /// Reads what was picked, which can take long from iCloud, then sends it.
    private func take(_ name: String, _ read: @escaping @MainActor () async -> ([Attachments.LoadedFile], problem: String?)) {
        let entry = entry
        guard busy == nil, card?.reading == nil, let id = card?.read(name, entry: entry) else { return }
        reading = Task {
            let (files, problem) = await read()
            guard !Task.isCancelled, card?.reading?.id == id else { return }
            card?.pick(files, entry: entry)
            card?.fileProblem = problem
            if let problem { announce(problem) }
            send()
        }
    }

    private static func read(_ urls: [URL]) async -> ([Attachments.LoadedFile], problem: String?) {
        var files: [Attachments.LoadedFile] = [], problem: String?
        for url in urls {
            switch await Attachments.loadFile(at: url) {
            case let .success(file): files.append(file)
            case .failure(.tooLarge): problem = "\(url.lastPathComponent) was not added. A file has at most 20 MB."
            case .failure(.unreadable): problem = "\(url.lastPathComponent) was not added. This file could not be read."
            }
        }
        return (files, problem)
    }

    private static func read(_ items: [PhotosPickerItem], exact: Bool) async -> ([Attachments.LoadedFile], problem: String?) {
        var files: [Attachments.LoadedFile] = [], problem: String?
        for item in items {
            guard !Task.isCancelled else { break }
            do {
                guard let photo = try await item.loadTransferable(type: PickedPhoto.self) else { throw Attachments.LoadError.unreadable }
                guard let file = await Task.detached(operation: { Self.photo(photo.data, exact: exact) }).value else { throw Attachments.LoadError.unreadable }
                files.append(file)
            } catch Attachments.LoadError.tooLarge {
                problem = "A photo was not added. A file has at most 20 MB."
            } catch {
                problem = "A photo was not added. It could not be read."
            }
        }
        return (files, problem)
    }

    /// A new JPEG, like the Attach button's, so the time and place it was taken are not in it. `exact`: the
    /// photo as it is, when the daemon takes its format, because the list has its checksum.
    nonisolated static func photo(_ data: Data, exact: Bool) -> Attachments.LoadedFile? {
        let type = CGImageSourceCreateWithData(data as CFData, nil).flatMap(CGImageSourceGetType).flatMap { UTType($0 as String) }
        if exact, let type, [.png, .jpeg, .gif, .webP].contains(type), let ending = type.preferredFilenameExtension {
            return .init(data: data, name: "photo.\(ending)", mimeType: type.preferredMIMEType ?? "image/\(ending)")
        }
        return UIImage(data: data)?.jpegData(compressionQuality: 0.85).map { .init(data: $0, name: "photo.jpg", mimeType: "image/jpeg") }
    }

    private func send() {
        guard sending == nil, let upload = card?.nextUpload, let planID = card?.plan.id, let computer else { return }
        sending = Task {
            let end = ActionRunner.background?.begin("sheepdog plan file")
            defer { end?() }
            let name = upload.file.name
            do {
                let plan = try await computer.request(as: DaemonClient.self) { try await $0.addPlanFile(planID, upload) }
                guard !Task.isCancelled else {
                    Task { await reload(nil) } // cancelled too late: it is there, and the card says so
                    return
                }
                card?.show(plan)
                card?.dropUpload(upload.id)
                announce("\(name) was added.")
            } catch {
                guard !Task.isCancelled else { return }
                card?.uploadFailed(upload.id, error, computerName: computer.name, linkUsable: computer.link.isUsable)
                await reload(nil)
                guard !Task.isCancelled else { return }
                if let why = card?.uploads.first(where: { $0.id == upload.id })?.failure { announce("\(name) was not added. \(why)") }
            }
            sending = nil
            send()
        }
    }

    private func drop(_ id: UUID) {
        if card?.reading?.id == id {
            reading?.cancel()
        } else if card?.nextUpload?.id == id {
            sending?.cancel()
            sending = nil
        }
        card?.dropUpload(id)
        send()
    }

    private func remove(_ n: Int) {
        guard let computer, let planID = card?.plan.id, busy == nil else { return }
        let name = card?.plan.added?.first { $0.n == n }?.name ?? "The file"
        busy = "Remove"
        card?.fileProblem = nil
        Task {
            defer { busy = nil }
            do {
                let plan = try await computer.actions.run("plan.file:\(planID):\(n)", .init(timeout: 15), as: DaemonClient.self) { try await $0.removePlanFile(planID, n) }
                card?.show(plan, removed: n)
                announce("\(name) was removed.")
            } catch {
                card?.removeFailed(n, error, computerName: computer.name, linkUsable: computer.link.isUsable)
                await reload(n)
                if let problem = card?.fileProblem { announce(problem) }
            }
        }
    }

    /// The sheet was closed: what is still on its way is not added.
    private func close() {
        sending?.cancel()
        reading?.cancel()
        guard let card, card.plan.isOpen, case let cut = card.unfinished, !cut.isEmpty else { return }
        model.notices.banner = .init(tone: .warning, message: "Not added to the plan “\(card.plan.title)”, because it was closed: \(cut.joined(separator: ", "))")
    }

    private func announce(_ text: String) { AccessibilityNotification.Announcement(text).post() }
}

/// A photo from the picker, whose size is looked at before it is read.
private struct PickedPhoto: Transferable {
    let data: Data

    static var transferRepresentation: some TransferRepresentation {
        FileRepresentation(importedContentType: .image) { received in
            let size = try received.file.resourceValues(forKeys: [.fileSizeKey]).fileSize ?? 0
            guard size <= Attachments.maxBytes else { throw Attachments.LoadError.tooLarge }
            return PickedPhoto(data: try Data(contentsOf: received.file))
        }
    }
}
