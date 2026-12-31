import SheepdogKit
import SwiftUI

/// "Ended (N)", folded, below the current computer's agents: those that ended or whose window was closed, each
/// with Open again. Nothing shows when there are none, or on a daemon that cannot open them.
struct EndedAgentsSection: View {
    @EnvironmentObject private var model: SessionViewModel
    @State private var shown = false

    var body: some View {
        let ended = model.endedAgents
        if !ended.isEmpty {
            SectionFoldRow(title: "Ended (\(ended.count))", expanded: shown, identifier: "flock.ended") { shown.toggle() }
                .accessibilityHint("Agents that you can open again with their conversation")
            if shown {
                ForEach(ended) { EndedAgentRow(agent: $0) }
            }
        }
    }
}

private struct EndedAgentRow: View {
    let agent: EndedAgent
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.openAgentWindow) private var openWindow
    @State private var opening = false
    @State private var failure: String?
    /// The pane a failed start left open.
    @State private var pane: String?
    /// Kept after no reply came, so that Open again does not open a second one.
    @State private var attemptKey: String?

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            ViewThatFits(in: .horizontal) {
                HStack(spacing: 8) {
                    words.fixedSize()
                    Spacer(minLength: 8)
                    button
                }
                VStack(alignment: .leading, spacing: 8) {
                    words
                    button
                }
            }
            if let failure {
                Text(failure)
                    .font(.footnote)
                    .foregroundStyle(Theme.danger)
                    .fixedSize(horizontal: false, vertical: true)
                    .accessibilityIdentifier("flock.ended.\(agent.name).error")
            }
            if let pane {
                Button("Open the pane") { openWindow(.agent(pane)) }
                    .buttonStyle(PillButtonStyle(fullWidth: false))
                    .accessibilityIdentifier("flock.ended.\(agent.name).pane")
            }
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous).fill(Theme.card))
        .overlay(RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous).strokeBorder(Theme.line, lineWidth: 1))
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("flock.ended.\(agent.name)")
    }

    private var words: some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(agent.name)
                .font(.body)
                .foregroundStyle(Theme.ink)
            Text(agent.line(now: Date()))
                .font(.subheadline)
                .foregroundStyle(Theme.muted)
        }
        .multilineTextAlignment(.leading)
        .accessibilityElement(children: .combine)
    }

    private var button: some View {
        Button(action: open) {
            HStack(spacing: 8) {
                if opening { ProgressView() }
                Text(opening ? "Opening…" : "Open again")
            }
        }
        .buttonStyle(PillButtonStyle(fullWidth: false))
        .disabled(opening)
        .accessibilityLabel(opening ? "Opening \(agent.name)" : "Open \(agent.name) again")
        .accessibilityIdentifier("flock.ended.\(agent.name).open")
    }

    private func open() {
        guard !opening else { return }
        opening = true
        failure = nil
        pane = nil
        let key = attemptKey ?? UUID().uuidString
        attemptKey = key
        let id = agent.id
        Task {
            defer { opening = false }
            do {
                let reply = try await model.action({ ActionRunner.Key.agent($0, id, "reopen") }, .newAgent, idempotencyKey: key) {
                    try await $0.reopenAgent(id: id)
                }
                attemptKey = nil
                Haptics.answered()
                if let started = reply.paneID, !started.isEmpty { openWindow(.newAgent(started)) }
            } catch let error as AgentStartError {
                attemptKey = nil
                failure = agent.words(for: error)
                pane = error.paneID
                Haptics.answerFailed()
            } catch {
                // No reply keeps the key: the first tap may have opened it.
                if !ActionRunner.isTransport(error) { attemptKey = nil }
                failure = model.requestFailure(error).message
                Haptics.answerFailed()
            }
        }
    }
}
