import SheepdogKit
import SwiftUI

/// What the agent window needs to be a project's page.
struct FactoryCoordinatorPage {
    /// Words not sent yet. They outlive the terminal, which a new coordinator replaces.
    @MainActor @Observable
    final class Draft { var text = "" }

    let window: FactoryCoordinatorWindow
    let draft: Draft
    /// Nil while the Board is beside the terminal.
    let onBoard: (() -> Void)?
}

/// A running project's page: the status line over its coordinator's live terminal, and the Board when there is room.
struct FactoryCoordinatorView: View {
    let head: FactoryProjectHead
    let pane: String
    let computer: ComputerModel
    let status: FactoryStatusLine
    let draft: FactoryCoordinatorPage.Draft
    let onBoard: (() -> Void)?
    /// The Board, when it is beside the terminal.
    let board: AnyView?
    @Environment(\.colorScheme) private var scheme
    @State private var showsAsks = false

    var body: some View {
        let window = FactoryCoordinatorWindow(head: head)
        let background = Color((scheme == .dark ? TerminalTheme.dark : .light).background)
        let asks = computer.questions.filter { $0.factory?.project == head.id }
        VStack(spacing: 0) {
            statusLine
            HStack(spacing: 0) {  // half each, whatever the Board shows: the terminal keeps its size
                AgentScreenView(agent: Agent(paneID: pane, alias: head.name, state: .working), computer: computer.id,
                                coordinator: .init(window: window, draft: draft, onBoard: onBoard))
                    .frame(maxWidth: .infinity)
                    .accessibilityElement(children: .contain)  // read before the Board
                    .accessibilityLabel("Coordinator's terminal")
                if let board {
                    Rectangle().fill(Theme.line).frame(width: 1).ignoresSafeArea(edges: .bottom)
                    board.frame(maxWidth: .infinity)
                }
            }
        }
        .background(background.ignoresSafeArea())
        .navigationTitle(head.name)
        .navigationBarTitleDisplayMode(.inline)
        .toolbarBackground(background, for: .navigationBar)
        .toolbarBackground(.visible, for: .navigationBar)
        .toolbar {
            ToolbarItem(placement: .principal) {
                HStack(spacing: 6) {
                    Circle().fill(Theme.working).frame(width: 8, height: 8)
                    Text(head.name).font(.headline).lineLimit(1)
                }
                .accessibilityElement(children: .ignore)
                .accessibilityLabel(window.headerAccessibilityLabel)
                .accessibilityAddTraits(.isHeader)
                .accessibilityIdentifier("agentScreen.header")
            }
            ToolbarItem(placement: .topBarTrailing) { if let onBoard { FactoryBoardButton(action: onBoard) } }
        }
        .sheet(isPresented: $showsAsks) { FactoryAskSheet(asks: asks, computer: computer) }
        .onChange(of: asks.isEmpty) { if asks.isEmpty { showsAsks = false } }
    }

    private var statusLine: some View {
        // Beside the Board it only says: what it would open is there.
        let action = onBoard.map { onBoard in status.kind == .question ? { showsAsks = true } : onBoard }
        return Group {
            if let action {
                Button(action: action) { statusLabel(opens: true) }
                    .buttonStyle(.plain)
                    .accessibilityHint(status.kind == .question ? "Shows the question" : "Opens the Board")
            } else {
                statusLabel(opens: false)
            }
        }
        .accessibilityIdentifier("factoryProject.status")
    }

    private func statusLabel(opens: Bool) -> some View {
        HStack(spacing: 8) {
            Text(status.text).font(.subheadline.weight(status.isAmber ? .semibold : .regular))
                .multilineTextAlignment(.leading).fixedSize(horizontal: false, vertical: true)
                .frame(maxWidth: .infinity, alignment: .leading)
            if opens { Image(systemName: "chevron.right").font(.footnote.weight(.semibold)).accessibilityHidden(true) }
        }
        .foregroundStyle(status.isAmber ? Theme.blockedText : Theme.muted)
        .padding(.horizontal, 14).padding(.vertical, 8).frame(minHeight: 44)
        .background(status.isAmber ? Theme.accentSoft : .clear)
        .overlay(alignment: .bottom) { Rectangle().fill(Theme.line).frame(height: 1) }
        .contentShape(Rectangle())
    }
}

struct FactoryBoardButton: View {
    let action: () -> Void

    var body: some View {
        Button("Board", action: action)
            .fontWeight(.semibold).foregroundStyle(Theme.primaryText).frame(minHeight: 44)
            .accessibilityIdentifier("factoryProject.openBoard")
    }
}

struct FactoryAskCards: View {
    let asks: [PendingAction]
    let computer: ComputerModel

    var body: some View {
        ForEach(asks, id: \.id) { ask in
            ApprovalCardView(card: .init(pending: ask, phase: computer.phase(ask.id)), idPrefix: "question.\(ask.id)") {
                computer.answer(question: ask.id, option: $0)
            }
        }
    }
}

/// The project's open asks, over its terminal.
private struct FactoryAskSheet: View {
    let asks: [PendingAction]
    let computer: ComputerModel
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 12) {
                    FactoryAskCards(asks: asks, computer: computer)
                    Text("Typing in the terminal does not answer a question.").font(.footnote).foregroundStyle(Theme.muted)
                }
                .padding(16)
            }
            .background(Theme.surface)
            .navigationTitle("Questions for you")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .confirmationAction) { Button("Done") { dismiss() } } }
        }
        .presentationDetents([.medium, .large])
    }
}
