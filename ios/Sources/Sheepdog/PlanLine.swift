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
/// does not move. What the agent still has running shares the line, and has a list of its own
/// (`BackgroundWorkList`). Without either the conversation stands alone.
struct PlanLine: ViewModifier {
    let source: AgentPlanSource?
    var work: BackgroundWorkSource?

    @State private var full: AgentPlanFull?
    @State private var open = false
    @State private var height: CGFloat = 0
    @State private var barHeight: CGFloat = 0
    private enum Part { case plan, work }
    @AccessibilityFocusState private var focus: Part?
    @State private var stepsHeight: CGFloat = 0
    @Environment(\.dynamicTypeSize) private var textSize
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Environment(\.scenePhase) private var scenePhase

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
            bar
                .fixedSize(horizontal: false, vertical: true)
                .opacity(barScrolls ? 0 : 1)
                .accessibilityHidden(barScrolls)
                .onGeometryChange(for: CGFloat.self) { $0.size.height } action: { barHeight = $0 }
            ZStack(alignment: .top) {
                content.accessibilityHidden(showsSteps || showsWork)
                if !barScrolls { lists }
            }
            .onGeometryChange(for: CGFloat.self) { $0.size.height } action: { height = $0 }
        }
        .overlay(alignment: .top) { if barScrolls { lists } }
        .animation(Theme.ease(reduceMotion: reduceMotion), value: work?.part != nil)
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
        .task(id: work?.moment(isActive: scenePhase == .active)) {
            guard let work, work.moment(isActive: scenePhase == .active).isRead else { return }
            await work.work.follow { await work.read(nil) }
        }
        // It can also be opened from the ⋯ menu.
        .onChange(of: showsWork) { if showsWork { open = false } }
        .onChange(of: work?.paneID) { work?.work.close() }
        .onChange(of: work?.firstSeen) { work?.work.close() }
        .onDisappear { work?.work.close() }
        .sheet(item: Binding(get: { work?.work.entry }, set: { work?.work.entry = $0 })) { entry in
            if let work { BackgroundEntryPage(id: entry.id, source: work).presentationSizing(.form) }
        }
    }

    // MARK: - The bar

    private var showsWork: Bool { work?.work.isOpen == true }

    /// Its words alone take half of the screen at the largest text: over an open list they scroll away with it.
    private var barScrolls: Bool { textSize.isAccessibilitySize && (showsSteps || showsWork) }

    @ViewBuilder private var lists: some View {
        if showsSteps, let full { steps(full) }
        if showsWork, let work {
            BackgroundWorkList(source: work, limit: listLimit, close: { showWork(false) }) { if barScrolls { bar } }
        }
    }

    /// With the bar in it a list has all the room but a little of the chat, where a tap closes it.
    private var listLimit: CGFloat { max(120, barScrolls ? barHeight + height - 44 : height * 0.6) }

    /// One line, as high as the plan alone. Where the words of both do not fit they stand below each other.
    @ViewBuilder private var bar: some View {
        let part = work?.part
        if let shown, let part {
            if textSize.isAccessibilitySize {
                both(shown, part)
            } else {
                ViewThatFits(in: .horizontal) {
                    HStack(spacing: 0) {
                        line(shown)
                        workButton(part, isShort: true).transition(.opacity)
                    }
                    both(shown, part)
                }
            }
        } else if let shown {
            line(shown)
        } else if let part {
            workButton(part, isShort: false)
                .transition(reduceMotion ? .opacity : .move(edge: .top).combined(with: .opacity))
        }
    }

    private func both(_ shown: AgentPlanLine, _ part: BackgroundWorkSource.Part) -> some View {
        VStack(spacing: 0) {
            line(shown, lines: 3)
            workButton(part, isShort: false)
        }
    }

    /// `isShort`: beside the plan, after a thin line.
    private func workButton(_ part: BackgroundWorkSource.Part, isShort: Bool) -> some View {
        let lines = textSize.isAccessibilitySize ? nil : 3
        return Button { showWork(!showsWork) } label: {
            HStack(spacing: isShort ? 6 : 10) {
                if !isShort { ProjectSignView(sign: part.sign) }
                Text(isShort ? part.short : part.words)
                    .font(.subheadline)
                    .foregroundStyle(Theme.ink)
                    .lineLimit(isShort ? 1 : lines)
                    .multilineTextAlignment(.leading)
                    .contentTransition(.opacity)
                if !isShort { Spacer(minLength: 8) }
                chevron(showsWork)
            }
            .padding(.leading, isShort ? 13 : 16)
            .padding(.trailing, 16)
            .padding(.vertical, 4)
            .frame(maxWidth: isShort ? nil : .infinity, minHeight: 44)
            .contentShape(Rectangle())
        }
        .buttonStyle(UndimmedButtonStyle())
        .overlay(alignment: .leading) { if isShort { Rectangle().fill(Theme.line).frame(width: 1, height: 20) } }
        .overlay(alignment: .bottom) { Rectangle().fill(Theme.line).frame(height: 1) }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(part.spoken)
        .accessibilityValue(showsWork ? "Open" : "Closed")
        .accessibilityAddTraits(.isButton)
        .accessibilityAction { showWork(!showsWork); keepFocus(.work) }
        .accessibilityFocused($focus, equals: .work)
        .accessibilityIdentifier("backgroundWork.line")
    }

    /// The bar over an open list is another one (`barScrolls`).
    private func keepFocus(_ part: Part) {
        guard textSize.isAccessibilitySize else { return }
        Task {
            try? await Task.sleep(for: .milliseconds(300))
            focus = part
        }
    }

    private func chevron(_ isOpen: Bool) -> some View {
        Image(systemName: "chevron.down")
            .font(.footnote.weight(.semibold))
            .foregroundStyle(Theme.muted)
            .rotationEffect(.degrees(isOpen ? 180 : 0))
    }

    private func line(_ shown: AgentPlanLine, lines: Int = 1) -> some View {
        Button { show(!open) } label: {
            HStack(spacing: 10) {
                ProjectSignView(sign: shown.isStopped ? .stopped : .working(0))
                Text(shown.words)
                    .font(.subheadline)
                    .foregroundStyle(shown.isStopped ? Theme.muted : Theme.ink)
                    .lineLimit(textSize.isAccessibilitySize ? nil : lines)
                    .multilineTextAlignment(.leading)
                Spacer(minLength: 8)
                chevron(open)
            }
            .padding(.horizontal, 16)
            .padding(.vertical, lines > 1 ? 7 : 4)
            .frame(maxWidth: .infinity, minHeight: 44)
            .contentShape(Rectangle())
        }
        .buttonStyle(UndimmedButtonStyle())
        .overlay(alignment: .bottom) { Rectangle().fill(Theme.line).frame(height: 1) }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(shown.spoken)
        .accessibilityValue(open ? "Open" : "Closed")
        .accessibilityAddTraits(.isButton)
        .accessibilityAction { show(!open); keepFocus(.plan) }
        .accessibilityFocused($focus, equals: .plan)
        .accessibilityIdentifier("agentPlan.line")
    }

    private func show(_ next: Bool) {
        // One after the other, not both lists at once.
        guard next, let work = work?.work, work.isOpen else {
            withAnimation(reduceMotion ? nil : Theme.ease) { open = next }
            return
        }
        withAnimation(Theme.ease(reduceMotion: reduceMotion)) { work.close() } completion: {
            withAnimation(reduceMotion ? nil : Theme.ease) { open = true }
        }
    }

    private func showWork(_ next: Bool) {
        guard let work = work?.work else { return }
        let ease = Theme.ease(reduceMotion: reduceMotion)
        guard next, showsSteps else {
            withAnimation(ease) { if next { work.open() } else { work.close() } }
            return
        }
        withAnimation(ease) { open = false } completion: {
            withAnimation(ease) { work.open() }
        }
    }

    private func steps(_ full: AgentPlanFull) -> some View {
        ZStack(alignment: .top) {
            Color.black.opacity(0.001)
                .contentShape(Rectangle())
                .onTapGesture { show(false) }
                .accessibilityHidden(true)
            ScrollViewReader { proxy in
                ScrollView {
                    VStack(spacing: 0) {
                        if barScrolls { bar }
                        VStack(alignment: .leading, spacing: 0) {
                            ForEach(Array(full.steps.enumerated()), id: \.offset) { index, step in
                                row(step).id(index)
                            }
                        }
                        .padding(.horizontal, 16)
                        .padding(.vertical, 4)
                        .frame(maxWidth: .infinity, alignment: .leading)
                    }
                    .onGeometryChange(for: CGFloat.self) { $0.size.height.rounded(.up) } action: { stepsHeight = $0 }
                }
                .scrollBounceBehavior(.basedOnSize)
                .frame(height: min(max(stepsHeight, 44), listLimit))
                .background(Theme.surface.shadow(.drop(color: .black.opacity(0.14), radius: 12, y: 6)))
                .overlay(alignment: .bottom) { Rectangle().fill(Theme.line).frame(height: 1) }
                // Once the steps have their height: before, there is nothing to scroll.
                .onChange(of: stepsHeight, initial: true) {
                    if !barScrolls, stepsHeight > listLimit, let present = full.present { proxy.scrollTo(present, anchor: .center) }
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

/// The third line of a card: the step a working agent is at, what runs beside its work, or what failed after
/// it. Said by the card's VoiceOver label.
struct PlanCardLine: View {
    let words: String
    var color = Theme.muted
    @Environment(\.dynamicTypeSize) private var textSize

    var body: some View {
        Text(words)
            .font(.footnote)
            .foregroundStyle(color)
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
