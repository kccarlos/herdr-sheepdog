import Foundation
import Observation

/// What this device does with the cards of one project: the ticks, and the starts. One tap is one request.
/// Without an answer nobody knows what became of it, so the card stays locked and the project is read until it
/// says so.
@MainActor
@Observable
public final class ProjectStarts {
    public enum Event: Equatable, Sendable {
        case ticked, sent, started
        /// No answer came.
        case lost
        /// Why nothing started, as a sentence.
        case refused(String)
    }

    /// What was ticked and started on the cards, by their number.
    public private(set) var cards: [Int64: ProjectCardState] = [:]
    /// The suggestions this device started: their page becomes the thread's.
    public private(set) var here: Set<String> = []
    /// Starts without an answer, until the project says what became of them.
    @ObservationIgnored private var lost: [Int64: Lost] = [:]
    @ObservationIgnored private var looking: Set<Int64> = []
    @ObservationIgnored private let project: String
    @ObservationIgnored private let store: @MainActor () -> ProjectStore?
    @ObservationIgnored private let tell: @MainActor (Event) -> Void
    @ObservationIgnored private let pause: Duration
    /// The page is on the screen: only then a project is read again and again.
    @ObservationIgnored private var isShown = false

    private struct Lost {
        var items: [String]
        /// Failures the card had before: a new one is the answer to this start.
        var failures: [String: ProjectSuggestion.Failed]
        /// Answers of the computer that did not say it yet.
        var reads = 0

        /// Those the project says nothing new of: no thread, and no new reason why there is none.
        func silent(in detail: ProjectDetail) -> [String] {
            items.filter { id in
                guard let item = ProjectBrief.find(id, in: detail)?.item else { return false }
                return item.run.isEmpty && item.failed == failures[id]
            }
        }

        func isSaid(by detail: ProjectDetail) -> Bool { silent(in: detail).isEmpty }
    }

    /// With the pause between them, the computer has about 20 seconds to begin, once it answers again.
    static let mostReads = 6

    /// - Parameter store: asked each time: a computer that was paired again has another one.
    public init(project: String, pause: Duration = .seconds(4), store: @escaping @MainActor () -> ProjectStore?, tell: @escaping @MainActor (Event) -> Void) {
        self.project = project
        self.pause = pause
        self.store = store
        self.tell = tell
    }

    public func tick(_ card: ProjectSuggestions, _ id: String) {
        guard cards[card.n]?.going.isEmpty != false else { return }
        cards[card.n] = ProjectCardState(kept: card.tapped(id, cards[card.n]?.kept))
        tell(.ticked)
    }

    /// Starts what is ticked, or the one on its own page.
    public func start(_ card: ProjectSuggestions, _ only: [String]? = nil) {
        let n = card.n, ticks = card.ticks(cards[n]?.kept), items = card.inOrder(only ?? ticks)
        guard !items.isEmpty, let store = store(), cards[n]?.going.isEmpty != false else { return }
        cards[n] = ProjectCardState(kept: ticks, going: items)
        here.formUnion(items)
        tell(.sent)
        Task {
            do {
                try await store.act(project, .startSuggested(card: n, items))
                end(n, items)
                tell(.started)
            } catch where ProjectCardState.isLost(error) {
                let failures = card.items.compactMap { item in item.failed.map { (item.id, $0) } }
                lost[n] = Lost(items: items, failures: Dictionary(failures, uniquingKeysWith: { first, _ in first }))
                cards[n]?.says = ProjectCardState.noAnswer
                tell(.lost)
                look(n)
            } catch {
                let says = store.words(error)
                tell(.refused(says))
                await store.read(project)
                end(n, items, says: says)
            }
        }
    }

    /// The page came on the screen, or left it. What is still not known is looked for again when it is back.
    public func shows(_ isShown: Bool) {
        self.isShown = isShown
        if isShown { lost.keys.forEach(look) }
    }

    /// Reads the project until it says what became of a lost start.
    private func look(_ n: Int64) {
        guard isShown, looking.insert(n).inserted else { return }
        Task {
            defer { looking.remove(n) }
            while isShown, let one = lost[n] {
                guard let store = store() else { return end(n, one.items) }
                let hasRead = await store.read(project)
                let detail = store.details[project]
                // Also when another answer said it meanwhile.
                if store.gone.contains(project) || detail.map(one.isSaid) == true { return end(n, one.items) }
                if hasRead, let detail {
                    lost[n]?.reads += 1
                    if one.reads + 1 >= Self.mostReads {
                        let says = ProjectCardState.notStarted(one.silent(in: detail).count, of: one.items.count, computer: store.computerName)
                        end(n, one.items, says: says)
                        return tell(.refused(says))
                    }
                }
                try? await Task.sleep(for: pause)
            }
        }
    }

    private func end(_ n: Int64, _ items: [String], says: String = "") {
        lost[n] = nil
        cards[n]?.going = []
        cards[n]?.says = says
        let detail = store()?.details[project]
        here.subtract(items.filter { ProjectBrief.find($0, in: detail)?.item.run.isEmpty != false })
    }
}
