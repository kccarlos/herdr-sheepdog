import Foundation

/// How fingers drive the Mac (board 15): Touch, the finger is the pointer;
/// Trackpad, the screen is a trackpad and the pointer moves by the finger's travel.
public enum ScreenInputMode: String, Sendable {
    case touch, trackpad
}

/// How the picture sits on the screen: Fit keeps the Mac's display clear of
/// the notch, the Dynamic Island and the home indicator (black bands); Fill
/// sizes it to the whole screen. Both keep its shape: no stretch, no crop.
public enum ScreenFit: String, Sendable {
    case fit, fill

    /// The safe-area insets the display and the picture keep clear of.
    public func insets(_ safeArea: ScreenSizerDriver.PaneInsets) -> ScreenSizerDriver.PaneInsets {
        self == .fill ? .init() : safeArea
    }
}

/// The input mode last used for a computer, on this device (decision 3):
/// `screen.inputMode.<id>` = "trackpad"; no key means Touch. No id (the debug
/// hook) reads Touch and saves nothing. Fill is kept the same way:
/// `screen.fill.<id>` = "fill"; no key means Fit.
public struct ScreenInputModeRecord {
    private let defaults: UserDefaults

    public init(defaults: UserDefaults) { self.defaults = defaults }

    public func mode(for computerID: String?) -> ScreenInputMode {
        computerID.flatMap { ScreenInputMode(rawValue: defaults.string(forKey: key($0)) ?? "") } ?? .touch
    }

    public func set(_ mode: ScreenInputMode, for computerID: String?) {
        guard let computerID else { return }
        if mode == .trackpad { defaults.set(mode.rawValue, forKey: key(computerID)) } else { defaults.removeObject(forKey: key(computerID)) }
    }

    public func fit(for computerID: String?) -> ScreenFit {
        computerID.flatMap { ScreenFit(rawValue: defaults.string(forKey: fitKey($0)) ?? "") } ?? .fit
    }

    public func set(_ fit: ScreenFit, for computerID: String?) {
        guard let computerID else { return }
        if fit == .fill { defaults.set(fit.rawValue, forKey: fitKey(computerID)) } else { defaults.removeObject(forKey: fitKey(computerID)) }
    }

    /// Removing the computer: both choices go.
    public func forget(_ computerID: String) {
        defaults.removeObject(forKey: key(computerID))
        defaults.removeObject(forKey: fitKey(computerID))
    }

    private func key(_ id: String) -> String { "screen.inputMode.\(id)" }
    private func fitKey(_ id: String) -> String { "screen.fill.\(id)" }
}
