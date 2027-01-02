import Foundation

// The change a question is about (dev/reference/ws-contract.md "The edit",
// feature `pending-edit`).

/// `edit` of a question.
public struct PendingEdit: Codable, Equatable, Sendable {
    public static let feature = "pending-edit"

    public enum State: String, Codable, Equatable, Sendable {
        /// It is being read: nothing can be answered yet.
        case reading
        case shown
        /// A file is not shown, or something in it is hidden.
        case partly
        /// Sheepdog cannot see it.
        case unknown

        /// A state from a newer daemon is one this app cannot show.
        public init(from decoder: Decoder) throws {
            self = State(rawValue: try decoder.singleValueContainer().decode(String.self)) ?? .unknown
        }
    }

    public struct File: Codable, Equatable, Sendable {
        public enum State: String, Codable, Equatable, Sendable {
            case shown
            /// It may hold passwords: no lines.
            case sensitive
            case binary

            /// One this app does not know has no lines to show.
            public init(from decoder: Decoder) throws {
                self = State(rawValue: try decoder.singleValueContainer().decode(String.self)) ?? .sensitive
            }
        }

        public var path: String
        /// As in Changes: `modified`, `added`, `deleted` or `renamed`.
        public var status: String
        public var state: State
        public var masked: Bool
        public var added: Int
        public var deleted: Int
        /// Only from `GET /api/pending/{id}/edit`, and only when shown.
        public var diff: String?
        /// The change is longer than `diff`.
        public var truncated: Bool?

        public init(path: String, status: String = "modified", state: State = .shown, masked: Bool = false,
                    added: Int = 0, deleted: Int = 0, diff: String? = nil, truncated: Bool? = nil) {
            self.path = path
            self.status = status
            self.state = state
            self.masked = masked
            self.added = added
            self.deleted = deleted
            self.diff = diff
            self.truncated = truncated
        }
    }

    public var state: State
    /// Names the change; nil for `reading` and `unknown`.
    public var hash: String?
    public var added: Int
    public var deleted: Int
    public var files: [File]
    /// The start of the one file's change, in whole lines (unified diff).
    public var head: String?
    /// The changed lines in `head`.
    public var headLines: Int
    /// `head` is all of the change.
    public var whole: Bool
    /// `transcript` or `screen`; not shown.
    public var source: String?

    enum CodingKeys: String, CodingKey {
        case state, hash, added, deleted, files, head, whole, source
        case headLines = "head_lines"
    }

    public init(state: State, hash: String? = nil, added: Int = 0, deleted: Int = 0, files: [File] = [],
                head: String? = nil, headLines: Int = 0, whole: Bool = false, source: String? = nil) {
        self.state = state
        self.hash = hash
        self.added = added
        self.deleted = deleted
        self.files = files
        self.head = head
        self.headLines = headLines
        self.whole = whole
        self.source = source
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        state = try c.decode(State.self, forKey: .state)
        hash = try c.decodeIfPresent(String.self, forKey: .hash)
        added = try c.decodeIfPresent(Int.self, forKey: .added) ?? 0
        deleted = try c.decodeIfPresent(Int.self, forKey: .deleted) ?? 0
        files = (try? c.decodeIfPresent([File].self, forKey: .files)) ?? [] // an event has their number
        head = try c.decodeIfPresent(String.self, forKey: .head)
        headLines = try c.decodeIfPresent(Int.self, forKey: .headLines) ?? 0
        whole = try c.decodeIfPresent(Bool.self, forKey: .whole) ?? false
        source = try c.decodeIfPresent(String.self, forKey: .source)
    }
}

/// `GET /api/pending/{id}/edit`: the whole change.
public struct PendingEditFull: Codable, Equatable, Sendable {
    public var hash: String?
    public var files: [PendingEdit.File]

    public init(hash: String? = nil, files: [PendingEdit.File]) {
        self.hash = hash
        self.files = files
    }
}
