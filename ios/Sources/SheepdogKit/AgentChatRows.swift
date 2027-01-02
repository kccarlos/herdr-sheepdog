import CoreGraphics
import Foundation

// What the chat draws, from what it holds: pure, so folding and the hidden picture lines are tested
// without a screen.

extension AgentChatItem.Tool {
    public var symbol: String {
        switch what {
        case .run: "terminal"
        case .read: "doc.text"
        case .edit: "pencil"
        case .search: "magnifyingglass"
        case .web: "globe"
        case .agent: "person.2"
        case .ask: "questionmark.bubble"
        case .other: "wrench.and.screwdriver"
        }
    }

    /// The kind of step in a word.
    public var word: String {
        switch what {
        case .run: "Command"
        case .read: "Read"
        case .edit: "Edit"
        case .search: "Search"
        case .web: "Web"
        case .agent: "Subagent"
        case .ask: "Question"
        case .other: name.isEmpty ? "Step" : name
        }
    }

    /// The row's line.
    public var line: String { title.isEmpty ? (name.isEmpty ? word : name) : title }

    /// "Command go test, done".
    public var spoken: String {
        let what = title.isEmpty ? word : "\(word) \(title)"
        switch state {
        case .running: return "\(what), running"
        case .done: return "\(what), done"
        case .failed: return "\(what), failed"
        }
    }
}

/// An item's words as they are drawn: a message without the lines that only name its pictures, cut
/// into pieces a list can draw one at a time. Made off the main actor.
public struct AgentChatWords: Equatable, Sendable {
    public let item: AgentChatItem
    /// What the user wrote.
    public let text: String
    /// Its beginning, when it is long.
    public let head: String?
    /// What the assistant wrote.
    public let pieces: [[MarkdownRenderer.Block]]
    /// What in the assistant's words could be a file's path.
    public let paths: [String]

    static let headLines = 12, headCharacters = 520
    static let pieceBlocks = 8, pieceCharacters = 1_600

    public init(_ item: AgentChatItem) {
        self.item = item
        text = Self.withoutPictureLines(item.text ?? "", item.images)
        head = item.kind == .user ? Self.head(of: text) : nil
        let blocks = item.kind == .assistant ? MarkdownRenderer.blocks(text) : []
        pieces = Self.pieces(of: blocks)
        paths = ChatFiles.candidates(in: blocks)
    }

    /// Nil for a text that is shown whole: a little over the limit is no reason to fold.
    static func head(of text: String) -> String? {
        let lines = text.split(separator: "\n", maxSplits: headLines + 2, omittingEmptySubsequences: false)
        guard lines.count > headLines + 2 || text.count > headCharacters + 180 else { return nil }
        let start = lines.prefix(headLines).joined(separator: "\n")
        return String(start.prefix(headCharacters)).trimmed + "…"
    }

    private static func pieces(of blocks: [MarkdownRenderer.Block]) -> [[MarkdownRenderer.Block]] {
        var pieces: [[MarkdownRenderer.Block]] = []
        var piece: [MarkdownRenderer.Block] = []
        var characters = 0
        for block in blocks {
            let size = characterCount(of: block)
            if !piece.isEmpty, piece.count >= pieceBlocks || characters + size > pieceCharacters {
                pieces.append(piece)
                piece = []
                characters = 0
            }
            piece.append(block)
            characters += size
        }
        if !piece.isEmpty { pieces.append(piece) }
        return pieces
    }

    private static func characterCount(of block: MarkdownRenderer.Block) -> Int {
        switch block {
        case let .paragraph(text), let .heading(text), let .code(text): text.utf8.count
        case let .list(items): items.reduce(0) { $0 + $1.text.utf8.count }
        case let .table(table): table.rows.joined().reduce(0) { $0 + $1.utf8.count }
        case let .quote(blocks): blocks.reduce(0) { $0 + characterCount(of: $1) }
        case .image, .rule: 0
        }
    }

    /// Leaves out the lines that are only the path, or the Markdown image, of one of `pictures`:
    /// the picture is shown under the text. Lines of a code block stay.
    static func withoutPictureLines(_ text: String, _ pictures: [AgentChatItem.Picture]) -> String {
        let names = Set(pictures.map(\.name).filter { !$0.isEmpty })
        guard !names.isEmpty else { return text.trimmed }
        var inCode = false
        var kept: [String] = []
        for line in text.components(separatedBy: "\n") {
            let bare = line.trimmed
            let fence = bare.hasPrefix("```") || bare.hasPrefix("~~~")
            if fence { inCode.toggle() }
            if fence || inCode || !isPicture(bare, names) { kept.append(line) }
        }
        return kept.joined(separator: "\n").trimmed
    }

    private static func isPicture(_ line: String, _ names: Set<String>) -> Bool {
        var path = line
        if line.hasPrefix("!["), line.hasSuffix(")"), let open = line.range(of: "](") {
            path = String(line[open.upperBound...].dropLast())
            if path.contains("](") { return false } // two of them
            if let title = path.range(of: " \"") { path = String(path[..<title.lowerBound]) }
            if path.hasPrefix("<"), path.hasSuffix(">") { path = String(path.dropFirst().dropLast()) }
            return names.contains(fileName(path))
        }
        if path.count > 2, let first = path.first, let last = path.last, ["``", "\"\"", "''", "<>"].contains("\(first)\(last)") {
            path = String(path.dropFirst().dropLast())
        }
        // "See total.png" is a sentence; "/tmp/my chart.png" is a path.
        let isRooted = ["/", "~/", "./", "../", "file://"].contains { path.hasPrefix($0) } && !path.contains(" /")
        guard isRooted || !path.contains(where: { $0.isWhitespace }) else { return false }
        return names.contains(fileName(path))
    }

    private static func fileName(_ path: String) -> String {
        let name = path.split(separator: "/").last.map(String.init) ?? path
        return name.removingPercentEncoding ?? name
    }
}

/// One row of the chat.
public enum AgentChatRow: Equatable, Identifiable, Sendable {
    /// There is more above; it loads as the reader comes near.
    case older
    case time(id: String, at: Date)
    /// `isOpen` is nil for words that are shown whole.
    case user(AgentChatItem, text: String, isOpen: Bool?)
    /// A piece of the assistant's message.
    case prose(id: String, item: AgentChatItem, blocks: [MarkdownRenderer.Block], isFirst: Bool, isLast: Bool)
    case thought(AgentChatItem, isOpen: Bool)
    case tool(AgentChatItem, AgentChatItem.Tool, isOpen: Bool)
    /// Finished steps in a row, folded into a line.
    case steps(id: String, count: Int, failed: Int, isOpen: Bool)
    /// The pictures of the item above.
    case pictures(AgentChatItem)
    case notice(AgentChatItem)
    /// Sent, and not in the record yet.
    case sent(AgentChatLog.Sent)
    case working
    /// Written, and not with the computer yet (`AgentOutbox`).
    case waiting(OutboxRow)
    /// What happened in a project, between the messages of its lead.
    case project(ProjectRow)

    public var id: String {
        switch self {
        case .older: "older"
        case let .time(id, _), let .prose(id, _, _, _, _), let .steps(id, _, _, _): id
        case let .user(item, _, _), let .thought(item, _), let .tool(item, _, _), let .notice(item): "item.\(item.id)"
        case let .pictures(item): "pictures.\(item.id)"
        case let .sent(words): "sent.\(words.id)"
        case .working: "working"
        case let .waiting(row): "waiting.\(row.id)"
        case let .project(row): "project.\(row.id)"
        }
    }

    /// Which piece of its message it draws.
    public var piece: Int {
        guard case let .prose(id, _, _, _, _) = self else { return 0 }
        return id.split(separator: ".").last.flatMap { Int($0) } ?? 0
    }

    /// The item whose words it shows, for those that find looks in.
    public var itemID: String? {
        switch self {
        case let .user(item, _, _), let .prose(_, item, _, _, _), let .tool(item, _, _), let .notice(item): item.id
        default: nil
        }
    }

    /// Something said or done, not a label around it.
    public var isContent: Bool {
        switch self {
        case .older, .time, .working: false
        case let .project(row): row.isContent
        default: true
        }
    }

    /// A pause worth a time.
    static let gap: TimeInterval = 10 * 60

    /// The rows of `log`. `words` holds what was made ahead; `open` the ids of the rows the reader opened.
    public static func rows(_ log: AgentChatLog, words: [String: AgentChatWords] = [:], open: Set<String> = [], working: Bool = false,
                            calendar: Calendar = .current) -> [AgentChatRow] {
        var rows: [AgentChatRow] = log.hasOlder ? [.older] : []
        var last: Date?
        let items = log.items
        var index = 0
        while index < items.count {
            let item = items[index]
            if let at = item.at {
                // None over the first item while there are older ones: it would go as they come.
                let shows = last.map { at.timeIntervalSince($0) > gap || !calendar.isDate(at, inSameDayAs: $0) } ?? !log.hasOlder
                if shows { rows.append(.time(id: "time.\(item.id)", at: at)) }
                last = at
            }
            guard item.isStep else {
                rows += message(item, words[item.id] ?? AgentChatWords(item), open)
                index += 1
                continue
            }
            let end = items[index...].firstIndex { !$0.isStep } ?? items.count
            let run = items[index ..< end]
            rows += steps(run, open)
            last = run.last { $0.at != nil }?.at ?? last
            index = end
        }
        rows += log.sent.map(AgentChatRow.sent)
        if working { rows.append(.working) }
        return rows
    }

    static func message(_ item: AgentChatItem, _ words: AgentChatWords, _ open: Set<String>) -> [AgentChatRow] {
        var rows: [AgentChatRow] = []
        switch item.kind {
        case .user:
            if !words.text.isEmpty {
                let isOpen = open.contains("item.\(item.id)")
                rows.append(.user(item, text: isOpen ? words.text : words.head ?? words.text, isOpen: words.head == nil ? nil : isOpen))
            }
        case .assistant:
            for (n, piece) in words.pieces.enumerated() {
                rows.append(.prose(id: "prose.\(item.id).\(n)", item: item, blocks: piece, isFirst: n == 0, isLast: n == words.pieces.count - 1))
            }
        case .notice, .tool, .thinking:
            if !words.text.isEmpty { rows.append(.notice(item)) }
        }
        if !item.images.isEmpty { rows.append(.pictures(item)) }
        return rows
    }

    /// Two finished tools or more fold into one line; a running one, and every picture, stays in view.
    static func steps(_ run: ArraySlice<AgentChatItem>, _ open: Set<String>) -> [AgentChatRow] {
        let finished = run.compactMap(\.tool).filter { $0.state != .running }
        guard finished.count > 1, let first = run.first else { return run.flatMap { step($0, open) } }
        let id = foldID(first)
        let isOpen = run.contains { open.contains(foldID($0)) }
        var rows: [AgentChatRow] = [.steps(id: id, count: finished.count, failed: finished.filter { $0.state == .failed }.count, isOpen: isOpen)]
        for item in run {
            if isOpen || item.tool?.state == .running {
                rows += step(item, open)
            } else if !item.images.isEmpty {
                rows.append(.pictures(item))
            }
        }
        return rows
    }

    static func foldID(_ item: AgentChatItem) -> String { "steps.\(item.id)" }

    /// `open` after a tap on `row`. A fold is open by any of its steps: an older page can put steps
    /// before its first one, and trimming takes some away, so its own id does not last.
    public static func toggled(_ row: String, in items: [AgentChatItem], open: Set<String>) -> Set<String> {
        var open = open
        guard let index = items.firstIndex(where: { $0.isStep && foldID($0) == row }) else {
            if open.remove(row) == nil { open.insert(row) }
            return open
        }
        let steps = fold(around: index, in: items)
        if open.isDisjoint(with: steps) { open.formUnion(steps) } else { open.subtract(steps) }
        return open
    }

    /// `open` with the fold that holds this step, for a place in it that is to be seen.
    public static func opened(_ id: String, in items: [AgentChatItem], open: Set<String>) -> Set<String> {
        guard let index = items.firstIndex(where: { $0.id == id && $0.isStep }) else { return open }
        let steps = fold(around: index, in: items)
        return open.isDisjoint(with: steps) ? open.union(steps) : open
    }

    /// The ids by which the steps around one fold.
    private static func fold(around index: Int, in items: [AgentChatItem]) -> Set<String> {
        let start = items[..<index].lastIndex { !$0.isStep }.map { $0 + 1 } ?? 0
        let end = items[index...].firstIndex { !$0.isStep } ?? items.count
        return Set(items[start ..< end].map(foldID))
    }

    private static func step(_ item: AgentChatItem, _ open: Set<String>) -> [AgentChatRow] {
        let isOpen = open.contains("item.\(item.id)")
        var rows: [AgentChatRow] = []
        if let tool = item.tool {
            rows.append(.tool(item, tool, isOpen: isOpen))
        } else {
            rows.append(.thought(item, isOpen: isOpen))
        }
        if !item.images.isEmpty { rows.append(.pictures(item)) }
        return rows
    }
}

extension AgentChatItem {
    /// Part of the work between two messages: a tool, or a thought with words.
    var isStep: Bool {
        switch kind {
        case .tool: tool != nil
        case .thinking: text?.trimmed.isEmpty == false
        default: false
        }
    }
}

/// The pictures a chat holds, in its order, for going from one to the next while one is full screen.
public struct AgentChatAlbum: Equatable, Sendable {
    public let pictures: [AgentChatItem.Picture]

    public init(_ items: [AgentChatItem] = []) {
        var seen: Set<String> = []
        pictures = items.flatMap(\.images).filter { seen.insert($0.ref).inserted }
    }

    /// The picture `step` places after the one with `ref` (-1: the one before, which is older).
    /// Nil at an end, and for a ref the chat does not hold.
    public func picture(_ step: Int, from ref: String) -> AgentChatItem.Picture? {
        guard let index = pictures.firstIndex(where: { $0.ref == ref }), pictures.indices.contains(index + step) else { return nil }
        return pictures[index + step]
    }

    /// "2 of 5". Nil for a picture that is alone or not in the chat.
    public func position(of ref: String) -> String? {
        guard pictures.count > 1, let index = pictures.firstIndex(where: { $0.ref == ref }) else { return nil }
        return "\(index + 1) of \(pictures.count)"
    }
}

/// The size a picture is drawn at: its own, no taller than `maxHeight`, no wider than `maxWidth`.
public enum AgentChatPictureSize {
    public static let maxHeight: CGFloat = 260
    /// Before the picture is here.
    public static let unknown = CGSize(width: 200, height: 150)

    public static func size(width: Int, height: Int, maxWidth: CGFloat = .greatestFiniteMagnitude, maxHeight: CGFloat = AgentChatPictureSize.maxHeight) -> CGSize {
        guard width > 0, height > 0 else { return unknown }
        let own = CGSize(width: width, height: height)
        let scale = min(1, maxWidth / own.width, maxHeight / own.height)
        return CGSize(width: own.width * scale, height: own.height * scale)
    }
}
