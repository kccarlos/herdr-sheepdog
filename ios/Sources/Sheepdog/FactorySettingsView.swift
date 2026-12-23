import SheepdogKit
import SwiftUI

struct FactorySettingsView: View {
    let initialHead: FactoryProjectHead
    let computerID: String
    let onGone: () -> Void
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @State private var focusedRow: String?
    @State private var loaded: Result<[FactorySettingRow], Error>?
    @State private var asks: [FactoryAsk] = []
    @State private var drafts: [String: String] = [:]
    @State private var feedback: [String: (text: String, isError: Bool, done: Bool, fix: String?)] = [:]
    @State private var busyRows: Set<String> = []
    @State private var foldOpen = false
    @State private var editingModels: FactorySettingRow?
    @State private var loadSeq = 0

    private var computer: ComputerModel? { model.fleet.model(computerID) }
    private var head: FactoryProjectHead {
        computer?.factoryHeads.first { $0.id == initialHead.id } ?? initialHead
    }
    private var reloadKey: String {
        let rev = computer?.factoryChanges[head.id] ?? 0
        let ids = computer?.questions.map(\.id).joined(separator: ",") ?? ""
        return "\(rev):\(ids)"
    }

    var body: some View {
        page("\(head.name) settings") {
            let name = computer?.name ?? "your computer"
            switch loaded {
            case let .failure(error)?:
                let raw = FactorySettingRow.errorMessage(
                    error, computerName: name, linkUsable: computer?.link.isUsable == true
                )
                let message = raw.last.map { ".!?".contains($0) } == true ? raw : "\(raw)."
                VStack(spacing: 10) {
                    Text("Can't load the settings. Trying again.").font(.headline)
                    Text("\(message) The rest of the app still works.").foregroundStyle(Theme.muted)
                    Button("Try again") { Task { await load() } }
                        .buttonStyle(PillButtonStyle(fullWidth: false))
                        .accessibilityIdentifier("factorySettings.retry")
                }
                .multilineTextAlignment(.center).frame(maxWidth: .infinity).padding(.top, 16)
            case let .success(rows)? where rows.isEmpty:
                Text("No settings available.").foregroundStyle(Theme.muted).padding(.top, 12)
            case let .success(rows)?:
                settings(FactorySettingsLayout(rows: rows))
            case nil:
                ProgressView("Loading the settings…").frame(maxWidth: .infinity).padding(.top, 20)
            }
        }
        .onChange(of: editingModels?.name) { old, new in
            if new == nil, let old { focusedRow = old }
        }
        .sheet(item: $editingModels) { row in
            FactoryModelsEditor(
                row: row,
                computerName: computer?.name ?? "your computer",
                linkUsable: computer?.link.isUsable == true
            ) {
                try await propose(row: row, value: $0)
            }
        }
    }

    /// The main page and More settings. Each reloads by itself: the task of a page under another one stops.
    private func page<Content: View>(_ title: String, @ViewBuilder content: () -> Content) -> some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 12, content: content)
                .frame(maxWidth: 660, alignment: .leading).padding(16)
                .frame(maxWidth: .infinity)
        }
        .background(Theme.surface)
        .navigationTitle(title)
        .navigationBarTitleDisplayMode(.inline)
        .toolbar(.visible, for: .navigationBar)
        .toolbar {
            // The bar cuts its own title at the largest text sizes.
            ToolbarItem(placement: .principal) {
                Text(title).font(.headline).dynamicTypeSize(...DynamicTypeSize.accessibility1)
                    .accessibilityAddTraits(.isHeader)
            }
        }
        .task(id: reloadKey) { await load() }
    }

    @ViewBuilder
    private func settings(_ layout: FactorySettingsLayout) -> some View {
        if layout.usesWords {
            hint("For this project only. You confirm every change.").padding(.leading, 4)
            card(layout.numbers)
            if !layout.models.isEmpty {
                heading("Models")
                hint("In order: the first one that can start.").padding(.leading, 4)
                card(layout.models)
            }
            if !layout.more.isEmpty || !layout.engine.isEmpty {
                NavigationLink { morePage(layout) } label: {
                    HStack(spacing: 8) {
                        Text(layout.moreTitle).foregroundStyle(Theme.ink)
                        Spacer()
                        Image(systemName: "chevron.right")
                            .font(.caption.weight(.semibold)).foregroundStyle(Theme.chevron)
                            .accessibilityHidden(true)
                    }
                    .frame(maxWidth: .infinity, minHeight: 24).factoryCard().contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityIdentifier("factorySettings.moreLink")
            }
        } else {
            hint("For this project only. A change is read back to you and saved when you confirm.")
            card(layout.main)
            if !layout.more.isEmpty {
                fold(layout.moreTitle, id: "allFold")
                if foldOpen { sections(layout.more) }
            }
        }
        if let folder = head.folder?.trimmedOrNil {
            Text("\(folder) on \(computer?.name ?? "your computer")").font(.footnote.monospaced()).foregroundStyle(Theme.muted)
                .multilineTextAlignment(.center).frame(maxWidth: .infinity).padding(.top, 4)
        }
    }

    @ViewBuilder private func card(_ rows: [FactorySettingRow]) -> some View {
        if !rows.isEmpty {
            VStack(alignment: .leading, spacing: 12) {
                ForEach(rows) { row in
                    if row.id != rows.first?.id { Rectangle().fill(Theme.line).frame(height: 1).padding(.trailing, -14) }
                    RowFocus(name: row.name, target: $focusedRow) { rowView(row, editing: $0, voiceOver: $1) }
                }
            }
            .factoryCard()
        }
    }

    private func morePage(_ layout: FactorySettingsLayout) -> some View {
        page(layout.moreTitle) {
            sections(layout.more)
            if !layout.engine.isEmpty {
                fold(layout.engineTitle, id: "engineFold")
                if foldOpen {
                    hint("How the factory runs its agents. You rarely need these.")
                    sections(layout.engine)
                }
            }
        }
        .onAppear {
            // Open on what waits for the owner in the fold.
            if layout.engine.flatMap(\.rows).contains(where: { openAsk(for: $0.name) != nil || $0.problem != nil }) { foldOpen = true }
        }
    }

    private func sections(_ list: [FactorySettingsLayout.Section]) -> some View {
        ForEach(list, id: \.title) { section in
            section.title.map { heading($0) }
            card(section.rows)
        }
    }

    private func heading(_ text: String) -> some View { AgentSectionHeader(group: .working, title: text) }

    private func hint(_ text: String) -> some View {
        Text(text).font(.footnote).foregroundStyle(Theme.muted)
    }

    private func fold(_ title: String, id: String) -> some View {
        Button { foldOpen.toggle() } label: {
            HStack(spacing: 8) {
                Image(systemName: foldOpen ? "chevron.down" : "chevron.right")
                    .font(.caption.weight(.semibold)).foregroundStyle(Theme.chevron)
                    .accessibilityHidden(true)
                Text(title).foregroundStyle(Theme.ink)
                Spacer()
            }
            .frame(maxWidth: .infinity, minHeight: 24).factoryCard().contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityValue(foldOpen ? "expanded" : "collapsed")
        .accessibilityIdentifier("factorySettings.\(id)")
    }

    private func openAsk(for name: String) -> FactoryAsk? {
        asks.first { $0.status == "open" && $0.project == head.id && $0.set?.name == name }
    }

    private func rowView(
        _ row: FactorySettingRow, editing: FocusState<Bool>.Binding, voiceOver: AccessibilityFocusState<Bool>.Binding
    ) -> some View {
        let ask = openAsk(for: row.name)
        let current = drafts[row.name] ?? ask?.set?.value ?? row.value
        let sending = busyRows.contains(row.name)
        let dirty = ask == nil && drafts[row.name] != nil && drafts[row.name] != row.value
        let help = row.help?.trimmedOrNil
        let ax = dynamicTypeSize.isAccessibilitySize
        let layout = ax
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: 8))
            : AnyLayout(HStackLayout(spacing: 8))
        return VStack(alignment: .leading, spacing: 8) {
            if row.isModels {
                Button { editingModels = row } label: {
                    HStack(spacing: 12) {
                        VStack(alignment: .leading, spacing: 4) {
                            Text(row.label)
                            Text(row.displayValue).font(.footnote.weight(.semibold))
                            hint(help ?? row.metaLine)
                        }
                        .foregroundStyle(Theme.ink).multilineTextAlignment(.leading).frame(maxWidth: .infinity, alignment: .leading)
                        if ask == nil { Image(systemName: "chevron.right").font(.footnote.weight(.semibold)).foregroundStyle(Theme.chevron) }
                    }
                    .frame(minHeight: 44).contentShape(Rectangle())
                }
                .buttonStyle(UndimmedButtonStyle()).disabled(ask != nil)
                .accessibilityLabel(ask == nil ? "Edit \(row.label)" : row.label).accessibilityValue(row.displayValue).accessibilityHint(help ?? row.metaLine)
                .accessibilityFocused(voiceOver)
            } else {
                layout {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(row.label)
                        if help == nil { Text(row.metaLine).font(.caption).foregroundStyle(Theme.muted) }
                    }
                    if !ax { Spacer(minLength: 4) }
                    rowControl(row, current: current, locked: ask != nil || sending, editing: editing, voiceOver: voiceOver)
                }
                help.map(hint)
                if help != nil, ask == nil, dirty || editing.wrappedValue, let range = row.rangeLine { hint(range) }
            }
            if row.problem != nil || (row.isChanged && help == nil) || row.note?.isEmpty == false {
                OptionFlow(spacing: 6) {
                    if row.problem != nil {
                        Text("not allowed").factoryChip(Theme.danger, Theme.danger.opacity(0.12))
                    } else if row.isChanged {
                        Text("changed").factoryChip(Theme.working, Theme.workingSoft)
                    }
                    if row.note?.isEmpty == false {
                        Text("not used").factoryChip(Theme.mutedOnFill, Theme.fill)
                    }
                }
            }
            if let note = row.note?.trimmedOrNil { Text(note).font(.caption).foregroundStyle(Theme.muted) }
            if ask == nil, feedback[row.name] == nil, let stored = row.storedProblemMessage {
                Text(stored).font(.footnote.weight(.semibold)).foregroundStyle(Theme.danger)
            }
            if ask == nil, dirty || row.canReset || (row.isChanged && help != nil) {
                rowActions(row, current: current, dirty: dirty, sending: sending)
            }
            rowFooter(row, ask: ask)
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("factorySettings.row.\(row.name)")
    }

    private func rowActions(
        _ row: FactorySettingRow, current: String, dirty: Bool, sending: Bool
    ) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            if dirty {
                Button(sending ? "Asking…" : "Change") {
                    Task { _ = try? await propose(row: row, value: current) }
                }
                .buttonStyle(PillButtonStyle(prominent: true, fullWidth: false))
                .disabled(sending)
                .accessibilityLabel(sending ? "Asking… \(row.label)" : "Change \(row.label)")
            }
            let changed = row.help?.trimmedOrNil == nil ? nil : row.changedLine
            if changed != nil || row.canReset { (dynamicTypeSize.isAccessibilitySize ? AnyLayout(VStackLayout(alignment: .leading, spacing: 0)) : AnyLayout(HStackLayout(spacing: 8))) {
                Text(changed ?? "").font(.footnote.weight(.semibold)).frame(maxWidth: .infinity, alignment: .leading)
                if row.canReset {
                    Button(sending ? "Asking…" : "Back to the default") {
                        Task { _ = try? await propose(row: row, value: row.defaultValue) }
                    }
                    .font(.footnote.weight(.semibold)).foregroundStyle(Theme.primaryText)
                    .frame(minHeight: 44).contentShape(Rectangle())
                    .disabled(sending)
                    .accessibilityLabel(
                        sending
                            ? "Asking… \(row.label)"
                            : "Set \(row.label) back to the default, \(row.withUnit(row.displayDefault))"
                    )
                }
            } }
        }
    }

    @ViewBuilder
    private func rowControl(
        _ row: FactorySettingRow, current: String, locked: Bool,
        editing: FocusState<Bool>.Binding, voiceOver: AccessibilityFocusState<Bool>.Binding
    ) -> some View {
        let binding = Binding(
            get: { drafts[row.name] ?? current },
            set: {
                drafts[row.name] = $0
                feedback[row.name] = nil
            }
        )
        let ax = dynamicTypeSize.isAccessibilitySize
        if row.isNumber {
            let num = Int(current) ?? row.min
            HStack(spacing: 0) {
                Button("−") { binding.wrappedValue = String(max(row.min, min(row.max, num - 1))) }
                    .frame(minWidth: 44, minHeight: 44).contentShape(Rectangle())
                    .accessibilityLabel("One fewer \(row.label)")
                    .accessibilityIdentifier("factorySettings.decrement.\(row.name)")
                TextField(row.label, text: binding)
                    .keyboardType(.numbersAndPunctuation)
                    .font(.subheadline.weight(.semibold)).monospacedDigit().multilineTextAlignment(.center)
                    .focused(editing)
                    .frame(maxWidth: ax ? .infinity : max(44, CGFloat(12 + 12 * String(row.max).count)), minHeight: 44)
                    .accessibilityLabel(row.label)
                    .accessibilityHint(
                        "default \(row.withUnit(row.displayDefault)), allowed \(row.min) to \(row.withUnit(String(row.max)))"
                    )
                    .accessibilityFocused(voiceOver)
                Button("+") { binding.wrappedValue = String(max(row.min, min(row.max, num + 1))) }
                    .frame(minWidth: 44, minHeight: 44).contentShape(Rectangle())
                    .accessibilityLabel("One more \(row.label)")
                    .accessibilityIdentifier("factorySettings.increment.\(row.name)")
            }
            .foregroundStyle(Theme.ink).buttonStyle(.plain).disabled(locked)
            .background(Theme.fill, in: .rect(cornerRadius: 10))
        } else if row.isChoice {
            let choices = row.allowed.contains(current) ? row.allowed : [current] + row.allowed
            Picker(row.label, selection: binding) {
                ForEach(choices, id: \.self) { Text($0.isEmpty ? "not set" : $0).tag($0) }
            }
            .labelsHidden().frame(minHeight: 44).disabled(locked)
            .accessibilityLabel(row.label).accessibilityFocused(voiceOver)
        } else {
            TextField("not set", text: binding)
                .textFieldStyle(.roundedBorder)
                .autocorrectionDisabled().textInputAutocapitalization(.never)
                .frame(maxWidth: ax ? .infinity : 160, minHeight: 44).disabled(locked)
                .accessibilityLabel(row.label).accessibilityFocused(voiceOver)
        }
    }

    @ViewBuilder
    private func rowFooter(_ row: FactorySettingRow, ask: FactoryAsk?) -> some View {
        let name = computer?.name ?? "your computer"
        if let ask {
            let pending = pendingAction(for: ask)
            let phase = answerPhase(for: pending.id, computerName: name)
            let hint = "Waiting for your answer. The same question is under questions for you,"
                + " on your phone and by voice."
            ApprovalCardView(
                card: .init(pending: pending, phase: phase),
                embedded: true,
                idPrefix: "setting.\(ask.id)",
                coordinatorHint: hint
            ) {
                answer(ask: ask, pending: pending, row: row, optionIndex: $0)
            }
            .padding(.top, 8).background(Theme.accentSoft, in: .rect(cornerRadius: 10))
        } else if let fb = feedback[row.name] {
            if fb.isError {
                Text(fb.text).factoryAlert()
                if let fix = fb.fix {
                    FactoryFixView(fix: fix, computerName: name)
                }
            } else {
                Text(fb.text).font(.footnote.weight(.semibold))
                    .foregroundStyle(fb.done ? Theme.done : Theme.muted)
            }
        }
    }

    private func pendingAction(for ask: FactoryAsk) -> PendingAction {
        if let existing = computer?.questions.first(where: { $0.id == "fask-\(ask.id)" }) {
            return existing
        }
        let options = ask.options.enumerated().map {
            PendingOption(index: $0.offset + 1, label: $0.element, isRecommended: $0.element == ask.recommend)
        }
        return PendingAction(
            id: "fask-\(ask.id)", paneID: "factory:\(head.id)", kind: "answer_prompt",
            question: ask.question, options: options, agent: head.name, summary: ask.question,
            factory: FactoryAskMeta(project: head.id, task: ask.task, kind: ask.kind)
        )
    }

    private func answerPhase(for id: String, computerName: String) -> ApprovalFlow.Phase {
        let raw = computer?.phase(id) ?? .open(error: nil)
        if case let .open(err?) = raw {
            return .open(error: FactorySettingRow.answerError(err, computerName: computerName))
        }
        return raw
    }

    private func load() async {
        if case .failure = loaded { loaded = nil }
        guard let computer else { return }
        loadSeq += 1
        let seq = loadSeq
        do {
            let (rows, openAsks) = try await computer.request(as: DaemonClient.self) { [id = head.id] client in
                async let rows = client.factorySettings(projectID: id)
                async let asks = try? client.factoryAsks()
                return (try await rows, await asks)
            }
            guard !Task.isCancelled, seq == loadSeq else { return }
            loaded = .success(rows)
            if let openAsks { asks = openAsks }
            if let editing = editingModels, openAsk(for: editing.name) != nil {
                editingModels = nil
            }
        } catch {
            guard !Task.isCancelled, seq == loadSeq else { return }
            if FactoryProjectBoard.isProjectGone(error) {
                onGone()
            } else {
                loaded = FactoryProjectBoard.afterFailedLoad(loaded, error)
            }
        }
    }

    @discardableResult
    private func propose(row: FactorySettingRow, value: String) async throws -> FactoryAsk {
        guard let computer else {
            throw DaemonError.unreachable(endpoint: "", detail: "Not connected.")
        }
        busyRows.insert(row.name)
        feedback[row.name] = nil
        defer { busyRows.remove(row.name) }
        do {
            let key = "setting:\(head.id):\(row.name):\(value)"
            let ask = try await computer.actions.run(
                key, .init(timeout: 30, keyed: true), as: DaemonClient.self
            ) { [id = head.id] in
                try await $0.proposeFactorySetting(projectID: id, name: row.name, value: value)
            }
            asks.removeAll { $0.project == head.id && $0.set?.name == row.name }
            asks.append(ask)
            drafts[row.name] = nil
            AccessibilityNotification.Announcement(ask.question).post()
            Task { await computer.refresh() }
            return ask
        } catch {
            if FactoryProjectBoard.isProjectGone(error) {
                onGone()
                throw error
            }
            let msg = FactorySettingRow.errorMessage(
                error, computerName: computer.name, linkUsable: computer.link.isUsable
            )
            if !row.isModels {
                feedback[row.name] = (msg, true, false, (error as? FactoryRefusal)?.fix)
                AccessibilityNotification.Announcement(msg).post()
            }
            throw error
        }
    }

    private func answer(ask: FactoryAsk, pending: PendingAction, row: FactorySettingRow, optionIndex: Int) {
        guard let computer, let task = computer.answer(pending, option: optionIndex) else { return }
        Task {
            await task.value
            let phase = computer.phase(pending.id)
            if case let .open(err?) = phase {
                AccessibilityNotification.Announcement(FactorySettingRow.answerError(err, computerName: computer.name)).post()
            }
            var rows = (try? loaded?.get()) ?? []
            let index = rows.firstIndex { $0.name == row.name }
            guard let settled = (index.map { rows[$0] } ?? row).settled(
                phase, option: optionIndex, change: ask.set, projectFinished: head.state == .finished
            ) else { return }
            if let saved = settled.saved, let index {
                rows[index] = saved
                loaded = .success(rows)
                loadSeq += 1
            }
            asks.removeAll { $0.id == ask.id }
            drafts[row.name] = nil
            feedback[row.name] = (settled.text, false, settled.done, nil)
            focusedRow = row.name
            AccessibilityNotification.Announcement(settled.text).post()
            if settled.saved != nil {
                Task {
                    try? await Task.sleep(for: .seconds(5))
                    if feedback[row.name]?.text == settled.text { feedback[row.name] = nil }
                }
            }
            await load()
        }
    }
}

/// A row's focus. A pushed page cannot set a focus state of the page under it, so each row has its own.
private struct RowFocus<Content: View>: View {
    let name: String
    /// The row VoiceOver goes back to.
    @Binding var target: String?
    @ViewBuilder let content: (FocusState<Bool>.Binding, AccessibilityFocusState<Bool>.Binding) -> Content
    @FocusState private var editing: Bool
    @AccessibilityFocusState private var voiceOver: Bool

    var body: some View {
        content($editing, $voiceOver)
            .onChange(of: target) {
                guard target == name else { return }
                voiceOver = true
                target = nil
            }
    }
}

extension View {
    func factoryCard() -> some View {
        padding(14)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(Theme.card, in: .rect(cornerRadius: Theme.Radius.card))
            .overlay(RoundedRectangle(cornerRadius: Theme.Radius.card).strokeBorder(Theme.line))
    }

    func factoryChip(_ fg: Color, _ bg: Color) -> some View {
        font(.caption2.weight(.semibold))
            .foregroundStyle(fg)
            .padding(.horizontal, 7).padding(.vertical, 2)
            .background(bg, in: Capsule())
    }

    func factoryAlert() -> some View {
        font(.footnote.weight(.semibold))
            .foregroundStyle(Theme.danger)
            .padding(10)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(Theme.danger.opacity(0.1), in: .rect(cornerRadius: 10))
    }
}
