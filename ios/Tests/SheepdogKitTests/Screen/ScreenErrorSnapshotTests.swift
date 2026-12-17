#if os(iOS)
import RemoteDesktopCore
import SwiftUI
import UIKit
import XCTest
@testable import Sheepdog
@testable import SheepdogKit

/// Pictures of boards 7, 8, 13 and 14 c in light, dark and an accessibility
/// text size, to compare with the boards. Written to `SCREEN_SHOTS_DIR` when
/// set; otherwise only drawn. Each must draw, and its buttons must be the
/// page's own.
@MainActor
final class ScreenErrorSnapshotTests: XCTestCase {
    private var windows: [UIWindow] = []

    override func tearDown() async throws {
        windows.forEach { $0.isHidden = true; $0.rootViewController = nil }
        try await super.tearDown()
    }

    private enum Variant: String, CaseIterable { case light, dark, ax }

    private static var shotsDir: String? { ProcessInfo.processInfo.environment["SCREEN_SHOTS_DIR"].flatMap { $0.isEmpty ? nil : $0 } }

    /// Without pictures a variant only checks that something drew, so only
    /// dark (a page that draws nothing there) and the accessibility size
    /// (the likeliest to break) are drawn then.
    private static var variants: [Variant] { shotsDir == nil ? [.dark, .ax] : Variant.allCases }

    private var isPad: Bool { UIDevice.current.userInterfaceIdiom == .pad }

    /// Draws `view` once `ready` holds for the picture, or after 5 s. For
    /// the board pictures it settles first, as it always did.
    private func draw(_ view: some View, dark: Bool = false, until ready: (UIImage) -> Bool) -> UIImage {
        let scene = UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }.first
        let window = scene.map { UIWindow(windowScene: $0) } ?? UIWindow(frame: .zero)
        window.frame = CGRect(origin: .zero, size: isPad ? CGSize(width: 580, height: 760) : CGSize(width: 390, height: 844))
        window.overrideUserInterfaceStyle = dark ? .dark : .light
        window.rootViewController = UIHostingController(rootView: view)
        window.makeKeyAndVisible()
        windows.append(window)
        // sleep-ok: only when writing the board pictures, as before
        if Self.shotsDir != nil { RunLoop.main.run(until: Date().addingTimeInterval(0.6)) }
        window.layoutIfNeeded()
        func picture() -> UIImage {
            UIGraphicsImageRenderer(bounds: window.bounds).image { _ in
                window.drawHierarchy(in: window.bounds, afterScreenUpdates: true)
            }
        }
        var image = picture()
        let deadline = Date().addingTimeInterval(5)
        while !ready(image), Date() < deadline {
            // sleep-ok: polls for drawn content, with a deadline
            RunLoop.main.run(until: Date().addingTimeInterval(0.05))
            image = picture()
        }
        return image
    }

    private func shoot(_ name: String, _ view: @escaping () -> some View) throws {
        for variant in Self.variants {
            let root = view()
                .environment(\.dynamicTypeSize, variant == .ax ? .accessibility3 : .large)
                .environment(\.colorScheme, variant == .dark ? .dark : .light)
            // Ink, not PNG size: a blank page at 3x compresses to more than 8 KB.
            let image = draw(root, dark: variant == .dark) { ScreenEntrySnapshotTests.inkedShare($0) > 0.01 }
            let png = try XCTUnwrap(image.pngData())
            XCTAssertGreaterThan(ScreenEntrySnapshotTests.inkedShare(image), 0.01, "\(name) \(variant) drew nothing")
            if let dir = Self.shotsDir {
                try png.write(to: URL(fileURLWithPath: dir).appendingPathComponent("\(isPad ? "ipad" : "iphone")-\(name)-\(variant.rawValue).png"))
            }
        }
    }

    /// Privacy 2: iOS photographs the app for the switcher as it goes
    /// inactive, so the Mac's screen is covered whenever the app is not active.
    func testTheMacScreenIsCoveredWheneverTheAppIsNotActive() throws {
        // One pixel near the top left, read as RGBA.
        func corner(_ image: UIImage) -> [UInt8] {
            var rgba = [UInt8](repeating: 0, count: 4)
            guard let pixel = image.cgImage?.cropping(to: CGRect(x: 30 * image.scale, y: 80 * image.scale, width: 1, height: 1)) else { return rgba }
            let context = CGContext(data: &rgba, width: 1, height: 1, bitsPerComponent: 8, bytesPerRow: 4,
                                    space: CGColorSpaceCreateDeviceRGB(), bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)
            context?.draw(pixel, in: CGRect(x: 0, y: 0, width: 1, height: 1))
            return rgba
        }
        for (phase, covered) in [(ScenePhase.active, false), (.inactive, true), (.background, true)] {
            // Waits for the expected picture: the cover's opaque dark, or the
            // screen's red (not a blank window, white or clear, which is neither).
            let image = draw(Color.red.ignoresSafeArea().screenPrivacyCover(name: "Studio Mac").environment(\.scenePhase, phase)) {
                let rgba = corner($0)
                return covered ? rgba[0] < 60 && rgba[3] > 200 : rgba[0] > 200 && rgba[1] < 60
            }
            let rgba = corner(image)
            XCTAssertEqual(rgba[0] < 60, covered, "\(phase): \(rgba)")
        }
    }

    func testEveryFailurePage() throws {
        for kind in ScreenFailurePage.Kind.allCases where kind != .wrongPassword {
            let page = ScreenFailurePage(kind, detail: kind == .stoppedHalfway ? "timedOut(preparingDisplays)" : nil)
            try shoot("error-\(kind.rawValue)") { ScreenFailureView(page: page, name: "Studio Mac") { _ in } }
        }
    }

    func testBoard7aTheSignInPageAfterARejectedPassword() throws {
        try shoot("error-wrongPassword") {
            NavigationStack { ScreenSignInView(name: "Studio Mac", store: MemoryScreenCredentialStore(), rejected: true) { _ in } }
        }
    }

    func testBoard8bTheFaceIDNote() throws {
        try shoot("note-faceIDCancelled") {
            Form { ScreenFaceIDNote(tryAgain: {}, typePassword: {}) }
        }
    }

    /// Board 6: an iPad screen window iPadOS restored with nothing to show.
    func testTheEndedScreenWindow() throws {
        try shoot("window-ended") { ScreenWindowScene(route: ScreenWindowRoute(computerID: "nothing-waiting")) }
    }

    private final class StillSession: RemoteSession, @unchecked Sendable {
        final class Sink: InputSink, @unchecked Sendable { func send(_ event: InputEvent) {} }
        let sink = Sink()
        var info: RemoteDesktopCore.SessionInfo {
            RemoteDesktopCore.SessionInfo(backendID: "fake", mode: .highPerformance, remoteName: "Mac", securityDescription: "SRP",
                                          isTunnelled: false, isEncrypted: true, isServerAuthenticated: true)
        }
        var state: RemoteDesktopCore.SessionState { .connected }
        var layout: DesktopLayout { DesktopLayout(generation: 1, displays: []) }
        var capabilities: SessionCapabilities { SessionCapabilities() }
        func events() -> AsyncStream<RemoteDesktopCore.SessionEvent> { AsyncStream { _ in } }
        func frames(for display: DisplayID) -> FrameMailbox { FrameMailbox() }
        func cursor() -> AsyncStream<CursorState> { AsyncStream { _ in } }
        var input: any InputSink { sink }
        func suspend() async {}
        func resume() async {}
        func disconnect() async {}
    }

    /// Boards 15 and 17: the badge names the input in both modes, the toolbar
    /// in one row at 390 pt and in two at the accessibility size, and the
    /// Trackpad hint card under it.
    func testBoard8cReconnectingAndBoard14cBackAfterAMinute() throws {
        let session = ScreenSessionModel(session: StillSession(), connectedWith: nil, deviceScale: 2)
        try shoot("reconnecting") { ScreenSessionView(model: session, macName: "Studio Mac", reconnecting: true) {} }
        try shoot("back-after-60s") { ScreenStatusPage(text: ScreenSessionMachine.backAfter(180, computer: "Studio Mac", unlock: "Face ID"), button: "Cancel") {} }
    }
}
#endif
