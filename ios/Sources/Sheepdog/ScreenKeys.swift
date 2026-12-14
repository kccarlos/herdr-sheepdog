import Foundation
import RemoteDesktopCore
import RemoteDesktopInteraction

struct ScreenKeys {
    struct BarKey { let key: KeyCode; let label: String; let accessibility: String }
    static let barModifiers: [ModifierLatch.Modifier] = []
    static let barKeys: [BarKey] = []
    static let quickShortcutIDs: [String] = []
    static var quickShortcuts: [Shortcut] { [] }
    private(set) var latch = ModifierLatch()
    var isEmpty: Bool { latch.isEmpty }
    func state(of modifier: ModifierLatch.Modifier) -> ModifierLatch.State { .off }
    func accessibilityLabel(for modifier: ModifierLatch.Modifier) -> String { "" }
    @discardableResult mutating func tap(_ modifier: ModifierLatch.Modifier) -> [InputEvent] { [] }
    mutating func stroke(_ key: KeyCode) -> [InputEvent] { [] }
    mutating func insert(_ text: String) -> [InputEvent] { [] }
    mutating func deleteBackward() -> [InputEvent] { [] }
    mutating func releaseAll() -> [InputEvent] { [] }
    mutating func shortcut(_ shortcut: Shortcut) -> (press: [InputEvent], release: [InputEvent]) { ([], []) }
}

@MainActor @Observable
final class ScreenKeySender {
    private(set) var keys = ScreenKeys()
    init(sink: any InputSink, hold: @escaping (Duration) async -> Void) {}
    func tap(_ modifier: ModifierLatch.Modifier) {}
    func press(_ key: KeyCode) {}
    func releaseAll() {}
    func send(_ shortcut: Shortcut) async {}
}

final class RecordingInputSink: InputSink, @unchecked Sendable {
    var events: [InputEvent] { [] }
    func send(_ event: InputEvent) {}
}
