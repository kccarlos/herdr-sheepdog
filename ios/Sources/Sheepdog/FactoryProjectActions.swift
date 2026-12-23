import SheepdogKit
import SwiftUI

/// Stop and Resume of one project, for its card and its Board. What went wrong stays until the next try.
@MainActor @Observable
final class FactoryProjectActions {
    private(set) var error: String?
    private(set) var checks: [FactoryStartCheck] = []

    func clear() { error = nil; checks = [] }

    func stop(_ head: FactoryProjectHead, on computer: ComputerModel?, onGone: (() -> Void)? = nil) {
        run("stop", head, on: computer, onGone: onGone) { [id = head.id] in try await $0.stopFactory(projectID: id) }
    }

    func resume(_ head: FactoryProjectHead, folder: String, on computer: ComputerModel?, onGone: (() -> Void)? = nil) {
        run("resume", head, on: computer, onGone: onGone) { [goal = head.goal] in try await $0.resumeFactory(folder: folder, goal: goal) }
    }

    private func run(_ action: String, _ head: FactoryProjectHead, on computer: ComputerModel?, onGone: (() -> Void)?,
                     _ operation: @escaping @Sendable (DaemonClient) async throws -> Void) {
        guard let computer else {
            error = "Check the computer's connection, then try again."
            return
        }
        clear()
        Task {
            do {
                try await computer.actions.run("\(action):\(head.id)", .init(timeout: 60, keyed: true), as: DaemonClient.self, operation)
                await computer.refresh()
            } catch {
                if FactoryProjectBoard.isProjectGone(error), let onGone { onGone(); return }
                checks = action == "resume" ? (error as? FactoryStartChecksError)?.results ?? [] : []
                self.error = action == "stop"
                    ? FactoryProjectBoard.stopErrorMessage(error, computerName: computer.name, linkUsable: computer.link.isUsable)
                    : FactoryAgentsList.resumeErrorMessage(error, computerName: computer.name, linkUsable: computer.link.isUsable)
            }
        }
    }
}

struct FactoryResumeButton: View {
    let head: FactoryProjectHead
    let folder: String
    let computer: ComputerModel?
    let actions: FactoryProjectActions
    var label: String?
    var onGone: (() -> Void)?

    var body: some View {
        let resuming = computer?.actions.isInFlight("resume:\(head.id)") == true
        Button(resuming ? "Resuming…" : "Resume", systemImage: "play.fill") {
            actions.resume(head, folder: folder, on: computer, onGone: onGone)
        }
        .disabled(resuming)
        .accessibilityLabel(resuming ? "Resuming \(head.name)" : label ?? "Resume \(head.name)")
    }
}

/// Why the last Stop or Resume did not work, and the check that failed.
struct FactoryActionFailure: View {
    let head: FactoryProjectHead
    let actions: FactoryProjectActions
    let computerName: String?

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            actions.error.map {
                Text($0).font(.footnote).foregroundStyle(Theme.danger).fixedSize(horizontal: false, vertical: true)
                    .accessibilityIdentifier("factoryProject.actionError")
            }
            ForEach(actions.checks.indices, id: \.self) { FactoryStartCheckRow(check: actions.checks[$0], computerName: computerName) }
        }
        .onChange(of: actions.error, initial: true) { if let error = actions.error { AccessibilityNotification.Announcement(error).post() } }
        .onChange(of: head.state) { actions.clear() }
    }
}
