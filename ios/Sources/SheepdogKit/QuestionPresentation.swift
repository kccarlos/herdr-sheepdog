import Foundation

/// How the open questions float above the capsule: the cards themselves
/// (`inline`), or one bar, "codex asked · Answer", that opens them in a
/// sheet (`compact`). On an agent's page at the accessibility sizes a card can
/// also keep Yes and No under a question that scrolls (`pinned`). The rule lives here, in one function, and is
/// documented in dev/design/0010-conversation-timeline.md ("When a
/// question goes compact"). The view measures; this decides.
public enum QuestionPresentation: Equatable, Sendable {
    case inline
    case compact
    case pinned

    /// What the decision is made from, all measured by SwiftUI at the
    /// current width and text size.
    public struct Input: Equatable, Sendable {
        /// Each open card's natural height in the inline layout, its
        /// question cut to `QuestionPresentation.questionLines` lines (so
        /// "More", a spinner or an answer never changes it); 0 while a
        /// card is not measured yet.
        public var cardHeights: [Double]
        /// The gap between two stacked cards.
        public var spacing: Double
        /// The height the screen gives the conversation and everything
        /// over it: the host's safe area above the keyboard, measured on
        /// its root view, outside the floating stack, so the cards' own
        /// size never feeds back into it. 0 when not measured.
        public var area: Double
        /// Dynamic Type at accessibility 3 or larger.
        public var largestText: Bool
        /// Each card's height with the fewest lines of its change; as `cardHeights` where it shows none.
        public var leastHeights: [Double]
        /// What the page has left for the card, with its other parts taken off. Nil where the
        /// host only gives its share of `area`, and no card is pinned.
        public var room: Double?
        /// The least height of a card with Yes and No under its scrolling question; 0 when it has no such pair.
        public var pinnedHeight: Double
        /// The user is in the middle of it: the sheet is open, or an
        /// answer is in flight or just landed. Nothing changes under them.
        public var held: Bool
        /// One of them is about a change to a file, shown or not.
        public var showsEdit: Bool

        public init(cardHeights: [Double], spacing: Double = 8, area: Double, largestText: Bool = false, held: Bool = false, showsEdit: Bool = false,
                    leastHeights: [Double]? = nil, room: Double? = nil, pinnedHeight: Double = 0) {
            self.cardHeights = cardHeights
            self.leastHeights = leastHeights ?? cardHeights
            self.room = room
            self.pinnedHeight = pinnedHeight
            self.spacing = spacing
            self.area = area
            self.largestText = largestText
            self.held = held
            self.showsEdit = showsEdit
        }

        /// The stacked cards' natural height.
        public var natural: Double { stacked(cardHeights) }
        /// The same with the fewest lines of each change.
        public var least: Double { stacked(leastHeights) }

        private func stacked(_ heights: [Double]) -> Double {
            heights.reduce(0, +) + spacing * Double(max(0, heights.count - 1))
        }

        /// The most height the inline cards may take here.
        public var limit: Double {
            min(QuestionPresentation.budget(area: area, showsEdit: showsEdit), room ?? .infinity)
        }

        /// How many points of a change's lines have to go for the answers to stay in view.
        public var give: Double { area > 0 ? max(0, natural - limit) : 0 }
    }

    /// The share of `area` the inline cards may take: about the old cap
    /// (half the screen), so everything that fitted before still floats,
    /// and the rest of the safe area keeps the capsule and the latest
    /// lines of the conversation in view. Measured on an iPhone in portrait
    /// at the default text size (dev/design/0010-conversation-timeline.md
    /// §15): Codex's three-option command approval, the most common
    /// prompt, stays inline; a question whose options carry descriptions
    /// goes to the sheet.
    public static let budgetShare = 0.55

    /// The share for a change to a file: its lines and every answer are in view at
    /// once. What is talked about stands in the lines.
    public static let editShare = 0.8

    /// Hysteresis: back from compact to inline only once the cards fit in
    /// this share of the budget, so a size near the line (the keyboard,
    /// a rotation, a timer's text) does not flip the screen back and forth.
    public static let returnShare = 0.85

    /// The inline card shows this many lines of the question, then a fade
    /// and "More".
    public static let questionLines = 3

    /// The most height the inline cards may take in `area`.
    public static func budget(area: Double, showsEdit: Bool = false) -> Double { area * (showsEdit ? editShare : budgetShare) }

    /// The presentation for `input`, given the one on screen (nil before
    /// the first decision).
    ///
    /// - Accessibility 3 and larger: always compact (the cards would cover
    ///   the screen and the bar is the larger target), but for a host that knows its `room`.
    /// - Held (the sheet is open, an answer in flight): what is on screen.
    /// - Not measured yet (no area, or a card without a height): what is
    ///   on screen, inline at first.
    /// - Otherwise inline when the stacked cards, with the fewest lines of a
    ///   change, fit the limit (or, coming back from another, `returnShare` of it).
    /// - Else pinned, where the question with Yes and No fits the room.
    public static func decide(_ input: Input, current: QuestionPresentation?) -> QuestionPresentation {
        if input.cardHeights.isEmpty { return current ?? .inline }
        if input.largestText, input.room == nil { return .compact }
        if input.held, let current { return current }
        if input.area <= 0 || input.cardHeights.contains(where: { $0 <= 0 }) { return current ?? .inline }
        var limit = input.limit
        if let current, current != .inline { limit *= returnShare }
        if input.least <= limit { return .inline }
        if let room = input.room, input.pinnedHeight > 0, input.pinnedHeight <= room { return .pinned }
        return .compact
    }
}
