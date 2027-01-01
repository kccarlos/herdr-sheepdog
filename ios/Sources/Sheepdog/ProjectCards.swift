import SheepdogKit
import SwiftUI

// The cards of a project: one question at a time, and the reason why it does not go on. A permission is
// the approval card of an agent (`ApprovalCardView`), with these in its header.

private struct AnswersWaitKey: EnvironmentKey {
    static let defaultValue = false
}

extension EnvironmentValues {
    /// The card has just come: its answers take no touch yet (`StandsStill`).
    var answersWait: Bool {
        get { self[AnswersWaitKey.self] }
        set { self[AnswersWaitKey.self] = newValue }
    }
}

/// A card that has just come takes no touch until it has stood still for 500 ms: it can rise where
/// another one was, under a thumb that is on its way.
struct StandsStill: ViewModifier {
    let id: String
    @State private var stood: String?

    func body(content: Content) -> some View {
        content
            .environment(\.answersWait, stood != id)
            .task(id: id) {
                try? await Task.sleep(for: .milliseconds(500))
                if !Task.isCancelled { stood = id }
            }
    }
}

/// The first line of a card: who asks, and how long ago, or "1 of 2".
struct ProjectCardHeader: View {
    let name: String
    /// Beside the name: "2 working".
    var detail: String?
    var meta: String?
    /// The name opens the thread or the project.
    var open: (() -> Void)?
    /// What VoiceOver calls that.
    var openLabel: String?
    /// The meta shows the next question.
    var next: (() -> Void)?

    var body: some View {
        ViewThatFits(in: .horizontal) {
            HStack(spacing: 8) { who; Spacer(minLength: 8); trailing }
            VStack(alignment: .leading, spacing: 0) { who; trailing }
        }
        .font(.footnote)
        // The rows are 44 high for a finger; what is drawn is not.
        .padding(.vertical, -10)
    }

    @ViewBuilder private var who: some View {
        if let open {
            Button(action: open) { whoLabel(chevron: true) }
                .buttonStyle(UndimmedButtonStyle())
                .accessibilityLabel(openLabel ?? "Open \(name)")
                .accessibilityValue(["Needs you", detail].compactMap { $0 }.joined(separator: ", "))
                .accessibilityIdentifier("project.ask.open")
        } else {
            whoLabel(chevron: false)
                .accessibilityElement(children: .ignore)
                .accessibilityLabel("Needs you. \(name)")
                .accessibilityAddTraits(.isHeader)
        }
    }

    private func whoLabel(chevron: Bool) -> some View {
        HStack(spacing: 8) {
            ProjectSignView(sign: .needsYou)
            (Text(name).fontWeight(.semibold).foregroundStyle(Theme.ink)
                + Text(detail.map { " · \($0)" } ?? "").foregroundStyle(Theme.muted))
                .multilineTextAlignment(.leading)
            if chevron { Image(systemName: "chevron.right").font(.caption2.weight(.semibold)).foregroundStyle(Theme.ink) }
        }
        .frame(minHeight: 44)
        .contentShape(Rectangle())
    }

    @ViewBuilder private var trailing: some View {
        if let meta {
            if let next {
                Button(action: next) {
                    HStack(spacing: 4) {
                        Text(meta).fontWeight(.medium).monospacedDigit()
                        Image(systemName: "chevron.right").font(.caption2.weight(.semibold))
                    }
                    .foregroundStyle(Theme.primaryText)
                    .frame(minWidth: 44, minHeight: 44, alignment: .trailing)
                    .contentShape(Rectangle())
                }
                .buttonStyle(UndimmedButtonStyle())
                .accessibilityLabel("Show the next question")
                .accessibilityValue(meta)
                .accessibilityIdentifier("project.ask.next")
            } else {
                Text(meta).foregroundStyle(Theme.muted).monospacedDigit().frame(minHeight: 44)
            }
        }
    }
}

/// How an answer to a decision goes.
struct ProjectAnswering: Equatable {
    var n: Int64
    /// Nil for words, and for Dismiss.
    var option: Int?
    /// It takes longer than a second: the card says so.
    var isSlow = false
}

/// A question of the lead, with the answers it offers.
struct ProjectDecisionCard: View {
    let decision: ProjectDecision
    /// "The lead asks you", or the project's name in a list.
    var name = "The lead asks you"
    var detail: String?
    /// "1 of 2"; else how long it has waited.
    var meta: String?
    var answering: ProjectAnswering?
    /// Why the computer did not take the last answer.
    var error: String?
    /// With more answers than this, one button opens them all.
    var most: Int?
    /// Buttons at the end of the header's line (a decision over a call).
    var accessory: AnyView?
    var open: (() -> Void)?
    var next: (() -> Void)?
    /// Say something else.
    var writeOwn: (() -> Void)?
    var dismiss: (() -> Void)?
    let choose: (Int) -> Void
    @Environment(\.answersWait) private var answersWait
    @Environment(\.callCard) private var call

    private var mine: ProjectAnswering? { answering?.n == decision.n ? answering : nil }
    private var isShort: Bool { most.map { decision.options.count > $0 } ?? false }

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            // Read again twice a minute, so that "4 min" keeps up by itself.
            HStack(spacing: 4) {
                TimelineView(.periodic(from: .now, by: 30)) { context in
                    ProjectCardHeader(name: name, detail: detail, meta: meta ?? decision.at.map { Agent.duration(context.date.timeIntervalSince($0)) },
                                      open: open, next: next)
                }
                if let accessory { accessory }
            }
            VStack(alignment: .leading, spacing: 4) {
                Text(decision.text)
                    .font(.body.weight(.semibold))
                    .foregroundStyle(Theme.ink)
                    .fixedSize(horizontal: false, vertical: true)
                    .accessibilityIdentifier("project.decision.text")
                if let reason = decision.reason?.trimmedOrNil {
                    Text(reason)
                        .font(.subheadline)
                        .foregroundStyle(Theme.ink)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
            // In a voice call: an answer said aloud does not settle it.
            if let line = call?.line(for: .project, elsewhere: false) {
                Text(line)
                    .font(.subheadline)
                    .foregroundStyle(Theme.ink)
                    .fixedSize(horizontal: false, vertical: true)
                    .accessibilityIdentifier("project.decision.callLine")
            }
            if let error {
                Text("Not taken. \(error)")
                    .font(.subheadline)
                    .foregroundStyle(Theme.danger)
                    .fixedSize(horizontal: false, vertical: true)
                    .accessibilityIdentifier("project.decision.error")
            }
            answers
            if writeOwn != nil || dismiss != nil { ways }
        }
        .modifier(ProjectCardFrame(needsYou: true))
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("project.decision.\(decision.n)")
    }

    @ViewBuilder private var answers: some View {
        if isShort, let open {
            Button("See \(decision.options.count) answers", action: open)
                .buttonStyle(ProjectPillStyle())
                .accessibilityIdentifier("project.decision.\(decision.n).see")
        } else if !decision.options.isEmpty {
            VStack(spacing: 8) {
                ForEach(Array(decision.options.enumerated()), id: \.offset) { index, option in
                    let isChosen = mine?.option == index
                    Button { choose(index) } label: {
                        Text(isChosen && mine?.isSlow == true ? "Sending…" : option).fixedSize(horizontal: false, vertical: true)
                    }
                    .buttonStyle(ProjectPillStyle(isChosen: isChosen))
                    .disabled(mine != nil || answersWait)
                    .accessibilityValue(isChosen ? "Sending" : "")
                    .accessibilityIdentifier("project.decision.\(decision.n).option.\(index)")
                }
            }
        }
    }

    private var ways: some View {
        HStack {
            if let writeOwn {
                ProjectTextButton(call == nil ? "Say something else" : "Write something else", action: writeOwn).accessibilityIdentifier("project.decision.\(decision.n).else")
            }
            Spacer(minLength: 12)
            if let dismiss {
                ProjectTextButton("Dismiss", color: Theme.muted, action: dismiss).accessibilityIdentifier("project.decision.\(decision.n).dismiss")
            }
        }
        .padding(.bottom, -8)
        .disabled(mine != nil || answersWait)
    }
}

/// What the words in the field answer, over the field.
struct ProjectAnswerBar: View {
    let question: String
    let error: String?
    let close: () -> Void

    var body: some View {
        HStack(alignment: .top, spacing: 8) {
            VStack(alignment: .leading, spacing: 4) {
                HStack(spacing: 8) {
                    ProjectSignView(sign: .needsYou)
                    Text("Your answer to").font(.footnote.weight(.semibold)).foregroundStyle(Theme.ink)
                }
                Text(question).font(.subheadline).foregroundStyle(Theme.ink).lineLimit(3)
                if let error { Text("Not taken. \(error)").font(.footnote).foregroundStyle(Theme.danger) }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .accessibilityElement(children: .combine)
            Button(action: close) {
                Image(systemName: "xmark")
                    .font(.footnote.weight(.semibold))
                    .foregroundStyle(Theme.ink)
                    .frame(width: 44, height: 44)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .padding(.top, -12)
            .padding(.trailing, -10)
            .accessibilityLabel("Back to the answers")
            .accessibilityIdentifier("project.answer.back")
        }
        .modifier(ProjectCardFrame(needsYou: true))
    }
}

/// Why the project does not go on: what happened, what is kept, and the one button. Grey, because nothing
/// is lost.
struct ProjectNoticeCard: View {
    let notice: ProjectNotice
    /// On its way, or why it did not work.
    var busy = false
    var error: String?
    let act: (ProjectNotice.Action) -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack(alignment: .firstTextBaseline, spacing: 10) {
                ProjectSignView(sign: notice.sign).alignmentGuide(.firstTextBaseline) { $0[.bottom] - 3 }
                VStack(alignment: .leading, spacing: 2) {
                    Text(notice.title).font(.body.weight(.semibold)).foregroundStyle(Theme.ink)
                    Text(notice.text).font(.subheadline).foregroundStyle(Theme.ink)
                    if let error { Text(error).font(.subheadline).foregroundStyle(Theme.danger).accessibilityIdentifier("project.notice.error") }
                }
                .fixedSize(horizontal: false, vertical: true)
            }
            .accessibilityElement(children: .combine)
            .accessibilityIdentifier("project.stopResult")
            ForEach(Array(notice.actions.enumerated()), id: \.offset) { index, action in
                if index == 0 {
                    Button { act(action) } label: {
                        if case .terminal = action { Label(action.title, systemImage: "apple.terminal") } else { Text(action.title) }
                    }
                    .buttonStyle(ProjectPillStyle())
                    .accessibilityIdentifier(Self.identifier(action))
                } else {
                    ProjectTextButton(action.title) { act(action) }
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, -6)
                        .accessibilityIdentifier(Self.identifier(action))
                }
            }
            .disabled(busy)
            .opacity(busy ? 0.45 : 1)
        }
        .modifier(ProjectCardFrame(needsYou: false))
        .accessibilityElement(children: .contain)
    }

    private static func identifier(_ action: ProjectNotice.Action) -> String {
        switch action {
        case .goOn: "project.continue"
        case .reopen: "project.reopen"
        case .fresh: "project.fresh"
        case .unarchive: "project.unarchive"
        case .terminal: "project.notice.terminal"
        }
    }
}

/// The frame both kinds share. Orange only ever means that something needs you.
struct ProjectCardFrame: ViewModifier {
    let needsYou: Bool

    func body(content: Content) -> some View {
        let shape = RoundedRectangle(cornerRadius: Theme.Radius.large, style: .continuous)
        content
            .padding(14)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(shape.fill(Theme.card).shadow(color: .black.opacity(0.1), radius: 10, y: 5))
            .overlay(shape.strokeBorder(needsYou ? Theme.blocked : Theme.line, lineWidth: needsYou ? 1.5 : 1))
    }
}
