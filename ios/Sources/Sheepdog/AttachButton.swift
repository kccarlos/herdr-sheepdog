import PhotosUI
import SheepdogKit
import SwiftUI
import UIKit
import UniformTypeIdentifiers

/// The composer's 📎 (dev/design/0006-phone-terminal.md §5 "Attachments"):
/// one menu with Photo, Camera, File and Paste image. Each file uploads to
/// the daemon, which keeps it on the computer, and `onAttached` gets its
/// path there for the prompt. Up to 10 photos go one after another, in the
/// order they were picked; one that fails leaves the others alone.
struct AttachButton: View {
    let upload: (Data, String, String) async throws -> AttachmentReply
    let onAttached: (AttachmentReply) -> Void
    var onBusy: (Bool) -> Void = { _ in }
    var identifier = "agentScreen.attach"
    var symbol = "paperclip"
    var label = "Attach"
    var color = Color.secondary
    var side: CGFloat = 32

    static let maxPhotos = 10

    @State private var showPhotos = false
    @State private var photoItems: [PhotosPickerItem] = []
    @State private var showFiles = false
    @State private var showCamera = false
    @State private var uploading = false
    /// "2 of 5", when more than one is on its way.
    @State private var progress: String?
    @State private var failure: String?
    @State private var details: String?
    @State private var retry: [Outgoing] = []

    /// What the menu offers besides Photo and File.
    private struct Sources: Equatable {
        var camera: Bool
        var pasteImage: Bool
    }

    /// One file to send, read only when its turn comes.
    private struct Outgoing {
        var label = "File"
        let load: @MainActor () async throws -> Attachments.LoadedFile
    }

    private struct Unreadable: Error {
        let message: String
    }

    var body: some View {
        Group {
            if uploading {
                HStack(spacing: 4) {
                    ProgressView()
                    if let progress {
                        Text(progress).font(.caption).foregroundStyle(.secondary).fixedSize()
                    }
                }
                .frame(minWidth: side, minHeight: side)
                .accessibilityElement(children: .ignore)
                .accessibilityLabel(progress.map { "Uploading \($0)" } ?? "Uploading")
            } else {
                // From values only (`StableMenu`): an open menu stays still
                // while the window re-renders.
                stableMenu(
                    Sources(camera: UIImagePickerController.isSourceTypeAvailable(.camera), pasteImage: UIPasteboard.general.hasImages),
                    probe: "attach"
                ) { sources in
                    Button { showPhotos = true } label: { Label("Photo", systemImage: "photo") }
                    if sources.camera {
                        Button { showCamera = true } label: { Label("Camera", systemImage: "camera") }
                    }
                    Button { showFiles = true } label: { Label("File", systemImage: "doc") }
                    if sources.pasteImage {
                        Button { pasteImage() } label: { Label("Paste image", systemImage: "doc.on.clipboard") }
                    }
                } label: { _ in
                    Image(systemName: symbol)
                        .font(.system(size: 20, weight: .regular))
                        .foregroundStyle(color)
                        .frame(width: side, height: side)
                        .contentShape(Rectangle())
                }
                .accessibilityLabel(label)
                .accessibilityHint("Attach photos or a file. They stay on your computer and their paths go into the prompt.")
            }
        }
        .accessibilityIdentifier(identifier)
        .photosPicker(isPresented: $showPhotos, selection: $photoItems, maxSelectionCount: Self.maxPhotos,
                      selectionBehavior: .ordered, matching: .images)
        .onChange(of: photoItems) { _, items in
            guard !items.isEmpty else { return }
            photoItems = []
            send(items.enumerated().map { index, item in
                Outgoing(label: "Photo \(index + 1)") { try await Self.photo(item) }
            })
        }
        .fileImporter(isPresented: $showFiles, allowedContentTypes: [.image, .pdf, .text, .sourceCode, .json, .data]) { result in
            if case let .success(url) = result {
                send([Outgoing { try await Attachments.loadFile(at: url).get() }])
            }
        }
        .fullScreenCover(isPresented: $showCamera) {
            CameraPicker { image in
                showCamera = false
                if let image, let data = image.jpegData(compressionQuality: 0.85) {
                    send(data, "photo.jpg", "image/jpeg")
                }
            }
            .ignoresSafeArea()
        }
        .alert(failure ?? "", isPresented: Binding(get: { failure != nil }, set: { if !$0 { failure = nil } })) {
            if !retry.isEmpty {
                Button("Retry") { send(retry) }
            }
            Button("OK", role: .cancel) {}
        } message: {
            if let details { Text(details) }
        }
    }

    private static func photo(_ item: PhotosPickerItem) async throws -> Attachments.LoadedFile {
        // HEIC and other formats go as JPEG, which every agent reads.
        guard let data = try? await item.loadTransferable(type: Data.self),
              let jpeg = UIImage(data: data)?.jpegData(compressionQuality: 0.85) else {
            throw Unreadable(message: "Could not read that photo.")
        }
        return Attachments.LoadedFile(data: jpeg, name: "photo.jpg", mimeType: "image/jpeg")
    }

    private func pasteImage() {
        guard let image = UIPasteboard.general.image, let data = image.pngData() else {
            failure = "There is no image to paste."
            details = nil
            retry = []
            return
        }
        send(data, "pasted.png", "image/png")
    }

    private func send(_ data: Data, _ name: String, _ type: String) {
        send([Outgoing { Attachments.LoadedFile(data: data, name: name, mimeType: type) }])
    }

    private func send(_ files: [Outgoing]) {
        retry = []
        uploading = true
        onBusy(true)
        Task {
            var failed: [(label: String, why: String)] = []
            var again: [Outgoing] = []
            for (index, file) in files.enumerated() {
                progress = files.count > 1 ? "\(index + 1) of \(files.count)" : nil
                do {
                    let loaded = try await file.load()
                    guard loaded.data.count <= Attachments.maxBytes else { throw Attachments.LoadError.tooLarge }
                    let reply = try await upload(loaded.data, loaded.name, loaded.mimeType)
                    Haptics.tap()
                    onAttached(reply)
                } catch {
                    let why = Self.words(error)
                    failed.append((file.label, why))
                    if why != Attachments.tooBigMessage { again.append(file) }
                }
            }
            uploading = false
            progress = nil
            onBusy(false)
            guard let first = failed.first else { return }
            retry = again
            if files.count == 1 {
                failure = first.why
                details = nil
            } else {
                failure = "\(failed.count) of \(files.count) were not added"
                details = failed.map { "\($0.label): \($0.why)" }.joined(separator: "\n")
            }
            AccessibilityNotification.Announcement(failure ?? "").post()
        }
    }

    private static func words(_ error: Error) -> String {
        if let error = error as? Unreadable { return error.message }
        if let error = error as? Attachments.LoadError { return error.message }
        let text = changesErrorText(error)
        return text == Attachments.tooBigMessage ? text : "Upload failed: \(text)"
    }
}

/// The system camera, for one photo.
private struct CameraPicker: UIViewControllerRepresentable {
    let done: (UIImage?) -> Void

    func makeUIViewController(context: Context) -> UIImagePickerController {
        let picker = UIImagePickerController()
        picker.sourceType = .camera
        picker.delegate = context.coordinator
        return picker
    }

    func updateUIViewController(_: UIImagePickerController, context _: Context) {}

    func makeCoordinator() -> Coordinator { Coordinator(done: done) }

    final class Coordinator: NSObject, UIImagePickerControllerDelegate, UINavigationControllerDelegate {
        let done: (UIImage?) -> Void
        init(done: @escaping (UIImage?) -> Void) { self.done = done }

        func imagePickerController(_: UIImagePickerController, didFinishPickingMediaWithInfo info: [UIImagePickerController.InfoKey: Any]) {
            done(info[.originalImage] as? UIImage)
        }

        func imagePickerControllerDidCancel(_: UIImagePickerController) { done(nil) }
    }
}
