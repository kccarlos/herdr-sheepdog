import SwiftUI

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
        // Whether UIKit moves or reloads the keyboard while the menu is open.
        for (name, probe) in [(UIResponder.keyboardWillShowNotification, "kb.willShow"), (UIResponder.keyboardWillHideNotification, "kb.willHide"),
                              (UIResponder.keyboardWillChangeFrameNotification, "kb.willChangeFrame")] {
            NotificationCenter.default.addObserver(forName: name, object: nil, queue: .main) { _ in
                MainActor.assumeIsolated { RenderProbe.hit(probe) }
            }
        }
    }

    /// One churn step.
    func step() { if running, DebugLaunch.menuTick { tick += 1 } }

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
            report = "seconds=\(seconds) tick=\(tick) before[\(before)] after[\(RenderProbe.summary)]"
        }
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
