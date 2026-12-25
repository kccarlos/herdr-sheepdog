import SheepdogKit
import SwiftUI

/// "Sheepdog read this wrong": the words, the same as on the web page (web/voice/misread.js).
enum MisreadWords {
    static let button = "Sheepdog read this wrong"
    static let unread = "Sheepdog can't read this screen. Look at its terminal."
    static let title = "Report a misread screen"
    static let what = "This is the screen as Sheepdog read it, and what it made of it. Sheepdog hides what looks like keys, passwords and addresses, but can miss some."
    static let check = "Read every line before you paste it: an issue is public. Names, code, paths and passwords without a label can still be in it. Sheepdog sends it nowhere."
    static let loading = "Reading the screen…"
    static let failed = "The screen could not be read."
    static let again = "Try again"
    static let copy = "Copy"
    static let copied = "Copied"
    static let issue = "Open a new issue"
    /// Carries nothing of the report: the person pastes it.
    static let issueURL = URL(string: "https://github.com/kccarlos/herdr-sheepdog/issues/new/choose")!
}

private struct ReportMisreadKey: EnvironmentKey {
    static let defaultValue: ((String, String?) -> Void)? = nil
}

extension EnvironmentValues {
    /// Opens the report of a pane's screen, on a computer (nil: the current one). Nil in the demo,
    /// where no agent is real.
    var reportMisread: ((String, String?) -> Void)? {
        get { self[ReportMisreadKey.self] }
        set { self[ReportMisreadKey.self] = newValue }
    }
}

struct MisreadButton: View {
    let paneID: String
    let computer: String?
    let identifier: String
    @Environment(\.reportMisread) private var report

    var body: some View {
        if let report {
            Button { report(paneID, computer) } label: {
                Text(MisreadWords.button)
                    .font(.footnote).underline()
                    .foregroundStyle(Theme.muted)
                    .multilineTextAlignment(.leading)
                    .fixedSize(horizontal: false, vertical: true)
                    .frame(minHeight: 24)
                    .contentShape(.rect.inset(by: -10)) // 44 pt for a finger, 24 on the card
            }
            .buttonStyle(.plain)
            .accessibilityHint("Shows the screen as Sheepdog read it, to copy into an issue")
            .accessibilityIdentifier(identifier)
        }
    }
}

/// The report, for the person to read and copy. The app sends it nowhere and keeps nothing of it.
struct MisreadSheet: View {
    let paneID: String
    let computerID: String
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.dismiss) private var dismiss
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @State private var text: String?
    @State private var loadError: String?
    @State private var copied = false

    var body: some View {
        NavigationStack {
            Group {
                if let text {
                    ScrollView {
                        VStack(alignment: .leading, spacing: 14) { content(text) }
                            .frame(maxWidth: 660, alignment: .leading).frame(maxWidth: .infinity).padding(16)
                    }
                } else if let loadError {
                    ContentUnavailableView {
                        Label(MisreadWords.failed, systemImage: "exclamationmark.triangle")
                    } description: { Text(loadError) } actions: {
                        Button(MisreadWords.again) { Task { await load() } }.accessibilityIdentifier("misread.retry")
                    }
                } else {
                    ProgressView(MisreadWords.loading).frame(maxWidth: .infinity, maxHeight: .infinity)
                }
            }
            .background(Theme.surface)
            .navigationTitle(dynamicTypeSize.isAccessibilitySize ? "" : MisreadWords.title).navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .confirmationAction) { Button("Done") { dismiss() }.accessibilityIdentifier("misread.close") } }
        }
        .task { await load() }
    }

    @ViewBuilder
    private func content(_ text: String) -> some View {
        if dynamicTypeSize.isAccessibilitySize { // the bar would cut it
            Text(MisreadWords.title).font(.title2.weight(.bold)).fontDesign(.rounded).accessibilityAddTraits(.isHeader)
        }
        Text(MisreadWords.what).font(.body)
        Text(MisreadWords.check).font(.body.weight(.semibold)).accessibilityIdentifier("misread.check")
        ViewThatFits(in: .horizontal) {
            HStack(spacing: 10) { buttons(text, fullWidth: false) }
            VStack(spacing: 10) { buttons(text, fullWidth: true) }
        }
        Text(verbatim: text)
            .font(.footnote.monospaced())
            .foregroundStyle(Theme.ink)
            .textSelection(.enabled)
            .fixedSize(horizontal: false, vertical: true)
            .padding(12).frame(maxWidth: .infinity, alignment: .leading)
            .background(Theme.fill, in: .rect(cornerRadius: Theme.Radius.small))
            .accessibilityIdentifier("misread.text")
    }

    @ViewBuilder
    private func buttons(_ text: String, fullWidth: Bool) -> some View {
        Button {
            UIPasteboard.general.string = text
            copied = true
            AccessibilityNotification.Announcement(MisreadWords.copied).post()
        } label: { Text(copied ? MisreadWords.copied : MisreadWords.copy) }
            .buttonStyle(PillButtonStyle(prominent: true, fullWidth: fullWidth))
            .accessibilityIdentifier("misread.copy")
        Link(MisreadWords.issue, destination: MisreadWords.issueURL)
            .buttonStyle(PillButtonStyle(fullWidth: fullWidth))
            .accessibilityIdentifier("misread.issue")
    }

    private func load() async {
        loadError = nil
        let computer = model.fleet.model(computerID), pane = paneID
        do {
            guard let computer else { throw ComputerFleet.Moved() }
            text = try await computer.request(as: DaemonClient.self) { try await $0.misread(paneID: pane) }
        } catch {
            loadError = RequestFailure(error, linkUsable: computer?.link.isUsable == true, name: computer?.name ?? "your computer").message
        }
    }
}
