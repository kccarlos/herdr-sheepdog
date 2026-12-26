import SheepdogKit
import SwiftUI

/// "Read the whole message" on an agent's card: its last message, which the card shows cut short.
/// Fetched when it opens; the app keeps nothing of it.
struct WholeMessageSheet: View {
    let paneID: String
    let alias: String
    let computerID: String
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.dismiss) private var dismiss
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @State private var message: AgentMessage?
    @State private var blocks: [MarkdownRenderer.Block] = []
    @State private var loadError: String?
    @State private var copied = false

    private var title: String { "\(alias)'s last message" }

    var body: some View {
        NavigationStack {
            Group {
                if let message {
                    ScrollView {
                        VStack(alignment: .leading, spacing: 14) { content(message) }
                            .frame(maxWidth: 660, alignment: .leading).frame(maxWidth: .infinity).padding(16)
                    }
                } else if let loadError {
                    ContentUnavailableView {
                        Label("The message could not be read.", systemImage: "exclamationmark.triangle")
                    } description: { Text(loadError) } actions: {
                        Button("Try again") { Task { await load() } }.accessibilityIdentifier("wholeMessage.retry")
                        Button("Open its terminal", action: openTerminal).accessibilityIdentifier("wholeMessage.terminal")
                    }
                } else {
                    ProgressView("Getting the message…").frame(maxWidth: .infinity, maxHeight: .infinity)
                }
            }
            .background(Theme.surface)
            .navigationTitle(dynamicTypeSize.isAccessibilitySize ? "" : title).navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .confirmationAction) { Button("Done") { dismiss() }.accessibilityIdentifier("wholeMessage.close") } }
        }
        .task { await load() }
    }

    @ViewBuilder
    private func content(_ message: AgentMessage) -> some View {
        if dynamicTypeSize.isAccessibilitySize { // the bar would cut it
            Text(title).font(.title2.weight(.bold)).fontDesign(.rounded).accessibilityAddTraits(.isHeader)
        }
        if message.cut {
            Text("The message is longer than shown here. The rest is in its terminal.")
                .font(.footnote)
                .foregroundStyle(Theme.muted)
                .fixedSize(horizontal: false, vertical: true)
                .accessibilityIdentifier("wholeMessage.cut")
        }
        Button {
            UIPasteboard.general.string = message.text
            copied = true
            AccessibilityNotification.Announcement("Copied").post()
        } label: { Text(copied ? "Copied" : "Copy") }
            .buttonStyle(PillButtonStyle(fullWidth: false))
            .accessibilityIdentifier("wholeMessage.copy")
        // Blocks, drawn as they scroll into view: `MarkdownText` would lay out the whole message as one text.
        MarkdownBlocksView(blocks: blocks, lazy: true)
            .foregroundStyle(Theme.ink)
            .textSelection(.enabled)
            // An agent wrote the links: only web pages open, not paths or the app's own links.
            .environment(\.openURL, OpenURLAction { url in
                ["http", "https"].contains(url.scheme?.lowercased() ?? "") ? .systemAction : .discarded
            })
    }

    private func openTerminal() {
        let window: WindowRequest = computerID == model.currentComputerID ? .agent(paneID) : .remoteAgent(paneID, computer: computerID)
        model.presentation.dismiss(then: .openWindow(window))
    }

    private func load() async {
        loadError = nil
        let computer = model.fleet.model(computerID), pane = paneID
        do {
            guard let computer else { throw ComputerFleet.Moved() }
            let reply = try await computer.request(as: DaemonClient.self) { try await $0.agentMessage(paneID: pane) }
            blocks = await Task.detached { MarkdownRenderer.blocks(reply.text) }.value
            message = reply
        } catch let DaemonError.rejected(_, sentence) where !sentence.isEmpty {
            loadError = sentence // the daemon says why, in words for a person
        } catch {
            loadError = RequestFailure(error, linkUsable: computer?.link.isUsable == true, name: computer?.name ?? "your computer").message
        }
    }
}
