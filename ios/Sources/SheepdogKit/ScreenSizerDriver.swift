import CoreGraphics
import Foundation
import RemoteDesktopCore
import RemoteDesktopInteraction

/// Stub: the real driver follows the tests.
@MainActor
public final class ScreenSizerDriver {
    public struct PaneInsets: Equatable {
        public var top, leading, bottom, trailing: Double
        public init(top: Double = 0, leading: Double = 0, bottom: Double = 0, trailing: Double = 0) {
            self.top = top; self.leading = leading; self.bottom = bottom; self.trailing = trailing
        }
    }
    public var onFailure: ((Error) -> Void)?
    public init(configuration: any DisplayConfiguration, deviceScale: Double, debounce: Double = 0.35,
                now: @escaping () -> Double = { ProcessInfo.processInfo.systemUptime },
                sleep: @escaping (Double) async -> Void = { try? await Task.sleep(nanoseconds: UInt64($0 * 1e9)) }) {}
    public func markApplied(_ request: VirtualDisplayRequest?) {}
    public func paneChanged(container: CGSize, safeAreaInsets: PaneInsets) {}
    public func stop() {}
    func settle() async {}
}
