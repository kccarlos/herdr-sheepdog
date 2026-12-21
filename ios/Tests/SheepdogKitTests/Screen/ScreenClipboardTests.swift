#if os(iOS)
import ARDProtocol
import RemoteDesktopCore
import RemoteDesktopInteraction
import XCTest
@testable import Sheepdog

/// Paste to Mac and Copy from Mac with a fake clipboard and a recording key
/// sink that write into one ordered log: the text goes to the Mac's clipboard
/// before ⌘V, and the Mac's clipboard is read only on Copy from Mac.
@MainActor
final class ScreenClipboardTests: XCTestCase {
    private final class Log: @unchecked Sendable {
        var lines: [String] = []
        var holdNext = false, held: CheckedContinuation<Void, Never>?   // the next send waits until resumed
    }
    private final class Loads: @unchecked Sendable { var count = [0, 0] }

    /// Key downs as the log writes them.
    nonisolated private static func downs(_ events: [InputEvent]) -> [String] {
        events.compactMap { if case let .key(key) = $0, key.phase == .down { "key \(key.key)" } else { nil } }
    }

    private final class Fake: ClipboardSync, @unchecked Sendable {
        let log: Log
        var error: (any Error)?
        init(log: Log) { self.log = log }
        func remoteOffers() -> AsyncStream<RemoteClipboardOffer> { AsyncStream { $0.finish() } }
        func sendToRemote(_ items: [ClipboardItem]) async throws {
            if let error { throw error }
            if log.holdNext { log.holdNext = false; await withCheckedContinuation { log.held = $0 } }
            log.lines.append("clipboard " + items.map { $0.text ?? "-" }.joined(separator: ","))
        }
    }

    private final class Keys: InputSink, @unchecked Sendable {
        let log: Log
        init(log: Log) { self.log = log }
        func send(_ event: InputEvent) {
            log.lines += ScreenClipboardTests.downs([event])
        }
    }

    private func clipboard(connected: Bool = true, error: (any Error)? = nil, written: ((String) -> Void)? = nil) -> (ScreenClipboard, Log) {
        let log = Log()
        let fake = Fake(log: log)
        fake.error = error
        let keys = ScreenKeySender(sink: Keys(log: log), connected: connected, hold: { _ in })
        return (ScreenClipboard(clipboard: fake, pressPaste: ScreenClipboard.pressPaste(keys), write: written ?? { _ in }), log)
    }

    func testPasteSendsTheTextThenCommandV() async {
        let (sent, log) = clipboard()
        let outcome = await sent.paste("A=1")
        XCTAssertEqual(outcome, .pasted)
        let commandV = Self.downs(ShortcutCatalog.shortcut(withID: "editing.paste")!.pressEvents)
        XCTAssertFalse(commandV.isEmpty)
        XCTAssertEqual(log.lines, ["clipboard A=1"] + commandV, "the Mac's clipboard first, then ⌘V")

        // Too large: nothing replaced, so no ⌘V that would paste the old clipboard.
        let (tooLarge, refused) = clipboard(error: PasteboardError.tooLarge)
        let failed = await tooLarge.paste("A=1")
        XCTAssertEqual(failed, .tooLarge)
        XCTAssertEqual(refused.lines, [])

        // The keys dropped: the text is on the Mac's clipboard, and it does not say Pasted.
        let (dropped, onClipboard) = clipboard(connected: false)
        let outcomeDropped = await dropped.paste("A=1")
        XCTAssertEqual(outcomeDropped, .onMacClipboard)
        XCTAssertEqual(onClipboard.lines, ["clipboard A=1"])

        // A second tap while the first paste is on its way does nothing (no second ⌘V).
        let (twice, both) = clipboard()
        both.holdNext = true
        let first = Task { await twice.paste("A=1") }
        let deadline = Date().addingTimeInterval(10)
        while both.held == nil {
            if Date() > deadline {
                XCTFail("the first paste never reached the held keys within 10 s")
                return
            }
            await Task.yield()
        }
        let second = await twice.paste("A=1")
        XCTAssertNil(second, "the second tap is ignored")
        both.held?.resume()
        let firstOutcome = await first.value
        XCTAssertEqual(firstOutcome, .pasted)
        XCTAssertEqual(both.lines, ["clipboard A=1"] + commandV)
    }

    func testTheMacClipboardIsFetchedOnlyOnCopy() async {
        var written: [String] = []
        let (copier, _) = clipboard { written.append($0) }
        let nothingYet = await copier.copy()
        XCTAssertNil(nothingYet, "no offer: nothing to fetch")

        let counts = Loads()
        let image = ClipboardItem(representations: ["public.png": Data([1, 2, 3])])
        let first = RemoteClipboardOffer(changeCount: 1, typeIdentifiers: []) { counts.count[0] += 1; return [ClipboardItem(text: "old")] }
        let second = RemoteClipboardOffer(changeCount: 2, typeIdentifiers: []) { counts.count[1] += 1; return [image, ClipboardItem(text: "new")] }
        copier.receive(first)
        copier.receive(second)
        XCTAssertEqual(counts.count, [0, 0], "an offer alone fetches nothing")
        XCTAssertTrue(copier.hasOffer)

        let copied = await copier.copy()
        XCTAssertEqual(copied, .copied)
        XCTAssertEqual(counts.count, [0, 1], "only the latest offer, once")
        XCTAssertEqual(written, ["new"], "the first item that has text")

        // An image only: nothing written to this device.
        copier.receive(RemoteClipboardOffer(changeCount: 3, typeIdentifiers: []) { [image] })
        let noText = await copier.copy()
        XCTAssertEqual(noText, .noText)
        XCTAssertEqual(written, ["new"])
    }
}
#endif
