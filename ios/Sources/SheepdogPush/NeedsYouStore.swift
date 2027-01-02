import Foundation

/// The number on the app's icon: how many agents need the user, over all
/// computers of this phone. The Notification Service Extension writes what an
/// alert says, the app what it sees while it is open. One small file for each
/// computer in the App Group, with a number and a time and no name and no
/// word, readable after the first unlock since boot: an alert comes while the
/// phone is locked.
public struct NeedsYouStore: Sendable {
    public struct Entry: Codable, Equatable, Sendable {
        public var count: Int
        /// When the computer counted, in milliseconds since 1970.
        public var at: Int64

        public init(count: Int, at: Int64) {
            self.count = count
            self.at = at
        }
    }

    /// A computer that said nothing for longer counts zero.
    public static let lifetime: TimeInterval = 24 * 3600

    static let writeOptions: Data.WritingOptions = [.atomic, .completeFileProtectionUntilFirstUserAuthentication]

    private let folder: URL?

    /// `folder` is where the files lie (tests pass their own).
    public init(folder: URL? = NeedsYouStore.sharedFolder("NeedsYou")) {
        self.folder = folder
    }

    /// A folder in the App Group's container; nil without the group.
    public static func sharedFolder(_ name: String) -> URL? {
        FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: PushContentKeyStore.appGroup)?
            .appendingPathComponent("Library/Application Support/\(name)", isDirectory: true)
    }

    public static func milliseconds(_ date: Date) -> Int64 { Int64(date.timeIntervalSince1970 * 1000) }

    /// What a push says. One that was overtaken by a newer one changes nothing.
    @discardableResult
    public func record(_ count: Int, at: Int64, computer: String) -> Bool {
        if let old = entry(computer), old.at > at { return false }
        return write(Entry(count: max(0, count), at: at), computer: computer)
    }

    /// What the app itself sees on the computer now: always right, whatever the
    /// two clocks say. True when it was written.
    @discardableResult
    public func see(_ count: Int, computer: String, now: Date = Date()) -> Bool {
        let at = Self.milliseconds(now)
        if let old = entry(computer), old.count == count, abs(at - old.at) < 60000 { return false }
        return write(Entry(count: max(0, count), at: at), computer: computer)
    }

    /// The number for the icon.
    public func total(now: Date = Date()) -> Int {
        let oldest = Self.milliseconds(now.addingTimeInterval(-Self.lifetime))
        return files().compactMap(read).filter { $0.at >= oldest }.reduce(0) { $0 + $1.count }
    }

    /// Forgets every computer but these, the paired ones.
    public func keep(computers: Set<String>) {
        let names = Set(computers.compactMap { url($0)?.lastPathComponent })
        for file in files() where !names.contains(file.lastPathComponent) { try? FileManager.default.removeItem(at: file) }
    }

    public func entry(_ computer: String) -> Entry? { url(computer).flatMap(read) }

    private func files() -> [URL] {
        guard let folder else { return [] }
        return (try? FileManager.default.contentsOfDirectory(at: folder, includingPropertiesForKeys: nil)) ?? []
    }

    private func read(_ file: URL) -> Entry? {
        (try? Data(contentsOf: file)).flatMap { try? JSONDecoder().decode(Entry.self, from: $0) }
    }

    private func url(_ computer: String) -> URL? {
        guard !computer.isEmpty else { return nil }
        return computer.addingPercentEncoding(withAllowedCharacters: .alphanumerics).flatMap { folder?.appendingPathComponent($0) }
    }

    private func write(_ entry: Entry, computer: String) -> Bool {
        guard let file = url(computer), let data = try? JSONEncoder().encode(entry) else { return false }
        return Self.write(data, to: file)
    }

    /// Writes a file that is readable while the phone is locked and in no backup.
    static func write(_ data: Data, to file: URL) -> Bool {
        var folder = file.deletingLastPathComponent()
        try? FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        var values = URLResourceValues()
        values.isExcludedFromBackup = true
        try? folder.setResourceValues(values)
        return (try? data.write(to: file, options: writeOptions)) != nil
    }
}
