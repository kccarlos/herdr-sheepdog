import SheepdogKit
import SwiftUI
import UIKit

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

/// A picture of the chat, full screen. A swipe goes to the one before or after it, in the chat's
/// order, as in Photos. They are read again in full for the visit, and let go with it.
struct AgentChatPictureViewer: View {
    let chat: AgentChatController
    @Environment(\.dismiss) private var dismiss
    @State private var shown: AgentChatItem.Picture
    /// The one shown is larger than fit: a finger moves it, and does not turn to the next.
    @State private var zoomed = false
    @State private var full: AgentChatViewerPictures

    init(picture: AgentChatItem.Picture, chat: AgentChatController) {
        self.chat = chat
        _shown = State(initialValue: picture)
        _full = State(initialValue: AgentChatViewerPictures(chat.pictures))
    }

    /// The one shown, then its neighbours: all that is held in full.
    private var window: [AgentChatItem.Picture] {
        [shown, chat.album.picture(1, from: shown.ref), chat.album.picture(-1, from: shown.ref)].compactMap { $0 }
    }

    var body: some View {
        NavigationStack {
            AgentChatPicturePager(album: chat.album, shown: $shown, zoomed: zoomed) { picture, turn, report in
                AnyView(AgentChatPicturePage(picture: picture, chat: chat, full: full, turn: turn, zoomed: report))
            } zooms: { ref, isZoomed in
                // The neighbours are laid out too, and report for themselves.
                if ref == shown.ref, zoomed != isZoomed { zoomed = isZoomed }
            }
            .background(Theme.surface)
            .navigationTitle(shown.name)
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .confirmationAction) {
                    Button("Done") { dismiss() }.accessibilityIdentifier("agentChat.viewer.close")
                }
            }
        }
        .onChange(of: window, initial: true) { full.show(window) }
        .onChange(of: shown.ref) { zoomed = false }
        .onDisappear { full.close() }
    }
}

/// The pictures in full that the viewer holds: the one shown and its neighbours.
@MainActor
@Observable
final class AgentChatViewerPictures {
    enum Page {
        case picture(FileImage, bytes: Int)
        case problem(String)
    }

    private(set) var pages: [String: Page] = [:]
    @ObservationIgnored private let pictures: AgentChatPictures
    @ObservationIgnored private var wanted: [AgentChatItem.Picture] = []
    @ObservationIgnored private var reading: [String: Task<Void, Never>] = [:]

    init(_ pictures: AgentChatPictures) { self.pictures = pictures }

    /// `window` starts with the one shown.
    func show(_ window: [AgentChatItem.Picture]) {
        // One that failed as a neighbour is tried again when it is looked at.
        if let ref = window.first?.ref, ref != wanted.first?.ref, case .problem = pages[ref] { pages[ref] = nil }
        wanted = window
        let refs = Set(window.map(\.ref))
        for (ref, task) in reading where !refs.contains(ref) {
            task.cancel()
            reading[ref] = nil
        }
        pages = pages.filter { refs.contains($0.key) }
        readOn()
    }

    func close() {
        wanted = []
        for task in reading.values { task.cancel() }
        reading = [:]
        pages = [:]
    }

    /// The one shown before its neighbours, and two at once at most.
    private func readOn() {
        guard let first = wanted.first else { return }
        for picture in pages[first.ref] == nil ? [first] : wanted {
            let ref = picture.ref
            guard reading.count < 2, pages[ref] == nil, reading[ref] == nil else { continue }
            reading[ref] = Task { [weak self, pictures] in
                let page: Page
                do {
                    let (image, bytes) = try await pictures.fetch(ref, maxPixel: FileImage.viewerMaxPixel)
                    page = .picture(image, bytes: bytes)
                } catch {
                    page = .problem(AgentChatProblem.pictureWords(error, name: picture.name))
                }
                guard let self, !Task.isCancelled else { return }
                pages[ref] = page
                reading[ref] = nil
                readOn()
            }
        }
    }
}

/// One page of the viewer: the picture, or what there is to say instead of it.
private struct AgentChatPicturePage: View {
    let picture: AgentChatItem.Picture
    let chat: AgentChatController
    let full: AgentChatViewerPictures
    let turn: (Int) -> Void
    let zoomed: (Bool) -> Void

    var body: some View {
        let position = chat.album.position(of: picture.ref)
        switch full.pages[picture.ref] {
        case let .picture(image, bytes):
            ImageViewer(image: image, name: picture.name, bytes: bytes,
                        paging: ImagePaging(position: position, turn: turn, zoomed: zoomed))
        case let .problem(words):
            instead(ContentUnavailableView(words, systemImage: "photo"), position)
        case nil:
            instead(ProgressView("Getting the picture…").frame(maxWidth: .infinity, maxHeight: .infinity), position)
        }
    }

    /// VoiceOver's place and way on where there is no picture to carry them.
    private func instead(_ content: some View, _ position: String?) -> some View {
        content
            .accessibilityElement(children: .combine)
            .accessibilityValue(position ?? "")
            .accessibilityActions {
                if position != nil {
                    Button("Previous picture") { turn(-1) }
                    Button("Next picture") { turn(1) }
                }
            }
    }
}

private final class AgentChatPageController: UIHostingController<AnyView> {
    let ref: String

    init(ref: String, page: AnyView) {
        self.ref = ref
        super.init(rootView: page)
        view.backgroundColor = .clear
    }

    @available(*, unavailable) required init?(coder: NSCoder) { fatalError() }
}

/// The system's own paging. It knows a page by its picture, so pictures that arrive do not move the
/// one looked at.
private struct AgentChatPicturePager: UIViewControllerRepresentable {
    let album: AgentChatAlbum
    @Binding var shown: AgentChatItem.Picture
    let zoomed: Bool
    let page: (AgentChatItem.Picture, _ turn: @escaping (Int) -> Void, _ zoomed: @escaping (Bool) -> Void) -> AnyView
    let zooms: (_ ref: String, _ zoomed: Bool) -> Void

    func makeCoordinator() -> Coordinator { Coordinator(self) }

    func makeUIViewController(context: Context) -> UIPageViewController {
        let pager = UIPageViewController(transitionStyle: .scroll, navigationOrientation: .horizontal, options: [.interPageSpacing: 16])
        pager.dataSource = context.coordinator
        pager.delegate = context.coordinator
        context.coordinator.pager = pager
        context.coordinator.put(shown, direction: .forward)
        return pager
    }

    func updateUIViewController(_ pager: UIPageViewController, context: Context) {
        context.coordinator.parent = self
        context.coordinator.update()
    }

    @MainActor
    final class Coordinator: NSObject, UIPageViewControllerDataSource, UIPageViewControllerDelegate {
        var parent: AgentChatPicturePager
        weak var pager: UIPageViewController?
        /// The refs on both sides when the pages were last put: UIKit keeps the neighbours it made.
        private var sides: [String?] = []
        private var isTurning = false

        init(_ parent: AgentChatPicturePager) { self.parent = parent }

        private var current: AgentChatPageController? { pager?.viewControllers?.first as? AgentChatPageController }

        private func sidesNow(of ref: String) -> [String?] {
            [parent.album.picture(-1, from: ref)?.ref, parent.album.picture(1, from: ref)?.ref]
        }

        private func make(_ picture: AgentChatItem.Picture) -> AgentChatPageController {
            let ref = picture.ref
            return AgentChatPageController(ref: ref, page: parent.page(
                picture,
                { [weak self] step in self?.turn(step) },
                { [weak self] zoomed in self?.parent.zooms(ref, zoomed) }
            ))
        }

        func put(_ picture: AgentChatItem.Picture, direction: UIPageViewController.NavigationDirection) {
            sides = sidesNow(of: picture.ref)
            pager?.setViewControllers([make(picture)], direction: direction, animated: false)
        }

        func update() {
            guard let pager, !isTurning, let current else { return }
            if current.ref != parent.shown.ref {
                put(parent.shown, direction: .forward)
            } else if sides != sidesNow(of: current.ref) {
                sides = sidesNow(of: current.ref)
                // The same page again: UIKit asks anew for what is beside it.
                pager.setViewControllers([current], direction: .forward, animated: false)
            }
            pager.view.subviews.compactMap { $0 as? UIScrollView }.first?.isScrollEnabled = !parent.zoomed
        }

        /// VoiceOver's way to the next one.
        private func turn(_ step: Int) {
            guard let picture = parent.album.picture(step, from: parent.shown.ref) else { return }
            parent.shown = picture
            let position = parent.album.position(of: picture.ref) ?? ""
            UIAccessibility.post(notification: .pageScrolled, argument: "\(position), \(picture.name)")
        }

        func pageViewController(_ pageViewController: UIPageViewController, viewControllerBefore viewController: UIViewController) -> UIViewController? {
            beside(viewController, -1)
        }

        func pageViewController(_ pageViewController: UIPageViewController, viewControllerAfter viewController: UIViewController) -> UIViewController? {
            beside(viewController, 1)
        }

        private func beside(_ controller: UIViewController, _ step: Int) -> UIViewController? {
            guard let ref = (controller as? AgentChatPageController)?.ref else { return nil }
            return parent.album.picture(step, from: ref).map(make)
        }

        func pageViewController(_ pageViewController: UIPageViewController, willTransitionTo pendingViewControllers: [UIViewController]) {
            isTurning = true
        }

        func pageViewController(_ pageViewController: UIPageViewController, didFinishAnimating finished: Bool,
                                previousViewControllers: [UIViewController], transitionCompleted completed: Bool) {
            isTurning = false
            guard completed, let ref = current?.ref, let picture = parent.album.pictures.first(where: { $0.ref == ref }) else {
                update()
                return
            }
            sides = []
            parent.shown = picture
        }
    }
}
