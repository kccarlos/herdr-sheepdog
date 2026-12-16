import Foundation
import SheepdogKit

/// Pin, unread and space mute from the phone. The logic is in SheepdogKit
/// (`AttentionOverlay`, `SeenTracker`, `MuteChoice`, the `DaemonClient`
/// routes); this forwards the taps, rolls a failed write back and says so
/// in plain words. `computer` is the agent's computer (nil: the current
/// one): each mark goes to that computer's daemon, the voice stays put.
extension SessionViewModel {
    /// Another computer's id, nil for the current one.
    private func other(_ computer: String?) -> String? {
        computer == currentComputerID ? nil : computer
    }

    /// Pin or unpin an agent. The row moves at once; a failed write puts it
    /// back and says why.
    @discardableResult
    func setPinned(_ agent: Agent, _ pinned: Bool, computer: String? = nil) -> Task<Void, Never>? {
        guard agent.hasAttention else { return nil }
        let pane = agent.paneID, on = other(computer)
        agentsModel.change(on: on) { $0.setPinned(pane, pinned, at: Date()) }
        return Task {
            do {
                _ = try await action({ ActionRunner.Key.agent($0, pane, "pin:\(pinned)") }, .agent, computer: on) { try await $0.setPinned(paneID: pane, pinned) }
                Haptics.answered()
            } catch {
                failed(.pinned, pane: pane, on: on, "Couldn't \(pinned ? "pin" : "unpin") \(agent.alias).", error)
            }
        }
    }

    /// Mark as unread: only for a read, finished agent.
    func markUnread(_ agent: Agent, computer: String? = nil) {
        guard agent.hasAttention, agent.group == .done, !agent.isUnread else { return }
        let pane = agent.paneID, on = other(computer)
        agentsModel.change(on: on) { $0.markUnread(pane, at: Date()) }
        agentsModel.forgetSeen(on: on, pane)
        Task {
            do {
                _ = try await action({ ActionRunner.Key.agent($0, pane, "unread") }, .agent, computer: on) { try await $0.markUnread(paneID: pane) }
                Haptics.answered()
            } catch {
                failed(.unread, pane: pane, on: on, "Couldn't mark \(agent.alias) as unread.", error)
            }
        }
    }

    /// These agents are on screen (their window is open or their card is
    /// expanded) and the app is in front: mark what they finished as seen,
    /// once per turn, on their own computer. Quiet: a failure is retried at
    /// the next look and never shown.
    @discardableResult
    func markVisible(_ paneIDs: Set<String>, appActive: Bool, computer: String? = nil) -> [Task<Void, Never>] {
        let on = other(computer)
        let shown = on.map { id in agentsModel.agents(on: id, session(id)?.agents ?? []) } ?? agentsModel.agents
        let visible = shown.filter { paneIDs.contains($0.paneID) }
        return agentsModel.takeSeenWrites(on: on, visible: visible, appActive: appActive).map { write in
            agentsModel.change(on: on) { $0.markSeen(write.paneID, turn: write.turn, at: Date()) }
            return Task {
                do {
                    _ = try await action({ ActionRunner.Key.agent($0, write.paneID, "seen") }, .quiet, computer: on) { try await $0.markSeen(paneID: write.paneID, turn: write.turn) }
                } catch {
                    agentsModel.change(on: on) { $0.rollback(write.paneID, .seen) }
                    agentsModel.seenFailed(on: on, write)
                    SheepdogLog.session.error("seen: \(String(describing: error), privacy: .public)")
                }
            }
        }
    }

    /// Mute or unmute a space. The time is worked out here, on this phone's
    /// clock and in its time zone, and sent as an instant.
    func setSpaceMute(_ space: SpacesView.Space, _ choice: MuteChoice?) async throws {
        let panes = space.agents.map(\.paneID)
        let until = choice?.until(from: Date())
        agentsModel.change { $0.setMuted(panes, choice != nil, at: Date()) }
        do {
            _ = try await action({ ActionRunner.Key.space($0, "mute:\(space.id)") }, .space) {
                try await $0.setSpaceMute(spaceID: space.id, muted: choice != nil, until: until)
            }
            Haptics.answered()
        } catch {
            agentsModel.change { overlay in panes.forEach { overlay.rollback($0, .muted) } }
            throw error
        }
    }

    private func failed(_ field: AttentionOverlay.Field, pane: String, on computer: String?, _ words: String, _ error: Error) {
        agentsModel.change(on: computer) { $0.rollback(pane, field) }
        Haptics.answerFailed()
        if let daemonError = error as? DaemonError, daemonError.meansFeatureAbsent {
            notices.showFeedback("\(words) Update sheepdog on \(computerName(computer)).")
        } else {
            notices.showFeedback("\(words) Try again.")
        }
        SheepdogLog.session.error("attention: \(String(describing: error), privacy: .public)")
    }
}

extension SessionViewModel {
    /// A computer's name for the copy: another one's, else "this computer".
    func computerName(_ computer: String?) -> String {
        computer.flatMap { session($0)?.name } ?? "this computer"
    }

    /// The computer's daemon keeps pin and unread: one of its agents says
    /// so (a new pane can briefly come without its marks).
    func keepsAttention(on computer: String?) -> Bool {
        (computer.flatMap { session($0)?.agents } ?? agentsModel.agents).contains(where: \.hasAttention)
    }
}
