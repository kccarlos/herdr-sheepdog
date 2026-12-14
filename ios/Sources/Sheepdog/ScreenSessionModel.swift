import Foundation
import Observation
import RemoteDesktopCore
import RemoteDesktopInteraction
import SheepdogKit

// Stub: the tests come first (design PR 6).
@MainActor @Observable
final class ScreenChrome {
    private(set) var toolbarShown = true
    private(set) var detailsShown = false
    var voiceOverRunning = false
    init(sleep: @escaping (Duration) async -> Void = { try? await Task.sleep(for: $0) }) {}
    func touched() {}
    func showDetails() {}
    func settle() async {}
}

@MainActor @Observable
final class ScreenSessionModel {
    let keys: ScreenKeySender
    private(set) var codec: String?
    private(set) var screenLocked = false
    private(set) var ended: DisconnectReason?
    private(set) var viewport = ViewportModel()
    private(set) var sizer: ScreenSizerDriver?
    private(set) var inputsMarked = 0
    var details: String { "" }
    var badgeAccessibilityLabel: String { "" }

    init(session: any RemoteSession, connectedWith request: VirtualDisplayRequest?, deviceScale: Double,
         makeSizer: @escaping (any DisplayConfiguration) -> ScreenSizerDriver) {
        keys = ScreenKeySender(sink: RecordingInputSink())
    }

    func start() {}
    func layout(container: CGSize, safeAreaInsets: ScreenSizerDriver.PaneInsets, keyboardHeight: Double) {}
    func stop() async {}
}
