import Foundation

/// The silent push that takes an answered question off this phone
/// (`dev/reference/push.md`, "A question that was answered").
public enum SilentPush {
    /// Off until a real iPhone has shown that such a push wakes the app in the
    /// background, and how late. The daemon has the same switch (`silentPushes`
    /// in internal/push/settled.go); turn both on together. Off, the app does not
    /// ask for these pushes, ignores one that comes, and no alert says
    /// "Already answered."
    public static let isOn = false
}

/// What the silent push says: these questions of this computer are settled.
public struct SettledPush: Equatable, Sendable {
    public var pendingIDs: Set<String>
    public var needsYou: Int
    /// When the computer counted, in milliseconds since 1970.
    public var at: Int64
    public var computer: String

    public init(pendingIDs: Set<String>, needsYou: Int, at: Int64, computer: String) {
        self.pendingIDs = pendingIDs
        self.needsYou = needsYou
        self.at = at
        self.computer = computer
    }

    /// From a remote notification: sealed in `e2e` through the relay, as
    /// `sheepdog` straight from Apple. Nil for anything else, and when no key
    /// opens it.
    public init?(userInfo: [AnyHashable: Any], keys: [Data]) {
        let said: [String: Any]?
        if let e2e = userInfo["e2e"] as? [String: Any] {
            guard let c = e2e["c"] as? String, let n = e2e["n"] as? String else { return nil }
            said = keys.lazy.compactMap { try? PushE2E.open(ciphertext: c, nonce: n, key: $0) }.first
        } else {
            said = userInfo["sheepdog"] as? [String: Any]
        }
        guard let said, said["kind"] as? String == "settled",
              let ids = said["pending_ids"] as? [String],
              let count = (said["needs_you"] as? NSNumber)?.intValue,
              let at = (said["at"] as? NSNumber)?.int64Value,
              let computer = said["computer"] as? String, !computer.isEmpty
        else { return nil }
        self.init(pendingIDs: Set(ids), needsYou: count, at: at, computer: computer)
    }

    /// Whether a delivered alert is about one of these questions.
    public func settles(pendingID: String?, computer: String?) -> Bool {
        guard let pendingID, computer == self.computer else { return false }
        return pendingIDs.contains(pendingID)
    }
}

/// The questions that were settled in the last day, for an alert that comes
/// after its silent push. Only the app writes the file, the extension reads it;
/// it holds ids and times, as readable as the numbers.
public struct SettledQuestions: Sendable {
    private let folder: URL?

    public init(folder: URL? = NeedsYouStore.sharedFolder("Settled")) {
        self.folder = folder
    }

    public func add(_ push: SettledPush, now: Date = Date()) {
        guard let file else { return }
        let oldest = NeedsYouStore.milliseconds(now.addingTimeInterval(-NeedsYouStore.lifetime))
        var all = read().filter { $0.value >= oldest }
        for id in push.pendingIDs { all[Self.key(id, push.computer)] = NeedsYouStore.milliseconds(now) }
        guard let data = try? JSONEncoder().encode(all) else { return }
        _ = NeedsYouStore.write(data, to: file)
    }

    public func contains(pendingID: String, computer: String) -> Bool { read()[Self.key(pendingID, computer)] != nil }

    private var file: URL? { folder?.appendingPathComponent("questions") }

    private func read() -> [String: Int64] {
        guard let file, let data = try? Data(contentsOf: file) else { return [:] }
        return (try? JSONDecoder().decode([String: Int64].self, from: data)) ?? [:]
    }

    private static func key(_ id: String, _ computer: String) -> String { "\(computer)|\(id)" }
}
