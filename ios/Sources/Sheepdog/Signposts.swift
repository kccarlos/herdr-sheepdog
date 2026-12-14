import os
import QuartzCore
import RemoteDesktopRender
import SheepdogKit

/// os_signpost intervals for measuring a screen-sharing session in Instruments.
/// ios/scripts/screen_metrics.py reads them by these exact names (its test
/// checks this file), and ios/docs/dev/screen-measurement.md says where the
/// session code begins and ends each one.
enum Signposts {
    static let subsystem = "com.github.kccarlos.herdr-sheepdog-ios.screen"
    /// A video frame from leaving the renderer's mailbox (after decode) until it is on screen.
    static let frameDecodeToPresent: StaticString = "FrameDecodeToPresent"
    /// A touch until the first frame that changed after it (touch to photon).
    static let touchToFrame: StaticString = "TouchToFrame"

    private static let signposter = OSSignposter(subsystem: subsystem, category: "ScreenMeasure")

    /// Starts an interval; hand the state to `end` wherever it finishes.
    static func begin(_ name: StaticString) -> OSSignpostIntervalState {
        signposter.beginInterval(name, id: signposter.makeSignpostID())
    }

    static func end(_ name: StaticString, _ state: OSSignpostIntervalState) {
        signposter.endInterval(name, state)
    }

    /// Ends an interval that really finished at `presented` (CACurrentMediaTime's
    /// clock), earlier than now. The message carries both times, and
    /// screen_metrics.py takes the difference off the interval.
    static func end(_ name: StaticString, _ state: OSSignpostIntervalState, presented: Double) {
        let now = CACurrentMediaTime()
        signposter.endInterval(name, state, "presented \(presented, format: .fixed(precision: 6), privacy: .public) now \(now, format: .fixed(precision: 6), privacy: .public)")
    }

    /// Ends an interval nothing will answer; screen_metrics.py leaves it out.
    static func drop(_ name: StaticString, _ state: OSSignpostIntervalState) {
        signposter.endInterval(name, state, "dropped")
    }
}

extension Signposts {
    /// The session's two intervals as signposts, begun and ended by
    /// ScreenFrameMarks. The touch input calls `inputSent()` on the result.
    static func marks() -> ScreenFrameMarks<OSSignpostIntervalState> {
        ScreenFrameMarks(begin: { begin(name($0)) }, end: { kind, state, outcome in
            switch outcome {
            case let .presented(at: time): end(name(kind), state, presented: time)
            case .dropped: drop(name(kind), state)
            }
        })
    }

    /// Feeds `renderer`'s frame events (the vendored present hook) into
    /// `marks`; suspending drawing drops the open intervals. Serials are
    /// per renderer, so give each renderer its own `marks()`.
    static func observe(_ renderer: DisplayRenderer, into marks: ScreenFrameMarks<OSSignpostIntervalState>) {
        renderer.setFrameObserver { event in
            switch event {
            case let .submitted(serial): marks.submitted(serial: serial)
            case let .presented(serial, time): marks.presented(serial: serial, at: time)
            case .suspended: marks.reset()
            }
        }
    }

    private static func name(_ name: ScreenFrameMarks<OSSignpostIntervalState>.Name) -> StaticString {
        switch name {
        case .frameDecodeToPresent: frameDecodeToPresent
        case .touchToFrame: touchToFrame
        }
    }
}
