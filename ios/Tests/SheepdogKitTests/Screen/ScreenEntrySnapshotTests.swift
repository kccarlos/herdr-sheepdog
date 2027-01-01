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

    private static var shotsDir: String? { ProcessInfo.processInfo.environment["SCREEN_SHOTS_DIR"].flatMap { $0.isEmpty ? nil : $0 } }

    /// Draws `view` full screen (iPhone) or at the form-sheet size (iPad),
    /// once per variant for the pictures. Without them a variant only checks
    /// that something drew, so only dark and the accessibility size (the
    /// likeliest to break) are drawn.
    private func shoot(_ name: String, _ view: @escaping () -> some View) throws {
        let size = isPad ? CGSize(width: 580, height: 760) : CGSize(width: 390, height: 844)
        for variant in Self.shotsDir == nil ? [Variant.dark, .ax] : Variant.allCases {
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
            // The board pictures settle as they always did; the check polls.
            // sleep-ok: only when writing the board pictures, as before
            if Self.shotsDir != nil { RunLoop.main.run(until: Date().addingTimeInterval(0.8)) }
            window.layoutIfNeeded()
            func picture() -> UIImage {
                UIGraphicsImageRenderer(bounds: window.bounds).image { _ in
                    window.drawHierarchy(in: window.bounds, afterScreenUpdates: true)
                }
            }
            var image = picture()
            let deadline = Date().addingTimeInterval(5)
            while Self.inkedShare(image) <= 0.01, Date() < deadline {
                // sleep-ok: polls for drawn content, with a deadline
                RunLoop.main.run(until: Date().addingTimeInterval(0.05))
                image = picture()
            }
            let png = try XCTUnwrap(image.pngData())
            XCTAssertGreaterThan(Self.inkedShare(image), 0.01, "\(name) \(variant) drew nothing")
            if let dir = Self.shotsDir {
                let device = isPad ? "ipad" : "iphone"
                try png.write(to: URL(fileURLWithPath: dir).appendingPathComponent("\(device)-\(name)-\(variant.rawValue).png"))
            }
            window.isHidden = true
        }
    }

    /// The share of pixels that differ from the top-left one: a blank page is
    /// 0. Every 7th pixel is read (a full scan is slow in a Debug build).
    static func inkedShare(_ image: UIImage) -> Double {
        guard let cg = image.cgImage else { return 0 }
        let (w, h) = (cg.width, cg.height)
        var buf = [UInt8](repeating: 0, count: w * h * 4)
        let ctx = CGContext(data: &buf, width: w, height: h, bitsPerComponent: 8, bytesPerRow: w * 4,
                            space: CGColorSpaceCreateDeviceRGB(), bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)
        ctx?.draw(cg, in: CGRect(x: 0, y: 0, width: w, height: h))
        var differ = 0, read = 0
        for i in stride(from: 0, to: buf.count, by: 4 * 7) {
            read += 1
            if abs(Int(buf[i]) - Int(buf[0])) + abs(Int(buf[i + 1]) - Int(buf[1])) + abs(Int(buf[i + 2]) - Int(buf[2])) > 24 { differ += 1 }
        }
        return Double(differ) / Double(max(1, read))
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
        try shoot("2b-sign-in") { Self.page(ScreenSignInView(name: "Studio Mac", store: FakeScreenCredentialStore(), device: device) { _ in }) }
        try shoot("2d-screen-sign-in") { Self.page(ScreenAccountView(id: "mac", name: "Studio Mac", store: saved, device: device)) }
    }

    func testBoard14NoPasscodeAndIPadSheet() throws {
        let noPasscode = FakeScreenCredentialStore()
        noPasscode.canRemember = false
        let device = isPad ? "iPad" : "iPhone"
        try shoot("14a-no-passcode") { Self.page(ScreenSignInView(name: "Studio Mac", store: noPasscode, device: device) { _ in }) }
    }
    /// Catches a route left for a later Settings, or Settings moved away from
    /// another window or taken from the pairing flow, consent or a primer.
    func testAScreenRouteIsSetOnlyWhenSettingsOpensFresh() {
        XCTAssertEqual(SessionViewModel.screenRouteStart(presented: nil), .openFresh)
        for sheet: Presentation in [.newAgent, .spaces, .connection, .newFactoryProject, .movedAgents(.later),
                                     .card(ScreenCard(cardID: "c", kind: .card, title: "T", markdown: "- one"))] {
            XCTAssertEqual(SessionViewModel.screenRouteStart(presented: sheet), .replaceSheet, sheet.id)
        }
        for up: Presentation in [.settings, .pairing(.scanning), .consent, .demo, .primer(.microphone)] {
            XCTAssertEqual(SessionViewModel.screenRouteStart(presented: up), .ignore, up.id)
        }
    }

    /// Catches the current computer's page opened for another computer's
    /// agent, or a page pushed for a computer that was removed.
    func testTheScreenRouteOpensTheAgentsComputerPage() {
        XCTAssertEqual(SettingsView.screenPath("B", computers: ["A", "B"], several: true), [.computer("B")])
        XCTAssertEqual(SettingsView.screenPath("A", computers: ["A", "B"], several: true), [.computer("A")])
        XCTAssertEqual(SettingsView.screenPath("A", computers: ["A"], several: false), [])
        XCTAssertEqual(SettingsView.screenPath("gone", computers: ["A", "B"], several: true), [])
    }

    /// Catches a cancelled Face ID taken for "no password": the agent's routed
    /// Settings then closes instead of pushing the sign-in page.
    func testBeginTellsACancelledFaceIDFromAPassword() async {
        let model = model([("mac", "Studio Mac", .mac)], current: "mac")
        let store = FakeScreenCredentialStore()
        store.saved["mac"] = ScreenCredential(account: "studio", password: "not-a-real-password")
        var path: [SettingsPage] = []
        let binding = Binding(get: { path }, set: { path = $0 })
        store.read = .cancelled
        let cancelled = await ScreenEntryShared.begin(model, id: "mac", name: "Studio Mac", path: binding, store: store)
        XCTAssertFalse(cancelled)
        XCTAssertEqual(path, [], "no sign-in page after a cancel")
        XCTAssertNil(model.screenHandoff.computerID)
        store.read = nil
        let found = await ScreenEntryShared.begin(model, id: "mac", name: "Studio Mac", path: binding, store: store)
        XCTAssertTrue(found)
        XCTAssertEqual(model.screenHandoff.computerID, "mac", "Face ID gave the password: handed to the session")
    }

    // MARK: What the rows show and do (assertions that can fail, not pictures)

    /// Hosts `view` in a light window on the app's scene; callers wait for
    /// the rows they expect.
    private func show(_ view: some View) {
        let scene = UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }.first
        let window = scene.map { UIWindow(windowScene: $0) } ?? UIWindow(frame: .zero)
        window.frame = CGRect(x: 0, y: 0, width: 390, height: 844)
        window.rootViewController = UIHostingController(rootView: view)
        window.makeKeyAndVisible()
        windows.append(window)
    }

    /// The rows of the list in the shown window (List is a collection view;
    /// SwiftUI builds no accessibility tree in a unit test, so count rows).
    private func rows() -> Int {
        func find(_ view: UIView) -> UICollectionView? {
            (view as? UICollectionView) ?? view.subviews.lazy.compactMap(find).first
        }
        guard let list = windows.last(where: { !$0.isHidden }).flatMap(find) else { return -1 }
        return (0..<list.numberOfSections).reduce(0) { $0 + list.numberOfItems(inSection: $1) }
    }

    /// The row count once it reaches `expected`, or what it is after 5 s
    /// (popping back takes longer on a loaded Mac).
    private func rows(reaching expected: Int) -> Int {
        let deadline = Date().addingTimeInterval(5)
        while rows() != expected, Date() < deadline { RunLoop.main.run(until: Date().addingTimeInterval(0.1)) }
        return rows()
    }

    func testShowScreenOnlyForAMacAndScreenSignInOnlyWithASavedPassword() {
        let model = model([("mac", "Studio Mac", .mac), ("box", "Build Box", .notFound)], current: "mac")
        let store = FakeScreenCredentialStore()
        // The count once it reaches `expected`, read again a moment later so
        // a row that comes in late (one too many) is still seen.
        func shown(_ id: String, expecting expected: Int) -> Int {
            windows.forEach { $0.isHidden = true }
            show(NavigationStack { List { Text("Top"); ScreenRows(id: id, store: store) } }.environmentObject(model))
            _ = rows(reaching: expected)
            // sleep-ok: a short look for a row that comes in late, after the poll
            RunLoop.main.run(until: Date().addingTimeInterval(0.15))
            return rows()
        }
        XCTAssertEqual(shown("mac", expecting: 2), 2, "Show screen, no Screen sign-in before a password is saved")
        XCTAssertEqual(shown("box", expecting: 1), 1, "a computer without Screen Sharing has neither")
        store.saved["mac"] = ScreenCredential(account: "studio", password: "not-a-real-password")
        XCTAssertEqual(shown("mac", expecting: 3), 3, "Show screen and Screen sign-in")
        XCTAssertEqual(shown("box", expecting: 1), 1)
    }

    /// Whether `done` holds within 5 s: a push, pop or cover that has
    /// finished, seen by the stand-in's own appear and disappear.
    private func until(_ done: () -> Bool) -> Bool {
        let deadline = Date().addingTimeInterval(5)
        // sleep-ok: polls for a lasting state, with a deadline
        while !done(), Date() < deadline { RunLoop.main.run(until: Date().addingTimeInterval(0.05)) }
        return done()
    }

    // slow: hosts a real NavigationStack in a window, about 2 s
    func testScreenSignInFollowsAFirstSaveAndForgetWhenThePageComesBack() {
        let model = model([("mac", "Studio Mac", .mac)], current: "mac")
        let store = FakeScreenCredentialStore()
        let nav = ScreenRowsPath()
        show(ScreenRowsHost(nav: nav, store: store).environmentObject(model))
        XCTAssertEqual(rows(reaching: 1), 1, "Show screen only")
        XCTAssertTrue(until { nav.listShown }, "the list is on screen")
        nav.path = [.about]
        XCTAssertTrue(until { !nav.listShown }, "the page is pushed over the list")
        store.saved["mac"] = ScreenCredential(account: "studio", password: "not-a-real-password")
        nav.path = []
        XCTAssertEqual(rows(reaching: 2), 2, "a first save shows Screen sign-in on the way back")
        XCTAssertTrue(nav.listShown, "the list is back")
        nav.path = [.about]
        XCTAssertTrue(until { !nav.listShown }, "the page is pushed over the list again")
        store.forget(computerID: "mac")
        nav.path = []
        XCTAssertEqual(rows(reaching: 1), 1, "Forget removes it on the way back")
    }

    // slow: hosts a real NavigationStack and a cover in a window, about 2 s
    func testScreenSignInShowsOnceTheScreenCoverSavedAFirstPassword() {
        let model = model([("mac", "Studio Mac", .mac)], current: "mac")
        let store = FakeScreenCredentialStore()
        let nav = ScreenRowsPath()
        show(ScreenRowsHost(nav: nav, store: store).environmentObject(model))
        XCTAssertEqual(rows(reaching: 1), 1)
        nav.cover = true
        XCTAssertTrue(until { nav.coverShown }, "the cover is up")
        store.saved["mac"] = ScreenCredential(account: "studio", password: "not-a-real-password")
        nav.cover = false
        XCTAssertEqual(rows(reaching: 2), 2, "the save after the Mac took the password shows Screen sign-in")
    }

    func testRemovingAComputerForgetsItsMacPasswordAndFirstTimeMark() async {
        let model = model([("mac", "Studio Mac", .mac), ("box", "Build Box", nil)], current: "box")
        let store = FakeScreenCredentialStore()
        model.screenCredentials = store
        store.saved["mac"] = ScreenCredential(account: "studio", password: "not-a-real-password")
        let intro = ScreenIntroRecord(defaults: defaults)
        intro.markSeen("mac")
        await model.removeComputer("mac")
        XCTAssertNil(store.saved["mac"], "no page could reach it any more, and re-pairing would bring it back")
        XCTAssertFalse(intro.seen("mac"))
    }

    func testConnectHandsTheAccountOverOnceAndClosesTheScreenPages() {
        let model = model([("mac", "Studio Mac", .mac)], current: "mac")
        var path: [SettingsPage] = [.computer("mac"), .screen("mac", .firstTime), .screen("mac", .signIn)]
        let credential = ScreenCredential(account: "studio", password: "not-a-real-password")
        ScreenEntryShared.connect(model, id: "mac", credential: credential, remember: true, path: Binding(get: { path }, set: { path = $0 }))
        XCTAssertEqual(path, [.computer("mac")])
        XCTAssertEqual(model.screenHandoff.computerID, "mac")
        let taken = model.screenHandoff.take()
        XCTAssertEqual(taken?.credential, credential)
        XCTAssertEqual(taken?.remember, true, "saved only once the Mac takes the password")
        XCTAssertNil(model.screenHandoff.take(), "the password is handed over once")
    }
}

/// A computer page stand-in whose stack the test pushes and pops.
@MainActor private final class ScreenRowsPath: ObservableObject {
    @Published var path: [SettingsPage] = []
    /// The screen session's cover, which saves a first password once the Mac
    /// takes it; closing it changes the rows' refresh, as in SettingsView.
    @Published var cover = false
    @Published var closed = 0
    /// Set by the list's and the cover's own appear and disappear, so a test
    /// waits for a finished push or cover instead of a fixed time.
    var listShown = false
    var coverShown = false
}

private struct ScreenRowsHost: View {
    @ObservedObject var nav: ScreenRowsPath
    let store: ScreenCredentialStore

    var body: some View {
        NavigationStack(path: $nav.path) {
            List { ScreenRows(id: "mac", refresh: nav.closed, store: store) }
                .onAppear { nav.listShown = true }
                .onDisappear { nav.listShown = false }
                .navigationDestination(for: SettingsPage.self) { _ in Text("Another page") }
        }
        // As the UI tests run (-sheepdogNoAnimations): a push or pop is done
        // when it is shown, so the next one never lands on one still moving.
        .transaction { $0.disablesAnimations = true; $0.animation = nil }
        .fullScreenCover(isPresented: $nav.cover, onDismiss: { nav.closed += 1 }) {
            Text("The Mac's screen").onAppear { nav.coverShown = true }
        }
    }
}
#endif
