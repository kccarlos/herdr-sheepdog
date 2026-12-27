import SheepdogKit
import SwiftUI

/// The pictures of one agent's chat: small copies, in memory only, and the size of each once it is
/// known, so a picture that comes back into view takes its place at once.
@MainActor
final class AgentChatPictures {
    private final class Copy {
        let image: FileImage
        init(_ image: FileImage) { self.image = image }
    }

    private let copies = NSCache<NSString, Copy>()
    private var sizes: [String: CGSize] = [:]
    var load: (@MainActor (String) async throws -> Data)?
    /// How many are read and decoded now. A picture can be 16 MB, and a page can name dozens.
    private var busy = 0
    private var waiting: [CheckedContinuation<Void, Never>] = []
    static let atOnce = 3

    init() { copies.totalCostLimit = 64 << 20 }

    /// Another conversation: its refs name other pictures.
    func forget() {
        copies.removeAllObjects()
        sizes = [:]
    }

    func copy(_ ref: String) -> FileImage? { copies.object(forKey: ref as NSString)?.image }

    /// The size it is drawn at, or a stand-in until it was here once.
    func size(_ ref: String) -> CGSize { sizes[ref] ?? AgentChatPictureSize.unknown }

    func fetchCopy(_ ref: String) async throws -> FileImage {
        if let kept = copy(ref) { return kept }
        let (image, _) = try await fetch(ref, maxPixel: FileImage.inlineMaxPixel)
        copies.setObject(Copy(image), forKey: ref as NSString, cost: image.cgImage.bytesPerRow * image.cgImage.height)
        sizes[ref] = AgentChatPictureSize.size(width: image.originalWidth, height: image.originalHeight)
        return image
    }

    /// The picture and its size in bytes; nothing of it is kept.
    func fetch(_ ref: String, maxPixel: Int) async throws -> (FileImage, Int) {
        await turn()
        defer { next() }
        try Task.checkCancellation()
        guard let load else { throw CancellationError() }
        let data = try await load(ref)
        let decoded = await FileImage.decode(data, maxPixel: maxPixel)
        try Task.checkCancellation()
        guard let image = decoded else { throw AgentChatProblem.refused(reason: "not_image", sentence: "") }
        return (image, data.count)
    }

    private func turn() async {
        if busy < Self.atOnce { busy += 1 } else { await withCheckedContinuation { waiting.append($0) } }
    }

    /// Hands the place on, so `busy` stays, or gives it back.
    private func next() {
        if waiting.isEmpty { busy -= 1 } else { waiting.removeFirst().resume() }
    }
}

/// The pictures under a message or a step: one at its own shape, several in a strip.
struct AgentChatPictureStrip: View {
    let images: [AgentChatItem.Picture]
    let pictures: AgentChatPictures
    var trailing = false
    let show: (AgentChatItem.Picture) -> Void

    var body: some View {
        if images.count == 1, let image = images.first {
            AgentChatPicture(image: image, pictures: pictures, fixed: false, show: show)
                .id(image.ref)
                .frame(maxWidth: .infinity, alignment: trailing ? .trailing : .leading)
        } else {
            ScrollView(.horizontal) {
                HStack(alignment: .top, spacing: 8) {
                    ForEach(Array(images.enumerated()), id: \.offset) { _, image in
                        AgentChatPicture(image: image, pictures: pictures, fixed: true, show: show)
                            .id(image.ref)
                    }
                }
            }
            .scrollIndicators(.hidden)
            .defaultScrollAnchor(trailing ? UnitPoint.trailing : UnitPoint.leading)
        }
    }
}

/// One picture: a quiet box until it is here, a line with its name when it cannot be shown.
/// Its `id` is the ref: after a reset an item with the same id can name another picture.
private struct AgentChatPicture: View {
    let image: AgentChatItem.Picture
    let pictures: AgentChatPictures
    /// In a strip: no width to fit into.
    let fixed: Bool
    let show: (AgentChatItem.Picture) -> Void

    @State private var loaded: FileImage?
    @State private var problem: String?
    @State private var attempt = 0

    private var name: String { image.name.isEmpty ? "Picture" : image.name }

    var body: some View {
        Group {
            if let picture = loaded ?? pictures.copy(image.ref) {
                Button { show(image) } label: {
                    sized(Image(decorative: picture.cgImage, scale: 1).resizable())
                        .clipShape(RoundedRectangle(cornerRadius: Theme.Radius.small, style: .continuous))
                        .overlay { RoundedRectangle(cornerRadius: Theme.Radius.small, style: .continuous).strokeBorder(Theme.line, lineWidth: 1) }
                }
                .buttonStyle(.plain)
                .accessibilityLabel("Picture: \(name)")
                .accessibilityHint("Opens it full screen")
                .accessibilityIdentifier("agentChat.picture")
            } else if let problem {
                Button {
                    self.problem = nil
                    attempt += 1
                } label: {
                    Label(problem, systemImage: "photo")
                        .font(.footnote)
                        .foregroundStyle(Theme.muted)
                        .multilineTextAlignment(.leading)
                        .fixedSize(horizontal: false, vertical: true)
                        .frame(maxWidth: fixed ? 200 : nil, alignment: .leading)
                }
                .buttonStyle(.plain)
                .accessibilityHint("Tries again")
                .accessibilityIdentifier("agentChat.picture.missing")
            } else {
                sized(RoundedRectangle(cornerRadius: Theme.Radius.small, style: .continuous).fill(Theme.fill))
                    .accessibilityElement()
                    .accessibilityLabel("Picture: \(name), loading")
            }
        }
        .task(id: attempt) { await load() }
    }

    @ViewBuilder
    private func sized(_ content: some View) -> some View {
        let size = pictures.size(image.ref)
        if fixed {
            let small = AgentChatPictureSize.size(width: Int(size.width), height: Int(size.height), maxWidth: 260, maxHeight: 180)
            content.frame(width: small.width, height: small.height)
        } else {
            // The width it may take, and the height that goes with the width it gets.
            content.aspectRatio(size.width / size.height, contentMode: .fit).frame(maxWidth: size.width)
        }
    }

    private func load() async {
        guard loaded == nil else { return }
        do {
            loaded = try await pictures.fetchCopy(image.ref)
        } catch {
            guard !Task.isCancelled else { return }
            problem = AgentChatProblem.pictureWords(error, name: image.name)
        }
    }
}

/// A picture of the chat, full screen. It is read again in full for the visit, and let go with it.
struct AgentChatPictureViewer: View {
    let picture: AgentChatItem.Picture
    let pictures: AgentChatPictures
    @Environment(\.dismiss) private var dismiss
    @State private var image: FileImage?
    @State private var bytes = 0
    @State private var problem: String?

    var body: some View {
        NavigationStack {
            Group {
                if let image {
                    ImageViewer(image: image, name: picture.name, bytes: bytes)
                } else if let problem {
                    ContentUnavailableView(problem, systemImage: "photo")
                } else {
                    ProgressView("Getting the picture…").frame(maxWidth: .infinity, maxHeight: .infinity)
                }
            }
            .background(Theme.surface)
            .navigationTitle(picture.name)
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .confirmationAction) {
                    Button("Done") { dismiss() }.accessibilityIdentifier("agentChat.viewer.close")
                }
            }
        }
        .task {
            do {
                let full = try await pictures.fetch(picture.ref, maxPixel: FileImage.viewerMaxPixel)
                bytes = full.1
                image = full.0
            } catch {
                if !Task.isCancelled { problem = AgentChatProblem.pictureWords(error, name: picture.name) }
            }
        }
    }
}
