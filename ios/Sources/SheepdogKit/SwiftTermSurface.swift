import Foundation
import SwiftTerm
import UIKit

// The SwiftTerm renderer: the only file that imports SwiftTerm
// (TerminalSurface.swift explains the seam). Replacing the renderer means
// replacing this file and keeping `TerminalRenderer`'s two factories.

/// Makes the renderer's grid and surface without naming the renderer.
public enum TerminalRenderer {
    /// The renderer's name and pinned version, for diagnostics.
    public static let name = "SwiftTerm 1.99.0"

    /// A headless grid of `cols × rows`.
    public static func makeGrid(cols: Int, rows: Int) -> TerminalGrid {
        SwiftTermGrid(cols: cols, rows: rows)
    }

    /// A drawn surface; put `view` in the window.
    @MainActor
    public static func makeSurface(fontSize: CGFloat = SwiftTermSurface.defaultFontSize) -> SwiftTermSurface {
        SwiftTermSurface(fontSize: fontSize)
    }

    /// The cell size the surface uses at `fontSize` on a screen of `scale`
    /// pixels per point, so a caller can predict the grid a view holds.
    /// SwiftTerm's own arithmetic: the width of "W", and ascent + descent +
    /// leading rounded up, both snapped to the pixel grid of
    /// `UIScreen.main.scale`. Without the snap, an 11 pt cell of 6.8 pt
    /// predicted 57 columns where a 2x iPad lays out 7 pt cells and 55.
    /// SwiftTerm also multiplies the height by its line spacing; that is 1
    /// here (never set), so it is left out.
    public static func geometry(fontSize: CGFloat, scale: CGFloat) -> TerminalGeometry {
        let font = SwiftTermSurface.font(ofSize: fontSize)
        let width = "W".size(withAttributes: [.font: font]).width
        let ct = font as CTFont
        let height = ceil(CTFontGetAscent(ct) + CTFontGetDescent(ct) + CTFontGetLeading(ct))
        return TerminalGeometry(cellWidth: max(1, (width * scale).rounded() / scale), cellHeight: max(1, ceil(height * scale) / scale))
    }
}

/// herdr-tui's frames are already composed by ghostty-vt, so the emulator
/// here keeps no scrollback (herdr-tui scrolls on the computer,
/// `term-scroll`). On herdr-core it keeps some: `SwiftTermSurface.keepsHistory`.
private func streamOptions(cols: Int, rows: Int) -> TerminalOptions {
    TerminalOptions(cols: cols, rows: rows, scrollback: 0)
}

private func cellFrom(_ data: CharData?) -> TerminalCell {
    guard let data else { return TerminalCell(text: "", width: 1) }
    let width = Int(data.width)
    if width == 0 { return TerminalCell(text: "", width: 0) }
    var text = data.getText()
    if text == "\u{0}" { text = "" }
    return TerminalCell(text: text, width: width, foreground: colorFrom(data.attribute.fg))
}

private func colorFrom(_ color: Attribute.Color) -> TerminalColor {
    switch color {
    case .ansi256(let code): return .indexed(code)
    case .trueColor(let r, let g, let b): return .rgb(r, g, b)
    case .defaultColor, .defaultInvertedColor: return .default
    }
}

// MARK: - Headless grid

final class SwiftTermGrid: TerminalGrid, TerminalDelegate {
    private var terminal: Terminal!

    init(cols: Int, rows: Int) {
        terminal = Terminal(delegate: self, options: streamOptions(cols: cols, rows: rows))
    }

    var cols: Int { terminal.cols }
    var rows: Int { terminal.rows }

    func feed(_ bytes: [UInt8]) {
        terminal.terminalLock.withLock { terminal.feed(byteArray: bytes) }
    }

    func resize(cols: Int, rows: Int) {
        guard cols != terminal.cols || rows != terminal.rows else { return }
        terminal.terminalLock.withLock { terminal.resize(cols: cols, rows: rows) }
    }

    func cell(col: Int, row: Int) -> TerminalCell {
        terminal.terminalLock.withLock { cellFrom(terminal.getCharData(col: col, row: row)) }
    }

    // TerminalDelegate: herdr's stream asks nothing that needs an answer.
    func send(source: Terminal, data: ArraySlice<UInt8>) {}
}

// MARK: - Drawn surface

/// SwiftTerm's UIKit `TerminalView` behind `TerminalSurface`.
///
/// The window decides where a drag and a tap go, so SwiftTerm's own handling
/// is switched off and replaced:
///
/// - one-finger vertical drag → `onScroll` (whole lines; SwiftTerm's scroll
///   view is disabled, and `scroll(lines:)` moves it on herdr-core);
/// - tap → `onTap` with the cell (`term-mouse`); SwiftTerm's single, double
///   and triple taps are disabled, so a tap never pops the keyboard or a
///   menu; a tap on a web address goes to `onLink` instead;
/// - pinch → a new font size, applied when the pinch ends (the view scales
///   as a preview meanwhile), so a pinch costs one `term-resize`;
/// - long-press stays SwiftTerm's: Select or Select All, drag to extend,
///   then Copy. (Its Paste goes out through `onInput`, which the window
///   forwards only on a live `control` channel.) Becoming first responder for that menu must not bring up a
///   keyboard, so `inputView` is an empty view and there is no accessory
///   bar; `keyboardEnabled` (phase 3's typing mode) brings the keyboard
///   back.
@MainActor
public final class SwiftTermSurface: NSObject, TerminalSurface {
    /// SF Mono 11 pt: about 58 columns on an iPhone 17 Pro in portrait
    /// (phone-terminal.md section 4, "Resize").
    public static let defaultFontSize: CGFloat = 11
    public static let fontSizeRange: ClosedRange<CGFloat> = 7 ... 20

    nonisolated static func font(ofSize size: CGFloat) -> UIFont {
        UIFont.monospacedSystemFont(ofSize: size, weight: .regular)
    }

    private let terminalView: GatedTerminalView
    private var lastSize: (cols: Int, rows: Int) = (0, 0)
    public private(set) var fontSize: CGFloat
    private var pinchStart: CGFloat = SwiftTermSurface.defaultFontSize
    private var dragRemainder: CGFloat = 0
    private var theme: TerminalTheme?
    private var contentChangePending = false
    /// Earlier output was on screen at the last `settle()`.
    private var away = false

    public var onSizeChange: ((_ cols: Int, _ rows: Int) -> Void)?
    public var onInput: (([UInt8]) -> Void)?
    /// The terminal's own answer to a program's question (`CSI c`): no one typed it.
    public var onReply: (([UInt8]) -> Void)? {
        get { terminalView.onReply }
        set { terminalView.onReply = newValue }
    }
    public var onFontSizeChange: ((CGFloat) -> Void)?
    public var onScroll: ((_ lines: Int) -> Void)?
    public var onTap: ((_ col: Int, _ row: Int) -> Void)?
    /// A tap on a web address: it goes here, not to the program. Unset, it is a tap like any other.
    public var onLink: ((URL) -> Void)?
    /// The history moved, also by SwiftTerm itself (Page Up on a keyboard): look at `readsBack`.
    public var onMove: (() -> Void)?
    /// VoiceOver's three-finger scroll, one screen. False: there is nothing further that way.
    public var onPage: ((_ older: Bool) -> Bool)?
    /// Called shortly after frames changed what is on screen (at most about
    /// three times a second), to refresh VoiceOver's copy of the text.
    public var onContentChange: (() -> Void)?

    /// Whether becoming first responder shows the system keyboard (phase 3
    /// typing mode). Off: long-press selection works without a keyboard.
    public var keyboardEnabled = false {
        didSet {
            guard keyboardEnabled != oldValue else { return }
            terminalView.inputView = keyboardEnabled ? nil : UIView(frame: .zero)
            terminalView.reloadInputViews()
        }
    }

    /// Whether the long-press menu offers Paste: only on a window whose
    /// input goes somewhere (a live `control` channel).
    public var pasteEnabled: Bool {
        get { terminalView.pasteEnabled }
        set { terminalView.pasteEnabled = newValue }
    }

    /// Typing mode on or off: the system keyboard (with IME and dictation,
    /// which SwiftTerm commits as text) comes up, or goes away.
    public func setTyping(_ on: Bool) {
        keyboardEnabled = on
        if on {
            terminalView.becomeFirstResponder()
        } else {
            terminalView.resignFirstResponder()
        }
    }

    /// The view to put on screen.
    public var view: UIView { container }
    private let container = TerminalContainerView()

    init(fontSize: CGFloat) {
        let size = min(max(fontSize, Self.fontSizeRange.lowerBound), Self.fontSizeRange.upperBound)
        self.fontSize = size
        terminalView = GatedTerminalView(
            frame: .zero,
            font: SwiftTermSurface.font(ofSize: size),
            options: streamOptions(cols: 80, rows: 24))
        super.init()
        terminalView.terminalDelegate = self
        // VoiceOver reads the container (`TerminalContainerView`): the
        // visible lines, one rotor line each. SwiftTerm's own reading
        // content is hidden.
        terminalView.isAccessibilityElement = false
        terminalView.accessibilityElementsHidden = true
        terminalView.frame = container.bounds
        terminalView.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        container.addSubview(terminalView)
        container.lines = { [weak self] in self?.accessibilityLines ?? [] }
        container.page = { [weak self] older in self?.onPage?(older) ?? false }
        container.lineHeight = { [weak self] in self?.geometry.cellHeight ?? 14 }
        terminalView.allowMouseReporting = false
        terminalView.isScrollEnabled = false
        terminalView.showsVerticalScrollIndicator = false
        terminalView.showsHorizontalScrollIndicator = false
        terminalView.inputAccessoryView = nil
        terminalView.inputView = UIView(frame: .zero)
        installGestures()
    }

    public var cols: Int { terminalView.terminalDimensions.cols }
    public var rows: Int { terminalView.terminalDimensions.rows }

    public func feed(_ bytes: [UInt8]) {
        terminalView.feed(byteArray: bytes[...])
        settle()
        scheduleContentChange()
    }

    // MARK: Earlier output

    /// How many lines the terminal keeps on herdr-core, as the web page does.
    public static let historyLines = 5000

    /// Keep what scrolls off the top. For herdr-core, which sends the
    /// program's own output and has no command to scroll back; herdr-tui
    /// sends composed screens and scrolls on the computer.
    public var keepsHistory = false {
        didSet {
            guard keepsHistory != oldValue else { return }
            terminalView.changeScrollback(keepsHistory ? Self.historyLines : 0)
            settle()
        }
    }

    /// A drag moves this terminal's own history: the program takes no mouse
    /// and does not fill the screen by itself.
    public var scrollsItself: Bool {
        keepsHistory && !terminalView.programTakesMouse && !terminalView.showsAlternateScreen
    }

    /// Earlier output is on screen, not the newest. New output leaves it there.
    public var readsBack: Bool { terminalView.canScroll && terminalView.scrollPosition < 1 }

    /// Moves through the history: positive shows older lines.
    public func scroll(lines: Int) {
        if lines > 0 { terminalView.scrollUp(lines: lines) } else { terminalView.scrollDown(lines: -lines) }
        settle()
        scheduleContentChange()
    }

    public func scrollToBottom() {
        guard away || readsBack else { return }
        away = false
        terminalView.scroll(toPosition: 1)
        scheduleContentChange()
    }

    /// Empties the screen and the history, and forgets the program's modes.
    public func reset() {
        scrollToBottom()
        terminalView.feed(text: "\u{1b}c")
    }

    /// At the bottom again by a drag, or because the program cleared the
    /// history: follow new output from here on.
    private func settle() {
        let back = readsBack
        if away, !back { scrollToBottom() } else { away = back }
    }

    public func snapshotText() -> String {
        var lines = accessibilityLines
        while lines.last?.isEmpty == true { lines.removeLast() }
        return lines.joined(separator: "\n")
    }

    public func setFontSize(_ size: CGFloat) {
        let size = min(max(size, Self.fontSizeRange.lowerBound), Self.fontSizeRange.upperBound)
        guard size != fontSize else { return }
        fontSize = size
        terminalView.font = Self.font(ofSize: size)
        if let theme { apply(theme: theme) }
    }

    public var accessibilityLines: [String] {
        terminalView.visibleRowsText(0..<rows).map { line in
            var line = line
            while line.hasSuffix(" ") { line.removeLast() }
            return line
        }
    }

    public func apply(theme: TerminalTheme) {
        self.theme = theme
        func ui(_ c: TerminalRGB, _ alpha: CGFloat = 1) -> UIColor {
            UIColor(red: CGFloat(c.r) / 255, green: CGFloat(c.g) / 255, blue: CGFloat(c.b) / 255, alpha: alpha)
        }
        func st(_ c: TerminalRGB) -> SwiftTerm.Color {
            SwiftTerm.Color(red: UInt16(c.r) * 257, green: UInt16(c.g) * 257, blue: UInt16(c.b) * 257)
        }
        terminalView.installColors(theme.ansi.map(st))
        terminalView.nativeBackgroundColor = ui(theme.background)
        terminalView.nativeForegroundColor = ui(theme.foreground)
        terminalView.backgroundColor = ui(theme.background)
        terminalView.caretColor = ui(theme.cursor)
        terminalView.selectedTextBackgroundColor = ui(theme.selection, CGFloat(theme.selectionAlpha))
        terminalView.setNeedsDisplay()
    }

    /// The selection, if any.
    public var selectedText: String? { terminalView.getSelection() }

    // MARK: Gestures

    private func installGestures() {
        // SwiftTerm's taps focus the view (the keyboard), select or pop a
        // menu; here a tap is a click on the pane.
        for recognizer in terminalView.gestureRecognizers ?? [] where recognizer is UITapGestureRecognizer {
            recognizer.isEnabled = false
        }
        let tap = UITapGestureRecognizer(target: self, action: #selector(tapped(_:)))
        terminalView.addGestureRecognizer(tap)

        let pan = UIPanGestureRecognizer(target: self, action: #selector(panned(_:)))
        pan.maximumNumberOfTouches = 1
        // An iPad trackpad's two-finger scroll and a mouse wheel: with indirect input events on,
        // they reach only a pan that allows them.
        pan.allowedScrollTypesMask = .all
        pan.delegate = self
        terminalView.addGestureRecognizer(pan)

        let pinch = UIPinchGestureRecognizer(target: self, action: #selector(pinched(_:)))
        terminalView.addGestureRecognizer(pinch)
    }

    /// The font's cell size, pulled into the range the grid SwiftTerm
    /// actually laid out allows (its font metrics differ from UIKit's by a
    /// fraction of a point), so a tap lands on the cell drawn under it.
    private var geometry: TerminalGeometry {
        var g = TerminalRenderer.geometry(fontSize: fontSize, scale: UIScreen.main.scale)
        let size = terminalView.bounds.size
        if cols > 0, size.width > 0 {
            let lo = size.width / CGFloat(cols + 1), hi = size.width / CGFloat(cols)
            g.cellWidth = min(max(g.cellWidth, lo + 0.001), hi)
        }
        if rows > 0, size.height > 0 {
            let lo = size.height / CGFloat(rows + 1), hi = size.height / CGFloat(rows)
            g.cellHeight = min(max(g.cellHeight, lo + 0.001), hi)
        }
        return g
    }

    @objc private func tapped(_ recognizer: UITapGestureRecognizer) {
        guard recognizer.state == .ended else { return }
        if terminalView.selectionActive {
            terminalView.selectNone()
            terminalView.setNeedsDisplay()
            UIMenuController.shared.hideMenu()
            return
        }
        let cell = self.cell(at: recognizer.location(in: terminalView))
        if let onLink, let url = link(col: cell.col, row: cell.row) {
            onLink(url)
            return
        }
        onTap?(cell.col, cell.row)
    }

    /// The web address drawn at a cell of the screen. SwiftTerm's own lookup is not public, so it is
    /// read from the rows; an address hidden under other words (OSC 8) is not found.
    func link(col: Int, row: Int) -> URL? {
        let rows = terminalView.terminalStateSnapshot().visibleRows.map {
            TerminalLink.Row(text: $0.text, widths: $0.cellWidths, wrapped: $0.isWrapped)
        }
        return TerminalLink.url(col: col, row: row, in: rows)
    }

    /// The screen's cell at a point of the terminal view, whose own
    /// coordinates begin at the oldest line it keeps.
    func cell(at point: CGPoint) -> (col: Int, row: Int) {
        let g = geometry, box = terminalView.bounds
        // With history above, the last row sits on the bottom edge, and the
        // part of a row that is left over is at the top.
        let slice = terminalView.contentSize.height > box.height ? max(0, box.height - CGFloat(rows) * g.cellHeight) : 0
        return g.cell(at: CGPoint(x: point.x - box.minX, y: point.y - box.minY - slice), cols: cols, rows: rows)
    }

    @objc private func panned(_ recognizer: UIPanGestureRecognizer) {
        switch recognizer.state {
        case .began:
            dragRemainder = 0
        case .changed:
            let dy = recognizer.translation(in: terminalView).y + dragRemainder
            recognizer.setTranslation(.zero, in: terminalView)
            let lines = geometry.lines(forDrag: dy)
            dragRemainder = dy - CGFloat(lines) * geometry.cellHeight
            if lines != 0 { onScroll?(lines) }
        default:
            dragRemainder = 0
        }
    }

    @objc private func pinched(_ recognizer: UIPinchGestureRecognizer) {
        switch recognizer.state {
        case .began:
            pinchStart = fontSize
        case .changed:
            // A preview only; the grid changes once, when the fingers lift.
            let s = clampedSize(pinchStart * recognizer.scale) / fontSize
            terminalView.transform = CGAffineTransform(scaleX: s, y: s)
        case .ended, .cancelled, .failed:
            terminalView.transform = .identity
            let target = clampedSize(pinchStart * recognizer.scale)
            if target != fontSize {
                setFontSize(target)
                onFontSizeChange?(fontSize)
            }
        default:
            break
        }
    }

    /// Clamped, and rounded to half points.
    private func clampedSize(_ size: CGFloat) -> CGFloat {
        let rounded = (size * 2).rounded() / 2
        return min(max(rounded, Self.fontSizeRange.lowerBound), Self.fontSizeRange.upperBound)
    }

    private func scheduleContentChange() {
        guard onContentChange != nil, !contentChangePending else { return }
        contentChangePending = true
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.3) { [weak self] in
            guard let self else { return }
            self.contentChangePending = false
            self.onContentChange?()
        }
    }

    fileprivate func reportSize(cols: Int, rows: Int) {
        guard cols > 0, rows > 0, (cols, rows) != lastSize else { return }
        lastSize = (cols, rows)
        settle()
        onSizeChange?(cols, rows)
    }
}

/// The surface's outer view, and what VoiceOver reads: the terminal's
/// visible lines as the value, and line by line through the rotor
/// (`UIAccessibilityReadingContent`).
final class TerminalContainerView: UIView, UIAccessibilityReadingContent {
    var lines: () -> [String] = { [] }
    var lineHeight: () -> CGFloat = { 14 }
    var page: (_ older: Bool) -> Bool = { _ in false }

    override init(frame: CGRect) {
        super.init(frame: frame)
        isAccessibilityElement = true
        accessibilityLabel = "Terminal"
        accessibilityTraits = [.staticText, .causesPageTurn]
        clipsToBounds = true
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) is not used") }

    func accessibilityLineNumber(for point: CGPoint) -> Int {
        let height = max(1, lineHeight())
        return min(max(0, Int(point.y / height)), max(0, lines().count - 1))
    }

    func accessibilityContent(forLineNumber lineNumber: Int) -> String? {
        let all = lines()
        return all.indices.contains(lineNumber) ? all[lineNumber] : nil
    }

    func accessibilityFrame(forLineNumber lineNumber: Int) -> CGRect {
        let height = lineHeight()
        let rect = CGRect(x: 0, y: CGFloat(lineNumber) * height, width: bounds.width, height: height)
        return UIAccessibility.convertToScreenCoordinates(rect, in: self)
    }

    override func accessibilityScroll(_ direction: UIAccessibilityScrollDirection) -> Bool {
        let moved: Bool
        switch direction {
        case .up, .previous: moved = page(true)
        case .down, .next: moved = page(false)
        default: moved = false
        }
        if moved { UIAccessibility.post(notification: .pageScrolled, argument: nil) }
        return moved
    }

    func accessibilityPageContent() -> String? {
        lines().joined(separator: "\n")
    }
}

extension SwiftTermSurface: UIGestureRecognizerDelegate {
    public func gestureRecognizerShouldBegin(_ recognizer: UIGestureRecognizer) -> Bool {
        guard let pan = recognizer as? UIPanGestureRecognizer else { return true }
        // After a long-press a drag moves the selection (SwiftTerm's own
        // pan), and a sideways drag is not a scroll.
        if terminalView.selectionActive { return false }
        let v = pan.velocity(in: terminalView)
        return abs(v.y) >= abs(v.x)
    }
}

extension SwiftTermSurface: TerminalViewDelegate {
    public func sizeChanged(source: TerminalView, newCols: Int, newRows: Int) {
        reportSize(cols: newCols, rows: newRows)
    }

    public func send(source: TerminalView, data: ArraySlice<UInt8>) {
        onInput?(Array(data))
    }

    public func setTerminalTitle(source: TerminalView, title: String) {}
    public func hostCurrentDirectoryUpdate(source: TerminalView, directory: String?) {}
    public func scrolled(source: TerminalView, position: Double) {
        settle()
        onMove?()
    }
    public func requestOpenLink(source: TerminalView, link: String, params: [String: String]) {}
    public func bell(source: TerminalView) {}
    public func clipboardCopy(source: TerminalView, content: Data) {
        UIPasteboard.general.string = String(decoding: content, as: UTF8.self)
    }
    public func iTermContent(source: TerminalView, content: ArraySlice<UInt8>) {}
    public func rangeChanged(source: TerminalView, startY: Int, endY: Int) {}
}

/// SwiftTerm's view with Paste gated: its `canPerformAction` always offers
/// Paste and is not overridable, so the action's target is withheld
/// instead, which hides the menu item.
final class GatedTerminalView: TerminalView {
    var pasteEnabled = false
    var onReply: (([UInt8]) -> Void)?

    // What the program asked for. SwiftTerm shows it only to these callbacks,
    // which run inside `feed`, and the surface feeds on the main thread.
    nonisolated(unsafe) private(set) var programTakesMouse = false
    nonisolated(unsafe) private(set) var showsAlternateScreen = false

    nonisolated override func mouseModeChanged(source: Terminal) {
        programTakesMouse = source.mouseMode != .off
        super.mouseModeChanged(source: source)
    }

    nonisolated override func bufferActivated(source: Terminal) {
        showsAlternateScreen = source.isCurrentBufferAlternate
        super.bufferActivated(source: source)
    }

    /// The terminal answers a program. What the user types does not come here.
    nonisolated override func send(source: Terminal, data: ArraySlice<UInt8>) {
        let bytes = Array(data)
        DispatchQueue.main.async { [weak self] in self?.onReply?(bytes) }
    }

    override func target(forAction action: Selector, withSender sender: Any?) -> Any? {
        if action == #selector(paste(_:)), !pasteEnabled { return nil }
        return super.target(forAction: action, withSender: sender)
    }

    override func paste(_ sender: Any?) {
        guard pasteEnabled else { return }
        super.paste(sender)
    }
}
