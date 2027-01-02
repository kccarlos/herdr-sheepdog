import SheepdogKit
import SwiftUI

/// The one line over an agent's page while its computer cannot be used (`OfflineLine`). A tap on it opens
/// the connection's page.
struct OfflineBar: View {
    let line: OfflineLine
    /// When what the page shows was last live; nil with nothing kept.
    let asOf: Date?
    var open: (() -> Void)?
    let act: (LinkPresentation.Action) -> Void
    @Environment(\.dynamicTypeSize) private var textSize

    /// The link's own sentence wraps, with its buttons under it.
    private var isStacked: Bool { !line.hasTime || textSize.isAccessibilitySize }

    var body: some View {
        Group {
            if isStacked {
                VStack(alignment: .leading, spacing: 0) {
                    words.padding(.top, 10).padding(.bottom, line.actions.isEmpty ? 10 : 0)
                    if !line.actions.isEmpty { HStack(spacing: 22) { buttons } }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
            } else {
                HStack(spacing: 8) {
                    words
                    Spacer(minLength: 4)
                    buttons
                }
                .frame(minHeight: 44)
            }
        }
        .padding(.horizontal, 16)
        .background(Theme.fill)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("offlineLine")
        .onAppear { AccessibilityNotification.Announcement(line.text(asOf: asOf)).post() }
    }

    private var words: some View {
        Button { open?() } label: {
            Label {
                Text(line.text(asOf: asOf))
                    .multilineTextAlignment(.leading)
                    .fixedSize(horizontal: false, vertical: true)
            } icon: {
                if line.hasTime { Image(systemName: "wifi.slash").foregroundStyle(Theme.muted) }
            }
            .font(.subheadline)
            .foregroundStyle(Theme.ink)
            .frame(minHeight: line.hasTime ? 44 : nil)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .disabled(open == nil)
        .accessibilityIdentifier("offlineLine.words")
    }

    private var buttons: some View {
        ForEach(line.actions, id: \.self) { action in
            Button { act(action) } label: {
                Text(action.title)
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(Theme.primaryText)
                    .fixedSize()
                    .frame(minHeight: 44)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityIdentifier("offlineLine.\(action.title)")
        }
    }
}

/// The dot of an agent nobody can ask about now.
struct HollowDot: View {
    var body: some View {
        Circle().strokeBorder(Theme.muted, lineWidth: 1.5).frame(width: 8, height: 8).accessibilityHidden(true)
    }
}

/// A computer's list as it was last seen. To look at: a tap opens the chat, and there is nothing to press
/// or to swipe.
struct KeptAgentRows: View {
    let kept: KeptFlock
    /// Another computer's id; nil for the current one.
    let computer: String?
    /// While the user looks for something: only what it finds.
    var search = AgentSearch("")
    @Environment(\.openAgentWindow) private var openWindow
    @Environment(\.dynamicTypeSize) private var textSize
    @Environment(\.listHold) private var hold

    private var agents: [Agent] {
        search.isEmpty ? kept.shown : FactoryAgentsList(agents: kept.agents, heads: [], questions: []).matching(search).agents.running
    }

    var body: some View {
        ForEach(agents) { agent in
            let key = RowMoves.key(agent.paneID, computer)
            Button {
                // The computer is back and has another agent in its pane: that one was not tapped.
                guard hold?.row(agent, on: computer).isReplaced != true else { return }
                openWindow(computer.map { .remoteAgent(agent.paneID, computer: $0) } ?? .agent(agent.paneID))
            } label: { row(agent).keepsHeight(key) }
                .buttonStyle(.plain)
                .accessibilityElement(children: .ignore)
                .accessibilityLabel("Offline, as of \(OfflineLine.time(kept.asOf, now: Date())). \(agent.displayName), was \(agent.keptWord(kept.asOf).lowercased()).")
                .accessibilityAddTraits(.isButton)
                .accessibilityIdentifier("kept.agent.\(agent.alias)")
                .modifier(KeptRowInView(key: key, hold: hold))
                .id(key)
        }
    }

    private func row(_ agent: Agent) -> some View {
        VStack(alignment: .leading, spacing: 3) {
            if textSize.isAccessibilitySize {
                HStack(spacing: 7) { HollowDot(); name(agent) }
                kind(agent)
                state(agent)
            } else {
                HStack(alignment: .firstTextBaseline, spacing: 7) {
                    HollowDot().alignmentGuide(.firstTextBaseline) { $0[.bottom] - 1 }
                    name(agent)
                    kind(agent)
                    Spacer(minLength: 4)
                    state(agent).fixedSize()
                }
            }
            if let line = agent.keptLine {
                Text(line)
                    .font(.subheadline)
                    .lineLimit(textSize.isAccessibilitySize ? 3 : 1)
                    .multilineTextAlignment(.leading)
                    .padding(.leading, 15)
            }
        }
        .foregroundStyle(Theme.muted)
        .padding(.leading, 14)
        .padding([.top, .bottom, .trailing], 12)
        .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
        .background(RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous).fill(Theme.card))
        .overlay(RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous).strokeBorder(Theme.line, lineWidth: 1))
        .contentShape(Rectangle())
    }

    private func name(_ agent: Agent) -> some View {
        Text(agent.alias).font(.body).lineLimit(textSize.isAccessibilitySize ? 2 : 1)
    }

    @ViewBuilder private func kind(_ agent: Agent) -> some View {
        if let kind = agent.kind?.trimmedOrNil { Text(kind).font(.caption).lineLimit(1) }
    }

    private func state(_ agent: Agent) -> some View {
        Text(agent.keptWord(kept.asOf)).font(.footnote)
    }
}

/// As the live row in its place (`tellsInView`): the list knows that its agent is on the screen.
private struct KeptRowInView: ViewModifier {
    let key: String
    let hold: ListHold?

    @ViewBuilder func body(content: Content) -> some View {
        if let hold { content.tellsInView(key, hold) } else { content }
    }
}

/// An agent's page whose computer turned this phone down: what was kept is not shown.
struct TurnedDownPage: View {
    let line: OfflineLine
    let act: (LinkPresentation.Action) -> Void

    var body: some View {
        ScrollView {
            VStack(spacing: 14) {
                Text(line.words)
                    .font(.subheadline)
                    .foregroundStyle(Theme.ink)
                    .multilineTextAlignment(.center)
                    .fixedSize(horizontal: false, vertical: true)
                ForEach(line.actions, id: \.self) { action in
                    Button(action.title) { act(action) }.buttonStyle(PillButtonStyle(fullWidth: false))
                }
            }
            .padding(24)
            .frame(maxWidth: .infinity)
        }
        .scrollBounceBehavior(.basedOnSize)
        .defaultScrollAnchor(.center)
        .accessibilityIdentifier("agentScreen.turnedDown")
    }
}

/// Another computer, or one of several, that turned this phone down: nothing of it is shown.
struct TurnedDownRow: View {
    let line: OfflineLine
    let act: (LinkPresentation.Action) -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text(line.words).font(.subheadline).foregroundStyle(Theme.ink).fixedSize(horizontal: false, vertical: true)
            ForEach(line.actions, id: \.self) { action in
                Button(action.title) { act(action) }.buttonStyle(PillButtonStyle(fullWidth: false))
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .accessibilityElement(children: .contain)
    }
}

extension Agent {
    /// The last state: "Needs you", "Working", "Done", "Idle", "Limit until 16:10". It does not go on by the
    /// clock: `asOf` is when the list was last live.
    func keptWord(_ asOf: Date) -> String {
        shownState == .blocked ? "Needs you" : standing.words(WordClock(now: asOf)) ?? Theme.word(for: shownState)
    }

    /// What it asked, else what it was on.
    var keptLine: String? { (shownState == .blocked && lastBlock?.answered != true ? lastBlock?.question?.trimmedOrNil : nil) ?? cardLine }
}
