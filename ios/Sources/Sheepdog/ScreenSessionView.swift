import RemoteDesktopCore
import SheepdogKit
import SwiftUI
import UIKit

/// A Mac's screen (design PR 6; boards 3 d, 4, 5, 10, 14 b): the Metal
/// picture over the whole screen, the toolbar that hides after 4 s, the
/// details card, the locked notice, and the Mac keys above the keyboard.
/// The ⋯ sheet lives here, not on the key bar, so it stays when the bar goes.
struct ScreenSessionView: View {
    let model: ScreenSessionModel
    let macName: String
    /// Board 8 c: the one quiet retry, over the last picture.
    var reconnecting = false
    /// A Remember that could not be saved, said in the details card.
    var notice: String?
    let onDone: () -> Void
    @State private var chrome = ScreenChrome()
    @State private var keyboardUp = false
    @State private var keyboardHeight = 0.0
    @State private var safeBottom = 0.0
    @State private var paneHeight = 0.0
    @State private var showMoreKeys = false
    @State private var lockedSeen = false
    @State private var leaving = false
    @Environment(\.accessibilityVoiceOverEnabled) private var voiceOver

    var body: some View {
        GeometryReader { proxy in
            let insets = ScreenSizerDriver.PaneInsets(proxy.safeAreaInsets)
            // The touch surface (PR 7) carries the picture's VoiceOver label
            // and trait; the toolbar and handle sit above it and keep their touches.
            ScreenDisplayHost(model: model, keyboardUp: $keyboardUp)
                .opacity(model.ended == nil ? 1 : 0)   // no frozen picture once it ends
                .accessibilityHidden(true)
                .ignoresSafeArea()
                .screenTouchInput(model.touch, computerName: macName)
                .onChange(of: [proxy.size.width, proxy.size.height, insets.top, insets.leading, insets.bottom, insets.trailing, keyboardHeight],
                          initial: true) {
                    (safeBottom, paneHeight) = (insets.bottom, proxy.size.height)
                    let container = CGSize(width: proxy.size.width + insets.leading + insets.trailing,
                                           height: proxy.size.height + insets.top + insets.bottom)
                    model.layout(container: container, safeAreaInsets: insets, keyboardHeight: keyboardHeight)
                }
        }
        .ignoresSafeArea(.keyboard)
        .background(Color.black.ignoresSafeArea())
        .overlay(alignment: .top) {
            // A quiet reconnect (PR 10) shows its card instead of the ended page.
            if model.ended == nil || reconnecting { top.animation(.easeInOut(duration: 0.2), value: chrome.toolbarShown) }
        }
        .overlay { if let ended = model.ended, !reconnecting { endedPage(ended) } }
        .overlay(alignment: .bottom) {
            if keyboardHeight > 0 {
                ScreenKeyBar(sender: model.keys) { showMoreKeys = true }
                    .padding(.bottom, max(0, keyboardHeight - safeBottom))
            }
        }
        .sheet(isPresented: $showMoreKeys) { ScreenMoreKeysSheet(sender: model.keys) }
        .onReceive(NotificationCenter.default.publisher(for: UIResponder.keyboardWillChangeFrameNotification)) { note in
            guard let frame = note.userInfo?[UIResponder.keyboardFrameEndUserInfoKey] as? CGRect,
                  let screen = (UIApplication.shared.connectedScenes.first as? UIWindowScene)?.screen else { return }
            keyboardHeight = max(0, screen.bounds.maxY - frame.minY)
        }
        .onReceive(NotificationCenter.default.publisher(for: UIResponder.keyboardWillHideNotification)) { _ in keyboardHeight = 0 }
        .environment(\.colorScheme, .dark)   // always over black, whatever the phone's mode
        .statusBarHidden()
        .persistentSystemOverlays(.hidden)
        .onDisappear { Task { await model.stop() } }
        .onAppear {
            model.start()
            chrome.voiceOverRunning = voiceOver
            chrome.showDetails()
        }
        .onChange(of: voiceOver) { chrome.voiceOverRunning = voiceOver }
        .onChange(of: model.screenLocked) {
            lockedSeen = false
            if model.screenLocked { AccessibilityNotification.Announcement("\(macName) is locked").post() }
        }
    }

    private func done() {
        guard !leaving else { return }
        leaving = true
        keyboardUp = false
        Task {
            await model.stop()
            onDone()
        }
    }

    private var top: some View {
        VStack(alignment: .leading, spacing: 8) {
            if chrome.toolbarShown { toolbar.transition(.opacity) } else { handle }
            // At large text the cards scroll in at most 40 % of the pane, so the picture stays in sight.
            ViewThatFits(in: .vertical) {
                cards
                ScrollView { cards }
            }
            .frame(maxHeight: paneHeight > 0 ? paneHeight * 0.4 : nil, alignment: .top)
        }
        .padding(.horizontal, 12)
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private var cards: some View {
        VStack(alignment: .leading, spacing: 8) {
            if chrome.detailsShown { card(details).transition(.opacity) }
            if model.screenLocked && !lockedSeen { card(lockedNotice) }
            if reconnecting { card(reconnectNotice) }
        }
    }

    /// One row; at large text two (board 10 note 2), the badge keeping its words.
    private var toolbar: some View {
        ViewThatFits(in: .horizontal) {
            HStack(spacing: 8) { doneButton; badge; Spacer(minLength: 0); keyboardButton; moreMenu }
            VStack(alignment: .leading, spacing: 8) {
                HStack(spacing: 8) { doneButton; badge }
                HStack(spacing: 8) { keyboardButton; moreMenu }
            }
        }
        .buttonStyle(ScreenChipStyle())
        .font(.subheadline.weight(.medium))
        .simultaneousGesture(TapGesture().onEnded { chrome.touched() })
    }

    private var doneButton: some View {
        Button("Done", action: done)
            .accessibilityLabel("Leave the screen").accessibilityHint("Ends the session.").accessibilityIdentifier("screen.done")
    }

    private var badge: some View {
        Button { chrome.toggleDetails() } label: {
            Label { Text(model.info.mode == .highPerformance ? "High Performance" : "Standard") } icon: {
                Circle().fill(.green).frame(width: 8, height: 8)
            }
        }
        .accessibilityLabel(model.badgeAccessibilityLabel).accessibilityHint("Session details").accessibilityIdentifier("screen.badge")
    }

    private var keyboardButton: some View {
        Button { keyboardUp = keyboardHeight == 0; chrome.touched() } label: { Image(systemName: "keyboard") }
            .accessibilityLabel(keyboardHeight > 0 ? "Hide keyboard" : "Keyboard").accessibilityIdentifier("screen.keyboard")
    }

    private var moreMenu: some View {
        Menu {
            Button("Mac keys and shortcuts", systemImage: "command") { showMoreKeys = true }
            Button("Session details", systemImage: "info.circle") { chrome.showDetails() }
            Button("Disconnect", systemImage: "xmark", role: .destructive, action: done)
        } label: { Image(systemName: "ellipsis") }
            .accessibilityLabel("More").accessibilityIdentifier("screen.more")
    }

    /// Board 4 c: what stays of the toolbar; a tap or a swipe down brings it back.
    private var handle: some View {
        Capsule().fill(.white.opacity(0.7)).frame(width: 44, height: 5)
            .padding(12).contentShape(Rectangle())
            .frame(maxWidth: .infinity)
            .onTapGesture { chrome.touched() }
            .gesture(DragGesture(minimumDistance: 8).onEnded { if $0.translation.height > 0 { chrome.touched() } })
            .accessibilityElement().accessibilityLabel("Show toolbar").accessibilityAddTraits(.isButton)
            .accessibilityAction { chrome.touched() }
            .accessibilityIdentifier("screen.handle")
    }

    private var details: some View {
        Label {
            VStack(alignment: .leading, spacing: 2) {
                Text(model.details).fontWeight(.semibold)
                Text(model.security).foregroundStyle(.secondary)
                if let notice { Text(notice) }
            }
        } icon: { Image(systemName: "info.circle") }
            .accessibilityElement(children: .combine)
            .accessibilityIdentifier("screen.details")
    }

    /// The session ended (PR 10 brings the reconnect pages): say so plainly.
    private func endedPage(_ reason: DisconnectReason) -> some View {
        VStack(spacing: 16) {
            Image(systemName: "display.trianglebadge.exclamationmark").font(.largeTitle).accessibilityHidden(true)
            Text("Disconnected from \(macName)").font(.title3.bold()).multilineTextAlignment(.center)
            Text(Self.text(reason)).foregroundStyle(.secondary).multilineTextAlignment(.center)
            Button("Done", action: done).buttonStyle(ScreenChipStyle()).accessibilityIdentifier("screen.ended.done")
        }
        .padding(24)
        .foregroundStyle(.white)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Color.black.ignoresSafeArea())
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("screen.ended")
    }

    static func text(_ reason: DisconnectReason) -> String {
        switch reason {
        case .remoteClosed: "The Mac ended the session."
        case .userInitiated: "You ended the session."
        default: "The connection to the Mac was lost."
        }
    }

    /// Board 14 b: a notice over the picture, not an error.
    private var lockedNotice: some View {
        VStack(alignment: .leading, spacing: 8) {
            Label("**\(macName) is locked.** Tap the password field on the Mac's screen and type its password with the keyboard.",
                  systemImage: "lock.fill")
            HStack(spacing: 16) {
                Button("Keyboard") { keyboardUp = true }
                Button("OK") { lockedSeen = true }
            }
            .fontWeight(.semibold)
        }
        .accessibilityIdentifier("screen.locked")
    }

    private var reconnectNotice: some View {
        VStack(alignment: .leading, spacing: 8) {
            Label { Text("**Reconnecting…** The network dropped. The picture comes back by itself.") } icon: { ProgressView() }
            Button("Stop", action: done).fontWeight(.semibold).accessibilityIdentifier("screen.reconnect.stop")
        }
        .onAppear { AccessibilityNotification.Announcement("Reconnecting").post() }
    }

    private func card(_ content: some View) -> some View {
        content.font(.footnote).padding(12)
            .frame(maxWidth: 520, alignment: .leading)
            .background(.regularMaterial, in: RoundedRectangle(cornerRadius: 12))
    }
}

/// The toolbar's dark chips over the picture (board 4 a).
private struct ScreenChipStyle: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .padding(.horizontal, 12).padding(.vertical, 7)
            .frame(minHeight: 44)
            .foregroundStyle(.white)
            .background(.black.opacity(configuration.isPressed ? 0.8 : 0.6), in: Capsule())
    }
}

/// Puts the renderer's Metal layer in the view tree, and types into the Mac:
/// the view is the keyboard's text input while the keyboard is up.
struct ScreenDisplayHost: UIViewRepresentable {
    let model: ScreenSessionModel
    @Binding var keyboardUp: Bool

    func makeUIView(context: Context) -> ScreenDisplayView {
        let view = ScreenDisplayView()
        view.backgroundColor = .black
        view.layer.addSublayer(model.renderer.layer)
        view.metal = model.renderer.layer
        view.keys = model.keys
        // An iPad window closing ends the session too.
        view.onSceneGone = { [model] in Task { await model.stop() } }
        return view
    }

    func updateUIView(_ view: ScreenDisplayView, context: Context) {
        view.follow(locked: model.screenLocked)
        if keyboardUp, !view.isFirstResponder {
            view.becomeFirstResponder()
        } else if !keyboardUp, view.isFirstResponder {
            view.resignFirstResponder()
        }
    }
}

final class ScreenDisplayView: UIView, UIKeyInput, UITextInputTraits {
    var metal: CALayer?
    var keys: ScreenKeySender?
    var onSceneGone: (() -> Void)?
    private var sceneObserver: (any NSObjectProtocol)?
    // Text goes to the Mac as typed: no corrections on the way.
    var autocorrectionType = UITextAutocorrectionType.no
    var autocapitalizationType = UITextAutocapitalizationType.none
    var spellCheckingType = UITextSpellCheckingType.no
    var smartQuotesType = UITextSmartQuotesType.no
    var smartDashesType = UITextSmartDashesType.no
    var smartInsertDeleteType = UITextSmartInsertDeleteType.no
    var inlinePredictionType = UITextInlinePredictionType.no
    var isSecureTextEntry = false

    /// While the Mac's lock screen asks for its password, keys are secure
    /// entry: iOS then gives only its own keyboard, with no dictation and
    /// nothing learnt. Otherwise a third-party keyboard can see what is typed.
    func follow(locked: Bool) {
        guard isSecureTextEntry != locked else { return }
        isSecureTextEntry = locked
        if isFirstResponder { reloadInputViews() }
    }

    override func didMoveToWindow() {
        super.didMoveToWindow()
        sceneObserver.map(NotificationCenter.default.removeObserver)
        sceneObserver = nil
        guard let scene = window?.windowScene else { return }
        sceneObserver = NotificationCenter.default.addObserver(forName: UIScene.didDisconnectNotification, object: scene, queue: .main) { [weak self] _ in
            MainActor.assumeIsolated { self?.onSceneGone?() }
        }
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        metal?.frame = bounds
    }

    override var canBecomeFirstResponder: Bool { true }
    var hasText: Bool { true }
    func insertText(_ text: String) { keys?.insert(text) }
    func deleteBackward() { keys?.deleteBackward() }
}

extension ScreenSizerDriver.PaneInsets {
    init(_ insets: EdgeInsets) {
        self.init(top: insets.top, leading: insets.leading, bottom: insets.bottom, trailing: insets.trailing)
    }
}
