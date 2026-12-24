import AppIntents

/// "Talk to Sheepdog" in Siri, Spotlight and Shortcuts, and so on the
/// Action Button (Settings ▸ Action Button ▸ Shortcut).
struct SheepdogShortcuts: AppShortcutsProvider {
    // Chinese phrases are in AppShortcuts.xcstrings: Siri reads each language
    // from its own lproj. Change the English phrases there too.
    static var appShortcuts: [AppShortcut] {
        AppShortcut(
            intent: TalkToSheepdogIntent(),
            phrases: [
                "Talk to \(.applicationName)",
                "Start \(.applicationName)",
                "Open \(.applicationName) and listen",
            ],
            shortTitle: "Talk to Sheepdog",
            systemImageName: "waveform"
        )
    }

    static let shortcutTileColor: ShortcutTileColor = .teal
}
