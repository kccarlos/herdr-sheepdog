import AppleScreenSharing
import ARDProtocol
import Observation
import RemoteDesktopCore
import RemoteDesktopInteraction
import UIKit

/// Paste to Mac and Copy from Mac: content moves on a tap, and typed text beyond ASCII goes to the
/// Mac by `paste(_:announce: false)`. An offer says only that the Mac's clipboard changed;
/// `load()` is called only from `copy()`, `sendToRemote` only from `paste(_:)`. Logs carry
/// change counts and outcomes, never content.
@MainActor @Observable
final class ScreenClipboard {
    enum Outcome: String {   // the words shown; the log has the case's name
        case pasted = "Pasted on the Mac.", onMacClipboard = "On the Mac's clipboard. Tap Paste on the Mac."
        case copied = "Copied from the Mac.", noText = "The Mac's clipboard has no text.", empty = "The Mac's clipboard is empty."
        case tooLarge = "That's too much text to paste on the Mac.", timedOut = "The Mac didn't send its clipboard. Try again."
        case notConnected = "Not connected to the Mac.", failed = "That didn't work. Try again."
        case secureTyping = "The Mac has secure typing on (a password field or Secure Keyboard Entry): only plain letters go. Nothing was sent."
    }

    private var latest: RemoteClipboardOffer?   // the newest offer, never fetched by itself
    var hasOffer: Bool { latest != nil }
    private(set) var copying = false
    private(set) var pasting = false
    /// The last outcome: 2 s for a success, about 6 s for anything else, or until the next tap.
    private(set) var notice: Outcome?
    @ObservationIgnored private let clipboard: any ClipboardSync
    @ObservationIgnored private let pressPaste: () async -> Bool
    @ObservationIgnored private let write: (String) -> Void
    @ObservationIgnored private var tasks: [String: Task<Void, Never>] = [:]
    @ObservationIgnored private let settle: (Duration) async -> Void
    @ObservationIgnored private var waiting: [CheckedContinuation<Void, Never>] = []
    /// The Mac reads its clipboard when it handles ⌘V: the next write waits this long after it.
    static let pasteSettle = Duration.milliseconds(250)

    init(clipboard: any ClipboardSync, pressPaste: @escaping () async -> Bool,   // write: this device only, no Universal Clipboard
         write: @escaping (String) -> Void = { UIPasteboard.general.setItems([["public.utf8-plain-text": $0]], options: [.localOnly: true]) },
         settle: @escaping (Duration) async -> Void = { try? await Task.sleep(for: $0) }) {
        (self.clipboard, self.pressPaste, self.write, self.settle) = (clipboard, pressPaste, write, settle)
    }

    /// ⌘V through the session's keys; false when the keys are not connected, so nothing was pressed.
    static func pressPaste(_ keys: ScreenKeySender) -> () async -> Bool {
        { [keys] in
            guard keys.isConnected, let paste = ShortcutCatalog.shortcut(withID: "editing.paste") else { return false }
            await keys.send(paste)
            return true
        }
    }

    func watch() { tasks["watch"] = Task { [weak self, clipboard] in for await offer in clipboard.remoteOffers() { self?.receive(offer) } } }

    func receive(_ offer: RemoteClipboardOffer) {
        latest = offer
        ScreenSessionLog.write("screen clipboard offer=\(offer.changeCount)")
    }

    /// Replaces the Mac's clipboard with `text`, then presses ⌘V on the Mac. Typed text that
    /// the Mac cannot take as keys comes this way too, with `announce` off: only a failure shows.
    func paste(_ text: String, announce: Bool = true) async -> Outcome? {
        if pasting, announce { return nil }   // a second tap while the first is on its way
        while pasting { await withCheckedContinuation { waiting.append($0) } }   // typed text waits its turn
        pasting = true
        if announce { notice = nil }
        defer { pasting = false; waiting.forEach { $0.resume() }; waiting.removeAll() }
        do {
            await clipboard.untilInputFlows()
            try await clipboard.sendToRemote([ClipboardItem(text: text)])
            let pressed = await pressPaste()
            if pressed { await settle(Self.pasteSettle) }
            let outcome: Outcome = pressed ? .pasted : .onMacClipboard
            return announce || outcome != .pasted ? show(outcome) : outcome
        } catch {
            return show(Self.outcome(for: error))
        }
    }

    /// The Mac's clipboard text, from its latest offer, onto this device.
    func copy() async -> Outcome? {
        guard let offer = latest, !copying else { return nil }
        (copying, notice) = (true, nil)
        defer { copying = false }
        do {
            let items = try await offer.load()
            guard let text = items.lazy.compactMap(\.text).first else { return show(items.isEmpty ? .empty : .noText) }
            write(text)
            return show(.copied)
        } catch {
            return show(Self.outcome(for: error))
        }
    }

    func say(_ outcome: Outcome) { _ = show(outcome) }
    var waitingCount: Int { waiting.count }   // typed pastes waiting for one on its way
    func startCopy() { if tasks["copy"] == nil { tasks["copy"] = Task { _ = await copy(); tasks["copy"] = nil } } }   // one fetch at a time
    func cancelCopy() { tasks["copy"]?.cancel() }   // the sheet closed
    func stop() { tasks.values.forEach { $0.cancel() } }

    static func outcome(for error: any Error) -> Outcome? {
        switch error {
        case PasteboardError.tooLarge: .tooLarge
        case ARDError.transport(.timedOut): .timedOut
        case ARDError.closedByPeer: .notConnected
        case is CancellationError, ARDError.cancelled: nil
        default: .failed
        }
    }

    private func show(_ outcome: Outcome?) -> Outcome? {
        guard let outcome else { return nil }
        notice = outcome
        ScreenSessionLog.write("screen clipboard outcome=\(outcome)")
        tasks["notice"]?.cancel()
        tasks["notice"] = Task { [weak self] in
            try? await Task.sleep(for: outcome == .pasted || outcome == .copied ? .seconds(2) : .seconds(6))
            if !Task.isCancelled { self?.notice = nil }
        }
        return outcome
    }
}
