import SheepdogKit
import SwiftUI

/// The graph in the platform's own pan and pinch (docs/dev/design/task-graph.md section 5): a
/// `UIScrollView`, as `ZoomableImage`, because SwiftUI's scroll view does not zoom.
struct FactoryGraphScroll<Content: View>: UIViewRepresentable {
    let graph: FactoryGraph
    let layout: FactoryGraphLayout
    let filter: FactoryGraphFilter
    let highlighted: String?
    /// How often Fit was tapped.
    let fits: Int
    let onBackground: () -> Void
    @ViewBuilder let content: () -> Content

    func makeCoordinator() -> UIHostingController<Content> {
        let host = UIHostingController(rootView: content())
        host.safeAreaRegions = []
        host.view.backgroundColor = .clear
        return host
    }

    func makeUIView(context: Context) -> FactoryGraphScrollView { FactoryGraphScrollView(page: context.coordinator.view) }

    func updateUIView(_ view: FactoryGraphScrollView, context: Context) {
        context.coordinator.rootView = content()
        view.onBackground = onBackground
        view.show(graph, layout, filter: filter, highlighted: highlighted, fits: fits)
    }
}

final class FactoryGraphScrollView: UIScrollView, UIScrollViewDelegate {
    private static let margin = FactoryGraphBoxes.margin
    var onBackground: () -> Void = {}
    private let page: UIView
    private var graph: FactoryGraph?
    private var layout: FactoryGraphLayout?
    private var filter: FactoryGraphFilter?
    private var highlighted: String?
    private var fits = 0
    private var viewport = CGSize.zero
    /// The tallest at this width: the bar coming must not move a small graph.
    private var tall: CGFloat = 0
    /// Until something moves the graph (a hand, VoiceOver), the opening view follows what is
    /// measured after it (the boxes' height, the window's width).
    private var opened: CGPoint?
    private var isOpening: Bool { zoomScale == 1 && contentOffset == opened }

    init(page: UIView) {
        self.page = page
        super.init(frame: .zero)
        addSubview(page)
        delegate = self
        maximumZoomScale = FactoryGraphZoom.maximum
        contentInsetAdjustmentBehavior = .never
        accessibilityIdentifier = "factoryGraph.canvas"
        let tap = UITapGestureRecognizer(target: self, action: #selector(tapped))
        tap.cancelsTouchesInView = false
        addGestureRecognizer(tap)
    }

    @available(*, unavailable) required init?(coder: NSCoder) { fatalError() }

    func show(_ new: FactoryGraph, _ newLayout: FactoryGraphLayout, filter newFilter: FactoryGraphFilter, highlighted id: String?, fits newFits: Int) {
        let old = layout, fit = old != nil && newFits != fits
        let opening = newFilter != filter || (isOpening && new == graph && id == nil)
        (graph, layout, filter, highlighted, fits) = (new, newLayout, newFilter, id, newFits)
        guard viewport != .zero else { return }
        let middle = CGPoint(x: bounds.midX / zoomScale - Self.margin, y: bounds.midY / zoomScale - Self.margin)
        let shift = old.flatMap { FactoryGraphLayout.anchorShift(from: $0, to: newLayout, highlighted: id, center: middle) }
        resize()
        if fit || !opening { opened = nil }
        if fit {
            animate {
                self.zoomScale = self.minimumZoomScale
                self.move(to: .zero)
            }
        } else if opening || shift == nil {
            showOpeningView()
        } else if let shift, shift != .zero {
            animate { self.move(to: CGPoint(x: self.contentOffset.x + shift.width * self.zoomScale, y: self.contentOffset.y + shift.height * self.zoomScale)) }
        }
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        guard bounds.size != viewport, !bounds.isEmpty, let layout else { return }
        let old = viewport, opening = isOpening
        viewport = bounds.size
        tall = old.width == viewport.width ? max(tall, viewport.height) : viewport.height
        resize()
        if opening || old == .zero {
            showOpeningView()
        } else if let frame = highlighted.flatMap({ layout.frames[$0] }) {
            move(to: contentOffset)
            let spot = frame.insetBy(dx: -Self.margin / 2, dy: -Self.margin / 2).offsetBy(dx: Self.margin, dy: Self.margin)
            scrollRectToVisible(spot.applying(.init(scaleX: zoomScale, y: zoomScale)), animated: false)
        } else {
            // A rotation keeps the middle; the bar coming or going moves nothing.
            let turned = viewport.width != old.width
            move(to: CGPoint(x: contentOffset.x + (turned ? (old.width - viewport.width) / 2 : 0),
                             y: contentOffset.y + (turned ? (old.height - viewport.height) / 2 : 0)))
        }
    }

    /// The page and the zoom range for the layout and viewport of now; the scale stays.
    private func resize() {
        guard let layout else { return }
        let size = CGSize(width: layout.contentSize.width + 2 * Self.margin, height: layout.contentSize.height + 2 * Self.margin)
        if page.bounds.size != size {
            page.bounds.size = size
            page.center = CGPoint(x: size.width * zoomScale / 2, y: size.height * zoomScale / 2)
            contentSize = CGSize(width: size.width * zoomScale, height: size.height * zoomScale)
        }
        minimumZoomScale = FactoryGraphZoom.fit(content: size, viewport: viewport)
        zoomScale = max(zoomScale, minimumZoomScale)
        centre()
    }

    private func showOpeningView() {
        guard let graph, let layout else { return }
        zoomScale = 1
        move(to: layout.openingOffset(graph: graph, viewport: CGSize(width: viewport.width - 2 * Self.margin, height: viewport.height - 2 * Self.margin)))
        opened = contentOffset
    }

    /// Scrolls, but never past the graph's edges.
    private func move(to point: CGPoint) {
        func inside(_ value: CGFloat, _ start: CGFloat, _ end: CGFloat, _ content: CGFloat, _ view: CGFloat) -> CGFloat {
            max(-start, min(value, content + end - view))
        }
        contentOffset = CGPoint(x: inside(point.x, contentInset.left, contentInset.right, contentSize.width, bounds.width),
                                y: inside(point.y, contentInset.top, contentInset.bottom, contentSize.height, bounds.height))
    }

    /// A graph smaller than the window stays in the middle.
    private func centre() {
        let x = max(0, (bounds.width - contentSize.width) / 2), y = max(0, (tall - contentSize.height) / 2)
        contentInset = UIEdgeInsets(top: y, left: x, bottom: max(0, bounds.height - contentSize.height - y), right: x)
    }

    private func animate(_ changes: @escaping () -> Void) {
        if UIAccessibility.isReduceMotionEnabled { changes() } else { UIView.animate(Theme.ease, changes: changes) }
    }

    @objc private func tapped(_ gesture: UITapGestureRecognizer) {
        if !page.frame.contains(gesture.location(in: self)) { onBackground() }
    }

    func viewForZooming(in _: UIScrollView) -> UIView? { page }
    func scrollViewDidZoom(_: UIScrollView) { centre() }
}
