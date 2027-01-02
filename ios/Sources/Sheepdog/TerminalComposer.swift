import SheepdogKit
import SwiftUI

/// The agent window's prompt field (dev/design/0006-phone-terminal.md
/// section 5): one compact line until it is used, then up to six. The
/// trailing button is Send while there is a draft, and Stop while the
/// draft is blank and the agent is working. `leading` is the slot for the
/// attach button (phase 4). On a project's page it is a field of its own (`Look.page`): the attach
/// button stands before it, and the round button in it starts the voice while it is empty.
struct TerminalComposer<Leading: View>: View {
    enum Look { case window, page }

    @Binding var text: String
    let placeholder: String
    let enabled: Bool
    let sending: Bool
    /// The agent is working: a blank draft offers Stop.
    let canStop: Bool
    let focused: FocusState<Bool>.Binding
    let onSend: () -> Void
    let onStop: () -> Void
    var fieldAccessibilityLabel: String? = nil
    var look = Look.window
    var onVoice: (() -> Void)? = nil
    /// A file is on its way: without its path the message would go without it.
    var waitsForFile = false
    /// The words in the field cannot be sent now; the field stays on.
    var sendOff = false
    /// In the blank field: words take its place.
    var talk: TalkToIt? = nil
    @ViewBuilder var leading: () -> Leading
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    /// Of one line of the field: the round button stands in its middle.
    @ScaledMetric(relativeTo: .body) private var line: CGFloat = 22

    private var draft: String { text.trimmingCharacters(in: .whitespacesAndNewlines) }
    private var showsStop: Bool { draft.isEmpty && canStop && enabled }
    private var showsTalk: Bool { talk != nil && draft.isEmpty && !sending }
    private var canSend: Bool { enabled && !sendOff && !waitsForFile && AgentScreenModel.canSend(text) }
    private var wrapsPrompt: Bool { fieldAccessibilityLabel != nil && dynamicTypeSize.isAccessibilitySize }
    private var prompt: Text? {
        guard fieldAccessibilityLabel != nil || look == .page else { return nil }
        return Text(placeholder).foregroundStyle(wrapsPrompt ? Color.clear : Theme.muted)
    }

    var body: some View {
        layout
            .animation(Theme.ease, value: focused.wrappedValue)
            #if DEBUG
            .onChange(of: text.isEmpty) { _, empty in
                if !empty, DebugLaunch.demoCardOn == "draft" { NotificationCenter.default.post(name: .demoCardTrigger, object: "draft") }
            }
            #endif
    }

    @ViewBuilder private var layout: some View {
        switch look {
        case .window:
            HStack(alignment: .bottom, spacing: 8) {
                HStack(alignment: .bottom, spacing: 6) {
                    leading()
                    field
                    if let talk, showsTalk {
                        // 44 to touch; the field keeps its height.
                        TalkToItButton(can: talk.can, name: talk.name, action: talk.action)
                            .padding(.vertical, -11)
                            .padding(.trailing, -10)
                    }
                }
                .padding(.horizontal, 12)
                .padding(.vertical, 8)
                .background(Theme.pillFill, in: RoundedRectangle(cornerRadius: 18, style: .continuous))
                .overlay(RoundedRectangle(cornerRadius: 18, style: .continuous).strokeBorder(Theme.line))
                button
            }
        case .page:
            let shape = RoundedRectangle(cornerRadius: 23, style: .continuous)
            HStack(alignment: .bottom, spacing: 4) {
                leading()
                HStack(alignment: .bottom, spacing: 0) {
                    field
                        .padding(.leading, 16)
                        .padding(.vertical, 11)
                    pageButton
                }
                .frame(minHeight: 46)
                .background(shape.fill(Theme.pillFill))
                .overlay(shape.strokeBorder(Theme.line))
            }
        }
    }

    private var field: some View {
        ZStack(alignment: .topLeading) {
            TextField(placeholder, text: $text, prompt: prompt, axis: .vertical)
                .lineLimit(1 ... (focused.wrappedValue ? 6 : look == .page && !text.isEmpty ? 3 : 1))
                .textInputAutocapitalization(.sentences)
                .focused(focused)
                .disabled(!enabled && !sending)
                .accessibilityLabel(fieldAccessibilityLabel ?? placeholder)
                .accessibilityIdentifier(look == .page ? "project.composer" : "agentScreen.field")
            if wrapsPrompt && text.isEmpty {
                Text(placeholder)
                    .foregroundStyle(Theme.muted)
                    .fixedSize(horizontal: false, vertical: true)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .contentShape(Rectangle())
                    .onTapGesture { if enabled { focused.wrappedValue = true } }
                    .allowsHitTesting(!focused.wrappedValue)
                    .accessibilityHidden(true)
            }
        }
    }

    /// The drawn circle is 32, its touch area 44.
    @ViewBuilder private var pageButton: some View {
        if draft.isEmpty, let onVoice {
            Button(action: onVoice) {
                Image(systemName: "waveform")
                    .font(.system(size: 18, weight: .medium))
                    .foregroundStyle(Theme.ink)
                    .frame(width: 46, height: max(46, line + 22))
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityLabel("Talk about this project")
            .accessibilityIdentifier("project.talk")
        } else {
            Button(action: onSend) {
                Image(systemName: "arrow.up")
                    .font(.system(size: 15, weight: .bold))
                    .foregroundStyle(Theme.surface)
                    .frame(width: 32, height: 32)
                    .background(Circle().fill(Theme.ink.opacity(canSend ? 1 : 0.3)))
                    .frame(width: 46, height: max(46, line + 22))
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .disabled(!canSend)
            .accessibilityLabel("Send")
            .accessibilityHint(waitsForFile ? "The file is still on its way" : "")
            .accessibilityIdentifier("project.send")
        }
    }

    @ViewBuilder private var button: some View {
        if sending {
            ProgressView().frame(width: 32, height: 32)
        } else if showsStop {
            Button(action: onStop) {
                Image(systemName: "stop.circle.fill")
                    .font(.system(size: 30))
                    .foregroundStyle(Color(.label))
            }
            .accessibilityLabel("Stop the current turn")
            .accessibilityIdentifier("agentScreen.stop")
        } else if !showsTalk {
            Button(action: onSend) {
                Image(systemName: "arrow.up.circle.fill")
                    .font(.system(size: 30))
                    .foregroundStyle(canSend ? Color.accentColor : Color(.tertiaryLabel))
            }
            .disabled(!canSend)
            .accessibilityLabel("Send prompt")
            .accessibilityIdentifier("agentScreen.send")
        }
    }
}

extension TerminalComposer where Leading == EmptyView {
    init(text: Binding<String>, placeholder: String, enabled: Bool, sending: Bool, canStop: Bool,
         focused: FocusState<Bool>.Binding, onSend: @escaping () -> Void, onStop: @escaping () -> Void) {
        self.init(text: text, placeholder: placeholder, enabled: enabled, sending: sending, canStop: canStop,
                  focused: focused, onSend: onSend, onStop: onStop, leading: { EmptyView() })
    }
}

// MARK: - The controller's keys, typing and Stop

extension AgentWindowController {
    /// A key from the bar or the more-keys sheet, with the latched
    /// modifiers: raw bytes on a live channel, else the daemon's
    /// allow-listed key (the snapshot window), else nothing. `pressed`: when
    /// it came down, for a question that came meanwhile.
    func send(termKey key: TermKey, pressed: Int? = nil) {
        if state.takesRawInput {
            guard keys.lets(key.bytes, pressed: pressed) else { return }
            var mods = modifiers
            let bytes = mods.apply(to: key.bytes)
            modifiers = mods
            sendRaw(bytes, pressed: pressed)
            Haptics.tap()
            return
        }
        modifiers = KeyModifiers()
        if let allowed = key.allowListed { send(key: allowed, pressed: pressed) }
    }

    /// Whether `key` can be sent now (the snapshot window has only the
    /// daemon's allow-list).
    func canSend(_ key: TermKey) -> Bool {
        state.takesRawInput || (canOperate && key.allowListed != nil)
    }

    /// Text typed on the system keyboard in typing mode (IME and
    /// dictation commit through SwiftTerm), with the latched modifiers.
    func typed(_ bytes: [UInt8]) {
        guard keys.letsTyped(bytes) else { return }
        guard !modifiers.isEmpty else { sendRaw(bytes); return }
        var mods = modifiers
        let out = mods.apply(to: bytes)
        modifiers = mods
        sendRaw(out)
    }

    /// Typing mode: the system keyboard types straight into the pane.
    func setTyping(_ on: Bool) {
        let on = on && state.takesRawInput && isReachable
        if !on { keys.end() }
        guard on != typing else { return }
        typing = on
        surface.setTyping(on)
    }

    /// Text into the pane as typed (a snippet in typing mode), no Enter.
    func sendText(_ text: String) {
        typed(Array(text.utf8))
    }

    /// Stop: the daemon's checked interrupt when it has agent actions,
    /// else Ctrl-C.
    func stop(actions: Bool) {
        guard let model, isReachable else { return }
        guard actions else {
            send(termKey: .ctrl("c"))
            return
        }
        Task {
            sending = true
            inputError = nil
            do {
                let pane = self.paneID
                let reply = try await model.action({ ActionRunner.Key.agent($0, pane, "stop") }, .agent) { try await $0.interruptAgent(paneID: pane) }
                sending = false
                lastReply = reply.spoken?.trimmedOrNil
                Haptics.stop()
            } catch {
                sending = false
                inputError = model.requestFailure(error).message
                Haptics.answerFailed()
            }
        }
    }
}
