import SheepdogKit
import SwiftUI
import UIKit

/// The agent's commands while a "/" starts the words in the field (`AgentCommand`). It lies over the foot of the
/// terminal or chat, so the terminal keeps its size and the keys and the field stay free. A tap only
/// fills the field.
struct SlashCommandList: View {
    let draft: PromptDraft
    /// The field has the keyboard.
    let typing: Bool
    /// The commands, none from a daemon without the list.
    let load: @MainActor () async -> [AgentCommand]
    @State private var commands: [AgentCommand] = []

    private var open: Bool { typing && draft.text.hasPrefix("/") }
    private var rows: [AgentCommand.Row] { open ? AgentCommand.rows(for: draft.text, in: commands) : [] }

    var body: some View {
        let rows = rows
        ZStack(alignment: .bottom) {
            if !rows.isEmpty {
                ViewThatFits(in: .vertical) {
                    list(rows)
                    ScrollView { list(rows) }
                }
                .background(Theme.card, in: RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous))
                .clipShape(RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous))
                .overlay { RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous).strokeBorder(Theme.line) }
                .frame(maxHeight: 220, alignment: .bottom)
                .padding(.horizontal, 12)
                .padding(.vertical, 6)
                .accessibilityElement(children: .contain)
                .accessibilityLabel("Commands")
                .accessibilityIdentifier("agentScreen.commands")
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .bottom)
        // Read anew each time a "/" starts the line: a command can have come since.
        .task(id: open) {
            commands = []
            guard open else { return }
            let found = await load()
            guard !Task.isCancelled else { return }
            commands = found
            if !self.rows.isEmpty { AccessibilityNotification.Announcement("Commands are listed above the field").post() }
        }
    }

    private func list(_ rows: [AgentCommand.Row]) -> some View {
        VStack(spacing: 0) {
            ForEach(rows) { row in
                Button { pick(row) } label: {
                    VStack(alignment: .leading, spacing: 1) {
                        Text(row.title)
                            .font(.subheadline.weight(.semibold))
                            .foregroundStyle(Theme.ink)
                        if let about = row.about {
                            Text(about)
                                .font(.caption)
                                .foregroundStyle(Theme.muted)
                        }
                    }
                    .multilineTextAlignment(.leading)
                    .fixedSize(horizontal: false, vertical: true)
                    .padding(.horizontal, 14)
                    .padding(.vertical, 6)
                    .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityHint("Puts it in the prompt field")
                .accessibilityIdentifier("agentScreen.command.\(row.title)")
                if row.id != rows.last?.id { Divider() }
            }
        }
    }

    private func pick(_ row: AgentCommand.Row) {
        // Letters still on their way to a Chinese word are the field's own until they are committed:
        // left so, they would come back after the command.
        UIApplication.shared.sendAction(#selector(UIResponder.sheepdogCommitMarkedText), to: nil, from: nil, for: nil)
        draft.text = row.fill
        Haptics.tap()
    }
}

private extension UIResponder {
    /// Sent to nobody by name, it reaches the field that has the keyboard.
    @objc func sheepdogCommitMarkedText() { (self as? UITextInput)?.unmarkText() }
}
