import SheepdogKit
import SwiftUI

/// Sends what is written on a question's card, by the card's question id.
struct OwnWordsSender {
    let drafts: OwnWordsDrafts
    let send: (String) -> Void
}

private struct OwnWordsKey: EnvironmentKey {
    static let defaultValue: OwnWordsSender? = nil
}

extension EnvironmentValues {
    /// Nil where no agent is real (the demo): the cards then have no field.
    var ownWords: OwnWordsSender? {
        get { self[OwnWordsKey.self] }
        set { self[OwnWordsKey.self] = newValue }
    }
}

/// The user's own words as the answer, under a question's options.
struct OwnWordsField: View {
    let question: String
    let way: PendingAction.OwnWords
    let sender: OwnWordsSender
    /// In a voice call, on a question that words said aloud do not answer.
    var writes = false
    let enabled: Bool
    let sending: Bool
    /// Identifier prefix of the card.
    let idPrefix: String
    @FocusState private var focused: Bool
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    private var title: String { way == .decline ? (writes ? "Write what to do instead" : "Say what to do instead") : "Your own answer" }

    private var text: Binding<String> {
        Binding(get: { sender.drafts.words[question] ?? "" }, set: { sender.drafts.words[question] = $0 })
    }

    private var isEmpty: Bool {
        text.wrappedValue.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    var body: some View {
        // At the largest sizes the words in an empty field would be cut.
        let above = dynamicTypeSize.isAccessibilitySize
        VStack(alignment: .leading, spacing: 8) {
            if above {
                Text(title)
                    .font(.subheadline)
                    .foregroundStyle(Theme.muted)
                    .fixedSize(horizontal: false, vertical: true)
                    .accessibilityHidden(true)
            }
            TextField("", text: text, prompt: above ? nil : Text(title).foregroundStyle(Theme.mutedOnFill), axis: .vertical)
                .lineLimit(1 ... 5)
                .font(.body)
                .foregroundStyle(Theme.ink)
                .focused($focused)
                .disabled(!enabled)
                .padding(.horizontal, 14)
                .padding(.vertical, 10)
                .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
                .background(Theme.fill, in: RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous))
                .accessibilityLabel(title)
                .accessibilityIdentifier("\(idPrefix).ownWords")
            if !isEmpty {
                SteadyButton {
                    focused = false
                    sender.send(question)
                } label: {
                    HStack(spacing: 10) {
                        Text(way == .decline ? "Decline and send" : "Send").fixedSize(horizontal: false, vertical: true)
                        if sending { ProgressView().controlSize(.small).tint(Theme.ink) }
                    }
                }
                .buttonStyle(PillButtonStyle())
                .disabled(!enabled)
                .accessibilityHint(sending ? "Sending" : way == .decline ? "Answers No. Then your words go as its next message" : "Answers with your words")
                .accessibilityIdentifier("\(idPrefix).sendOwnWords")
            }
        }
        .onChange(of: focused) { _, now in sender.drafts.typing = now }
        .onDisappear { if focused { sender.drafts.typing = false } }
    }
}
