import Foundation

/// The swipe of a row (Later and Put away), from a finger's way alone. The card
/// under it is made of answer buttons, so this also says when a touch has moved:
/// from then on, and until it is over, it answers nothing.
public struct RowSwipe: Equatable, Sendable {
    /// The button behind the row, and the gap before it.
    public static let button = 88.0
    public static let gap = 8.0
    /// A touch that moved farther than this, in any direction, never answers.
    public static let slop = 10.0

    public enum End: Equatable, Sendable {
        case closed
        /// The button stands.
        case open
        /// Over half of the row: as if the button had been pressed.
        case through
    }

    private enum Way: Equatable, Sendable { case sideways, other }

    public private(set) var isOpen = false
    /// This touch has moved; also when it is back where it began.
    public private(set) var moved = false
    /// How far the row stands to the left of its place: 0 or less.
    public private(set) var offset = 0.0
    private var way: Way?

    public init() {}

    /// Twice as much sideways as down: everything else is the list's.
    public static func isSideways(x: Double, y: Double) -> Bool { abs(x) >= 2 * abs(y) }

    /// Whether the row takes a touch that went this way: to the left, or back when it stands open.
    public func takes(x: Double, y: Double) -> Bool { Self.isSideways(x: x, y: y) && (x < 0 || (isOpen && x > 0)) }

    /// The finger is this far from where it began.
    public mutating func drag(x: Double, y: Double) {
        if (x * x + y * y).squareRoot() > Self.slop { moved = true }
        guard moved else { return }
        // Decided once: a list that scrolls does not swipe a row as well.
        if way == nil { way = Self.isSideways(x: x, y: y) ? .sideways : .other }
        guard way == .sideways else { return }
        offset = min(0, x - (isOpen ? Self.button + Self.gap : 0))
    }

    /// Whether letting go now goes through.
    public func isThrough(width: Double) -> Bool { way == .sideways && width > 0 && -offset > width / 2 }

    /// The finger has left, or the list took the touch. `moved` stays until `rest()`:
    /// the button's own action can come after this.
    public mutating func end(width: Double) -> End {
        let through = isThrough(width: width)
        if way == .sideways { isOpen = !through && -offset > Self.button / 2 }
        offset = isOpen ? -(Self.button + Self.gap) : 0
        way = nil
        return through ? .through : isOpen ? .open : .closed
    }

    /// The touch is over for everybody: the next one may answer.
    public mutating func rest() { moved = false }

    public mutating func close() {
        isOpen = false
        offset = 0
        way = nil
    }
}

/// One touch on a button or a row: whether it has moved, until it is over for everybody.
public struct DragTouch: Equatable, Sendable {
    /// What the button under it asks before it does anything.
    public private(set) var moved = false
    private var isDown = false
    private var count = 0

    public init() {}

    /// The finger is farther than `RowSwipe.slop` from where it began.
    public mutating func drags() {
        isDown = true
        moved = true
        count += 1
    }

    /// The finger has left, or the touch was taken away. False for one that had not moved.
    public mutating func leaves() -> Bool {
        guard isDown else { return false }
        isDown = false
        count += 1
        return true
    }

    /// What to give `rest` after a while: a button's own action can come after the finger has left.
    public var mark: Int { count }

    /// The button is free again, unless something came after `mark`. True when it is.
    public mutating func rest(_ mark: Int) -> Bool {
        guard mark == count, !isDown else { return false }
        moved = false
        return true
    }
}

/// After a row has left a list or is back, another card stands under the finger. It is not
/// new, so it does not settle by itself (`Settling`): the whole list takes no answer meanwhile.
public struct SlideHold: Equatable, Sendable {
    private var newest = 0
    private var over = 0

    public init() {}

    public var holds: Bool { newest != over }

    /// A row moved. Give the number to `end` after `Settling.milliseconds`.
    public mutating func begin() -> Int {
        newest += 1
        return newest
    }

    /// Only the newest move's end counts.
    public mutating func end(_ move: Int) { if move == newest { over = move } }
}
