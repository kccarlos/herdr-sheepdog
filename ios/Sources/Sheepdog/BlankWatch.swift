import SheepdogKit
import SwiftUI

/// What the blank-page watch knows of one list: its rows on screen and,
/// through a view inside it, its UIKit scroll view.
@MainActor
final class BlankWatch {
    let rows = RowsOnScreen()
    fileprivate weak var probe: UIView?

    var scrollView: UIScrollView? {
        var view = probe?.superview
        while let current = view, !(current is UIScrollView) { view = current.superview }
        return view as? UIScrollView
    }
}

private struct BlankProbe: UIViewRepresentable {
    let watch: BlankWatch

    func makeUIView(context: Context) -> UIView {
        let view = UIView()
        view.isUserInteractionEnabled = false
        watch.probe = view
        return view
    }

    func updateUIView(_ view: UIView, context: Context) { watch.probe = view }
}

/// Waits and then looks whether the list is blank. The wait starts over with
/// every change it is told of.
private struct BlankWatching: ViewModifier {
    let watch: BlankWatch
    let canJudge: Bool
    let scrolling: Bool
    let changes: [String]
    let after: Duration
    let sleep: @MainActor (Duration) async -> Void
    let inFront: () -> Bool
    let onBlank: () -> Void

    @Environment(\.scenePhase) private var scenePhase

    func body(content: Content) -> some View {
        content.task(id: [String(canJudge), String(watch.rows.isEmpty), String(scenePhase == .active), String(scrolling)] + changes) {
            guard canJudge else { return }
            await sleep(after)
            guard !Task.isCancelled, inFront() else { return }
            let list = watch.scrollView
            let blank = RowsOnScreen.looksBlank(rowsOnScreen: watch.rows.count, offset: list?.contentOffset.y, contentHeight: list?.contentSize.height)
            if watch.rows.takeBlank(blank) { onBlank() }
        }
    }
}

extension View {
    /// On each row of a watched list.
    func watchedRow(_ id: String, by watch: BlankWatch) -> some View {
        // A hundredth: a row far taller than the screen never shows much of
        // itself.
        onScrollVisibilityChange(threshold: 0.01) { watch.rows.set(id, visible: $0) }
            .onDisappear { watch.rows.set(id, visible: false) }
    }

    /// On the content of a watched list, inside its scroll view.
    func blankProbe(_ watch: BlankWatch) -> some View {
        background { BlankProbe(watch: watch) }
    }

    /// On the watched scroll view. `onBlank` runs once for each blank page
    /// that lasts `after`.
    ///
    /// `scrolling` only starts the wait over, and never forbids the look: iOS
    /// 27.2 reports an animated scroll with nothing to move as under way and
    /// never as over.
    func blankWatch(_ watch: BlankWatch, canJudge: Bool, scrolling: Bool, changes: [String], after: Duration, sleep: @escaping @MainActor (Duration) async -> Void, inFront: @escaping () -> Bool, onBlank: @escaping () -> Void) -> some View {
        modifier(BlankWatching(watch: watch, canJudge: canJudge, scrolling: scrolling, changes: changes, after: after, sleep: sleep, inFront: inFront, onBlank: onBlank))
    }
}
