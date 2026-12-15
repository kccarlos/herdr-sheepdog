import os
import RemoteDesktopCore
import SheepdogKit
import SwiftUI

/// Where Show screen opens (design Q4, board 6): on iPad a window of its own,
/// so the Mac's screen can sit beside Sheepdog; on iPhone a full-screen cover.
enum ScreenPlacement: Equatable {
    case window, cover

    init(supportsMultipleWindows: Bool) {
        self = supportsMultipleWindows ? .window : .cover
    }
}

/// The iPad screen window's value. iPadOS saves it to restore the window, so it
/// names the computer only, never its account or password.
struct ScreenWindowRoute: Hashable, Codable {
    let computerID: String
}

/// Held by a window while it shows a Mac. However the window goes (Done, a
/// swipe that skips `onDisappear`, iPadOS discarding it), its state goes
/// with it and lets the hold go, so the Mac never stays marked as showing.
final class ScreenWindowHold {}

/// Hands a screen session's sign-in to its window, in memory, taken once. A
/// window restored after a relaunch, or a second one for the same Mac, gets
/// nothing and says so.
@MainActor
final class ScreenWindows {
    static let shared = ScreenWindows()
    private struct Showing { weak var hold: ScreenWindowHold? }
    private var waiting: [String: ScreenOpen] = [:]
    private var showing: [String: Showing] = [:]

    /// What Show screen opens. A Mac already on screen keeps its session:
    /// iPadOS brings its window forward and no second password waits.
    func hand(_ open: ScreenOpen, computerID: String) -> ScreenWindowRoute {
        if showing[computerID]?.hold == nil { waiting[computerID] = open }
        return ScreenWindowRoute(computerID: computerID)
    }

    func isShowing(_ computerID: String) -> Bool { showing[computerID]?.hold != nil }

    /// The window keeps the hold for as long as it shows the Mac.
    func take(_ route: ScreenWindowRoute) -> (open: ScreenOpen, hold: ScreenWindowHold)? {
        guard let open = waiting.removeValue(forKey: route.computerID) else { return nil }
        let hold = ScreenWindowHold()
        showing[route.computerID] = Showing(hold: hold)
        return (open, hold)
    }

    /// The window closed: nothing it never took stays in memory.
    func closed(_ route: ScreenWindowRoute) {
        waiting[route.computerID] = nil
        showing[route.computerID] = nil
    }
}

/// The screen's own iPad window. Closing it ends the session, like Done
/// (board 6, note 4); Done closes it.
struct ScreenWindowScene: View {
    static let id = "screen"
    let route: ScreenWindowRoute?
    @State private var open: ScreenOpen?
    @State private var hold: ScreenWindowHold?
    @State private var looked = false
    @Environment(\.dismissWindow) private var dismissWindow

    var body: some View {
        // A view from the first frame: an empty Group never appears.
        ZStack {
            Color.clear
            if let open {
                ScreenConnectView(open: open) { dismissWindow() }
            } else if looked {
                ContentUnavailableView {
                    Label("This screen session has ended", systemImage: "display")
                } description: {
                    Text("To see the Mac again, open Settings in Sheepdog, choose the Mac and tap Show screen.")
                } actions: {
                    Button("Close this window") { dismissWindow() }
                        .accessibilityIdentifier("screen.window.close")
                }
            }
        }
        .onAppear {
            guard !looked else { return }
            let taken = route.flatMap { ScreenWindows.shared.take($0) }
            (open, hold, looked) = (taken?.open, taken?.hold, true)
        }
        .onDisappear { if let route { ScreenWindows.shared.closed(route) } }
    }
}

/// Logs each display change the sizer asks of the Mac, so a log shows one
/// call per rotation or split-view change and never a storm.
final class ScreenLoggedDisplays: DisplayConfiguration, @unchecked Sendable {
    private let inner: any DisplayConfiguration
    private let log: (String) -> Void
    private let calls = OSAllocatedUnfairLock(initialState: 0)

    init(_ inner: any DisplayConfiguration, log: @escaping (String) -> Void = ScreenSessionLog.write) {
        self.inner = inner
        self.log = log
    }

    var limits: DisplayConfigurationLimits { inner.limits }

    func setVirtualDisplays(_ requests: [VirtualDisplayRequest]) async throws {
        let call = calls.withLock { $0 += 1; return $0 }
        log("screen sizer call=\(call) ask=" + requests.map(ScreenSessionLog.size).joined(separator: ","))
        do {
            try await inner.setVirtualDisplays(requests)
            log("screen sizer call=\(call) done")
        } catch {
            log("screen sizer call=\(call) failed=\(ScreenFailurePage.caseName(error))")
            throw error
        }
    }

    func selectPhysicalDisplays(_ selection: PhysicalDisplaySelection) async throws {
        try await inner.selectPhysicalDisplays(selection)
    }
}

#if DEBUG
/// The real-Mac UI tests have no voice: one that holds nothing, and for the
/// sound test a small button that holds it.
@MainActor enum ScreenTestVoice {
    private static let owner = NSObject()
    private static let started: Void = VoiceAudioClaim.shared.set(false, by: owner)
    static func start() { _ = started }
    @ViewBuilder static var holdButton: some View {
        if ProcessInfo.processInfo.environment["SHEEPDOG_SCREEN_TEST_HOLD_VOICE"] != nil {
            let held = VoiceAudioClaim.shared.held
            Button(held ? "Release voice" : "Hold voice") { VoiceAudioClaim.shared.set(!held, by: owner) }
                .font(.system(size: 11)).padding(6).background(.black.opacity(0.6)).accessibilityIdentifier("screen.test.holdVoice")
        }
    }
}

/// The opt-in real-Mac UI tests: on iPhone the session fills this window, as
/// before; on iPad a button opens it in its own window the way Show screen
/// does. Either way the screen log lines are there for the test to read.
struct ScreenTestLauncher: View {
    let open: ScreenOpen
    @Environment(\.supportsMultipleWindows) private var supportsMultipleWindows
    @Environment(\.openWindow) private var openWindow
    private let tail = ScreenLogTail.shared

    init(open: ScreenOpen) {
        self.open = open
        ScreenTestVoice.start()
        ScreenSessionLog.write("screen test: launched \(ProcessInfo.processInfo.environment["SHEEPDOG_SCREEN_TEST_NONCE"] ?? "-")")   // the run script's launch
    }

    var body: some View {
        if ScreenPlacement(supportsMultipleWindows: supportsMultipleWindows) == .cover {
            ScreenConnectView(open: open) {}
                .overlay(alignment: .bottom) {
                    // The log for the test to read: in the accessibility tree, not on screen.
                    Text(tail.lines.joined(separator: "\n")).font(.system(size: 1)).foregroundStyle(.clear)
                        .allowsHitTesting(false).accessibilityIdentifier("screen.test.log")
                }
        } else {
            VStack(alignment: .leading, spacing: 12) {
                Button("Open the screen window") {
                    openWindow(id: ScreenWindowScene.id, value: ScreenWindows.shared.hand(open, computerID: "test-mac"))
                }
                .accessibilityIdentifier("screen.test.openWindow")
                ScrollView {
                    Text(tail.lines.joined(separator: "\n")).font(.caption.monospaced())
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .accessibilityIdentifier("screen.test.log")
                }
            }
            .padding(24)
        }
    }
}
#endif
