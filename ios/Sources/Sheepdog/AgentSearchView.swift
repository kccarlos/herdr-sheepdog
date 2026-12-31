import SheepdogKit
import SwiftUI

/// The search field over a list of agents (the Agents page, iPad ▸ All agents). It also runs the search in
/// the chats, so that one search belongs to one field.
struct AgentSearchField: View {
    @Bindable var search: AgentSearchModel
    @EnvironmentObject private var model: SessionViewModel
    @FocusState private var focused: Bool

    var body: some View {
        HStack(spacing: 8) {
            Image(systemName: "magnifyingglass")
                .font(.subheadline.weight(.semibold))
                .foregroundStyle(Theme.muted)
                .accessibilityHidden(true)
            TextField("Search agents", text: $search.text)
                .focused($focused)
                .foregroundStyle(Theme.ink)
                .textInputAutocapitalization(.never)
                .autocorrectionDisabled()
                .submitLabel(.search)
                .accessibilityIdentifier("agents.search")
            if !search.text.isEmpty {
                Button { search.clear() } label: {
                    Image(systemName: "xmark.circle.fill")
                        .foregroundStyle(Theme.muted)
                        .frame(minWidth: 44, minHeight: 44)
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityLabel("Clear search")
                .accessibilityIdentifier("agents.search.clear")
            }
        }
        .padding(.leading, 12)
        .padding(.trailing, search.text.isEmpty ? 12 : 0)
        .frame(minHeight: 44)
        .background(Theme.card, in: RoundedRectangle(cornerRadius: 12, style: .continuous))
        .overlay(RoundedRectangle(cornerRadius: 12, style: .continuous).strokeBorder(focused ? Color.accentColor : Theme.line, lineWidth: 1))
        .task(id: search.run) {
            await search.lookInChats(offered: { await model.chatSearchOffered() }, look: { await model.searchChats($0) })
        }
    }
}

/// What the list says when no name has the words.
struct NoAgentFound: View {
    var body: some View {
        Text("No agent has this in its name, title, space or folder.")
            .font(.subheadline)
            .foregroundStyle(Theme.muted)
            .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
            .accessibilityIdentifier("agents.search.none")
    }
}

/// Below the agents found by name: those whose chat has the words, with a line of it. A tap opens the chat.
struct ChatHitsSection: View {
    private struct Row: Identifiable {
        let id: ChatSearch.Hit
        let agent: Agent
    }

    let search: AgentSearchModel
    /// The agent of a hit, nil for one that this list does not show.
    let agent: (ChatSearch.Hit) -> Agent?
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.openAgentWindow) private var openWindow

    var body: some View {
        switch search.chats {
        case .off:
            EmptyView()
        case .searching:
            AgentSectionHeader(group: .done, title: "In chats")
            note("Searching…")
        case let .found(found):
            let rows = found.hits.compactMap { hit in agent(hit).map { Row(id: hit, agent: $0) } }
            AgentSectionHeader(group: .done, count: rows.count, title: "In chats")
            ForEach(rows) { row($0.id, $0.agent) }
            if let words = found.note(shown: rows.count) { note(words) }
            if found.failed {
                Button("Try again") { search.retry() }
                    .buttonStyle(PillButtonStyle(fullWidth: false))
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .accessibilityIdentifier("agents.search.retry")
            }
        }
    }

    private func note(_ words: String) -> some View {
        Text(words)
            .font(.subheadline)
            .foregroundStyle(Theme.muted)
            .fixedSize(horizontal: false, vertical: true)
            .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
            .accessibilityIdentifier("agents.search.note")
    }

    private func row(_ hit: ChatSearch.Hit, _ agent: Agent) -> some View {
        let computer: String? = model.showsComputerLabels ? model.computerName(hit.computer) : nil
        return Button {
            model.navigation.opensChat = AgentWindowRoute(paneID: hit.paneID, computer: hit.computer)
            openWindow(hit.computer.map { .remoteAgent(hit.paneID, computer: $0) } ?? .agent(hit.paneID))
        } label: {
            VStack(alignment: .leading, spacing: 4) {
                Text([agent.displayName, computer].compactMap { $0 }.joined(separator: " · "))
                    .font(.body.weight(.semibold))
                    .foregroundStyle(Theme.ink)
                Text(hit.text)
                    .font(.subheadline)
                    .foregroundStyle(Theme.muted)
                    .lineLimit(2)
            }
            .multilineTextAlignment(.leading)
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(12)
            .background(RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous).fill(Theme.card))
            .overlay(RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous).strokeBorder(Theme.line, lineWidth: 1))
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityHint("Opens the chat")
        .accessibilityIdentifier("agents.search.hit.\(agent.alias)")
    }
}
