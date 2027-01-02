import Foundation

/// The one order of the open questions: oldest first over all computers, by
/// when the question came. The cards, "1 of 3", the line after an answer
/// (`AfterAnswer`), the banner and the voice all name the same agent.
public enum QuestionOrder {
    /// A question without a time (an older daemon) goes last, in the order it
    /// came: `questions` arrives oldest first from `/api/state`.
    public static func oldestFirst<Q>(_ questions: [Q], asked: (Q) -> Date?) -> [Q] {
        // `sorted` may change the order of equals; "1 of 2" must not jump.
        questions.enumerated().sorted { a, b in
            switch (asked(a.element), asked(b.element)) {
            case let (x?, y?) where x != y: return x < y
            case (_?, nil): return true
            case (nil, _?): return false
            default: return a.offset < b.offset
            }
        }.map(\.element)
    }

    /// The questions the conversation floats: every open one, plus the
    /// voice's own while it shows how it ended (answered, gone), in front.
    public static func floating(open: [PendingAction], voice: PendingAction?, voiceSettled: Bool) -> [PendingAction] {
        guard let voice, voiceSettled, !open.contains(where: { $0.id == voice.id }) else { return open }
        return [voice] + open
    }

    /// The rows that fold to a pointer while their question floats: the
    /// union over every open question (`QuestionFocus`).
    public static func pointerRowIDs(rows: [TimelineRow], open: [PendingAction]) -> Set<String> {
        open.reduce(into: Set<String>()) { ids, q in
            ids.formUnion(QuestionFocus.pointerRowIDs(rows: rows, pending: q))
        }
    }
}
