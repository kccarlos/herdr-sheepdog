import SheepdogKit
import SwiftUI

/// One row for each open plan of a computer, above its agents.
struct PlanRows: View {
    let computerID: String
    /// As its list shows them, which can be held still.
    let plans: [AssistantPlan]?
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.sceneID) private var sceneID

    var body: some View {
        ForEach(plans ?? []) { plan in
            Button {
                SceneCoordinator.shared.request(from: sceneID)
                model.presentation.present(.plan(plan.id, computerID: computerID))
            } label: {
                HStack(spacing: 10) {
                    VStack(alignment: .leading, spacing: 4) {
                        Text(verbatim: plan.heading).font(.footnote.weight(.semibold)).foregroundStyle(Theme.blockedText)
                        Text(verbatim: plan.title).font(.body.weight(.semibold)).foregroundStyle(Theme.ink)
                        Text(verbatim: plan.rowNote).font(.footnote).foregroundStyle(Theme.muted)
                    }
                    .multilineTextAlignment(.leading)
                    Spacer(minLength: 0)
                    Image(systemName: "chevron.right").foregroundStyle(Theme.chevron).accessibilityHidden(true)
                }
                .padding(12).frame(maxWidth: .infinity, alignment: .leading)
                .background(Theme.accentSoft, in: .rect(cornerRadius: Theme.Radius.card))
                .overlay(RoundedRectangle(cornerRadius: Theme.Radius.card).strokeBorder(Theme.blocked)).contentShape(.rect)
            }
            .buttonStyle(.plain)
            .accessibilityHint("Opens the whole plan")
            .accessibilityIdentifier("plan.row.\(plan.id)")
        }
    }
}

/// The whole plan as plain text, with Start below it. The rules are in `PlanCard`.
struct PlanSheet: View {
    let planID: String
    let computerID: String
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.dismiss) private var dismiss
    @State private var card: PlanCard?
    @State private var loadError: String?
    @State private var advice: PlanAdvice?
    @State private var checking = false
    @State private var kinds: [SpacesView.Kind]?
    @State private var busy: String?
    /// Kept after no answer came, so that a second press cannot start the plan twice.
    @State private var attempt: (start: PlanStart, key: String)?
    @State private var scroll = ScrollPosition(edge: .top)
    @Environment(\.dynamicTypeSize) private var typeSize

    private var computer: ComputerModel? { model.fleet.model(computerID) }
    private var host: String { computer?.name ?? "your computer" }
    private var item: Presentation { .plan(planID, computerID: computerID) }
    var body: some View {
        NavigationStack {
            Group {
                if let card {
                    ScrollView {
                        VStack(alignment: .leading, spacing: 14) { content(card) }
                            .frame(maxWidth: 660, alignment: .leading).frame(maxWidth: .infinity).padding(16)
                    }
                    .scrollPosition($scroll)
                    .safeAreaInset(edge: .bottom, spacing: 0) { bar(card) }
                } else if let loadError {
                    ContentUnavailableView {
                        Label("The plan did not load", systemImage: "exclamationmark.triangle")
                    } description: { Text(loadError) } actions: {
                        Button("Try again") { Task { await open() } }.accessibilityIdentifier("plan.retry")
                    }
                } else {
                    ProgressView("Loading the plan…").frame(maxWidth: .infinity, maxHeight: .infinity)
                }
            }
            .background(Theme.surface)
            .navigationTitle("Plan").navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .cancellationAction) { Button("Close") { dismiss() } } }
            .interactiveDismissDisabled(card?.isAdding == true)
        }
        .task { await open() }
        // Another device started or declined it, or it expired.
        .onChange(of: computer?.plans.first { $0.id == planID }?.state) { if busy == nil { Task { await open() } } }
        .onChange(of: card?.message) { _, message in
            guard message != nil else { return }
            scroll.scrollTo(edge: .bottom)
            announce(message)
        }
        .onChange(of: card?.plan.isOpen) { old, open in
            guard old == true, open == false else { return }
            scroll.scrollTo(edge: .top)
            announce(card?.status)
        }
        .onChange(of: card?.changes) { old, _ in
            guard old != nil else { return }
            scroll.scrollTo(edge: .top)
            announce(PlanCard.changedText)
        }
    }

    @ViewBuilder
    private func content(_ card: PlanCard) -> some View {
        let plan = card.plan
        if card.changed, plan.isOpen {
            Text(PlanCard.changedText).font(.subheadline.weight(.semibold)).foregroundStyle(Theme.danger)
                .accessibilityIdentifier("plan.changed")
        }
        VStack(alignment: .leading, spacing: 4) {
            Text(verbatim: plan.heading).font(.footnote.weight(.semibold)).foregroundStyle(Theme.blockedText)
            Text(verbatim: [host, plan.createdAt?.appFormatted(date: .abbreviated, time: .shortened)].compactMap { $0 }.joined(separator: " · "))
                .font(.footnote).foregroundStyle(Theme.muted)
            Text(verbatim: plan.folder).font(.footnote.monospaced()).foregroundStyle(Theme.muted)
                .accessibilityLabel("Folder \(plan.folder)")
        }
        Text(card.status).font(.subheadline.weight(.semibold)).accessibilityIdentifier("plan.status")
        // Everything the assistant wrote is inside this frame, and nothing of Sheepdog's is.
        VStack(alignment: .leading, spacing: 14) {
            Text(verbatim: plan.wordsHeading).font(.footnote.weight(.semibold)).foregroundStyle(Theme.muted).accessibilityAddTraits(.isHeader)
            // VoiceOver reads each piece's number after its words, so words that claim
            // the plan ended are still followed by a number.
            Text(verbatim: plan.title).font(.title2.weight(.bold)).accessibilityValue(plan.place(1))
            ForEach(Array(plan.paragraphs.enumerated()), id: \.offset) {
                Text(verbatim: $1).font(.body).accessibilityValue(plan.place($0 + 2))
            }
            if let done = plan.doneWhen, !done.isEmpty {
                let before = plan.paragraphs.count + 2
                Text("Done when").font(.headline).accessibilityValue(plan.place(before))
                ForEach(Array(done.enumerated()), id: \.offset) { index, line in
                    Label { Text(verbatim: line) } icon: { Text(verbatim: "•").accessibilityHidden(true) }
                        .accessibilityValue(plan.place(before + index + 1))
                }
            }
            if let heading = card.filesHeading {
                let before = 2 + plan.paragraphs.count + (plan.doneWhen?.isEmpty == false ? 1 + (plan.doneWhen?.count ?? 0) : 0)
                Text(heading).font(.headline).accessibilityValue(plan.place(before))
                ForEach(Array((plan.files ?? []).enumerated()), id: \.offset) { index, file in
                    Label {
                        VStack(alignment: .leading, spacing: 2) {
                            Text(verbatim: file.line)
                            if let note = file.note { Text(verbatim: note).font(.footnote).foregroundStyle(Theme.muted) }
                        }
                    } icon: { Text(verbatim: "\(index + 1).") }
                        .accessibilityElement(children: .combine).accessibilityValue(plan.place(before + index + 1))
                }
            }
        }
        .padding(14).frame(maxWidth: .infinity, alignment: .leading)
        .clipShape(.rect(cornerRadius: Theme.Radius.card)) // stacked accents in its words draw over nothing outside
        .overlay(RoundedRectangle(cornerRadius: Theme.Radius.card).strokeBorder(Theme.muted))
        .accessibilityElement(children: .contain).accessibilityLabel("The plan's own words")
        PlanFilesSection(card: $card, busy: $busy, computer: computer, reload: load)
        if plan.isOpen { decision(card) }
    }

    /// The buttons, fixed at the bottom of the sheet: whatever arrives late grows above them, so
    /// Start never moves under a finger aimed at Decline.
    private func bar(_ card: PlanCard) -> some View {
        VStack(spacing: 8) {
            if card.plan.isOpen {
                // At the largest text the whole hint would cover the plan: a short line says
                // why Start is off, and the button's accessibility hint says the rest.
                if !typeSize.isAccessibilitySize {
                    hint(card)
                    if !card.isAdding, let note = card.missingNote() { missing(note) }
                } else if card.isAdding {
                    Text("Adding files…").font(.caption).foregroundStyle(Theme.muted)
                } else if card.runner == nil {
                    Text("Pick how to run it first.").font(.caption).foregroundStyle(Theme.muted).accessibilityIdentifier("plan.pick")
                } else if let note = card.missingNote(short: true) {
                    missing(note)
                }
                let row = typeSize.isAccessibilitySize ? AnyLayout(VStackLayout(spacing: 8)) : AnyLayout(HStackLayout(spacing: 12))
                row {
                    Button(busy == "Start" ? "Starting…" : "Start") { start() }
                        .buttonStyle(PillButtonStyle(prominent: true)).disabled(card.start == nil || busy != nil)
                        .accessibilityHint(card.start == nil ? card.startHint : "").accessibilityIdentifier("plan.start")
                    Button("Decline") { act("Decline", .init(timeout: 15)) { [planID] in try await $0.declinePlan(planID) } }
                        .buttonStyle(PillButtonStyle()).disabled(busy != nil).accessibilityIdentifier("plan.decline")
                }
            } else {
                let next = destination(of: card.plan)
                Button(next == nil ? "Done" : "Open") { model.presentation.finish(item, turn: model.presentation.turn, then: next) }
                    .buttonStyle(PillButtonStyle(prominent: true)).accessibilityIdentifier("plan.next")
            }
        }
        .frame(maxWidth: 660).padding(.horizontal, 16).padding(.vertical, 10).frame(maxWidth: .infinity)
        .background(Theme.surface)
        .overlay(alignment: .top) { Divider().overlay(Theme.line) }
    }

    private func hint(_ card: PlanCard) -> some View {
        Text(card.startHint).font(.caption).foregroundStyle(Theme.muted).multilineTextAlignment(.center)
    }

    private func missing(_ note: String) -> some View {
        Text(note).font(.caption).foregroundStyle(Theme.muted).multilineTextAlignment(.center).accessibilityIdentifier("plan.missing")
    }

    @ViewBuilder
    private func decision(_ card: PlanCard) -> some View {
        if let note = card.plan.cloneNote {
            Text(verbatim: note).font(.subheadline.weight(.semibold)).accessibilityIdentifier("plan.clone")
        }
        // Nothing can be picked, so Start is off, until the checks and the agents are here.
        if checking || kinds == nil {
            ProgressView("Checking \(host)…")
        } else {
            choice(card)
        }
    }

    @ViewBuilder
    private func choice(_ card: PlanCard) -> some View {
        if let advice {
            Text(verbatim: advice.recommendation).font(.subheadline)
            if let fix = advice.fix?.trimmedOrNil { FactoryFixView(fix: fix, computerName: host) }
        } else {
            Text("The start checks did not answer. Sheepdog checks again when you press Start.").font(.subheadline)
        }
        VStack(spacing: 0) {
            option("Factory", "Plans tasks, reviews them and merges what passes", .factory, card)
            ForEach(kinds ?? [], id: \.kind) { kind in
                Divider()
                option("One agent: \(kind.name)", "Works alone in the folder", .agent(kind: kind.kind), card)
            }
        }
        .background(Theme.card, in: .rect(cornerRadius: Theme.Radius.card))
        .overlay(RoundedRectangle(cornerRadius: Theme.Radius.card).strokeBorder(Theme.line))
        if kinds?.isEmpty == true {
            Text("The agents on \(host) could not be listed, so only Factory is offered.").font(.footnote).foregroundStyle(Theme.muted)
        }
        if typeSize.isAccessibilitySize, card.runner != nil { hint(card) }
        if let message = card.message {
            Text(message).font(.footnote.weight(.semibold)).foregroundStyle(Theme.danger).accessibilityIdentifier("plan.message")
        }
        ForEach(card.checks.indices, id: \.self) { FactoryStartCheckRow(check: card.checks[$0], computerName: host) }
    }

    private func option(_ title: String, _ detail: String, _ runner: PlanRunner, _ card: PlanCard) -> some View {
        let selected = card.runner == runner
        return Button { self.card?.runner = runner } label: {
            HStack(spacing: 10) {
                Image(systemName: selected ? "largecircle.fill.circle" : "circle")
                    .foregroundStyle(selected ? Theme.primaryText : Theme.muted).accessibilityHidden(true)
                VStack(alignment: .leading, spacing: 2) {
                    Text(title).font(.body).foregroundStyle(Theme.ink)
                    Text(detail).font(.caption).foregroundStyle(Theme.muted)
                }
                .multilineTextAlignment(.leading)
            }
            .padding(12).frame(maxWidth: .infinity, minHeight: 52, alignment: .leading).contentShape(.rect)
        }
        .buttonStyle(.plain).disabled(busy != nil).accessibilityAddTraits(selected ? .isSelected : [])
    }

    /// Reads the plan; the first time it is there, also the checks and the agents.
    private func open() async {
        loadError = nil
        await load()
        guard card?.plan.isOpen == true, kinds == nil, !checking, let computer else { return }
        checking = true
        async let agents: Void = loadKinds(computer)
        let id = planID
        advice = try? await computer.actions.run("plan.check:\(id)", .init(timeout: 45), as: DaemonClient.self) { try await $0.checkPlan(id) }
        checking = false
        await agents
    }

    private func loadKinds(_ computer: ComputerModel) async {
        kinds = (try? await computer.request(as: DaemonClient.self) { try await $0.spaces() })?.kinds ?? []
    }

    /// `removed`: the number of a file that was taken out here.
    private func load(removed: Int? = nil) async {
        let id = planID
        do {
            guard let computer else { throw ComputerFleet.Moved() }
            let fresh = try await computer.request(as: DaemonClient.self) { try await $0.plan(id) }
            if card == nil { card = PlanCard(fresh) } else { card?.show(fresh, removed: removed) }
        } catch {
            loadError = RequestFailure(error, linkUsable: computer?.link.isUsable == true, name: host).message
        }
    }

    private func start() {
        guard let start = card?.start else { return }
        if attempt?.start != start { attempt = (start, UUID().uuidString) }
        act("Start", .init(timeout: start.timeout, keyed: true), key: attempt?.key) { [planID] in try await $0.startPlan(planID, start) }
    }

    private func act(_ action: String, _ kind: ActionRunner.Kind, key: String? = nil,
                     _ send: @escaping @Sendable (DaemonClient) async throws -> AssistantPlan) {
        guard let computer, busy == nil else { return }
        busy = action
        card?.pressed()
        let turn = model.presentation.turn
        Task {
            defer { busy = nil }
            do {
                let plan = try await computer.actions.run("plan.\(action):\(planID)", kind, as: DaemonClient.self, idempotencyKey: key, send)
                card?.show(plan)
                await computer.refresh()
                await computer.refreshPlans()
                let next = destination(of: plan)
                if action == "Decline" || next != nil { model.presentation.finish(item, turn: turn, then: next) }
            } catch {
                if !ActionRunner.isTransport(error) { attempt = nil }
                card?.failed(error, action: action, computerName: host, linkUsable: computer.link.isUsable)
                await load()
            }
        }
    }

    private func destination(of plan: AssistantPlan) -> WindowRequest? {
        if let head = computer?.factoryHeads.first(where: { $0.id == plan.project }) { return .factoryProject(head, computerID: computerID) }
        guard let pane = plan.paneID?.trimmedOrNil else { return nil }
        return computerID == model.currentComputerID ? .newAgent(pane) : .remoteAgent(pane, computer: computerID)
    }

    private func announce(_ text: String?) {
        if let text { AccessibilityNotification.Announcement(text).post() }
    }
}
