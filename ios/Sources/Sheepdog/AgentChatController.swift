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
    /// Something came while the reader was further up.
    private(set) var hasNews = false
    /// The paths named in the replies that open a file, as written → from the agent's folder.
    private(set) var found: [String: String] = [:]
    /// The file a tap asked for.
    var openedFile: ChatFile?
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
    /// A project that is ready opens at the lead's last message, at the top of the screen.
    @ObservationIgnored var opensAtLastMessage = false
    /// That message's first row, once it is known.
    @ObservationIgnored private(set) var topRow: String?

    @ObservationIgnored let pictures = AgentChatPictures()
    @ObservationIgnored weak var list: AgentChatListController?

    @ObservationIgnored private var log = AgentChatLog()
    /// The rows of a project, with what folds and the space between them.
    @ObservationIgnored private var page = ProjectStory.Page()
    @ObservationIgnored private var words: [String: AgentChatWords] = [:]
    /// The rows the reader opened, kept here: a list's cells come and go.
    @ObservationIgnored private var open: Set<String> = []
    @ObservationIgnored private var isWorking = false
    @ObservationIgnored private var wantsOlder = false
    /// Paths not yet asked about. One that was no file is asked again when a later message names it.
    @ObservationIgnored private var unchecked: [String] = []
    /// Older pages asked for only to fill the screen.
    @ObservationIgnored private var filled = 0
    @ObservationIgnored private var misses = 0
    @ObservationIgnored private var nap: Task<Void, Never>?
    @ObservationIgnored private var skipsNap = false
    @ObservationIgnored private let sleep: @MainActor (Duration) async -> Void

    init(sleep: @escaping @MainActor (Duration) async -> Void = { try? await Task.sleep(for: $0) }) {
        self.sleep = sleep
    }

    // MARK: - Asking

    /// Asks until the task is cancelled: the chat is hidden, or the app leaves the screen.
    func run(_ source: Source) async {
        pictures.load = source.picture
        misses = 0
        while !Task.isCancelled {
            let ask = wantsOlder ? log.olderAsk ?? log.nextAsk : log.nextAsk
            wantsOlder = false
            do {
                let page = try await source.page(ask)
                let made = await Self.words(for: page.items, known: words)
                guard !Task.isCancelled else { return }
                take(page, to: ask, made)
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

    private func take(_ page: AgentChatPage, to ask: AgentChatLog.Ask, _ made: [AgentChatWords]) {
        misses = 0
        log.apply(page, to: ask)
        if page.reset {
            open = []
            filled = 0
            pictures.forget()
        }
        for item in made {
            words[item.item.id] = item
            let new = item.paths.filter { found[$0] == nil && !unchecked.contains($0) }
            unchecked += new
        }
        if isAtEnd { log.trim() }
        if words.count > log.items.count {
            let held = Set(log.items.map(\.id))
            words = words.filter { held.contains($0.key) }
        }
        if phase != .shown { phase = .shown }
        if stale != nil { stale = nil }
        redraw()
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
        case nil:
            // One lost answer is nothing to tell.
            guard misses > 1 else { return }
            line = "The chat can't be updated right now. Trying again."
            next = .failed(source.describe(error))
        }
        if log.isLoaded {
            if stale != line { stale = line }
        } else if phase != next {
            phase = next
            weighEmpty()
        }
    }

    /// Markdown is read off the main actor, before the rows that need it are drawn.
    private static func words(for items: [AgentChatItem], known: [String: AgentChatWords]) async -> [AgentChatWords] {
        let new = items.filter { !($0.kind == .tool || $0.kind == .thinking) && known[$0.id]?.item != $0 }
        guard !new.isEmpty else { return [] }
        return await Task.detached(priority: .userInitiated) { new.map { AgentChatWords($0) } }.value
    }

    private func redraw() {
        if isProject { page = story?.page(log, words: words, open: open) ?? .init() }
        if opensAtLastMessage, log.isLoaded, topRow == nil { topRow = story?.hasAllInText == true ? "project.line" : page.lastMessage }
        let next = !isProject ? AgentChatRow.rows(log, words: words, open: open, working: isWorking) : page.rows
        if next != rows {
            if !isAtEnd, !hasNews, let last = next.last(where: \.isContent)?.id, last != rows.last(where: \.isContent)?.id { hasNews = true }
            rows = next
        }
        if contextUsed != log.contextUsed { contextUsed = log.contextUsed }
        let pictures = AgentChatAlbum(log.items)
        if pictures != album { album = pictures }
        weighEmpty()
    }

    private func weighEmpty() {
        // Words sent to an agent without a chat would stand there as on their way for good.
        let noChat = switch phase {
        case .refused, .tooOld: !log.isLoaded
        case .loading, .shown, .failed: false
        }
        let empty = !isProject ? log.items.isEmpty && (log.sent.isEmpty || noChat) : rows.isEmpty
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

    /// The page is left: the next time it opens at its end, as every chat.
    func closed() {
        opensAtLastMessage = false
        topRow = nil
    }

    /// What is said from now on stands after this line.
    var lastLine: Int64 { log.lastLine }

    /// The words go out now; `sent` says how it went.
    func willSend(_ text: String) -> Int {
        let id = log.send(text, working: isWorking)
        redraw()
        list?.scrollToEnd()
        return id
    }

    func sent(_ id: Int, arrived: Bool) {
        if arrived { log.delivered(id) } else { log.failed(id) }
        redraw()
        wake()
    }

    // MARK: - What the list tells it

    func toggle(_ row: String) {
        list?.hold(row)
        open = !isProject ? AgentChatRow.toggled(row, in: log.items, open: open) : page.toggled(row, open: open)
        redraw()
    }

    /// The first rows are near. Without the reader's hand the list is only too short to scroll, and a
    /// few pages are enough: a page of folded steps is one line.
    func nearsTop(byReader: Bool) {
        guard !wantsOlder, log.olderAsk != nil else { return }
        if byReader { filled = 0 } else if filled >= 3 { return } else { filled += 1 }
        wantsOlder = true
        wake()
    }

    func endReached(_ atEnd: Bool) {
        if isAtEnd != atEnd { isAtEnd = atEnd }
        if atEnd, hasNews { hasNews = false }
    }
}
