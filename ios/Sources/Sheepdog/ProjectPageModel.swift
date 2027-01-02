import SheepdogKit
import SwiftUI

/// The projects' pages that were opened, kept while the app runs: a page shows its text at once when it
/// is opened again, and a list card and the page know the same of an answer on its way.
@MainActor
@Observable
final class ProjectPages {
    /// Just archived: "Undo" stands for 5 seconds.
    struct Archived: Equatable {
        let route: ProjectRoute
        let name: String
    }

    private(set) var archived: Archived?
    /// On the screen now. Nobody is told by a notification what stands before them.
    @ObservationIgnored private(set) var shown: Set<ProjectRoute> = []
    @ObservationIgnored private var pages: [ProjectRoute: ProjectPageModel] = [:]
    @ObservationIgnored private var undoEnds: Task<Void, Never>?

    func page(_ route: ProjectRoute, _ session: SessionViewModel) -> ProjectPageModel {
        if let page = pages[route] { return page }
        let page = ProjectPageModel(route, session)
        pages[route] = page
        return page
    }

    func shows(_ route: ProjectRoute, _ on: Bool) {
        if on { shown.insert(route) } else { shown.remove(route) }
    }

    func didArchive(_ route: ProjectRoute, name: String) {
        archived = Archived(route: route, name: name)
        undoEnds?.cancel()
        undoEnds = Task { [weak self] in
            try? await Task.sleep(for: .seconds(5))
            if !Task.isCancelled { self?.archived = nil }
        }
        AccessibilityNotification.Announcement("Archived. Undo is at the bottom.").post()
    }

    func endUndo() {
        undoEnds?.cancel()
        archived = nil
    }
}

/// One project's page: its conversation, the words on their way, and the question that stands over the
/// field. What the computer says of the project is in its `ProjectStore`.
@MainActor
@Observable
final class ProjectPageModel {
    let route: ProjectRoute
    @ObservationIgnored private weak var session: SessionViewModel?
    @ObservationIgnored let chat = AgentChatController()

    private(set) var answering: ProjectAnswering?
    private(set) var answerError: (n: Int64, text: String)?
    /// The decision the field answers now: "Say something else".
    var writesTo: ProjectDecision? { ownAnswer.decision }
    private var ownAnswer = ProjectOwnAnswer()
    /// The words of that answer. Not the message's: both can be begun.
    let answerDraft = PromptDraft()
    /// The question that was asked for with "1 of 2"; else the oldest.
    private var front: String?
    private var outbox = ProjectOutbox()
    /// An act of the notices or the menu that is on its way, and why the last one failed.
    private(set) var isActing = false
    private(set) var actError: String?
    private(set) var isStopping = false
    /// The green tick stays for this visit.
    private(set) var isFresh = false
    /// Why words that wait could not be changed or taken back.
    private(set) var heldError: String?
    /// The first message of a project that has not started, and why its start failed.
    private(set) var beginning = ProjectBeginning.Step.none
    private(set) var startError: String?
    /// No answer came: nobody knows yet whether it started.
    private(set) var isStartUnsure = false
    private var offeredDraft: String?
    /// What was ticked and started on the cards, by their number.
    private(set) var cards: [Int64: ProjectCardState] = [:]
    /// The suggestions this device started: their page becomes the thread's.
    private(set) var startedHere: Set<String> = []
    private var wasRead = false
    /// What each window has open beside the conversation, or in its place. Two windows share this model.
    @ObservationIgnored private var places: [UUID?: ProjectDetailPlace] = [:]

    init(_ route: ProjectRoute, _ session: SessionViewModel) {
        self.route = route
        self.session = session
        chat.isProject = true
    }

    // MARK: - What is open beside it on iPad

    func place(_ scene: UUID?) -> ProjectDetailPlace {
        if let place = places[scene] { return place }
        let place = ProjectDetailPlace()
        places[scene] = place
        return place
    }

    /// The thread it is about: of a suggestion that was started, its thread.
    private func thread(of item: ProjectDetailPlace.Item) -> String? {
        switch item {
        case let .thread(id): id
        case let .suggestion(id): ProjectBrief.find(id, in: detail).flatMap { found in detail?.thread(found.item.run)?.id }
        }
    }

    /// The row of a started suggestion and the name of its thread lead to the same page.
    func isSame(_ one: ProjectDetailPlace.Item, _ other: ProjectDetailPlace.Item) -> Bool {
        if one == other { return true }
        guard let run = thread(of: one) else { return false }
        return run == thread(of: other)
    }

    /// A suggestion that was started from here has become its thread.
    func shown(_ item: ProjectDetailPlace.Item) -> ProjectDetailPlace.Item {
        guard case let .suggestion(id) = item, startedHere.contains(id), let run = thread(of: item) else { return item }
        return .thread(run)
    }

    /// The question of a thread.
    private func question(of run: String) -> ProjectAsk? {
        queue.first { if case let .permission(_, asker, _) = $0 { asker == run } else { false } }
    }

    /// Puts the question of a thread over the field, if it asks one.
    func bringForward(_ run: String) {
        if let ask = question(of: run) { front = ask.id }
    }

    /// Something in this project needs the owner that is not on the page of this thread.
    func asksBesides(_ item: ProjectDetailPlace.Item) -> Bool {
        let own = thread(of: item).flatMap(question)?.id
        return queue.contains { $0.id != own }
    }

    // MARK: - What the page shows

    var computer: ComputerModel? { session?.fleet.model(route.computerID) }
    var store: ProjectStore? { computer?.projects }
    var detail: ProjectDetail? { store?.details[route.id] }
    /// Also from the list, before the page is read.
    var head: ProjectHead? { (detail?.head ?? store?.head(route.id)).map { ProjectBeginning.head($0, beginning) } }
    /// No message yet: the page says how to begin.
    var isEmpty: Bool { head?.notStarted == true }
    var isGone: Bool { store?.gone.contains(route.id) == true }
    var problem: String? { store?.problems[route.id] }

    /// The lead's agent in the list, while it runs.
    var lead: Agent? { head.flatMap { agent($0.lead.paneID) } }

    private func agent(_ pane: String) -> Agent? {
        pane.isEmpty ? nil : computer?.agents.first { $0.paneID == pane }
    }

    var queue: [ProjectAsk] {
        guard let detail else { return [] }
        return ProjectAsk.queue(detail, questions: computer?.questions ?? [])
    }

    /// The question over the field, and its place in the queue.
    func asked(_ queue: [ProjectAsk]) -> (ask: ProjectAsk, place: String?)? {
        guard let index = queue.firstIndex(where: { $0.id == front }) ?? queue.indices.first else { return nil }
        return (queue[index], queue.count > 1 ? "\(index + 1) of \(queue.count)" : nil)
    }

    /// Who asks over the field, for a voice call: the microphone pauses for another than the called agent.
    var asker: VoiceCallPage.Asker? {
        if writesTo != nil { return .project }
        switch asked(queue)?.ask {
        case let .permission(question, _, _)?: return .agent(question.paneID)
        case .decision?: return .project
        case nil: return nil
        }
    }

    func showNext(_ queue: [ProjectAsk]) {
        guard let index = queue.firstIndex(where: { $0.id == asked(queue)?.ask.id }) else { return }
        front = queue[(index + 1) % queue.count].id
    }

    var field: ProjectField {
        guard let head else { return .open }
        let pane = head.lead.paneID
        let leadAsks = computer?.questions.contains { !pane.isEmpty && $0.paneID == pane && head.questionIDs.contains($0.id) } == true
        return ProjectField(head, leadAsks: leadAsks)
    }

    /// The pane of a run, the lead's too.
    func pane(of run: String) -> String? {
        if run == head?.lead.run { return head?.lead.paneID.trimmedOrNil }
        return detail?.thread(run)?.paneID.trimmedOrNil
    }

    /// "Stopping… 2 of 3 stopped", from the tap until the turns have ended.
    var stoppingLine: String? {
        if let stop = detail?.stop, stop.isRunning, stop.of > 0 { return "Stopping… \(stop.done) of \(stop.of) stopped" }
        return isStopping ? "Stopping…" : nil
    }

    // MARK: - The conversation

    /// What the chat draws beside the messages, and what the page watches.
    struct Story: Equatable {
        var held: HeldMessage?
        var unsent: [ProjectUnsent]
        var beginning: ProjectBeginning.Step
        var cards: [Int64: ProjectCardState]
        var isShut: Bool
    }

    var story: Story { Story(held: lead?.heldMessage, unsent: outbox.unsent, beginning: beginning, cards: cards, isShut: isShut) }

    /// Nothing that is tapped here can arrive now.
    var isShut: Bool { session?.isReachable(route.computerID) != true }

    /// What stands between the messages changed. The page tells the chat, which draws both.
    /// - Parameter inText: the largest text, where the line and the question scroll with the conversation.
    func tellChat(inText: Bool) {
        guard var detail else { return }
        detail.head = ProjectBeginning.head(detail.head, beginning)
        chat.story = ProjectStory(detail: detail, held: lead?.heldMessage, unsent: outbox.unsent, hasAllInText: inText, cards: cards, isShut: isShut)
        chat.agentWorks(detail.head.lead.state == .working)
    }

    /// The page came on the screen. One that is ready, and was not opened since, opens at the answer: the
    /// lead's last message.
    func opened() {
        guard let head, ProjectsSeen.shared.isNew(head, on: route.computerID) else { return }
        chat.opensAtLastMessage = true
        seen()
    }

    /// It is ready, or became so while the page is open.
    func seen() {
        guard let head, ProjectsSeen.shared.isNew(head, on: route.computerID) else { return }
        isFresh = true
        ProjectsSeen.shared.opened(head, on: route.computerID)
    }

    /// The page is in front, so what is ready there is read on every device.
    func tellOpened() {
        guard let head, let store else { return }
        Task { await store.opened(head) }
    }

    func closed() {
        keepUnsent()
        chat.closed()
        front = nil
        isFresh = false
        actError = nil
        heldError = nil
    }

    /// Words that did not arrive go back to where they are kept: the page goes away.
    func keepUnsent() {
        guard let draft else { return }
        for words in outbox.putBack().reversed() { draft.putBack(words) }
    }

    // MARK: - Words

    /// Kept on this device until they are sent, as an agent's are.
    var draft: PromptDraft? { session?.agentDrafts.project(computer: route.computerID, id: route.id) }

    /// Words of a start that failed elsewhere, or before the app was closed, come back into the field.
    func takeDraft() {
        guard let detail, let draft else { return }
        // They did arrive, though their answer was lost, maybe before the app was closed: not a second time.
        if ProjectBeginning.took(draft.text, detail), !wasRead || draft.text.trimmedOrNil == offeredDraft?.trimmedOrNil { draft.text = "" }
        wasRead = true
        guard let words = ProjectBeginning.returned(detail, beginning, field: draft.text, offered: offeredDraft) else { return }
        offeredDraft = words
        draft.text = words
        isStartUnsure = false
        if startError == nil { startError = "Send it again, or change it first." }
    }

    /// One of the two ways to begin. A second tap finds the message on its way.
    func begin(_ starter: ProjectBeginning.Starter) {
        if isEmpty { send(starter.words(suggests: computer?.facts.offers(Projects.suggestFeature) == true)) }
    }

    func send(_ text: String) {
        let words = text.trimmingCharacters(in: .whitespacesAndNewlines)
        send(words, key: outbox.key(for: words))
    }

    func tryAgain(_ words: ProjectUnsent) { send(words.text, key: outbox.again(words)) }

    /// The words leave the field at once and stand in the conversation before the computer has them.
    private func send(_ words: String, key: String) {
        guard !words.isEmpty, let store, let draft else { return }
        let begins = isEmpty
        if begins {
            beginning = .going
            startError = nil
            isStartUnsure = false
        }
        draft.sending(words)
        draft.clear(sent: words)
        let line = chat.lastLine
        let shown = chat.willSend(words)
        Haptics.tap()
        Task {
            do {
                let said = try await store.say(route.id, words, key: key)
                // Also when the one before it failed meanwhile: then this is the first.
                if begins || isEmpty {
                    beginning = .arrived
                    // They are the goal now: read it before the bubble goes.
                    await store.read(route.id)
                }
                outbox.delivered()
                draft.finished(words, arrived: true)
                // Held words have a row of their own, with the ways to change them.
                chat.sent(shown, arrived: !said.isHeld)
            } catch {
                let why = store.words(error)
                let isUnsure = ActionRunner.isTransport(error)
                if begins, isUnsure {
                    // The lead may run, only the answer was lost: the project says it.
                    await store.read(route.id)
                    if ProjectBeginning.took(words, detail) {
                        beginning = .arrived
                        draft.finished(words, arrived: true)
                        chat.sent(shown, arrived: false)
                        return
                    }
                }
                chat.sent(shown, arrived: false)
                outbox.failed(shown, words, key: key, after: line, error: error, why: why)
                if begins {
                    // The page is empty again, with the words back in the field.
                    beginning = .none
                    startError = why
                    isStartUnsure = isUnsure
                    offeredDraft = words
                }
                // An empty page has no conversation in which they could wait.
                if begins || isEmpty { keepUnsent() }
                // The app is not in front any more, and may end: the words go where they are kept.
                if session?.projectPages.shown.contains(route) != true { keepUnsent() }
                draft.finished(words, arrived: false)
                Haptics.answerFailed()
                AccessibilityNotification.Announcement(begins ? "\(startTitle). \(why)" : ProjectOutbox.isUnsure(error) ? why : "Not sent. \(why)").post()
            }
        }
    }

    /// Over the words that came back.
    var startTitle: String { isStartUnsure ? "No answer. It may have started" : "The agent did not start" }

    enum HeldStep { case change, takeBack }

    /// The words that wait until the lead is done.
    func held(_ step: HeldStep) {
        guard let session, let agent = lead, let held = agent.heldMessage else { return }
        let computer = session.other(than: route.computerID)
        heldError = nil
        Task {
            do {
                let words = try await session.takeHeldMessage(paneID: agent.paneID, id: held.id, computer: computer)
                if step == .change { draft?.putBack(words) }
                Haptics.tap()
            } catch {
                heldError = session.requestFailure(error, for: route.computerID).message
                Haptics.answerFailed()
            }
        }
    }

    // MARK: - Answers

    func choose(_ decision: ProjectDecision, option: Int) {
        answer(decision, .choose(decision.n, option: option), option: option)
    }

    func dismiss(_ decision: ProjectDecision) { answer(decision, .dismiss(decision.n), option: nil) }

    /// "Say something else".
    func write(to decision: ProjectDecision) {
        if ownAnswer.begin(decision) { answerDraft.text = "" }
    }

    /// Back to the answers.
    func stopWriting() { ownAnswer.end() }

    /// The decision may have been answered elsewhere.
    func checkAnswer() {
        if answering == nil { ownAnswer.check(detail) }
    }

    func answerInOwnWords() {
        guard let decision = writesTo, let words = answerDraft.text.trimmedOrNil else { return }
        answer(decision, .answer(decision.n, words: words), option: nil) { [weak self] in
            self?.answerDraft.text = ""
            self?.stopWriting()
        }
    }

    /// The card leaves only when the computer has taken the answer.
    private func answer(_ decision: ProjectDecision, _ act: ProjectAct, option: Int?, done: @escaping () -> Void = {}) {
        guard answering == nil, let store else { return }
        answering = ProjectAnswering(n: decision.n, option: option)
        answerError = nil
        Haptics.tap()
        let slow = Task { [weak self] in
            try? await Task.sleep(for: .seconds(1))
            if !Task.isCancelled { self?.answering?.isSlow = true }
        }
        Task {
            do {
                try await store.act(route.id, act)
                done()
                Haptics.answered()
            } catch {
                answerError = (decision.n, store.words(error))
                Haptics.answerFailed()
                AccessibilityNotification.Announcement("Not taken. \(store.words(error))").post()
            }
            slow.cancel()
            answering = nil
            checkAnswer()
        }
    }

    // MARK: - Suggested threads

    func tick(_ card: ProjectSuggestions, _ id: String) {
        guard cards[card.n]?.going.isEmpty != false else { return }
        cards[card.n] = ProjectCardState(kept: card.tapped(id, cards[card.n]?.kept))
        Haptics.tap()
    }

    /// Starts what is ticked, or the one on its own page. One tap is one request: without an answer the
    /// project is read until it says what became of it, and the card starts nothing until then.
    func start(_ card: ProjectSuggestions, _ only: [String]? = nil) {
        let n = card.n, ticks = card.ticks(cards[n]?.kept), items = card.inOrder(only ?? ticks)
        guard !items.isEmpty, !isShut, let store, cards[n]?.going.isEmpty != false else { return }
        cards[n] = ProjectCardState(kept: ticks, going: items)
        startedHere.formUnion(items)
        Haptics.tap()
        Task {
            var says = ""
            do {
                try await store.act(route.id, .startSuggested(card: n, items))
                Haptics.answered()
            } catch {
                Haptics.answerFailed()
                if ProjectCardState.isLost(error) {
                    cards[n]?.says = ProjectCardState.noAnswer
                    AccessibilityNotification.Announcement(ProjectCardState.noAnswer).post()
                    await lookAgain()
                } else {
                    says = store.words(error)
                    AccessibilityNotification.Announcement("Not started. \(says)").post()
                    await store.read(route.id)
                }
            }
            cards[n]?.going = []
            cards[n]?.says = says
            startedHere.subtract(items.filter { ProjectBrief.find($0, in: detail)?.item.run.isEmpty != false })
        }
    }

    /// Until the computer said how the project stands, or is no longer paired.
    private func lookAgain() async {
        while let store, await !store.read(route.id) {
            try? await Task.sleep(for: .seconds(4))
        }
    }

    // MARK: - Acts

    /// True when the computer did it. Else `actError` says why, where the tap was.
    @discardableResult
    func act(_ act: ProjectAct) async -> Bool {
        guard let store else { return false }
        isActing = true
        actError = nil
        defer { isActing = false }
        do {
            try await store.act(route.id, act)
            Haptics.tap()
            return true
        } catch {
            actError = store.words(error)
            Haptics.answerFailed()
            AccessibilityNotification.Announcement(store.words(error)).post()
            return false
        }
    }

    func stopAll() {
        guard !isStopping else { return }
        isStopping = true
        Haptics.stop()
        Task {
            await act(.stopAll)
            isStopping = false
        }
    }

    func forgetError() { if actError != nil { actError = nil } }
}
