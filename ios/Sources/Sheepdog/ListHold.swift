import Observation
import SheepdogKit
import SwiftUI
import UIKit

/// What a list of agents is drawn from: all of it that can move a row.
struct ListShown {
    var factory: FactoryAgentsList
    /// The current computer's.
    var questions: [PendingAction] = []
    var projects = ProjectsList()
    var computers: [ComputerSnapshot] = []
    /// The voice's card, which stays a moment after its answer.
    var approval: ApprovalFlow.Card?
    /// By computer.
    var plans: [String: [AssistantPlan]] = [:]
    var ended: [EndedAgent] = []
    var moved: [MovedPage: [MovedAgent]] = [:]
    /// The current computer's id.
    var currentID = ""
    /// By computer: the list as it was last seen, in place of a live one, and why nothing of one is shown.
    var kept: [String: KeptFlock] = [:]
    var turnedDown: [String: OfflineLine] = [:]
    /// The iPad's sidebar only.
    var sidebar: SidebarSections?

    private var others: [ComputerSnapshot] { computers.filter { !$0.isCurrent && $0.reachability.isOnline && !isAway($0.id) } }

    /// A computer that cannot be reached: what the app still has of it is old. Nil is the current one.
    func isAway(_ computer: String?) -> Bool {
        let id = computer ?? currentID
        return kept[id] != nil || turnedDown[id] != nil
    }

    /// The row of `was` with the agent's words of now. `computer` is another computer's id. One that
    /// does not answer says nothing about its agents: they have not closed.
    func row(_ was: Agent, on computer: String?) -> StillRow {
        guard !isAway(computer) else { return StillRow(was) }
        guard let computer else { return StillRow(was: was, now: factory.agents.all.first { $0.paneID == was.paneID }) }
        guard let other = computers.first(where: { $0.id == computer }), other.reachability.isOnline else { return StillRow(was) }
        return StillRow(was: was, now: other.agents.first { $0.paneID == was.paneID })
    }

    private struct Place {
        var agent: Agent
        /// Another computer's id.
        var computer: String?
        var question: String?
        var key: String { RowMoves.key(agent.paneID, computer) }
    }

    /// Its agents, as they belong.
    private var agents: [Place] {
        func here(_ list: FactoryAgentsList, _ questions: [PendingAction], _ computer: String?) -> [Place] {
            list.agents.running.map { agent in
                Place(agent: agent, computer: computer, question: questions.first { $0.paneID == agent.paneID && $0.factory == nil }?.id)
            }
        }
        // A kept list asks nothing.
        return (isAway(nil) ? [] : here(factory, questions, nil)) + others.flatMap { here($0.factoryList, $0.questions, $0.id) }
    }

    var order: [String] { agents.map(\.key) }

    /// The agents that need the user, in the list's order.
    var waiting: [NewQuestions.Waiting] {
        agents.filter { $0.agent.group == .needsYou }.map {
            NewQuestions.Waiting(key: $0.key, paneID: $0.agent.paneID, computer: $0.computer, question: $0.question)
        }
    }

    /// Changes when a row would move or get another height: who stands where, and which lines it has.
    var places: [String] {
        var all: [String] = []
        for place in agents {
            let agent = place.agent
            let began = agent.firstSeen.map { "\($0.timeIntervalSince1970)" } ?? ""
            let lines = "\(agent.cardLine != nil) \(agent.shownPlan != nil) \(agent.workLine != nil) \(agent.shownFailed != nil) \(agent.codeParts.count) \(agent.lastBlock?.unread == true)"
            all.append("\(place.key) \(agent.group.rawValue) \(place.question ?? "") \(began) \(lines)")
        }
        for (id, flock) in kept.sorted(by: { $0.key < $1.key }) { all += flock.shown.map { "kept \(id) \($0.paneID)" } }
        all += turnedDown.keys.sorted().map { "off \($0)" }
        for list in [factory] + others.map(\.factoryList) {
            all += list.items.map { "\($0.id) \($0.stateWord) \($0.coordinatorBlocked)" }
            all += list.factoryAsks.map(\.id)
        }
        all += projects.needsYou.map { "needs \($0.head.id)" }
        all += projects.others.map(\.head.id)
        all += computers.map { "\($0.id) \($0.isCurrent) \($0.reachability.isOnline)" }
        all += plans.values.flatMap { $0.map(\.id) }.sorted()
        all.append("\(factory.agents.notRunning.count) \(ended.count) \(moved[.later]?.count ?? 0) \(moved[.putAway]?.count ?? 0)")
        return all
    }
}

/// Holds one list of agents still while a finger is on it (`StillList`), and knows which of its rows
/// are in view.
@MainActor
@Observable
final class ListHold {
    private(set) var isHeld = false
    /// A finger is on the list. What it is about to press stays until it leaves.
    private(set) var isTouched = false
    /// Without motion the rows do not move, they fade in where they belong.
    private(set) var isFading = false
    private(set) var inView: Set<String> = []
    private(set) var questions = NewQuestions()

    struct Browsed: Identifiable {
        let agent: Agent
        /// Another computer's id.
        let computer: String?
        let subtitle: String?
        let showsFiles: Bool
        var id: String { RowMoves.key(agent.paneID, computer) }
    }
    var browsed: Browsed?

    /// The answers of the list wait after its rows have moved (`RowMoves.slides`).
    @ObservationIgnored var moves: RowMoves?
    @ObservationIgnored private var still = StillList<ListShown>()
    @ObservationIgnored private var cards = StillQuestions()
    @ObservationIgnored private var heights: [String: RowHeight] = [:]
    @ObservationIgnored private var visible: [UUID: String] = [:]
    @ObservationIgnored private var live: ListShown?
    /// `ListShown.places` as the hold began.
    @ObservationIgnored private var drawnPlaces: [String] = []
    @ObservationIgnored private var over: Task<Void, Never>?
    /// The rows are on their way to their places.
    @ObservationIgnored private var settles: Task<Void, Never>?
    /// The user asked to be taken to a card: its answers wait until the scrolling has ended.
    @ObservationIgnored private var travels = false

    private var now: TimeInterval { ProcessInfo.processInfo.systemUptime }

    /// The list as it is drawn. Kept, because each of its rows asks.
    @ObservationIgnored private(set) var drawn: ListShown?

    /// First in the body of the view: how the list is now. `drawn` is what to draw.
    func take(_ live: ListShown) {
        self.live = live
        drawn = isHeld ? still.shown(live) : live
    }

    /// A row with its words of now.
    func row(_ agent: Agent, on computer: String?) -> StillRow { isHeld ? live?.row(agent, on: computer) ?? StillRow(agent) : StillRow(agent) }

    /// A card of a computer that went away meanwhile stays, and takes no answer. `computer` is another
    /// computer's id.
    func question(_ key: String, on computer: String?, now: ApprovalFlow.Card?) -> (card: ApprovalFlow.Card?, isOver: Bool) {
        isHeld ? cards.shown(key, now: live?.isAway(computer) == true ? nil : now) : (now, false)
    }

    // MARK: - What holds it

    /// `drawn` and `cards` are what is on the screen: the rows, and the questions that stand on them.
    func touch(_ drawn: ListShown, cards: () -> [String: ApprovalFlow.Card]) {
        travels = false
        isTouched = true
        still.touch(drawn, at: now)
        hold(drawn, cards)
    }

    func lift() {
        isTouched = false
        still.lift(at: now)
        wait()
    }

    func scrolls(_ phase: ScrollPhase, _ drawn: ListShown, cards: () -> [String: ApprovalFlow.Card]) {
        still.scrolls(phase != .idle, byUser: phase == .tracking || phase == .interacting, drawn, at: now)
        hold(drawn, cards)
        if phase == .idle, travels {
            travels = false
            moves?.slides()
        }
    }

    func focusMoved(_ drawn: ListShown, cards: () -> [String: ApprovalFlow.Card]) {
        still.focusMoved(drawn, at: now)
        hold(drawn, cards)
    }

    private func hold(_ drawn: ListShown, _ cards: () -> [String: ApprovalFlow.Card]) {
        if still.isHeld, !isHeld {
            self.cards = StillQuestions(cards())
            heights = [:]
            drawnPlaces = drawn.places
            isHeld = true
        }
        wait()
    }

    private func wait() {
        over?.cancel()
        guard isHeld, let end = still.hold.end, end.isFinite else { return }
        over = Task { [weak self] in
            guard let self else { return }
            try? await Task.sleep(for: .seconds(max(0, end - self.now)))
            guard !Task.isCancelled else { return }
            if self.still.releaseIfOver(at: self.now) { self.released() } else { self.wait() }
        }
    }

    /// The hold ends now: the user has moved a row, or wants to go to a card.
    func end() {
        over?.cancel()
        still.release()
        released()
    }

    /// The list, or the app, goes out of sight: the end of a touch may never be told.
    func leave() {
        end()
        isTouched = false
        still = StillList()
    }

    /// "1 needs you" was tapped.
    func travel() {
        end()
        travels = true
        moves?.slides()
    }

    private func released() {
        guard isHeld else { return }
        drawn = live
        let moved = drawnPlaces != live?.places
        settles?.cancel()
        if moved { moves?.slides() }
        if moved, UIAccessibility.isReduceMotionEnabled {
            isHeld = false
            isFading = true
        } else {
            withAnimation(Theme.rows) { isHeld = false }
        }
        drawnPlaces = []
        settles = Task { [weak self] in
            if self?.isFading == true {
                try? await Task.sleep(for: .milliseconds(20))
                withAnimation(.linear(duration: 0.15)) { self?.isFading = false }
            }
            // Until the rows have arrived, what is in view says nothing.
            try? await Task.sleep(for: .milliseconds(400))
            guard !Task.isCancelled, let self else { return }
            self.settles = nil
            self.see()
        }
    }

    // MARK: - Heights

    struct RowHeight: Equatable {
        /// What of the row was open.
        var open: String
        var height: CGFloat
    }

    func height(_ id: String) -> RowHeight? { heights[id] }
    /// A row that leaves the screen keeps its height for when it is back.
    func keep(_ height: RowHeight?, of id: String) { if isHeld { heights[id] = height } }

    // MARK: - Who needs the user

    func waiting(_ waiting: [NewQuestions.Waiting]) {
        var next = questions
        next.take(waiting, isHeld: isHeld)
        if next != questions { questions = next }
        see()
    }

    func row(_ key: String, token: UUID, visible isVisible: Bool) {
        visible[token] = isVisible ? key : nil
        let next = Set(visible.values)
        if next != inView { inView = next }
        see()
    }

    private func see() {
        guard !isHeld, settles == nil else { return }
        var next = questions
        next.see(inView)
        if next != questions { questions = next }
    }

    var away: [NewQuestions.Waiting] { questions.away(inView: inView) }
    func isBelow(_ key: String) -> Bool { NewQuestions.isBelow(key, order: live?.order ?? [], inView: inView) }
}

private struct ListHoldKey: EnvironmentKey {
    static let defaultValue: ListHold? = nil
}

extension EnvironmentValues {
    /// The list a row stands in, when it can be held still.
    var listHold: ListHold? {
        get { self[ListHoldKey.self] }
        set { self[ListHoldKey.self] = newValue }
    }
}

extension SessionViewModel {
    /// The iPad's lists as they are now. `computers` are the sections, none with one computer.
    func listShown(_ computers: [ComputerSnapshot]) -> ListShown {
        let ids = computers.map(\.id) + [currentComputerID]
        return ListShown(
            factory: agentsModel.factoryList, questions: agentsModel.questions, projects: projectsList, computers: computers, approval: approval,
            plans: Dictionary(ids.map { ($0, fleet.model($0)?.openPlans ?? []) }, uniquingKeysWith: { a, _ in a }),
            ended: endedAgents, moved: [.later: movedAgents(.later), .putAway: movedAgents(.putAway)],
            currentID: currentComputerID, kept: keptFlocks(ids), turnedDown: turnedDown(ids)
        )
    }
}
