import Foundation

/// How fingers drive the Mac (board 15): Touch, the finger is the pointer;
/// Trackpad, the screen is a trackpad and the pointer moves by the finger's travel.
public enum ScreenInputMode: String, Sendable {
    case touch, trackpad
}

/// The input mode last used for a computer, on this device (decision 3):
/// `screen.inputMode.<id>` = "trackpad"; no key means Touch. No id (the debug
/// hook) reads Touch and saves nothing.
public struct ScreenInputModeRecord {
    private let defaults: UserDefaults

    public init(defaults: UserDefaults) { self.defaults = defaults }

    public func mode(for computerID: String?) -> ScreenInputMode {
        computerID.flatMap { ScreenInputMode(rawValue: defaults.string(forKey: key($0)) ?? "") } ?? .touch
    }

    public func set(_ mode: ScreenInputMode, for computerID: String?) {
        guard let computerID else { return }
        if mode == .trackpad { defaults.set(mode.rawValue, forKey: key(computerID)) } else { forget(computerID) }
    }

    public func forget(_ computerID: String) { defaults.removeObject(forKey: key(computerID)) }
    private func key(_ id: String) -> String { "screen.inputMode.\(id)" }
}
