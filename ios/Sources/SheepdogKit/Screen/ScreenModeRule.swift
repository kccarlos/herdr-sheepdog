import RemoteDesktopCore

/// How a visit asks for the Mac's screen: High Performance where it works,
/// else Standard (dev design: Standard mode fallback).
public enum ScreenModeStart: Equatable, Sendable {
    /// `SessionOptions.mode = .automatic`: Standard only where the Mac or the path can't do High Performance.
    case highPerformanceFirst
    /// `SessionOptions.mode = .require(.standard)`.
    case standard
}

public enum ScreenModeRule {
    /// After a High Performance attempt failed on an address that reached the
    /// Mac: try Standard on the same address, with the same sign-in, at once?
    /// The vendored back end's own advice, except after "not encrypted",
    /// which never gets a weaker try.
    public static func fallsBack(after failure: ConnectionFailure) -> Bool {
        failure.recoveryActions.contains(.connectWithStandardMode)
            && failure != .modeUnavailable(mode: .highPerformance, reason: .notPermitted)
    }

    /// What the next attempt in this visit starts with; `ended` is why the
    /// last session ended (nil after a failed attempt). Once in Standard the
    /// visit stays there; a picture too lossy for High Performance moves to it.
    public static func next(after ended: DisconnectReason?, current: ScreenModeStart) -> ScreenModeStart {
        ended == .mediaStalled(.lossy) ? .standard : current
    }
}
