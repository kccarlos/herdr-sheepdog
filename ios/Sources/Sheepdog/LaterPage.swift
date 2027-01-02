import SheepdogKit
import SwiftUI

/// The two pages of moved rows.
enum MovedPage: String, Equatable {
    case later, putAway

    var title: String { self == .later ? LaterWords.later : LaterWords.putAway }
    var symbol: String { self == .later ? "clock" : "tray" }
}

/// The foot of the list: "Later (2)" with the next time and "Put away (5)", each only when
/// there is one.
struct MovedFoot: View {
    /// As its list shows them, which can be held still.
    let moved: [MovedPage: [MovedAgent]]
    /// The iPad's sidebar has no cards.
    var plain = false
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.sceneID) private var sceneID
    /// The two icons are not equally wide; the words begin at one place.
    @ScaledMetric(relativeTo: .subheadline) private var icon: CGFloat = 20

    var body: some View {
        let later = moved[.later] ?? [], away = moved[.putAway] ?? []
        if !later.isEmpty || !away.isEmpty {
            VStack(spacing: 0) {
                if !later.isEmpty {
                    // "next at 18:00" goes on by itself.
                    TimelineView(.periodic(from: .now, by: 60)) { context in
                        row(.later, later.count, LaterWords.next(later.compactMap(\.agent.attention?.later), now: context.date))
                    }
                }
                if !later.isEmpty, !away.isEmpty, !plain { Rectangle().fill(Theme.line).frame(height: 1).padding(.leading, 24 + icon) }
                if !away.isEmpty { row(.putAway, away.count, nil) }
            }
            .background {
                if !plain { RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous).fill(Theme.card) }
            }
            .overlay {
                if !plain { RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous).strokeBorder(Theme.line, lineWidth: 1) }
            }
            .padding(.top, 12)
        }
    }

    private func row(_ page: MovedPage, _ count: Int, _ next: String?) -> some View {
        Button {
            SceneCoordinator.shared.request(from: sceneID)
            model.presentation.present(.movedAgents(page))
        } label: {
            HStack(spacing: 10) {
                Image(systemName: page.symbol).font(.subheadline).frame(width: icon)
                Text("\(page.title) (\(count))").font(.subheadline)
                Spacer(minLength: 8)
                if let next { Text(next).font(.footnote).multilineTextAlignment(.trailing) }
                Image(systemName: "chevron.right").font(.footnote.weight(.semibold)).foregroundStyle(Theme.chevron)
            }
            .foregroundStyle(Theme.muted)
            .padding(.horizontal, 14)
            .frame(minHeight: 44)
            .contentShape(Rectangle())
        }
        .buttonStyle(UndimmedButtonStyle())
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(.isButton)
        .accessibilityIdentifier("flock.moved.\(page.rawValue)")
    }
}

/// Later or Put away: its agents, of all computers, each with Bring back.
struct MovedAgentsSheet: View {
    let page: MovedPage
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.dismiss) private var dismiss
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    var body: some View {
        let moved = model.movedAgents(page)
        NavigationStack {
            List {
                Section {
                    ForEach(moved) { item in row(item) }
                } footer: {
                    if !moved.isEmpty { Text(page == .later ? LaterWords.laterFoot : LaterWords.putAwayFoot) }
                }
                .listRowBackground(Theme.card)
            }
            .onPaper()
            .overlay {
                if moved.isEmpty {
                    ContentUnavailableView(page == .later ? "No question is put off" : "No agent is put away", systemImage: page.symbol)
                }
            }
            .safeAreaInset(edge: .bottom) { RowUndoBar().padding(.horizontal, 12).padding(.bottom, 8) }
            .navigationTitle(page.title)
            .navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .confirmationAction) { Button("Done") { dismiss() }.accessibilityIdentifier("moved.done") } }
        }
        .tint(Theme.primaryText)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("moved.\(page.rawValue)")
    }

    private func row(_ item: MovedAgent) -> some View {
        let agent = item.agent
        let layout = dynamicTypeSize.isAccessibilitySize
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: 8)) : AnyLayout(HStackLayout(spacing: 12))
        return layout {
            Button {
                model.presentation.dismiss(then: .openWindow(item.computer.map { .remoteAgent(agent.paneID, computer: $0) } ?? .agent(agent.paneID)))
            } label: {
                VStack(alignment: .leading, spacing: 2) {
                    HStack(alignment: .firstTextBaseline, spacing: 7) {
                        AgentDot(agent: agent)
                        Text(agent.displayName).font(.body.weight(.semibold)).foregroundStyle(Theme.ink)
                        if let kind = agent.kind?.trimmedOrNil { Text(kind).font(.caption).foregroundStyle(Theme.muted) }
                    }
                    if let line = line(item) {
                        Text(line).lineLimit(dynamicTypeSize.isAccessibilitySize ? 3 : 1)
                    }
                    Text(([item.computerName].compactMap { $0 } + [when(item)]).joined(separator: " · "))
                }
                .font(.footnote)
                .foregroundStyle(Theme.muted)
                .multilineTextAlignment(.leading)
                .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
                .contentShape(Rectangle())
            }
            .accessibilityHint(page == .later ? "Opens it. You can answer there." : "Opens it")
            Button(LaterWords.bringBack) { model.bringBack(agent, computer: item.computer) }
                .buttonStyle(PillButtonStyle(fullWidth: false))
                .accessibilityLabel("\(LaterWords.bringBack) \(agent.displayName)")
                .accessibilityIdentifier("moved.\(agent.alias).back")
        }
        .buttonStyle(.borderless) // in a list's row, each button takes its own tap
    }

    private func line(_ item: MovedAgent) -> String? {
        guard page == .later else { return item.agent.cardLine }
        let questions = item.computer.flatMap { model.session($0)?.questions } ?? model.agentsModel.questions
        return questions.first { $0.paneID == item.agent.paneID }?.question?.trimmedOrNil ?? item.agent.lastBlock?.question?.trimmedOrNil
    }

    /// "Back tomorrow, 8:00", or "Done · 18 min".
    private func when(_ item: MovedAgent) -> String {
        let agent = item.agent, computer = item.computer ?? model.currentComputerID
        if let until = agent.attention?.later?.until { return LaterWords.backLine(until) }
        // Without a connection a limit is as it was last seen.
        let asOf = model.offlineLine(computer) == nil ? nil : model.offline.flock(computer)?.asOf
        if let words = agent.standing.words(isLong: dynamicTypeSize.isAccessibilitySize, WordClock(now: asOf ?? DemoClock.now())) { return words }
        let word = Theme.word(for: agent.shownState)
        return agent.timeInState(at: DemoClock.now()).map { "\(word) · \($0)" } ?? word
    }
}
