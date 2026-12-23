import Foundation

/// The app's words are English. It also has Chinese tables (Siri's phrases),
/// so on a phone in Chinese `Locale.current` would put Chinese dates into
/// English sentences. Only the language becomes English: the phone keeps its
/// region and its 12 or 24 hour clock.
extension Locale {
    public static func app(_ locale: Locale = .current) -> Locale {
        guard locale.language.languageCode != .english else { return locale }
        var english = Locale.Components(languageCode: .english, languageRegion: locale.region)
        english.hourCycle = locale.hourCycle
        return Locale(components: english)
    }
}

extension Date {
    /// `formatted(date:time:)` in `Locale.app()`.
    public func appFormatted(date: Date.FormatStyle.DateStyle, time: Date.FormatStyle.TimeStyle) -> String {
        formatted(Date.FormatStyle(date: date, time: time).locale(.app()))
    }
}
