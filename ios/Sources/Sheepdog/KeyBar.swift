import SheepdogKit
import SwiftUI

/// The key bar under the terminal: what the agent can do now (`AgentKeys`), then esc ⇥ ↑ ↓ ⏎, which
/// can be pushed sideways; ⌨︎ (typing mode) and ··· (more keys) stand still at its end. A shell window
/// adds ⌃C: there it is the everyday key; an agent window keeps it in More keys. Every key goes out
/// at once, with no confirm, but none that was meant for the terminal at a question (`KeyPad`). In
/// typing mode ⌃ stands after ↓. At the largest text it has two rows. Its height is the same in every
/// state, so the terminal keeps its size.
struct KeyBar: View {
    let window: AgentWindowController
    /// A shell window: ⌃C on the bar.
    var shell = false
    /// Its agent, as the window shows it, and the open question.
    var agent: Agent?
    var question: String?
    let onMore: () -> Void
    @Environment(\.dynamicTypeSize) private var typeSize
    @State private var pushed = ScrollPosition(edge: .leading)

    private var pad: KeyPad { window.keys }
    private var isLarge: Bool { typeSize.isAccessibilitySize }

    private struct Now: Equatable {
        var kind: String?
        var state: Agent.State?
        var ask: String?
    }

    private var now: Now { Now(kind: agent?.kind, state: agent?.state, ask: agent.flatMap { AgentKeys.ask($0, question: question) }) }

    var body: some View {
        Group {
            if isLarge {
                let rows = AgentKeys.large(front: pad.clock.front, shell: shell, typing: window.typing)
                VStack(spacing: 6) {
                    KeyRow { ForEach(rows.words) { cap($0) } }
                    KeyRow {
                        ForEach(rows.keys) { cap($0) }
                        typing
                        more
                    }
                }
            } else {
                HStack(spacing: 6) {
                    ViewThatFits(in: .horizontal) {
                        row
                        ScrollView(.horizontal, showsIndicators: false) { row }
                            .scrollPosition($pushed)
                    }
                    .frame(maxWidth: .infinity)
                    typing.frame(width: 44)
                    more.frame(width: 44)
                }
            }
        }
        // At a question the bar is pale at once.
        .animation(pad.clock.ask == nil ? .easeOut(duration: 0.15) : nil, value: pad.clock.picture)
        .gesture(KeyTouches(pad: pad))
        .onChange(of: now, initial: true) { _, _ in
            if let agent { pad.learn(agent, question: question) } else { pad.learnNothing() }
        }
        .onChange(of: pad.clock.picture, initial: true) { _, picture in
            NextFrame.after { [weak pad] in pad?.drawn(picture) }
        }
        // What the agent can do now stands first: a bar that was pushed comes back to it.
        .onChange(of: pad.clock.front) { pushed.scrollTo(edge: .leading) }
        .onDisappear { pad.gone() }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("agentScreen.keyBar")
    }

    private var row: some View {
        KeyRow { ForEach(AgentKeys.bar(front: pad.clock.front, shell: shell, typing: window.typing)) { cap($0) } }
    }

    @ViewBuilder private func cap(_ key: BarKey) -> some View {
        switch key {
        case let .front(front):
            KeyCap(label: front.word, under: front.name, accessibility: front.spoken, enabled: pad.can(key), look: .bar) { pad.press(key) }
                // Stop is esc, by another name.
                .accessibilityIdentifier("agentScreen.key.\(key.isEsc ? "esc" : key.id)")
        case let .plain(plain):
            KeyCap(label: plain.label, systemImage: plain.symbol, accessibility: plain.accessibilityLabel, enabled: pad.can(key), look: .bar,
                   onHold: plain.repeats ? { $0 ? pad.hold(plain) : pad.lift() } : nil) { pad.press(key) }
                .accessibilityIdentifier("agentScreen.key.\(key.id)")
        case .ctrl:
            KeyCap(systemImage: "control", accessibility: window.modifiers.ctrl.spoken("Control"), enabled: pad.can(key), latch: window.modifiers.ctrl, look: .bar) { pad.press(key) }
                .accessibilityIdentifier("agentScreen.key.ctrl")
        }
    }

    private var canType: Bool { !pad.isPale && window.isReachable }

    private var typing: some View {
        KeyCap(systemImage: window.typing ? "keyboard.chevron.compact.down" : "keyboard",
               accessibility: window.typing ? "Stop typing in the terminal" : "Type in the terminal",
               enabled: window.state.takesRawInput && canType, latch: window.typing ? .once : .off, look: .bar) {
            pad.still { _ in window.setTyping(!window.typing) }
        }
        .accessibilityIdentifier("agentScreen.key.typing")
    }

    private var more: some View {
        KeyCap(systemImage: "ellipsis", accessibility: "More keys", enabled: (window.canOperate || window.state.takesRawInput) && canType, look: .bar) {
            pad.still { _ in onMore() }
        }
        .accessibilityIdentifier("agentScreen.key.more")
    }
}

extension TermKey {
    /// A drawn sign, for those that have one as large as the arrows.
    var symbol: String? {
        switch self {
        case .tab: return "arrow.right.to.line"
        case .enter: return "return"
        case .up: return "arrow.up"
        case .down: return "arrow.down"
        default: return nil
        }
    }
}

extension KeyLatch {
    /// VoiceOver reads the value after it: "Control, locked".
    func spoken(_ name: String) -> String { self == .locked ? name : "\(name), for the next key" }
}

/// Keys side by side, each as wide as its word needs; what is left is shared out evenly.
struct KeyRow: Layout {
    var spacing: CGFloat = 6

    private func widths(_ keys: Subviews, in width: CGFloat?) -> [CGFloat] {
        let own = keys.map { $0.sizeThatFits(.unspecified).width }
        let all = own.reduce(0, +)
        guard let width, width.isFinite, all > 0 else { return own }
        let free = width - all - spacing * CGFloat(own.count - 1)
        if free >= 0 { return own.map { $0 + free / CGFloat(own.count) } }
        return own.map { max(0, $0 * (all + free) / all) }
    }

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
        let all = widths(subviews, in: proposal.width)
        let height = subviews.map { $0.sizeThatFits(.unspecified).height }.max() ?? 0
        return CGSize(width: all.reduce(0, +) + spacing * CGFloat(max(0, all.count - 1)), height: height)
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
        var x = bounds.minX
        for (key, width) in zip(subviews, widths(subviews, in: bounds.width)) {
            key.place(at: CGPoint(x: x, y: bounds.minY), proposal: ProposedViewSize(width: width, height: bounds.height))
            x += width + spacing
        }
    }
}

/// One key: a monospaced glyph, a symbol, or a word over its key, on a quiet fill. One that is on is ink
/// with light text, and has a line under its sign when it stays on. Orange means that an agent needs you.
struct KeyCap: View {
    /// `bar`: on the key bar, whose words grow with the text and whose height never changes.
    enum Look { case plain, bar }

    var label: String?
    /// The key under the word.
    var under: String?
    var systemImage: String?
    let accessibility: String
    let enabled: Bool
    var latch = KeyLatch.off
    var look = Look.plain
    /// Pressed, and not any more: the finger left the key or was lifted.
    var onHold: ((Bool) -> Void)?
    let action: () -> Void
    @Environment(\.dynamicTypeSize) private var typeSize

    init(label: String? = nil, under: String? = nil, systemImage: String? = nil, accessibility: String, enabled: Bool, latch: KeyLatch = .off,
         look: Look = .plain, onHold: ((Bool) -> Void)? = nil, action: @escaping () -> Void) {
        self.label = label
        self.under = under
        self.systemImage = systemImage
        self.accessibility = accessibility
        self.enabled = enabled
        self.latch = latch
        self.look = look
        self.onHold = onHold
        self.action = action
    }

    private var isLarge: Bool { look == .bar && typeSize.isAccessibilitySize }
    private var ink: Color { latch == .off ? Color(.label) : Theme.surface }

    var body: some View {
        Button(action: action) {
            sign
                .lineLimit(1)
                .minimumScaleFactor(0.7)
                .foregroundStyle(ink)
                .padding(.horizontal, look == .bar ? 5 : 0)
                .frame(minWidth: look == .bar ? 44 : nil, maxWidth: .infinity)
                .frame(minHeight: isLarge ? 60 : 44, maxHeight: look == .bar ? (isLarge ? 60 : 44) : nil)
                .overlay(alignment: .bottom) {
                    if latch == .locked {
                        Capsule().fill(ink).frame(width: 16, height: 2).padding(.bottom, 7).accessibilityHidden(true)
                    }
                }
        }
        .buttonStyle(KeyPress(isOn: latch != .off, onHold: onHold))
        .disabled(!enabled)
        .opacity(enabled ? 1 : 0.4)
        .accessibilityLabel(accessibility)
        .accessibilityValue(latch == .locked ? "locked" : latch == .once ? "on" : "")
    }

    @ViewBuilder private var sign: some View {
        if let under, let label {
            if isLarge {
                // The small name would not be read at this size: it is only spoken.
                Text(label).font(.system(size: 23, weight: .medium))
            } else {
                VStack(spacing: 0) {
                    Text(label).font(.footnote.weight(.medium))
                    Text(under).font(.system(size: 10, design: .monospaced)).foregroundStyle(.secondary)
                }
            }
        } else if let systemImage {
            Image(systemName: systemImage).font(isLarge ? .system(size: 20, weight: .medium) : .subheadline.weight(.medium))
        } else {
            Text(label ?? "").font(isLarge ? .system(size: 23, weight: .medium) : .system(.subheadline, design: .monospaced).weight(.medium))
        }
    }
}

/// The fill of a key, stronger while it is pressed, and when that begins and ends.
private struct KeyPress: ButtonStyle {
    let isOn: Bool
    let onHold: ((Bool) -> Void)?

    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .background(isOn ? Theme.ink : Color(configuration.isPressed ? UIColor.systemFill : UIColor.tertiarySystemFill), in: RoundedRectangle(cornerRadius: 8, style: .continuous))
            .contentShape(Rectangle())
            .onChange(of: configuration.isPressed) { _, pressed in onHold?(pressed) }
    }
}

/// "··· more keys": modifiers, the rest of the keys, answers, F-keys and
/// the user's snippets. Keys go out at once and the sheet stays, like a
/// keyboard; a snippet goes into the composer (or the pane in typing
/// mode) and closes it.
struct MoreKeysSheet: View {
    let window: AgentWindowController
    /// An agent window: ⌃C sits at the top, under Interrupt.
    var interrupt = false
    let onSnippet: (String) -> Void
    @Environment(\.dismiss) private var dismiss
    @State private var snippets = SnippetStore.load()
    @State private var newSnippet = ""

    private let columns = [GridItem(.adaptive(minimum: 58), spacing: 8)]

    var body: some View {
        NavigationStack {
            List {
                if interrupt {
                    Section {
                        KeyCap(label: "⌃C", accessibility: "Control C, interrupts the agent", enabled: can(.ctrl("c"))) { press(.ctrl("c")) }
                        .accessibilityIdentifier("moreKeys.ctrlC")
                    } header: {
                        Text("Interrupt")
                    } footer: {
                        Text("Sends Ctrl-C at once. Esc on the bar also stops Claude and Codex.")
                    }
                }
                if window.state.takesRawInput {
                    Section("Modifiers, for the next key") {
                        HStack(spacing: 8) {
                            KeyCap(label: "Ctrl", accessibility: window.modifiers.ctrl.spoken("Control"), enabled: !pad.isPale && window.isReachable, latch: window.modifiers.ctrl) {
                                pad.still { _ in window.modifiers.ctrl.tap() }
                            }
                                .accessibilityIdentifier("moreKeys.ctrl")
                            KeyCap(label: "Alt", accessibility: window.modifiers.alt.spoken("Alt"), enabled: !pad.isPale && window.isReachable, latch: window.modifiers.alt) {
                                pad.still { _ in window.modifiers.alt.tap() }
                            }
                                .accessibilityIdentifier("moreKeys.alt")
                        }
                    }
                } else {
                    Section {
                        Label("Only the keys the agent window allows work here. The live window sends every key.", systemImage: "info.circle")
                            .font(.footnote)
                            .foregroundStyle(.secondary)
                    }
                }
                grid("Keys", KeyEncoding.keys)
                grid("Arrows and paging", KeyEncoding.navigation)
                grid("Answers", KeyEncoding.answers)
                grid("Function keys", KeyEncoding.functions)
                snippetSection
            }
            .listStyle(.insetGrouped)
            .gesture(KeyTouches(pad: pad))
            .navigationTitle("More keys")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .confirmationAction) {
                    Button("Done") { dismiss() }
                        .accessibilityIdentifier("moreKeys.done")
                }
            }
        }
        .presentationDetents([.medium, .large])
        .presentationDragIndicator(.visible)
    }

    private var pad: KeyPad { window.keys }
    private func can(_ key: TermKey) -> Bool { pad.can(.plain(key)) }
    private func press(_ key: TermKey) { pad.press(.plain(key)) }

    private func grid(_ title: String, _ keys: [TermKey]) -> some View {
        Section(title) {
            LazyVGrid(columns: columns, spacing: 8) {
                ForEach(keys) { key in
                    KeyCap(label: key.label, accessibility: key.accessibilityLabel, enabled: can(key),
                           onHold: key.repeats ? { $0 ? pad.hold(key) : pad.lift() } : nil) { press(key) }
                    .accessibilityIdentifier("moreKeys.\(key.label)")
                }
            }
            .padding(.vertical, 4)
        }
    }

    private var snippetSection: some View {
        Section {
            if snippets.items.isEmpty {
                Text("No snippets yet. Save text you send often, like “run the tests and fix what fails”.")
                    .font(.footnote)
                    .foregroundStyle(.secondary)
                    .accessibilityIdentifier("moreKeys.snippets.empty")
            }
            ForEach(snippets.items, id: \.self) { item in
                Button {
                    onSnippet(item)
                    dismiss()
                } label: {
                    Text(item).lineLimit(2).foregroundStyle(Color(.label))
                }
                .accessibilityHint(window.typing ? "Types it in the terminal" : "Puts it in the prompt field")
            }
            .onDelete { offsets in
                snippets.remove(atOffsets: offsets)
                snippets.save()
            }
            HStack {
                TextField("New snippet", text: $newSnippet, axis: .vertical)
                    .lineLimit(1 ... 3)
                    .accessibilityIdentifier("moreKeys.snippets.field")
                Button("Save") {
                    if snippets.add(newSnippet) {
                        snippets.save()
                        newSnippet = ""
                    }
                }
                .disabled(newSnippet.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                .accessibilityIdentifier("moreKeys.snippets.save")
            }
        } header: {
            Text("Snippets")
        }
    }
}
