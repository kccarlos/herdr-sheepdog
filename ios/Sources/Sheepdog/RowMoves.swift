import Observation
import SheepdogKit
import SwiftUI

/// What the user just did with a row (Later, Put away): the line over the dock
/// with its Undo, and which row stands open. One for the app, as the archive's.
@MainActor
@Observable
final class RowMoves {
    struct Bar: Equatable {
        let id: Int
        /// The row it is about: its computer, then its pane.
        let key: String
        let text: String
        /// "Undo" or "Try again"; nil says it only.
        let action: String?
    }

    #if DEBUG
    static var stands: Duration { .seconds(DebugLaunch.undoSeconds) }
    #else
    static let stands: Duration = .seconds(5)
    #endif

    private(set) var bar: Bar?
    /// The row whose button shows: the first tap anywhere closes it.
    var open: String?
    /// Where VoiceOver goes once a row has left or is back.
    var voiceOver: String?
    @ObservationIgnored private var run: (() -> Void)?
    @ObservationIgnored private var ends: Task<Void, Never>?
    @ObservationIgnored private var count = 0
    /// The newest move of each row: only that one says how the row stands.
    @ObservationIgnored private var newest: [String: Int] = [:]

    func begins(_ key: String) -> Int {
        count += 1
        newest[key] = count
        return count
    }

    func isNewest(_ move: Int, _ key: String) -> Bool { newest[key] == move }

    /// Cards slide under the finger when a row leaves or is back: no card of the lists
    /// takes an answer meanwhile, or the second tap of a double tap would be one.
    private(set) var hold = SlideHold()

    /// Counts what the user did with rows: a list that is held still (`ListHold`) lets go at once.
    private(set) var byHand = 0

    func movedByHand() { byHand += 1 }

    func slides() {
        let move = hold.begin()
        Task { [weak self] in
            try? await Task.sleep(for: .milliseconds(Settling.milliseconds))
            self?.hold.end(move)
        }
    }

    /// A second move takes the line; the first stays done.
    func say(_ text: String, key: String, action: String? = nil, run: (() -> Void)? = nil) {
        count += 1
        bar = Bar(id: count, key: key, text: text, action: action)
        self.run = run
        AccessibilityNotification.Announcement(action.map { "\(text). \($0) is at the bottom." } ?? text).post()
        ends?.cancel()
        // With VoiceOver it stays until the next action: 5 seconds are too few to get there.
        guard !UIAccessibility.isVoiceOverRunning else { return }
        ends = Task { [weak self] in
            try? await Task.sleep(for: Self.stands)
            if !Task.isCancelled { self?.end() }
        }
    }

    func press() {
        let run = run
        end()
        run?()
    }

    func end() {
        ends?.cancel()
        bar = nil
        run = nil
    }

    func end(for key: String) { if bar?.key == key { end() } }
}

/// An agent whose row was moved, of any computer.
struct MovedAgent: Identifiable, Equatable {
    let agent: Agent
    /// Nil for the current computer.
    let computer: String?
    /// Said only when several are paired.
    let computerName: String?
    var id: String { RowMoves.key(agent.paneID, computer) }
}

extension RowMoves {
    nonisolated static func key(_ pane: String, _ computer: String?) -> String { computer.map { "\($0)|\(pane)" } ?? pane }
}

/// Later and Put away (dev/reference/ws-contract.md). Each goes to the agent's own
/// computer. Nothing here answers a question, and nothing stops or closes an agent.
extension SessionViewModel {
    /// The agent's computer can move rows. Another one says so once its `/api/hello` was asked.
    func laterOffered(on computer: String?) -> Bool {
        guard let computer, computer != currentComputerID else {
            return demo == nil && DaemonFeatureSupport.has(PutAwayRequest.feature, handshake: linkModel.handshake,
                                                           helloFeatures: linkModel.hello?.features,
                                                           remembered: fleet.current?.features)
        }
        guard let other = session(computer) else { return false }
        return (other.hello?.features ?? other.features ?? []).contains(PutAwayRequest.feature)
    }

    /// What can be done with this agent's row now.
    func rowMove(_ agent: Agent, computer: String? = nil) -> RowMove? {
        guard laterOffered(on: computer) else { return nil }
        let questions = computer.flatMap { $0 == currentComputerID ? nil : session($0)?.questions } ?? agentsModel.questions
        return agent.rowMove(questions: questions)
    }

    /// The moved agents of every computer that answers: put off (the next one first), or put away.
    func movedAgents(_ page: MovedPage) -> [MovedAgent] {
        func here(_ list: FactoryAgentsList, _ computer: String?, _ name: String) -> [MovedAgent] {
            list.agents.moved.filter { $0.isPutOff == (page == .later) }
                .map { MovedAgent(agent: $0, computer: computer, computerName: showsComputerLabels ? name : nil) }
        }
        let all = here(agentsModel.factoryList, nil, currentComputerName)
            + otherSnapshots.filter(\.reachability.isOnline).flatMap { here($0.factoryList, $0.id, $0.name) }
        guard page == .later else { return all }
        return all.sorted { ($0.agent.attention?.later?.until ?? .distantFuture) < ($1.agent.attention?.later?.until ?? .distantFuture) }
    }

    func putAway(_ agent: Agent, computer: String? = nil) {
        guard case let .putAway(turn)? = rowMove(agent, computer: computer) else { return }
        moveRow(agent, on: moverID(computer), .putAway(PutAwayRequest(on: true, turn: turn)), says: LaterWords.isPutAway(agent.displayName))
    }

    func putOff(_ agent: Agent, until: Date, computer: String? = nil) {
        guard case let .later(id)? = rowMove(agent, computer: computer) else { return }
        moveRow(agent, on: moverID(computer), .later(LaterRequest(pendingID: id, until: until)), says: LaterWords.isBack(agent.displayName, until))
    }

    func bringBack(_ agent: Agent, computer: String? = nil) {
        guard let request = RowRequest.bringBack(agent) else { return }
        moveRow(agent, on: moverID(computer), request, says: nil)
    }

    /// The computer a move belongs to. Undo and Try again come later, when another
    /// one may be the current one, so a move never goes on with "the current one".
    private func moverID(_ computer: String?) -> String { computer ?? fleet.current?.id ?? currentComputerID }

    /// That computer as the list names it now: nil for the current one.
    private func listed(_ id: String) -> String? { id == (fleet.current?.id ?? currentComputerID) ? nil : id }

    private func moveRow(_ agent: Agent, on id: String, _ request: RowRequest, says line: String?) {
        guard let was = agent.attention else { return }
        let pane = agent.paneID, key = RowMoves.key(pane, id)
        let sent = sendRow(pane, on: id, to: request.applied(to: was), ask: { request }, again: { [weak self] _ in
            self?.moveRow(agent, on: id, request, says: line)
        })
        guard let line else { return rowMoves.end(for: key) }
        rowMoves.say(line, key: key, action: "Undo") { [weak self] in
            guard let self else { return }
            // The row is back at once; the request waits for the answer to the first.
            self.takeBack(pane, on: id, to: was) {
                switch await sent.value {
                case let .saved(undo): return undo
                case .lost: return request.contrary // it may have been saved all the same
                case .refused: return nil
                }
            }
            self.rowMoves.voiceOver = RowMoves.key(pane, self.listed(id))
        }
    }

    private func takeBack(_ pane: String, on id: String, to was: AgentAttention, ask: @escaping @MainActor () async -> RowRequest?) {
        _ = sendRow(pane, on: id, to: was, ask: ask, again: { [weak self] request in
            self?.takeBack(pane, on: id, to: was) { request }
        })
    }

    /// The row looks like `next` at once. Not taken in 4 seconds, or refused: it is back, and
    /// the line says so. Once another move of this row began, that one speaks for it.
    private func sendRow(_ pane: String, on id: String, to next: AgentAttention, ask: @escaping @MainActor () async -> RowRequest?,
                         again: @escaping @MainActor (RowRequest) -> Void) -> Task<RowSent, Never> {
        let key = RowMoves.key(pane, id), mine = rowMoves.begins(key), name = computerName(listed(id))
        func shows(_ edit: (inout AttentionOverlay) -> Void) {
            guard rowMoves.isNewest(mine, key) else { return }
            withAnimation(Theme.ease(reduceMotion: UIAccessibility.isReduceMotionEnabled)) { agentsModel.change(on: listed(id), edit) }
        }
        rowMoves.open = nil
        rowMoves.movedByHand()
        rowMoves.slides()
        shows { $0.move(pane, to: next, at: Date()) }
        return Task { () -> RowSent in
            guard let request = await ask() else {
                shows { $0.rollback(pane, .moved) }
                return .refused
            }
            shows { $0.move(pane, to: next, at: Date()) } // its 5 seconds begin with the request
            do {
                let reply = try await action({ ActionRunner.Key.agent($0, pane, "row:\(request)") }, .row, computer: id) { try await $0.moveRow(paneID: pane, request) }
                shows { $0.move(pane, to: reply.attention, at: Date()) }
                Haptics.tap()
                return .saved(undo: reply.undo)
            } catch {
                SheepdogLog.session.error("row: \(String(describing: error), privacy: .public)")
                let failure = LaterWords.failure(error, computer: name)
                let sent: RowSent = failure.again ? .lost : .refused
                guard rowMoves.isNewest(mine, key) else { return sent }
                rowMoves.slides()
                shows { $0.rollback(pane, .moved) }
                Haptics.answerFailed()
                rowMoves.say(failure.text, key: key, action: failure.again ? "Try again" : nil) { again(request) }
                return sent
            }
        }
    }
}

/// How a move ended. Lost: no answer came, so the computer may have it all the same.
private enum RowSent { case saved(undo: RowRequest), lost, refused }

/// "migrate is put away · Undo", over the dock, and over the field on an agent's page.
struct RowUndoBar: View {
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        ZStack {
            if let bar = model.rowMoves.bar {
                let layout = dynamicTypeSize.isAccessibilitySize
                    ? AnyLayout(VStackLayout(alignment: .leading, spacing: 0)) : AnyLayout(HStackLayout(spacing: 12))
                layout {
                    Text(bar.text)
                        .font(.subheadline)
                        .foregroundStyle(Theme.surface)
                        .fixedSize(horizontal: false, vertical: true)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .padding(.vertical, 8)
                        .accessibilityIdentifier("rowMoves.text")
                    if let action = bar.action {
                        Button { model.rowMoves.press() } label: {
                            Text(action)
                                .font(.subheadline.weight(.semibold))
                                .foregroundStyle(Theme.surface)
                                .frame(minWidth: 44, minHeight: 44)
                                .contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)
                        .accessibilityLabel(action == "Undo" ? "Undo: \(bar.text)" : action)
                        .accessibilityIdentifier("rowMoves.action")
                        .modifier(UndoKey(isOn: action == "Undo") { model.rowMoves.press() })
                    }
                }
                .padding(.horizontal, 18)
                .frame(minHeight: 48)
                .background(RoundedRectangle(cornerRadius: 24, style: .continuous).fill(Theme.ink))
                .transition(reduceMotion ? .opacity : .opacity.combined(with: .move(edge: .bottom)))
            }
        }
        .animation(Theme.ease(reduceMotion: reduceMotion), value: model.rowMoves.bar?.id)
    }
}
