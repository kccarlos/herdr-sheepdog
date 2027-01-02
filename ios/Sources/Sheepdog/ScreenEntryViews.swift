import SheepdogKit
import SwiftUI

/// The pages behind "Show screen" (design board 2, 14 a and d).
enum ScreenEntryPage: Hashable { case firstTime, signIn, account }

extension EnvironmentValues {
    /// Settings' navigation path, so a computer page's screen rows can push
    /// the sign-in page and pop back once it connects.
    @Entry var settingsPath: Binding<[SettingsPage]> = .constant([])
    /// A screen row's own tap: Settings stays open after that session (SettingsView.routed).
    @Entry var settingsScreenStarted: () -> Void = {}
}

enum ScreenEntryShared {
    static let store: ScreenCredentialStore = KeychainScreenCredentialStore()
    @MainActor static var throttle = ScreenProbeThrottle()
    static var intro: ScreenIntroRecord { ScreenIntroRecord(defaults: .standard) }
    /// Views read it on the main thread only (default arguments of their inits).
    static var device: String { MainActor.assumeIsolated { UIDevice.current.userInterfaceIdiom == .pad ? "iPad" : "iPhone" } }
    static var unlock: String { DeviceUnlock.current }

    /// Board 1: probes a computer's Screen Sharing in the background when its
    /// page appears, at most once a minute; true when the saved answer may
    /// have changed. The page never waits for it.
    /// `only`: just the address the computer answers on (the header's probe on connect).
    @MainActor static func probe(_ model: SessionViewModel, id: String, only address: String? = nil) async -> Bool {
        let computers = model.settings.computers
        guard !model.isDemo, let computer = computers.computer(id) else { return false }
        let hosts = address.flatMap { DaemonEndpoint(text: $0)?.host }.map { [$0] } ?? ScreenEntry.hosts(computer, inUse: computers.address(for: id))
        guard !hosts.isEmpty, throttle.shouldProbe(id, now: Date()) else { return false }
        // Its own task, so it finishes (and a sleeping Mac's 12 s count) after the page closes.
        let result = await Task { await ScreenSharingProbe().check(hosts: hosts) }.value
        computers.credentials(for: id).recordScreenSharing(result)
        if result.replacesSaved { model.screenSharingSeen += 1 }
        return result.replacesSaved
    }

    /// Show screen from a computer's row or an agent's ⋯ (2 a–c); false when Face ID was cancelled.
    @MainActor static func begin(_ model: SessionViewModel, id: String, name: String, path: Binding<[SettingsPage]>,
                                 store: ScreenCredentialStore = ScreenEntryShared.store) async -> Bool {
        switch ScreenEntry.start(introSeen: intro.seen(id), passwordSaved: store.hasCredential(for: id)) {
        case .firstTime: path.wrappedValue.append(.screen(id, .firstTime))
        case .signIn: path.wrappedValue.append(.screen(id, .signIn))
        case .unlock:
            switch await store.credential(for: id, reason: "Sign in to \(name)") {
            case .found(let credential): connect(model, id: id, credential: credential, path: path)
            case .cancelled: return false
            case .none, .noPasscode, .failed: path.wrappedValue.append(.screen(id, .signIn))
            }
        }
        return true
    }

    /// Connect (2 b) and Face ID (2 c): hand the account to the screen session
    /// once, and close the screen pages. `remember` is the sign-in page's
    /// choice, kept only once the Mac takes the password (board 7 a).
    @MainActor static func connect(_ model: SessionViewModel, id: String, credential: ScreenCredential, remember: Bool? = nil,
                                   path: Binding<[SettingsPage]>) {
        model.screenHandoff.offer(credential, remember: remember, for: id)
        path.wrappedValue.removeAll { if case .screen = $0 { true } else { false } }
    }
}

/// Board 1: "Show screen" on a computer page, only for a Mac once seen with
/// Screen Sharing on, and "Screen sign-in" (2 d) once its password is saved.
/// `refresh` changes when a probe may have changed the row or the screen
/// session closed; the Keychain is read then and each time the row appears.
struct ScreenRows: View {
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.settingsPath) private var path
    @Environment(\.settingsScreenStarted) private var screenStarted
    let id: String
    var refresh = 0
    var store: ScreenCredentialStore = ScreenEntryShared.store
    @State private var saved = false
    @State private var faceIDCancelled = false

    var body: some View {
        if !model.isDemo, let computer = model.settings.computers.computer(id), ScreenEntry.showsRow(computer) {
            Button { showScreen(computer.displayName) } label: {
                // The icon sits on the title's line at every text size.
                HStack(alignment: .firstTextBaseline, spacing: 12) {
                    Image(systemName: "display").foregroundStyle(Theme.primaryText).frame(minWidth: 28)
                    VStack(alignment: .leading, spacing: 2) {
                        Text("Show screen").foregroundStyle(Theme.ink)
                        Text("See and control this Mac").font(.footnote).foregroundStyle(Theme.muted)
                    }
                    Spacer()
                    Image(systemName: "chevron.forward").font(.footnote.weight(.semibold)).foregroundStyle(Theme.chevron)
                }
            }
            .accessibilityLabel("Show screen")
            .accessibilityHint("See and control \(computer.displayName).")
            .accessibilityIdentifier("computer.showScreen")
            .onAppear { saved = store.hasCredential(for: id) }
            .onChange(of: refresh) { saved = store.hasCredential(for: id) }
            if faceIDCancelled {
                ScreenFaceIDNote(tryAgain: { showScreen(computer.displayName) }) {
                    faceIDCancelled = false
                    path.wrappedValue.append(.screen(id, .signIn))
                }
            }
            if saved {
                NavigationLink(value: SettingsPage.screen(id, .account)) { Label("Screen sign-in", systemImage: "key") }
            }
        }
    }

    private func showScreen(_ name: String) {
        faceIDCancelled = false
        screenStarted()
        Task { faceIDCancelled = await !ScreenEntryShared.begin(model, id: id, name: name, path: path, store: store) }
    }
}

/// Board 8 b: Face ID cancelled is the person's choice, a note, not a failure.
struct ScreenFaceIDNote: View {
    let tryAgain: () -> Void
    let typePassword: () -> Void
    var unlock = ScreenEntryShared.unlock

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Label("\(unlock) was cancelled, so the saved password stayed locked.", systemImage: "lock").foregroundStyle(Theme.ink)
            ViewThatFits {
                HStack(spacing: 16) { buttons }
                VStack(alignment: .leading, spacing: 6) { buttons }
            }
            .buttonStyle(.borderless).fontWeight(.semibold).tint(Theme.primaryText)
        }
        .font(.footnote)
    }

    @ViewBuilder private var buttons: some View {
        Button("Try again", action: tryAgain).accessibilityIdentifier("screen.faceID.tryAgain")
        Button("Type the password", action: typePassword).accessibilityIdentifier("screen.faceID.typePassword")
    }
}

/// Settings' destination for the screen pages of one computer.
struct ScreenEntryDestination: View {
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.settingsPath) private var path
    let id: String
    let page: ScreenEntryPage

    var body: some View {
        let computer = model.settings.computers.computer(id)
        let name = computer?.displayName ?? "your Mac"
        switch page {
        case .firstTime:
            ScreenFirstTimeView(id: id, name: name, host: computer.flatMap {
                ScreenEntry.hosts($0, inUse: model.settings.computers.address(for: id)).first } ?? name)
        case .signIn:
            ScreenSignInView(name: name) { ScreenEntryShared.connect(model, id: id, credential: $0.credential, remember: $0.remember, path: path) }
        case .account: ScreenAccountView(id: id, name: name)
        }
    }
}

/// Board 2 a: what Screen Sharing needs, shown once per Mac.
struct ScreenFirstTimeView: View {
    let id: String
    let name: String
    let host: String

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 16) {
                Text("Before the first time").font(.title2.bold()).foregroundStyle(Theme.ink).accessibilityAddTraits(.isHeader)
                Text("Sheepdog shows the Mac's screen through Screen Sharing, which is built into macOS.").foregroundStyle(Theme.muted)
                VStack(alignment: .leading, spacing: 12) {
                    step(1, "Screen Sharing is on at \(name). Sign in with a Mac account it allows: **System Settings ▸ General ▸ Sharing ▸ Screen Sharing**.")
                    Divider()
                    step(2, "Sheepdog uses **High Performance** where it can (a Mac with Apple silicon on macOS 14 or later, on Wi-Fi or a direct Tailscale path), and **Standard** otherwise: the Mac's own screen, which people at the Mac can see, slower, and no Mac sound.")
                }
                .padding()
                .background(Theme.card, in: RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous))
                Text("Continue asks for the Mac account, then connects to \(host).")
                    .font(.footnote).foregroundStyle(Theme.muted)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding()
        }
        .background(Theme.surface)
        .safeAreaInset(edge: .bottom) {
            NavigationLink("Continue", value: SettingsPage.screen(id, .signIn))
                .buttonStyle(PillButtonStyle(prominent: true)).padding().background(Theme.surface)
        }
        .navigationTitle("Show screen")
        .onAppear { ScreenEntryShared.intro.markSeen(id) }
    }

    private func step(_ number: Int, _ text: LocalizedStringKey) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: 10) {
            Image(systemName: "\(number).circle.fill").foregroundStyle(Theme.ink).accessibilityHidden(true)
            Text(text).foregroundStyle(Theme.ink).fixedSize(horizontal: false, vertical: true)
        }
        .accessibilityElement(children: .combine)
    }
}

/// Board 2 b and 14 a: the Mac account, saved behind Face ID when Remember
/// is on (off and dimmed with no passcode). On iPad it is in Settings' form
/// sheet (14 d).
struct ScreenSignInView: View {
    let name: String
    let connect: (ScreenSignInAnswer) -> Void
    /// Board 7 a: the Mac turned the last account and password down.
    var rejected = false
    private let unlock: String
    @State private var form: ScreenSignIn

    init(name: String, store: ScreenCredentialStore = ScreenEntryShared.store, device: String = ScreenEntryShared.device,
         unlock: String = ScreenEntryShared.unlock, account: String = "", rejected: Bool = false,
         connect: @escaping (ScreenSignInAnswer) -> Void) {
        (self.name, self.connect, self.rejected, self.unlock) = (name, connect, rejected, unlock)
        var form = ScreenSignIn(canRemember: store.canRemember, account: account, device: device)
        #if DEBUG
        // The opt-in device flow (ScreenFullFlowUITests) fills the form here,
        // so XCTest never types the Mac account and never logs it.
        let environment = ProcessInfo.processInfo.environment
        if let password = environment["SHEEPDOG_SCREEN_FLOW_PASSWORD"] {
            (form.account, form.password) = (environment["SHEEPDOG_SCREEN_FLOW_ACCOUNT"] ?? form.account, password)
        }
        #endif
        _form = State(initialValue: form)
    }

    var body: some View {
        Form {
            Group {
                VStack(alignment: .leading, spacing: 6) {
                    Text("Sign in to \(name)").font(.title2.bold()).foregroundStyle(Theme.ink).accessibilityAddTraits(.isHeader)
                    Text(rejected ? ScreenFailurePage(.wrongPassword).message(computer: name) : "Use the account name and password you sign in to the Mac with.")
                        .foregroundStyle(rejected ? Theme.danger : Theme.muted)
                }
                .listRowBackground(Color.clear).listRowInsets(EdgeInsets(top: 0, leading: 4, bottom: 4, trailing: 4))
                Section {
                    field("Mac account name") {
                        TextField("Mac account name", text: $form.account, prompt: Text(""))
                            .textInputAutocapitalization(.never).autocorrectionDisabled()
                    }
                    // Not .password: that invites iCloud Keychain to save it, and it stays on this device.
                    field("Password") { SecureField("Password", text: $form.password, prompt: Text("")).textContentType(.oneTimeCode) }
                }
                Section {
                    Toggle("Remember on this \(form.device)", isOn: $form.remember)
                        .disabled(!form.canRemember).accessibilityHint(form.canRemember ? "" : "Dimmed. Needs a passcode.")
                } footer: {
                    Label((form.canRemember ? "Saved only in this \(form.device)'s Keychain, opened with \(opensWith)."
                           : "Set a passcode on this \(form.device) to remember the password. Until then Sheepdog asks every time.")
                          + " It goes only to \(name), encrypted, to sign in. Never to sheepdog on the Mac, its relay, any log or any AI service.",
                          systemImage: "lock")
                }
            }
            .listRowBackground(Theme.card)
        }
        .onPaper()
        .safeAreaInset(edge: .bottom) {
            Button("Connect") { connect(form.answer); form.password = "" }
            .buttonStyle(PillButtonStyle(prominent: true)).disabled(!form.canConnect).padding().background(Theme.surface)
            .accessibilityIdentifier("screen.connect")
        }
        .navigationTitle("Sign in")
    }

    private var opensWith: String { unlock == DeviceUnlock.name(.none) ? "your passcode" : "\(unlock) or your passcode" }

    private func field<Input: View>(_ title: String, @ViewBuilder _ input: () -> Input) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(title).font(.caption).foregroundStyle(Theme.muted).accessibilityHidden(true)
            // The title is hidden and the prompt empty: VoiceOver reads this label.
            input().accessibilityLabel(title)
        }
    }
}

/// Board 2 d: the saved Mac account. The name shows only after Face ID (Q11).
struct ScreenAccountView: View {
    let id: String
    let name: String
    var store: ScreenCredentialStore = ScreenEntryShared.store
    var device = ScreenEntryShared.device
    var unlock = ScreenEntryShared.unlock
    @Environment(\.dismiss) private var dismiss
    @State private var account: String?
    @State private var confirmForget = false

    var body: some View {
        Form {
            Group {
                Section {
                    Button {
                        Task {
                            if case .found(let saved) = await store.credential(for: id, reason: "Show the Mac account for \(name)") { account = saved.account }
                        }
                    } label: { LabeledContent("Mac account", value: account ?? "Saved · \(unlock)") }
                    .tint(Theme.ink).accessibilityHint(account == nil ? "Shows the name after \(unlock)." : "")
                    LabeledContent("Password", value: "Saved · \(unlock)")
                } header: { Text(name) } footer: { Text("Change the account or password here, or when a sign-in fails.") }
                Section {
                    NavigationLink("Change account or password", value: SettingsPage.screen(id, .signIn)).foregroundStyle(Theme.primaryText)
                    Button("Forget password", role: .destructive) { confirmForget = true }
                } footer: { Text("Forgetting it deletes it from this \(device)'s Keychain. The Mac account is not changed.") }
            }
            .listRowBackground(Theme.card)
        }
        .onPaper()
        .navigationTitle("Screen sign-in")
        .confirmationDialog("Forget the password for \(name)?", isPresented: $confirmForget, titleVisibility: .visible) {
            Button("Forget password", role: .destructive) { store.forget(computerID: id); dismiss() }
        }
    }
}

/// The sign-in page alone with an in-memory store, for the UI test that
/// checks iOS never offers to save the Mac password (-sheepdogScreenSignIn).
struct ScreenSignInFixture: View {
    @State private var path: [Int] = []
    @State private var connects = 0

    var body: some View {
        NavigationStack(path: $path) {
            VStack(spacing: 20) {
                Button("Sign in") { path = [1] }.accessibilityIdentifier("fixture.signIn")
                Text("Connected \(connects)")
            }
            .navigationDestination(for: Int.self) { _ in
                ScreenSignInView(name: "Studio Mac", store: MemoryScreenCredentialStore()) { _ in connects += 1; path = [] }
            }
        }
    }
}

#Preview("2 a first time") { NavigationStack { ScreenFirstTimeView(id: "p", name: "Studio Mac", host: "192.0.2.10") } }
#Preview("2 b sign in") { NavigationStack { ScreenSignInView(name: "Studio Mac", store: MemoryScreenCredentialStore()) { _ in } } }
#Preview("2 d saved") { NavigationStack { ScreenAccountView(id: "p", name: "Studio Mac", store: MemoryScreenCredentialStore()) } }
