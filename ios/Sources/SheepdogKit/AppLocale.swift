import Foundation

/// The app's words are English. It also has Chinese tables (Siri's phrases),
/// so on a phone in Chinese `Locale.current` would put Chinese dates into
/// English sentences. A phone in any other language keeps what it had.
extension Locale {
    public static func app(_ locale: Locale = .current) -> Locale {
        locale.language.languageCode == .english ? locale : Locale(identifier: "en_US")
    }
}

extension Date {
    /// `formatted(date:time:)` in `Locale.app()`.
    public func appFormatted(date: Date.FormatStyle.DateStyle, time: Date.FormatStyle.TimeStyle) -> String {
        formatted(Date.FormatStyle(date: date, time: time).locale(.app()))
    }
}
