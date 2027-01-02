import ActivityKit
import AppIntents
import SheepdogKit
import SwiftUI
import WidgetKit

/// The voice session on the lock screen: what the voice is doing, the
/// current computer (only with several), up to three agents waiting for an
/// answer with their questions (tap one to open its window), how many are
/// working and done, and Mute / End. The data and every word come from
/// SheepdogKit's `LiveActivityContent`; this file only draws them. The
/// Dynamic Island keeps a plain, system-style layout.
struct VoiceSessionLiveActivity: Widget {
    var body: some WidgetConfiguration {
        ActivityConfiguration(for: VoiceSessionAttributes.self) { context in
            VoiceSessionLockScreenView(state: context.state.openedWithStoredKey(), voiceName: context.attributes.voiceName, isStale: context.isStale)
                .activityBackgroundTint(ActivityPalette.card)
                .activitySystemActionForegroundColor(ActivityPalette.ink)
        } dynamicIsland: { context in
            let state = context.state.openedWithStoredKey()
            let isStale = context.isStale
            let look = PhaseLook(state, isStale: isStale)
            let waitingCount = state.islandWaitingCount(isStale: isStale)
            let call = isStale ? nil : state.call
            return DynamicIsland {
                DynamicIslandExpandedRegion(.leading) {
                    if let call {
                        CallActivitySquare(call: call, size: 44, onBlack: true)
                    } else {
                        Image(systemName: look.symbol)
                            .font(.title2)
                            .foregroundStyle(look.tint)
                            .opacity(isStale ? 0.65 : 1)
                            .accessibilityHidden(true)
                    }
                }
                DynamicIslandExpandedRegion(.trailing) {
                    if waitingCount > 0 {
                        Label("\(waitingCount)", systemImage: "person.fill.questionmark")
                            .font(.headline.monospacedDigit())
                            .foregroundStyle(ActivityPalette.waiting)
                            .accessibilityHidden(true)
                    }
                }
                DynamicIslandExpandedRegion(.center) {
                    if let call {
                        CallIslandTitle(call: call)
                    } else {
                        Text(state.islandCenterTitle(isStale: isStale))
                            .font(.headline)
                            .lineLimit(1)
                            .accessibilityLabel(isStale ? state.staleLabel : state.accessibilityLabel(voiceName: context.attributes.voiceName))
                    }
                }
                DynamicIslandExpandedRegion(.bottom) {
                    if let call {
                        CallIslandButtons(call: call)
                    } else if !state.waitingOnly {
                        SessionButtons(state: state, isStale: isStale)
                    }
                }
            } compactLeading: {
                if let call {
                    CallActivitySquare(call: call, size: 24, onBlack: true)
                        .accessibilityHidden(false)
                        .accessibilityLabel(call.accessibilityLabel)
                } else {
                    Image(systemName: look.symbol)
                        .foregroundStyle(look.tint)
                        .opacity(isStale ? 0.65 : 1)
                        .accessibilityLabel(state.compactAccessibilityLabel(isStale: isStale))
                }
            } compactTrailing: {
                if let call {
                    CallIslandTrailing(call: call)
                } else {
                    Text(waitingCount > 0 ? "\(waitingCount)" : "")
                        .font(.caption.weight(.bold).monospacedDigit())
                        .foregroundStyle(ActivityPalette.waiting)
                        .accessibilityHidden(true)
                }
            } minimal: {
                if let call {
                    CallActivitySquare(call: call, size: 22, onBlack: true)
                        .accessibilityHidden(false)
                        .accessibilityLabel(call.accessibilityLabel)
                } else {
                    Image(systemName: waitingCount > 0 ? "person.fill.questionmark" : look.symbol)
                        .foregroundStyle(waitingCount > 0 ? ActivityPalette.waiting : look.tint)
                        .opacity(isStale ? 0.65 : 1)
                        .accessibilityLabel(state.compactAccessibilityLabel(isStale: isStale))
                }
            }
            .keylineTint(look.tint)
        }
    }
}

/// The lock-screen banner. The lock screen gives a Live Activity about
/// 160 pt of height, so the rows shrink to two at the largest standard
/// text sizes and to one at the accessibility sizes; the last slot then
/// says how many more agents are waiting.
struct VoiceSessionLockScreenView: View {
    let state: LiveActivityContent
    let voiceName: String
    let isStale: Bool

    @Environment(\.dynamicTypeSize) private var typeSize

    /// How many lines the waiting agents get at this text size.
    private var slots: Int {
        if typeSize.isAccessibilitySize { return 1 }
        return typeSize >= .xxLarge ? 2 : LiveActivityContent.maxRows
    }

    var body: some View {
        let visible = state.visibleRows(slots: slots)
        VStack(alignment: .leading, spacing: 8) {
            if let call = state.call, !isStale {
                CallActivityHeader(call: call)
            } else {
                header
            }
            if !visible.rows.isEmpty || visible.more > 0 {
                Rectangle()
                    .fill(ActivityPalette.line)
                    .frame(height: 1)
                    .accessibilityHidden(true)
                VStack(alignment: .leading, spacing: 6) {
                    ForEach(visible.rows) { WaitingRow(row: $0) }
                    if visible.more > 0 {
                        MoreWaitingLine(text: LiveActivityContent.moreText(visible.more, afterRows: !visible.rows.isEmpty))
                    }
                }
                .opacity(isStale ? 0.5 : 1)
            }
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 12)
        // The card is drawn here too: iOS colours the banner's own background
        // for another appearance than the words at first, and gold while it
        // is new.
        .background(ActivityPalette.card)
        // Past AX2 the header's words would push the buttons off; the
        // headline and rows stay one line each and truncate instead.
        .dynamicTypeSize(...DynamicTypeSize.accessibility2)
    }

    var orbLook: PhaseLook {
        PhaseLook(state, isStale: isStale)
    }

    private var header: some View {
        HStack(spacing: 12) {
            PhaseOrb(look: orbLook, size: 40)
                .opacity(isStale ? 0.5 : 1)
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 1) {
                Text(isStale ? state.staleHeadline : state.title)
                    .font(.headline)
                    .foregroundStyle(ActivityPalette.ink)
                Text(isStale ? LiveActivityContent.staleSubtitle(voiceName: voiceName) : state.subtitle(voiceName: voiceName))
                    .font(.footnote)
                    .foregroundStyle(ActivityPalette.muted)
            }
            .lineLimit(1)
            .frame(maxWidth: .infinity, alignment: .leading)
            .accessibilityElement(children: .ignore)
            .accessibilityLabel(isStale ? state.staleLabel : state.accessibilityLabel(voiceName: voiceName))
            // Without a voice session there is nothing to mute or end.
            if !state.waitingOnly { SessionButtons(state: state, isStale: isStale) }
        }
    }
}

/// One waiting agent: amber dot, name, the other computer's name when it
/// is not the current one, and the question. Opens the agent's window.
struct WaitingRow: View {
    let row: LiveActivityContent.Row

    var body: some View {
        Link(destination: row.url) {
            HStack(spacing: 8) {
                Circle()
                    .fill(ActivityPalette.waiting)
                    .frame(width: 7, height: 7)
                Text(row.agent)
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(ActivityPalette.ink)
                    .layoutPriority(2)
                if let computer = row.computer {
                    Text(computer)
                        .font(.caption)
                        .foregroundStyle(ActivityPalette.muted)
                        .padding(.horizontal, 6)
                        .padding(.vertical, 1)
                        .background(ActivityPalette.chip, in: RoundedRectangle(cornerRadius: 6, style: .continuous))
                        .layoutPriority(1)
                }
                Text(row.question)
                    .font(.subheadline)
                    .foregroundStyle(ActivityPalette.muted)
            }
            .lineLimit(1)
            .frame(maxWidth: .infinity, alignment: .leading)
            .contentShape(Rectangle())
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(row.accessibilityLabel)
        .accessibilityHint("Opens the agent's window")
        .accessibilityAddTraits(.isLink)
    }
}

/// "3 more waiting": what did not fit.
struct MoreWaitingLine: View {
    let text: String

    var body: some View {
        HStack(spacing: 8) {
            Circle()
                .strokeBorder(ActivityPalette.waiting, lineWidth: 1.5)
                .frame(width: 7, height: 7)
                .accessibilityHidden(true)
            Text(text)
                .font(.subheadline)
                .foregroundStyle(ActivityPalette.muted)
                .lineLimit(1)
        }
    }
}

/// Mute / Unmute (or, in hold-to-talk, tap-to-talk / send) and End, run in
/// the app's process (`LiveActivityIntent`). 44 pt targets.
struct SessionButtons: View {
    let state: LiveActivityContent
    var isStale = false

    var showsLiveControl: Bool { !isStale }
    private var muted: Bool { state.muted }

    var body: some View {
        HStack(spacing: 8) {
            if showsLiveControl {
                if state.holdToTalk {
                    talkButton
                } else {
                    muteButton
                }
            }

            Button(intent: EndVoiceSessionIntent()) {
                Image(systemName: "xmark")
                    .font(.system(size: 15, weight: .bold))
                    .frame(width: 44, height: 44)
                    .foregroundStyle(ActivityPalette.ink)
                    .background(Circle().fill(ActivityPalette.button))
            }
            .buttonStyle(.plain)
            .accessibilityLabel("End session")
            .accessibilityHint("Ends the voice session. Your agents keep working.")
        }
        .opacity(isStale ? 0.65 : 1)
    }
}

extension SessionButtons {
    @ViewBuilder fileprivate var muteButton: some View {
        Button(intent: SetVoiceMuteIntent(muted: !muted)) {
            Image(systemName: muted ? "mic.slash.fill" : "mic.fill")
                .font(.system(size: 17, weight: .semibold))
                .frame(width: 44, height: 44)
                .foregroundStyle(muted ? Color.white : ActivityPalette.ink)
                .background(Circle().fill(muted ? ActivityPalette.danger : ActivityPalette.button))
        }
        .buttonStyle(.plain)
        .accessibilityLabel(muted ? "Unmute" : "Mute")
        .accessibilityHint(muted ? "Turns the microphone back on" : "Turns the microphone off; Sheepdog can still talk")
    }

    /// Tap to open the mic gate, tap again to send.
    @ViewBuilder fileprivate var talkButton: some View {
        Button(intent: ToggleTalkIntent()) {
            Image(systemName: state.talking ? "arrow.up" : "mic.fill")
                .font(.system(size: 17, weight: .semibold))
                .frame(width: 44, height: 44)
                .foregroundStyle(state.talking ? ActivityPalette.onAccent : ActivityPalette.ink)
                .background(Circle().fill(state.talking ? ActivityPalette.accent : ActivityPalette.button))
        }
        .buttonStyle(.plain)
        .accessibilityLabel(state.talking ? "Send" : "Talk")
        .accessibilityHint(state.talking ? "Sends what you said" : "Starts talking. Tap again to send.")
    }
}

/// The voice's orb: a filled circle in the phase's colour with a cream
/// ring, as on the app's capsule.
struct PhaseOrb: View {
    let look: PhaseLook
    let size: CGFloat

    var body: some View {
        Image(systemName: look.symbol)
            .font(.system(size: size * 0.45, weight: .semibold))
            .foregroundStyle(look.glyph)
            .frame(width: size, height: size)
            .background(Circle().fill(look.tint))
            .padding(2.5)
            .background(Circle().fill(ActivityPalette.ring))
    }
}

/// The symbol and colours for each phase.
struct PhaseLook {
    let symbol: String
    let tint: Color
    let glyph: Color

    init(_ state: LiveActivityContent, isStale: Bool = false) {
        if isStale {
            symbol = "questionmark.circle"
            tint = ActivityPalette.idle
            glyph = .white
            return
        }
        switch state.phase {
        case .listening:
            symbol = "waveform"; tint = ActivityPalette.accent; glyph = ActivityPalette.onAccent
        case .speaking:
            symbol = "waveform"; tint = ActivityPalette.working; glyph = .white
        case .thinking:
            symbol = "ellipsis"; tint = ActivityPalette.thinking; glyph = .white
        case .muted:
            symbol = "waveform"; tint = ActivityPalette.idle; glyph = .white
        case .connecting, .reconnecting:
            symbol = "arrow.triangle.2.circlepath"; tint = ActivityPalette.idle; glyph = .white
        case .away where state.isWaitingBanner:
            symbol = "person.fill.questionmark"; tint = ActivityPalette.waiting; glyph = ActivityPalette.onAccent
        case .locked, .paused, .away:
            symbol = "pause.fill"; tint = ActivityPalette.idle; glyph = .white
        case .noMicrophone, .voiceOff:
            symbol = "mic.slash"; tint = ActivityPalette.idle; glyph = .white
        }
    }
}

/// The app's palette (its asset catalog, which the widget does not ship),
/// in code: a light and a dark value each.
enum ActivityPalette {
    static let card = dynamic(0xFAF8F3, 0x1F2126)
    static let ink = dynamic(0x1F1F22, 0xF5F2EA)
    static let muted = dynamic(0x6B6E75, 0xA3A7AF)
    static let line = dynamic(0xE4E0D7, 0x2E3138)
    static let button = dynamic(0xECE8DF, 0x2E3138)
    static let chip = dynamic(0xECE8DF, 0x2E3138)
    static let ring = dynamic(0xF5F2EA, 0x2E3138)
    static let accent = dynamic(0xD98718, 0xF39C1F)
    static let onAccent = Color(red: 0x1F / 255, green: 0x1F / 255, blue: 0x22 / 255)
    static let waiting = dynamic(0xD99417, 0xF0A92A)
    static let working = dynamic(0x1F5F9E, 0x3D7BC4)
    static let thinking = dynamic(0x6A46B0, 0x8566C9)
    static let idle = dynamic(0x5C6370, 0x5C6370)
    static let danger = dynamic(0xB42318, 0xD9473A)

    private static func dynamic(_ light: UInt32, _ dark: UInt32) -> Color {
        Color(uiColor: UIColor { $0.userInterfaceStyle == .dark ? rgb(dark) : rgb(light) })
    }

    private static func rgb(_ hex: UInt32) -> UIColor {
        UIColor(red: CGFloat((hex >> 16) & 0xFF) / 255, green: CGFloat((hex >> 8) & 0xFF) / 255, blue: CGFloat(hex & 0xFF) / 255, alpha: 1)
    }
}

extension LiveActivityContent {
    /// A pushed update's rows, opened with the copy of the push content key
    /// in the App Group's container: iOS keeps the keychain from the banner.
    func openedWithStoredKey() -> LiveActivityContent {
        guard sealed != nil else { return self }
        // One key per paired computer: the sender's opens the rows.
        for key in PushContentKeyStore().copiedKeys() {
            let out = opened(key: key)
            if out.sealed == nil { return out }
        }
        return self
    }
}
