import Foundation

/// What stands on a card: the question, and the change it is about. Another
/// change under the same question is something else to answer.
public struct SettleMark: Hashable, Sendable {
    public var id: String
    /// `PendingEdit.hash` and its state.
    public var hash: String?
    public var state: String?
    /// The lines as they are drawn: they move when the file does, under the same hash.
    public var lines: String?

    public init(id: String, hash: String? = nil, state: String? = nil, lines: String? = nil) {
        self.id = id
        self.hash = hash
        self.state = state
        self.lines = lines
    }

    public init(_ question: PendingAction) {
        self.init(id: question.id, hash: question.edit?.hash, state: question.edit?.state.rawValue, lines: question.edit?.head)
    }
}

/// A card takes no touch until what it shows has stood still for a while: it can
/// rise, or change, under a finger that is on its way.
public struct Settling: Equatable, Sendable {
    public static let milliseconds = 500

    private var stood: SettleMark?

    public init() {}

    /// Another mark came up, or the same one came back: from the start.
    public mutating func begin() { stood = nil }

    /// `mark` has stood for `milliseconds`.
    public mutating func stand(_ mark: SettleMark) { stood = mark }

    public func waits(for mark: SettleMark) -> Bool { stood != mark }
}
