import Foundation

// The names of threads in the lead's words, as links to them. The rules and their cases are
// internal/projects/testdata/links.json and its type in types_test.go; the web page has the same ones
// (web/projects/links.js). Words and titles are an agent's.

/// Where the threads of a project are named in one message of its lead: each the first time only.
public struct ThreadLinks: Equatable, Sendable {
    public struct Name: Equatable, Sendable {
        public let id: String
        public let title: String

        public init(id: String, title: String) {
            self.id = id
            self.title = title
        }
    }

    /// Both ranges count Unicode scalars of the words as they are drawn.
    public struct Link: Equatable, Sendable {
        public let run: String
        /// What the link takes the place of: with `t2 "…"` around the title.
        public let range: Range<Int>
        public let title: Range<Int>
    }

    /// By the number of the text in the message (`count`), with the Markdown it was found in.
    private var found: [Int: (source: String, links: [Link])] = [:]

    public static func == (a: ThreadLinks, b: ThreadLinks) -> Bool {
        a.found.count == b.found.count && a.found.allSatisfy { n, one in b.found[n].map { $0.source == one.source && $0.links == one.links } ?? false }
    }

    public init(in blocks: [MarkdownRenderer.Block], names: [Name]) {
        let finder = ThreadNameFinder(names)
        guard !finder.isEmpty else { return }
        var linked = Set<Int>()
        for (n, source) in Self.texts(of: blocks).enumerated() {
            let links = finder.links(in: MarkdownRenderer.inline(source), linked: &linked)
            if !links.isEmpty { found[n] = (source, links) }
        }
    }

    public var isEmpty: Bool { found.isEmpty }
    /// The threads that have a link in the message.
    public var runs: Set<String> { Set(found.values.flatMap { $0.links.map(\.run) }) }

    /// The links in the nth text. None when it is not the one they were found in: the ranges are no good there.
    public func links(in n: Int, source: String) -> [Link] {
        guard let one = found[n], one.source == source else { return [] }
        return one.links
    }

    /// How many texts the blocks have: a paragraph, a heading, an item of a list and a cell are one each.
    public static func count(of blocks: some Sequence<MarkdownRenderer.Block>) -> Int {
        blocks.reduce(0) { sum, block in
            switch block {
            case .paragraph, .heading: sum + 1
            case let .list(items): sum + items.count
            case let .table(table): sum + table.header.count + table.rows.reduce(0) { $0 + $1.count }
            case let .quote(inner): sum + count(of: inner)
            case .code, .image, .rule: sum
            }
        }
    }

    static func texts(of blocks: [MarkdownRenderer.Block]) -> [String] {
        blocks.flatMap { block -> [String] in
            switch block {
            case let .paragraph(text), let .heading(text): [text]
            case let .list(items): items.map(\.text)
            case let .table(table): table.header + table.rows.joined()
            case let .quote(inner): texts(of: inner)
            case .code, .image, .rule: []
            }
        }
    }

    // MARK: - Its address

    private static let scheme = "sheepdog-thread"

    public static func url(for run: String) -> URL? {
        var parts = URLComponents()
        parts.scheme = scheme
        parts.path = run
        return parts.url
    }

    /// The thread behind a link, if this project has it: what an agent wrote opens nothing else.
    public static func thread(of url: URL, in threads: [ProjectThread]) -> String? {
        guard url.scheme == scheme, let id = URLComponents(url: url, resolvingAgainstBaseURL: false)?.path else { return nil }
        return threads.first { $0.id == id }?.id
    }
}

extension ProjectThread {
    /// Its state after its name, as VoiceOver says it: "New header, done".
    public var spokenState: String {
        switch status {
        case .starting: "starting"
        case .working: "working"
        case .waiting: "needs you"
        case .asked, .blocked: "waits for the lead"
        case .silent: "quiet, no result"
        case .failed: "stopped with an error"
        case .stopped: "stopped"
        case .returned: checked == nil ? "returned" : "done"
        case .closed: checked != nil ? "done" : result == nil ? "closed" : "returned"
        }
    }
}

extension ProjectSign {
    /// The same sign without a movement, for the middle of a text.
    public var still: ProjectSign { self == .turning ? .working(0) : self }
}

/// Finds all titles in one way through the words. They share their first letters in a tree: one way for each
/// title is slow when they begin alike.
struct ThreadNameFinder {
    private struct Title {
        /// Nil for the title of two threads, which only takes its place.
        let run: String?
        let letters: [UInt32]
        /// It counts only in quotes.
        let isShort: Bool
        /// It ends with a letter or digit that needs a border.
        let endsInWord: Bool
    }

    /// The longest first.
    private var titles: [Title] = []
    /// From a node of the tree by a letter to the next node. 0 is the root.
    private var next: [UInt64: Int] = [:]
    /// The title that ends at a node.
    private var ends: [Int?] = [nil]
    /// The ASCII letters a title begins with; most letters of a text are not one.
    private var begins = [Bool](repeating: false, count: 128)

    var isEmpty: Bool { titles.isEmpty }

    init(_ names: [ThreadLinks.Name]) {
        let all = names.map { ($0.id, $0.title.unicodeScalars.split { $0.properties.isWhitespace }.map(String.init)) }
        let times = Dictionary(all.map { ($1.joined(separator: " ").lowercased(), 1) }, uniquingKeysWith: +)
        for (id, words) in all {
            let title = words.joined(separator: " "), letters = title.unicodeScalars.map(\.value)
            let count = letters.count { $0 != 32 }
            guard count >= 2 else { continue }
            let isLong = letters.contains(where: Letter.isCJK) ? count >= 6
                : words.count { $0.unicodeScalars.contains { Letter.isWord($0.value) } } >= 2
            titles.append(Title(run: times[title.lowercased()] == 1 ? id : nil, letters: letters, isShort: !isLong,
                                endsInWord: Letter.endsInWord(letters, at: letters.count)))
        }
        // Of the same length, in the order of the threads.
        titles = titles.enumerated().sorted { ($1.element.letters.count, $0.offset) < ($0.element.letters.count, $1.offset) }.map(\.element)
        for (n, title) in titles.enumerated() {
            var node = 0
            for letter in title.letters {
                let key = Self.key(node, letter)
                if let there = next[key] {
                    node = there
                } else {
                    ends.append(nil)
                    next[key] = ends.count - 1
                    node = ends.count - 1
                }
            }
            if ends[node] == nil { ends[node] = n }
            if title.letters[0] < 128 { begins[Int(title.letters[0])] = true }
        }
    }

    private static func key(_ node: Int, _ letter: UInt32) -> UInt64 { UInt64(node) << 32 | UInt64(letter) }

    /// The words of a text, white space as one space. For each letter: where it is in the text, and in which
    /// piece of one style (0: in code, a link or a picture).
    private struct Words {
        var letters: [UInt32] = []
        var from: [Int] = []
        var to: [Int] = []
        var piece: [Int] = []

        init(_ text: AttributedString) {
            var at = 0, pieces = 0
            var last: InlinePresentationIntent?
            for run in text.runs {
                var style = run.inlinePresentationIntent ?? []
                let isPlain = !style.contains(.code) && run.link == nil && run.imageURL == nil
                // Foundation takes "<b>" for a style of its own, and a line break for another one.
                style.subtract([.inlineHTML, .blockHTML, .softBreak, .lineBreak])
                if !isPlain {
                    last = nil
                } else if last != style {
                    pieces += 1
                    last = style
                }
                let here = isPlain ? pieces : 0
                for scalar in text[run.range].unicodeScalars {
                    let isSpace = scalar.value < 128 ? scalar.value == 32 || 9 ... 13 ~= scalar.value : scalar.properties.isWhitespace
                    if isSpace, letters.last == 32, piece.last == here {
                        to[to.count - 1] = at + 1
                    } else {
                        letters.append(isSpace ? 32 : scalar.value)
                        from.append(at)
                        to.append(at + 1)
                        piece.append(here)
                    }
                    at += 1
                }
            }
        }

        func inQuotes(_ range: Range<Int>) -> Bool {
            guard range.lowerBound > 0, range.upperBound < letters.count else { return false }
            return Letter.quotes[letters[range.lowerBound - 1]] == letters[range.upperBound]
        }

        /// "t2 " or "t2: " that ends at `end`: where it begins, and its "t2".
        func number(before end: Int, needsColon: Bool) -> (start: Int, id: String)? {
            var at = end
            func take(_ isOne: (UInt32) -> Bool) -> Bool {
                guard at > 0, isOne(letters[at - 1]) else { return false }
                at -= 1
                return true
            }
            _ = take { $0 == 32 }
            if take({ $0 == 0x3A || $0 == 0xFF1A }) {
                _ = take { $0 == 32 }
            } else if needsColon {
                return nil
            }
            let digits = at
            while digits - at < 10, take({ 0x30 ... 0x39 ~= $0 }) {}
            guard 1 ... 9 ~= digits - at, take({ $0 == 0x74 }), !Letter.joined(letters, at: at) else { return nil }
            return (at, String(String.UnicodeScalarView(letters[at ..< digits].compactMap(Unicode.Scalar.init))))
        }
    }

    /// The longest title that stands at `start` within its borders, shorter than `most`.
    private func longest(_ words: Words, at start: Int, most: Int) -> Int? {
        var best: Int?
        var node = 0, at = start
        while at < words.letters.count, at - start < most, words.piece[at] == words.piece[start],
              let there = next[Self.key(node, words.letters[at])] {
            node = there
            at += 1
            guard let n = ends[node], at - start < most else { continue }
            if titles[n].endsInWord, Letter.joins(words.letters, at: at) { continue }
            if titles[n].isShort, !words.inQuotes(start ..< at) { continue }
            best = n
        }
        return best
    }

    /// `linked`: the titles that have their link in what stands before this text of the message.
    func links(in text: AttributedString, linked: inout Set<Int>) -> [ThreadLinks.Link] {
        let words = Words(text)
        var places = [[Int]](repeating: [], count: titles.count)
        for (at, letter) in words.letters.enumerated() {
            guard letter >= 128 || begins[Int(letter)], words.piece[at] > 0 else { continue }
            if Letter.isWord(letter), !Letter.isCJK(letter), Letter.joined(words.letters, at: at) { continue }
            if let n = longest(words, at: at, most: .max) { places[n].append(at) }
        }
        var taken = [Bool](repeating: false, count: words.letters.count)
        var links: [ThreadLinks.Link] = []
        for (n, title) in titles.enumerated() {
            for start in places[n].sorted() {
                let end = start + title.letters.count
                if taken[start] { continue }
                if taken[end - 1] {
                    // What was taken before is no shorter, so it covers an end.
                    if let shorter = longest(words, at: start, most: title.letters.count) { places[shorter].append(start) }
                    continue
                }
                var range = start ..< end
                let quotes = words.inQuotes(range) ? 1 : 0
                let number = words.number(before: start - quotes, needsColon: quotes == 0)
                if let run = title.run, !linked.contains(n), number == nil || number?.id == run {
                    if let number, words.piece[number.start] == words.piece[start], words.piece[end + quotes - 1] == words.piece[start],
                       !taken[number.start ..< start].contains(true) {
                        range = number.start ..< end + quotes
                    }
                    links.append(.init(run: run, range: words.from[range.lowerBound] ..< words.to[range.upperBound - 1],
                                       title: words.from[start] ..< words.to[end - 1]))
                    linked.insert(n)
                }
                for at in range { taken[at] = true }
            }
        }
        return links.sorted { $0.range.lowerBound < $1.range.lowerBound }
    }

    private enum Letter {
        static let quotes: [UInt32: UInt32] = [0x22: 0x22, 0x201C: 0x201D, 0x300C: 0x300D, 0x300E: 0x300F, 0x300A: 0x300B]

        /// Chinese, Japanese and Korean, as types_test.go lists it: written without spaces, so a name in it
        /// has no borders.
        static func isCJK(_ c: UInt32) -> Bool {
            guard c >= 0x1100 else { return false }
            switch c {
            case 0x1100 ... 0x11FF, 0x2E80 ... 0x2FDF, 0x3005 ... 0x3007, 0x3021 ... 0x3029, 0x3031 ... 0x3035, 0x3040 ... 0x30FF,
                 0x3105 ... 0x312F, 0x3131 ... 0x318E, 0x31A0 ... 0x31BF, 0x31F0 ... 0x31FF, 0x3400 ... 0x4DBF, 0x4E00 ... 0x9FFF,
                 0xA960 ... 0xA97F, 0xAC00 ... 0xD7FF, 0xF900 ... 0xFAFF, 0xFF66 ... 0xFFDC, 0x20000 ... 0x3FFFF: return true
            default: return false
            }
        }

        /// A letter or a digit.
        static func isWord(_ c: UInt32) -> Bool {
            if c < 128 { return 0x30 ... 0x39 ~= c || 0x41 ... 0x5A ~= c || 0x61 ... 0x7A ~= c }
            switch Unicode.Scalar(c)?.properties.generalCategory {
            case .uppercaseLetter, .lowercaseLetter, .titlecaseLetter, .modifierLetter, .otherLetter, .decimalNumber, .letterNumber, .otherNumber: return true
            default: return false
            }
        }

        private static func isMark(_ c: UInt32) -> Bool {
            guard c >= 0x300 else { return false }
            switch Unicode.Scalar(c)?.properties.generalCategory {
            case .nonspacingMark, .spacingMark, .enclosingMark: return true
            default: return false
            }
        }

        private static func isLine(_ c: UInt32) -> Bool { c == 0x5F || c == 0x2D } // _ and -

        /// The letter before `end`, without the accents written after it.
        private static func base(_ letters: [UInt32], at end: Int) -> UInt32? {
            var at = end - 1
            while at >= 0, end - at < 8, isMark(letters[at]) { at -= 1 }
            return at >= 0 ? letters[at] : nil
        }

        static func endsInWord(_ letters: [UInt32], at end: Int) -> Bool { base(letters, at: end).map { isWord($0) && !isCJK($0) } ?? false }

        /// What stands before `at` belongs to a word that begins there.
        static func joined(_ letters: [UInt32], at: Int) -> Bool { base(letters, at: at).map { (isWord($0) || isLine($0)) && !isCJK($0) } ?? false }

        /// What stands at `at` belongs to a word that ends before it.
        static func joins(_ letters: [UInt32], at: Int) -> Bool {
            guard at < letters.count else { return false }
            let c = letters[at]
            return (isWord(c) || isLine(c) || isMark(c)) && !isCJK(c)
        }
    }
}
