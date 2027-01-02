import SheepdogKit
import SwiftUI

/// What the lead would ask of a thread, before it is one.
struct ProjectBriefPage: View {
    let page: ProjectPageModel
    let itemID: String
    let look: ProjectPageLook
    /// Begins a message with these words.
    let write: (String) -> Void
    let openThread: (String) -> Void
    /// Start comes back when a start was refused.
    @State private var settling = Settling()
    @Environment(\.dynamicTypeSize) private var textSize

    var body: some View {
        let found = ProjectBrief.find(itemID, in: page.detail)
        ProjectPageFrame(look: look, title: found?.item.title ?? "Suggested thread", id: "project.brief.\(itemID)", closes: "Close this suggestion") {
            if let (card, item) = found {
                text(card, item)
            } else if page.detail == nil {
                Text(page.problem ?? "Reading the project…").font(.subheadline).foregroundStyle(Theme.muted)
            } else {
                Text("This suggestion is not here any more.").font(.subheadline).foregroundStyle(Theme.muted)
            }
        } foot: {
            if let (card, item) = found { foot(card, item) }
        }
    }

    @ViewBuilder private func text(_ card: ProjectSuggestions, _ item: ProjectSuggestion) -> some View {
        let program = [ProjectHead.program(item.kind), item.model.trimmedOrNil].compactMap { $0 }.joined(separator: " · ")
        HStack(alignment: .firstTextBaseline, spacing: 10) {
            ProjectSignView(sign: .idle).alignmentGuide(.firstTextBaseline) { $0[.bottom] - 3 }
            (Text(ProjectBrief.suggested(card.at)).fontWeight(.medium).foregroundStyle(Theme.ink) + Text(" · \(program)").foregroundStyle(Theme.muted))
                .font(.subheadline)
        }
        .padding(.top, -18)
        .accessibilityElement(children: .combine)
        ProjectSection(title: "What the lead asks for") {
            VStack(alignment: .leading, spacing: 10) {
                ForEach(Array(item.brief.split(separator: "\n").enumerated()), id: \.offset) { Text($0.element).font(.body).foregroundStyle(Theme.ink) }
            }
            .fixedSize(horizontal: false, vertical: true)
            .textSelection(.enabled)
            .accessibilityIdentifier("project.brief.text")
        }
        if !item.points.isEmpty { ProjectSection(title: "Keep in mind") { ProjectPoints(points: item.points) } }
        if !item.files.isEmpty {
            ProjectSection(title: item.filesTitle) {
                ForEach(item.files, id: \.self) { file in
                    Label(file, systemImage: "doc").font(.footnote.monospaced()).foregroundStyle(Theme.ink)
                }
                if item.write, item.copy { copyNote }
            }
        } else if item.write, item.copy {
            copyNote
        }
    }

    private var copyNote: some View {
        Text(ProjectBrief.copyWords).font(.footnote).foregroundStyle(Theme.muted).fixedSize(horizontal: false, vertical: true)
    }

    private func foot(_ card: ProjectSuggestions, _ item: ProjectSuggestion) -> some View {
        let state = page.starts.cards[card.n] ?? .init()
        let isBusy = !state.going.isEmpty
        let closed: String? = if case let .closed(words) = page.field { words } else { nil }
        let note = item.run.isEmpty
            ? page.isShut ? "\(page.computer?.name ?? "The computer") can't be reached now." : ProjectBrief.note(card, item, says: state.says) ?? closed
            : item.by == "lead" ? "The lead started it a moment ago." : "It was started on another device a moment ago."
        let isLarge = textSize.isAccessibilitySize
        let layout = isLarge ? AnyLayout(VStackLayout(spacing: 8)) : AnyLayout(HStackLayout(spacing: 8))
        let mark = card.mark(state)
        return ProjectSheetFoot(note: note, isBad: note != nil && note == item.failedWords) {
            if !item.run.isEmpty {
                Button("Open the thread") { openThread(item.run) }
                    .buttonStyle(ProjectStartStyle())
                    .accessibilityIdentifier("project.brief.thread")
            } else if card.isOld || page.head?.archived == true {
                Button("Ask for it again") { write(item.againWords) }
                    .buttonStyle(ProjectPillStyle())
                    .disabled(closed != nil)
                    .accessibilityIdentifier("project.brief.again")
            } else {
                layout {
                    // In one column the button the page is about is on top.
                    if isLarge { start(card, item, isBusy) }
                    Button("Ask for a change") { write(item.aboutWords) }
                        .buttonStyle(ProjectPillStyle())
                        .disabled(closed != nil)
                        .accessibilityIdentifier("project.brief.change")
                    if !isLarge { start(card, item, isBusy) }
                }
            }
        }
        .allowsHitTesting(!settling.waits(for: mark))
        .settles(mark, $settling)
    }

    private func start(_ card: ProjectSuggestions, _ item: ProjectSuggestion, _ isBusy: Bool) -> some View {
        Button(isBusy ? "Starting…" : "Start this one") { page.start(card, [item.id]) }
            .buttonStyle(ProjectStartStyle())
            .disabled(isBusy || page.isShut || !ProjectBrief.canStart(card, item))
            .accessibilityIdentifier("project.brief.start")
    }
}
