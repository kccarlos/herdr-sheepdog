import AppIntents

/// "Talk to Sheepdog" in Siri, Spotlight and Shortcuts, and so on the
/// Action Button (Settings ▸ Action Button ▸ Shortcut).
struct SheepdogShortcuts: AppShortcutsProvider {
    static var appShortcuts: [AppShortcut] {
        AppShortcut(
            intent: TalkToSheepdogIntent(),
            phrases: [
                "Talk to \(.applicationName)",
                "Start \(.applicationName)",
                "Open \(.applicationName) and listen",
                // Chinese, here and not in a zh catalog: a zh localization
                // turns the whole app's dates and system words Chinese.
                "跟 \(.applicationName) 说话",
                "打开 \(.applicationName) 语音",
                "跟 \(.applicationName) 聊聊",
                "让 \(.applicationName) 听我说",
                "跟 \(.applicationName) 說話",
                "開啟 \(.applicationName) 語音",
                "讓 \(.applicationName) 聽我說",
            ],
            shortTitle: "Talk to Sheepdog",
            systemImageName: "waveform"
        )
    }

    static let shortcutTileColor: ShortcutTileColor = .teal
}
