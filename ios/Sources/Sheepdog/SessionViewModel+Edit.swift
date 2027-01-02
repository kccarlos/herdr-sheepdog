import Foundation
import SheepdogKit

extension SessionViewModel {
    /// The whole change that a question, by its card's id, is about.
    func pendingEdit(question id: String) async throws -> PendingEditFull {
        let remote = RemoteQuestion.parse(id)
        let questionID = remote?.question ?? id
        let computer: ComputerModel?
        if let remote { computer = fleet.model(remote.computer) } else { computer = fleet.current }
        guard let computer else { throw DaemonError.malformed("no daemon address set") }
        return try await computer.request(as: DaemonClient.self) { try await $0.pendingEdit(id: questionID) }
    }

    /// An agent's window on its terminal, from a card that cannot show a change.
    func openTerminal(paneID: String, computer: String?) {
        let other = computer == currentComputerID ? nil : computer
        navigation.opensTerminal = AgentWindowRoute(paneID: paneID, computer: other)
        presentation.dismiss(then: .openWindow(other.map { .remoteAgent(paneID, computer: $0) } ?? .agent(paneID)))
    }
}
