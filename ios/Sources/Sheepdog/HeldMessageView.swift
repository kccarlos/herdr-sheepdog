import SheepdogKit
import SwiftUI

/// The message that waits until the agent is done, above the composer.
struct HeldMessageCard: View {
    enum Action { case send, edit, delete }

    let held: HeldMessage
    let busy: Bool
    /// Without a connection it can only be read.
    var isOffline = false
    let act: (Action) -> Void
    @Environment(\.dynamicTypeSize) private var textSize

    var body: some View {
        // Nothing here gives way to the terminal above: with the keyboard up it would be cut or overlap.
        VStack(alignment: .leading, spacing: 6) {
            Text(held.text)
                .font(.subheadline)
                .foregroundStyle(isOffline ? Theme.muted : Theme.ink)
                .lineLimit(textSize.isAccessibilitySize ? 2 : 6)
                .fixedSize(horizontal: false, vertical: true)
                .accessibilityLabel("Held message: \(held.text)")
                .accessibilityIdentifier("agentScreen.held.text")
            Text(held.line)
                .font(.footnote)
                .foregroundStyle(Theme.muted)
                .fixedSize(horizontal: false, vertical: true)
                .accessibilityIdentifier("agentScreen.held.line")
            if !isOffline {
                ViewThatFits(in: .horizontal) {
                    HStack(spacing: 8) { buttons }
                    VStack(alignment: .leading, spacing: 8) { buttons }
                }
                .dynamicTypeSize(...DynamicTypeSize.xxxLarge) // in one row, so that the card fits above the keyboard
                .disabled(busy)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(12)
        .background(Theme.card, in: RoundedRectangle(cornerRadius: 14, style: .continuous))
        .overlay { RoundedRectangle(cornerRadius: 14, style: .continuous).strokeBorder(Theme.line, lineWidth: 1) }
        .onChange(of: held.line) { _, line in AccessibilityNotification.Announcement(line).post() }
    }

    @ViewBuilder private var buttons: some View {
        Button("Send now") { act(.send) }
            .buttonStyle(PillButtonStyle(fullWidth: false))
            .accessibilityIdentifier("agentScreen.held.send")
        Button("Edit") { act(.edit) }
            .buttonStyle(PillButtonStyle(fullWidth: false))
            .accessibilityHint("Puts the words back in the field")
            .accessibilityIdentifier("agentScreen.held.edit")
        Button("Delete") { act(.delete) }
            .buttonStyle(PillButtonStyle(fullWidth: false))
            .accessibilityIdentifier("agentScreen.held.delete")
    }
}

extension View {
    /// The cards above the field are one width, in the middle (iPad).
    func cardColumn() -> some View { frame(maxWidth: 620).frame(maxWidth: .infinity) }
}

/// The second way to send while an agent works. It reads the draft itself, so that a letter typed
/// draws only this anew.
struct SendWhenDoneButton: View {
    let draft: PromptDraft
    let busy: Bool
    let action: () -> Void

    var body: some View {
        if AgentScreenModel.canSend(draft.text) {
            Button("Send when done", action: action)
                .buttonStyle(PillButtonStyle(fullWidth: false))
                .disabled(busy)
                .frame(maxWidth: .infinity, alignment: .trailing)
                .accessibilityHint("The message waits on your computer until the agent is done")
                .accessibilityIdentifier("agentScreen.sendWhenDone")
        }
    }
}

extension SessionViewModel {
    func holdMessage(paneID: String, text: String, computer: String?) async throws -> AgentInputReply {
        try await held(paneID: paneID, what: "hold:" + text, computer: computer) { try await $0.holdMessage(paneID: paneID, text: text) }
    }

    func takeHeldMessage(paneID: String, id: String, computer: String?) async throws -> String {
        try await held(paneID: paneID, what: "take:" + id, computer: computer) { try await $0.takeHeldMessage(paneID: paneID, id: id) }
    }

    func sendHeldMessage(paneID: String, id: String, computer: String?) async throws -> AgentInputReply {
        try await held(paneID: paneID, what: "send:" + id, computer: computer) { try await $0.sendHeldMessage(paneID: paneID, id: id) }
    }

    /// One step with an agent's held message. The state is read again after it, also when it failed:
    /// then the message may be another one by now.
    private func held<T>(paneID: String, what: String, computer: String?, _ step: @escaping @Sendable (DaemonClient) async throws -> T) async throws -> T {
        defer {
            if let id = computer ?? fleet.currentID { Task { await fleet.model(id)?.refresh() } }
        }
        return try await action({ ActionRunner.Key.agent($0, paneID, what) }, .agent, computer: computer, step)
    }
}

extension AgentWindowController {
    /// One step with the held message. nil when it did not work; the line under the field says why.
    func held<T>(_ step: @MainActor (SessionViewModel) async throws -> T) async -> T? {
        onActivity?()
        guard !sending, let model else { return nil }
        sending = true
        inputError = nil
        lastReply = nil
        defer { sending = false }
        do {
            let done = try await step(model)
            Haptics.tap()
            return done
        } catch {
            inputError = (error as? DaemonError)?.message ?? error.plainWords
            Haptics.answerFailed()
            return nil
        }
    }
}
