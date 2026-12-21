import RemoteDesktopCore
import SheepdogKit
import SwiftUI
import UIKit

/// A Mac's screen (design PR 6; boards 3 d, 4, 5, 10, 14 b, 15): the Metal
/// picture over the whole screen, the toolbar that hides after 4 s with the
/// input mode badge, the details card, the mode hint, the locked notice, and
/// the Mac keys above the keyboard.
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
    @State private var keyBarHeight = 0.0
    @State private var safeBottom = 0.0
    @State private var paneHeight = 0.0
    @State private var showMoreKeys = false
    @State private var lockedSeen = false
    @State private var standardAnnounced = false
    @State private var leaving = false
    @Environment(\.accessibilityVoiceOverEnabled) private var voiceOver

    var body: some View {
        GeometryReader { proxy in
            let insets = ScreenSizerDriver.PaneInsets(proxy.safeAreaInsets)
            // The touch surface (PR 7) carries the picture's VoiceOver label
            // and trait; the toolbar and handle sit above it and keep their touches.
            ScreenDisplayHost(model: model, keyboardUp: $keyboardUp, keyboardHeight: $keyboardHeight)
                .opacity(model.ended == nil ? 1 : 0)   // no frozen picture once it ends
                .accessibilityHidden(true)
                .ignoresSafeArea()
                .screenTouchInput(model.touch, computerName: macName)
                .onChange(of: [proxy.size.width, proxy.size.height, insets.top, insets.leading, insets.bottom, insets.trailing, keyboardHeight, keyBarHeight],
                          initial: true) {
                    (safeBottom, paneHeight) = (insets.bottom, proxy.size.height)
                    let container = CGSize(width: proxy.size.width + insets.leading + insets.trailing,
                                           height: proxy.size.height + insets.top + insets.bottom)
                    model.layout(container: container, safeAreaInsets: insets, keyboardHeight: keyboardHeight, keyBarHeight: keyBarHeight)
                }
        }
        .ignoresSafeArea(.keyboard)
        .background(Color.black.ignoresSafeArea())
        .overlay(alignment: .top) {
            // A quiet reconnect (PR 10) shows its card instead of the ended page.
            if model.ended == nil || reconnecting {
                top.animation(.easeInOut(duration: 0.2), value: chrome.toolbarShown)
                    // VoiceOver's two-finger scrub closes the details card.
                    .accessibilityAction(.escape) { if chrome.detailsShown { chrome.toggleDetails() } }
            }
        }
        .overlay { if let ended = model.ended, !reconnecting { endedPage(ended) } }
        #if DEBUG
        .overlay(alignment: .bottomLeading) { ScreenTestVoice.holdButton }
        #endif
        .overlay(alignment: .bottom) {
            if keyboardHeight > 0 {
                ScreenKeyBar(sender: model.keys) { showMoreKeys = true }
                    // Before the padding, which is the keyboard's own height.
                    .onGeometryChange(for: Double.self) { $0.size.height } action: { keyBarHeight = $0 }
                    .padding(.bottom, max(0, keyboardHeight - safeBottom))
                    // Placed by the measured height only, not lifted again by SwiftUI.
                    .ignoresSafeArea(.keyboard)
            }
        }
        // The whole page, not only the picture: an iPad window would otherwise
        // shrink it to the keyboard's top and lift the key bar twice.
        .ignoresSafeArea(.keyboard)
        .sheet(isPresented: $showMoreKeys) { ScreenMoreKeysSheet(sender: model.keys, clipboard: model.clipboard) }
        .environment(\.colorScheme, .dark)   // always over black, whatever the phone's mode
        .statusBarHidden()
        .persistentSystemOverlays(.hidden)
        .onDisappear { Task { await model.stop() } }
        .onAppear {
            model.start()
            chrome.voiceOverRunning = voiceOver
            chrome.showDetails()
        }
        // Once the Mac's display is shown, so the screen change does not cut it off.
        .onChange(of: model.display != nil) {
            guard model.display != nil, !standardAnnounced, let standard = model.standardAnnouncement(mac: macName) else { return }
            standardAnnounced = true
            AccessibilityNotification.Announcement(standard).post()
            ScreenSessionLog.write("screen announce standard")
        }
        .onChange(of: voiceOver) { chrome.voiceOverRunning = voiceOver }
        .onChange(of: model.clipboard?.notice) { model.clipboard?.notice.map { AccessibilityNotification.Announcement($0.rawValue).post() } }
        .onChange(of: model.displaysAsleep) {
            if model.displaysAsleep { AccessibilityNotification.Announcement("\(macName)'s display is asleep").post() }
        }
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
            if chrome.hintShown { card(hint).transition(.opacity) }
            if chrome.detailsShown { card(details).transition(.opacity) }
            if model.displaysAsleep { card(asleepNotice) }
            if model.screenLocked && !lockedSeen { card(lockedNotice) }
            if reconnecting { card(reconnectNotice) }
            if !showMoreKeys, let notice = model.clipboard?.notice { card(Text(notice.rawValue)) }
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

    /// Board 15: names the input; its menu switches it and shows or hides
    /// the details card (the way to close it under VoiceOver).
    private var badge: some View {
        Menu {
            Group {
                Toggle("Touch", systemImage: "hand.point.up.left", isOn: mode(.touch)).accessibilityIdentifier("screen.mode.touch")
                Toggle("Trackpad", systemImage: "rectangle.and.hand.point.up.left", isOn: mode(.trackpad))
                    .accessibilityIdentifier("screen.mode.trackpad")
                Toggle("Fill screen", systemImage: "arrow.up.left.and.arrow.down.right", isOn: fill)
                    .accessibilityHint("Uses the whole screen, under the camera and the home indicator.")
                    .accessibilityIdentifier("screen.fill")
                Button(chrome.detailsShown ? "Hide session details" : "Show session details", systemImage: "info.circle") { chrome.toggleDetails() }
                    .accessibilityIdentifier("screen.mode.details")
            }
            .onAppear { chrome.hold() }
            .onDisappear { chrome.touched() }
        } label: {
            Label {
                HStack(spacing: 4) { Text(model.badgeText); Image(systemName: "chevron.down").font(.caption.weight(.semibold)) }
            } icon: { Circle().fill(.green).frame(width: 8, height: 8) }
        }
        .accessibilityLabel("Input: \(Self.name(model.inputMode))").accessibilityValue(model.badgeAccessibilityLabel)
        .accessibilityHint("Switch to \(model.inputMode == .touch ? "trackpad" : "touch"), fill the screen or see session details")
        .accessibilityIdentifier("screen.badge")
    }

    private func mode(_ mode: ScreenInputMode) -> Binding<Bool> {
        Binding(get: { model.inputMode == mode }, set: { on in
            guard on, mode != model.inputMode else { return }
            model.setInputMode(mode)
            AccessibilityNotification.Announcement("\(Self.hint(mode).title) \(Self.hint(mode).text)").post()
            chrome.showHint()
        })
    }

    private var fill: Binding<Bool> {
        Binding(get: { model.fit == .fill }, set: { on in
            model.setFit(on ? .fill : .fit)
            AccessibilityNotification.Announcement(on ? "The picture fills the screen" : "The picture fits inside the screen").post()
        })
    }

    static func name(_ mode: ScreenInputMode) -> String { mode == .touch ? "Touch" : "Trackpad" }

    /// Board 15 c: what the new mode does, after each switch.
    static func hint(_ mode: ScreenInputMode) -> (title: String, text: String) {
        switch mode {
        case .touch: ("Touch.", "Tap where you want to click. Touch and hold to right-click. Scroll with two fingers.")
        case .trackpad: ("Trackpad.", "One finger moves the pointer. Tap to click, tap with two fingers to right-click, "
                         + "scroll with two fingers, pinch to zoom. To drag, touch and hold, then move.")
        }
    }

    private var hint: some View {
        Text("**\(Self.hint(model.inputMode).title)** \(Self.hint(model.inputMode).text)")
            .frame(maxWidth: .infinity, alignment: .leading)
            .accessibilityIdentifier("screen.hint")
    }

    private var keyboardButton: some View {
        Button { keyboardUp = keyboardHeight == 0; chrome.touched() } label: { Image(systemName: "keyboard") }
            .accessibilityLabel(keyboardHeight > 0 ? "Hide keyboard" : "Keyboard").accessibilityIdentifier("screen.keyboard")
    }

    private var moreMenu: some View {
        Menu {
            if model.soundAvailable {
                Toggle(model.voiceHeld ? "Mac sound (off while the voice is on)" : "Mac sound", systemImage: "speaker.wave.2",
                       isOn: Binding(get: { model.soundOn && !model.voiceHeld }, set: { model.setSound($0) }))
                    .disabled(model.voiceHeld).accessibilityIdentifier("screen.sound")
            } else {
                Button("Mac sound needs High Performance", systemImage: "speaker.slash") {}.disabled(true)   // Standard
            }
            Button("Clipboard, keys and shortcuts", systemImage: "command") { showMoreKeys = true }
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
                if let note = model.standardNote { Text(note) }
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
            Label("**\(macName) is locked.** Type its password with the keyboard.",
                  systemImage: "lock.fill")
            HStack(spacing: 16) {
                Button("Keyboard") { keyboardUp = true }
                Button("OK") { lockedSeen = true }
            }
            .fontWeight(.semibold)
        }
        .accessibilityIdentifier("screen.locked")
    }

    /// The Mac's displays slept: no picture comes, and the session stays.
    private var asleepNotice: some View {
        Button { model.wakeDisplays() } label: {
            Label("**\(macName)'s display is asleep.** Tap to wake it.", systemImage: "moon.zzz.fill")
                .frame(maxWidth: .infinity, alignment: .leading)
        }
        .buttonStyle(.plain)
        .accessibilityHint("Wakes the Mac's display.")
        .accessibilityIdentifier("screen.asleep")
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
    /// How much of this view the keyboard covers, from its bottom edge.
    @Binding var keyboardHeight: Double

    func makeUIView(context: Context) -> ScreenDisplayView {
        let view = ScreenDisplayView()
        view.backgroundColor = .black
        view.layer.addSublayer(model.renderer.layer)
        view.layer.addSublayer(model.ring)   // above the picture
        view.metal = model.renderer.layer
        view.keys = model.keys
        if let clipboard = model.clipboard {
            view.paste = { [weak clipboard] in _ = await clipboard?.paste($0, announce: false) }
            view.refuse = { [weak clipboard] in clipboard?.say(.secureTyping) }
        }
        view.onKeyboard = { keyboardHeight = $0 }
        // An iPad window closing ends the session too.
        view.onSceneGone = { [model] in Task { await model.stop() } }
        return view
    }

    func updateUIView(_ view: ScreenDisplayView, context: Context) {
        view.follow(locked: model.screenLocked, secureInput: model.secureInput)
        if keyboardUp, !view.isFirstResponder {
            view.becomeFirstResponder()
        } else if !keyboardUp, view.isFirstResponder {
            view.resignFirstResponder()
        }
    }
}

final class ScreenDisplayView: UIView, UITextInput {
    var metal: CALayer?
    var keys: ScreenKeySender?
    var onKeyboard: ((Double) -> Void)?
    private var reported = 0.0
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
    /// Either way, or with a password field's secure input on, nothing beyond ASCII is
    /// sent: pasting would leave the password on the Mac's clipboard, and keys type
    /// Latin letters for it. A word being spelt is dropped when either changes.
    func follow(locked: Bool, secureInput: Bool = false) {
        if secureInput != self.secureInput || locked != isSecureTextEntry { dropComposition() }
        // Pastes still queued were typed for the field before: they do not go to this one.
        if (secureInput && !self.secureInput) || (locked && !isSecureTextEntry), pending.contains(where: { !$0.isEmpty }) {
            pending = pending.map { _ in "" }
            joinable = false
            refuse?()
        }
        self.secureInput = secureInput
        guard isSecureTextEntry != locked else { return }
        isSecureTextEntry = locked
        if isFirstResponder { reloadInputViews() }
    }
    private(set) var secureInput = false

    /// Follows the keyboard's top, so a layout pass runs whenever the keyboard moves.
    private let keyboardEdge = UIView()

    override init(frame: CGRect) {
        super.init(frame: frame)
        keyboardEdge.isUserInteractionEnabled = false
        keyboardEdge.translatesAutoresizingMaskIntoConstraints = false
        addSubview(keyboardEdge)
        NSLayoutConstraint.activate([
            keyboardEdge.topAnchor.constraint(equalTo: keyboardLayoutGuide.topAnchor),
            keyboardEdge.bottomAnchor.constraint(equalTo: bottomAnchor),
            keyboardEdge.leadingAnchor.constraint(equalTo: leadingAnchor),
            keyboardEdge.widthAnchor.constraint(equalToConstant: 0),
        ])
    }

    @available(*, unavailable)
    required init?(coder: NSCoder) { fatalError("init(coder:) is not used") }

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
        // In this view's own space, so an iPad window that does not fill the
        // screen measures it right. With no keyboard the guide is the safe area.
        let height = Self.keyboardHeight(covered: bounds.maxY - keyboardLayoutGuide.layoutFrame.minY,
                                         safeBottom: safeAreaInsets.bottom, typing: isFirstResponder)
        if height != reported {
            reported = height
            // Not inside a layout pass: SwiftUI state changes after it.
            DispatchQueue.main.async { [weak self] in self?.onKeyboard?(height) }
        }
    }

    /// The keyboard is this view's only while it takes the typing. Just after
    /// the iPhone turns, the guide still stands at the old safe area's height
    /// (34 points over landscape's 20): without the check, a key bar showed
    /// with no keyboard until the next layout pass.
    static func keyboardHeight(covered: Double, safeBottom: Double, typing: Bool) -> Double {
        typing && covered > safeBottom + 1 ? covered : 0
    }

    override var canBecomeFirstResponder: Bool { true }
    var hasText: Bool { true }

    // MARK: Input methods
    // Pinyin, kana and other input methods spell a word as marked text before
    // a candidate is chosen. The composition stays here, on the iPhone; only
    // the committed text goes to the Mac, once. With nothing marked, typing
    // goes straight out as before. The document is the composition alone.
    private var marked = ""
    private var markedSelection = 0
    /// Puts text the Mac cannot take as keys on its clipboard and presses ⌘V:
    /// the Mac types a key code for every character it is sent, so 中 or an
    /// emoji came out as Latin letters. Plain ASCII still goes as keys.
    var paste: (@MainActor (String) async -> Void)?
    /// Says that text beyond ASCII was not sent to a password field.
    var refuse: (() -> Void)?
    /// Keys typed after a paste wait for it, so nothing arrives out of order.
    private var typing: Task<Void, Never>?
    private var queued = 0
    /// The text of each queued paste, oldest first. While the newest has not started, more
    /// text joins it: a quick run of emoji is one paste.
    private var pending: [String] = []
    private var joinable = false

    static func typesAsKeys(_ text: String) -> Bool { text.unicodeScalars.allSatisfy(\.isASCII) }

    func insertText(_ text: String) {
        (marked, markedSelection) = ("", 0)
        guard !Self.typesAsKeys(text) else { return after { $0.keys?.insert(text) } }
        if isSecureTextEntry || secureInput { refuse?(); return }
        guard let paste else { return after { $0.keys?.insert(text) } }
        if joinable, !pending.isEmpty { pending[pending.count - 1] += text; return }
        pending.append(text)
        joinable = true
        queue { view in
            let text = view.pending.removeFirst()
            if view.pending.isEmpty { view.joinable = false }
            if !text.isEmpty { await paste(text) }
        }
    }

    override func resignFirstResponder() -> Bool {
        dropComposition()
        return super.resignFirstResponder()
    }

    private func dropComposition() {
        guard !marked.isEmpty else { return }
        inputDelegate?.textWillChange(self)
        (marked, markedSelection) = ("", 0)
        inputDelegate?.textDidChange(self)
    }

    func deleteBackward() {
        guard !marked.isEmpty else { return after { $0.keys?.deleteBackward() } }
        marked.removeLast()
        markedSelection = marked.count
    }

    /// At once, unless a paste is still on its way.
    private func after(_ keys: @escaping @MainActor (ScreenDisplayView) -> Void) {
        if typing == nil { keys(self) } else { joinable = false; queue { keys($0) } }
    }

    private func queue(_ step: @escaping @MainActor (ScreenDisplayView) async -> Void) {
        queued += 1
        let (previous, number) = (typing, queued)
        typing = Task { [weak self] in
            await previous?.value
            guard let self else { return }
            await step(self)
            if queued == number { typing = nil }
        }
    }

    /// Returns once everything typed so far has gone out.
    func sent() async { await typing?.value }

    func setMarkedText(_ markedText: String?, selectedRange: NSRange) {
        marked = markedText ?? ""
        markedSelection = min(selectedRange.location, marked.count)
    }

    func unmarkText() {
        let committed = marked
        (marked, markedSelection) = ("", 0)
        if !committed.isEmpty { insertText(committed) }
    }

    var markedTextRange: UITextRange? { marked.isEmpty ? nil : TextRange(0, marked.count) }
    var markedTextStyle: [NSAttributedString.Key: Any]?
    var selectedTextRange: UITextRange? {
        get { TextRange(markedSelection, markedSelection) }
        set { markedSelection = (newValue?.start as? TextPosition)?.offset ?? marked.count }
    }
    weak var inputDelegate: (any UITextInputDelegate)?
    lazy var tokenizer: any UITextInputTokenizer = UITextInputStringTokenizer(textInput: self)
    var beginningOfDocument: UITextPosition { TextPosition(0) }
    var endOfDocument: UITextPosition { TextPosition(marked.count) }

    func text(in range: UITextRange) -> String? {
        guard let range = range as? TextRange else { return nil }
        return String(Array(marked)[clamp(range.lower)..<clamp(range.upper)])
    }

    /// The system replaces a range only to correct or predict, both off here.
    func replace(_ range: UITextRange, withText text: String) { insertText(text) }
    func textRange(from fromPosition: UITextPosition, to toPosition: UITextPosition) -> UITextRange? {
        guard let from = fromPosition as? TextPosition, let to = toPosition as? TextPosition else { return nil }
        return TextRange(from.offset, to.offset)
    }
    func position(from position: UITextPosition, offset: Int) -> UITextPosition? {
        guard let position = position as? TextPosition else { return nil }
        let moved = position.offset + offset
        return (0...marked.count).contains(moved) ? TextPosition(moved) : nil
    }
    func position(from position: UITextPosition, in direction: UITextLayoutDirection, offset: Int) -> UITextPosition? {
        self.position(from: position, offset: direction == .left || direction == .up ? -offset : offset)
    }
    func compare(_ position: UITextPosition, to other: UITextPosition) -> ComparisonResult {
        let (a, b) = ((position as? TextPosition)?.offset ?? 0, (other as? TextPosition)?.offset ?? 0)
        return a < b ? .orderedAscending : a > b ? .orderedDescending : .orderedSame
    }
    func offset(from: UITextPosition, to toPosition: UITextPosition) -> Int {
        ((toPosition as? TextPosition)?.offset ?? 0) - ((from as? TextPosition)?.offset ?? 0)
    }
    func position(within range: UITextRange, farthestIn direction: UITextLayoutDirection) -> UITextPosition? {
        direction == .left || direction == .up ? range.start : range.end
    }
    func characterRange(byExtending position: UITextPosition, in direction: UITextLayoutDirection) -> UITextRange? {
        textRange(from: position, to: self.position(within: TextRange(0, marked.count), farthestIn: direction) ?? position)
    }
    func baseWritingDirection(for position: UITextPosition, in direction: UITextStorageDirection) -> NSWritingDirection { .natural }
    func setBaseWritingDirection(_ writingDirection: NSWritingDirection, for range: UITextRange) {}
    /// Near the bottom middle, so the candidate bar sits by the keyboard.
    func firstRect(for range: UITextRange) -> CGRect { caretRect(for: range.start) }
    func caretRect(for position: UITextPosition) -> CGRect {
        CGRect(x: bounds.midX, y: keyboardLayoutGuide.layoutFrame.minY - 24, width: 2, height: 20)
    }
    func selectionRects(for range: UITextRange) -> [UITextSelectionRect] { [] }
    func closestPosition(to point: CGPoint) -> UITextPosition? { endOfDocument }
    func closestPosition(to point: CGPoint, within range: UITextRange) -> UITextPosition? { range.end }
    func characterRange(at point: CGPoint) -> UITextRange? { nil }

    private func clamp(_ offset: Int) -> Int { max(0, min(offset, marked.count)) }

    final class TextPosition: UITextPosition {
        let offset: Int
        init(_ offset: Int) { self.offset = offset }
    }

    final class TextRange: UITextRange {
        let lower: Int, upper: Int
        init(_ a: Int, _ b: Int) { (lower, upper) = (min(a, b), max(a, b)) }
        override var start: UITextPosition { TextPosition(lower) }
        override var end: UITextPosition { TextPosition(upper) }
        override var isEmpty: Bool { lower == upper }
    }
}

extension ScreenSizerDriver.PaneInsets {
    init(_ insets: EdgeInsets) {
        self.init(top: insets.top, leading: insets.leading, bottom: insets.bottom, trailing: insets.trailing)
    }
}
