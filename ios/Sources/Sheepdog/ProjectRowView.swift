import SheepdogKit
import SwiftUI

/// What the rows of a project do. The chat draws its rows in cells, which do not inherit the page's
/// environment: everything a row needs from the page is here.
@MainActor
struct ProjectRowActions {
    /// A thread's own page, by its id.
    var openThread: (String) -> Void = { _ in }
    /// What the lead wrote about a thread it suggests, by the suggestion's id.
    var openSuggestion: (String) -> Void = { _ in }
    /// It is open beside the conversation.
    var isOpen: (ProjectDetailPlace.Item) -> Bool = { _ in false }
    /// Said before one is opened: the key of the row (`ProjectOpener`).
    var comesFrom: (String) -> Void = { _ in }
    /// The row VoiceOver goes back to after closing.
    var returnsTo: () -> String? = { nil }
    var tick: (ProjectSuggestions, String) -> Void = { _, _ in }
    /// The ticked rows of a card.
    var start: (ProjectSuggestions) -> Void = { _ in }
    var openTerminal: (_ run: String) -> Void = { _ in }
    /// Opens the lead's; nil while it has none.
    var leadTerminal: () -> (() -> Void)? = { nil }
    var openNotes: () -> Void = {}
    var held: (ProjectPageModel.HeldStep) -> Void = { _ in }
    /// Why the last step with the held words failed.
    var heldError: () -> String? = { nil }
    var tryAgain: (ProjectUnsent) -> Void = { _ in }
    var promise: () -> PushCoordinator.Promise = { .cannot }
    var turnOn: () -> Void = {}
    /// With the largest text.
    var ask: () -> AnyView = { AnyView(EmptyView()) }
}

/// One thing that happened in a project, between the messages. Only a result is a card; all else is one
/// quiet line.
struct ProjectRowView: View {
    let row: ProjectRow
    let actions: ProjectRowActions
    /// Opens or closes the row in place.
    let toggle: () -> Void
    @Environment(\.dynamicTypeSize) private var textSize
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    /// From the line of small text up to the middle of its letters.
    @ScaledMetric(relativeTo: .footnote) private var middle: CGFloat = 4.5

    var body: some View {
        if hasButtons {
            // A container, so that what is in it keeps its own identifier.
            content.accessibilityElement(children: .contain).accessibilityIdentifier("project.row.\(row.id)")
        } else {
            content.accessibilityIdentifier("project.row.\(row.id)")
        }
    }

    private var hasButtons: Bool {
        switch row {
        case .asked, .stuck, .failed, .quiet, .held, .unsent, .youCanLeave, .ask, .live, .suggested: true
        default: false
        }
    }

    @ViewBuilder private var content: some View {
        switch row {
        case let .live(_, live):
            ProjectLiveRows(live: live, key: row.id, actions: actions, toggle: toggle)
        case let .suggested(card):
            if card.isFolded {
                VStack(spacing: 8) {
                    ProjectQuietLine(words: card.foldedWords, isOpen: card.isOpen, action: toggle) {
                        Image(systemName: "point.3.connected.trianglepath.dotted")
                    }
                    if card.isOpen { ProjectSuggestionCard(row: card, actions: actions) }
                }
            } else {
                ProjectSuggestionCard(row: card, actions: actions)
            }
        case let .result(_, thread):
            ProjectResultCard(thread: thread, isOpen: actions.isOpen(.thread(thread.id))) {
                actions.comesFrom(row.id)
                actions.openThread(thread.id)
            }
            .modifier(ProjectOpener(key: row.id, actions: actions))
        case let .asked(_, title, question, answer, _, isOpen):
            opening(row.words, name: title, inside: question, answer: answer, isOpen: isOpen)
        case let .stuck(_, title, why, isOpen):
            opening(row.words, name: title, inside: why, isOpen: isOpen)
        case let .failed(_, _, why, run):
            ended(.failed, why: why, run: run)
        case let .quiet(_, _, run):
            ended(.quiet, why: "", run: run)
        case let .decided(_, question, answer, device):
            decided(question, answer, ProjectRow.on(device))
        case .freshLead:
            HStack(spacing: 10) {
                Rectangle().fill(Theme.line).frame(height: 1)
                small.multilineTextAlignment(.center).fixedSize(horizontal: textSize < .accessibility1, vertical: true)
                Rectangle().fill(Theme.line).frame(height: 1)
            }
            .accessibilityElement(children: .combine)
        case .included:
            small.frame(maxWidth: .infinity, alignment: .trailing)
        case .aside:
            small.multilineTextAlignment(.center).frame(maxWidth: .infinity)
        case let .held(message):
            held(message)
        case let .unsent(words):
            unsent(words)
        case .youCanLeave:
            youCanLeave
        case .leadWorks:
            HStack(alignment: .firstTextBaseline, spacing: 8) {
                Circle().fill(Theme.working).frame(width: 7, height: 7).alignmentGuide(.firstTextBaseline) { $0[VerticalAlignment.center] + middle }
                small.multilineTextAlignment(.leading)
            }
            .accessibilityElement(children: .combine)
        case .foot:
            Button(action: actions.openNotes) { Label(row.words, systemImage: "doc.text").fixedSize(horizontal: false, vertical: true) }
                .buttonStyle(ProjectPillStyle())
                .fixedSize(horizontal: textSize < .accessibility1, vertical: false)
                .accessibilityHint("Opens results and notes")
        case .ask:
            actions.ask()
        }
    }

    private var small: some View {
        Text(row.words)
            .font(.footnote)
            .foregroundStyle(Theme.muted)
            .fixedSize(horizontal: false, vertical: true)
    }

    private func opening(_ words: String, name: String, inside: String, answer: String = "", isOpen: Bool) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            ProjectQuietLine(words: words, name: name, under: isOpen ? "" : answer, isOpen: isOpen, action: toggle) { Image(systemName: "bubble.left") }
            if isOpen {
                VStack(alignment: .leading, spacing: 6) {
                    Text(inside.isEmpty ? "The words are in its chat." : inside).foregroundStyle(answer.isEmpty ? Theme.ink : Theme.muted)
                    if !answer.isEmpty { Text(answer).foregroundStyle(Theme.ink) }
                }
                .font(.subheadline)
                .fixedSize(horizontal: false, vertical: true)
                .textSelection(.enabled)
                .padding(.leading, 28)
            }
        }
    }

    private func ended(_ sign: ProjectSign, why: String, run: String?) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: 10) {
            ProjectSignView(sign: sign).alignmentGuide(.firstTextBaseline) { $0[.bottom] - 3 }
            VStack(alignment: .leading, spacing: 4) {
                Text(row.words).font(.subheadline).foregroundStyle(Theme.ink)
                if !why.isEmpty { Text(why).font(.subheadline).foregroundStyle(Theme.muted) }
                if let run { ProjectTextButton("Open its terminal") { actions.openTerminal(run) }.padding(.vertical, -6) }
            }
            .fixedSize(horizontal: false, vertical: true)
        }
    }

    private func decided(_ question: String?, _ answer: ProjectRow.Answer, _ device: String) -> some View {
        let muted = { (text: String) -> Text in Text(text).foregroundStyle(Theme.muted) }
        let ink = { (text: String) -> Text in Text(text).foregroundStyle(Theme.ink) }
        return HStack(alignment: .firstTextBaseline, spacing: 10) {
            ProjectSignView(sign: answer == .dismissed ? .idle : .checked).alignmentGuide(.firstTextBaseline) { $0[.bottom] - 3 }
            VStack(alignment: .leading, spacing: 2) {
                switch answer {
                case let .chose(option): muted("You chose ") + ink(option) + muted(device)
                case let .said(words): muted("You answered\(device): ") + ink(words)
                case .dismissed: muted("You dismissed the question\(device)")
                }
                if let question { Text(question).font(.footnote).foregroundStyle(Theme.muted) }
            }
            .font(.subheadline)
            .fixedSize(horizontal: false, vertical: true)
        }
        .accessibilityElement(children: .combine)
    }

    // MARK: - The owner's words

    /// In the bubble of every message, lighter: the lead does not have them yet.
    private func bubble(_ text: String, _ label: String) -> some View {
        BubbleWidth(fraction: textSize.isAccessibilitySize ? 1 : 0.8, trailing: true) {
            Text(text)
                .font(.body)
                .foregroundStyle(Theme.ink)
                .lineLimit(12)
                .fixedSize(horizontal: false, vertical: true)
                .padding(.horizontal, 14)
                .padding(.vertical, 9)
                .background(bubbleShape(you: true).fill(Theme.bubble))
                .opacity(0.72)
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(label)
    }

    private func held(_ message: HeldMessage) -> some View {
        VStack(alignment: .trailing, spacing: 4) {
            bubble(message.text, "You: \(message.text). \(message.line)")
            Text(message.line).font(.footnote).foregroundStyle(Theme.muted).multilineTextAlignment(.trailing)
            if let error = actions.heldError() { Text(error).font(.footnote).foregroundStyle(Theme.danger).multilineTextAlignment(.trailing) }
            ViewThatFits(in: .horizontal) {
                HStack(spacing: 20) { heldButtons }
                VStack(alignment: .trailing, spacing: 0) { heldButtons }
            }
            .padding(.vertical, -6)
        }
        .frame(maxWidth: .infinity, alignment: .trailing)
    }

    @ViewBuilder private var heldButtons: some View {
        ProjectTextButton("Change") { actions.held(.change) }
            .accessibilityHint("Puts the words back in the field")
            .accessibilityIdentifier("project.held.change")
        ProjectTextButton("Take back") { actions.held(.takeBack) }.accessibilityIdentifier("project.held.take")
    }

    private func unsent(_ words: ProjectUnsent) -> some View {
        VStack(alignment: .trailing, spacing: 4) {
            bubble(words.text, "You: \(words.text)")
            Text(row.words)
                .font(.footnote)
                .foregroundStyle(Theme.danger)
                .multilineTextAlignment(.trailing)
                .fixedSize(horizontal: false, vertical: true)
            if !words.isUnsure {
                ProjectTextButton("Try again") { actions.tryAgain(words) }
                    .padding(.vertical, -6)
                    .accessibilityIdentifier("project.tryAgain")
            } else if let open = actions.leadTerminal() {
                ProjectTextButton("Open its terminal", action: open)
                    .padding(.vertical, -6)
                    .accessibilityLabel("Open the lead's terminal")
                    .accessibilityIdentifier("project.unsure.terminal")
            }
        }
        .frame(maxWidth: .infinity, alignment: .trailing)
    }

    // MARK: - The first minute

    private var youCanLeave: some View {
        let promise = actions.promise()
        return VStack(alignment: .leading, spacing: 10) {
            Text(Self.leaveWords(promise))
                .font(.subheadline)
                .foregroundStyle(Theme.muted)
                .fixedSize(horizontal: false, vertical: true)
            if promise == .canTell {
                Button("Turn on notifications", action: actions.turnOn)
                    .buttonStyle(ProjectPillStyle())
                    .accessibilityIdentifier("project.notifications")
            }
        }
    }

    static func leaveWords(_ promise: PushCoordinator.Promise) -> String {
        switch promise {
        case .tells: "You can leave. Sheepdog tells you when it needs you or is ready."
        case .canTell: "You can leave. Turn on notifications to be told when it needs you or is ready."
        case .cannot: "You can leave. The work goes on, and this page shows where it stands."
        }
    }
}

/// A line that opens something, 44 high. `under` has at most two lines: the rest comes when it opens.
struct ProjectQuietLine<Sign: View>: View {
    let words: String
    /// What the words begin with, if it is a thread's: else its title and the rest read as one sentence.
    var name = ""
    var under = ""
    var isOpen: Bool?
    let action: () -> Void
    @ViewBuilder let sign: () -> Sign
    @Environment(\.dynamicTypeSize) private var textSize

    var body: some View {
        Button(action: action) {
            HStack(alignment: under.isEmpty ? .center : .firstTextBaseline, spacing: 10) {
                sign().font(.footnote.weight(.medium)).foregroundStyle(Theme.muted).frame(minWidth: 18)
                VStack(alignment: .leading, spacing: 2) {
                    if !name.isEmpty, words.hasPrefix(name) {
                        Text(name).fontWeight(.medium).foregroundStyle(Theme.ink) + Text(words.dropFirst(name.count)).foregroundStyle(Theme.muted)
                    } else {
                        Text(words).foregroundStyle(Theme.muted)
                    }
                    if !under.isEmpty {
                        Text(under).foregroundStyle(Theme.ink).lineLimit(textSize.isAccessibilitySize ? nil : 2)
                    }
                }
                .font(.subheadline)
                .multilineTextAlignment(.leading)
                .frame(maxWidth: .infinity, alignment: .leading)
                Image(systemName: "chevron.right")
                    .font(.footnote.weight(.semibold))
                    .foregroundStyle(Theme.chevron)
                    .rotationEffect(.degrees(isOpen == true ? 90 : 0))
            }
            .frame(minHeight: 44)
            .contentShape(Rectangle())
        }
        .buttonStyle(UndimmedButtonStyle())
        .accessibilityValue(isOpen.map { $0 ? "Open" : "Closed" } ?? "")
        // What is drawn is lower than its touch area, if it is one line.
        .padding(.vertical, under.isEmpty && !textSize.isAccessibilitySize ? -10 : 0)
    }
}

/// What a thread brought back: its name, two lines of its words, and what the lead says of it.
struct ProjectResultCard: View {
    let thread: ProjectThread
    /// Its page is open beside the conversation.
    var isOpen = false
    let open: () -> Void
    @Environment(\.dynamicTypeSize) private var textSize

    var body: some View {
        Button(action: open) {
            HStack(alignment: .top, spacing: 10) {
                ProjectSignView(sign: thread.checked == nil ? .returned : .checked).padding(.top, 1)
                VStack(alignment: .leading, spacing: 6) {
                    let layout = textSize.isAccessibilitySize ? AnyLayout(VStackLayout(alignment: .leading, spacing: 2)) : AnyLayout(HStackLayout(alignment: .firstTextBaseline, spacing: 8))
                    layout {
                        Text(thread.title).font(.subheadline.weight(.semibold)).foregroundStyle(Theme.ink)
                            .frame(maxWidth: .infinity, alignment: .leading)
                        if let at = thread.result?.at {
                            Text(at.appFormatted(date: .omitted, time: .shortened)).font(.caption).foregroundStyle(isOpen ? Theme.mutedOnFill : Theme.muted).fixedSize()
                        }
                    }
                    Text(thread.result?.text ?? "")
                        .font(.subheadline)
                        .foregroundStyle(Theme.ink)
                        .lineLimit(textSize.isAccessibilitySize ? nil : 2)
                    Text(thread.resultFoot).font(.footnote).foregroundStyle(isOpen ? Theme.mutedOnFill : Theme.muted)
                }
                .multilineTextAlignment(.leading)
            }
            .padding(14)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(isOpen ? Theme.line : Theme.card, in: RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous))
            .overlay(RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous).strokeBorder(Theme.line))
            .contentShape(RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous))
        }
        .buttonStyle(UndimmedButtonStyle())
        .accessibilityHint("Opens the result")
        .accessibilityAddTraits(isOpen ? .isSelected : [])
    }
}
