import SheepdogKit
import SwiftUI

// What is open beside a project's conversation, or in its place: one thread, or what the lead wrote about a
// suggested one. On iPhone the same pages are sheets (`ProjectSheetFrame`).

/// What one window has open on a project's page. The page's model keeps it: turning an iPad makes the
/// page's views anew (`SplitStyle`).
@MainActor
@Observable
final class ProjectDetailPlace {
    enum Item: Hashable {
        case thread(String), suggestion(String)
    }

    enum List { case files, pulls }

    private(set) var item: Item?
    /// Which list under the title is open.
    var list: List?
    /// How far down the reader is.
    @ObservationIgnored var top: CGFloat = 0
    /// VoiceOver goes to the title once.
    @ObservationIgnored var wantsFocus = false
    /// The row whose button was pressed, for the next `open`.
    @ObservationIgnored var tapped: String?
    /// The row the last one came from, and after closing the one VoiceOver goes back to.
    @ObservationIgnored private var from: String?
    private(set) var returnsTo: String?

    /// A place that no row has: the title of the project.
    static let title = "title"

    func open(_ item: Item) {
        // From the page that is open itself, closing leads to where that one came from.
        from = tapped ?? (self.item == nil ? nil : from)
        tapped = nil
        returnsTo = nil
        wantsFocus = true
        guard item != self.item else { return }
        list = nil
        top = 0
        self.item = item
    }

    func close() {
        guard item != nil else { return }
        item = nil
        let to = from ?? Self.title
        Task {
            // Not before the conversation can be reached again.
            try? await Task.sleep(for: .milliseconds(250))
            guard item == nil else { return }
            returnsTo = to
            try? await Task.sleep(for: .seconds(1))
            returnsTo = nil
        }
    }

    /// From before the app was closed, or nothing: another project was open since.
    func restore(_ item: Item?) {
        guard item != self.item else { return }
        (self.item, list, top, from, wantsFocus) = (item, nil, 0, nil, false)
    }
}

/// What a window remembers of it, as text.
struct ProjectDetailMemory {
    let route: ProjectRoute
    var item: ProjectDetailPlace.Item?

    init(_ route: ProjectRoute, _ item: ProjectDetailPlace.Item?) { (self.route, self.item) = (route, item) }

    init?(_ text: String) {
        let parts = text.components(separatedBy: "\n")
        guard parts.count == 4 else { return nil }
        route = ProjectRoute(computerID: parts[0], id: parts[1])
        item = switch parts[2] {
        case "thread": .thread(parts[3])
        case "suggestion": .suggestion(parts[3])
        default: nil
        }
    }

    var text: String {
        let (kind, id) = switch item {
        case let .thread(id): ("thread", id)
        case let .suggestion(id): ("suggestion", id)
        case nil: ("", "")
        }
        return [route.computerID, route.id, kind, id].joined(separator: "\n")
    }
}

// MARK: - The frames

/// Around the page of a thread or of a suggestion.
enum ProjectPageLook {
    /// iPhone.
    case sheet
    /// iPad, beside the conversation: with its ✕.
    case beside(ProjectDetailPlace)
    /// iPad, in its place: the bar over it has the way back.
    case alone(ProjectDetailPlace)

    var place: ProjectDetailPlace? {
        switch self {
        case .sheet: nil
        case let .beside(place), let .alone(place): place
        }
    }

    var isBeside: Bool { if case .beside = self { true } else { false } }
    var isSheet: Bool { place == nil }
}

struct ProjectPageFrame<Content: View, Foot: View>: View {
    let look: ProjectPageLook
    let title: String
    let id: String
    /// What the ✕ says it closes.
    var closes = "Close this thread"
    @ViewBuilder let content: () -> Content
    @ViewBuilder let foot: () -> Foot

    var body: some View {
        if let place = look.place {
            ProjectDetailFrame(title: title, id: id, closes: closes, isBeside: look.isBeside, place: place, content: content, foot: foot)
        } else {
            ProjectSheetFrame(title: title, id: id, content: content, foot: foot)
        }
    }
}

/// The title, the text and the foot of what is open on iPad.
struct ProjectDetailFrame<Content: View, Foot: View>: View {
    let title: String
    let id: String
    let closes: String
    let isBeside: Bool
    let place: ProjectDetailPlace
    @ViewBuilder let content: () -> Content
    @ViewBuilder let foot: () -> Foot
    @State private var scroll: ScrollPosition
    /// Before the first layout it is at the top, whatever it was asked for.
    @State private var wasLaidOut = false
    @AccessibilityFocusState private var titleFocused: Bool
    @Environment(\.dynamicTypeSize) private var textSize

    /// Alone it is read in a column, as the conversation is.
    private static var readable: CGFloat { 640 }

    init(title: String, id: String, closes: String, isBeside: Bool, place: ProjectDetailPlace,
         @ViewBuilder content: @escaping () -> Content, @ViewBuilder foot: @escaping () -> Foot) {
        (self.title, self.id, self.closes, self.isBeside, self.place) = (title, id, closes, isBeside, place)
        self.content = content
        self.foot = foot
        _scroll = State(initialValue: ScrollPosition(edge: .top))
    }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 24) {
                Text(title)
                    .font(.title2.weight(.bold))
                    .fontDesign(.rounded)
                    .foregroundStyle(Theme.ink)
                    .fixedSize(horizontal: false, vertical: true)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(.trailing, isBeside ? 36 : 0)
                    .accessibilityAddTraits(.isHeader)
                    .accessibilityFocused($titleFocused)
                    .accessibilityIdentifier("project.detail.title")
                content()
            }
            .padding(.horizontal, 20)
            .padding(.top, isBeside ? 14 : 24)
            .padding(.bottom, 24)
            .frame(maxWidth: isBeside ? .infinity : Self.readable, alignment: .leading)
            .frame(maxWidth: .infinity)
            if textSize.isAccessibilitySize { foot().frame(maxWidth: Self.readable).frame(maxWidth: .infinity) }
        }
        .scrollPosition($scroll)
        .onScrollGeometryChange(for: CGFloat.self) { $0.contentOffset.y + $0.contentInsets.top } action: { _, top in
            if wasLaidOut { place.top = max(0, top) }
        }
        .scrollDismissesKeyboard(.interactively)
        .safeAreaInset(edge: .bottom, spacing: 0) {
            // With large text it would cover half of the page: there it is the end of the text.
            if !textSize.isAccessibilitySize {
                foot()
                    .frame(maxWidth: isBeside ? .infinity : Self.readable)
                    .frame(maxWidth: .infinity)
                    .background(Theme.surface)
            }
        }
        .background(Theme.surface)
        .overlay(alignment: .topTrailing) {
            if isBeside {
                Button { place.close() } label: { ProjectCloseMark() }
                    .buttonStyle(.plain)
                    .hoverEffect()
                    .padding(.top, 4)
                    .padding(.trailing, 8)
                    .accessibilityLabel(closes)
                    .accessibilityIdentifier("project.detail.close")
            }
        }
        .tint(Theme.primaryText)
        .task {
            // Turning made this view anew: back to where the reader was.
            if place.top > 0 {
                scroll.scrollTo(y: place.top)
                try? await Task.sleep(for: .milliseconds(50))
            }
            wasLaidOut = true
            guard place.wantsFocus else { return }
            place.wantsFocus = false
            try? await Task.sleep(for: .milliseconds(300))
            titleFocused = true
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier(id)
    }
}

/// The round ✕.
struct ProjectCloseMark: View {
    var body: some View {
        Image(systemName: "xmark")
            .font(.system(size: 13, weight: .bold))
            .foregroundStyle(Theme.ink)
            .frame(width: 30, height: 30)
            .background(Theme.fill, in: Circle())
            .frame(width: 44, height: 44)
            .contentShape(Circle())
    }
}

/// Over what stands alone: "‹ Garden site", with the orange sign while something else there needs you.
struct ProjectBackBar: View {
    let name: String
    /// Show sidebar, when the sidebar is hidden: the only way to it.
    let leading: AnyView?
    let needsYou: Bool
    let back: () -> Void

    var body: some View {
        HStack(spacing: 6) {
            if let leading { leading }
            Button(action: back) {
                HStack(spacing: 8) {
                    Image(systemName: "chevron.left").font(.body.weight(.semibold))
                    Text(name).font(.headline).lineLimit(1)
                    if needsYou { ProjectSignView(sign: .needsYou) }
                }
                .foregroundStyle(Theme.ink)
                .padding(.horizontal, 6)
                .frame(minHeight: 44)
                .contentShape(Rectangle())
                .hoverEffect()
            }
            .buttonStyle(UndimmedButtonStyle())
            .accessibilityElement(children: .ignore)
            .accessibilityLabel(needsYou ? "\(name), something needs you" : name)
            .accessibilityHint("Back to the project")
            .accessibilityAddTraits(.isButton)
            .accessibilityIdentifier("project.detail.back")
            Spacer(minLength: 8)
        }
        .padding(.horizontal, leading == nil ? 14 : 10)
        .frame(minHeight: 52)
        .overlay(alignment: .bottom) { Rectangle().fill(Theme.line).frame(height: 1) }
        .dynamicTypeSize(...DynamicTypeSize.xxxLarge)
    }
}

// MARK: - The conversation under it

/// What is open stands in the place of the conversation, which keeps its place and its words under it.
struct ProjectCovered: ViewModifier {
    let isOn: Bool

    func body(content: Content) -> some View {
        content
            .disabled(isOn)
            .allowsHitTesting(!isOn)
            .accessibilityHidden(isOn)
    }
}

/// `accessibilityHidden` does not reach a field or a menu of UIKit: what is not drawn is not found either.
struct ProjectGoneUnder: ViewModifier {
    let isOn: Bool

    func body(content: Content) -> some View { content.opacity(isOn ? 0 : 1) }
}

/// Escape and ⌘. close one thing at a time.
struct ProjectEscape: View {
    let act: () -> Void

    var body: some View {
        Button("Close", action: act)
            .keyboardShortcut(.cancelAction)
            .opacity(0)
            .accessibilityHidden(true)
    }
}

/// A pan from the left edge of what stands alone goes back, as on a pushed page. It goes before the
/// split view's own, which would bring the sidebar.
struct ProjectEdgePan: UIGestureRecognizerRepresentable {
    let isOn: Bool
    let back: () -> Void

    final class Coordinator: NSObject, UIGestureRecognizerDelegate {
        func gestureRecognizerShouldBegin(_ recognizer: UIGestureRecognizer) -> Bool {
            guard let pan = recognizer as? UIPanGestureRecognizer, let view = pan.view else { return false }
            let moved = pan.translation(in: view), start = pan.location(in: view).x - moved.x
            return start < 28 && moved.x > abs(moved.y)
        }

        func gestureRecognizer(_ recognizer: UIGestureRecognizer, shouldBeRequiredToFailBy other: UIGestureRecognizer) -> Bool {
            other is UIPanGestureRecognizer
        }
    }

    func makeCoordinator(converter: CoordinateSpaceConverter) -> Coordinator { Coordinator() }

    func makeUIGestureRecognizer(context: Context) -> UIPanGestureRecognizer {
        let pan = UIPanGestureRecognizer()
        pan.delegate = context.coordinator
        pan.isEnabled = isOn
        return pan
    }

    func updateUIGestureRecognizer(_ pan: UIPanGestureRecognizer, context: Context) { pan.isEnabled = isOn }

    func handleUIGestureRecognizerAction(_ pan: UIPanGestureRecognizer, context: Context) {
        guard pan.state == .ended, let view = pan.view else { return }
        if pan.translation(in: view).x > 80 || pan.velocity(in: view).x > 500 { back() }
    }
}

// MARK: - The rows that open something

/// The button of a row that opens a thread or a suggestion: VoiceOver comes back to it.
struct ProjectOpener: ViewModifier {
    let key: String
    let actions: ProjectRowActions
    @AccessibilityFocusState private var isFocused: Bool

    func body(content: Content) -> some View {
        content
            .accessibilityFocused($isFocused)
            .onChange(of: actions.returnsTo() == key) { _, comesBack in
                if comesBack { isFocused = true }
            }
    }
}
