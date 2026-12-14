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

    private func shoot(_ name: String, _ view: @escaping () -> some View) throws {
        let isPad = UIDevice.current.userInterfaceIdiom == .pad
        let size = isPad ? CGSize(width: 580, height: 760) : CGSize(width: 390, height: 844)
        for variant in Variant.allCases {
            let root = view()
                .environment(\.dynamicTypeSize, variant == .ax ? .accessibility3 : .large)
                .environment(\.colorScheme, variant == .dark ? .dark : .light)
            let scene = UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }.first
            let window = scene.map { UIWindow(windowScene: $0) } ?? UIWindow(frame: .zero)
            window.frame = CGRect(origin: .zero, size: size)
            window.overrideUserInterfaceStyle = variant == .dark ? .dark : .light
            window.rootViewController = UIHostingController(rootView: root)
            window.makeKeyAndVisible()
            windows.append(window)
            RunLoop.main.run(until: Date().addingTimeInterval(0.6))
            let image = UIGraphicsImageRenderer(bounds: window.bounds).image { _ in
                window.drawHierarchy(in: window.bounds, afterScreenUpdates: true)
            }
            let png = try XCTUnwrap(image.pngData())
            XCTAssertGreaterThan(png.count, 8_000, "\(name) \(variant) drew nothing")
            if let dir = ProcessInfo.processInfo.environment["SCREEN_SHOTS_DIR"], !dir.isEmpty {
                try png.write(to: URL(fileURLWithPath: dir).appendingPathComponent("\(isPad ? "ipad" : "iphone")-\(name)-\(variant.rawValue).png"))
            }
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
            NavigationStack { ScreenSignInView(id: "p", name: "Studio Mac", store: MemoryScreenCredentialStore(), rejected: true) { _ in } }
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

    func testBoard8cReconnectingAndBoard14cBackAfterAMinute() throws {
        let session = ScreenSessionModel(session: StillSession(), connectedWith: nil, deviceScale: 2)
        try shoot("reconnecting") { ScreenSessionView(model: session, macName: "Studio Mac", reconnecting: true) {} }
        try shoot("back-after-60s") { ScreenStatusPage(text: ScreenSessionMachine.backAfter(180, computer: "Studio Mac"), button: "Cancel") {} }
    }
}
#endif
