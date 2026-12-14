#if DEBUG
import RemoteDesktopCore
import SheepdogKit
import SwiftUI

/// Opens a Mac's screen at launch for the opt-in real-Mac UI test
/// (ScreenRealMacUITests), until the computer page's row and sign-in pages
/// (PRs 5 and 10) exist. The account and password come from the launch
/// environment; neither is shown or logged.
struct ScreenTestLaunch: View {
    let host: String
    @State private var model: ScreenSessionModel?
    @State private var status = "Connecting…"
    @Environment(\.displayScale) private var displayScale

    var body: some View {
        if let model {
            ScreenSessionView(model: model, macName: "Test Mac") {
                self.model = nil
                status = "Ended"
            }
        } else {
            GeometryReader { proxy in
                Text(status).frame(maxWidth: .infinity, maxHeight: .infinity)
                    .accessibilityIdentifier("screen.test.status")
                    .task { await connect(proxy.size, ScreenSizerDriver.PaneInsets(proxy.safeAreaInsets)) }
            }
        }
    }

    private func connect(_ size: CGSize, _ insets: ScreenSizerDriver.PaneInsets) async {
        let environment = ProcessInfo.processInfo.environment
        let container = CGSize(width: size.width + insets.leading + insets.trailing, height: size.height + insets.top + insets.bottom)
        let request = ScreenSizerDriver.request(container: container, safeAreaInsets: insets, deviceScale: displayScale,
                                                limits: ScreenConnector.highPerformanceLimits)
        let prompts = ScreenPrompts(account: environment["SHEEPDOG_SCREEN_TEST_ACCOUNT"] ?? "",
                                    password: environment["SHEEPDOG_SCREEN_TEST_PASSWORD"] ?? "") { prompt in
            if case .sessionSelect = prompt { return .sessionChoice(.logInAsSelf) }
            return .cancel
        }
        do {
            let session = try await ScreenConnector().connect(hosts: [host], displays: request.map { [$0] } ?? [], prompts: prompts) { phase in
                Task { @MainActor in status = "\(ScreenStep(phase))" }
            }
            model = ScreenSessionModel(session: session, connectedWith: request, deviceScale: displayScale)
        } catch let error as ScreenConnectFailure {
            let page = error.failures.last.flatMap { ScreenFailurePage($0) }
            status = "Failed: \(page?.kind.rawValue ?? "cancelled") \(page?.detail ?? "")"
        } catch {
            status = "Failed"
        }
    }
}
#endif
