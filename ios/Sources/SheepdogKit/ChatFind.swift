import CoreGraphics
import Foundation

// Find in a chat: the words, and the places that have them. Pure, and the same as the web page's
// (web/voice/find.js): the tests of both read one table, chat-find.json. It looks in messages, and in
// titles and commands of steps. The chat keeps only its newest items (`AgentChatLog.most`), so a place is
// a line of the record and not its words: the chat reads that page again to go there.

public enum ChatFind {
    /// Words as they are compared: no capitals, no accents, one space for any run of them.
    struct Folded {
        var scalars: [UInt32] = []
        /// For each of them, which scalar of the words it came from; one more for the end.
        var at: [Int] = []
    }

    static func folded(_ words: String) -> Folded {
        var out = Folded()
        var count = 0
        func add(_ value: UInt32) {
            out.scalars.append(value)
            out.at.append(count)
        }
        let all = Array(words.unicodeScalars)
        while count < all.count {
            let scalar = all[count]
            // A letter with the accents behind it, and the parts of a Korean one.
            var end = count + 1
            let parts: (UInt32) -> Bool = (0x1100 ... 0x115F).contains(scalar.value)
                ? { (0x1160 ... 0x11FF).contains($0) } : { (0x300 ... 0x36F).contains($0) || $0 == 0x3099 || $0 == 0x309A }
            while end < all.count, parts(all[end].value) { end += 1 }
            if scalar.properties.isWhitespace {
                if out.scalars.last != 0x20 { add(0x20) }
            } else if scalar.isASCII, end == count + 1 {
                add((0x41 ... 0x5A).contains(scalar.value) ? scalar.value + 0x20 : scalar.value)
            } else {
                plain(all[count ..< end]).forEach { add($0.value) }
            }
            count = end
        }
        out.at.append(count)
        return out
    }

    /// One letter without its capital and its accents. The dots of a Japanese letter and the parts of a
    /// Korean one are no accents: が is not か, and 한 is not 하, however it was written.
    private static func plain(_ letter: ArraySlice<Unicode.Scalar>) -> String.UnicodeScalarView {
        let lower = letter.map { scalar -> String in
            switch scalar.value {
            // A keyboard types the round ones.
            case 0x2018, 0x2019: "'"
            case 0x201C, 0x201D: "\""
            // The sigma at the end of a word.
            case 0x3C2: "\u{3C3}"
            default: scalar.properties.lowercaseMapping
            }
        }.joined()
        var kept = String.UnicodeScalarView()
        kept.append(contentsOf: lower.decomposedStringWithCanonicalMapping.unicodeScalars.filter { !(0x300 ... 0x36F).contains($0.value) })
        return String(kept).precomposedStringWithCanonicalMapping.unicodeScalars
    }

    /// What is looked for, as it is compared.
    public static func wanted(_ typed: String) -> [UInt32] { folded(typed.trimmed).scalars }

    /// Where `want` begins in folded words, from left to right, none over another.
    static func starts(of want: [UInt32], in text: [UInt32]) -> [Int] {
        guard let first = want.first, text.count >= want.count else { return [] }
        var starts: [Int] = []
        var index = 0
        while index <= text.count - want.count {
            if text[index] == first, text[index ..< index + want.count].elementsEqual(want) {
                starts.append(index)
                index += want.count
            } else {
                index += 1
            }
        }
        return starts
    }

    /// Where `want` stands in the words, as written, counted in Unicode scalars.
    public static func places(of want: [UInt32], in words: String) -> [Range<Int>] {
        let text = folded(words)
        return starts(of: want, in: text.scalars).map { start in
            var end = start + want.count
            // A letter is marked whole.
            while text.at[end] == text.at[end - 1] { end += 1 }
            return text.at[start] ..< text.at[end]
        }
    }

    /// The words that blocks show, one by one: no match runs from one into the next.
    public static func texts(_ blocks: [MarkdownRenderer.Block]) -> [String] {
        blocks.flatMap { block -> [String] in
            switch block {
            case let .paragraph(text), let .heading(text): [drawn(text)]
            case let .list(items): items.map { drawn($0.text) }
            case let .code(text): [text]
            case let .table(table): (table.header + table.rows.joined()).map(drawn)
            case let .image(alt, source): [drawn("![\(alt)](\(source))")]
            case let .quote(blocks): texts(blocks)
            case .rule: []
            }
        }
    }

    public static func drawn(_ text: String) -> String { String(MarkdownRenderer.inline(text).characters) }

    /// Where the nth place stands in a message drawn in pieces: which piece, and how far down in it, from 0 to 1.
    public static func place(_ n: Int, of want: [UInt32], in pieces: [[String]]) -> (piece: Int, part: CGFloat) {
        var left = n
        for (index, texts) in pieces.enumerated() {
            let all = max(1, texts.reduce(0) { $0 + $1.unicodeScalars.count })
            var before = 0
            for text in texts {
                let places = places(of: want, in: text)
                if left < places.count { return (index, CGFloat(before + places[left].lowerBound) / CGFloat(all)) }
                left -= places.count
                before += text.unicodeScalars.count
            }
        }
        return (max(0, pieces.count - 1), 1)
    }

    /// The title of the step the reader is at is shown whole. What is only in its command is shown by what
    /// opens under it.
    public static func opens(_ tool: AgentChatItem.Tool, for want: [UInt32]) -> Bool {
        guard tool.what == .run, let input = tool.input else { return false }
        return places(of: want, in: tool.line).isEmpty && !places(of: want, in: input).isEmpty
    }

    /// What to mark in a step's line, in Unicode scalars: the words; all of it where nothing else can show
    /// that the step has them; nil where its command does.
    public static func lineMark(_ tool: AgentChatItem.Tool, for want: [UInt32]) -> Range<Int>? {
        if let place = places(of: want, in: tool.line).first { return place }
        if tool.what == .run, let input = tool.input, !places(of: want, in: input).isEmpty { return nil }
        return 0 ..< tool.line.unicodeScalars.count
    }

    /// The words of an item that are looked in: of a step its line, which has its name only without a title,
    /// and its command; a thought is not.
    static func words(of item: AgentChatItem) -> [String] {
        switch item.kind {
        case .tool:
            guard let tool = item.tool else { return [] }
            return [tool.title.isEmpty ? tool.name : tool.title, tool.what == .run ? tool.input ?? "" : ""]
        case .thinking: return []
        case .assistant: return texts(MarkdownRenderer.blocks(AgentChatWords.withoutPictureLines(item.text ?? "", item.images)))
        case .user, .notice: return [AgentChatWords.withoutPictureLines(item.text ?? "", item.images)]
        }
    }

    /// What an item says around the nth place in it, for who cannot see it.
    public static func around(_ item: AgentChatItem, want: [UInt32], n: Int) -> String {
        let reach = 40
        var left = n
        for text in words(of: item) {
            let all = places(of: want, in: text)
            guard left < all.count else {
                left -= all.count
                continue
            }
            let scalars = Array(text.unicodeScalars), place = all[left]
            func string(_ part: ArraySlice<Unicode.Scalar>) -> String {
                var view = String.UnicodeScalarView()
                view.append(contentsOf: part)
                return String(view)
            }
            var from = max(0, place.lowerBound - reach), to = min(scalars.count, place.upperBound + reach)
            // Whole words, where there are spaces.
            if from > 0, let space = scalars[from ..< place.lowerBound].firstIndex(where: \.properties.isWhitespace) { from = space }
            if to < scalars.count, let space = scalars[place.upperBound ..< to].lastIndex(where: \.properties.isWhitespace) { to = space }
            return AgentChatLog.flat(string(scalars[from ..< to]))
        }
        return ""
    }
}

/// An item's words, as they are compared. Made off the main actor: reading Markdown takes time.
public struct ChatFindReading: Equatable, Sendable {
    public let item: AgentChatItem
    private let texts: [[UInt32]]

    public init(_ item: AgentChatItem) {
        self.item = item
        texts = ChatFind.words(of: item).map { ChatFind.folded($0).scalars }
    }

    /// How often the item has the words. A step has them once or not at all.
    public func hits(_ want: [UInt32]) -> Int {
        let count = texts.reduce(0) { $0 + ChatFind.starts(of: want, in: $1).count }
        return item.kind == .tool ? min(1, count) : count
    }
}

/// The places, and how far back the chat was read for them.
public struct ChatFinder: Equatable, Sendable {
    public struct Hit: Equatable, Sendable {
        public let line: Int64
        public let id: String
        /// The nth in its item.
        public let n: Int
    }

    /// What stands in the field, and what is read aloud.
    public struct Count: Equatable, Sendable {
        public var shown = "", said = ""
        public init() {}
    }

    /// A page that was looked through, before this line.
    private struct Page: Equatable {
        var before: Int64
        var has: Bool
    }

    public private(set) var want: [UInt32] = []
    /// Newest last.
    public private(set) var hits: [Hit] = []
    /// The one the reader is at.
    public private(set) var at: Hit?
    /// The reader asked for one older than the oldest known.
    public var reaching = false
    /// Everything from this line on was looked through.
    private var low = Int64.max
    /// And there is nothing before it.
    private var all = false
    /// The first line of what the chat holds.
    private var first = Int64.max
    /// Newest first.
    private var pages: [Page] = []

    public init() {}

    // MARK: What there is

    /// Other words. `held`: what the chat holds.
    public mutating func look(_ typed: String, _ held: [ChatFindReading], more: Bool) {
        let next = ChatFind.wanted(typed)
        // More letters can only be where the fewer were: pages without them stay read.
        let narrows = !want.isEmpty && next.starts(with: want)
        let dirty = pages.firstIndex { $0.has }
        let kept = !narrows ? [] : dirty.map { Array(pages[..<$0]) } ?? pages
        if kept.isEmpty {
            (low, all, first) = (.max, false, .max)
        } else if let dirty {
            (low, all) = (pages[dirty].before, false)
        }
        (want, hits, at, reaching, pages) = (next, [], nil, false, kept)
        take(held, more: more)
        at = hits.last
    }

    /// The record is another one now: its lines mean nothing any more.
    public mutating func again(_ typed: String, _ held: [ChatFindReading], more: Bool) {
        want = []
        look(typed, held, more: more)
    }

    /// What the chat holds now. Its oldest items may be gone from it; their places stay.
    public mutating func take(_ held: [ChatFindReading], more: Bool) {
        let start = held.first?.item.line ?? .max
        if start < low {
            (low, all, hits, pages) = (start, !more, [], [])
        } else if start > first {
            pages.insert(Page(before: start, has: hits.contains { $0.line >= first && $0.line < start }), at: 0)
        }
        if start == low, !more { all = true }
        first = start
        hits = hits.filter { $0.line < start } + places(in: held)
        settle()
    }

    /// The page before line `before` was read.
    public mutating func older(_ page: [ChatFindReading], more: Bool, before: Int64) {
        guard before == low else { return }
        let page = page.filter { $0.item.line < before }
        let new = places(in: page)
        pages.append(Page(before: before, has: !new.isEmpty))
        hits = new + hits
        if let line = page.first?.item.line { low = line }
        all = !more || page.isEmpty
        settle()
        if reaching, !new.isEmpty { step(1) }
        if all { reaching = false }
    }

    private func places(in page: [ChatFindReading]) -> [Hit] {
        guard !want.isEmpty else { return [] }
        return page.flatMap { reading in (0 ..< reading.hits(want)).map { Hit(line: reading.item.line, id: reading.item.id, n: $0) } }
    }

    /// The place stays when the list around it is another one; if it is gone, the nearest older one.
    private mutating func settle() {
        guard let at else {
            self.at = hits.last
            return
        }
        self.at = hits.first { $0.id == at.id && $0.n == at.n } ?? hits.last { $0.line <= at.line } ?? hits.first
    }

    // MARK: What to do

    /// The line before which to read next; nil when there is a hit, or nothing is left.
    public var wants: Int64? { !want.isEmpty && !all && low != .max && (hits.isEmpty || reaching) ? low : nil }

    private func index(after steps: Int) -> Int? {
        guard let at, let index = hits.firstIndex(of: at), hits.indices.contains(index - steps) else { return nil }
        return index - steps
    }

    /// To the next older one (1) or newer one (-1).
    public mutating func step(_ steps: Int) {
        if let index = index(after: steps) {
            at = hits[index]
            reaching = false
        } else if steps > 0, !hits.isEmpty, !all {
            reaching = true
        }
    }

    /// Whether there is one, or may be one; `reading`: older messages can be read now.
    public func can(_ steps: Int, reading: Bool = true) -> Bool {
        !hits.isEmpty && (index(after: steps) != nil || (steps > 0 && !all && reading))
    }

    public var count: Count { counted() }

    /// `here`: without the computer only what is on this device counts.
    public func counted(here: Bool = false) -> Count {
        var count = Count()
        if want.isEmpty { return count }
        guard let at, let index = hits.firstIndex(of: at) else {
            // The line over the field says what was looked through; who cannot see it hears both in one.
            count.shown = all && !here ? "No match" : ""
            count.said = here ? "No match here" : count.shown
            return count
        }
        let n = hits.count - index
        count.shown = all ? "\(n) of \(hits.count)" : "\(n) of \(hits.count)+"
        count.said = all ? count.shown : "\(n) of at least \(hits.count)"
        return count
    }
}

/// The words to mark in an item, and which of its places the reader is at.
public struct ChatFound: Equatable, Sendable {
    public let want: [UInt32]
    /// Nil when that place is in another item.
    public var at: Int?

    public init(want: [UInt32], at: Int?) {
        self.want = want
        self.at = at
    }

    /// For what stands behind these words of the same item.
    public func after(_ texts: [String]) -> ChatFound {
        ChatFound(want: want, at: at.map { at in at - texts.reduce(0) { $0 + ChatFind.places(of: want, in: $1).count } })
    }

    /// The places in the next words, counted in Unicode scalars.
    public func places(in text: String) -> [(range: Range<Int>, isHere: Bool)] {
        ChatFind.places(of: want, in: text).enumerated().map { ($0.element, $0.offset == at) }
    }
}

/// A part of the chat further up, in place of its newest items.
public struct AgentChatPart: Equatable, Sendable {
    public private(set) var log = AgentChatLog()
    /// The line it ends before.
    public private(set) var till: Int64

    /// Nil for an empty page.
    public init?(_ page: AgentChatPage, till: Int64) {
        guard !page.items.isEmpty else { return nil }
        self.till = till
        log.apply(AgentChatPage(rev: "", items: page.items, more: page.more), to: .newest)
    }

    public var first: Int64 { log.items.first?.line ?? till }

    public func holds(_ line: Int64) -> Bool { line >= first && line < till }

    public mutating func add(older page: AgentChatPage) {
        log.apply(page, to: .older(rev: "", before: first))
    }

    /// The items from `till` on to before `next`.
    public mutating func add(newer items: [AgentChatItem], till next: Int64) {
        let items = log.items + items.filter { $0.line >= till }
        log.apply(AgentChatPage(rev: "", items: items, more: log.hasOlder), to: .newest)
        till = next
    }

    /// Up to where to read to show the line: its page and the one after it. `marks`: lines that pages begin
    /// at; `first`: where what the chat holds begins.
    public static func end(for line: Int64, marks: Set<Int64>, first: Int64) -> Int64 {
        let after = marks.filter { $0 > line && $0 < first }.sorted()
        return after.count > 1 ? after[1] : first
    }
}

extension AgentChatLog {
    /// The part further up has come down to the first item held: they are one again.
    public mutating func join(_ part: AgentChatPart) -> Bool {
        guard let first = items.first?.line, part.till == first else { return false }
        apply(AgentChatPage(rev: "", items: part.log.items, more: part.log.hasOlder), to: .older(rev: "", before: first))
        return true
    }
}
