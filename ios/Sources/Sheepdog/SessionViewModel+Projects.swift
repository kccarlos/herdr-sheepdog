import SheepdogKit
import SwiftUI
import UserNotifications

/// Projects (feature `projects`): each computer's are in its `ComputerModel.projects`; here they come
/// together for the lists, and a project is opened from wherever it is named.
extension SessionViewModel {
    /// Every computer's projects, as one group.
    var projectsList: ProjectsList { ProjectsList(fleet.models, namesComputers: showsComputerLabels, seen: .shared) }

    var projectsOffered: Bool { fleet.models.contains { $0.projects.isOffered } }

    /// The computers a project can be started on.
    var projectComputers: [ComputerModel] { fleet.models.filter { $0.projects.isOffered } }

    func projectStore(_ route: ProjectRoute) -> ProjectStore? { fleet.model(route.computerID)?.projects }

    // MARK: - Opening

    /// In the window that shows the session's sheets; one that is up gives way.
    func openProject(_ route: ProjectRoute) {
        switch presentation.current {
        case .settings where settingsInUse, .pairing, .consent, .primer, .demo, nil: navigation.windowRequest = .project(route)
        default: presentation.dismiss(then: .openWindow(.project(route)))
        }
    }

    /// From a notification, without switching computers.
    func openProject(_ id: String, computerID: String?) {
        guard AgentFocus(computerID: computerID, paneID: "").isTargetComputerPaired(in: settings.computers) else {
            show(Banner(tone: .warning, message: AgentFocus.unpairedComputerMessage, hint: nil, retryTitle: nil))
            return
        }
        navigation.path = NavigationPath()
        openProject(ProjectRoute(computerID: computerID ?? currentComputerID, id: id))
    }

    /// The project of the agent a notification asked for: its page is where the agent is. Nil until the
    /// computer has said what the agent is.
    var focusedProject: ProjectRoute? {
        guard let focus = navigation.focusedAgent else { return nil }
        let computerID = focus.computerID ?? currentComputerID
        let agent = fleet.model(computerID)?.agents.first { $0.paneID == focus.paneID }
        return agent?.project.map { ProjectRoute(computerID: computerID, id: $0.id) }
    }

    /// Whether the page on screen shows what a notification is about already. Nil for one that has nothing
    /// to do with a project.
    func showsProject(of payload: PushPayload?) -> Bool? {
        guard let payload else { return nil }
        let computerID = payload.computer ?? currentComputerID
        let agent = fleet.model(computerID)?.agents.first { !payload.paneID.isEmpty && $0.paneID == payload.paneID }
        guard let id = payload.projectID ?? agent?.project?.id else { return nil }
        return projectPages.shown.contains(ProjectRoute(computerID: computerID, id: id)) && appPhase == .active
    }

    // MARK: - Questions

    /// A question of a project's agent on the approval card, with the name to show. Its id is the one that
    /// `answer(question:options:on:)` takes, so the answer goes the way every answer goes.
    func projectCard(_ question: PendingAction, name: String, on computerID: String) -> ApprovalFlow.Card {
        let phase = fleet.model(computerID)?.phase(question.id) ?? .open(error: nil)
        var pending = question
        pending.agent = name
        if computerID != currentComputerID { pending.id = RemoteQuestion.id(computer: computerID, question: question.id) }
        return ApprovalFlow.Card(pending: pending, phase: phase)
    }

    // MARK: - The conversation

    func projectChatSource(_ route: ProjectRoute) -> AgentChatController.Source {
        func daemon<T>(_ body: @escaping @Sendable (DaemonClient) async throws -> T) async throws -> T {
            guard let computer = self.fleet.model(route.computerID) else { throw ComputerModel.Stale() }
            return try await computer.request(as: DaemonClient.self, body)
        }
        let id = route.id
        return AgentChatController.Source(
            page: { ask in try await daemon { try await $0.projectChat(id, ask) } },
            picture: { ref in try await daemon { try await $0.projectChatImage(id, ref: ref) } },
            files: { paths in
                // The lead's folder, by its agent: without one there are no links.
                guard let pane = self.projectStore(route)?.head(id)?.lead.paneID, !pane.isEmpty else { return [:] }
                return try await daemon { try await $0.checkFiles(.agent(paneID: pane), paths: paths) }
            },
            describe: { self.requestFailure($0, for: route.computerID).message }
        )
    }

    /// Nil for the current computer, as the agents' windows want it.
    func other(than computerID: String) -> String? { computerID == currentComputerID ? nil : computerID }
}

extension PushCoordinator {
    /// What the first minute of a project can promise.
    enum Promise: Equatable {
        case tells
        /// The person can turn them on.
        case canTell
        /// This computer's Sheepdog sends none.
        case cannot
    }

    var promise: Promise {
        guard daemonStatus?.canSend == true else { return .cannot }
        switch authorization {
        case .authorized, .provisional, .ephemeral: return .tells
        default: return .canTell
        }
    }

    /// Asks iOS, or opens its settings when it was turned down before.
    func turnOn() async {
        await refreshAuthorization()
        if authorization == .notDetermined {
            _ = try? await UNUserNotificationCenter.current().requestAuthorization(options: [.alert, .sound, .badge])
            // Registers with the computers, too.
            await refreshAuthorization()
        } else if authorization == .denied, let url = URL(string: UIApplication.openNotificationSettingsURLString) {
            _ = await UIApplication.shared.open(url)
        }
    }
}
