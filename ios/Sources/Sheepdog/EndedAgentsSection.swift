import SheepdogKit
import SwiftUI

/// "Ended (N)", folded, below the current computer's agents: those that ended or whose window was closed, each
/// with Open again. Then "Earlier conversations", folded. Neither shows on a daemon that cannot open them, and
/// "Ended" not when there are none.
struct EndedAgentsSection: View {
    /// As the list around it shows them, which can be held still.
    var listed: [EndedAgent]?
    @EnvironmentObject private var model: SessionViewModel
    @State private var shown = false

    var body: some View {
        let ended = listed ?? model.endedAgents
        if !ended.isEmpty {
            SectionFoldRow(title: "Ended (\(ended.count))", expanded: shown, identifier: "flock.ended") { shown.toggle() }
                .accessibilityHint("Agents that you can open again with their conversation")
            if shown {
                ForEach(ended) { EndedAgentRow(agent: $0) }
            }
        }
        if model.earlierAgentsAvailable {
            EarlierAgentsSection().id(model.currentComputerID)
        }
    }
}

/// The Claude Code and Codex conversations from before, also those that Sheepdog did not see. The computer looks
/// for them each time the fold opens.
private struct EarlierAgentsSection: View {
    @EnvironmentObject private var model: SessionViewModel
    @State private var shown = false
    /// Nil until they were read.
    @State private var found: [EndedAgent]?
    @State private var failure: String?
    @State private var attempt = 0

    var body: some View {
        SectionFoldRow(title: "Earlier conversations", expanded: shown, identifier: "flock.earlier") { shown.toggle() }
            .accessibilityHint("Claude Code and Codex conversations from before, which you can go on with")
            .task(id: shown ? attempt : -1) { await read() }
        if shown {
            if let failure {
                note(failure)
                Button("Try again") {
                    self.failure = nil
                    attempt += 1
                }
                .buttonStyle(PillButtonStyle(fullWidth: false))
                .frame(maxWidth: .infinity, alignment: .leading)
                .accessibilityIdentifier("flock.earlier.retry")
            } else if let listed = found {
                if listed.isEmpty {
                    note("None found. Claude Code and Codex conversations in your project folders show here, once nothing was written in them for 5 minutes.")
                }
                ForEach(listed) { agent in
                    EndedAgentRow(agent: agent, earlier: true, opened: { found?.removeAll { $0.id == agent.id } })
                }
            } else {
                note("Reading…")
            }
        }
    }

    private func read() async {
        guard shown else { return }
        do {
            found = try await model.daemon { try await $0.earlierAgents() }
            failure = nil
        } catch {
            if !Task.isCancelled { failure = model.requestFailure(error).message }
        }
    }

    private func note(_ words: String) -> some View {
        Text(words)
            .font(.subheadline)
            .foregroundStyle(Theme.muted)
            .fixedSize(horizontal: false, vertical: true)
            .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
            .accessibilityIdentifier("flock.earlier.note")
    }
}

private struct EndedAgentRow: View {
    let agent: EndedAgent
    /// It is a conversation from before.
    var earlier = false
    var opened: () -> Void = {}
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.openAgentWindow) private var openWindow
    @Environment(\.dynamicTypeSize) private var textSize
    @State private var opening = false
    @State private var failure: String?
    /// The pane a failed start left open.
    @State private var pane: String?
    /// Kept after no reply came, so that Open again does not open a second one.
    @State private var attemptKey: String?

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            // The same place in every row, however long the name is.
            if textSize.isAccessibilitySize {
                words
                button
            } else {
                HStack(spacing: 8) {
                    words.frame(maxWidth: .infinity, alignment: .leading)
                    button.fixedSize()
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
            Text(earlier ? agent.earlierLine(now: Date()) : agent.line(now: Date()))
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
                opened()
            } catch let error as AgentStartError {
                attemptKey = nil
                failure = agent.words(for: error, earlier: earlier)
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
