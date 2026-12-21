import RemoteDesktopCore
import SheepdogKit
import SwiftUI

/// A screen session asked for from the computer page (PR 5's
/// `SessionViewModel.screenHandoff`, taken once): the Mac's
/// name, where to reach it and its account, in memory only.
struct ScreenOpen: Identifiable {
    let id = UUID()
    let name: String
    let hosts: [String]
    let credential: ScreenCredential
    /// The sign-in page's Remember choice, kept once the Mac takes the
    /// password; nil when the Keychain gave it or it was kept already.
    var remember: Bool?
    /// nil for the debug hook (unless a test names one): nothing saved, nothing read.
    var computerID: String?
    var store: ScreenCredentialStore = ScreenEntryShared.store
    var connector = ScreenConnector()
    var daemonReachable: @MainActor () -> Bool = { true }
    /// Where the input mode is kept (`settings.defaults`).
    var defaults: UserDefaults = .standard

    /// Takes the request and clears it at once, since it holds the password;
    /// nil when there is none or the computer has gone.
    @MainActor static func take(from model: SessionViewModel) -> ScreenOpen? {
        guard let request = model.screenHandoff.take() else { return nil }
        let computers = model.settings.computers
        guard let computer = computers.computer(request.computerID) else { return nil }
        let id = request.computerID
        return ScreenOpen(name: computer.displayName, hosts: ScreenEntry.hosts(computer, inUse: computers.address(for: id)),
                          credential: request.credential, remember: request.remember, computerID: id,
                          daemonReachable: { model.fleet.models.first { $0.id == id }?.reachability == .online },
                          defaults: model.settings.defaults)
    }
}

/// Connects (High Performance first, sized for this pane) and shows the
/// session, its steps and its pages (boards 3, 7, 8, 13, 14 c) as the
/// screen session machine says. Closes when the machine is back to idle.
struct ScreenConnectView: View {
    let open: ScreenOpen
    let onClose: () -> Void
    @State private var model: ScreenConnectModel?
    /// The connecting page's size and insets, as they settle.
    @State private var pane: (size: CGSize, insets: ScreenSizerDriver.PaneInsets)?
    @Environment(\.displayScale) private var displayScale
    @Environment(\.scenePhase) private var scenePhase
    @Environment(\.openURL) private var openURL

    var body: some View {
        // One view for every page, so `onDisappear` comes when the page goes, not when it changes.
        ZStack {
            if let model {
                page(model)
            } else {
                GeometryReader { proxy in
                    let insets = ScreenSizerDriver.PaneInsets(proxy.safeAreaInsets)
                    ScreenStatusPage(text: (open.name, Self.text(nil)), button: "Cancel", action: onClose)
                        .onChange(of: [proxy.size.width, proxy.size.height, insets.top, insets.leading, insets.bottom, insets.trailing],
                                  initial: true) { pane = (proxy.size, insets) }
                        .task {
                            // A new window, or the status bar going, settles its safe
                            // area after the first frame; sized before that, the session
                            // page asks the Mac for another display at once.
                            try? await Task.sleep(for: .milliseconds(250))
                            guard !Task.isCancelled, let pane else { return }
                            start(pane.size, pane.insets)
                        }
                }
                // As on the session page, so both measure the same pane.
                .statusBarHidden()
                .persistentSystemOverlays(.hidden)
            }
        }
        .screenPrivacyCover(name: open.name)
        .onChange(of: scenePhase) { if scenePhase != .inactive { model?.scene(active: scenePhase == .active) } }
        .onChange(of: model?.state) { if case .idle = model?.state { onClose() } }
        .onChange(of: model?.showsPicture == true, initial: true) { ScreenRotation.set(open.id, showing: $1) }
        // Also when the page goes without Done (a pairing link, a second offer,
        // the iPad window closing): no session may start that nothing shows.
        .onDisappear { model?.press(.done); ScreenRotation.set(open.id, showing: false) }
    }

    @ViewBuilder private func page(_ model: ScreenConnectModel) -> some View {
        if case .failed(let page) = model.state {
            ScreenFailureView(page: page, name: open.name) { button in
                switch button {
                case .showMeHow: openURL(SetupHelp.screenSharingURL)
                case .openSettings: if let url = URL(string: UIApplication.openSettingsURLString) { openURL(url) }
                default: model.press(button)
                }
            }
        } else if case .signingIn(let rejected) = model.state {
            NavigationStack {
                ScreenSignInView(name: open.name, store: open.store, account: model.account, rejected: rejected, connect: model.signIn)
                    .toolbar { ToolbarItem(placement: .cancellationAction) { Button("Cancel") { model.press(.done) } } }
            }
        } else if let session = model.session {
            ScreenSessionView(model: session, macName: open.name, reconnecting: model.state == .reconnecting,
                              notice: model.notSaved?.notice(device: ScreenEntryShared.device)) { model.press(.done) }
                .id(ObjectIdentifier(session))
        } else if model.state == .reconnecting {
            ScreenStatusPage(text: ScreenSessionMachine.backAfter(model.awayFor ?? 61, computer: open.name, unlock: ScreenEntryShared.unlock), button: "Cancel") { model.press(.done) }
        } else {
            ScreenStatusPage(text: (open.name, Self.text(model.state)), button: "Cancel") { model.press(.done) }
        }
    }

    private func start(_ size: CGSize, _ insets: ScreenSizerDriver.PaneInsets) {
        guard model == nil else { return }
        let container = CGSize(width: size.width + insets.leading + insets.trailing, height: size.height + insets.top + insets.bottom)
        // As the session lays out, so a Fill Mac is not resized at once.
        let insets = ScreenInputModeRecord(defaults: open.defaults).fit(for: open.computerID).insets(insets)
        let request = ScreenSizerDriver.request(container: container, safeAreaInsets: insets, deviceScale: displayScale,
                                                limits: ScreenConnector.highPerformanceLimits)
        ScreenSessionLog.write(ScreenSessionLog.pane("connect", container: container, insets: insets))
        let (open, scale) = (open, displayScale)
        model = ScreenConnectModel(credential: open.credential, remember: open.remember, display: request, connection: ScreenConnection(
            open: { try await open.connector.connect(hosts: open.hosts, displays: $0.map { [$0] } ?? [], start: $1, prompts: $2, progress: $3, onFallback: $4) },
            unlock: { if let id = open.computerID { await open.store.credential(for: id, reason: "Sign in to \(open.name)") } else { .none } },
            passwordSaved: { open.computerID.map(open.store.hasCredential) ?? false },
            keep: { answer in open.computerID.map { answer.keep(in: open.store, computerID: $0) } ?? .saved },
            daemonReachable: open.daemonReachable,
            makeSession: {
                ScreenSessionLog.write("screen connected")
                return ScreenSessionModel(session: $0, connectedWith: $1, deviceScale: scale, computerID: open.computerID, defaults: open.defaults)
            },
            log: ScreenSessionLog.write))
    }

    private static func text(_ state: ScreenSessionMachine.State?) -> String {
        switch state {
        case .connecting(.signingIn): "Signing in…"
        // Reported in Standard too, where nothing is made for this device.
        case .connecting(.preparing): "Setting up the screen…"
        case .connecting(.starting): "Starting High Performance…"
        case .connecting(.standard): "High Performance can't be used. Trying Standard…"
        case .choosing, .waitingForMac, .connecting(.waitingForMac): "Waiting for the Mac…"
        case .idle: "Disconnected."
        default: "Reaching the Mac…"
        }
    }

    /// A session that connected after Cancel is disconnected, not kept.
    static func keep(_ session: any RemoteSession) async -> Bool {
        guard Task.isCancelled else { return true }
        await session.disconnect()
        return false
    }
}

/// The iPhone app stays portrait; while a screen session shows the Mac (or
/// reconnects to it) the phone may turn, all but upside down, and leaving it
/// returns to portrait. The iPad turns every way. The app delegate answers
/// with `orientations`: it replaces Info.plist's lists, the iPad's too.
@MainActor
enum ScreenRotation {
    /// The pages showing a session now: two for a moment when one replaces another.
    private static var showing: Set<UUID> = []

    static func orientations(phone: Bool, showingScreen: Bool) -> UIInterfaceOrientationMask {
        guard phone else { return .all }
        return showingScreen ? .allButUpsideDown : .portrait
    }

    static func orientations(phone: Bool) -> UIInterfaceOrientationMask { orientations(phone: phone, showingScreen: !showing.isEmpty) }

    static var orientations: UIInterfaceOrientationMask { orientations(phone: UIDevice.current.userInterfaceIdiom == .phone) }

    static func set(_ page: UUID, showing shows: Bool) {
        let before = orientations
        if shows { showing.insert(page) } else { showing.remove(page) }
        guard UIDevice.current.userInterfaceIdiom == .phone, orientations != before else { return }
        for case let scene as UIWindowScene in UIApplication.shared.connectedScenes {
            for window in scene.windows {
                var controller = window.rootViewController
                while let shown = controller {
                    shown.setNeedsUpdateOfSupportedInterfaceOrientations()
                    controller = shown.presentedViewController
                }
            }
            if orientations == .portrait { scene.requestGeometryUpdate(.iOS(interfaceOrientations: .portrait)) }
        }
    }
}

extension View {
    /// iOS photographs the app for the switcher as it goes inactive, and keeps
    /// the picture on disk: the Mac's screen is covered whenever the app is
    /// not active.
    func screenPrivacyCover(name: String) -> some View { modifier(ScreenPrivacyCover(name: name)) }
}

private struct ScreenPrivacyCover: ViewModifier {
    let name: String
    @Environment(\.scenePhase) private var scenePhase

    func body(content: Content) -> some View {
        content.overlay {
            if scenePhase != .active {
                VStack(spacing: 8) {
                    Text(name).font(.headline)
                    Text("Hidden while Sheepdog is in the background").font(.footnote).foregroundStyle(.white.opacity(0.7))
                }
                .multilineTextAlignment(.center).foregroundStyle(.white).padding()
                .frame(maxWidth: .infinity, maxHeight: .infinity)
                .background(Color.black.ignoresSafeArea())
            }
        }
    }
}

/// A screen that did not connect or ended (boards 7, 8, 13; 9 in dark):
/// what happened, the fix, and the page's own buttons.
struct ScreenFailureView: View {
    let page: ScreenFailurePage
    let name: String
    let press: (ScreenFailurePage.Button) -> Void
    @Environment(\.dynamicTypeSize) private var typeSize

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 12) {
                Image(systemName: symbol).font(.title).foregroundStyle(warns ? Theme.danger : Theme.primaryText).accessibilityHidden(true)
                Text(page.title(computer: name)).font(.title2.bold()).foregroundStyle(Theme.ink).accessibilityAddTraits(.isHeader)
                Text(page.message(computer: name)).foregroundStyle(Theme.muted)
                if let detail = page.detail { Text("Details: \(detail)").font(.footnote).foregroundStyle(Theme.muted) }
                // At accessibility sizes the buttons scroll with the text, so none is pushed off the screen.
                if typeSize.isAccessibilitySize { buttons.padding(.top, 12) }
            }
            .frame(maxWidth: .infinity, alignment: .leading).padding(24)
        }
        .background(Color(.systemGroupedBackground).ignoresSafeArea())
        .safeAreaInset(edge: .bottom) {
            if !typeSize.isAccessibilitySize { buttons.padding().background(Color(.systemGroupedBackground)) }
        }
    }

    private var buttons: some View {
        VStack(spacing: 10) {
            // Done on every page: none is a dead end (back to the computer page).
            ForEach(Array((page.buttons.contains(.done) ? page.buttons : page.buttons + [.done]).enumerated()), id: \.offset) { index, button in
                let id = ScreenFailurePage.caseName(button)
                Button(Self.titles[id] ?? id) { press(button) }
                    .buttonStyle(PillButtonStyle(prominent: index == 0)).accessibilityIdentifier("screen.page.\(id)")
            }
        }
    }

    private var warns: Bool { page.kind == .localNetworkOff || page.kind == .notProven }

    private var symbol: String { Self.symbols[page.kind] ?? "display" }
    private static let symbols: [ScreenFailurePage.Kind: String] = [.cantReach: "wifi.slash", .asleep: "moon", .endedOnMac: "info.circle",
                                                                    .localNetworkOff: "wifi.exclamationmark", .notProven: "exclamationmark.triangle"]

    private static let titles = ["tryAgain": "Try again", "connectAgain": "Connect again", "showMeHow": "Show me how",
                                 "openSettings": "Open Settings", "done": "Done"]
}

/// The connecting steps and board 14 c, dark, with one button. Each step is
/// announced as it comes (board 10).
struct ScreenStatusPage: View {
    let text: (title: String, message: String)
    let button: String
    let action: () -> Void

    var body: some View {
        VStack(spacing: 16) {
            ScrollView {
                VStack(spacing: 12) {
                    Image(systemName: "display").font(.largeTitle).foregroundStyle(Theme.primaryText).accessibilityHidden(true)
                    Text(text.title).font(.title2.bold()).accessibilityAddTraits(.isHeader)
                    Text(text.message).foregroundStyle(.white.opacity(0.7)).accessibilityIdentifier("screen.test.status")
                    ProgressView().tint(.white)
                }
                .multilineTextAlignment(.center).frame(maxWidth: .infinity).padding(.top, 120)
            }
            Button(action: action) { Text(button).frame(maxWidth: .infinity).padding(.vertical, 12) }
                .background(.white.opacity(0.12), in: Capsule())
                .accessibilityIdentifier("screen.connect.close")
        }
        .padding(24).foregroundStyle(.white).background(Color.black.ignoresSafeArea())
        .environment(\.colorScheme, .dark)
        .statusBarHidden()
        .onChange(of: text.message) { AccessibilityNotification.Announcement(text.message).post() }
    }
}
