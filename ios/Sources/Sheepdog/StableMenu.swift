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

/// Counts SwiftUI's and UIKit's refreshes of an open menu (`menu.refresh`,
/// `UIContextMenuInteraction.updateVisibleMenu`): each one redraws the
/// open menu, and its text dims for a moment. A menu whose items did not
/// change must not be refreshed (`BarMenuButton`). UIKit runs the update
/// block only for a menu on screen, so only that is counted: SwiftUI asks
/// every `Menu` button on each update, open or not.
enum MenuRefreshProbe {
    private static var installed = false

    @MainActor static func install() {
        let selector = NSSelectorFromString("updateVisibleMenuWithBlock:")
        guard !installed, let method = class_getInstanceMethod(UIContextMenuInteraction.self, selector) else { return }
        installed = true
        typealias Update = @convention(c) (AnyObject, Selector, AnyObject?) -> Void
        typealias MenuUpdate = @convention(block) (UIMenu) -> UIMenu
        let original = unsafeBitCast(method_getImplementation(method), to: Update.self)
        let counting: @convention(block) (AnyObject, AnyObject?) -> Void = { interaction, block in
            guard let block else { return original(interaction, selector, nil) }
            let update = unsafeBitCast(block, to: MenuUpdate.self)
            let counted: MenuUpdate = { menu in
                if Thread.isMainThread { MainActor.assumeIsolated { RenderProbe.hit("menu.refresh") } }
                return update(menu)
            }
            original(interaction, selector, counted as AnyObject)
        }
        method_setImplementation(method, imp_implementationWithBlock(counting))
        // Proof the hook is in: without it every count reads as 0.
        RenderProbe.hit("menu.refresh.hook")
    }
}

/// The counts, twice a second, in a hidden element (`debug.renders`) the
/// UI tests read. Only with `-sheepdogCountRenders`.
struct RenderProbeReadout: View {
    var body: some View {
        if RenderProbe.enabled {
            TimelineView(.periodic(from: .now, by: 0.5)) { _ in
                Text(RenderProbe.summary.isEmpty ? "none" : RenderProbe.summary)
                    .font(.system(size: 1))
                    .opacity(0.02)
                    .frame(width: 2, height: 2)
                    .allowsHitTesting(false)
                    .accessibilityIdentifier("debug.renders")
            }
        }
    }
}
#endif
