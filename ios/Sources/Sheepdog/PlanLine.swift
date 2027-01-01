import SheepdogKit
import SwiftUI

/// The agent's own plan, the steps it wrote down for itself
/// (dev/reference/ws-contract.md "An agent's plan"): one quiet line on its card, and one under the
/// title of its page that opens the steps. It is only read. Not the documents of `PlanSheet`.

/// What the line under the title follows.
struct AgentPlanSource {
    let paneID: String
    let state: Agent.State
    let stateSince: Date?
    /// The step it is at, while it works.
    let plan: AgentPlan?
    let read: @MainActor () async -> AgentPlanFull?

    fileprivate var rests: Bool { state == .done || state == .idle }
}

/// The line over the conversation, and the steps over its text, so that the place the reader was at
/// does not move. Without a plan the conversation stands alone.
struct PlanLine: ViewModifier {
    let source: AgentPlanSource?

    @State private var full: AgentPlanFull?
    @State private var open = false
    @State private var height: CGFloat = 0
    @State private var stepsHeight: CGFloat = 0
    @Environment(\.dynamicTypeSize) private var textSize
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    /// Every change of it is a reason to read the steps again.
    private struct Moment: Equatable {
        var paneID: String
        var state: Agent.State
        var since: Date?
        var plan: AgentPlan?
        var open: Bool
    }

    private var moment: Moment? {
        source.map { Moment(paneID: $0.paneID, state: $0.state, since: $0.stateSince, plan: $0.plan, open: open && $0.plan != nil) }
    }

    private var shown: AgentPlanLine? {
        guard let source else { return nil }
        return AgentPlanLine(plan: source.plan, full: source.rests ? full : nil)
    }

    private var showsSteps: Bool { open && shown != nil && full?.steps.isEmpty == false }

    func body(content: Content) -> some View {
        VStack(spacing: 0) {
            if let shown { line(shown) }
            ZStack(alignment: .top) {
                content.accessibilityHidden(showsSteps)
                if showsSteps, let full { steps(full) }
            }
            .onGeometryChange(for: CGFloat.self) { $0.size.height } action: { height = $0 }
        }
        .onChange(of: source?.paneID) {
            full = nil
            open = false
        }
        .task(id: moment) {
            guard let source else { return }
            // A working agent says its step itself: the list is read when it is looked at.
            guard source.rests || source.plan != nil && open else {
                if source.plan == nil { full = nil }
                return
            }
            var got = await source.read()
            if got == nil {
                // A lost request is made once more.
                try? await Task.sleep(for: .seconds(3))
                guard !Task.isCancelled else { return }
                got = await source.read()
            }
            guard !Task.isCancelled else { return }
            full = got
        }
    }

    private func line(_ shown: AgentPlanLine) -> some View {
        Button { show(!open) } label: {
            HStack(spacing: 10) {
                ProjectSignView(sign: shown.isStopped ? .stopped : .working(0))
                Text(shown.words)
                    .font(.subheadline)
                    .foregroundStyle(shown.isStopped ? Theme.muted : Theme.ink)
                    .lineLimit(textSize.isAccessibilitySize ? 4 : 1)
                    .multilineTextAlignment(.leading)
                Spacer(minLength: 8)
                Image(systemName: "chevron.down")
                    .font(.footnote.weight(.semibold))
                    .foregroundStyle(Theme.muted)
                    .rotationEffect(.degrees(open ? 180 : 0))
            }
            .padding(.horizontal, 16)
            .padding(.vertical, 4)
            .frame(maxWidth: .infinity, minHeight: 44)
            .contentShape(Rectangle())
        }
        .buttonStyle(UndimmedButtonStyle())
        .overlay(alignment: .bottom) { Rectangle().fill(Theme.line).frame(height: 1) }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(shown.spoken)
        .accessibilityValue(open ? "Open" : "Closed")
        .accessibilityAddTraits(.isButton)
        .accessibilityAction { show(!open) }
        .accessibilityIdentifier("agentPlan.line")
    }

    private func show(_ next: Bool) {
        withAnimation(reduceMotion ? nil : Theme.ease) { open = next }
    }

    private func steps(_ full: AgentPlanFull) -> some View {
        ZStack(alignment: .top) {
            Color.black.opacity(0.001)
                .contentShape(Rectangle())
                .onTapGesture { show(false) }
                .accessibilityHidden(true)
            ScrollViewReader { proxy in
                ScrollView {
                    VStack(alignment: .leading, spacing: 0) {
                        ForEach(Array(full.steps.enumerated()), id: \.offset) { index, step in
                            row(step).id(index)
                        }
                    }
                    .padding(.horizontal, 16)
                    .padding(.vertical, 4)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .onGeometryChange(for: CGFloat.self) { $0.size.height.rounded(.up) } action: { stepsHeight = $0 }
                }
                .scrollBounceBehavior(.basedOnSize)
                .frame(height: min(max(stepsHeight, 44), max(120, height * 0.6)))
                .background(Theme.surface.shadow(.drop(color: .black.opacity(0.14), radius: 12, y: 6)))
                // Once the steps have their height: before, there is nothing to scroll.
                .onChange(of: stepsHeight, initial: true) {
                    if stepsHeight > height * 0.6, let present = full.present { proxy.scrollTo(present, anchor: .center) }
                }
            }
            .accessibilityElement(children: .contain)
            .accessibilityIdentifier("agentPlan.steps")
        }
    }

    private func row(_ step: AgentPlanFull.Step) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: 11) {
            Group {
                switch step.state {
                case .done: Image(systemName: "checkmark").font(.footnote.weight(.bold)).foregroundStyle(Theme.done).frame(minWidth: 18)
                case .now: ProjectSignView(sign: .working(0)).alignmentGuide(.firstTextBaseline) { $0[.bottom] - 3 }
                case .open: ProjectSignView(sign: .idle).alignmentGuide(.firstTextBaseline) { $0[.bottom] - 3 }
                }
            }
            .accessibilityHidden(true)
            Text(step.text)
                .font(.subheadline.weight(step.state == .now ? .bold : .regular))
                .foregroundStyle(step.state == .done ? Theme.muted : Theme.ink)
                .fixedSize(horizontal: false, vertical: true)
        }
        .padding(.vertical, 8)
        .accessibilityElement(children: .combine)
        .accessibilityValue(step.state == .done ? "Done" : step.state == .now ? "Now" : "Not started")
    }
}

/// The third line of a working agent's card. Said by the card's VoiceOver label.
struct PlanCardLine: View {
    let plan: AgentPlan
    @Environment(\.dynamicTypeSize) private var textSize

    var body: some View {
        Text(plan.line)
            .font(.footnote)
            .foregroundStyle(Theme.muted)
            .lineLimit(textSize.isAccessibilitySize ? 3 : 1)
            .multilineTextAlignment(.leading)
            .padding(.leading, 15)
    }
}

extension SessionViewModel {
    /// What the line on `agent`'s page follows; `computer` is another computer's id, nil for the
    /// current one. Nil for a session without a terminal of its own.
    func agentPlanSource(_ agent: Agent, computer id: String?) -> AgentPlanSource? {
        guard !agent.isViewOnly, demo == nil else { return nil }
        let pane = agent.paneID
        return AgentPlanSource(paneID: pane, state: agent.state, stateSince: agent.stateSince, plan: agent.shownPlan) { [weak self] in
            guard let self, await self.agentPlansOffered(on: id) else { return nil }
            let computer = id.map { self.fleet.model($0) } ?? self.fleet.current
            return try? await computer?.request(as: DaemonClient.self) { try await $0.agentPlan(paneID: pane) }
        }
    }

    private func agentPlansOffered(on id: String?) async -> Bool {
        guard let id, id != currentComputerID else {
            return DaemonFeatureSupport.has(AgentPlan.feature, handshake: linkModel.handshake,
                                            helloFeatures: linkModel.hello?.features,
                                            remembered: fleet.current?.features)
        }
        _ = await chatOffered(on: id) // asks that computer once what it has
        guard let other = session(id) else { return false }
        return (other.hello?.features ?? other.features ?? []).contains(AgentPlan.feature)
    }
}
