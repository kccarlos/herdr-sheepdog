import SheepdogKit
import SwiftUI

/// One agent window's chat: asks the daemon for news while the chat is on screen and turns what it
/// holds (`AgentChatLog`) into rows. One question at a time; a failed one keeps the rows.
@MainActor
@Observable
final class AgentChatController {
    /// The daemon's side, on the agent's own computer (`SessionViewModel.agentChatSource`).
    struct Source {
        var page: @MainActor (AgentChatLog.Ask) async throws -> AgentChatPage
        var picture: @MainActor (String) async throws -> Data
        /// Which of the paths are files the computer shows (`DaemonClient.checkFiles`).
        var files: @MainActor ([String]) async throws -> [String: String]
        /// A failed request in words.
        var describe: @MainActor (Error) -> String
        /// The chat the phone kept, shown until the computer answers.
        var kept: (@MainActor () -> KeptChat?)?
        /// Keeps the chat, as it was at this time.
        var keep: (@MainActor ([AgentChatItem], Date) -> Void)?
    }

    enum Phase: Equatable {
        case loading, shown
        /// The daemon has no chat for this agent and says why.
        case refused(String)
        case tooOld
        case failed(String)

        /// Nothing to show here. A chat that could not be read counts only while the terminal shows: with
        /// the computer out of reach there is neither.
        func isWithoutChat(terminalShows: Bool) -> Bool {
            switch self {
            case .loading, .shown: false
            case .refused, .tooOld: true
            case .failed: terminalShows
            }
        }
    }

    private(set) var phase = Phase.loading
    private(set) var rows: [AgentChatRow] = []
    /// The pictures to go through while one is full screen.
    private(set) var album = AgentChatAlbum()
    /// Nothing was said, and nothing is on its way; or there is no chat, and why is all there is to show.
    private(set) var isEmpty = true
    /// The rows are not the newest any more: why, in a line.
    private(set) var stale: String?
    /// How full the agent's context is, in percent; nil when its record does not say.
    private(set) var contextUsed: Int?
    /// The reader is at the end, where the list follows what comes.
    private(set) var isAtEnd = true
    /// The last row is on the screen, also where find took the reader there and the list does not follow.
    private var seesEnd = true
    /// Latest leads somewhere.
    var offersLatest: Bool { !isAtEnd && !(seesEnd && away == nil) }
    /// Something came while the reader was further up.
    private(set) var hasNews = false
    /// The paths named in the replies that open a file, as written → from the agent's folder.
    private(set) var found: [String: String] = [:]
    /// The file a tap asked for.
    var openedFile: ChatFile?
    /// The agent's `state_since`, for how long it has been at it.
    var workingSince: Date?
    /// What waits for the computer, under the rows.
    @ObservationIgnored var outbox = AgentOutbox() { didSet { outboxChanged(from: oldValue) } }
    /// What a button of a waiting message does.
    @ObservationIgnored var outboxAction: ((OutboxRow.Button, String) -> Void)?
    /// Whether a tap on one was meant for what it does now.
    @ObservationIgnored var touch = OutboxTouch()
    /// When the computer last answered for what is shown.
    private(set) var asOf: Date?
    /// Without a connection nobody knows whether it works.
    var isOffline = false {
        didSet {
            guard isOffline != oldValue else { return }
            redraw()
            // The next question would else wait for up to half a minute.
            if !isOffline { misses = 0; wake() }
            find.connectionChanged()
        }
    }
    /// The words of a message to quote into the field.
    var quoted: String?
    /// There is a field to quote into.
    var canQuote = false
    /// A project's conversation with its lead. Without its `story` it has no rows.
    @ObservationIgnored var isProject = false
    /// What happened to a project's threads stands between its lead's messages.
    var story: ProjectStory? {
        didSet { if story != oldValue { redraw() } }
    }
    /// What the rows of a project do (`ProjectRowView`).
    @ObservationIgnored var projectActions: ProjectRowActions?
    /// A project's page can open higher than its end.
    enum OpeningPlace { case answer, question }
    @ObservationIgnored private var opening: OpeningPlace?
    /// The row there, once it is known: the list follows its end only as far as this row is in sight.
    @ObservationIgnored private(set) var topRow: String?

    /// Find in this chat (`AgentChatController+Find.swift`).
    let find: ChatFindController
    /// A part further up, in place of the items held, and its reading on.
    @ObservationIgnored var away: AgentChatPart?
    @ObservationIgnored var isWidening = false
    /// The lines that pages begin at, for the way down from a part further up.
    @ObservationIgnored var pageLines: Set<Int64> = []
    /// The reader was taken to a place: news does not move them, however near the end it is.
    @ObservationIgnored var holdsPlace = false
    /// One more when the lines mean something else; one more with each way to a place.
    @ObservationIgnored var age = 0
    @ObservationIgnored var reveals = 0
    /// The daemon's side, while the chat asks.
    @ObservationIgnored private(set) var source: Source?
    @ObservationIgnored private var runs = 0
    /// The rows are those of `away`.
    @ObservationIgnored private var drewAway = false

    @ObservationIgnored let pictures = AgentChatPictures()
    @ObservationIgnored weak var list: AgentChatListController?

    @ObservationIgnored var log = AgentChatLog()
    /// The rows of a project, with what folds and the space between them.
    @ObservationIgnored private var page = ProjectStory.Page()
    @ObservationIgnored var words: [String: AgentChatWords] = [:]
    /// The rows the reader opened, kept here: a list's cells come and go.
    @ObservationIgnored var open: Set<String> = []
    @ObservationIgnored private var isWorking = false
    @ObservationIgnored private var wantsOlder = false
    /// Paths not yet asked about. One that was no file is asked again when a later message names it.
    @ObservationIgnored private var unchecked: [String] = []
    /// Older pages asked for only to fill the screen.
    @ObservationIgnored private var filled = 0
    @ObservationIgnored private var misses = 0
    /// The chat's last line when a waiting message left, by its id.
    @ObservationIgnored private var linesBefore: [String: Int64] = [:]
    @ObservationIgnored private var keptItems: [AgentChatItem] = []
    @ObservationIgnored private var keptAt = Date.distantPast
    @ObservationIgnored private var nap: Task<Void, Never>?
    @ObservationIgnored private var skipsNap = false
    @ObservationIgnored private let sleep: @MainActor (Duration) async -> Void

    init(sleep: @escaping @MainActor (Duration) async -> Void = { try? await Task.sleep(for: $0) }, find: ChatFindController? = nil) {
        self.sleep = sleep
        self.find = find ?? ChatFindController()
        self.find.chat = self
    }

    // MARK: - Asking

    /// Asks until the task is cancelled: the chat is hidden, or the app leaves the screen.
    func run(_ source: Source) async {
        pictures.load = source.picture
        misses = 0
        self.source = source
        runs += 1
        let mine = runs
        // Another run can have begun before this one has ended.
        defer { if mine == runs { self.source = nil } }
        find.chatChanged(again: false)
        await restore(source)
        while !Task.isCancelled {
            let ask = wantsOlder ? log.olderAsk ?? log.nextAsk : log.nextAsk
            wantsOlder = false
            let asked = age
            do {
                let page = try await source.page(ask)
                let made = await Self.words(for: page.items, known: words)
                guard !Task.isCancelled else { return }
                // Find heard meanwhile that the record is another one.
                guard asked == age else { continue }
                take(page, to: ask, made)
                keep(source)
                await check(source)
                guard !Task.isCancelled else { return }
            } catch {
                guard !Task.isCancelled else { return }
                if case .older = ask { wantsOlder = true }
                miss(error, source)
            }
            if phase == .tooOld { return }
            await rest(pause)
        }
    }

    /// What the phone kept, before the computer was asked.
    private func restore(_ source: Source) async {
        guard !log.isLoaded, !log.isKept, let kept = source.kept?(), !kept.items.isEmpty else { return }
        let made = await Self.words(for: kept.items, known: words)
        guard !Task.isCancelled, !log.isLoaded else { return }
        log.restore(kept.items)
        for item in made { words[item.item.id] = item }
        asOf = kept.asOf
        phase = .shown
        redraw()
        find.chatChanged(again: true)
    }

    /// Keeps what came: at once when it is new, else now and then for its time.
    private func keep(_ source: Source) {
        let now = Date()
        asOf = now
        guard let keep = source.keep, log.items != keptItems || now.timeIntervalSince(keptAt) >= 60 else { return }
        (keptItems, keptAt) = (log.items, now)
        keep(log.items, now)
    }

    private var pause: Duration {
        guard misses > 0 else { return .seconds(log.pause(working: isWorking)) }
        // 2, 4, 8 … 30 s.
        return .seconds(min(30, 2 << min(misses - 1, 4)))
    }

    private func rest(_ time: Duration) async {
        if skipsNap {
            skipsNap = false
            return
        }
        let sleep = sleep
        let nap = Task { await sleep(time) }
        self.nap = nap
        await withTaskCancellationHandler { await nap.value } onCancel: { nap.cancel() }
        if self.nap == nap { self.nap = nil }
    }

    /// Asks now, or right after the answer that is on its way.
    private func wake() {
        if let nap { nap.cancel() } else { skipsNap = true }
    }

    func retry() {
        if phase != .loading { phase = .loading }
        misses = 0
        wake()
    }

    func take(_ page: AgentChatPage, to ask: AgentChatLog.Ask, _ made: [AgentChatWords]) {
        misses = 0
        let wasKept = log.isKept, lastLine = log.lastLine, wasHeld = holdsPlace || away != nil
        log.apply(page, to: ask, keepsAbove: !isAtEnd)
        if page.reset {
            open = []
            filled = 0
            pictures.forget()
            beginsAgain()
        }
        if away != nil, log.lastLine > lastLine, !hasNews { hasNews = true }
        if let first = log.items.first { pageLines.insert(first.line) }
        for item in made {
            words[item.item.id] = item
            let new = item.paths.filter { found[$0] == nil && !unchecked.contains($0) }
            unchecked += new
        }
        if isAtEnd { log.trim() }
        if let first = log.items.first { pageLines.insert(first.line) }
        if words.count > log.items.count + (away?.log.items.count ?? 0) {
            let held = Set((log.items + (away?.log.items ?? [])).map(\.id))
            words = words.filter { held.contains($0.key) }
        }
        if phase != .shown { phase = .shown }
        if stale != nil { stale = nil }
        redraw()
        if page.reset, wasHeld { toLatest() }
        if page.reset || wasKept { find.chatChanged(again: true) } else if !page.unchanged { find.chatChanged(again: false) }
    }

    /// Asks the computer which of the new paths are files. Without an answer they stay for the next round.
    private func check(_ source: Source) async {
        while !unchecked.isEmpty {
            let asked = Array(unchecked.prefix(ChatFiles.checkLimit))
            do {
                let files = try await source.files(asked)
                if !files.isEmpty { found.merge(files) { $1 } }
            } catch {
                // Files are off, or the folder is not one to browse: no links.
                guard error is FilesRefusal else { return }
            }
            unchecked.removeAll { asked.contains($0) }
        }
    }

    private func miss(_ error: Error, _ source: Source) {
        misses += 1
        var next = phase
        var line: String?
        switch error as? AgentChatProblem {
        case .tooOld?:
            next = .tooOld
        case let .refused(_, sentence)?:
            let words = sentence.isEmpty ? "There is no chat for this agent." : sentence
            line = words
            next = .refused(words)
            // The computer says that there is none: what was kept is of no use.
            if log.isKept {
                log = AgentChatLog()
                redraw()
            }
        case nil:
            // One lost answer is nothing to tell.
            guard misses > 1 else { return }
            line = "The chat can't be updated right now. Trying again."
            next = .failed(source.describe(error))
        }
        if log.isLoaded || log.isKept {
            if stale != line { stale = line }
        } else if phase != next {
            phase = next
            weighEmpty()
        }
    }

    /// Markdown is read off the main actor, before the rows that need it are drawn.
    static func words(for items: [AgentChatItem], known: [String: AgentChatWords]) async -> [AgentChatWords] {
        let new = items.filter { !($0.kind == .tool || $0.kind == .thinking) && known[$0.id]?.item != $0 }
        guard !new.isEmpty else { return [] }
        return await Task.detached(priority: .userInitiated) { new.map { AgentChatWords($0) } }.value
    }

    func redraw() {
        if isProject { page = story?.page(log, words: words, open: open) ?? .init() }
        if let opening, log.isLoaded, topRow == nil { topRow = row(opening) }
        let next = if let away {
            AgentChatRow.rows(away.log, words: words, open: open)
        } else {
            !isProject ? AgentChatRow.rows(log, words: words, open: open, working: isWorking && !isOffline) + outbox.rows : page.rows
        }
        // Another part of the chat is no news.
        let isSamePart = away == nil && !drewAway
        drewAway = away != nil
        if next != rows {
            if isSamePart, !isAtEnd, !hasNews, let last = next.last(where: \.isContent)?.id, last != rows.last(where: \.isContent)?.id { hasNews = true }
            rows = next
        }
        if contextUsed != log.contextUsed { contextUsed = log.contextUsed }
        let pictures = AgentChatAlbum(shown.items)
        if pictures != album { album = pictures }
        weighEmpty()
    }

    private func weighEmpty() {
        // Words sent to an agent without a chat would stand there as on their way for good.
        let noChat = switch phase {
        case .refused, .tooOld: !log.isLoaded
        case .loading, .shown, .failed: false
        }
        let empty = !isProject ? log.items.isEmpty && (log.sent.isEmpty || noChat) && outbox.waiting.isEmpty : rows.isEmpty
        if empty != isEmpty { isEmpty = empty }
    }

    // MARK: - What the window tells it

    func agentWorks(_ working: Bool) {
        guard working != isWorking else { return }
        isWorking = working
        log.agentWorks(working)
        redraw()
        wake()
    }

    /// The space over a row of a project; nil in an agent's chat, whose rows have their own.
    func gap(over row: String) -> CGFloat? { !isProject ? nil : page.gap(over: row).map { CGFloat($0) } }

    private func row(_ place: OpeningPlace) -> String? {
        switch place {
        case .answer: page.opening
        case .question: page.rows.last { $0.id == "project.ask" }?.id
        }
    }

    func opens(at place: OpeningPlace) { opening = place }

    /// To this place, on a page that is open.
    func show(_ place: OpeningPlace) {
        guard let row = row(place) else { return }
        closed()
        toLatest()
        topRow = row
        list?.scrollToEnd()
    }

    /// The list stands at its end again: the reader moved, or wrote, or left the page.
    func closed() {
        opening = nil
        topRow = nil
    }

    /// What is said from now on stands after this line.
    var lastLine: Int64 { log.lastLine }

    /// The words go out now; `sent` says how it went.
    func willSend(_ text: String) -> Int {
        let id = log.send(text, working: isWorking)
        closed()
        redraw()
        toLatest()
        return id
    }

    /// A message that was on its way is gone from the list: it arrived, and stands here until the record has it.
    private func outboxChanged(from old: AgentOutbox) {
        guard outbox != old else { return }
        let going = { (box: AgentOutbox) in box.messages.filter { $0.state == .going } }
        for message in going(outbox) where linesBefore[message.id] == nil { linesBefore[message.id] = log.lastLine }
        let left = Set(outbox.messages.map(\.id))
        for message in going(old) where !left.contains(message.id) {
            let line = linesBefore.removeValue(forKey: message.id) ?? log.lastLine
            if !log.hasWords(message.text, after: line) { log.delivered(log.send(message.text, working: isWorking)) }
            wake()
        }
        touch.change(to: outbox.mark)
        redraw()
        if outbox.messages.count > old.messages.count { toLatest() }
    }

    /// These rows are on the screen. Others can be on their way already.
    func drawn(_ rows: [AgentChatRow]) {
        let waiting = rows.filter { if case .waiting = $0 { true } else { false } }
        if waiting == outbox.rows { touch.drew(outbox.mark, at: Date()) }
    }

    func pressed(_ button: OutboxRow.Button, on id: String) {
        // The button can be one of a moment ago: only what stands there now counts.
        guard touch.takes(at: Date()), let row = outbox.waiting.first(where: { $0.id == id }), (row.above + row.last).contains(button) else { return }
        outboxAction?(button, id)
    }

    func sent(_ id: Int, arrived: Bool) {
        if arrived { log.delivered(id) } else { log.failed(id) }
        redraw()
        wake()
    }

    // MARK: - What the list tells it

    func toggle(_ row: String) {
        list?.hold(row)
        open = !isProject ? AgentChatRow.toggled(row, in: shown.items, open: open) : page.toggled(row, open: open)
        redraw()
    }

    /// The first rows are near. Without the reader's hand the list is only too short to scroll, and a
    /// few pages are enough: a page of folded steps is one line.
    func nearsTop(byReader: Bool) {
        if away != nil { return widen(-1) }
        guard !wantsOlder, log.olderAsk != nil else { return }
        if byReader { filled = 0 } else if filled >= 3 { return } else { filled += 1 }
        wantsOlder = true
        wake()
    }

    func endReached(_ atEnd: Bool) {
        if seesEnd != atEnd { seesEnd = atEnd }
        let atEnd = atEnd && mayFollow
        if isAtEnd != atEnd { isAtEnd = atEnd }
        if atEnd, hasNews { hasNews = false }
    }

    /// The end of the rows is the end of the chat, and the reader was not taken to a place.
    var mayFollow: Bool { away == nil && !holdsPlace }

    func leavesEnd() { if isAtEnd { isAtEnd = false } }

    func reachesEnd() {
        if !isAtEnd { isAtEnd = true }
        if hasNews { hasNews = false }
    }
}
