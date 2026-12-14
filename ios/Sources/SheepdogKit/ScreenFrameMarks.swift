import Foundation

/// Where the screen session's two measurement intervals begin and end
/// (ios/docs/dev/screen-measurement.md), fed by the renderer's frame events:
///
/// - FrameDecodeToPresent: a frame leaves the mailbox (`submitted`) until a
///   draw of it, or of a newer frame that replaced it, is on screen.
/// - TouchToFrame: an input event goes to the Mac (`inputSent`) until the
///   first present of a frame that arrived after it. A redraw of an older
///   frame (the local pointer moving) does not count.
///
/// At most one interval of each kind is open; events while one is open are
/// ignored. An interval ends with the time its frame reached the screen, which
/// is earlier than the call that reports it, or is dropped by `reset()`.
/// `Interval` is the signpost state, or anything a test records.
///
/// Serials are per renderer: use one marks object per renderer.
public final class ScreenFrameMarks<Interval: Sendable>: @unchecked Sendable {
    /// The names ios/scripts/screen_metrics.py reads.
    public enum Name: String, Sendable {
        case frameDecodeToPresent = "FrameDecodeToPresent"
        case touchToFrame = "TouchToFrame"
    }

    /// How an interval ended.
    public enum Outcome: Equatable, Sendable {
        /// Its frame reached the screen at this time (`CACurrentMediaTime`'s clock).
        case presented(at: Double)
        /// No present will answer it (drawing was suspended); leave it out.
        case dropped
    }

    private let begin: @Sendable (Name) -> Interval
    private let end: @Sendable (Name, Interval, Outcome) -> Void
    // Guards everything below; `begin` and `end` run under it.
    private let lock = NSLock()
    private var lastSubmitted: UInt64 = 0
    private var frame: (serial: UInt64, interval: Interval)?
    private var touch: (after: UInt64, interval: Interval)?

    public init(
        begin: @escaping @Sendable (Name) -> Interval,
        end: @escaping @Sendable (Name, Interval, Outcome) -> Void
    ) {
        self.begin = begin
        self.end = end
    }

    /// The renderer took frame `serial` from the mailbox.
    public func submitted(serial: UInt64) {
        lock.withLock {
            lastSubmitted = serial
            if frame == nil { frame = (serial, begin(.frameDecodeToPresent)) }
        }
    }

    /// An input event went to the Mac.
    public func inputSent() {
        lock.withLock {
            if touch == nil { touch = (lastSubmitted, begin(.touchToFrame)) }
        }
    }

    /// A draw of frame `serial` reached the screen at `time` (0: it never did).
    public func presented(serial: UInt64, at time: Double) {
        guard time > 0 else { return }
        lock.withLock {
            if let open = frame, serial >= open.serial {
                end(.frameDecodeToPresent, open.interval, .presented(at: time))
                frame = nil
            }
            if let open = touch, serial > open.after {
                end(.touchToFrame, open.interval, .presented(at: time))
                touch = nil
            }
        }
    }

    /// Drops the open intervals: drawing stopped, so no present will answer
    /// them, and one left open would end at whatever frame comes after the
    /// pause.
    public func reset() {
        lock.withLock {
            if let open = frame { end(.frameDecodeToPresent, open.interval, .dropped) }
            if let open = touch { end(.touchToFrame, open.interval, .dropped) }
            frame = nil
            touch = nil
        }
    }
}
