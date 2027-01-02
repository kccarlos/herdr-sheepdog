import SheepdogKit
import SwiftUI

/// Find in one agent's chat: what is typed, where it stands (`ChatFinder`), and the older pages read for
/// it. It reads and goes to places; it sends nothing, and what is typed stays on this device.
@MainActor
@Observable
final class ChatFindController {
    enum Line: Equatable { case looking, failed, offline }

    /// What the rows mark.
    struct Marks: Equatable {
        var want: [UInt32]
        var at: ChatFinder.Hit?
    }

    private(set) var isOpen = false
    var typed = "" {
        didSet { if isOpen, typed != oldValue { typedOn() } }
    }
    private(set) var count = ChatFinder.Count()
    /// What stands over the field.
    private(set) var line: Line?
    private(set) var canOlder = false
    private(set) var canNewer = false
    private(set) var marks: Marks?
    /// A question's card was tapped: the keyboard goes down.
    private(set) var cardTaps = 0
    /// Asked for while it is open: the keyboard comes back to it.
    private(set) var asks = 0

    /// What the chat's items have to be looked at for, the strongest last.
    private enum Look: Int { case news, words, again }

    @ObservationIgnored weak var chat: AgentChatController?
    @ObservationIgnored private var finder = ChatFinder()
    @ObservationIgnored private var due: Look?
    /// By item, for those the chat holds.
    @ObservationIgnored private var readings: [String: ChatFindReading] = [:]
    @ObservationIgnored private var worker: Task<Void, Never>?
    /// Ends when the last letter is a moment old: older messages are read after that.
    @ObservationIgnored private var typing: Task<Void, Never>?
    /// Ends when reading takes long enough to say so.
    @ObservationIgnored private var slow: Task<Void, Never>?
    @ObservationIgnored private var isSlow = false
    @ObservationIgnored private var failed = false
    /// The place the chat went to last; one more with each way.
    @ObservationIgnored private var wentTo: ChatFinder.Hit?
    @ObservationIgnored private var ways = 0
    /// The place the chat stands at, and what was read aloud last.
    @ObservationIgnored private var standsAt: ChatFinder.Hit?
    @ObservationIgnored private var told = ""
    @ObservationIgnored private var toldAt: ChatFinder.Hit?
    /// The prompt field had the keyboard when find took its place.
    @ObservationIgnored private var cameFromField = false
    @ObservationIgnored private let sleep: @MainActor (Duration) async -> Void

    private static let pause = Duration.milliseconds(300)

    init(sleep: @escaping @MainActor (Duration) async -> Void = { try? await Task.sleep(for: $0) }) {
        self.sleep = sleep
    }

    // MARK: - What the window does

    func open() {
        guard !isOpen else {
            asks += 1
            return
        }
        typed = ""
        finder = ChatFinder()
        // Both ways a fade, also with Reduce Motion.
        withAnimation(Theme.ease) { isOpen = true }
        look(.words)
    }

    /// The chat stays at the place, and Latest leads to its end.
    func close() {
        guard isOpen else { return }
        withAnimation(Theme.ease) { isOpen = false }
        typing?.cancel()
        (typing, due, wentTo, failed) = (nil, nil, nil, false)
        (standsAt, told, toldAt) = (nil, "", nil)
        stay()
        finder = ChatFinder()
        readings = [:]
        endSlow()
        publish()
    }

    /// To the next older one (1) or newer one (-1).
    func step(_ steps: Int) {
        guard isOpen, finder.can(steps, reading: canRead) else { return }
        failed = false
        finder.step(steps)
        moved()
    }

    /// A key in the field: Return to the next older place, with Shift to the newer one, Esc to close. False for any other.
    func pressed(_ key: KeyEquivalent, shift: Bool) -> Bool {
        switch key {
        case .return: step(shift ? -1 : 1)
        case .escape: close()
        default: return false
        }
        return true
    }

    func retry() {
        failed = false
        moved()
    }

    /// The prompt field got or lost the keyboard. It loses it as find takes its place: that does not count.
    func fieldFocused(_ isOn: Bool) { if isOn || !isOpen { cameFromField = isOn } }

    /// Whether the field had the keyboard; asked once, when it is back.
    func returnsToField() -> Bool {
        defer { cameFromField = false }
        return cameFromField
    }

    func cardTapped() { if isOpen { cardTaps += 1 } }

    // MARK: - What the chat tells it

    /// It holds other items; `again`: of another record, whose lines are others.
    func chatChanged(again: Bool) { if isOpen { look(again ? .again : .news) } }

    func connectionChanged() {
        guard isOpen else { return }
        failed = false
        moved()
    }

    /// What to mark in an item; `piece`: of a message drawn in several.
    func found(in item: AgentChatItem, piece: Int = 0) -> ChatFound? {
        guard let marks else { return nil }
        let isHere = marks.at?.id == item.id
        let all = ChatFound(want: marks.want, at: isHere ? marks.at?.n : nil)
        guard isHere, piece > 0, let pieces = chat?.pieces(of: item) else { return all }
        return all.after(pieces.prefix(piece).flatMap { $0 })
    }

    /// What to mark in a step; nil when it does not have the words.
    func stepFound(_ item: AgentChatItem) -> ChatFound? {
        guard let marks, (readings[item.id] ?? ChatFindReading(item)).hits(marks.want) > 0 else { return nil }
        return found(in: item)
    }

    // MARK: - Looking

    private var canRead: Bool { chat?.canReadOlder == true }

    private func typedOn() {
        typing?.cancel()
        let sleep = sleep
        typing = Task { [weak self] in
            await sleep(Self.pause)
            guard !Task.isCancelled, let self else { return }
            self.typing = nil
            self.publish()
            self.work()
        }
        look(.words)
    }

    private func look(_ what: Look) {
        if (due?.rawValue ?? -1) < what.rawValue { due = what }
        work()
    }

    private func moved() {
        publish()
        go()
        work()
    }

    /// One at a time: it takes up what comes meanwhile.
    private func work() {
        guard isOpen, worker == nil else { return }
        worker = Task { [weak self] in
            while let self, await self.works() {}
        }
    }

    /// One step of it; false when there is nothing more to do.
    private func works() async -> Bool {
        guard isOpen, let chat else { return rests() }
        if let what = due {
            due = nil
            let held = chat.holds
            await read(held.items)
            guard isOpen else { return rests() }
            if let later = due {
                // Another word, or news, came while these were read.
                if later.rawValue < what.rawValue { due = what }
                return true
            }
            let items = held.items.compactMap { readings[$0.id] }
            switch what {
            case .news: finder.take(items, more: held.more)
            case .words: finder.look(typed, items, more: held.more)
            case .again: finder.again(typed, items, more: held.more)
            }
            if what != .news { (wentTo, failed) = (nil, false) }
            if finder.at == nil { stay() }
            publish()
            go()
            return true
        }
        guard typing == nil, !failed, canRead, let before = finder.wants else { return rests() }
        beginSlow()
        switch await chat.olderPage(before: before) {
        case let .page(page):
            let made = await Self.made(page.items)
            guard isOpen else { return rests() }
            // Not of a record that began again meanwhile.
            if due != .again { finder.older(made, more: page.more, before: before) }
        case .missed:
            guard isOpen else { return rests() }
            // Without a connection its own line says so.
            failed = !chat.isOffline
            if chat.isOffline { return rests() }
        case .gone:
            if due == nil { return rests() }
        }
        publish()
        go()
        return true
    }

    private func rests() -> Bool {
        worker = nil
        endSlow()
        publish()
        return false
    }

    /// The words of the items the chat holds, as far as they are not known.
    private func read(_ items: [AgentChatItem]) async {
        let new = items.filter { readings[$0.id]?.item != $0 }
        let made = new.isEmpty ? [] : await Self.made(new)
        var next: [String: ChatFindReading] = [:]
        for item in items { next[item.id] = readings[item.id] }
        for reading in made { next[reading.item.id] = reading }
        readings = next
    }

    private static func made(_ items: [AgentChatItem]) async -> [ChatFindReading] {
        await Task.detached(priority: .userInitiated) { items.map { ChatFindReading($0) } }.value
    }

    /// Reading is mostly over at once; the line would only blink.
    private func beginSlow() {
        guard slow == nil else { return }
        let sleep = sleep
        slow = Task { [weak self] in
            await sleep(Self.pause)
            guard !Task.isCancelled, let self else { return }
            self.isSlow = true
            self.publish()
        }
    }

    private func endSlow() {
        slow?.cancel()
        (slow, isSlow) = (nil, false)
    }

    // MARK: - Going there

    private func go() {
        guard isOpen, finder.at != wentTo else { return }
        wentTo = finder.at
        ways += 1
        guard let at = finder.at, let chat else { return }
        let mine = ways, want = finder.want
        Task {
            let isThere = await chat.reveal(at.line)
            guard isOpen, mine == ways else { return }
            if isThere == true {
                chat.show(at, of: want)
                standsAt = at
                publish()
            } else if isThere == false {
                wentTo = nil
                failed = !chat.isOffline
                publish()
            }
        }
    }

    /// The chat is not taken to the place it was on its way to.
    private func stay() {
        ways += 1
        chat?.cancelReveal()
    }

    /// The count and, at another place, a little of what stands there. Not at each letter, and once it is there.
    private func tell(_ said: String) {
        guard isOpen, typing == nil, due == nil, finder.at == standsAt || finder.at == nil, said != told || finder.at != toldAt else { return }
        let item = finder.at == toldAt ? nil : finder.at.flatMap { at in chat?.shown.items.first { $0.id == at.id } }
        (told, toldAt) = (said, finder.at)
        guard !said.isEmpty else { return }
        let piece = item.map { ChatFind.around($0, want: finder.want, n: finder.at?.n ?? 0) } ?? ""
        AccessibilityNotification.Announcement(piece.isEmpty ? said : "\(said): \(piece)").post()
    }

    private func publish() {
        let isOffline = chat?.isOffline == true
        let next = isOpen ? finder.counted(here: isOffline) : ChatFinder.Count()
        if next != count { count = next }
        tell(next.said)
        let over: Line? = !isOpen ? nil : isOffline ? .offline : failed ? .failed : isSlow ? .looking : nil
        if over != line { line = over }
        let older = isOpen && finder.can(1, reading: canRead), newer = isOpen && finder.can(-1)
        if older != canOlder { canOlder = older }
        if newer != canNewer { canNewer = newer }
        let shown = isOpen && !finder.want.isEmpty ? Marks(want: finder.want, at: finder.at) : nil
        if shown != marks { marks = shown }
    }
}
