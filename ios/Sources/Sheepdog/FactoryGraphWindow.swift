import SheepdogKit
import SwiftUI

/// The task graph over the whole screen (docs/dev/design/task-graph.md section 5). A task opens
/// inside it, and Back returns to the same place.
struct FactoryGraphWindow: View {
    let head: FactoryProjectHead
    let tasks: [FactoryTask]
    let asks: [PendingAction]
    let unreachableComputer: String?
    @Environment(\.dismiss) private var dismiss
    @State private var selectedTask: FactoryTask?
    @State private var fits = 0

    var body: some View {
        NavigationStack {
            VStack(spacing: 0) {
                DetailHeader(title: "\(head.name) graph") {
                    Button { dismiss() } label: { Image(systemName: "xmark") }
                        .keyboardShortcut(.cancelAction)
                        .accessibilityLabel("Close").accessibilityIdentifier("factoryGraph.close")
                } trailing: {
                    Button("Fit") { fits += 1 }.accessibilityIdentifier("factoryGraph.fit")
                }
                .buttonStyle(PillButtonStyle(fullWidth: false))
                FactoryTaskGraphView(tasks: tasks, asks: asks, fullScreen: true, fits: fits, unreachableComputer: unreachableComputer) { selectedTask = $0 }
            }
            .background(Theme.surface)
            .toolbar(.hidden, for: .navigationBar)
            .navigationDestination(item: $selectedTask) { pushed in
                FactoryTaskView(task: tasks.first { $0.ref == pushed.ref } ?? pushed, projectName: head.name, projectState: head.state)
                    .toolbar(.visible, for: .navigationBar)
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("factoryGraph.window")
        .accessibilityAction(.escape) { dismiss() }
    }
}
