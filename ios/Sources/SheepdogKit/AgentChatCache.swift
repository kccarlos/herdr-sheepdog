import Foundation

/// What the phone remembers of an agent's chat, to read while its computer cannot be reached.
public struct KeptChat: Codable, Equatable, Sendable {
    /// The newest so many items, without their pictures.
    public static let most = 100

    public var place: OutboxPlace
    /// When the computer last answered for this chat.
    public var asOf: Date
    public var items: [AgentChatItem]

    public init(place: OutboxPlace, asOf: Date, items: [AgentChatItem]) {
        self.place = place
        self.asOf = asOf
        self.items = items.suffix(Self.most).map {
            var item = $0
            item.images = []
            return item
        }
    }
}

/// One file for each of the agents opened last. The words can be private: only readable while the phone
/// is unlocked, in no backup, gone after 14 days, and with their computer.
public final class AgentChatCache: @unchecked Sendable {
    static let agents = 20
    static let bytes = 5 * 1024 * 1024
    public static let maxAge: TimeInterval = 14 * 24 * 60 * 60

    private let directory: URL
    private let now: @Sendable () -> Date
    /// Everything on the disk happens here, in order: a chat that is being written cannot come back after
    /// its computer was removed.
    private let disk = DispatchQueue(label: "sheepdog.agent-chat-cache")

    public init(directory: URL, now: @escaping @Sendable () -> Date = { Date() }) {
        self.directory = directory
        self.now = now
    }

    /// Application Support/AgentChats.
    public static var standardDirectory: URL? { KeptFiles.folder("AgentChats") }

    /// The chat of exactly this agent: an earlier one in its pane had another.
    public func load(_ place: OutboxPlace) -> KeptChat? {
        disk.sync {
            guard let data = try? PrivateFile.read(file(place)), let kept = try? KeptFiles.decoder.decode(KeptChat.self, from: data),
                  kept.place == place, now().timeIntervalSince(kept.asOf) < Self.maxAge else { return nil }
            return kept
        }
    }

    public func save(_ chat: KeptChat) {
        disk.async { [self] in
            guard let data = try? KeptFiles.encoder.encode(chat), data.count <= Self.bytes else { return }
            try? PrivateFile.write(data, to: file(chat.place))
            tidy()
        }
    }

    public func forget(computer: String) {
        disk.async { [self] in try? FileManager.default.removeItem(at: folder(computer)) }
    }

    /// What is too old goes, also without anything new. At the start of the app.
    public func clean() { disk.async { [self] in tidy() } }

    /// Everything asked for has happened, for the tests and before the app is suspended.
    public func flush() { disk.sync {} }

    private func folder(_ computer: String) -> URL {
        directory.appendingPathComponent(KeptFiles.name(computer), isDirectory: true)
    }

    private func file(_ place: OutboxPlace) -> URL {
        folder(place.computer).appendingPathComponent(KeptFiles.name(place.paneID) + ".json")
    }

    /// The agents opened last, as far as they fit.
    private func tidy() {
        let manager = FileManager.default
        let keys: Set<URLResourceKey> = [.contentModificationDateKey, .fileSizeKey]
        var files: [(url: URL, at: Date, size: Int)] = []
        for folder in (try? manager.contentsOfDirectory(at: directory, includingPropertiesForKeys: nil)) ?? [] {
            for url in (try? manager.contentsOfDirectory(at: folder, includingPropertiesForKeys: Array(keys))) ?? [] {
                guard let values = try? url.resourceValues(forKeys: keys), let at = values.contentModificationDate else { continue }
                files.append((url, at, values.fileSize ?? 0))
            }
        }
        files.sort { $0.at > $1.at }
        var size = 0
        for (i, file) in files.enumerated() {
            size += file.size
            if i >= Self.agents || size > Self.bytes || now().timeIntervalSince(file.at) >= Self.maxAge { try? manager.removeItem(at: file.url) }
        }
    }
}

/// What the caches share.
enum KeptFiles {
    static func folder(_ name: String) -> URL? {
        let base = try? FileManager.default.url(for: .applicationSupportDirectory, in: .userDomainMask, appropriateFor: nil, create: true)
        return base?.appendingPathComponent(name, isDirectory: true)
    }

    /// An id as the name of a file, each with its own: what is not plain is written as its number.
    static func name(_ id: String) -> String {
        id.unicodeScalars.map { ("a" ... "z").contains($0) || ("0" ... "9").contains($0) || $0 == "-" ? String($0) : "_\(String($0.value, radix: 16))_" }.joined()
    }

    /// Dates as the daemon writes them, which is how a chat item reads its own.
    static let encoder = ConversationCache.encoder
    static var decoder: JSONDecoder { DaemonClient.decoder }
}
