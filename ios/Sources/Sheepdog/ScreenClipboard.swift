import AppleScreenSharing
import ARDProtocol
import Observation
import RemoteDesktopCore
import RemoteDesktopInteraction
import UIKit

/// Paste to Mac and Copy from Mac: content moves only on a tap. An offer says only that the
/// Mac's clipboard changed; `load()` is called only from `copy()`, `sendToRemote` only from
/// `paste(_:)`. Logs carry change counts and outcomes, never content.
@MainActor @Observable
final class ScreenClipboard {
    enum Outcome: String {   // the words shown; the log has the case's name
        case pasted = "Pasted on the Mac.", onMacClipboard = "On the Mac's clipboard. Tap Paste on the Mac."
        case copied = "Copied from the Mac.", noText = "The Mac's clipboard has no text.", empty = "The Mac's clipboard is empty."
        case tooLarge = "That's too much text to paste on the Mac.", timedOut = "The Mac didn't send its clipboard. Try again."
        case notConnected = "Not connected to the Mac.", failed = "That didn't work. Try again."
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

    init(clipboard: any ClipboardSync, pressPaste: @escaping () async -> Bool,   // write: this device only, no Universal Clipboard
         write: @escaping (String) -> Void = { UIPasteboard.general.setItems([["public.utf8-plain-text": $0]], options: [.localOnly: true]) }) {
        (self.clipboard, self.pressPaste, self.write) = (clipboard, pressPaste, write)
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
        guard !pasting else { return nil }   // a second tap while the first is on its way
        (pasting, notice) = (true, nil)
        defer { pasting = false }
        do {
            try await clipboard.sendToRemote([ClipboardItem(text: text)])
            let outcome: Outcome = await pressPaste() ? .pasted : .onMacClipboard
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
