import AppIntents
import SheepdogKit
import SwiftUI

// The Live Activity while a voice call is on: who the person talks to, in the
// place of Sheepdog's orb. No ring, since a banner cannot follow a voice, and
// no Unmute: only the app opens the microphone again.

/// The agent's square with its letter, as in the app.
struct CallActivitySquare: View {
    let call: LiveActivityContent.Call
    let size: CGFloat
    /// On the island, which is always black.
    var onBlack = false

    private var fill: Color {
        if call.micOff { return onBlack ? Color(red: 0.64, green: 0.655, blue: 0.686) : ActivityPalette.idle }
        return onBlack ? Color(red: 0.96, green: 0.95, blue: 0.918) : ActivityPalette.ink
    }

    private var ink: Color {
        if onBlack { return ActivityPalette.onAccent }
        return call.micOff ? .white : ActivityPalette.card
    }

    var body: some View {
        Text(call.letter)
            .font(.system(size: size * 0.5, weight: .semibold, design: .rounded))
            .foregroundStyle(ink)
            .lineLimit(1)
            .frame(width: size, height: size)
            .background(RoundedRectangle(cornerRadius: size * 0.3, style: .continuous).fill(fill))
            .accessibilityHidden(true)
    }
}

/// The running time, drawn by the system: no update is sent for it.
struct CallActivityTime: View {
    let since: Date

    var body: some View {
        Text(timerInterval: since ... since.addingTimeInterval(8 * 3600), countsDown: false)
            .monospacedDigit()
    }
}

/// The lock-screen banner's head in a call.
struct CallActivityHeader: View {
    let call: LiveActivityContent.Call

    var body: some View {
        HStack(spacing: 10) {
            CallActivitySquare(call: call, size: 40)
            VStack(alignment: .leading, spacing: 1) {
                if call.micOff {
                    Text(call.pausedLine)
                        .font(.headline)
                        .foregroundStyle(ActivityPalette.ink)
                        .lineLimit(2)
                        .minimumScaleFactor(0.8)
                    Text(LiveActivityContent.Call.pausedHint)
                        .font(.footnote)
                        .foregroundStyle(ActivityPalette.muted)
                        .lineLimit(1)
                } else {
                    Text(call.name)
                        .font(.headline)
                        .foregroundStyle(ActivityPalette.ink)
                        .lineLimit(1)
                    (Text("On a call · ") + Text(timerInterval: call.since ... call.since.addingTimeInterval(8 * 3600), countsDown: false))
                        .font(.footnote.monospacedDigit())
                        .foregroundStyle(ActivityPalette.muted)
                        .lineLimit(1)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .accessibilityElement(children: .ignore)
            .accessibilityLabel(call.accessibilityLabel)
            if !call.micOff { CallActivityMute() }
            CallActivityBack(title: "Back", fill: ActivityPalette.ink, ink: ActivityPalette.card)
                .fixedSize()
        }
    }
}

struct CallActivityMute: View {
    /// The island has room for the word.
    var title: String?

    var body: some View {
        Button(intent: SetVoiceMuteIntent(muted: true)) {
            HStack(spacing: 7) {
                Image(systemName: "mic.fill").font(.system(size: 17, weight: .semibold))
                if let title { Text(title).font(.body.weight(.medium)) }
            }
            .padding(.horizontal, title == nil ? 0 : 16)
            .frame(minWidth: 44, minHeight: 44)
            .foregroundStyle(title == nil ? ActivityPalette.ink : Color.white)
            .background(Capsule().fill(title == nil ? ActivityPalette.button : Color(white: 0.16)))
        }
        .buttonStyle(.plain)
        .accessibilityLabel("Mute")
        .accessibilityHint("Turns the microphone off. Open Sheepdog to turn it on again.")
    }
}

struct CallActivityBack: View {
    let title: String
    let fill: Color
    let ink: Color

    var body: some View {
        Button(intent: EndVoiceCallIntent()) {
            Text(title)
                .font(.body.weight(.semibold))
                .lineLimit(1)
                .padding(.horizontal, 16)
                .frame(maxWidth: .infinity, minHeight: 44)
                .foregroundStyle(ink)
                .background(Capsule().fill(fill))
        }
        .buttonStyle(.plain)
        .accessibilityLabel(VoiceCallWords.backToSheepdog)
        .accessibilityHint("Ends the call")
    }
}

/// The island, held: who it is.
struct CallIslandTitle: View {
    let call: LiveActivityContent.Call

    var body: some View {
        VStack(alignment: .leading, spacing: 1) {
            Text(call.micOff ? call.pausedLine : call.islandTitle)
                .font(.headline)
                .lineLimit(1)
                .minimumScaleFactor(0.8)
            Group {
                if call.micOff {
                    Text(LiveActivityContent.Call.pausedHint)
                } else {
                    Text("\(call.program) · ") + Text(timerInterval: call.since ... call.since.addingTimeInterval(8 * 3600), countsDown: false)
                }
            }
            .font(.footnote.monospacedDigit())
            .foregroundStyle(.secondary)
            .lineLimit(1)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(call.accessibilityLabel)
    }
}

/// Its buttons: Mute while it hears the person, and the way back.
struct CallIslandButtons: View {
    let call: LiveActivityContent.Call

    var body: some View {
        HStack(spacing: 8) {
            if !call.micOff { CallActivityMute(title: "Mute").fixedSize() }
            CallActivityBack(title: VoiceCallWords.backToSheepdog, fill: Color(red: 0.96, green: 0.95, blue: 0.918), ink: ActivityPalette.onAccent)
        }
    }
}

/// Small, after the camera: the time, or the crossed-out microphone.
struct CallIslandTrailing: View {
    let call: LiveActivityContent.Call

    var body: some View {
        if call.micOff {
            Image(systemName: "mic.slash")
                .foregroundStyle(Color(red: 0.95, green: 0.545, blue: 0.545))
                .accessibilityHidden(true)
        } else {
            CallActivityTime(since: call.since)
                .font(.caption.weight(.semibold))
                .multilineTextAlignment(.trailing)
                // The system gives a running time all the width there is.
                .frame(maxWidth: 44)
                .accessibilityHidden(true)
        }
    }
}
