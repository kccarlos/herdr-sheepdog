import SheepdogKit
import SwiftUI

extension Theme {
    /// A voice call to an agent: the one brown ground, the same in light and
    /// dark and used for nothing else, always with the dark colours on it
    /// (`View.onCallGround`).
    enum Call {
        static let ground = rgb(0x3A3227)
        static let outline = rgb(0x6A604F)
        /// The agent's square and its letter.
        static let face = rgb(0xF5F2EA)
        static let letter = rgb(0x1F1F22)
        /// The square while nobody hears the person.
        static let faceOff = rgb(0xA3A7AF)

        private static func rgb(_ hex: UInt32) -> Color {
            Color(red: Double((hex >> 16) & 0xFF) / 255, green: Double((hex >> 8) & 0xFF) / 255, blue: Double(hex & 0xFF) / 255)
        }
    }
}

extension View {
    /// The colours of a call: dark tokens on the brown ground, in both modes.
    func onCallGround() -> some View { environment(\.colorScheme, .dark) }
}

// MARK: - The face

/// An agent: a square with the first letter of its name. Sheepdog is always
/// the round orange orb, so the shape alone says who it is.
struct AgentSquare: View {
    let name: String
    let size: CGFloat
    var fill: Color = Theme.Call.face
    var ink: Color = Theme.Call.letter

    var body: some View {
        RoundedRectangle(cornerRadius: size * 0.3, style: .continuous)
            .fill(fill)
            .overlay {
                Text(VoiceCallWords.letter(name))
                    .font(.system(size: size * 0.5, weight: .semibold, design: .rounded))
                    .foregroundStyle(ink)
                    .lineLimit(1)
                    .fixedSize()
            }
            .frame(width: size, height: size)
            .accessibilityHidden(true)
    }
}

/// The square with its state around it: dashed while it is being reached or
/// lost, one green ring while it listens, two blue ones while it speaks, grey
/// while nobody hears the person. Face, name and words never move between the
/// states; only the ring follows the voice, and not under Reduce Motion.
struct CallFace: View {
    let name: String
    let look: VoiceCallLook
    var size: CGFloat = 132
    /// 0…1: the person's voice while it listens, the agent's while it speaks.
    var level: CGFloat = 0
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    private var gap: CGFloat { max(2, (size * 0.045).rounded()) }
    private var line: CGFloat { max(2, (size * 0.03).rounded()) }
    private var off: Bool { look.kind == .muted || look.kind == .paused || look.kind == .reconnecting }
    private var dashed: Bool { look.kind == .ringing || look.kind == .reconnecting }
    private var swing: CGFloat { reduceMotion ? 0 : min(1, max(0, level)) }

    var body: some View {
        AgentSquare(name: name, size: size, fill: off ? Theme.Call.faceOff : Theme.Call.face)
            .overlay {
                if dashed {
                    ring(out: gap + line)
                        .strokeBorder(Theme.Call.faceOff, style: StrokeStyle(lineWidth: line, dash: [line * 2, line * 1.5]))
                        .padding(-(gap + line))
                } else if look.speaks {
                    ring(out: gap + line)
                        .strokeBorder(Theme.working, lineWidth: line)
                        .padding(-(gap + line))
                    ring(out: 2 * gap + 1.5 * line)
                        .strokeBorder(Theme.working, lineWidth: max(1, line / 2))
                        .padding(-(2 * gap + 1.5 * line))
                        .scaleEffect(1 + swing * 0.06)
                } else if look.kind == .listening {
                    ring(out: gap + line)
                        .strokeBorder(Theme.done, lineWidth: line)
                        .padding(-(gap + line))
                        .scaleEffect(1 + swing * 0.05)
                }
            }
            .animation(reduceMotion ? nil : .easeOut(duration: 0.12), value: swing)
            .animation(Theme.ease(reduceMotion: reduceMotion), value: look)
            .accessibilityHidden(true)
    }

    private func ring(out: CGFloat) -> RoundedRectangle {
        RoundedRectangle(cornerRadius: size * 0.3 + out, style: .continuous)
    }
}

/// The face that reads the levels itself, so that nothing around it re-renders
/// with them (`VoiceMeter`).
struct MeteredCallFace: View {
    let meter: VoiceMeter
    let name: String
    let look: VoiceCallLook
    var size: CGFloat = 132

    private var level: CGFloat {
        switch look.kind {
        case .listening: return CGFloat(min(1, max(0, meter.micLevel).squareRoot() * 1.8))
        case .speaking, .muted, .paused: return CGFloat(min(1, meter.outputLevel * 2.2))
        case .ringing, .reconnecting: return 0
        }
    }

    var body: some View { CallFace(name: name, look: look, size: size, level: level) }
}

// MARK: - Pieces

/// "Antigravity · 2:14". Not read aloud: the time runs.
struct CallClock: View {
    var before: String
    let since: Date?

    var body: some View {
        if let since {
            TimelineView(.periodic(from: since, by: 1)) { context in
                Text("\(before) · \(VoiceCallWords.time(from: since, to: context.date))").monospacedDigit()
            }
        } else {
            Text(before)
        }
    }
}

/// The state as a sign and a word: colour only helps.
struct CallStateLine: View {
    let look: VoiceCallLook
    let name: String
    /// "blog asks you too": another agent's card is open, and this one asks.
    var asksToo = false
    var font: Font = .body

    private var symbol: String? {
        if asksToo { return "questionmark.circle.fill" }
        switch look.kind {
        case .ringing, .reconnecting: return nil
        case .listening: return "mic"
        case .speaking: return "waveform"
        case .muted, .paused: return "mic.slash"
        }
    }

    static func color(_ look: VoiceCallLook) -> Color {
        switch look.kind {
        case .ringing, .reconnecting: return Theme.Call.faceOff
        case .listening: return Theme.done
        case .speaking: return Theme.working
        case .muted, .paused: return Theme.danger
        }
    }

    private var words: String {
        asksToo ? "\(VoiceCallWords.subject(name)) asks you too" : VoiceCallWords.state(look, name: name)
    }

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: 7) {
            if let symbol { Image(systemName: symbol).accessibilityHidden(true) }
            Text(words).fixedSize(horizontal: false, vertical: true)
        }
        .font(font.weight(.semibold))
        .foregroundStyle(asksToo ? Theme.blockedText : Self.color(look))
        .contentTransition(.opacity)
    }
}

/// The dog's head: only on the button that leads back to Sheepdog.
struct DogHead: View {
    var size: CGFloat = 30

    var body: some View {
        Image("LogoColor")
            .resizable()
            .scaledToFit()
            .frame(width: size * 0.78, height: size * 0.78)
            .frame(width: size, height: size)
            .background(Circle().fill(Color(red: 0.98, green: 0.973, blue: 0.953)))
            .accessibilityHidden(true)
    }
}

/// The buttons under a call.
struct CallButtonStyle: ButtonStyle {
    enum Kind { case plain, back, unmute }
    var kind: Kind = .plain
    var height: CGFloat = 50

    private var fill: Color {
        switch kind {
        case .plain: return Theme.card
        case .back: return Theme.ink
        case .unmute: return Theme.danger
        }
    }

    func makeBody(configuration: Configuration) -> some View {
        let shape = RoundedRectangle(cornerRadius: height / 2, style: .continuous)
        configuration.label
            .font(kind == .back ? .body.weight(.semibold) : .callout.weight(kind == .plain ? .medium : .semibold))
            .foregroundStyle(kind == .plain ? Theme.ink : Theme.onAccent)
            .multilineTextAlignment(.center)
            .padding(.horizontal, 12)
            .padding(.vertical, 6)
            .frame(maxWidth: .infinity, minHeight: height)
            .background(shape.fill(fill))
            .overlay { if kind == .plain { shape.strokeBorder(Theme.Call.outline, lineWidth: 1) } }
            .contentShape(shape)
            .opacity(configuration.isPressed ? 0.7 : 1)
    }
}

/// Mute as an icon, 44 pt: in the row and, at the largest text, beside Back.
struct CallMuteIcon: View {
    let look: VoiceCallLook
    let muted: Bool
    var size: CGFloat = 44
    let action: () -> Void

    var body: some View {
        if look.kind == .paused {
            // The app paused it, so there is nothing to tap.
            Image(systemName: "mic.slash")
                .font(.system(size: size * 0.4, weight: .medium))
                .foregroundStyle(Theme.danger)
                .frame(width: size, height: size)
                .accessibilityElement()
                .accessibilityLabel("The microphone is paused")
                .accessibilityIdentifier("call.paused")
        } else {
            Button(action: action) {
                Image(systemName: muted ? "mic.slash" : "mic")
                    .font(.system(size: size * 0.4, weight: .medium))
                    .foregroundStyle(muted ? Theme.onAccent : Theme.ink)
                    .frame(width: size, height: size)
                    .background(Circle().fill(muted ? Theme.danger : Theme.card))
                    .overlay { if !muted { Circle().strokeBorder(Theme.Call.outline, lineWidth: 1) } }
                    .contentShape(Circle())
            }
            .buttonStyle(.plain)
            .accessibilityLabel(muted ? "Unmute" : "Mute")
            .accessibilityIdentifier("call.mute")
        }
    }
}

/// "Shop tests needs you": one amber line above the call, large and row. No
/// sound and no motion but its arrival.
struct CallOthersLine: View {
    let name: String
    let count: Int
    let open: () -> Void

    private var tail: String { VoiceCallWords.waiting(count: count) }

    var body: some View {
        Button(action: open) {
            HStack(spacing: 9) {
                Image(systemName: "questionmark.circle.fill")
                    .foregroundStyle(Theme.blocked)
                // The name gives way, never the words that say what it is.
                HStack(spacing: 4) {
                    Text(name).lineLimit(1).truncationMode(.tail)
                    Text(tail).fixedSize()
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                Image(systemName: "chevron.right")
                    .font(.footnote.weight(.semibold))
                    .foregroundStyle(Theme.blockedText)
            }
            .font(.subheadline.weight(.semibold))
            .foregroundStyle(Theme.ink)
            .padding(.horizontal, 14)
            .frame(minHeight: 44)
            .background(Capsule().fill(Theme.accentSoft))
            .overlay(Capsule().strokeBorder(Theme.blocked, lineWidth: 1.5))
            .contentShape(Capsule())
        }
        .buttonStyle(.plain)
        .dynamicTypeSize(...DynamicTypeSize.accessibility1)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("\(name) \(tail)")
        .accessibilityHint("Shows the question over the call")
        .accessibilityAddTraits(.isButton)
        .accessibilityIdentifier("call.others")
    }
}

// MARK: - The row

/// The call as one row: above the message field on an agent's page, elsewhere
/// in the place of Sheepdog's capsule.
struct CallRow: View {
    let name: String
    let program: String
    let look: VoiceCallLook
    let since: Date?
    let muted: Bool
    /// The called agent asks.
    var asks = false
    var canInterrupt = false
    var meter: VoiceMeter?
    let show: () -> Void
    let mute: () -> Void
    let resume: () -> Void
    let back: () -> Void

    var body: some View {
        HStack(spacing: 9) {
            Button(action: show) {
                HStack(spacing: 12) {
                    Group {
                        if let meter { MeteredCallFace(meter: meter, name: name, look: look, size: 38) } else { CallFace(name: name, look: look, size: 38) }
                    }
                    VStack(alignment: .leading, spacing: 0) {
                        HStack(spacing: 4) {
                            Text(name).lineLimit(1).truncationMode(.tail).foregroundStyle(Theme.ink)
                            if asks { Text("asks you").fixedSize().foregroundStyle(Theme.blockedText) }
                        }
                        .font(.callout.weight(.semibold))
                        second
                            .font(.footnote.weight(.semibold))
                            .foregroundStyle(asks ? Theme.blockedText : CallStateLine.color(look))
                            .lineLimit(1)
                            .minimumScaleFactor(0.85)
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                }
                .padding(.leading, 4)
                .frame(minHeight: 48)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityElement(children: .ignore)
            .accessibilityLabel("On a call with \(name), \(program). Show the call")
            .accessibilityValue(asks ? "\(VoiceCallWords.subject(name)) asks you. \(VoiceCallWords.rowQuestion(look, canInterrupt: canInterrupt))" : VoiceCallWords.rowState(look))
            .accessibilityAddTraits(.isButton)
            .accessibilitySortPriority(3)
            .accessibilityIdentifier("call.row")
            if look.canResume {
                resumeButton.accessibilitySortPriority(1)
            } else {
                CallMuteIcon(look: look, muted: muted, action: mute)
                    .accessibilitySortPriority(1)
            }
            Button(action: back) {
                HStack(spacing: 7) {
                    DogHead(size: 28)
                    Text("Back").font(.subheadline.weight(.semibold)).fixedSize()
                }
                .foregroundStyle(Theme.onAccent)
                .padding(.leading, 7)
                .padding(.trailing, 14)
                .frame(minHeight: 44)
                .background(Capsule().fill(Theme.ink))
                .contentShape(Capsule())
            }
            .buttonStyle(.plain)
            .accessibilityLabel(VoiceCallWords.backToSheepdog)
            .accessibilitySortPriority(2)
            .accessibilityIdentifier("call.back")
        }
        .padding(.leading, 12)
        .padding(.trailing, 9)
        .padding(.vertical, 6)
        .frame(minHeight: 64)
        .background(Capsule().fill(Theme.Call.ground).shadow(color: .black.opacity(0.2), radius: 12, y: 8))
        .overlay(Capsule().strokeBorder(asks ? Theme.blocked : Theme.Call.outline, lineWidth: 1.5))
        // A row, like the capsule: its text stops at the largest regular size.
        .dynamicTypeSize(...DynamicTypeSize.xxxLarge)
        .onCallGround()
        .accessibilityElement(children: .contain)
        .accessibilityLabel("Call")
    }

    private var resumeButton: some View {
        Button(action: resume) {
            Text(VoiceCallWords.resume)
                .font(.subheadline.weight(.semibold))
                .fixedSize()
                .foregroundStyle(Theme.onAccent)
                .padding(.horizontal, 12)
                .frame(minHeight: 44)
                .background(Capsule().fill(Theme.danger))
                .contentShape(Capsule())
        }
        .buttonStyle(.plain)
        .accessibilityHint("Turns the sound of the call on again")
        .accessibilityIdentifier("call.resume")
    }

    @ViewBuilder private var second: some View {
        if asks {
            Text(VoiceCallWords.rowQuestion(look, canInterrupt: canInterrupt))
        } else if look.kind == .reconnecting || look.kind == .ringing || look.canResume {
            // Beside Resume there is no room for the time.
            Text(VoiceCallWords.rowState(look))
        } else {
            CallClock(before: VoiceCallWords.rowState(look), since: since)
        }
    }
}

// MARK: - After a call

/// A call that ended by itself: one line that stays until it is read. The
/// square is ink here, not cream on brown: nobody is called any more.
struct CallEndLine: View {
    let ended: VoiceCallCore.Ended
    let act: () -> Void
    let close: () -> Void

    private var title: String? {
        switch ended.reason.button {
        case .tryAgain?: return "Try again"
        case .useHere?: return "Use here"
        case nil: return nil
        }
    }

    var body: some View {
        HStack(alignment: .center, spacing: 12) {
            AgentSquare(name: ended.callee.name, size: 32, fill: Theme.ink, ink: Theme.surface)
            VStack(alignment: .leading, spacing: 4) {
                Text(ended.text)
                    .font(.subheadline)
                    .foregroundStyle(Theme.ink)
                    .fixedSize(horizontal: false, vertical: true)
                    .accessibilityIdentifier("call.ended")
                if let title {
                    Button(title, action: act)
                        .buttonStyle(PillButtonStyle(fullWidth: false))
                        .accessibilityIdentifier("call.ended.action")
                }
            }
            .padding(.vertical, 8)
            .frame(maxWidth: .infinity, alignment: .leading)
            Button(action: close) {
                Image(systemName: "xmark")
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(Theme.ink)
                    .frame(width: 44, height: 44)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityLabel("Close")
            .accessibilityIdentifier("call.ended.close")
        }
        .padding(.leading, 12)
        .padding(.trailing, 4)
        .frame(minHeight: 60)
        .background(RoundedRectangle(cornerRadius: Theme.Radius.large, style: .continuous).fill(Theme.card)
            .shadow(color: .black.opacity(0.1), radius: 12, y: 8))
        .overlay(RoundedRectangle(cornerRadius: Theme.Radius.large, style: .continuous).strokeBorder(Theme.line, lineWidth: 1))
        .accessibilityElement(children: .contain)
    }
}

// MARK: - The way in

/// The wave, crossed out when a call cannot be.
struct CallWave: View {
    let can: Bool

    var body: some View {
        Image(systemName: "waveform")
            .overlay {
                if !can {
                    Capsule().frame(width: 2).rotationEffect(.degrees(-45)).padding(-1)
                }
            }
            .accessibilityHidden(true)
    }
}

/// "Talk to it" for one agent, as values.
struct TalkToIt {
    let can: Bool
    let name: String
    let action: () -> Void
}

/// "Talk to it": in the empty message field, and on an opened card.
struct TalkToItButton: View {
    let can: Bool
    let name: String
    var identifier = "call.talk"
    let action: () -> Void
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    var body: some View {
        Button(action: action) {
            HStack(spacing: 7) {
                CallWave(can: can)
                // Beside a message field there is no room for it at the
                // accessibility sizes; VoiceOver says it.
                if !dynamicTypeSize.isAccessibilitySize { Text("Talk to it").fixedSize() }
            }
            .font(.subheadline.weight(.semibold))
            .foregroundStyle(can ? Theme.ink : Theme.mutedOnFill)
            .padding(.leading, 11)
            .padding(.trailing, 14)
            .frame(minHeight: 36)
            .background(Capsule().fill(Theme.card))
            .overlay(Capsule().strokeBorder(can ? Theme.ink : Theme.line, lineWidth: 1))
            .frame(minWidth: 44, minHeight: 44)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityLabel("Talk to it")
        .accessibilityValue(can ? "" : "Not possible now")
        .accessibilityHint(can ? "Puts your voice through to \(name)" : "Says why")
        .accessibilityIdentifier(identifier)
    }
}
