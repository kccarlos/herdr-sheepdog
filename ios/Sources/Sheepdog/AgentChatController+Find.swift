import SheepdogKit
import SwiftUI

/// What find in the chat (`ChatFindController`) needs of it: older pages beside its own questions, and a
/// place further up than the items it holds. The held ones go on as always; a part further up (`away`)
/// only shows in their place, until it has come down to them or Latest is pressed.
extension AgentChatController {
    enum OlderPage {
        case page(AgentChatPage)
        /// It did not come.
        case missed
        /// The chat is another one meanwhile.
        case gone
    }

    /// What it holds, and whether there is more before that. What the phone kept never says.
    var holds: (items: [AgentChatItem], more: Bool) { (log.items, log.hasOlder || log.isKept) }

    var canReadOlder: Bool { source != nil && log.isLoaded && !isOffline }

    /// The items on the screen.
    var shown: AgentChatLog { away?.log ?? log }

    /// The words of a message, as its pieces draw them.
    func pieces(of item: AgentChatItem) -> [[String]] { (words[item.id] ?? AgentChatWords(item)).pieces.map(ChatFind.texts) }

    func olderPage(before line: Int64) async -> OlderPage {
        guard let source, canReadOlder else { return .missed }
        let asked = age, ask = log.ask(before: line)
        do {
            let page = try await source.page(ask)
            guard asked == age else { return .gone }
            if page.reset {
                let made = await Self.words(for: page.items, known: words)
                guard asked == age else { return .gone }
                take(page, to: ask, made)
                return .gone
            }
            pageLines.insert(line)
            if let first = page.items.first { pageLines.insert(first.line) }
            return .page(AgentChatPage(rev: page.rev, items: page.items.filter { $0.line < line }, more: page.more))
        } catch {
            return asked == age ? .missed : .gone
        }
    }

    /// Every item from line `low` on to before `high`, and what its first page has above.
    private func between(_ low: Int64, _ high: Int64) async -> OlderPage {
        var items: [AgentChatItem] = []
        var more = true
        var before = high
        while more, before > low {
            let got = await olderPage(before: before)
            guard case let .page(page) = got else { return got }
            more = page.more && !page.items.isEmpty
            guard let first = page.items.first else { break }
            items = page.items + items
            before = first.line
        }
        return .page(AgentChatPage(rev: "", items: items, more: more))
    }

    /// Makes the chat show this line, and hold still there. False when it could not be read, nil when the
    /// chat is another one or a later way began.
    func reveal(_ line: Int64) async -> Bool? {
        guard let first = log.items.first?.line else { return nil }
        reveals += 1
        let mine = reveals, asked = age
        if line >= first {
            away = nil
        } else if away?.holds(line) != true {
            let till = AgentChatPart.end(for: line, marks: pageLines, first: first)
            let got = await between(line, till)
            guard mine == reveals, asked == age else { return nil }
            guard case let .page(page) = got else { return false }
            let made = await Self.words(for: page.items, known: words)
            guard mine == reveals, asked == age else { return nil }
            guard let part = AgentChatPart(page, till: till) else { return nil }
            for item in made { words[item.item.id] = item }
            away = part
            join()
        }
        holdsPlace = true
        leavesEnd()
        redraw()
        return true
    }

    /// A place on its way does not take the reader off any more.
    func cancelReveal() { reveals += 1 }

    /// The part further up has come down to what the chat holds: they are one again.
    private func join() {
        if let part = away, log.join(part) { away = nil }
    }

    /// Reads the part further up on: up (-1) or down (1).
    func widen(_ way: Int) {
        guard let was = away, !isWidening, way > 0 || was.log.hasOlder, let first = log.items.first?.line else { return }
        isWidening = true
        let asked = age
        Task {
            defer { isWidening = false }
            let next = pageLines.filter { $0 > was.till && $0 < first }.min() ?? first
            let got = way < 0 ? await olderPage(before: was.first) : await between(was.till, next)
            guard case let .page(page) = got else { return }
            let made = await Self.words(for: page.items, known: words)
            guard asked == age, var part = away, part == was else { return }
            for item in made { words[item.item.id] = item }
            if way < 0 { part.add(older: page) } else { part.add(newer: page.items, till: next) }
            away = part
            join()
            redraw()
        }
    }

    /// Goes to a place that `reveal` has made the chat show: opens what hides it, and the list goes there.
    func show(_ hit: ChatFinder.Hit, of want: [UInt32]) {
        guard let item = shown.items.first(where: { $0.id == hit.id }) else { return }
        var row = "item.\(item.id)"
        var part: CGFloat = 0
        switch item.kind {
        case .assistant:
            let place = ChatFind.place(hit.n, of: want, in: pieces(of: item))
            row = "prose.\(item.id).\(place.piece)"
            part = place.part
        case .user:
            let text = (words[item.id] ?? AgentChatWords(item)).text
            part = ChatFind.place(hit.n, of: want, in: [[text]]).part
            open.insert(row)
        case .tool:
            open = AgentChatRow.opened(item.id, in: shown.items, open: open)
            if let tool = item.tool {
                let opens = ChatFind.opens(tool, for: want)
                if opens { open.insert(row) }
                part = ChatFind.place(0, of: want, in: [opens ? [tool.line, tool.input ?? ""] : [tool.line]]).part
            }
        case .notice, .thinking: break
        }
        redraw()
        list?.go(to: row, part: part, hit: hit, calm: UIAccessibility.isReduceMotionEnabled || debugNoAnimations)
    }

    /// Back to the newest items, at their end.
    func toLatest() {
        cancelReveal()
        let wasAway = away != nil
        away = nil
        holdsPlace = false
        reachesEnd()
        if wasAway { redraw() }
        list?.scrollToEnd()
    }

    /// The reader's own hand lets go of the place they were taken to.
    func letGo() { holdsPlace = false }

    /// The record is another one: its lines are others now.
    func beginsAgain() {
        age += 1
        away = nil
        holdsPlace = false
        pageLines = []
    }
}
