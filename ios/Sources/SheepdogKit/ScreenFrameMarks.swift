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
/// ignored. `Interval` is the signpost state, or anything a test records.
public final class ScreenFrameMarks<Interval>: @unchecked Sendable {
    /// The names ios/scripts/screen_metrics.py reads.
    public enum Name: String, Sendable {
        case frameDecodeToPresent = "FrameDecodeToPresent"
        case touchToFrame = "TouchToFrame"
    }

    private let begin: @Sendable (Name) -> Interval
    private let end: @Sendable (Name, Interval) -> Void
    private let lock = NSLock()
    private var lastSubmitted: UInt64 = 0
    private var frame: (serial: UInt64, interval: Interval)?
    private var touch: (after: UInt64, interval: Interval)?

    public init(begin: @escaping @Sendable (Name) -> Interval, end: @escaping @Sendable (Name, Interval) -> Void) {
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
                end(.frameDecodeToPresent, open.interval)
                frame = nil
            }
            if let open = touch, serial > open.after {
                end(.touchToFrame, open.interval)
                touch = nil
            }
        }
    }
}
