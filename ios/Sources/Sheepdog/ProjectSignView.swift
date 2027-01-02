import SheepdogKit
import SwiftUI

/// The sign beside a project or a thread: 18 points, growing with the text. The words beside it say the
/// same, so VoiceOver skips it.
struct ProjectSignView: View {
    let sign: ProjectSign
    @ScaledMetric(relativeTo: .body) private var side: CGFloat = 18
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    /// The signs are drawn on a square of 20.
    private var unit: CGFloat { side / 20 }

    var body: some View {
        ZStack {
            switch sign {
            case let .working(share):
                ring(Theme.line, 15, 2.6)
                Circle()
                    .trim(from: 0, to: share > 0 ? max(share, 0.06) : 0.25)
                    .stroke(Theme.working, style: StrokeStyle(lineWidth: 2.6 * unit, lineCap: .round))
                    .rotationEffect(.degrees(-90))
                    .frame(width: 15 * unit, height: 15 * unit)
                    .animation(reduceMotion ? nil : Theme.ease, value: share)
            case .turning:
                ring(Theme.line, 15, 2.6)
                TurningArc(unit: unit)
            case .starting:
                // Alone it has to be seen: darker than the track under an arc.
                ring(Theme.outline, 15, 2.6)
            case .lead:
                mark(Self.bubble, Theme.muted, 1.6)
            case .pause:
                ring(Theme.muted, 16, 1.6)
                mark(Self.bars, Theme.muted, 1.8)
            case .needsYou:
                Circle().fill(Theme.blocked).frame(width: 18 * unit, height: 18 * unit)
                Image(systemName: "questionmark").font(.system(size: 11 * unit, weight: .heavy)).foregroundStyle(Theme.onBlocked)
            case .returned:
                ring(Theme.done, 16, 1.7)
                mark(Self.tick, Theme.done, 1.8)
            case .checked:
                Circle().fill(Theme.done).frame(width: 18 * unit, height: 18 * unit)
                mark(Self.tick, Theme.card, 2)
            case .failed:
                ring(Theme.danger, 16, 1.7)
                mark(Self.cross, Theme.danger, 1.8)
            case .gone:
                // Grey: nothing is lost.
                ring(Theme.muted, 16, 1.6)
                mark(Self.cross, Theme.muted, 1.8)
            case .stopped:
                ring(Theme.muted, 16, 1.6)
                Rectangle().fill(Theme.muted).frame(width: 5 * unit, height: 5 * unit)
            case .quiet:
                Circle()
                    .stroke(Theme.muted, style: StrokeStyle(lineWidth: 1.6 * unit, lineCap: .round, dash: [2.5 * unit, 3.2 * unit]))
                    .frame(width: 16 * unit, height: 16 * unit)
            case .idle:
                ring(Theme.muted, 16, 1.6)
            }
        }
        .frame(width: side, height: side)
        .accessibilityHidden(true)
    }

    private func ring(_ color: Color, _ size: CGFloat, _ line: CGFloat) -> some View {
        Circle().stroke(color, lineWidth: line * unit).frame(width: size * unit, height: size * unit)
    }

    private func mark(_ lines: [[CGPoint]], _ color: Color, _ line: CGFloat) -> some View {
        SignLines(lines: lines).stroke(color, style: StrokeStyle(lineWidth: line * unit, lineCap: .round, lineJoin: .round))
    }

    private static let tick = [[CGPoint(x: 6.6, y: 10.3), CGPoint(x: 8.9, y: 12.6), CGPoint(x: 13.4, y: 7.7)]]
    private static let bubble = [[CGPoint(x: 3.5, y: 4.5), CGPoint(x: 16.5, y: 4.5), CGPoint(x: 16.5, y: 13.5), CGPoint(x: 9, y: 13.5),
                                  CGPoint(x: 5.5, y: 16.5), CGPoint(x: 5.5, y: 13.5), CGPoint(x: 3.5, y: 13.5), CGPoint(x: 3.5, y: 4.5)]]
    private static let bars = [[CGPoint(x: 8, y: 7.3), CGPoint(x: 8, y: 12.7)], [CGPoint(x: 12, y: 7.3), CGPoint(x: 12, y: 12.7)]]
    private static let cross = [[CGPoint(x: 7.3, y: 7.3), CGPoint(x: 12.7, y: 12.7)], [CGPoint(x: 12.7, y: 7.3), CGPoint(x: 7.3, y: 12.7)]]
}

/// Work that nobody can measure: a quarter of the ring goes round. It stands still with Reduce Motion.
private struct TurningArc: View {
    let unit: CGFloat
    @State private var turns = false
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    private var isStill: Bool { reduceMotion || debugNoAnimations }

    var body: some View {
        Circle()
            .trim(from: 0, to: 0.25)
            .stroke(Theme.working, style: StrokeStyle(lineWidth: 2.6 * unit, lineCap: .round))
            .rotationEffect(.degrees(turns ? 270 : -90))
            // Only the turn: where the sign stands moves with its row.
            .animation(turns ? .linear(duration: 1.4).repeatForever(autoreverses: false) : nil, value: turns)
            .frame(width: 15 * unit, height: 15 * unit)
            .onAppear { turns = !isStill }
            .onDisappear { turns = false }
            .onChange(of: reduceMotion) { turns = !isStill }
    }
}

/// Lines on a square of 20.
private struct SignLines: Shape {
    let lines: [[CGPoint]]

    func path(in rect: CGRect) -> Path {
        var path = Path()
        for line in lines {
            path.addLines(line.map { CGPoint(x: rect.minX + $0.x / 20 * rect.width, y: rect.minY + $0.y / 20 * rect.height) })
        }
        return path
    }
}

/// A word that does something, in the action colour. 44 points high.
struct ProjectTextButton: View {
    let title: String
    var color = Theme.primaryText
    let action: () -> Void
    @Environment(\.isEnabled) private var isEnabled

    init(_ title: String, color: Color = Theme.primaryText, action: @escaping () -> Void) {
        self.title = title
        self.color = color
        self.action = action
    }

    var body: some View {
        Button(action: action) {
            Text(title)
                .font(.subheadline.weight(.semibold))
                .foregroundStyle(color)
                .multilineTextAlignment(.leading)
                .frame(minWidth: 44, minHeight: 44, alignment: .leading)
                .contentShape(Rectangle())
                .opacity(isEnabled ? 1 : 0.45)
        }
        .buttonStyle(UndimmedButtonStyle())
    }
}

/// An answer or a button on a project's card: an outline, never filled, so that none looks chosen. The
/// chosen one is dark while it is on its way.
struct ProjectPillStyle: ButtonStyle {
    var isChosen = false
    /// One of three in a row: its words stay in one line.
    var isTight = false
    @Environment(\.isEnabled) private var isEnabled

    func makeBody(configuration: Configuration) -> some View {
        let shape = RoundedRectangle(cornerRadius: 22, style: .continuous)
        let isDark = isChosen || configuration.isPressed
        configuration.label
            .font(.callout.weight(.medium))
            .foregroundStyle(isDark ? Theme.surface : Theme.ink)
            .multilineTextAlignment(.center)
            .fixedSize(horizontal: isTight, vertical: false)
            .padding(.horizontal, isTight ? 10 : 16)
            .padding(.vertical, 10)
            .frame(maxWidth: .infinity, minHeight: 44)
            .background(shape.fill(isDark ? Theme.ink : Theme.pillFill))
            .overlay(shape.strokeBorder(isDark ? Theme.ink : Theme.outline))
            .contentShape(shape)
            .opacity(isEnabled || isChosen ? 1 : 0.45)
    }
}

/// The one button a page is about: dark, and grey while it cannot be used.
struct ProjectStartStyle: ButtonStyle {
    /// As wide as its room; else as wide as its words.
    var isWide = true
    @Environment(\.isEnabled) private var isEnabled

    func makeBody(configuration: Configuration) -> some View {
        let shape = RoundedRectangle(cornerRadius: 22, style: .continuous)
        configuration.label
            .font(.callout.weight(.semibold))
            .foregroundStyle(isEnabled ? Theme.surface : Theme.mutedOnFill)
            .multilineTextAlignment(.center)
            .padding(.horizontal, 22)
            .padding(.vertical, 10)
            .frame(maxWidth: isWide ? .infinity : nil, minHeight: 44)
            .background(shape.fill(isEnabled ? Theme.ink : Theme.fill))
            .contentShape(shape)
            .opacity(configuration.isPressed ? 0.7 : 1)
    }
}

#if DEBUG
#Preview("Signs") {
    let signs: [ProjectSign] = [.needsYou, .pause, .starting, .turning, .lead, .working(0), .working(0.6), .returned, .checked, .failed, .stopped, .quiet, .gone, .idle]
    HStack(spacing: 12) {
        ForEach(Array(signs.enumerated()), id: \.offset) { ProjectSignView(sign: $0.element) }
    }
    .padding()
    .background(Theme.surface)
}
#endif
