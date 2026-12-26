import Foundation
import Observation
import os

/// Which of the conversation's rows are on screen, so that a page with
/// messages and nothing drawn (seen twice, never reproduced on demand) leaves
/// a trace. Only `isEmpty` is observed: a row coming or going must not redraw
/// the list.
@MainActor
@Observable
public final class RowsOnScreen {
    public private(set) var isEmpty = true
    @ObservationIgnored private var ids: Set<String> = []
    /// A blank is recorded and the rows have not been seen since.
    @ObservationIgnored public private(set) var recorded = false

    public init() {}

    /// How many rows SwiftUI says are on screen.
    public var count: Int { ids.count }

    /// Whether a list is one to judge: tall enough to hold a row, with
    /// messages to show. Not whether it scrolls: see `blankWatch`.
    public static func canLookBlank(hasMessages: Bool, listHeight: CGFloat) -> Bool {
        hasMessages && listHeight > 160
    }

    /// No row on screen, or the list stands past its end. The second is read
    /// from the UIKit scroll view: SwiftUI then still reports rows on screen.
    public static func looksBlank(rowsOnScreen: Int, offset: CGFloat?, contentHeight: CGFloat?) -> Bool {
        if rowsOnScreen == 0 { return true }
        guard let offset, let contentHeight else { return false }
        return offset >= contentHeight
    }

    public func set(_ id: String, visible: Bool) {
        if visible { ids.insert(id) } else { ids.remove(id) }
        if isEmpty != ids.isEmpty { isEmpty = ids.isEmpty }
    }

    /// True once for each time the page goes blank: not again until it has
    /// been found not blank.
    public func takeBlank(_ blank: Bool) -> Bool {
        guard blank else {
            recorded = false
            return false
        }
        guard !recorded else { return false }
        recorded = true
        return true
    }
}

/// The line a blank conversation leaves in the device's log: how many times it
/// has happened on this install and the app's version, nothing of the
/// conversation.
public enum BlankConversationLog {
    private static let countKey = "sheepdog.blankConversationCount"

    @discardableResult
    public static func record(version: String, defaults: UserDefaults = .standard) -> String {
        let count = defaults.integer(forKey: countKey) + 1
        defaults.set(count, forKey: countKey)
        let line = "blank conversation: count \(count), app \(version)"
        // At error level, so the system keeps it on disk.
        SheepdogLog.session.error("\(line, privacy: .public)")
        return line
    }
}
