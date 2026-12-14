import RemoteDesktopCore
import RemoteDesktopInteraction
import SwiftUI

/// The Mac keys of a screen session: the modifiers latch through the vendored
/// `ModifierLatch` (tap: the next key only, tap again: locked, tap again:
/// off), keys and typed text go out as `KeyTranslator` makes them, and
/// shortcuts come from `ShortcutCatalog`. A value type: every change returns
/// the input events to send, so it is tested without a session.
struct ScreenKeys {
    struct BarKey: Identifiable {
        let key: KeyCode
        let label: String
        let accessibility: String
        var id: UInt16 { key.rawValue }
    }

    /// The bar above the keyboard (board 4 b): esc ⇥ ⌃ ⌥ ⌘ ⇧ ← → ⋯.
    static let barKeys = [
        BarKey(key: .escape, label: "esc", accessibility: "Escape"), BarKey(key: .tab, label: "⇥", accessibility: "Tab"),
        BarKey(key: .leftArrow, label: "←", accessibility: "Left arrow"), BarKey(key: .rightArrow, label: "→", accessibility: "Right arrow"),
    ]
    static let barModifiers: [ModifierLatch.Modifier] = [.control, .option, .command, .shift]

    /// The rest of the keys, in the ⋯ sheet. fn turns ← → ↑ ↓ ⌫ into Home,
    /// End, Page Up, Page Down and forward delete, as on a Mac.
    static let moreKeys = [
        BarKey(key: .upArrow, label: "↑", accessibility: "Up arrow"), BarKey(key: .downArrow, label: "↓", accessibility: "Down arrow"),
        BarKey(key: .deleteBackward, label: "⌫", accessibility: "Delete"), BarKey(key: .returnOrEnter, label: "↩", accessibility: "Return"),
        BarKey(key: .space, label: "space", accessibility: "Space"),
    ]

    /// The short list at the top of the ⋯ sheet (board 4 d).
    static let quickShortcutIDs = [
        "system.missionControl", "system.appSwitcher", "system.spotlight",
        "screenshots.selection", "editing.copy", "editing.paste",
    ]
    static var quickShortcuts: [Shortcut] { quickShortcutIDs.compactMap(ShortcutCatalog.shortcut(withID:)) }

    private(set) var latch = ModifierLatch()
    private let translator = KeyTranslator()

    var isEmpty: Bool { latch.isEmpty }

    func state(of modifier: ModifierLatch.Modifier) -> ModifierLatch.State { latch.state(of: modifier) }

    static func name(of modifier: ModifierLatch.Modifier) -> String {
        [.control: "Control", .option: "Option", .shift: "Shift", .command: "Command"][modifier] ?? "Function"
    }

    /// What VoiceOver reads for a modifier key (board 10).
    func accessibilityLabel(for modifier: ModifierLatch.Modifier) -> String {
        let name = Self.name(of: modifier)
        switch state(of: modifier) {
        case .off: return name
        case .oneShot: return "\(name), latched for the next key"
        case .locked: return "\(name), locked"
        }
    }

    @discardableResult
    mutating func tap(_ modifier: ModifierLatch.Modifier) -> [InputEvent] {
        latch.tap(modifier).map(InputEvent.key)
    }

    mutating func stroke(_ key: KeyCode) -> [InputEvent] {
        consumingOneShots(translator.stroke(key, modifiers: latch.activeModifiers))
    }

    /// Text from the software keyboard: plain text goes out as text; with ⌃,
    /// ⌥, ⌘ or fn latched each character is a key stroke (a shortcut).
    mutating func insert(_ text: String) -> [InputEvent] {
        consumingOneShots(translator.events(forInsertedText: text, modifiers: latch.activeModifiers))
    }

    mutating func deleteBackward() -> [InputEvent] {
        consumingOneShots(translator.eventsForDeleteBackward(modifiers: latch.activeModifiers))
    }

    private mutating func consumingOneShots(_ events: [InputEvent]) -> [InputEvent] {
        events + latch.consumeOneShots().map(InputEvent.key)
    }

    mutating func releaseAll() -> [InputEvent] {
        latch.releaseAll().map(InputEvent.key)
    }

    /// A shortcut presses and releases its own modifiers, so the latch is let
    /// go first: otherwise the chord's release would lift a locked ⌘ on the
    /// Mac while the bar still shows it held.
    mutating func shortcut(_ shortcut: Shortcut) -> (press: [InputEvent], release: [InputEvent]) {
        (releaseAll() + shortcut.pressEvents, shortcut.releaseEvents)
    }
}

/// Sends what `ScreenKeys` produces to a session's `InputSink`, and holds a
/// shortcut's chord `Shortcut.holdDuration` between its two halves.
@MainActor @Observable
final class ScreenKeySender {
    private(set) var keys = ScreenKeys()
    @ObservationIgnored private let sink: any InputSink
    @ObservationIgnored private let hold: (Duration) async -> Void

    init(sink: any InputSink, hold: @escaping (Duration) async -> Void = { try? await Task.sleep(for: $0) }) {
        self.sink = sink
        self.hold = hold
    }

    func tap(_ modifier: ModifierLatch.Modifier) { emit(keys.tap(modifier)) }
    func press(_ key: KeyCode) { emit(keys.stroke(key)) }
    /// For the session view's keyboard (PR 6): typed text and ⌫.
    func insert(_ text: String) { emit(keys.insert(text)) }
    func deleteBackward() { emit(keys.deleteBackward()) }
    func releaseAll() { emit(keys.releaseAll()) }

    func send(_ shortcut: Shortcut) async {
        let (press, release) = keys.shortcut(shortcut)
        emit(press)
        await hold(Shortcut.holdDuration)
        emit(release)
    }

    private func emit(_ events: [InputEvent]) {
        events.forEach(sink.send)
    }
}

/// An `InputSink` that keeps what it is sent: the tests' and the preview's
/// stand-in for a session until the session view (PR 6) wires a real one.
final class RecordingInputSink: InputSink, @unchecked Sendable {
    private let lock = NSLock()
    private var recorded: [InputEvent] = []

    var events: [InputEvent] { lock.withLock { recorded } }

    func send(_ event: InputEvent) {
        lock.withLock { recorded.append(event) }
    }
}

/// The Mac keys above the iPhone keyboard (board 4 b, 5 b), built from the
/// app's `KeyCap`. Keys are disabled until the session is connected; leaving
/// lets go of every latched modifier so nothing stays held on the Mac.
struct ScreenKeyBar: View {
    let sender: ScreenKeySender
    var enabled = true
    @State private var showMore = false
    @Environment(\.dynamicTypeSize) private var typeSize

    var body: some View {
        Group {
            if typeSize.isAccessibilitySize {
                // Nine keys do not fit at the largest sizes: the row scrolls.
                ScrollView(.horizontal, showsIndicators: false) { row.fixedSize(horizontal: true, vertical: false) }
            } else {
                row
            }
        }
        .padding(.horizontal, 6)
        .padding(.vertical, 4)
        .background(.bar)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("screen.keyBar")
        .onDisappear { sender.releaseAll() }
        .sheet(isPresented: $showMore) { ScreenMoreKeysSheet(sender: sender, enabled: enabled) }
    }

    private var row: some View {
        HStack(spacing: 4) {
            ForEach(ScreenKeys.barKeys.prefix(2)) { ScreenKeyCap(sender: sender, key: $0, enabled: enabled) }
            ForEach(ScreenKeys.barModifiers, id: \.self) { ScreenModifierCap(sender: sender, modifier: $0, enabled: enabled) }
            ForEach(ScreenKeys.barKeys.suffix(2)) { ScreenKeyCap(sender: sender, key: $0, enabled: enabled) }
            KeyCap(systemImage: "ellipsis", accessibility: "More Mac keys", enabled: true) { showMore = true }
                .frame(minWidth: 36)
                .accessibilityIdentifier("screen.key.more")
        }
    }
}

struct ScreenKeyCap: View {
    let sender: ScreenKeySender, key: ScreenKeys.BarKey, enabled: Bool
    var body: some View {
        KeyCap(label: key.label, accessibility: key.accessibility, enabled: enabled) { sender.press(key.key) }
            .frame(minWidth: 36)
            .accessibilityIdentifier("screen.key.\(key.accessibility)")
    }
}

/// A modifier key: orange while latched; a locked one also gets a bar under
/// its glyph, so the two states differ without colour.
struct ScreenModifierCap: View {
    let sender: ScreenKeySender, modifier: ModifierLatch.Modifier, enabled: Bool
    var body: some View {
        let state = sender.keys.state(of: modifier)
        KeyCap(label: modifier.symbol, accessibility: sender.keys.accessibilityLabel(for: modifier), enabled: enabled, latched: state != .off) {
            sender.tap(modifier)
            Haptics.tap()
        }
        .frame(minWidth: 36)
        .overlay(alignment: .bottom) {
            if state == .locked {
                Capsule().fill(Color.white).frame(width: 14, height: 3).padding(.bottom, 4).accessibilityHidden(true)
            }
        }
        .accessibilityHint("Tap for the next key, tap again to lock")
        .accessibilityIdentifier("screen.key.\(ScreenKeys.name(of: modifier))")
    }
}

/// ⋯ on the bar: the board's short list of Mac shortcuts, the rest of the
/// keys, fn, F-keys and every shortcut in the catalog. Keys go out at once
/// and the sheet stays open, like a keyboard.
struct ScreenMoreKeysSheet: View {
    let sender: ScreenKeySender
    let enabled: Bool
    @Environment(\.dismiss) private var dismiss
    private let columns = [GridItem(.adaptive(minimum: 58), spacing: 8)]

    var body: some View {
        NavigationStack {
            List {
                if !enabled {
                    Label("Keys work once the Mac's screen is connected.", systemImage: "info.circle")
                        .font(.footnote)
                        .foregroundStyle(.secondary)
                        .accessibilityIdentifier("screen.moreKeys.notConnected")
                }
                shortcuts("Shortcuts", ScreenKeys.quickShortcuts)
                Section {
                    LazyVGrid(columns: columns, spacing: 8) {
                        ScreenModifierCap(sender: sender, modifier: .function, enabled: enabled)
                        ForEach(ScreenKeys.moreKeys) { ScreenKeyCap(sender: sender, key: $0, enabled: enabled) }
                    }
                    .padding(.vertical, 4)
                } header: {
                    Text("Keys")
                } footer: {
                    Text("fn with ← → ↑ ↓ gives Home, End, Page Up and Page Down; fn with ⌫ deletes forward; fn with 1 to 0, - and = types F1 to F12.")
                }
                ForEach(ShortcutCatalog.Category.allCases, id: \.self) { shortcuts($0.title, ShortcutCatalog.shortcuts(in: $0)) }
            }
            .listStyle(.insetGrouped)
            .navigationTitle("Mac keys")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .confirmationAction) {
                    Button("Done") { dismiss() }.accessibilityIdentifier("screen.moreKeys.done")
                }
            }
        }
        .presentationDetents([.medium, .large])
        .presentationDragIndicator(.visible)
    }

    private func shortcuts(_ title: String, _ list: [Shortcut]) -> some View {
        Section(title) {
            ForEach(list) { shortcut in
                Button {
                    Task { await sender.send(shortcut) }
                } label: {
                    // LabeledContent stacks the two at accessibility sizes.
                    LabeledContent(shortcut.title) { Text(shortcut.symbols).monospaced() }
                }
                .disabled(!enabled)
                .accessibilityLabel(shortcut.title)
                .accessibilityHint("Sends this shortcut to the Mac")
                .accessibilityIdentifier("screen.shortcut.\(shortcut.id)")
            }
        }
    }
}

#if DEBUG
/// The bar on its own with a recording sink, until the session view (PR 6)
/// places it above the keyboard.
private struct ScreenKeyBarPreview: View {
    var enabled = true
    @State private var sink = RecordingInputSink()
    @State private var sender: ScreenKeySender?

    var body: some View {
        VStack(spacing: 0) {
            TimelineView(.periodic(from: .now, by: 0.5)) { _ in
                let events = sink.events
                Text(events.isEmpty ? "No keys sent yet." : "\(events.count) events sent")
                    .foregroundStyle(.secondary)
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            }
            if let sender { ScreenKeyBar(sender: sender, enabled: enabled) }
        }
        .onAppear { sender = ScreenKeySender(sink: sink) }
    }
}

#Preview("Mac keys") { ScreenKeyBarPreview() }
#Preview("Mac keys, dark") { ScreenKeyBarPreview().preferredColorScheme(.dark) }
#Preview("Mac keys, accessibility size") { ScreenKeyBarPreview().dynamicTypeSize(.accessibility3) }
#Preview("Mac keys, not connected") { ScreenKeyBarPreview(enabled: false) }
#endif
