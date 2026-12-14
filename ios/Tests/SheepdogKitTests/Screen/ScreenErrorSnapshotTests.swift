#if os(iOS)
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

    func testBoard8cReconnectingAndBoard14cBackAfterAMinute() throws {
        try shoot("reconnecting") { Color(white: 0.2).overlay(alignment: .top) { ScreenReconnectingCard {} } }
        try shoot("back-after-60s") { ScreenStatusPage(text: ScreenSessionMachine.backAfter(180, computer: "Studio Mac"), button: "Cancel") {} }
    }
}
#endif
