import SheepdogKit
import SwiftUI

struct FactoryTaskView: View {
    let task: FactoryTask
    let head: FactoryProjectHead
    /// Answers the task's question.
    let computer: ComputerModel?
    @ScaledMetric(relativeTo: .body) private var iconSize: CGFloat = 22
    private var isOffline: Bool { if case .offline = computer?.reachability { true } else { false } }

    var body: some View {
        let detail = FactoryTaskDetail(task: task, in: head)
        let asks = computer?.questions.filter { $0.factory?.project == head.id && $0.factory?.task == task.ref } ?? []
        ScrollView {
            VStack(alignment: .leading, spacing: 8) {
                FactoryPageHeader(state: detail.word, tone: isOffline ? .quiet : detail.tone, place: head.name, title: task.title)
                if let computer, !asks.isEmpty {
                    AgentSectionHeader(group: .needsYou)
                    FactoryAskCards(asks: asks, computer: computer)
                }
                card("Steps") {
                    if detail.steps.isEmpty { Text("No steps recorded yet.").font(.subheadline).foregroundStyle(Theme.muted) }
                    VStack(alignment: .leading, spacing: 0) {
                        ForEach(detail.steps) { step($0, run: detail, isLast: $0.id == detail.steps.count - 1) }
                    }
                    detail.roundsLine.map { Text($0).font(.footnote).foregroundStyle(Theme.muted).padding(.top, 6) }
                }
                if let last = detail.lastDecision {
                    card("Last decision") {
                        let about = Text([last.actorLabel, last.at?.factoryDayAndTime].compactMap { $0 }.joined(separator: " · ")).font(.footnote).foregroundStyle(Theme.muted)
                        let decision = Text(last.decision.capitalizedFirst).font(.body.weight(.semibold))
                        ViewThatFits(in: .horizontal) {
                            HStack(alignment: .firstTextBaseline, spacing: 8) { decision; Spacer(minLength: 0); about }
                            VStack(alignment: .leading, spacing: 2) { decision; about }
                        }
                        last.why.map { Text($0.capitalizedFirst).font(.subheadline) }
                    }.accessibilityElement(children: .contain).accessibilityIdentifier("factoryTask.lastDecision")
                }
                if detail.brief != nil || detail.afterLine != nil {
                    card("Brief") {
                        detail.brief.map { Text($0).font(.subheadline).textSelection(.enabled) }
                        detail.afterLine.map { Text($0).font(.footnote).foregroundStyle(Theme.muted) }
                    }.accessibilityElement(children: .contain).accessibilityIdentifier("factoryTask.brief")
                }
            }
            .frame(maxWidth: 660, alignment: .leading).padding(16).accessibilityElement(children: .contain).accessibilityIdentifier("factoryTask.view").frame(maxWidth: .infinity)
        }
        .background(Theme.surface).navigationTitle(task.ref).navigationBarTitleDisplayMode(.inline)
    }

    /// One stop of the rail: its icon with the line to the next, its name, and for the current one what happens and who has it.
    private func step(_ step: FactoryTaskDetail.Step, run detail: FactoryTaskDetail, isLast: Bool) -> some View {
        let isNow = step.state == "now", isMine = step.mark == .now(.needsYou), isQuiet = step.mark == .toCome || step.mark == .skipped
        // Offline a time would go on counting.
        let showsRun = isNow && !isOffline
        return HStack(alignment: .top, spacing: 12) {
            VStack(spacing: 0) {
                FactoryStepIcon(mark: step.mark, size: iconSize, offline: isOffline)
                if !isLast { Rectangle().fill(step.mark == .done && !isOffline ? Theme.done : Theme.line).frame(width: 2).frame(maxHeight: .infinity) }
            }
            VStack(alignment: .leading, spacing: 3) {
                Text(step.name.capitalizedFirst).font(.body.weight(isNow ? .bold : .regular)).foregroundStyle(isQuiet ? Theme.muted : Theme.ink)
                step.text.map {
                    Text($0.capitalizedFirst).font(.subheadline.weight(isMine ? .semibold : .regular))
                        .foregroundStyle(isMine ? Theme.blockedText : step.mark == .skipped ? Theme.muted : Theme.ink)
                }
                if showsRun, let run = detail.runLine {
                    Text(run).font(.footnote).foregroundStyle(Theme.muted)
                }
            }
            .padding(.bottom, isLast ? 0 : 14)
        }
        .fixedSize(horizontal: false, vertical: true)
        .accessibilityElement(children: .combine)
        .accessibilityLabel([step.accessibilityLabel, showsRun ? detail.runAccessibilityLabel : nil].compactMap { $0 }.joined(separator: ". "))
        .accessibilityIdentifier("factoryTask.step.\(step.id)")
    }

    @ViewBuilder private func card<Content: View>(_ heading: String, @ViewBuilder content: () -> Content) -> some View {
        AgentSectionHeader(group: .working, title: heading)
        VStack(alignment: .leading, spacing: 6, content: content)
            .padding(14).frame(maxWidth: .infinity, alignment: .leading).background(Theme.card, in: .rect(cornerRadius: Theme.Radius.card)).overlay(RoundedRectangle(cornerRadius: Theme.Radius.card).strokeBorder(Theme.line))
    }
}

struct FactoryCommandCopyRow: View {
    let command: String
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @State private var copied = false

    var body: some View {
        let layout = dynamicTypeSize.isAccessibilitySize
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: 8))
            : AnyLayout(HStackLayout(spacing: 8))
        layout {
            Text(command).font(.footnote.monospaced()).textSelection(.enabled)
                .fixedSize(horizontal: false, vertical: true)
                .padding(.horizontal, 8).padding(.vertical, 6)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(Theme.fill, in: .rect(cornerRadius: Theme.Radius.small))
            Button(copied ? "Copied" : "Copy") {
                UIPasteboard.general.string = command
                copied = true
                AccessibilityNotification.Announcement("Copied").post()
                Task {
                    try? await Task.sleep(for: .seconds(2))
                    copied = false
                }
            }
            .buttonStyle(.bordered).tint(Theme.ink).frame(minHeight: 44)
            .accessibilityLabel(copied ? "Copied \(command)" : "Copy the command \(command)")
            .accessibilityIdentifier("factoryProject.check.copy")
        }
    }
}

struct FactoryStartCheckRow: View {
    let check: FactoryStartCheck
    let computerName: String?
    var framed = true

    var body: some View {
        let mark: (String, Color) = check.status == "ok" ? ("checkmark", Theme.done) : check.status == "warn" ? ("exclamationmark.triangle", Theme.primaryText) : check.status == "fail" ? ("xmark", Theme.danger) : ("minus", Theme.muted)
        VStack(alignment: .leading, spacing: 5) {
            OptionFlow(spacing: 6) {
                HStack(spacing: 3) {
                    Image(systemName: mark.0).accessibilityHidden(true)
                    Text(check.statusWord)
                }
                .fontWeight(.semibold).foregroundStyle(mark.1)
                Text(check.name).fontWeight(.semibold)
            }
            .accessibilityElement(children: .combine)
            if let detail = check.detail?.trimmedOrNil { Text(detail).foregroundStyle(Theme.muted) }
            if check.status != "ok", let fix = check.fix?.trimmedOrNil {
                FactoryFixView(fix: fix, computerName: computerName)
            }
        }
        .font(.footnote).padding(framed ? 10 : 0).frame(maxWidth: .infinity, alignment: .leading)
        .background(framed ? Theme.card : .clear, in: .rect(cornerRadius: 10))
        .overlay(RoundedRectangle(cornerRadius: 10).strokeBorder(framed ? Theme.line : .clear))
    }
}

struct FactoryGoalSheet: View {
    let head: FactoryProjectHead
    let computer: ComputerModel
    let onGone: () -> Void
    @Environment(\.dismiss) private var dismiss
    @State private var draft: String
    @State private var errorMessage: String?
    @State private var checks: [FactoryStartCheck] = []
    @State private var submitting = false

    init(head: FactoryProjectHead, computer: ComputerModel, onGone: @escaping () -> Void) {
        self.head = head
        self.computer = computer
        self.onGone = onGone
        _draft = State(initialValue: head.state == .running && head.goalUndelivered ? head.goal : "")
    }

    private var form: FactoryGoalForm { FactoryGoalForm(state: head.state, hasFolder: head.folder?.trimmedOrNil != nil, draft: draft) }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 10) {
                Text(form.title).font(.title3.weight(.bold)).accessibilityAddTraits(.isHeader)
                Text(form.fieldLabel).font(.subheadline.weight(.semibold)).foregroundStyle(Theme.muted).accessibilityHidden(true)
                TextField("", text: Binding(get: { draft }, set: { draft = $0; errorMessage = nil; checks = [] }), axis: .vertical)
                    .font(.body).lineLimit(2...5).padding(10).background(Theme.card, in: .rect(cornerRadius: 12)).overlay(RoundedRectangle(cornerRadius: 12).strokeBorder(Theme.line))
                    .accessibilityLabel(form.fieldLabel).accessibilityIdentifier("factoryProject.goal.field")
                if let errorMessage {
                    Text(errorMessage).font(.footnote.weight(.semibold)).foregroundStyle(Theme.danger).fixedSize(horizontal: false, vertical: true).accessibilityIdentifier("factoryProject.goal.error")
                }
                ForEach(checks.indices, id: \.self) { FactoryStartCheckRow(check: checks[$0], computerName: computer.name) }
                Text(form.hint).font(.footnote).foregroundStyle(Theme.muted)
                Text(form.quotaHint).font(.footnote).foregroundStyle(Theme.muted)
                Button(submitting ? "Starting…" : form.submitLabel, action: submit).buttonStyle(PillButtonStyle(prominent: true)).disabled(!form.canSubmit || submitting).accessibilityIdentifier("factoryProject.goal.submit")
                Button(form.cancelLabel) { dismiss() }.font(.body).foregroundStyle(Theme.primaryText).frame(maxWidth: .infinity, minHeight: 44).accessibilityIdentifier("factoryProject.goal.cancel")
            }.padding(16)
        }
        .scrollDismissesKeyboard(.interactively)
        .background(Theme.surface).accessibilityElement(children: .contain).accessibilityIdentifier("factoryProject.goalSheet")
        .onChange(of: errorMessage) { if let errorMessage { AccessibilityNotification.Announcement(errorMessage).post() } }
    }

    private func submit() {
        guard let folder = head.folder?.trimmedOrNil, let goal = draft.trimmedOrNil, form.canSubmit, !submitting else { return }
        let state = head.state
        errorMessage = nil; checks = []; submitting = true
        Task {
            defer { submitting = false }
            do {
                try await computer.actions.run("goal:\(head.id)", .init(timeout: 60, keyed: true), as: DaemonClient.self) { try await $0.startFactory(folder: folder, goal: goal) }
                await computer.refresh(); dismiss()
            } catch where FactoryProjectBoard.isProjectGone(error) { dismiss(); onGone() } catch {
                checks = (error as? FactoryStartChecksError)?.results ?? []
                errorMessage = FactoryGoalForm.errorMessage(error, state: state, computerName: computer.name, linkUsable: computer.link.isUsable)
            }
        }
    }
}
