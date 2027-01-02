import SheepdogKit
import SwiftUI

private struct AnswersWaitKey: EnvironmentKey {
    static let defaultValue = false
}

extension EnvironmentValues {
    /// The card has just come: its answers take no touch yet (`StandsStill`).
    var answersWait: Bool {
        get { self[AnswersWaitKey.self] }
        set { self[AnswersWaitKey.self] = newValue }
    }
}

extension View {
    /// Runs the half second of `Settling` from the start each time `mark` changes.
    func settles(_ mark: SettleMark, _ settling: Binding<Settling>) -> some View {
        task(id: mark) {
            settling.wrappedValue.begin()
            try? await Task.sleep(for: .milliseconds(Settling.milliseconds))
            if !Task.isCancelled { settling.wrappedValue.stand(mark) }
        }
    }
}

/// What is inside takes no touch until `mark` has stood still for 500 ms: it can rise where
/// another one was, under a thumb that is on its way.
struct StandsStill: ViewModifier {
    let mark: SettleMark
    /// What is around it waits (a list after a row has moved).
    @Environment(\.answersWait) private var answersWait
    @State private var settling = Settling()

    func body(content: Content) -> some View {
        content
            .environment(\.answersWait, answersWait || settling.waits(for: mark))
            .settles(mark, $settling)
    }
}
