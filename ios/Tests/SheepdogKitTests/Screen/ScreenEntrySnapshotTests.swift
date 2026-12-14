#if os(iOS)
import SwiftUI
import UIKit
import XCTest
@testable import Sheepdog
@testable import SheepdogKit

/// Pictures of the pages of design boards 1, 2 and 14 a/d in light, dark and
/// an accessibility text size, to compare with the boards. Written to
/// `SCREEN_SHOTS_DIR` when set (the run script sets it with
/// TEST_RUNNER_SCREEN_SHOTS_DIR); otherwise only drawn.
@MainActor
final class ScreenEntrySnapshotTests: XCTestCase {
    private var suite = ""
    private var defaults: UserDefaults!
    private var cacheDir: URL!
    private var windows: [UIWindow] = []

    override func setUp() async throws {
        try await super.setUp()
        suite = "ScreenEntrySnapshotTests.\(UUID().uuidString)"
        defaults = UserDefaults(suiteName: suite)!
        cacheDir = FileManager.default.temporaryDirectory.appendingPathComponent(suite, isDirectory: true)
    }

    override func tearDown() async throws {
        windows.forEach { $0.isHidden = true; $0.rootViewController = nil }
        defaults.removePersistentDomain(forName: suite)
        try? FileManager.default.removeItem(at: cacheDir)
        try await super.tearDown()
    }

    private var isPad: Bool { UIDevice.current.userInterfaceIdiom == .pad }

    /// A model with paired computers: documentation addresses only, so the
    /// probe the pages start never reaches a real machine.
    private func model(_ computers: [(String, String, ScreenSharingResult?)], current: String) -> SessionViewModel {
        let store = ComputerStore(defaults: defaults, secrets: InMemorySecretStore())
        let model = SessionViewModel(settings: SettingsStore(defaults: defaults, computers: store), cache: ConversationCache(directory: cacheDir))
        for (index, (id, name, result)) in computers.enumerated() {
            let address = "192.0.2.\(10 + index):7777"
            var computer = PairedComputer(daemonID: id, name: name, addresses: [address], pin: "pin-\(id)", deviceID: "dev",
                                          pairedAt: Date(timeIntervalSince1970: 1_796_000_000))
            computer.screenSharing = result.map { ScreenSharingCheck(result: $0, checkedAt: Date()) }
            store.save(computer, address: address)
        }
        store.currentID = current
        model.settings.hasBeenConfigured = true
        model.computersChanged()
        return model
    }

    private enum Variant: String, CaseIterable { case light, dark, ax }

    /// Draws `view` full screen (iPhone) or at the form-sheet size (iPad),
    /// once per variant.
    private func shoot(_ name: String, _ view: @escaping () -> some View) throws {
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
            RunLoop.main.run(until: Date().addingTimeInterval(0.8))
            let image = UIGraphicsImageRenderer(bounds: window.bounds).image { _ in
                window.drawHierarchy(in: window.bounds, afterScreenUpdates: true)
            }
            let png = try XCTUnwrap(image.pngData())
            XCTAssertGreaterThan(Self.inkedShare(image), 0.01, "\(name) \(variant) drew nothing")
            if let dir = ProcessInfo.processInfo.environment["SCREEN_SHOTS_DIR"], !dir.isEmpty {
                let device = isPad ? "ipad" : "iphone"
                try png.write(to: URL(fileURLWithPath: dir).appendingPathComponent("\(device)-\(name)-\(variant.rawValue).png"))
            }
            window.isHidden = true
        }
    }

    /// The share of pixels that differ from the top-left one: a blank page is 0.
    private static func inkedShare(_ image: UIImage) -> Double {
        guard let cg = image.cgImage else { return 0 }
        let (w, h) = (cg.width, cg.height)
        var buf = [UInt8](repeating: 0, count: w * h * 4)
        let ctx = CGContext(data: &buf, width: w, height: h, bitsPerComponent: 8, bytesPerRow: w * 4,
                            space: CGColorSpaceCreateDeviceRGB(), bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)
        ctx?.draw(cg, in: CGRect(x: 0, y: 0, width: w, height: h))
        var differ = 0
        for i in stride(from: 0, to: buf.count, by: 4) where abs(Int(buf[i]) - Int(buf[0])) + abs(Int(buf[i + 1]) - Int(buf[1])) + abs(Int(buf[i + 2]) - Int(buf[2])) > 24 {
            differ += 1
        }
        return Double(differ) / Double(w * h)
    }

    /// A screen page as pushed under Settings' inline root.
    private static func page(_ view: some View) -> some View {
        NavigationStack { view.navigationBarTitleDisplayMode(.inline) }
    }

    func testBoard1OneComputerSettings() throws {
        let model = model([("mac", "Studio Mac", .mac)], current: "mac")
        try shoot("1a-settings") { SettingsView(meter: VoiceMeter()).environmentObject(model) }
    }

    func testBoard1SeveralComputersMacAndLinux() throws {
        let model = model([("mac", "Studio Mac", .mac), ("box", "Build Box", .notFound)], current: "mac")
        try shoot("1b-mac-page") { NavigationStack { ComputerSettingsView(id: "mac", done: {}) }.environmentObject(model) }
        try shoot("1c-linux-page") { NavigationStack { ComputerSettingsView(id: "box", done: {}) }.environmentObject(model) }
    }

    func testBoard2Pages() throws {
        let saved = FakeScreenCredentialStore()
        saved.saved["mac"] = ScreenCredential(account: "studio", password: "not-a-real-password")
        let device = isPad ? "iPad" : "iPhone"
        try shoot("2a-first-time") { Self.page(ScreenFirstTimeView(id: "mac", name: "Studio Mac", host: "192.0.2.10")) }
        try shoot("2b-sign-in") { Self.page(ScreenSignInView(id: "mac", name: "Studio Mac", store: FakeScreenCredentialStore(), device: device) { _ in }) }
        try shoot("2d-screen-sign-in") { Self.page(ScreenAccountView(id: "mac", name: "Studio Mac", store: saved, device: device)) }
    }

    func testBoard14NoPasscodeAndIPadSheet() throws {
        let noPasscode = FakeScreenCredentialStore()
        noPasscode.canRemember = false
        let device = isPad ? "iPad" : "iPhone"
        try shoot("14a-no-passcode") { Self.page(ScreenSignInView(id: "mac", name: "Studio Mac", store: noPasscode, device: device) { _ in }) }
    }
}
#endif
