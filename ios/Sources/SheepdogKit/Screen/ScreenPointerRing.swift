import Foundation

/// When Trackpad mode's white ring shows (option A of 12-16): the Mac's own
/// cursor marks the pointer, so the ring shows only while the Mac hides its
/// cursor (when you type, for example) and while you move the pointer, until
/// it has been still for `linger` seconds. Times are in seconds on one clock.
public struct ScreenPointerRing: Equatable, Sendable {
    public static let linger = 1.5
    public var cursorHidden = false
    private var lastMove: Double?

    public init() {}

    /// You moved the pointer (or switched to Trackpad, to find it).
    public mutating func moved(at time: Double) { lastMove = time }

    public func shows(at time: Double) -> Bool {
        cursorHidden || lastMove.map { time - $0 < Self.linger } ?? false
    }

    /// When the ring goes by itself, if it shows now and nothing else happens; nil when it stays or is gone.
    public func hidesAt(after time: Double) -> Double? {
        guard !cursorHidden, let lastMove, time - lastMove < Self.linger else { return nil }
        return lastMove + Self.linger
    }
}
