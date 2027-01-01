import SheepdogKit
import SwiftUI

/// What the browser sheet needs to offer comments on a diff: the agent's own, and the way a typed
/// message goes to it. The reply is what the daemon said.
struct BrowserComments {
    let comments: DiffComments
    let send: @MainActor (String) async throws -> String?
}

extension SessionViewModel {
    /// nil for an agent the user can only look at: the daemon would refuse the message.
    func browserComments(for agent: Agent, computer id: String? = nil) -> BrowserComments? {
        guard !agent.isViewOnly else { return nil }
        let paneID = agent.paneID
        let computer = id ?? fleet.currentID
        return BrowserComments(
            comments: agentDrafts.draft(computer: id ?? currentComputerID, agent: agent).comments,
            send: { text in try await self.agentInput(paneID: paneID, text: text, computer: computer).spoken?.trimmedOrNil }
        )
    }
}

/// Under the list and the diff while there are comments: how many, and the way to them.
struct DiffCommentsBar: View {
    let comments: DiffComments
    let open: () -> Void

    var body: some View {
        if !comments.list.isEmpty || comments.said != nil {
            VStack(spacing: 8) {
                if let words = comments.failure ?? comments.said {
                    Text(words)
                        .font(.footnote)
                        .foregroundStyle(comments.failure == nil ? Theme.muted : Theme.danger)
                        .multilineTextAlignment(.center)
                        .fixedSize(horizontal: false, vertical: true)
                        .accessibilityIdentifier("diff.comments.news")
                }
                if !comments.list.isEmpty {
                    Button(comments.sending ? "Sending \(comments.title)" : comments.title, action: open)
                        .buttonStyle(PillButtonStyle(prominent: true))
                        .accessibilityHint("Shows them, to change or send")
                        .accessibilityIdentifier("diff.comments.open")
                }
            }
            .frame(maxWidth: .infinity)
            .padding(.horizontal, 16)
            .padding(.vertical, 8)
            .background(Theme.surface)
            .overlay(alignment: .top) { Divider() }
        }
    }
}

/// Writes or changes the comment on one line.
struct DiffCommentEditor: View {
    let comments: DiffComments
    let comment: DiffComment

    @State private var words: String
    @FocusState private var focused: Bool
    @Environment(\.dismiss) private var dismiss

    init(comments: DiffComments, comment: DiffComment) {
        self.comments = comments
        self.comment = comment
        _words = State(initialValue: comment.comment)
    }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    Text(DiffCommentsText.heading(comment))
                        .font(.footnote.monospaced())
                        .foregroundStyle(Theme.muted)
                        .lineLimit(4)
                        .dynamicTypeSize(...DynamicTypeSize.accessibility1) // leaves room for the words above the keyboard
                    TextField("Your comment", text: $words, axis: .vertical)
                        .lineLimit(3...)
                        .focused($focused)
                        .accessibilityLabel("Comment on \(comment.lineName)")
                        .accessibilityIdentifier("diff.comment.words")
                }
                if !comment.comment.isEmpty {
                    Section {
                        Button("Delete comment", role: .destructive) {
                            comments.remove(comment.id)
                            dismiss()
                        }
                        .accessibilityIdentifier("diff.comment.delete")
                    }
                }
            }
            .navigationTitle("Comment")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("Cancel") { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Save") {
                        var next = comment
                        next.comment = words.trimmingCharacters(in: .whitespacesAndNewlines)
                        comments.save(next)
                        dismiss()
                    }
                    .disabled(words.trimmedOrNil == nil)
                    .accessibilityIdentifier("diff.comment.save")
                }
            }
            .onAppear { focused = true }
        }
        .tint(Theme.primaryText)
        // A drag down that puts the keyboard away must not lose the words.
        .interactiveDismissDisabled(words != comment.comment)
    }
}

/// Every comment before it goes: tap one to change or delete it, add a general line, send them.
struct DiffCommentsSheet: View {
    let name: String
    let target: BrowserComments

    @State private var editing: DiffComment?
    @Environment(\.dismiss) private var dismiss

    private var comments: DiffComments { target.comments }

    var body: some View {
        @Bindable var comments = target.comments
        NavigationStack {
            Form {
                Section {
                    if comments.list.isEmpty {
                        Text("No comments. Tap a line of a diff to write one.").foregroundStyle(Theme.muted)
                    }
                    ForEach(DiffCommentsText.inOrder(comments.list)) { comment in
                        Button { editing = comment } label: {
                            VStack(alignment: .leading, spacing: 4) {
                                Text((comment.base == nil ? "" : "This branch: ") + DiffCommentsText.heading(comment))
                                    .font(.footnote.monospaced()).foregroundStyle(Theme.muted)
                                Text(comment.comment).foregroundStyle(Theme.ink)
                            }
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)
                        .accessibilityHint("Opens it, to change or delete")
                        .accessibilityIdentifier("diff.comments.row")
                    }
                }
                Section("In general") {
                    TextField("Optional", text: $comments.general, axis: .vertical)
                        .accessibilityLabel("In general, optional")
                        .accessibilityIdentifier("diff.comments.general")
                }
                Section {
                    Button(comments.sending ? "Sending…" : "Send to \(name)", action: send)
                        .fontWeight(.semibold)
                        .disabled(comments.list.isEmpty || comments.sending)
                        .accessibilityIdentifier("diff.comments.send")
                } footer: {
                    if let failure = comments.failure {
                        Text(failure).foregroundStyle(Theme.danger)
                    }
                }
            }
            .navigationTitle(comments.title)
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Close") { dismiss() }.accessibilityIdentifier("diff.comments.close")
                }
            }
        }
        .tint(Theme.primaryText)
        .sheet(item: $editing) { DiffCommentEditor(comments: target.comments, comment: $0) }
    }

    private func send() {
        Task {
            await comments.send(target.send)
            if let words = comments.failure ?? comments.said { AccessibilityNotification.Announcement(words).post() }
            if comments.failure == nil {
                Haptics.answered()
                dismiss()
            } else {
                Haptics.answerFailed()
            }
        }
    }
}
