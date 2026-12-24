import SheepdogKit
import SwiftUI

extension FactoryTaskStatus.Tone {
    /// For dots, marks and icons.
    var color: Color {
        switch self {
        case .done: Theme.done
        case .needsYou: Theme.blocked
        case .working: Theme.working
        case .quiet: Theme.idle
        }
    }

    var textColor: Color { self == .needsYou ? Theme.blockedText : color }
}

/// How far a project is: one part per colour, as wide as its share of the tasks. Silent, as the counts say the same.
struct FactoryProgressBar: View {
    let counts: [Int]
    /// The computer does not answer, so the colours may be out of date.
    var offline = false
    var height: CGFloat = 6
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        if counts.contains(where: { $0 > 0 }) {
            GeometryReader { space in
                let widths = FactoryAgentsList.Item.barWidths(counts, in: space.size.width)
                HStack(spacing: 2) {
                    ForEach(Array(zip(FactoryTaskStatus.Tone.allCases, widths)), id: \.0) { tone, width in
                        if width > 0 {
                            Rectangle().fill(tone == .quiet ? Theme.line : offline ? Theme.dash : tone.color).frame(width: width)
                        }
                    }
                }
            }
            .frame(height: height)
            .clipShape(Capsule())
            .animation(reduceMotion ? nil : Theme.ease, value: counts)
            .accessibilityHidden(true)
        }
    }
}

/// "3 of 7 done · 1 waiting on you · 2 working", with what waits for the owner in amber.
struct FactoryCountsLine: View {
    let item: FactoryAgentsList.Item

    var body: some View {
        var text = AttributedString(item.countsLine)
        if let range = text.range(of: "\(item.waitingOnYouCount) waiting on you") {
            text[range].foregroundColor = Theme.blockedText
            text[range].font = .footnote.weight(.semibold)
        }
        return Text(text).font(.footnote).foregroundStyle(Theme.muted).fixedSize(horizontal: false, vertical: true)
    }
}

/// The top of the Board and of a task's page: its state, where it is, and what it is about.
struct FactoryPageHeader: View {
    let state: String
    let tone: FactoryTaskStatus.Tone
    let place: String
    let title: String
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @State private var showsWholeTitle = false

    var body: some View {
        let isLarge = dynamicTypeSize.isAccessibilitySize
        VStack(alignment: .leading, spacing: 2) {
            (isLarge ? AnyLayout(VStackLayout(alignment: .leading, spacing: 0)) : AnyLayout(HStackLayout(spacing: 5))) {
                HStack(spacing: 7) {
                    Circle().fill(tone.color).frame(width: 8, height: 8)
                    Text(state.capitalizedFirst).fontWeight(.semibold).foregroundStyle(tone.textColor)
                }
                Text(isLarge ? place : "· \(place)").foregroundStyle(Theme.muted)
            }
            .font(.footnote)
            .accessibilityElement(children: .ignore)
            .accessibilityLabel("\(state.capitalizedFirst), \(place)")
            .accessibilityIdentifier("factory.pageState")
            Text(title).font(.title2.weight(.bold)).foregroundStyle(Theme.ink)
                .lineLimit(showsWholeTitle || isLarge ? nil : 4).onTapGesture { showsWholeTitle.toggle() }
                .fixedSize(horizontal: false, vertical: true).accessibilityAddTraits(.isHeader)
        }
    }
}

/// A task's steps in its row, the current one larger. Silent: the row says the step.
struct FactoryStepTrack: View {
    let marks: [FactoryStepMark]
    let offline: Bool

    var body: some View {
        HStack(spacing: 3) {
            ForEach(marks.indices, id: \.self) { index in
                let isNow = if case .now = marks[index] { true } else { false }
                Capsule().fill(marks[index].color(offline: offline))
                    .frame(width: isNow ? 18 : 13, height: isNow ? 6 : 4)
            }
        }
        .alignmentGuide(.firstTextBaseline) { $0[VerticalAlignment.center] + 4 }
        .accessibilityHidden(true)
    }
}

/// A step on the task's page.
struct FactoryStepIcon: View {
    let mark: FactoryStepMark
    let size: CGFloat
    let offline: Bool

    var body: some View {
        let color = mark.color(offline: offline)
        Group {
            switch mark {
            case .toCome: Circle().strokeBorder(Theme.line, lineWidth: 2)
            case .now(.working): Circle().strokeBorder(color, lineWidth: size * 0.27)
            case .skipped: Image(systemName: "circle.dashed").resizable().overlay { Image(systemName: "minus").font(.system(size: size * 0.45)) }
            case .now(.needsYou): symbol("questionmark", glyph: Theme.onAccent)
            case .now(.quiet): symbol("pause")
            case .ended: symbol("xmark")
            case .done, .now(.done): symbol("checkmark")
            }
        }
        .foregroundStyle(color)
        .frame(width: size, height: size)
        .accessibilityHidden(true)
    }

    private func symbol(_ name: String, glyph: Color = Theme.card) -> some View {
        Image(systemName: "\(name).circle.fill").resizable().symbolRenderingMode(.palette).foregroundStyle(glyph, mark.color(offline: offline))
    }
}

extension FactoryStepMark {
    /// Offline the colours may be out of date.
    func color(offline: Bool) -> Color {
        switch self {
        case .toCome: Theme.line
        case _ where offline: Theme.dash
        case .done: Theme.done
        case let .now(tone): tone.color
        case .skipped, .ended: Theme.idle
        }
    }
}

/// What is wrong with a project, and what to do about it. Amber only when the owner can do something.
struct FactoryNotice<Action: View>: View {
    var icon = "exclamationmark.triangle"
    let text: String
    var detail: String?
    var isAmber = false
    let identifier: String
    var detailIdentifier = ""
    @ViewBuilder var action: () -> Action

    var body: some View {
        let shape = RoundedRectangle(cornerRadius: Theme.Radius.card)
        VStack(alignment: .leading, spacing: 8) {
            HStack(alignment: .firstTextBaseline, spacing: 10) {
                Image(systemName: icon).foregroundStyle(isAmber ? Theme.blockedText : Theme.muted).accessibilityHidden(true)
                Text(text).fontWeight(.semibold).accessibilityIdentifier(identifier)
            }
            detail.map { Text($0.hasPrefix("Fix: ") ? "\(Text("Fix:").bold())\($0.dropFirst(4))" : "\($0)").foregroundStyle(isAmber ? Theme.ink : Theme.muted).accessibilityIdentifier(detailIdentifier) }
            action()
        }
        .font(.subheadline)
        .fixedSize(horizontal: false, vertical: true)
        .padding(14)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(isAmber ? Theme.accentSoft : Theme.card, in: shape)
        .overlay(shape.strokeBorder(isAmber ? Theme.blockedText : Theme.line))
    }
}

extension Date {
    /// "9:12 AM" today, else "Yesterday" or the date.
    @MainActor var factoryTime: String {
        (Calendar.current.isDateInToday(self) ? Self.factoryClock : Self.factoryDay).string(from: self)
    }

    /// "Yesterday, 4:10 PM"
    @MainActor var factoryDayAndTime: String {
        Calendar.current.isDateInToday(self) ? factoryTime : "\(factoryTime), \(Self.factoryClock.string(from: self))"
    }

    @MainActor private static let factoryClock = formatter(.none, .short), factoryDay = formatter(.medium, .none)

    private static func formatter(_ date: DateFormatter.Style, _ time: DateFormatter.Style) -> DateFormatter {
        let formatter = DateFormatter()
        formatter.locale = .app()
        formatter.dateStyle = date
        formatter.timeStyle = time
        formatter.doesRelativeDateFormatting = true
        return formatter
    }
}
