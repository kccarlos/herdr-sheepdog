import SwiftUI
import UIKit

/// A `Menu` drawn from one value.
///
/// SwiftUI rebuilds an open menu's items whenever the view that holds it
/// re-renders, and the open menu flickers (or closes). As an `Equatable`
/// view whose `==` compares only `value` (the closures are left out), it
/// re-renders only when what it shows changes, however often its parent
/// does. Everything the items and the label show must come from `value`;
/// the actions may read live state when tapped.
struct StableMenu<Value: Equatable, Content: View, MenuLabel: View>: View, Equatable {
    let value: Value
    /// The `RenderProbe` name, for the UI tests that count re-renders.
    var probe: String
    @ViewBuilder let content: (Value) -> Content
    @ViewBuilder let label: (Value) -> MenuLabel

    static func == (a: Self, b: Self) -> Bool { a.value == b.value }

    var body: some View {
        #if DEBUG
        let _ = RenderProbe.hit("menu.\(probe)")
        #endif
        Menu { content(value) } label: { label(value) }
    }
}

/// A `StableMenu`, compared by its value (`.equatable()`).
func stableMenu<Value: Equatable, Content: View, MenuLabel: View>(
    _ value: Value,
    probe: String,
    @ViewBuilder content: @escaping (Value) -> Content,
    @ViewBuilder label: @escaping (Value) -> MenuLabel
) -> some View {
    StableMenu(value: value, probe: probe, content: content, label: label).equatable()
}

#if DEBUG
/// Counts what re-renders, for the UI tests that check a stream or a
/// re-render storm leaves the rest of the app alone
/// (`-sheepdogCountRenders`): the session model's and the agent windows'
/// change announcements, terminal frames, and body evaluations of the
/// menus and window chrome. `RenderProbeReadout` shows the counts.
@MainActor
enum RenderProbe {
    static let enabled = DebugLaunch.countRenders
    private(set) static var counts: [String: Int] = [:]

    static func hit(_ name: String) {
        guard enabled else { return }
        counts[name, default: 0] += 1
    }

    /// "frames=40 model=2 …", sorted by name.
    static var summary: String {
        counts.sorted { $0.key < $1.key }.map { "\($0.key)=\($0.value)" }.joined(separator: " ")
    }
}

/// MEASUREMENT BRANCH ONLY (MenuFlickerMeasureUITests). The test signals
/// start and stop by Darwin notifications, so it queries nothing while the
/// app churns: the counts are copied here at both moments.
@MainActor
@Observable
final class MenuMeasure {
    static let shared = MenuMeasure()
    nonisolated static let start = "sheepdog.menuMeasure.start"
    nonisolated static let stop = "sheepdog.menuMeasure.stop"

    private(set) var tick = 0
    @ObservationIgnored private(set) var running = false
    /// Read in `debugAnimationsOff()`: real animations from the start signal on.
    @ObservationIgnored private(set) var animates = false
    @ObservationIgnored private(set) var report = "none"
    @ObservationIgnored private var installed = false
    @ObservationIgnored private var startedAt = Date()
    @ObservationIgnored private var before = ""

    func install() {
        guard DebugLaunch.menuMeasure, !installed else { return }
        installed = true
        for name in [Self.start, Self.stop] {
            CFNotificationCenterAddObserver(CFNotificationCenterGetDarwinNotifyCenter(), nil, { _, _, name, _, _ in
                guard let name = name.map({ $0.rawValue as String }) else { return }
                Task { @MainActor in MenuMeasure.shared.received(name) }
            }, name as CFString, nil, .deliverImmediately)
        }
        UIKitMenuProbe.install()
        // Whether UIKit moves or reloads the keyboard while the menu is open.
        for (name, probe) in [(UIResponder.keyboardWillShowNotification, "kb.willShow"), (UIResponder.keyboardWillHideNotification, "kb.willHide"),
                              (UIResponder.keyboardWillChangeFrameNotification, "kb.willChangeFrame")] {
            NotificationCenter.default.addObserver(forName: name, object: nil, queue: .main) { _ in
                MainActor.assumeIsolated { RenderProbe.hit(probe) }
            }
        }
    }

    /// One churn step.
    func step() {
        if running, DebugLaunch.menuTick { tick += 1 }
        if running { UIKitMenuProbe.sampleBar() }
    }

    private func received(_ name: String) {
        if name == Self.start, !running {
            running = true
            animates = true
            UIView.setAnimationsEnabled(true)
            startedAt = Date()
            before = RenderProbe.summary
        } else if name == Self.stop, running {
            running = false
            let seconds = String(format: "%.2f", Date().timeIntervalSince(startedAt))
            report = "seconds=\(seconds) tick=\(tick) before[\(before)] after[\(RenderProbe.summary)] stacks[\(UIKitMenuProbe.stacksSummary)]"
        }
    }
}

/// MEASUREMENT BRANCH ONLY: what UIKit is told about the open menu's bar
/// button. Counts the setters SwiftUI's toolbar bridge can call (`ui.set.*`)
/// and, on each churn step, whether the pushed screen's trailing bar items,
/// their menus or their views are other objects than at the step before
/// (`ui.bar.*`; `ui.bar.none` when none were found: inconclusive).
@MainActor
enum UIKitMenuProbe {
    private static var installed = false
    private static var last: [ObjectIdentifier?]?

    static func install() {
        guard !installed else { return }
        installed = true
        hook(UIBarButtonItem.self, "setMenu:", "ui.set.barItemMenu")
        hook(UIButton.self, "setMenu:", "ui.set.buttonMenu")
        hookUpdateVisibleMenu()
        hook(UINavigationItem.self, "setRightBarButtonItems:", "ui.set.rightItems")
        hookAnimated(UINavigationItem.self, "setRightBarButtonItems:animated:", "ui.set.rightItems")
        hook(UINavigationItem.self, "setTrailingItemGroups:", "ui.set.trailingGroups")
        hook(UINavigationItem.self, "setTitleView:", "ui.set.titleView")
    }

    nonisolated private static func count(_ probe: String) {
        guard Thread.isMainThread else { return }
        MainActor.assumeIsolated { RenderProbe.hit(probe) }
    }

    private static func hook(_ cls: AnyClass, _ name: String, _ probe: String) {
        let sel = NSSelectorFromString(name)
        guard let method = class_getInstanceMethod(cls, sel) else { return RenderProbe.hit("ui.missing." + name) }
        typealias Setter = @convention(c) (AnyObject, Selector, AnyObject?) -> Void
        let old = unsafeBitCast(method_getImplementation(method), to: Setter.self)
        let block: @convention(block) (AnyObject, AnyObject?) -> Void = { object, value in
            count(probe)
            old(object, sel, value)
        }
        method_setImplementation(method, imp_implementationWithBlock(block))
    }

    /// Distinct callers of updateVisibleMenu during the window, with counts.
    private(set) static var stacks: [String: Int] = [:]

    static var stacksSummary: String {
        stacks.sorted { $0.value > $1.value }.map { "\($0.value)x{\($0.key)}" }.joined(separator: " ")
    }

    private static func hookUpdateVisibleMenu() {
        let sel = NSSelectorFromString("updateVisibleMenuWithBlock:")
        guard let method = class_getInstanceMethod(UIContextMenuInteraction.self, sel) else { return RenderProbe.hit("ui.missing.updateVisibleMenu") }
        typealias Setter = @convention(c) (AnyObject, Selector, AnyObject?) -> Void
        let old = unsafeBitCast(method_getImplementation(method), to: Setter.self)
        let block: @convention(block) (AnyObject, AnyObject?) -> Void = { object, value in
            if Thread.isMainThread {
                MainActor.assumeIsolated { called(object) }
            }
            old(object, sel, value)
        }
        method_setImplementation(method, imp_implementationWithBlock(block))
    }

    private static func called(_ object: AnyObject) {
        RenderProbe.hit("ui.uvm")
        var view = (object as? UIContextMenuInteraction)?.view
        var inBar = false
        while let current = view {
            if current is UINavigationBar { inBar = true; break }
            view = current.superview
        }
        RenderProbe.hit(inBar ? "ui.uvm.inBar" : "ui.uvm.elsewhere")
        guard MenuMeasure.shared.running else { return }
        // Frames below this hook: "module symbol", the symbol cut short.
        let frames = Thread.callStackSymbols.dropFirst(2).prefix(12).map { line -> String in
            let parts = line.split(separator: " ", omittingEmptySubsequences: true)
            guard parts.count >= 4 else { return String(line.prefix(40)) }
            return String(parts[1]) + ":" + String(parts[3...].joined(separator: " ").prefix(70))
        }
        let key = (inBar ? "bar|" : "other|") + frames.joined(separator: "<")
        if stacks[key] != nil || stacks.count < 4 { stacks[key, default: 0] += 1 } else { stacks["more", default: 0] += 1 }
    }

    private static func hookAnimated(_ cls: AnyClass, _ name: String, _ probe: String) {
        let sel = NSSelectorFromString(name)
        guard let method = class_getInstanceMethod(cls, sel) else { return RenderProbe.hit("ui.missing." + name) }
        typealias Setter = @convention(c) (AnyObject, Selector, AnyObject?, Bool) -> Void
        let old = unsafeBitCast(method_getImplementation(method), to: Setter.self)
        let block: @convention(block) (AnyObject, AnyObject?, Bool) -> Void = { object, value, animated in
            count(probe)
            old(object, sel, value, animated)
        }
        method_setImplementation(method, imp_implementationWithBlock(block))
    }

    /// The pushed screen's trailing bar items: each item, its menu, its view
    /// and the menu of the first button in that view.
    static func sampleBar() {
        var navigations: [UINavigationController] = []
        func walk(_ controller: UIViewController) {
            if let navigation = controller as? UINavigationController { navigations.append(navigation) }
            controller.children.forEach(walk)
            if let presented = controller.presentedViewController { walk(presented) }
        }
        for case let scene as UIWindowScene in UIApplication.shared.connectedScenes {
            for window in scene.windows { if let root = window.rootViewController { walk(root) } }
        }
        guard let item = navigations.last(where: { $0.viewControllers.count > 1 })?.topViewController?.navigationItem else {
            return RenderProbe.hit("ui.bar.none")
        }
        var items: [UIBarButtonItem] = []
        for bar in (item.rightBarButtonItems ?? []) + item.trailingItemGroups.flatMap(\.barButtonItems) where !items.contains(where: { $0 === bar }) {
            items.append(bar)
        }
        if items.isEmpty { return RenderProbe.hit("ui.bar.none") }
        func button(in view: UIView?) -> UIButton? {
            guard let view else { return nil }
            if let button = view as? UIButton { return button }
            for sub in view.subviews { if let found = button(in: sub) { return found } }
            return nil
        }
        if items.allSatisfy({ $0.menu == nil }) { RenderProbe.hit("ui.bar.menuNil") }
        if items.allSatisfy({ $0.customView == nil }) { RenderProbe.hit("ui.bar.viewNil") }
        if items.allSatisfy({ button(in: $0.customView)?.menu == nil }) { RenderProbe.hit("ui.bar.buttonMenuNil") }
        let id: (AnyObject?) -> ObjectIdentifier? = { $0.map(ObjectIdentifier.init) }
        let now = items.flatMap { [id($0), id($0.menu), id($0.customView), id(button(in: $0.customView)?.menu)] }
        let previous = last
        last = now
        guard let previous else { return }
        if previous.count != now.count { return RenderProbe.hit("ui.bar.items") }
        for (i, kind) in ["items", "menu", "view", "buttonMenu"].enumerated() {
            let changed = stride(from: i, to: now.count, by: 4).contains { previous[$0] != now[$0] }
            if changed { RenderProbe.hit("ui.bar." + kind) }
        }
        RenderProbe.hit("ui.bar.sampled")
    }
}

/// The counts, twice a second, in a hidden element (`debug.renders`) the
/// UI tests read. Only with `-sheepdogCountRenders`.
struct RenderProbeReadout: View {
    var body: some View {
        if RenderProbe.enabled {
            TimelineView(.periodic(from: .now, by: 0.5)) { _ in
                ZStack {
                    Text(RenderProbe.summary.isEmpty ? "none" : RenderProbe.summary)
                        .font(.system(size: 1))
                        .opacity(0.02)
                        .frame(width: 2, height: 2)
                        .allowsHitTesting(false)
                        .accessibilityIdentifier("debug.renders")
                    if DebugLaunch.menuMeasure {
                        Text(MenuMeasure.shared.report)
                            .font(.system(size: 1))
                            .opacity(0.02)
                            .frame(width: 2, height: 2)
                            .allowsHitTesting(false)
                            .accessibilityIdentifier("debug.measure")
                    }
                }
            }
        }
    }
}
#endif
