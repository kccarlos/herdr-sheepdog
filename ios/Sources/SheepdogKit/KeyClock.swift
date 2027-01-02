import Foundation

/// When a key of the bar counts. A question, a menu or an unknown state can come while a finger is on
/// its way: from that moment no key that was meant for the terminal may answer it. All but esc are
/// dead until the bar for it was drawn and has stood for `settle`.
///
/// Times are milliseconds on one clock that never goes back (`ProcessInfo.systemUptime`, as a touch
/// has them). A press counts by when it came down. `web/voice/keys.js` has the same rules.
public struct KeyClock: Equatable, Sendable {
    public static let settle = Settling.milliseconds
    /// So long a state lasts before the bar follows it.
    public static let lasts = 500
    /// A second esc after Stop must not become Rewind.
    public static let rewind = 1000

    private static let ever = Int.min / 2

    /// What the agent waits for now (`AgentKeys.ask`).
    public private(set) var ask: String?
    /// The front keys on the bar; nil while there is no bar.
    private var shown: [BarKey]?
    /// Those for the state now, and since when.
    private var wanted: [BarKey] = []
    private var since = KeyClock.ever
    private var finger = false
    /// What stands on the bar: another number, something new to draw.
    public private(set) var picture = 0
    /// Nil: not drawn yet.
    private var drawnAt: Int? = KeyClock.ever
    private var endedAt = KeyClock.ever
    private var escAt = KeyClock.ever

    public init() {}

    public var front: [BarKey] { shown ?? [] }

    private mutating func change(_ front: [BarKey]) {
        shown = front
        picture += 1
        drawnAt = nil
    }

    private func stood(_ at: Int) -> Bool { drawnAt.map { at - $0 >= Self.settle } ?? false }

    /// The agent as it is now. True: a question came, or another one.
    public mutating func learns(ask asked: String?, front: [BarKey], at now: Int) -> Bool {
        let came = asked != nil && asked != ask
        if asked == nil, ask != nil { endedAt = now }
        ask = asked
        if front != wanted { since = now }
        wanted = front
        if came || (asked != nil && shown == nil) {
            change(front)
        } else if shown == nil {
            shown = front // the window has just opened: nothing stood there before
        }
        return came
    }

    /// The bar follows a state that has lasted, and never under a finger. True: it changed.
    public mutating func turns(at now: Int) -> Bool {
        guard ask == nil, !finger, let shown, wanted != shown, now - since >= Self.lasts else { return false }
        change(wanted)
        return true
    }

    /// When to call `turns` or to look at `types` again; nil: nothing waits for time alone.
    public func next(after now: Int) -> Int? {
        if ask != nil { return drawnAt.map { $0 + Self.settle }.flatMap { $0 > now ? $0 : nil } }
        guard !finger, let shown, wanted != shown else { return nil }
        return max(now, since + Self.lasts)
    }

    public mutating func touches(_ down: Bool) { finger = down }

    public mutating func drawn(_ which: Int, at now: Int) {
        if which == picture, drawnAt == nil { drawnAt = now }
    }

    /// The bar left the screen.
    public mutating func gone() {
        shown = nil
        finger = false
        drawnAt = Self.ever
    }

    public mutating func escWent(at now: Int) { escAt = now }

    /// For what is typed, and for the keys that stand still.
    public func types(at: Int) -> Bool { ask == nil ? at >= endedAt : stood(at) }

    public func takes(_ key: BarKey, at: Int) -> Bool {
        if ask != nil, key.isEsc { return true }
        guard at >= endedAt, stood(at) else { return false }
        return key != .front(.rewind) || at - escAt >= Self.rewind
    }
}

/// A held key: after 400 ms, then each 45 ms, 10 s at most. What could not go yet is left out, so no
/// late keys pile up.
public struct KeyRepeat: Equatable, Sendable {
    public static let first = 400, each = 45, longest = 10_000

    public let began: Int
    public private(set) var due: Int

    public init(at now: Int) {
        began = now
        due = now + Self.first
    }

    public enum Beat: Equatable, Sendable { case wait, press, end }

    /// `free`: the last one has left.
    public mutating func beat(at now: Int, free: Bool) -> Beat {
        guard now - began < Self.longest else { return .end }
        guard now >= due else { return .wait }
        due = now + Self.each
        return free ? .press : .wait
    }
}
