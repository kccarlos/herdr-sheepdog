import SheepdogKit
import SwiftUI

/// What a card does with its row beside the swipe: the items of its long press, and
/// VoiceOver's action.
struct RowMoveOffer {
    let move: RowMove
    let name: String
    /// Puts away, or opens the times.
    let begin: () -> Void
    let putAway: () -> Void
    let putOff: (Date) -> Void
}

private struct RowMoveOfferKey: EnvironmentKey {
    static let defaultValue: RowMoveOffer? = nil
}

extension EnvironmentValues {
    /// The swipe this card lies in offers this (`SwipeRow`); nil where nothing can be moved.
    var rowMoveOffer: RowMoveOffer? {
        get { self[RowMoveOfferKey.self] }
        set { self[RowMoveOfferKey.self] = newValue }
    }
}

/// Where the row stands that is open, for the list around it.
private struct OpenRowKey: PreferenceKey {
    static let defaultValue: Anchor<CGRect>? = nil
    static func reduce(value: inout Anchor<CGRect>?, nextValue: () -> Anchor<CGRect>?) { value = value ?? nextValue() }
}

/// All of a list but the row that stands open.
private struct AroundRow: Shape {
    let row: CGRect?

    func path(in rect: CGRect) -> Path {
        var path = Path(rect)
        if let row { path.addRect(row) }
        return path
    }
}

extension View {
    /// On what a list scrolls: while a row stands open, the first tap on anything else
    /// closes it, and does nothing else. The list still scrolls.
    func closesOpenRow(_ moves: RowMoves?) -> some View {
        overlayPreferenceValue(OpenRowKey.self) { row in
            if let moves, moves.open != nil {
                GeometryReader { area in
                    Color.clear
                        .contentShape(AroundRow(row: row.map { area[$0] }), eoFill: true)
                        .onTapGesture { moves.open = nil }
                }
                .accessibilityHidden(true)
            }
        }
    }

    /// On the list itself, for the empty space under its rows.
    func closesOpenRowBelow(_ moves: RowMoves?) -> some View {
        gesture(TapGesture().onEnded { moves?.open = nil }, isEnabled: moves?.open != nil)
    }
}

/// A row that swipes to the left: one grey button, Put away or Later. The list is a
/// `ScrollView`, so the gesture is its own, in one place for every list.
///
/// Under it lie the answers of a question. A touch that moved more than 10 pt, in any
/// direction, never answers, also when it returns to the button (`RowSwipe`): the
/// card asks `touch` before it sends, the user's own words are held here, and its answers
/// are pale and dead while the row moves or stands open.
struct SwipeRow<Card: View>: View {
    let agent: Agent
    /// Nil for the current computer.
    var computer: String?
    /// Who gets VoiceOver once this row has left.
    var next: () -> String? = { nil }
    @ViewBuilder let card: (RowTouch) -> Card

    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.ownWords) private var ownWords
    /// The whole list waits (`RowMoves.hold`).
    @Environment(\.answersWait) private var answersWait
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @State private var touch = RowTouch()
    @State private var swipe = RowSwipe()
    @State private var width: CGFloat = 0
    @State private var choosesTime = false
    /// Nil again when the finger leaves, and when the list takes the touch.
    @GestureState private var finger: CGSize? = nil

    private var key: String { RowMoves.key(agent.paneID, computer) }
    private var move: RowMove? { model.rowMove(agent, computer: computer) }
    private var animation: Animation { Theme.ease(reduceMotion: reduceMotion) }

    var body: some View {
        let move = move
        card(touch)
            .environment(\.answersWait, answersWait || swipe.moved || swipe.isOpen || model.rowMoves.open != nil)
            .environment(\.ownWords, ownWords.map(held))
            .environment(\.rowMoveOffer, move.map(offer))
            .offset(x: swipe.offset)
            .background(alignment: .trailing) {
                if let move, swipe.offset < 0 || choosesTime { button(move) }
            }
            .onGeometryChange(for: CGFloat.self) { $0.size.width } action: { width = $0 }
            .overlay {
                // The list takes the taps beside this row (`closesOpenRow`), this those on its card.
                if swipe.isOpen {
                    Color.clear
                        .contentShape(Rectangle())
                        .onTapGesture { model.rowMoves.open = nil }
                        .padding(.trailing, CGFloat(RowSwipe.button))
                        .accessibilityHidden(true)
                }
            }
            .anchorPreference(key: OpenRowKey.self, value: .bounds) { swipe.isOpen ? $0 : nil }
            .simultaneousGesture(drag, isEnabled: move != nil)
            .onChange(of: finger) { was, now in
                if was != nil, now == nil { lifted() } // also when the list took the touch
            }
            .onChange(of: model.rowMoves.open) { _, open in
                if open != key, swipe.isOpen { withAnimation(animation) { swipe.close() } }
            }
            .onChange(of: move) { _, move in
                if move == nil { reset() }
            }
            .onChange(of: choosesTime) { _, shown in
                if !shown { reset() }
            }
            .onDisappear { if model.rowMoves.open == key { model.rowMoves.open = nil } }
    }

    private var drag: some Gesture {
        DragGesture(minimumDistance: RowSwipe.slop, coordinateSpace: .global)
            .updating($finger) { value, finger, _ in finger = value.translation }
            .onChanged { dragged($0) }
            .onEnded { value in
                // A fast flick can be over before `finger` was ever drawn, or `finger` was first
                // and the touch has counted.
                guard touch.drag.ends(from: value.startLocation) else { return rests() }
                dragged(value)
                lifted()
            }
    }

    private func dragged(_ value: DragGesture.Value) {
        touch.drag.drags(from: value.startLocation)
        let before = swipe.isThrough(width: width)
        swipe.drag(x: value.translation.width, y: value.translation.height)
        if swipe.isThrough(width: width) != before { Haptics.tap() }
    }

    /// Once for each touch, whichever of its two ends comes first.
    private func lifted() {
        guard touch.drag.leaves() else { return }
        let end = withAnimation(animation) { swipe.end(width: width) }
        model.rowMoves.open = end == .open ? key : nil
        if end == .through, let move { begin(move) }
        rests()
    }

    private func rests() {
        let mark = touch.drag.mark
        Task {
            // A button's own action can come after the finger has left.
            try? await Task.sleep(for: .milliseconds(300))
            if touch.drag.rest(mark) { swipe.rest() }
        }
    }

    private func reset() {
        withAnimation(animation) { swipe.close() }
        choosesTime = false
        if model.rowMoves.open == key { model.rowMoves.open = nil }
    }

    /// The user's own words are an answer too.
    private func held(_ words: OwnWordsSender) -> OwnWordsSender {
        OwnWordsSender(drafts: words.drafts) { [touch] question in
            if !touch.moved { words.send(question) }
        }
    }

    private func offer(_ move: RowMove) -> RowMoveOffer {
        RowMoveOffer(move: move, name: agent.displayName, begin: { begin(move) }, putAway: putAway, putOff: putOff)
    }

    /// Put away happens at once; Later asks for the time.
    private func begin(_ move: RowMove) {
        switch move {
        case .putAway: putAway()
        case .later: choosesTime = true
        }
    }

    private func putAway() { leave { model.putAway(agent, computer: computer) } }
    private func putOff(_ until: Date) { leave { model.putOff(agent, until: until, computer: computer) } }

    private func leave(_ change: () -> Void) {
        let after = next()
        reset()
        change()
        model.rowMoves.voiceOver = after
    }

    private func button(_ move: RowMove) -> some View {
        Button { begin(move) } label: {
            VStack(spacing: 6) {
                Image(systemName: move.symbol).font(.system(size: 18, weight: .medium))
                Text(move.title)
                    .font(.footnote.weight(.semibold))
                    .multilineTextAlignment(.center)
                    .minimumScaleFactor(0.7)
            }
            .foregroundStyle(Theme.ink)
            .dynamicTypeSize(...DynamicTypeSize.xxxLarge)
            .frame(width: RowSwipe.button)
            .frame(maxHeight: .infinity)
            .background(RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous).fill(Theme.bubble))
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .popover(isPresented: $choosesTime, arrowEdge: .trailing) {
            LaterTimesList(name: agent.displayName) { putOff($0) }
                .presentationCompactAdaptation(dynamicTypeSize.isAccessibilitySize ? .sheet : .popover)
        }
        .accessibilityLabel("\(move.title), \(agent.displayName)")
        .accessibilityIdentifier("flock.agent.\(agent.alias).swipe")
    }
}

/// The items of a menu: Put away, or the times of Later.
struct RowMoveItems: View {
    let offer: RowMoveOffer

    var body: some View {
        switch offer.move {
        case .putAway:
            Button(action: offer.putAway) { Label(offer.move.title, systemImage: offer.move.symbol) }
                .accessibilityIdentifier("rowMove.putAway")
        case .later:
            Menu {
                Section(LaterWords.keepsWaiting(offer.name)) { LaterTimeButtons(pick: offer.putOff) }
            } label: {
                Label(offer.move.title, systemImage: offer.move.symbol)
            }
            .accessibilityIdentifier("rowMove.later")
        }
    }
}

/// The times as items of a menu, each with its clock time.
struct LaterTimeButtons: View {
    let pick: (Date) -> Void

    var body: some View {
        ForEach(LaterTime.choices(from: Date())) { time in
            Button { pick(time.until) } label: {
                Text(time.title)
                Text(time.until.appFormatted(date: .omitted, time: .shortened))
            }
            .accessibilityIdentifier("later.\(time.id)")
        }
    }
}

/// The times beside the button of a swipe; a sheet at the largest text.
struct LaterTimesList: View {
    let name: String
    let pick: (Date) -> Void
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 0) {
                if dynamicTypeSize.isAccessibilitySize {
                    Text(LaterWords.later).font(.headline).foregroundStyle(Theme.ink).accessibilityAddTraits(.isHeader).padding([.horizontal, .top], 16)
                }
                Text(LaterWords.keepsWaiting(name))
                    .font(.footnote)
                    .foregroundStyle(Theme.muted)
                    .fixedSize(horizontal: false, vertical: true)
                    .padding(.horizontal, 16)
                    .padding(.vertical, 12)
                ForEach(LaterTime.choices(from: Date())) { time in
                    Rectangle().fill(Theme.line).frame(height: 1)
                    Button { pick(time.until) } label: { row(time) }
                        .buttonStyle(.plain)
                        .accessibilityIdentifier("later.\(time.id)")
                }
            }
        }
        .scrollBounceBehavior(.basedOnSize)
        .frame(minWidth: dynamicTypeSize.isAccessibilitySize ? nil : 290)
        .presentationBackground(Theme.card)
    }

    private func row(_ time: LaterTime) -> some View {
        let clock = Text(time.until.appFormatted(date: .omitted, time: .shortened)).font(.subheadline).foregroundStyle(Theme.muted)
        return HStack(spacing: 12) {
            Image(systemName: "clock").foregroundStyle(Theme.muted).accessibilityHidden(true)
            if dynamicTypeSize.isAccessibilitySize {
                VStack(alignment: .leading, spacing: 2) { Text(time.title); clock }
                Spacer(minLength: 0)
            } else {
                Text(time.title)
                Spacer(minLength: 12)
                clock
            }
        }
        .font(.body)
        .foregroundStyle(Theme.ink)
        .padding(.horizontal, 16)
        .frame(minHeight: 46)
        .contentShape(Rectangle())
        .accessibilityElement(children: .combine)
    }
}

/// The ⋯ of a question's card in the conversation: from a notification one lands there.
struct LaterCardMenu: View {
    let name: String
    let pick: (Date) -> Void

    var body: some View {
        Menu {
            Section(LaterWords.keepsWaiting(name)) { LaterTimeButtons(pick: pick) }
        } label: {
            Image(systemName: "ellipsis")
                .font(.system(size: 16, weight: .semibold))
                .foregroundStyle(Theme.muted)
                .frame(width: 44, height: 44)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .padding(.vertical, -12)
        .padding(.trailing, -10)
        .accessibilityLabel("Later, \(name)")
        .accessibilityIdentifier("question.later")
    }
}
