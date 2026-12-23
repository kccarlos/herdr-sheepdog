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
