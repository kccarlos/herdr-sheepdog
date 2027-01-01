import SheepdogKit
import SwiftUI
import UIKit.UIGestureRecognizerSubclass

/// Whether the touch on a row or an answer has moved. Read when a button fires, so it must not
/// wait for a view to be drawn again.
@MainActor
final class RowTouch {
    var drag = DragTouch()
    var moved: Bool { drag.moved }
}

/// A button that answers, or that stands where an answer was or will be. A touch that moved more
/// than 10 pt (`RowSwipe.slop`), in any direction, does not press it, also when it is back on it:
/// SwiftUI's own button fires then, where nothing scrolls, and its `DragGesture` beside a button
/// does not tell of a flick whose last step passes the 10 pt. So the touch itself is read.
/// Its modifiers go outside, as on a `Button`.
struct SteadyButton<Label: View>: View {
    let action: () -> Void
    @ViewBuilder let label: () -> Label

    @State private var touch = RowTouch()

    var body: some View {
        Button(action: { if !touch.moved { action() } }, label: label)
            .gesture(TouchWay(moved: { touch.drag.drags(from: $0) }, left: left))
    }

    private func left() {
        guard touch.drag.leaves() else { return }
        let mark = touch.drag.mark
        Task {
            // The button's own action can come after the finger has left.
            try? await Task.sleep(for: .milliseconds(300))
            _ = touch.drag.rest(mark)
        }
    }
}

/// Tells when a touch goes farther than `RowSwipe.slop` from where it began, and when it is over.
/// It recognizes nothing, so the button and the list around it work as without it.
private struct TouchWay: UIGestureRecognizerRepresentable {
    /// With where the touch began.
    let moved: (CGPoint) -> Void
    /// The finger has left, or a list took the touch.
    let left: () -> Void

    func makeUIGestureRecognizer(context _: Context) -> Watcher { Watcher() }

    func updateUIGestureRecognizer(_ watcher: Watcher, context _: Context) {
        watcher.moved = moved
        watcher.left = left
    }

    final class Watcher: UIGestureRecognizer {
        var moved: ((CGPoint) -> Void)?
        var left: (() -> Void)?
        private var finger: UITouch?
        private var start = CGPoint.zero

        init() {
            super.init(target: nil, action: nil)
            cancelsTouchesInView = false
            delaysTouchesEnded = false
        }

        override func canPrevent(_: UIGestureRecognizer) -> Bool { false }
        override func canBePrevented(by _: UIGestureRecognizer) -> Bool { false }

        override func touchesBegan(_ touches: Set<UITouch>, with _: UIEvent) {
            guard finger == nil, let touch = touches.first else { return }
            finger = touch
            start = touch.location(in: nil)
        }

        override func touchesMoved(_ touches: Set<UITouch>, with _: UIEvent) { look(touches) }

        override func touchesEnded(_ touches: Set<UITouch>, with _: UIEvent) {
            look(touches) // a flick can pass the 10 pt with its last step
            over(touches)
        }

        override func touchesCancelled(_ touches: Set<UITouch>, with _: UIEvent) { over(touches) }

        override func reset() {
            super.reset()
            finger = nil
            left?()
        }

        private func look(_ touches: Set<UITouch>) {
            guard let finger, touches.contains(finger) else { return }
            let now = finger.location(in: nil)
            if hypot(now.x - start.x, now.y - start.y) > RowSwipe.slop { moved?(start) }
        }

        private func over(_ touches: Set<UITouch>) {
            if let finger, touches.contains(finger) { state = .failed }
        }
    }
}
