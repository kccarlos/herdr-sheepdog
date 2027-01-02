import SheepdogKit
import SwiftUI
import UIKit

// What a list and its rows do to stand still under a finger (`ListHold`).

extension View {
    /// On the scroll view of a list of agents. `drawn` and `cards` are what it shows now.
    func standsStill(_ hold: ListHold, moves: RowMoves?, drawn: ListShown, cards: @escaping () -> [String: ApprovalFlow.Card]) -> some View {
        modifier(ListStandsStill(hold: hold, moves: moves, drawn: drawn, cards: cards))
    }

    /// On each agent's row of a list with the pill: whether it is in view.
    func tellsInView(_ key: String, _ hold: ListHold) -> some View { modifier(TellsInView(key: key, hold: hold)) }

    /// On a row, or a part of one: while its list is held it keeps its height. `open` names what of it is
    /// open: the user opens and closes it also while it is held. A row that `grows` has parts that the
    /// user opens inside it, so it only never gets lower.
    func keepsHeight(_ id: String, open: String = "", grows: Bool = false) -> some View {
        modifier(KeepsHeight(id: id, open: open, grows: grows))
    }
}

private struct ListStandsStill: ViewModifier {
    let hold: ListHold
    let moves: RowMoves?
    let drawn: ListShown
    let cards: () -> [String: ApprovalFlow.Card]
    @Environment(\.scenePhase) private var scenePhase

    func body(content: Content) -> some View {
        content
            .environment(\.listHold, hold)
            .opacity(hold.isFading ? 0 : 1)
            .gesture(ListTouches(down: { hold.touch(drawn, cards: cards) }, up: { hold.lift() }))
            .onScrollPhaseChange { _, phase in hold.scrolls(phase, drawn, cards: cards) }
            .onChange(of: moves?.byHand) { hold.end() }
            .onChange(of: scenePhase) { if scenePhase != .active { hold.leave() } }
            .onAppear { hold.moves = moves }
            .onDisappear { hold.leave() }
            .sheet(item: Binding(get: { hold.browsed }, set: { hold.browsed = $0 })) { BrowsedAgent(browsed: $0) }
    }
}

/// The files of an agent, over its list: its card goes when the agent is done, and would take them along.
private struct BrowsedAgent: View {
    let browsed: ListHold.Browsed
    @EnvironmentObject private var model: SessionViewModel

    var body: some View {
        let agent = browsed.agent, computer = browsed.computer
        BrowserSheet(
            target: BrowserTarget(
                title: agent.displayName, subtitle: browsed.subtitle,
                scope: .agent(paneID: agent.paneID), changesPane: agent.paneID, folder: agent.cwd,
                filesAvailable: browsed.showsFiles
            ),
            services: model.browserServices(scope: .agent(paneID: agent.paneID), changesPane: agent.paneID, computer: computer),
            start: .files,
            comments: model.browserComments(for: agent, computer: computer)
        )
        .presentationSizing(.page)
    }
}

/// Says when the first finger comes down on a view and when the last one has left. It never
/// recognizes anything, so buttons, swipes and the scrolling below it work as without it.
private struct ListTouches: UIGestureRecognizerRepresentable {
    let down: () -> Void
    let up: () -> Void

    final class Coordinator: NSObject, UIGestureRecognizerDelegate {
        func gestureRecognizer(_ gestureRecognizer: UIGestureRecognizer, shouldRecognizeSimultaneouslyWith other: UIGestureRecognizer) -> Bool { true }
    }

    func makeCoordinator(converter: CoordinateSpaceConverter) -> Coordinator { Coordinator() }

    func makeUIGestureRecognizer(context: Context) -> TouchWatch {
        let watch = TouchWatch(target: nil, action: nil)
        watch.cancelsTouchesInView = false
        watch.delaysTouchesEnded = false
        watch.delegate = context.coordinator
        watch.down = down
        watch.up = up
        return watch
    }

    func updateUIGestureRecognizer(_ watch: TouchWatch, context: Context) {
        watch.down = down
        watch.up = up
    }
}

private final class TouchWatch: UIGestureRecognizer {
    var down: () -> Void = {}
    var up: () -> Void = {}
    private var isDown = false

    override func touchesBegan(_ touches: Set<UITouch>, with event: UIEvent) {
        super.touchesBegan(touches, with: event)
        guard !isDown else { return }
        isDown = true
        down()
    }

    override func touchesEnded(_ touches: Set<UITouch>, with event: UIEvent) {
        super.touchesEnded(touches, with: event)
        failIfOver(event)
    }

    override func touchesCancelled(_ touches: Set<UITouch>, with event: UIEvent) {
        super.touchesCancelled(touches, with: event)
        failIfOver(event)
    }

    private func failIfOver(_ event: UIEvent) {
        let left = event.touches(for: self)?.contains { $0.phase != .ended && $0.phase != .cancelled } ?? false
        if !left { state = .failed }
    }

    /// After every touch, however it ended.
    override func reset() {
        super.reset()
        guard isDown else { return }
        isDown = false
        up()
    }

    override func canPrevent(_ other: UIGestureRecognizer) -> Bool { false }
    override func canBePrevented(by other: UIGestureRecognizer) -> Bool { false }
}

private struct KeepsHeight: ViewModifier {
    let id: String
    let open: String
    let grows: Bool
    @Environment(\.listHold) private var hold
    /// As it was laid out last.
    @State private var seen: ListHold.RowHeight?

    private var kept: CGFloat? {
        guard let hold, hold.isHeld else { return nil }
        return [hold.height(id), seen].compactMap { $0 }.first { $0.open == open }?.height
    }

    func body(content: Content) -> some View {
        let kept = self.kept
        content
            .frame(minHeight: kept, maxHeight: grows ? nil : kept, alignment: .top)
            .clipShape(RowClip(isOn: kept != nil && !grows))
            .onGeometryChange(for: CGFloat.self) { $0.size.height } action: { height in
                seen = ListHold.RowHeight(open: open, height: height)
                if hold?.height(id) != nil { hold?.keep(seen, of: id) }
            }
            .onDisappear { hold?.keep(seen, of: id) }
    }
}

/// Cuts what a held row has no room for, at its lower edge only: its buttons stand out of it a little.
private struct RowClip: Shape {
    let isOn: Bool

    func path(in rect: CGRect) -> Path {
        let out: CGFloat = isOn ? 20 : 10000
        return Path(CGRect(x: rect.minX - out, y: rect.minY - out, width: rect.width + 2 * out, height: rect.height + (isOn ? out : 2 * out)))
    }
}

private struct TellsInView: ViewModifier {
    let key: String
    let hold: ListHold
    /// Of this view: a row that changes its section is drawn anew before the old one goes.
    @State private var token = UUID()
    @State private var height: Double = 0

    func body(content: Content) -> some View {
        content
            .onGeometryChange(for: Double.self) { $0.size.height.rounded() } action: { height = $0 }
            .onScrollVisibilityChange(threshold: NewQuestions.inViewShare(height: height)) { hold.row(key, token: token, visible: $0) }
            .onDisappear { hold.row(key, token: token, visible: false) }
    }
}

/// "1 needs you", over the list: a question came while the list was held, and its row is not in view.
struct NeedsYouPill: View {
    let hold: ListHold
    /// The room the list makes for it at its top.
    @Binding var room: CGFloat
    let go: (NewQuestions.Waiting) -> Void
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @ScaledMetric(relativeTo: .subheadline) private var line: CGFloat = 20
    private var height: CGFloat { max(44, line + 24) }

    var body: some View {
        let away = hold.away
        ZStack {
            if let first = away.first {
                Button { go(first) } label: {
                    HStack(spacing: 8) {
                        Image(systemName: hold.isBelow(first.key) ? "chevron.down" : "chevron.up")
                            .font(.footnote.weight(.semibold))
                            .foregroundStyle(Theme.blockedText)
                            .accessibilityHidden(true)
                        Text(NewQuestions.words(away.count))
                            .font(.subheadline.weight(.semibold))
                            .foregroundStyle(Theme.ink)
                            .fixedSize()
                    }
                    .padding(.horizontal, 16)
                    .frame(minHeight: height)
                    .background(Capsule().fill(Theme.accentSoft))
                    .overlay(Capsule().strokeBorder(Theme.blocked, lineWidth: 1))
                    .shadow(color: .black.opacity(0.12), radius: 12, y: 8)
                    .contentShape(Capsule())
                }
                .buttonStyle(.plain)
                .accessibilityIdentifier("flock.needsYou")
                .transition(reduceMotion ? .opacity : .opacity.combined(with: .offset(y: -8)))
            }
        }
        .padding(.top, 10)
        .accessibilityElement(children: .contain) // or it gets the list's identifier
        .animation(Theme.ease(reduceMotion: reduceMotion), value: away.isEmpty)
        .onChange(of: away.count) { was, count in
            if count > was { AccessibilityNotification.Announcement(NewQuestions.words(count)).post() }
        }
        // Only the top of the list is pushed down by it, and never under a finger.
        .onChange(of: [hold.isHeld, away.isEmpty], initial: true) {
            if !hold.isHeld { room = away.isEmpty ? 0 : height + 10 }
        }
    }
}

extension TimelineSchedule where Self == PeriodicTimelineSchedule {
    /// Ticks as the minutes since `since` turn, so that every place that says how long says it alike.
    static func minutes(since: Date?) -> PeriodicTimelineSchedule {
        .periodic(from: Agent.minuteTicks(since: since.map { $0.addingTimeInterval(-DemoClock.offset) }, now: .now), by: 60)
    }
}
