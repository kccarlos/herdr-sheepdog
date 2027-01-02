import SheepdogKit
import SwiftUI

// How an agent at rest stands in the lists and on its page, when something it started runs on or a usage
// limit stopped it (`AgentStanding`).

/// An agent's dot. Blue and empty: work goes on, and it is not the agent's own.
struct AgentDot: View {
    let agent: Agent
    var size: CGFloat = 8
    /// It closed while its row was held.
    var isClosed = false

    var body: some View { StandingDot(standing: agent.standing, state: agent.dotState, size: size, isClosed: isClosed) }
}

/// The same from values.
struct StandingDot: View {
    let standing: AgentStanding
    /// `Agent.dotState`.
    let state: Agent.State
    var size: CGFloat = 8
    var isClosed = false

    private var isStillRunning: Bool { if case .stillRuns = standing { true } else { false } }

    var body: some View {
        let color = isClosed ? Theme.muted : Theme.color(for: state)
        let isRing = isClosed || isStillRunning
        Circle()
            .fill(isRing ? Color.clear : color)
            .overlay { if isRing { Circle().strokeBorder(color, lineWidth: isClosed ? 1.5 : 2) } }
            .frame(width: size, height: size)
    }
}

/// Draws its content with the time of now, and again at the moment the limit is over, also when the phone
/// slept over it. Without a limit it draws nothing by itself.
struct LimitClock<Content: View>: View {
    let limit: UsageLimit?
    @ViewBuilder let content: (WordClock) -> Content

    private struct Schedule: TimelineSchedule {
        let end: Date?

        func entries(from start: Date, mode: TimelineScheduleMode) -> [Date] {
            guard let end, end > start else { return [start] }
            var dates = [start]
            // At midnight "Mon 9:00" becomes "9:00".
            while dates.count < 40, let last = dates.last,
                  let midnight = Calendar.current.nextDate(after: last, matching: DateComponents(hour: 0), matchingPolicy: .nextTime), midnight < end {
                dates.append(midnight)
            }
            // The last date of a schedule is never drawn, so that one is a year later.
            return dates + [end, end.addingTimeInterval(366 * 86400)]
        }
    }

    var body: some View {
        // A little after the moment: a date is not exact enough to hit it.
        TimelineView(Schedule(end: limit?.resetsAt?.addingTimeInterval(0.05 - DemoClock.offset))) { context in
            content(WordClock(now: DemoClock.shifted(context.date)))
        }
    }
}

extension Theme {
    /// The words of `AgentStanding`: blue while something runs on, grey at a limit, ink once it is over.
    static func textColor(for standing: AgentStanding, at now: Date) -> Color {
        switch standing {
        case .stillRuns: working
        case let .limit(limit): limit.isOver(at: now) ? ink : muted
        case .plain: ink
        }
    }
}

extension Agent {
    /// For VoiceOver: its state, or what stands in its place.
    func spokenState(_ clock: WordClock) -> String { standing.spoken(clock) ?? Theme.word(for: shownState) }
}

/// Above the field of an agent that a usage limit stopped. The field stays on: nothing goes on by itself.
struct UsageLimitCard: View {
    let limit: UsageLimit
    let name: String
    let kind: String?
    /// Without a connection: when its state was last live. Its words do not go on by the clock then.
    var asOf: Date?
    /// The computer whose page Usage the button opens; nil for no button.
    let usage: String?
    @Environment(\.dynamicTypeSize) private var textSize
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @State private var showsUsage = false

    var body: some View {
        LimitClock(limit: limit) { clock in
            card(UsageLimitNotice(limit, name: name, kind: kind, asOf.map { WordClock(now: $0) } ?? clock))
        }
        .sheet(isPresented: $showsUsage) { UsageSheet(computerID: usage).presentationSizing(.form) }
    }

    private func card(_ notice: UsageLimitNotice) -> some View {
        let large = textSize.isAccessibilitySize
        let layout = large ? AnyLayout(VStackLayout(alignment: .leading, spacing: 8)) : AnyLayout(HStackLayout(alignment: .top, spacing: 11))
        return layout {
            Image(systemName: "gauge.with.needle")
                .font(.subheadline)
                .foregroundStyle(Theme.muted)
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 2) {
                HStack(alignment: .firstTextBaseline, spacing: 8) {
                    Text(notice.title)
                        .font(.subheadline.weight(.semibold))
                        .foregroundStyle(asOf == nil ? Theme.ink : Theme.muted)
                        .fixedSize(horizontal: false, vertical: true)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .accessibilityLabel("\(notice.title). \(notice.text)")
                        .accessibilityIdentifier("agentScreen.limit.title")
                    if !large { button(notice).padding(.vertical, -12) }
                }
                Text(notice.text)
                    .font(.footnote)
                    .foregroundStyle(Theme.muted)
                    .fixedSize(horizontal: false, vertical: true)
                    .accessibilityHidden(true) // said with the title
                if large { button(notice) }
            }
            .contentTransition(.opacity)
            .animation(Theme.ease(reduceMotion: reduceMotion), value: notice)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(12)
        .background(Theme.card, in: RoundedRectangle(cornerRadius: 14, style: .continuous))
        .overlay { RoundedRectangle(cornerRadius: 14, style: .continuous).strokeBorder(Theme.line, lineWidth: 1) }
        .onChange(of: notice.title) { AccessibilityNotification.Announcement("\(notice.title). \(notice.text)").post() }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("agentScreen.limit")
    }

    @ViewBuilder private func button(_ notice: UsageLimitNotice) -> some View {
        if notice.offersUsage, usage != nil {
            ProjectTextButton("Usage") { showsUsage = true }
                .accessibilityIdentifier("agentScreen.limit.usage")
        }
    }
}
