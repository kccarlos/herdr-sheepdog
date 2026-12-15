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
    /// The words shown; the log has the case's name.
    enum Outcome: String {
        case pasted = "Pasted on the Mac.", onMacClipboard = "On the Mac's clipboard. Tap Paste on the Mac."
        case copied = "Copied from the Mac.", noText = "The Mac's clipboard has no text.", empty = "The Mac's clipboard is empty."
        case tooLarge = "That's too much text to paste on the Mac.", timedOut = "The Mac didn't send its clipboard. Try again."
        case notConnected = "Not connected to the Mac.", failed = "That didn't work. Try again."
        var text: String { rawValue }
    }

    private var latest: RemoteClipboardOffer?   // the newest offer, never fetched by itself
    var hasOffer: Bool { latest != nil }
    private(set) var copying = false
    /// The last outcome: 2 s for a success, about 6 s for anything else, or until the next tap.
    private(set) var notice: Outcome?
    @ObservationIgnored private let clipboard: any ClipboardSync
    @ObservationIgnored private let pressPaste: () async -> Bool
    @ObservationIgnored private let write: (String) -> Void
    @ObservationIgnored private let log: (String) -> Void
    @ObservationIgnored private let sleep: (Duration) async -> Void
    @ObservationIgnored private var tasks: [String: Task<Void, Never>] = [:]

    /// `write`: this device only, no Universal Clipboard for the Mac's text.
    init(clipboard: any ClipboardSync, pressPaste: @escaping () async -> Bool,
         write: @escaping (String) -> Void = { UIPasteboard.general.setItems([["public.utf8-plain-text": $0]], options: [.localOnly: true]) },
         log: @escaping (String) -> Void = ScreenSessionLog.write, sleep: @escaping (Duration) async -> Void = { try? await Task.sleep(for: $0) }) {
        (self.clipboard, self.pressPaste, self.write, self.log, self.sleep) = (clipboard, pressPaste, write, log, sleep)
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
        log("screen clipboard offer=\(offer.changeCount)")
    }

    /// Replaces the Mac's clipboard with `text`, then presses ⌘V on the Mac.
    func paste(_ text: String) async -> Outcome? {
        notice = nil
        do {
            try await clipboard.sendToRemote([ClipboardItem(text: text)])
            return show(await pressPaste() ? .pasted : .onMacClipboard)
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

    func startCopy() { tasks["copy"] = Task { _ = await copy() } }   // Copy from Mac's row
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
        log("screen clipboard outcome=\(outcome)")
        tasks["notice"] = Task { [weak self, sleep] in
            await sleep(outcome == .pasted || outcome == .copied ? .seconds(2) : .seconds(6))
            if !Task.isCancelled, self?.notice == outcome { self?.notice = nil }
        }
        return outcome
    }
}
