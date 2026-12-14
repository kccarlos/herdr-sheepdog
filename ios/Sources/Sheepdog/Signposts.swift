import os
import RemoteDesktopRender
import SheepdogKit

/// os_signpost intervals for measuring a screen-sharing session in Instruments.
/// ios/scripts/screen_metrics.py reads them by these exact names (its test
/// checks this file), and ios/docs/dev/screen-measurement.md says where the
/// session code begins and ends each one.
enum Signposts {
    static let subsystem = "com.github.kccarlos.herdr-sheepdog-ios.screen"
    /// A video frame from handing it to the decoder until it is on screen.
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
}

extension Signposts {
    /// The session's two intervals as signposts, begun and ended by
    /// ScreenFrameMarks. The touch input calls `inputSent()` on the result.
    static func marks() -> ScreenFrameMarks<OSSignpostIntervalState> {
        ScreenFrameMarks(begin: { begin(name($0)) }, end: { end(name($0), $1) })
    }

    /// Feeds `renderer`'s submitted and presented frames (the vendored
    /// present hook) into `marks`.
    static func observe(_ renderer: DisplayRenderer, into marks: ScreenFrameMarks<OSSignpostIntervalState>) {
        renderer.setFrameObserver { event in
            switch event {
            case let .submitted(serial): marks.submitted(serial: serial)
            case let .presented(serial, time): marks.presented(serial: serial, at: time)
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
