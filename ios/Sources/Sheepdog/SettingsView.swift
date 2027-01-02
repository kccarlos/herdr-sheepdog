import SheepdogKit
import SwiftUI

/// The screens Settings can show. The root is a shallow menu; every screen
/// applies a change at once (there is no Save or Cancel), the way iOS's own
/// Settings does.
enum SettingsPage: Hashable {
    case daemon, voice, models, languages, notifications, privacy, diagnostics, about
    /// One computer's page (several computers only).
    case computer(String)
    /// What is left of the plans on one computer.
    case usage(String)
    /// A computer's screen pages (ScreenEntryViews).
    case screen(String, ScreenEntryPage)
}

/// Settings: a short list of sections, each one screen deep.
struct SettingsView: View {
    @EnvironmentObject private var model: SessionViewModel
    /// Passed explicitly (not read off `model.voice.meter` inside the body):
    /// an `@EnvironmentObject`'s own `@Published` changes are what
    /// re-renders a view, and a nested object's changes do not propagate
    /// through it, so Diagnostics' live numbers need their own subscription.
    let meter: VoiceMeter
    @Environment(\.dismiss) private var dismiss

    @State private var loaded = false
    @State private var path: [SettingsPage] = []
    /// No daemon saved yet: Settings opens on the Daemon screen and cannot
    /// be closed until an address is in.
    @State private var firstRun = false
    /// Add a computer: the pairing sheet for another computer's code.
    @State private var addingComputer: PairingSheet?
    @State private var screenOpen: ScreenOpen?
    @State private var pendingHerdr: HerdrBackendSwitch.Kind?
    @State private var herdrError: String?
    @State private var screenTick = 0
    /// Opened by an agent's ⋯ ▸ Show screen: Settings gives way once that screen opens.
    @State private var routed = false
    @Environment(\.supportsMultipleWindows) private var supportsMultipleWindows
    @Environment(\.openWindow) private var openWindow

    var body: some View {
        NavigationStack(path: $path) {
            List {
                Group {
                    if model.isDemo {
                        Section {
                            Button {
                                dismiss()
                                model.leaveDemo()
                            } label: {
                                Label("Leave the demo", systemImage: "xmark.circle")
                            }
                            .accessibilityIdentifier("settings.leaveDemo")
                        } footer: {
                            Text("You are in the demo: scripted agents on this phone, no daemon and no network. Leaving returns to your own setup.")
                        }
                        if model.shellOffered == false {
                            Section {
                                MenuRow(title: "Shell", symbol: "apple.terminal", value: "Off on this computer")
                                    .accessibilityIdentifier("settings.shell")
                            } footer: {
                                Text(PhoneShell.offExplanation)
                            }
                        }
                    } else {
                        if let notice = model.notices.update?.notice {
                            Section {
                                UpdateNoticeRow(notice: notice, update: model.installUpdate)
                            }
                        }
                        // The computer: with one computer, one row and what
                        // belongs to it. With several, the list of computers,
                        // each with its own page.
                        if model.showsComputerLabels {
                            computersSection
                        } else {
                        Section {
                            NavigationLink(value: SettingsPage.daemon) {
                                ComputerRow(
                                    name: model.isConfigured ? model.currentComputerName : "Your computer",
                                    status: computerStatus,
                                    tint: computerTint
                                )
                            }
                            .accessibilityIdentifier("settings.daemon")
                            ScreenRows(id: model.currentComputerID, refresh: screenTick)
                            NavigationLink(value: SettingsPage.models) {
                                MenuRow(title: "Models", symbol: "cpu", value: model.modelsSummary)
                            }
                            .accessibilityIdentifier("settings.models")
                            if model.usagePageAvailable {
                                row("Usage", "gauge.with.needle", .usage(model.currentComputerID), id: "settings.usage")
                            }
                            NavigationLink(value: SettingsPage.languages) {
                                MenuRow(title: "Languages", symbol: "globe", value: model.settingsModel.daemonSettings?.languagesSummary ?? "—")
                            }
                            .accessibilityIdentifier("settings.languages")
                            if let herdr = model.fleet.current?.herdr {
                                herdrRow(herdr)
                            }
                            if model.shellOffered == false {
                                MenuRow(title: "Shell", symbol: "apple.terminal", value: "Off on this computer")
                                    .accessibilityIdentifier("settings.shell")
                            }
                            if model.settings.computers.count == 1 {
                                addComputerButton
                            }
                        } header: {
                            Text("Computer")
                        } footer: {
                            computerFooter
                        }
                        }
                    }

                    Section("This phone") {
                        row("Voice", "waveform", .voice, id: "settings.voice")
                        // Notifications come from the computer: the demo has
                        // none to show, so it does not list them.
                        if !model.isDemo {
                            row("Notifications", "bell", .notifications, id: "settings.notifications")
                            row("Privacy", "hand.raised", .privacy, id: "settings.privacy")
                        }
                    }

                    Section("Help") {
                        row("Diagnostics", "stethoscope", .diagnostics, id: "settings.diagnostics")
                        row("About", "info.circle", .about, id: "settings.about")
                    }

                    if !model.isDemo {
                        Section {
                            Button {
                                model.openDemo()
                            } label: {
                                Label("Try the demo", systemImage: "play.circle")
                            }
                            .accessibilityIdentifier("settings.tryDemo")
                        } footer: {
                            Text("Scripted agents on this phone. No computer, no network.")
                        }
                    }
                }
                .listRowBackground(Theme.card)
            }
            .onPaper()
            .navigationTitle("Settings")
            .navigationBarTitleDisplayMode(.inline)
            .navigationDestination(for: SettingsPage.self) { page in
                switch page {
                case .daemon:
                    DaemonSettingsView(firstRun: firstRun, done: done)
                case .voice: VoiceSettingsView()
                case .models: ModelsView()
                case .languages: LanguagesView()
                case .notifications: NotificationsView()
                case .privacy: PrivacyView(consent: model.consent)
                case .diagnostics: DiagnosticsView(meter: meter)
                case .about: AboutView()
                case let .computer(id): ComputerSettingsView(id: id, done: done, screenClosed: screenTick)
                case let .usage(id): UsageView(computerID: id, done: done)
                case let .screen(id, page): ScreenEntryDestination(id: id, page: page)
                }
            }
            // The session saves a typed password once the Mac takes it: the rows read it again.
            .fullScreenCover(item: $screenOpen, onDismiss: { screenTick += 1; if routed { dismiss() } }) { open in
                ScreenConnectView(open: open) { screenOpen = nil }
            }
            .onChange(of: model.screenHandoff.computerID, initial: true) {
                // It holds the password: take it and clear it at once.
                let computerID = model.screenHandoff.computerID
                guard let open = ScreenOpen.take(from: model), let computerID else { return }
                switch ScreenPlacement(supportsMultipleWindows: supportsMultipleWindows) {
                case .window: openWindow(id: ScreenWindowScene.id, value: ScreenWindows.shared.hand(open, computerID: computerID)); if routed { dismiss() }
                case .cover: screenOpen = open
                }
            }
            .sheet(item: $addingComputer) { sheet in
                PairingFlowView(stage: sheet.stage)
                    .environmentObject(model)
            }
            .alert("Switch to \(pendingHerdr?.fullName ?? "herdr")?", isPresented: Binding(get: { pendingHerdr != nil }, set: { if !$0 { pendingHerdr = nil } }), presenting: pendingHerdr) { kind in
                Button("Switch") { switchHerdr(to: kind) }
                Button("Cancel", role: .cancel) { pendingHerdr = nil }
            } message: { _ in
                Text(HerdrBackendSwitch.confirmMessage)
            }
            .toolbar {
                ToolbarItem(placement: .confirmationAction) {
                    Button("Done", action: done)
                        .tint(Theme.primaryText)
                        .accessibilityIdentifier("settings.done")
                        .disabled(firstRun && !model.isConfigured)
                }
            }
            .onAppear(perform: load)
            .task {
                guard !model.showsComputerLabels else { return }
                if await ScreenEntryShared.probe(model, id: model.currentComputerID) { screenTick += 1 }
            }
            .task {
                // The update line reads /api/state: make it current.
                if !model.isDemo { await model.refreshState(quiet: true) }
                await model.settingsModel.loadVoiceProviders()
                await model.settingsModel.loadDaemonSettings()
            }
            .onReceive(NotificationCenter.default.publisher(for: UIApplication.didBecomeActiveNotification)) { _ in
                // Back from Control Center's Mic Mode panel.
                model.voice.refreshMicrophoneMode()
            }
        }
        // Anything a plan's notification must not take away (`SessionViewModel.openPlan`).
        .onChange(of: !path.isEmpty || screenOpen != nil || addingComputer != nil || pendingHerdr != nil, initial: true) { _, busy in
            model.settingsInUse = busy
        }
        .environment(\.settingsPath, $path)
        .environment(\.settingsScreenStarted) { routed = false }
        // Only open Settings takes a Mac account: one offered after it closed
        // (Face ID answered late) is dropped, never a session unasked.
        .onAppear { model.screenHandoff.open(); startRoutedScreen() }
        .onDisappear {
            model.screenHandoff.close()
            if case .screen = model.navigation.settingsRoute { model.navigation.settingsRoute = nil } // never left for later
        }
        .interactiveDismissDisabled(firstRun && !model.isConfigured)
    }

    /// Several computers: each with its status, in the store order; the current one is marked in
    /// what it says ("Talking here"), and Add a computer.
    private var computersSection: some View {
        Section {
            ForEach(model.computerSnapshots) { computer in
                NavigationLink(value: SettingsPage.computer(computer.id)) {
                    ComputerRow(
                        name: computer.name,
                        status: computer.isCurrent ? computerStatus : computer.summary(),
                        tint: computer.isCurrent ? computerTint : tint(computer.reachability)
                    )
                }
                .accessibilityIdentifier("computerLabel.settings.\(computer.id)")
            }
            addComputerButton
            if let herdr = model.fleet.current?.herdr {
                herdrRow(herdr)
            }
        } header: {
            Text("Computers")
        } footer: {
            computerFooter
        }
    }

    @ViewBuilder
    private var computerFooter: some View {
        if let herdrError {
            Text(herdrError).foregroundStyle(Theme.danger)
        } else if model.shellOffered == false {
            Text(PhoneShell.offExplanation)
        }
    }

    @ViewBuilder
    private func herdrRow(_ herdr: HerdrBackendSwitch) -> some View {
        if let reason = herdr.readOnlyReason {
            MenuRow(title: "herdr", symbol: "rectangle.split.2x1", value: "\(herdr.currentLabel) (\(reason))")
                .accessibilityIdentifier("settings.herdr")
        } else {
            Menu {
                ForEach(herdr.options) { opt in
                    Button {
                        if opt.canSelect { pendingHerdr = opt.kind }
                    } label: {
                        if opt.current { Label(opt.title, systemImage: "checkmark") } else { Text(opt.title) }
                    }
                    .disabled(!opt.canSelect)
                }
            } label: {
                MenuRow(title: "herdr", symbol: "rectangle.split.2x1", value: herdr.currentLabel)
            }
            .tint(Theme.primaryText)
            .accessibilityIdentifier("settings.herdr")
        }
    }

    private func switchHerdr(to kind: HerdrBackendSwitch.Kind) {
        pendingHerdr = nil
        herdrError = nil
        Task {
            do {
                _ = try await model.current { try await $0.setHerdrBackend(kind) }
                await model.refreshState(quiet: true)
            } catch {
                herdrError = model.requestFailure(error).message
            }
        }
    }

    private var addComputerButton: some View {
        Button {
            addingComputer = PairingSheet(stage: .start)
        } label: {
            Label("Add a computer", systemImage: "plus.circle")
        }
        .tint(Theme.primaryText)
        .accessibilityHint("Scans the pairing code of another computer")
        .accessibilityIdentifier("settings.addComputer")
    }

    private func tint(_ reachability: Reachability) -> Color {
        switch reachability {
        case .online: return Theme.done
        case .connecting: return Theme.unknown
        case .offline: return Theme.danger
        }
    }

    /// The link's status (`LinkPresentation`, the same as the chip):
    /// "Talking here · address" while the voice runs, "Connected ·
    /// address", "Offline since 9:12 · address", or "Not paired yet".
    private var computerStatus: String {
        guard model.isConfigured else { return "Not paired yet" }
        let presented = model.linkModel.presentation
        let address = model.endpointDisplay
        return presented.status.hasSuffix(address) ? presented.status : "\(presented.status) · \(address)"
    }

    private var computerTint: Color {
        guard model.isConfigured else { return Theme.unknown }
        return model.linkModel.presentation.tint.color
    }

    private func row(_ title: String, _ symbol: String, _ page: SettingsPage, id: String) -> some View {
        NavigationLink(value: page) {
            Label(title, systemImage: symbol)
        }
        .accessibilityIdentifier(id)
    }

    private func load() {
        if model.isDemo {
            loaded = true
            firstRun = false
            path = []
            model.navigation.settingsRoute = nil
            return
        }
        guard !loaded, path.isEmpty else { return }
        loaded = true
        firstRun = !model.settings.hasBeenConfigured
        // Health's "Change in Settings" opens straight on Models; the first
        // run opens on the Daemon screen.
        if model.isDemo {
            model.navigation.settingsRoute = nil
        } else if let route = model.navigation.settingsRoute {
            switch route {
            case .models: path = [.models]
            case .languages: path = [.languages]
            case .daemon: path = [.daemon]
            case .screen: return // startRoutedScreen's, in the outer onAppear
            case .addComputer: addingComputer = PairingSheet(stage: .start)
            }
            model.navigation.settingsRoute = nil
        } else if firstRun {
            path = [.daemon]
        }
    }

    private func done() {
        dismiss()
    }

    /// An agent's ⋯ ▸ Show screen: this computer's own Show screen, once, after
    /// the handoff opened. If this runs before load(), load() sees a path and
    /// returns early: harmless, as the demo and first run start nothing here.
    /// It runs again after the iPhone cover closes; the route is gone by then.
    private func startRoutedScreen() {
        guard case let .screen(id) = model.navigation.settingsRoute else { return }
        model.navigation.settingsRoute = nil
        guard !model.isDemo, model.isConfigured, model.settings.hasBeenConfigured else { return }
        let computers = model.settings.computers
        path = Self.screenPath(id, computers: computers.ids, several: model.showsComputerLabels)
        guard let computer = computers.computer(id), ScreenEntry.showsRow(computer) else { return }
        routed = true
        if ScreenPlacement(supportsMultipleWindows: supportsMultipleWindows) == .window, ScreenWindows.shared.isShowing(id) {
            openWindow(id: ScreenWindowScene.id, value: ScreenWindowRoute(computerID: id))
            dismiss()
            return
        }
        Task { if await !ScreenEntryShared.begin(model, id: id, name: computer.displayName, path: $path) { dismiss() } }
    }

    /// That computer's page with several computers, else the top (one computer, or it is gone).
    static func screenPath(_ id: String, computers: [String], several: Bool) -> [SettingsPage] {
        several && computers.contains(id) ? [.computer(id)] : []
    }
}

extension Bundle {
    static var appVersion: String {
        let short = main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "?"
        let build = main.object(forInfoDictionaryKey: "CFBundleVersion") as? String ?? "?"
        return "\(short) (\(build))"
    }
}

/// Settings ▸ About: whether the system echo canceller can hear what the
/// voice plays on the current route — the thing to check when the voice
/// answers itself from the speaker.
struct EchoCancellationRow: View {
    let status: VoiceProcessingStatus
    /// The engine has run this session (before that there is no route).
    let running: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: 3) {
            HStack {
                Text("Echo cancellation")
                Spacer()
                if running {
                    Label(status.isActive ? "On" : "Off", systemImage: status.isActive ? "checkmark.circle.fill" : "exclamationmark.triangle.fill")
                        .labelStyle(.titleAndIcon)
                        .foregroundStyle(status.isActive ? Theme.done : Theme.blockedText)
                } else {
                    Text("—").foregroundStyle(.secondary)
                }
            }
            if running {
                Text(status.summary)
                    .font(.caption.monospaced())
                    .foregroundStyle(.secondary)
            }
        }
        .accessibilityElement(children: .combine)
        .accessibilityIdentifier("about.echo")
    }
}

/// Settings' update line: what the daemon reports about a newer release
/// (`UpdateInfo.notice`), with its Update button, or the command to run on
/// the computer in monospace. Wraps at every text size; VoiceOver reads the
/// line as one sentence and the button on its own.
struct UpdateNoticeRow: View {
    let notice: UpdateNotice
    let update: () -> Void

    var body: some View {
        line
        if let action = notice.action {
            Button(action, action: update)
                .accessibilityHint("Installs the update on your computer and restarts Sheepdog.")
                .accessibilityIdentifier("settings.update.button")
        }
    }

    private var line: some View {
        Label {
            VStack(alignment: .leading, spacing: 6) {
                Text(notice.text)
                    .foregroundStyle(Theme.ink)
                if let command = notice.command {
                    Text(command)
                        .font(.callout.monospaced())
                        .foregroundStyle(Theme.ink)
                        .textSelection(.enabled)
                        .padding(.horizontal, 10)
                        .padding(.vertical, 6)
                        .background(Theme.fill, in: RoundedRectangle(cornerRadius: Theme.Radius.small, style: .continuous))
                }
                if let after = notice.after {
                    Text(after)
                        .font(.footnote)
                        .foregroundStyle(Theme.muted)
                }
            }
            .fixedSize(horizontal: false, vertical: true)
        } icon: {
            Image(systemName: "arrow.down.circle")
                .foregroundStyle(Theme.working)
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(notice.spoken)
        .accessibilityIdentifier("settings.update")
    }
}

/// A menu row: icon and title, with a one-line summary beside it, or under
/// it at the accessibility sizes where side by side leaves no room.
/// The computer's row: a status dot, its name, and how the phone reaches
/// it ("Talking here · 192.168.1.20:7777", "Offline", "Not paired yet").
private struct ComputerRow: View {
    let name: String
    let status: String
    let tint: Color

    var body: some View {
        // The icon sits on the name's line at every text size.
        HStack(alignment: .firstTextBaseline, spacing: 12) {
            Image(systemName: "desktopcomputer")
                .foregroundStyle(Theme.ink)
                .frame(minWidth: 28)
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 2) {
                Text(name)
                    .font(.body.weight(.semibold))
                    .foregroundStyle(Theme.ink)
                HStack(spacing: 6) {
                    Circle().fill(tint).frame(width: 7, height: 7)
                    Text(status)
                        .font(.footnote)
                        .foregroundStyle(Theme.muted)
                        .lineLimit(2)
                }
            }
        }
        .frame(minHeight: 44)
        .accessibilityElement(children: .combine)
    }
}

private struct MenuRow: View {
    let title: String
    let symbol: String
    let value: String
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    var body: some View {
        if dynamicTypeSize.isAccessibilitySize {
            VStack(alignment: .leading, spacing: 2) {
                Label(title, systemImage: symbol)
                Text(value)
                    .font(.footnote)
                    .foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
        } else {
            LabeledContent {
                Text(value)
            } label: {
                Label(title, systemImage: symbol)
            }
        }
    }
}
