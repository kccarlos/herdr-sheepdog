import RemoteDesktopCore

/// How a visit asks for the Mac's screen: High Performance where it works,
/// else Standard (dev design: Standard mode fallback).
public enum ScreenModeStart: Equatable, Sendable {
    /// `SessionOptions.mode = .automatic`: Standard only where the Mac or the path can't do High Performance.
    case highPerformanceFirst
    /// `SessionOptions.mode = .require(.standard)`.
    case standard
}
