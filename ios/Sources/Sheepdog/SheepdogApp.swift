import SheepdogKit
import SwiftUI

@main
struct SheepdogApp: App {
    @UIApplicationDelegateAdaptor(AppDelegate.self) private var appDelegate
    @StateObject private var model = SessionViewModel(settings: SheepdogApp.settings(), draftsFile: SheepdogApp.draftsFile(), offline: SheepdogApp.offline())
    /// The splash carries the launch screen's picture over to the first
    /// frame, then fades. Touches pass through it.
    @State private var showsSplash = true
    /// Until the splash has faded: sheets wait for it.
    @State private var splashCovering = true
    /// Across every window: the session goes to the background only when
    /// all of them have.
    @Environment(\.scenePhase) private var appPhase

    init() {
        #if DEBUG
        _ = DebugLaunch.launchedAt
        #endif
        ActionRunner.background = AppActionBackground()
    }

    /// A UI test's clean slate keeps no unsent words for the next one.
    private static func draftsFile() -> URL? {
        #if DEBUG
        if DebugLaunch.resetState { return nil }
        #endif
        return AgentDrafts.standardFile
    }

    /// Nor messages, chats or lists.
    private static func offline() -> OfflineKeeper {
        #if DEBUG
        if DebugLaunch.resetState { return OfflineKeeper() }
        #endif
        return .onDisk()
    }

    /// The UI walkthrough that drives this app against a `--voice=off`
    /// daemon starts from a clean slate, so a run never depends on what the
    /// last one saved. Debug builds only.
    private static func settings() -> SettingsStore {
        let store = SettingsStore()
        #if DEBUG
        if DebugLaunch.resetState {
            store.computers.removeAll()
            store.hasBeenConfigured = false
            store.keepListeningWhenLocked = true
            // A test that tried Hold to talk must not leave it on for the
            // next one (ReconnectUITests waits for "Listening").
            store.talkMode = .openMic
            store.forgetAgentWindowMode()
            store.defaults.removeObject(forKey: TechnicalEvents.key)
            store.defaults.removeObject(forKey: FactoryTaskGraphView.filterKey)
            AIConsent(defaults: store.defaults).forget()
            try? FileManager.default.removeItem(at: ConversationCache.standard().directory)
            // The one-time hints are cleared by the view model (all of
            // them, as `-sheepdogResetHints` does).
        }
        DebugLaunch.setAgentWindowMode(in: store)
        if let address = DebugLaunch.address {
            store.address = address
            store.hasBeenConfigured = true
        }
        if let computers = DebugLaunch.computers, !computers.isEmpty {
            store.computers.removeAll()
            for computer in computers { store.computers.save(computer, address: computer.addresses[0]) }
            store.computers.currentID = computers[0].daemonID
            store.hasBeenConfigured = true
        }
        #endif
        return store
    }

    var body: some Scene {
        WindowGroup {
            #if DEBUG
            if ProcessInfo.processInfo.arguments.contains("-sheepdogScreenSignIn") {
                ScreenSignInFixture()
            } else if ProcessInfo.processInfo.arguments.contains("-sheepdogLiveActivityGallery") {
                LiveActivityGallery()
            } else if ProcessInfo.processInfo.arguments.contains("-sheepdogCallGallery") {
                CallGallery().debugAnimationsOff()
            } else if let i = ProcessInfo.processInfo.arguments.firstIndex(of: "-sheepdogShowPrimer"),
                      i + 1 < ProcessInfo.processInfo.arguments.count,
                      let primer = PermissionPrimer(rawValue: ProcessInfo.processInfo.arguments[i + 1]) {
                PermissionPrimerView(primer: primer) { _ in }
            } else if let i = ProcessInfo.processInfo.arguments.firstIndex(of: "-sheepdogPairingScreen"),
                      i + 1 < ProcessInfo.processInfo.arguments.count {
                // The pairing screens for screenshots (no camera needed).
                PairingFlowView(stage: Self.pairingStage(ProcessInfo.processInfo.arguments[i + 1]))
                    .environmentObject(model)
            } else if ProcessInfo.processInfo.arguments.contains("-sheepdogCapsuleGallery") {
                CapsuleGallery()
            } else if let host = ProcessInfo.processInfo.environment["SHEEPDOG_SCREEN_TEST_HOST"] {
                // The opt-in real-Mac UI test (ScreenRealMacUITests).
                let environment = ProcessInfo.processInfo.environment
                ScreenTestLauncher(open: ScreenOpen(name: "Test Mac", hosts: [host], credential: ScreenCredential(
                    account: environment["SHEEPDOG_SCREEN_TEST_ACCOUNT"] ?? "", password: environment["SHEEPDOG_SCREEN_TEST_PASSWORD"] ?? ""),
                    // A made-up computer id keeps the input mode across launches.
                    computerID: environment["SHEEPDOG_SCREEN_TEST_COMPUTER"], store: MemoryScreenCredentialStore(),
                    connector: environment["SHEEPDOG_SCREEN_TEST_PORT"].flatMap(UInt16.init).map(ScreenConnector.port) ?? ScreenConnector()))
            } else {
                MainSceneRoot { mainView }
                    .overlay(alignment: .topLeading) {
                        if DebugLaunch.probeArgs {
                            Color.clear
                                .frame(width: 1, height: 1)
                                .allowsHitTesting(false)
                                .accessibilityElement()
                                .accessibilityIdentifier("debug.launchArgs")
                        }
                    }
            }
            #else
            MainSceneRoot { mainView }
            #endif
        }

        // iPad: a Mac's screen in a window of its own (Show screen).
        WindowGroup("Mac screen", id: ScreenWindowScene.id, for: ScreenWindowRoute.self) { $route in
            ScreenWindowScene(route: route)
        }

        // iPad: an agent in a window of its own (Open in New Window, or a
        // sidebar row dragged out). It has no capsule yet.
        WindowGroup("Agent", id: "agent", for: AgentWindowRoute.self) { $route in
            AgentWindowScene(route: route)
                .environmentObject(model)
                .environment(\.appPhase, appPhase)
        }
    }

    #if DEBUG
    private static func pairingStage(_ name: String) -> PairingStage {
        switch name {
        case "primer": return .primer
        case "denied": return .denied
        case "noCamera": return .noCamera
        case "scanning": return .scanning
        case "confirm": return .confirm(PairingCode(daemonID: "fixture-1", name: "Studio Mac", pin: "p", code: "c", addresses: ["192.168.1.20:7777", "203.0.113.9:7777"]))
        case "working": return .working("Studio Mac")
        case "paired": return .paired("Studio Mac")
        case "pairedMachineID": return .paired("M944QD4VY")
        case "expired": return .problem(.codeUsed)
        case "revoked": return .problem(.revoked)
        case "pinMismatch": return .problem(.pinMismatch)
        default: return .failed(title: "None of the code's addresses answered", detail: "Tried 192.168.1.20:7777. " + SetupHelp.unreachableFix)
        }
    }
    #endif

    private var mainView: some View {
        content
            .environment(\.appPhase, appPhase)
            .environment(\.splashShowing, splashCovering)
            .overlay {
                if showsSplash {
                    SplashView()
                        .allowsHitTesting(false)
                        .transition(.opacity)
                }
            }
            .task {
                #if DEBUG
                if DebugLaunch.splashHold { return }
                #endif
                // No hold: the launch screen has already shown the name. The
                // fade (opacity only, so Reduce Motion keeps it) covers the
                // main view's first layout.
                withAnimation(.easeOut(duration: 0.2)) { showsSplash = false }
                try? await Task.sleep(for: .milliseconds(200))
                splashCovering = false
                #if DEBUG
                // After start() has shown the first-run sheet, which
                // openDemo() closes first.
                if DebugLaunch.openDemo { model.openDemo() }
                #endif
            }
    }

    private var content: some View {
        MainView()
            .environmentObject(model)
            .onAppear { PushCoordinator.shared.model = model }
            // sheepdog://talk, sheepdog://agent/<pane id> (AppRoute).
            .onOpenURL { url in model.open(url: url) }
    }
}

/// The offline demo's screen: the app's own main view, on a view model
/// whose daemon is `DemoDaemon`. Closing it drops that view model and
/// everything the demo did.
struct DemoShell: View {
    let close: () -> Void
    @StateObject private var demo = SessionViewModel.makeDemo()

    var body: some View {
        MainView()
            .environmentObject(demo)
            .onAppear {
                demo.onLeaveDemo = close
                // An agent window opened from the demo shows its agents.
                SceneCoordinator.shared.demoModel = demo
            }
            .onDisappear { SceneCoordinator.shared.demoModel = nil }
    }
}

/// An action tapped just before the app leaves the foreground still lands:
/// iOS gives it a short background task (about 30 s) while any is in flight.
@MainActor
final class AppActionBackground: ActionBackground {
    func begin(_ name: String) -> () -> Void {
        var id = UIBackgroundTaskIdentifier.invalid
        let end = {
            guard id != .invalid else { return }
            UIApplication.shared.endBackgroundTask(id)
            id = .invalid
        }
        id = UIApplication.shared.beginBackgroundTask(withName: name) { end() }
        return end
    }
}
