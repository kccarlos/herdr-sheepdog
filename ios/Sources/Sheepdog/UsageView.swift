import SheepdogKit
import SwiftUI

/// Usage: what is left of the plans on one computer, a block for each program and a bar for each
/// limit. Under Settings, and from the list's ⋯ for the computer the voice is on (`UsageSheet`).
struct UsageView: View {
    /// Nil: the computer the voice is on.
    var computerID: String?
    let done: () -> Void
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    private var computer: ComputerModel? { model.usageComputer(computerID) }
    private var name: String { model.computerName(computerID == model.currentComputerID ? nil : computerID) }
    private var offline: Bool {
        if case .offline? = computer?.reachability { return true }
        return false
    }

    var body: some View {
        // Draws again each minute, so that no number outlives its time. It asks the computer nothing.
        TimelineView(.everyMinute) { _ in
            list(UsageClock(now: DemoClock.now()))
        }
        .navigationTitle("Usage")
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .principal) {
                VStack(spacing: 0) {
                    Text("Usage").font(.headline).foregroundStyle(Theme.ink)
                    Text(name).font(.caption).foregroundStyle(Theme.muted).lineLimit(1).truncationMode(.middle)
                        .accessibilityIdentifier("usage.computer")
                }
                .accessibilityElement(children: .combine)
                .accessibilityAddTraits(.isHeader)
            }
            ToolbarItem(placement: .confirmationAction) {
                Button("Done", action: done)
                    .tint(Theme.primaryText)
                    .accessibilityIdentifier("usage.done")
            }
        }
        // Not in a short break: that would end as a failure which nothing reads again.
        .onChange(of: computer?.reachability.isOnline == true, initial: true) { _, isOnline in
            if isOnline { load() }
        }
    }

    private func load() {
        guard let computer else { return }
        computer.usage.load(from: source(computer))
    }

    private func source(_ computer: ComputerModel) -> PlanUsageBoard.Source {
        PlanUsageBoard.Source(
            programs: { try await computer.request(as: DaemonClient.self) { try await $0.usagePrograms() } },
            read: { kind in try await computer.request(as: DaemonClient.self) { try await $0.planUsage(kind: kind) } }
        )
    }

    private func list(_ clock: UsageClock) -> some View {
        List {
            Group {
                if offline {
                    Section {
                        sideBySide {
                            Label("Offline", systemImage: "wifi.slash")
                                .foregroundStyle(Theme.ink)
                                .frame(maxWidth: .infinity, alignment: .leading)
                                .accessibilityIdentifier("usage.offline")
                            textButton("Try now", id: "usage.tryNow") {
                                if computer === model.fleet.current { model.retryLink() } else { computer?.retry() }
                            }
                        }
                    }
                }
                if let board = computer?.usage, let programs = board.programs {
                    if programs.isEmpty {
                        Section { words("Claude Code, Codex and Antigravity were not found on \(name).") }
                    }
                    ForEach(programs) { program in
                        block(program, board.block(program, computer: name, offline: offline, clock: clock))
                    }
                } else {
                    Section {
                        if offline {
                            words(PlanUsageBoard.waits(name))
                        } else if computer?.usage.failed == true {
                            failed(id: "list", action: load)
                        } else {
                            reading
                        }
                    }
                }
                Section {} footer: {
                    Text("Your own plans’ limits. Sheepdog only reads them.")
                }
            }
            .listRowBackground(Theme.card)
        }
        .onPaper()
        .accessibilityIdentifier("usage.list")
    }

    private func block(_ program: UsageProgram, _ block: PlanUsageBoard.Block) -> some View {
        var asOf: String?
        if case let .limits(_, at) = block { asOf = at }
        return Section {
            switch block {
            case .reading:
                reading
            case let .limits(limits, _):
                ForEach(Array(limits.enumerated()), id: \.offset) { _, limit in
                    UsageLimitRow(limit: limit, large: dynamicTypeSize.isAccessibilitySize)
                }
            case let .words(why):
                words(why)
            case .failed:
                failed(id: program.kind) {
                    guard let computer else { return }
                    computer.usage.retry(program.kind, from: source(computer))
                }
            }
        } header: {
            HStack(alignment: .firstTextBaseline) {
                Text(program.name)
                Spacer(minLength: 8)
                if let asOf { Text("As of \(asOf)").fontWeight(.regular) }
            }
            .textCase(nil)
            .accessibilityElement(children: .combine)
            .accessibilityAddTraits(.isHeader)
            .accessibilityIdentifier("usage.program.\(program.kind)")
        }
    }

    private var reading: some View {
        HStack(spacing: 10) {
            ProgressView()
            Text("Reading…").foregroundStyle(Theme.muted)
        }
        .accessibilityElement(children: .combine)
    }

    private func words(_ text: String) -> some View {
        Text(text).foregroundStyle(Theme.muted).fixedSize(horizontal: false, vertical: true)
    }

    private func failed(id: String, action: @escaping () -> Void) -> some View {
        sideBySide {
            Text("Could not read this.")
                .foregroundStyle(Theme.ink)
                .frame(maxWidth: .infinity, alignment: .leading)
            textButton("Try again", id: "usage.retry.\(id)", action: action)
        }
    }

    private func sideBySide<Content: View>(@ViewBuilder _ content: () -> Content) -> some View {
        let layout = dynamicTypeSize.isAccessibilitySize
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: 8)) : AnyLayout(HStackLayout(spacing: 12))
        return layout { content() }
    }

    /// Words beside a line; at the largest text a pill of its own below it.
    @ViewBuilder
    private func textButton(_ title: String, id: String, action: @escaping () -> Void) -> some View {
        if dynamicTypeSize.isAccessibilitySize {
            Button(title, action: action)
                .buttonStyle(PillButtonStyle())
                .accessibilityIdentifier(id)
        } else {
            Button(action: action) {
                Text(title)
                    .fontWeight(.semibold)
                    .foregroundStyle(Theme.primaryText)
                    .frame(minWidth: 44, minHeight: 44)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.borderless)
            .accessibilityIdentifier(id)
        }
    }
}

/// One limit: its name and what is left, the bar, and when it is full again.
private struct UsageLimitRow: View {
    let limit: PlanUsage.Limit
    let large: Bool

    var body: some View {
        let layout = large ? AnyLayout(VStackLayout(alignment: .leading, spacing: 2)) : AnyLayout(HStackLayout(alignment: .firstTextBaseline, spacing: 8))
        VStack(alignment: .leading, spacing: 6) {
            layout {
                Text(limit.name)
                    .foregroundStyle(Theme.ink)
                    .frame(maxWidth: .infinity, alignment: .leading)
                if let number = limit.number {
                    Text(number)
                        .fontWeight(.semibold)
                        .foregroundStyle(limit.low ? Theme.danger : Theme.ink)
                }
            }
            if let left = limit.left {
                Capsule()
                    .fill(Theme.line)
                    .frame(height: 6)
                    .overlay(alignment: .leading) {
                        GeometryReader { space in
                            Capsule()
                                .fill(limit.low ? Theme.danger : Theme.muted)
                                .frame(width: space.size.width * CGFloat(min(max(left, 0), 100)) / 100)
                        }
                    }
                    .accessibilityHidden(true)
            }
            if !limit.text.isEmpty {
                Text(limit.text)
                    .font(.footnote)
                    .fontWeight(limit.left == 0 ? .semibold : .regular)
                    .foregroundStyle(limit.left == 0 ? Theme.danger : Theme.muted)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
        .padding(.vertical, 2)
        .accessibilityElement(children: .combine)
    }
}

/// The list's ⋯ ▸ Usage, and the card of an agent that stopped at a limit.
struct UsageSheet: View {
    /// Nil: the computer the voice is on.
    var computerID: String?
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            UsageView(computerID: computerID, done: { dismiss() })
        }
    }
}

extension SessionViewModel {
    /// Nil, or the current one's id: the computer the voice is on.
    func usageComputer(_ id: String?) -> ComputerModel? {
        guard let id, id != currentComputerID else { return fleet.current }
        return fleet.model(id)
    }

    /// Whether the computer the voice is on has the page Usage.
    var usagePageAvailable: Bool {
        if let demo { return demo.board == .usage }
        return DaemonFeatureSupport.has(AgentAction.usagePageFeature, handshake: linkModel.handshake,
                                        helloFeatures: linkModel.hello?.features,
                                        remembered: fleet.current?.features)
    }

    /// The same for one computer: another one's `/api/hello` is asked once.
    func usagePageAvailable(on id: String) async -> Bool {
        guard id != currentComputerID else { return usagePageAvailable }
        guard let other = session(id) else { return false }
        await learnHello(other)
        return (other.hello?.features ?? other.features ?? []).contains(AgentAction.usagePageFeature)
    }
}
