import RemoteDesktopCore
import RemoteDesktopInteraction
import SheepdogKit
import SwiftUI

/// The Mac keys of a screen session: modifiers latch through `ModifierLatch`
/// (tap: next key only, again: locked, again: off), keys and text go out as
/// `KeyTranslator` makes them, shortcuts come from `ShortcutCatalog`. Every
/// change returns the input events to send, so it is tested without a session.
struct ScreenKeys {
    struct BarKey: Identifiable, Equatable {
        let key: KeyCode, label: String, accessibility: String
        var id: UInt16 { key.rawValue }
    }

    enum BarItem: Identifiable, Equatable {
        case key(BarKey), modifier(ModifierLatch.Modifier)
        var id: String { label }
        var label: String {
            switch self {
            case let .key(key): key.label
            case let .modifier(modifier): modifier.symbol
            }
        }
    }

    /// The bar above the keyboard (board 4 b), before ⋯: esc ⇥ ⌃ ⌥ ⌘ ⇧ ← →.
    static let barItems: [BarItem] = [
        .key(BarKey(key: .escape, label: "esc", accessibility: "Escape")), .key(BarKey(key: .tab, label: "⇥", accessibility: "Tab")),
        .modifier(.control), .modifier(.option), .modifier(.command), .modifier(.shift),
        .key(BarKey(key: .leftArrow, label: "←", accessibility: "Left arrow")), .key(BarKey(key: .rightArrow, label: "→", accessibility: "Right arrow")),
    ]

    /// The rest of the keys, in the ⋯ sheet (fn: see the sheet's footer).
    static let moreKeys = [
        BarKey(key: .upArrow, label: "↑", accessibility: "Up arrow"), BarKey(key: .downArrow, label: "↓", accessibility: "Down arrow"),
        BarKey(key: .deleteBackward, label: "⌫", accessibility: "Delete"), BarKey(key: .returnOrEnter, label: "↩", accessibility: "Return"),
        BarKey(key: .space, label: "space", accessibility: "Space"),
    ]

    /// The ⋯ sheet's short list (board 4 d).
    static let quickShortcutIDs = [
        "system.missionControl", "system.appSwitcher", "system.spotlight",
        "screenshots.selection", "editing.copy", "editing.paste",
    ]
    static var quickShortcuts: [Shortcut] { quickShortcutIDs.compactMap(ShortcutCatalog.shortcut(withID:)) }

    /// In the sheet, ⌘C and ⌘V name the Mac: the Clipboard rows above them are this device's.
    static func sheetTitle(for shortcut: Shortcut) -> String {
        ["editing.copy": "Copy on the Mac", "editing.paste": "Paste on the Mac"][shortcut.id] ?? shortcut.title
    }

    private(set) var latch = ModifierLatch()
    private let translator = KeyTranslator()

    var isEmpty: Bool { latch.isEmpty }

    func state(of modifier: ModifierLatch.Modifier) -> ModifierLatch.State { latch.state(of: modifier) }

    static func name(of modifier: ModifierLatch.Modifier) -> String {
        switch modifier {
        case .control: "Control"
        case .option: "Option"
        case .shift: "Shift"
        case .command: "Command"
        case .function: "Function"
        }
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

    /// Forgets the latch without sending anything: the session it was held on is gone.
    mutating func forget() { latch = ModifierLatch() }

    /// A shortcut presses and releases its own modifiers, so the latch is let
    /// go first: otherwise the chord's release would lift a locked ⌘ on the
    /// Mac while the bar still shows it held.
    mutating func shortcut(_ shortcut: Shortcut) -> (press: [InputEvent], release: [InputEvent]) {
        (releaseAll() + shortcut.pressEvents, shortcut.releaseEvents)
    }
}

/// Sends what `ScreenKeys` produces to a session's `InputSink`, and holds a
/// shortcut's chord `Shortcut.holdDuration` between its two halves. While not
/// connected nothing is sent or latched, and the keys are dimmed.
@MainActor @Observable
final class ScreenKeySender {
    private(set) var keys = ScreenKeys()
    @ObservationIgnored private let sink: any InputSink
    @ObservationIgnored private let hold: (Duration) async -> Void

    private(set) var isConnected: Bool

    init(sink: any InputSink, connected: Bool = true, hold: @escaping (Duration) async -> Void = { try? await Task.sleep(for: $0) }) {
        self.sink = sink
        isConnected = connected
        self.hold = hold
    }

    /// The session view (PR 6) calls this when the connection drops, is
    /// suspended or comes back. A drop lets go of every latched modifier, so the
    /// bar never shows ⌘ held that the new session does not have.
    func connectionChanged(connected: Bool) {
        if !connected { keys.forget() }
        isConnected = connected
    }

    func tap(_ modifier: ModifierLatch.Modifier) {
        guard isConnected else { return }
        emit(keys.tap(modifier))
    }

    func press(_ key: KeyCode) { emit(keys.stroke(key)) }
    /// For the session view's keyboard (PR 6): typed text and ⌫.
    func insert(_ text: String) { emit(keys.insert(text)) }
    func deleteBackward() { emit(keys.deleteBackward()) }
    func releaseAll() { emit(keys.releaseAll()) }

    func send(_ shortcut: Shortcut) async {
        guard isConnected else { return }
        let (press, release) = keys.shortcut(shortcut)
        emit(press)
        await hold(Shortcut.holdDuration)
        emit(release)
    }

    private func emit(_ events: [InputEvent]) {
        guard isConnected else { return }
        events.forEach(sink.send)
    }
}

/// The Mac keys above the iPhone keyboard (board 4 b, 5 b), built from the
/// app's `KeyCap`. Keys are dimmed while the session is not connected;
/// leaving lets go of every latched modifier so nothing stays held on the Mac.
/// ⋯ calls `onMore`: the session page hosts the sheet, so it outlives the bar.
struct ScreenKeyBar: View {
    let sender: ScreenKeySender
    var onMore: () -> Void = {}
    @Environment(\.dynamicTypeSize) private var typeSize

    var body: some View {
        HStack(spacing: 4) {
            if typeSize.isAccessibilitySize {
                // Eight keys do not fit at the largest sizes: they scroll, ⋯ stays put.
                ScrollView(.horizontal, showsIndicators: false) { row.fixedSize(horizontal: true, vertical: false) }
            } else {
                row
            }
            // Always enabled: the sheet says why its keys are dimmed.
            KeyCap(systemImage: "ellipsis", accessibility: "More Mac keys", enabled: true, action: onMore)
                .frame(minWidth: 36)
                .fixedSize(horizontal: typeSize.isAccessibilitySize, vertical: false)
                .accessibilityIdentifier("screen.key.more")
        }
        .padding(.horizontal, 6)
        .padding(.vertical, 4)
        .background(.bar)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("screen.keyBar")
        .onDisappear { sender.releaseAll() }
    }

    private var row: some View {
        HStack(spacing: 4) {
            ForEach(ScreenKeys.barItems) { item in
                switch item {
                case let .key(key): ScreenKeyCap(sender: sender, key: key)
                case let .modifier(modifier): ScreenModifierCap(sender: sender, modifier: modifier)
                }
            }
        }
    }
}

struct ScreenKeyCap: View {
    let sender: ScreenKeySender, key: ScreenKeys.BarKey
    var body: some View {
        KeyCap(label: key.label, accessibility: key.accessibility, enabled: sender.isConnected) { sender.press(key.key) }
            .frame(minWidth: 36)
            .accessibilityIdentifier("screen.key.\(key.accessibility)")
    }
}

/// A modifier key: ink while latched; a locked one also gets a line under
/// its glyph, so the two states differ without colour.
struct ScreenModifierCap: View {
    let sender: ScreenKeySender, modifier: ModifierLatch.Modifier
    var body: some View {
        let state = sender.keys.state(of: modifier)
        KeyCap(label: modifier.symbol, accessibility: sender.keys.accessibilityLabel(for: modifier), enabled: sender.isConnected, latch: state.keyLatch) {
            sender.tap(modifier)
            Haptics.tap()
        }
        .frame(minWidth: 36)
        .accessibilityValue("") // the label says it
        .accessibilityHint("Tap for the next key, tap again to lock")
        .accessibilityIdentifier("screen.key.\(ScreenKeys.name(of: modifier))")
    }
}

private extension ModifierLatch.State {
    var keyLatch: KeyLatch {
        switch self {
        case .off: .off
        case .oneShot: .once
        case .locked: .locked
        }
    }
}

/// ⋯ on the bar: the board's short list of Mac shortcuts (no Quit, Log Out
/// or Force Quit one tap away), the rest of the keys and fn. Keys go out at
/// once and the sheet stays open, like a keyboard.
struct ScreenMoreKeysSheet: View {
    let sender: ScreenKeySender
    var clipboard: ScreenClipboard?
    private var enabled: Bool { sender.isConnected }
    @Environment(\.dismiss) private var dismiss
    private let columns = [GridItem(.adaptive(minimum: 58), spacing: 8)]

    var body: some View {
        NavigationStack {
            List {
                if !enabled {
                    Label("Keys and the clipboard work once the Mac's screen is connected.", systemImage: "info.circle")
                        .font(.footnote)
                        .foregroundStyle(.secondary)
                        .accessibilityIdentifier("screen.moreKeys.notConnected")
                }
                if let clipboard { clipboardSection(clipboard) }
                shortcuts("Shortcuts", ScreenKeys.quickShortcuts)
                Section {
                    LazyVGrid(columns: columns, spacing: 8) {
                        ScreenModifierCap(sender: sender, modifier: .function)
                        ForEach(ScreenKeys.moreKeys) { ScreenKeyCap(sender: sender, key: $0) }
                    }
                    .padding(.vertical, 4)
                } header: {
                    Text("Keys")
                } footer: {
                    Text("fn with ← → ↑ ↓ gives Home, End, Page Up and Page Down; fn with ⌫ deletes forward; fn with 1 to 0, - and = types F1 to F12.")
                }
            }
            .listStyle(.insetGrouped)
            .navigationTitle("Clipboard and keys")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .confirmationAction) {
                    Button("Done") { dismiss() }.accessibilityIdentifier("screen.moreKeys.done")
                }
            }
        }
        .presentationDetents([.medium, .large])
        .presentationDragIndicator(.visible)
        .onDisappear { clipboard?.cancelCopy() }
    }

    /// Paste to Mac is the system's Paste button (no paste question); the latest outcome takes the footer's place.
    private func clipboardSection(_ clipboard: ScreenClipboard) -> some View {
        Section {
            ViewThatFits(in: .horizontal) {   // the button alone is the accessibility element, so VoiceOver activates the button itself
                HStack { Text("Paste to Mac").accessibilityHidden(true); Spacer(); paste(clipboard) }
                VStack(alignment: .leading) { Text("Paste to Mac").accessibilityHidden(true); paste(clipboard) }   // largest text sizes
            }
            Button(clipboard.copying ? "Copying…" : clipboard.hasOffer ? "Copy from Mac" : "Copy from Mac (copy on the Mac first)") { clipboard.startCopy() }
                .disabled(!enabled || clipboard.copying || !clipboard.hasOffer)
                .accessibilityIdentifier("screen.clipboard.copy")
        } header: {
            Text("Clipboard between this device and the Mac")
        } footer: {
            Text(clipboard.notice?.rawValue ?? "Paste to Mac replaces the Mac's clipboard with the text copied on this device, then pastes it. "
                 + "Copy from Mac copies the Mac's clipboard text to this device only.")
        }
    }

    private func paste(_ clipboard: ScreenClipboard) -> some View {
        PasteButton(payloadType: String.self) { strings in
            guard let text = strings.first else { return }
            Task { @MainActor in if await clipboard.paste(text) == .pasted { dismiss() } }
        }
        .disabled(!enabled || clipboard.pasting)
        .accessibilityLabel("Paste to Mac")
        .accessibilityHint("Replaces the Mac's clipboard with this device's text")
        .accessibilityIdentifier("screen.clipboard.paste")
    }

    private func shortcuts(_ title: String, _ list: [Shortcut]) -> some View {
        Section(title) {
            ForEach(list) { shortcut in
                Button {
                    Task { await sender.send(shortcut) }
                } label: {
                    // Plain text as on board 4 d; stacks at accessibility sizes.
                    LabeledContent(ScreenKeys.sheetTitle(for: shortcut)) { Text(shortcut.symbols).monospaced() }
                        .foregroundStyle(.primary)
                }
                .disabled(!enabled)
                .opacity(enabled ? 1 : 0.4)
                .accessibilityLabel(ScreenKeys.sheetTitle(for: shortcut))
                .accessibilityHint("Sends this shortcut to the Mac")
                .accessibilityIdentifier("screen.shortcut.\(shortcut.id)")
            }
        }
    }
}

#if DEBUG
/// Keeps what it is sent: the tests' and preview's stand-in for a session.
final class RecordingInputSink: InputSink, @unchecked Sendable {
    private let lock = NSLock()
    private var recorded: [InputEvent] = []

    var events: [InputEvent] { lock.withLock { recorded } }

    func send(_ event: InputEvent) {
        lock.withLock { recorded.append(event) }
    }
}

/// The bar alone with a recording sink, until PR 6 puts it above the keyboard.
private struct ScreenKeyBarPreview: View {
    var connected = true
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
            if let sender { ScreenKeyBar(sender: sender) {} }
        }
        .onAppear { sender = ScreenKeySender(sink: sink, connected: connected) }
    }
}

#Preview("Mac keys") { ScreenKeyBarPreview() }
#Preview("Mac keys, dark") { ScreenKeyBarPreview().preferredColorScheme(.dark) }
#Preview("Mac keys, accessibility size") { ScreenKeyBarPreview().dynamicTypeSize(.accessibility3) }
#Preview("Mac keys, not connected") { ScreenKeyBarPreview(connected: false) }
#endif
