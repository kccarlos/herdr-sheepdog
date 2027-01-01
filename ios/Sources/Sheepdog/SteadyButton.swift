import SheepdogKit
import SwiftUI

/// Whether the touch on a row or an answer has moved. Read when a button fires, so it must not
/// wait for a view to be drawn again.
@MainActor
final class RowTouch {
    var drag = DragTouch()
    var moved: Bool { drag.moved }
}

/// A button that answers, or that stands where an answer was or will be. A touch that moved more
/// than 10 pt (`RowSwipe.slop`), in any direction, does not press it, also when it is back on it:
/// SwiftUI's own button fires then, where nothing scrolls. Its modifiers go outside, as on a `Button`.
struct SteadyButton<Label: View>: View {
    let action: () -> Void
    @ViewBuilder let label: () -> Label

    @State private var touch = RowTouch()
    /// False again when the finger leaves, and when a list takes the touch.
    @GestureState private var moves = false

    var body: some View {
        Button(action: { if !touch.moved { action() } }, label: label)
            .simultaneousGesture(
                DragGesture(minimumDistance: RowSwipe.slop, coordinateSpace: .global)
                    .updating($moves) { _, moves, _ in moves = true }
                    .onChanged { touch.drag.drags(from: $0.startLocation) }
                    .onEnded {
                        // A fast flick can be over before `moves` was ever drawn.
                        _ = touch.drag.ends(from: $0.startLocation)
                        left()
                    }
            )
            .onChange(of: moves) { _, now in
                if !now { left() } // also when a list took the touch
            }
    }

    private func left() {
        _ = touch.drag.leaves()
        let mark = touch.drag.mark
        Task {
            // The button's own action can come after the finger has left.
            try? await Task.sleep(for: .milliseconds(300))
            _ = touch.drag.rest(mark)
        }
    }
}
