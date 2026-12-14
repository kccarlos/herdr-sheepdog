#if os(iOS)
import RemoteDesktopCore
import RemoteDesktopInteraction
import XCTest
@testable import Sheepdog

/// The Mac keys above the keyboard in a screen session (`ScreenKeys`,
/// `ScreenKeySender`): modifiers latch through the vendored `ModifierLatch`
/// (tap: next key only, tap again: locked, tap again: off), keys and typed
/// text go out as `KeyTranslator` makes them, and shortcuts come from
/// `ShortcutCatalog`.
final class ScreenKeysTests: XCTestCase {
    private func down(_ key: KeyCode, _ modifiers: KeyModifiers = []) -> InputEvent {
        .key(KeyEvent(key: key, modifiers: modifiers, phase: .down))
    }

    private func up(_ key: KeyCode, _ modifiers: KeyModifiers = []) -> InputEvent {
        .key(KeyEvent(key: key, modifiers: modifiers, phase: .up))
    }

    // MARK: latch states

    func testTapLatchesForTheNextKeyThenLocksThenReleases() {
        var keys = ScreenKeys()
        XCTAssertEqual(keys.tap(.command), [down(.leftCommand)])
        XCTAssertEqual(keys.state(of: .command), .oneShot)
        XCTAssertEqual(keys.accessibilityLabel(for: .command), "Command, latched for the next key")
        XCTAssertEqual(keys.tap(.command), [], "locking sends nothing: the key is already down")
        XCTAssertEqual(keys.state(of: .command), .locked)
        XCTAssertEqual(keys.accessibilityLabel(for: .command), "Command, locked")
        XCTAssertEqual(keys.tap(.command), [up(.leftCommand)])
        XCTAssertEqual(keys.state(of: .command), .off)
        XCTAssertEqual(keys.accessibilityLabel(for: .command), "Command")
    }

    func testOneShotModifierReleasesAfterOneKey() {
        var keys = ScreenKeys()
        keys.tap(.command)
        let sent = keys.stroke(.leftArrow)
        let expected = KeyTranslator().stroke(.leftArrow, modifiers: .leftCommand) + [up(.leftCommand)]
        XCTAssertEqual(sent, expected)
        XCTAssertEqual(keys.state(of: .command), .off)
        XCTAssertEqual(keys.stroke(.leftArrow), KeyTranslator().stroke(.leftArrow))
    }

    func testLockedModifierStaysForEveryKey() {
        var keys = ScreenKeys()
        keys.tap(.control)
        keys.tap(.control)
        XCTAssertEqual(keys.stroke(.upArrow), KeyTranslator().stroke(.upArrow, modifiers: .leftControl))
        XCTAssertEqual(keys.stroke(.upArrow), KeyTranslator().stroke(.upArrow, modifiers: .leftControl))
        XCTAssertEqual(keys.state(of: .control), .locked)
    }

    func testTwoModifiersLatchTogether() {
        var keys = ScreenKeys()
        XCTAssertEqual(keys.tap(.option), [down(.leftOption)])
        XCTAssertEqual(keys.tap(.command), [down(.leftCommand, .leftOption)])
        let sent = keys.stroke(.escape)
        let chord: KeyModifiers = [.leftOption, .leftCommand]
        XCTAssertEqual(Array(sent.prefix(2)), KeyTranslator().stroke(.escape, modifiers: chord))
        XCTAssertEqual(sent.count, 4, "both one-shot modifiers come up after the key")
        XCTAssertTrue(keys.isEmpty)
    }

    // MARK: key events per KeyTranslator

    func testFunctionLatchUsesTheFnLayerAndIsNeverSent() {
        var keys = ScreenKeys()
        XCTAssertEqual(keys.tap(.function), [], "fn stays on this side")
        let sent = keys.stroke(.leftArrow)
        XCTAssertEqual(sent, KeyTranslator().stroke(.leftArrow, modifiers: .function))
        guard case let .key(event) = sent.first else { return XCTFail("no key event") }
        XCTAssertEqual(event.key, .home)
        XCTAssertFalse(event.modifiers.contains(.function))
        XCTAssertEqual(keys.state(of: .function), .off)
    }

    func testFunctionWithADigitTypesAFunctionKey() {
        var keys = ScreenKeys()
        keys.tap(.function)
        let sent = keys.insert("1")
        guard case let .key(event) = sent.first else { return XCTFail("no key event") }
        XCTAssertEqual(event.key, .f1)
        XCTAssertFalse(event.modifiers.contains(.function), "fn is never sent")
        XCTAssertEqual(sent.count, 2)
        XCTAssertTrue(keys.isEmpty)
    }

    func testTypedTextGoesOutAsText() {
        var keys = ScreenKeys()
        XCTAssertEqual(keys.insert("hi"), [.text("hi")])
        XCTAssertEqual(keys.insert("a\n"), KeyTranslator().events(forInsertedText: "a\n", modifiers: []))
    }

    func testTypedLetterWithCommandIsAShortcut() {
        var keys = ScreenKeys()
        keys.tap(.command)
        let sent = keys.insert("c")
        XCTAssertEqual(sent, KeyTranslator().events(forInsertedText: "c", modifiers: .leftCommand) + [up(.leftCommand)])
        XCTAssertTrue(keys.isEmpty)
    }

    func testDeleteBackwardUsesTheLatch() {
        var keys = ScreenKeys()
        keys.tap(.function)
        XCTAssertEqual(keys.deleteBackward(), KeyTranslator().eventsForDeleteBackward(modifiers: .function))
        XCTAssertTrue(keys.isEmpty)
    }

    func testReleaseAllLiftsLockedModifiers() {
        var keys = ScreenKeys()
        keys.tap(.shift)
        keys.tap(.shift)
        keys.tap(.control)
        let sent = keys.releaseAll()
        XCTAssertEqual(Set(sent), [up(.leftShift, .leftControl), up(.leftControl)])
        XCTAssertEqual(sent.count, 2)
        XCTAssertTrue(keys.isEmpty)
    }

    // MARK: shortcuts

    func testShortcutReleasesTheLatchFirstThenSendsItsOwnChord() {
        var keys = ScreenKeys()
        keys.tap(.command)
        keys.tap(.command)
        let copy = try! XCTUnwrap(ShortcutCatalog.shortcut(withID: "editing.copy"))
        let (press, release) = keys.shortcut(copy)
        XCTAssertEqual(press, [up(.leftCommand)] + copy.pressEvents)
        XCTAssertEqual(release, copy.releaseEvents)
        XCTAssertTrue(keys.isEmpty, "a locked ⌘ is not left down on the Mac by the chord's own release")
    }

    func testMoreListResolvesInTheCatalog() {
        XCTAssertFalse(ScreenKeys.quickShortcuts.isEmpty)
        for id in ScreenKeys.quickShortcutIDs {
            XCTAssertNotNil(ShortcutCatalog.shortcut(withID: id), id)
        }
        XCTAssertEqual(ScreenKeys.quickShortcuts.count, ScreenKeys.quickShortcutIDs.count)
    }

    func testBarLayout() {
        XCTAssertEqual(ScreenKeys.barModifiers, [.control, .option, .command, .shift])
        XCTAssertEqual(ScreenKeys.barKeys.map(\.key), [.escape, .tab, .leftArrow, .rightArrow])
        XCTAssertEqual(ScreenKeys.barKeys.map(\.accessibility), ["Escape", "Tab", "Left arrow", "Right arrow"])
    }

    // MARK: the sender and its sink

    @MainActor
    func testSenderSendsTheChordHalvesAHoldApart() async {
        let sink = RecordingInputSink()
        var holds: [Duration] = []
        let sender = ScreenKeySender(sink: sink, hold: { holds.append($0) })
        sender.tap(.command)
        let copy = ShortcutCatalog.shortcut(withID: "editing.copy")!
        await sender.send(copy)
        XCTAssertEqual(holds, [Shortcut.holdDuration])
        XCTAssertEqual(sink.events, [down(.leftCommand), up(.leftCommand)] + copy.pressEvents + copy.releaseEvents)
    }

    @MainActor
    func testSenderPressAndReleaseAll() {
        let sink = RecordingInputSink()
        let sender = ScreenKeySender(sink: sink, hold: { _ in })
        sender.tap(.option)
        sender.tap(.option)
        sender.press(.tab)
        sender.releaseAll()
        XCTAssertEqual(sink.events, [down(.leftOption)] + KeyTranslator().stroke(.tab, modifiers: .leftOption) + [up(.leftOption)])
        XCTAssertEqual(sender.keys.state(of: .option), .off)
    }
}
#endif
