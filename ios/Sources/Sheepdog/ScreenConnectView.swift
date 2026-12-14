import RemoteDesktopCore
import SheepdogKit
import SwiftUI

/// A screen session asked for from the computer page (PR 5's
/// `SessionViewModel.screenRequest`, taken and cleared at once): the Mac's
/// name, where to reach it and its account, in memory only.
struct ScreenOpen: Identifiable {
    let id = UUID()
    let name: String
    let hosts: [String]
    let credential: ScreenCredential

    /// Takes the request and clears it at once, since it holds the password;
    /// nil when there is none or the computer has gone.
    @MainActor static func take(from model: SessionViewModel) -> ScreenOpen? {
        guard let request = model.screenRequest else { return nil }
        model.screenRequest = nil
        let computers = model.settings.computers
        guard let computer = computers.computer(request.computerID) else { return nil }
        return ScreenOpen(name: computer.displayName, hosts: ScreenEntry.hosts(computer, inUse: computers.address(for: request.computerID)),
                          credential: request.credential)
    }
}

/// Connects (High Performance only, PR 3's connector, sized for this pane by
/// PR 4's request) and then shows the session. The steps and failures here
/// are plain text until PR 10's pages replace them.
struct ScreenConnectView: View {
    let open: ScreenOpen
    let onClose: () -> Void
    @State private var model: ScreenSessionModel?
    @State private var status = "Reaching the Mac…"
    @State private var failed = false
    @Environment(\.displayScale) private var displayScale

    var body: some View {
        if let model {
            ScreenSessionView(model: model, macName: open.name) {
                (self.model, failed, status) = (nil, true, "Disconnected.")
                onClose()
            }        } else {
            GeometryReader { proxy in
                VStack(alignment: .leading, spacing: 16) {
                    Text(open.name).font(.title2.bold()).accessibilityAddTraits(.isHeader)
                    Text(status).foregroundStyle(.secondary).accessibilityIdentifier("screen.test.status")
                    Spacer()
                    Button(failed ? "Done" : "Cancel", action: onClose)
                        .frame(maxWidth: .infinity).padding(.vertical, 12)
                        .background(.white.opacity(0.12), in: Capsule())
                        .accessibilityIdentifier("screen.connect.close")
                }
                .padding(24)
                .foregroundStyle(.white)
                .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
                .background(Color.black.ignoresSafeArea())
                // The session page hides them too: the pane asked for at connect is the one it shows.
                .statusBarHidden()
                .persistentSystemOverlays(.hidden)
                .task { await connect(proxy.size, ScreenSizerDriver.PaneInsets(proxy.safeAreaInsets)) }
            }
        }
    }

    private func connect(_ size: CGSize, _ insets: ScreenSizerDriver.PaneInsets) async {
        let container = CGSize(width: size.width + insets.leading + insets.trailing, height: size.height + insets.top + insets.bottom)
        let request = ScreenSizerDriver.request(container: container, safeAreaInsets: insets, deviceScale: displayScale,
                                                limits: ScreenConnector.highPerformanceLimits)
        // Someone signed in at the Mac (board 3 b) comes with PR 10; until then, a session of its own.
        let prompts = ScreenPrompts(account: open.credential.account, password: open.credential.password) { prompt in
            if case .sessionSelect = prompt { return .sessionChoice(.logInAsSelf) }
            return .cancel
        }
        do {
            let session = try await ScreenConnector().connect(hosts: open.hosts, displays: request.map { [$0] } ?? [], prompts: prompts) { phase in
                Task { @MainActor in status = Self.text(ScreenStep(phase)) }
            }
            guard await Self.keep(session) else { return }
            ScreenSessionLog.write("screen connected")
            model = ScreenSessionModel(session: session, connectedWith: request, deviceScale: displayScale)
        } catch let error as ScreenConnectFailure {
            let page = error.failures.last.flatMap { ScreenFailurePage($0) }
            (failed, status) = (true, "Didn't connect: \(page?.kind.rawValue ?? "cancelled") \(page?.detail ?? "")")
        } catch {
            (failed, status) = (true, "Didn't connect.")
        }
    }

    /// A session that connected after Cancel is disconnected, not kept.
    static func keep(_ session: any RemoteSession) async -> Bool {
        guard Task.isCancelled else { return true }
        await session.disconnect()
        return false
    }

    private static func text(_ step: ScreenStep) -> String {
        switch step {
        case .reaching: "Reaching the Mac…"
        case .signingIn: "Signing in…"
        case .waitingForMac: "Waiting for the Mac…"
        case .preparing: "Preparing a screen for this device…"
        case .starting: "Starting High Performance…"
        }
    }
}
