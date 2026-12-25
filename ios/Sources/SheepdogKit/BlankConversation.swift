import Foundation
import os

/// Which of the conversation's rows are on screen, so that a page with
/// messages and nothing drawn (seen twice, never reproduced on demand) leaves
/// a trace. Not observed: a row coming or going must not redraw the list.
@MainActor
public final class RowsOnScreen {
    private var ids: Set<String> = []
    private var recorded = false

    public init() {}

    public var isEmpty: Bool { ids.isEmpty }

    /// Whether the list looks blank: at rest, tall enough to hold a row, with
    /// messages to show and none of them on screen.
    public static func looksBlank(noRowOnScreen: Bool, hasMessages: Bool, scrolling: Bool, listHeight: CGFloat) -> Bool {
        noRowOnScreen && hasMessages && !scrolling && listHeight > 160
    }

    public func set(_ id: String, visible: Bool) {
        if visible {
            ids.insert(id)
            recorded = false
        } else {
            ids.remove(id)
        }
    }

    /// True once for each time the page goes blank.
    public func takeBlank() -> Bool {
        guard isEmpty, !recorded else { return false }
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
