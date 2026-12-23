import Foundation

/// A task's word and colour: the counts, the bar, the Board, the task page and the graph all say the same
/// (dev/design/0022-ios-factory-pages.md section 4). In the order they are read.
public enum FactoryTaskStatus: Hashable, Comparable, Sendable {
    case needsYou, blocked, working, ci, paused, waiting
    /// A stage this app does not know, in the daemon's word.
    case other(String)
    case notStarted, done

    /// Green, amber, blue, gray: the order of the bar.
    public enum Tone: CaseIterable, Sendable { case done, needsYou, working, quiet }

    /// `paused` is the project's `isPaused`: the daemon keeps the stage of a task whose project stands still.
    public init(stage: String, reviewed: Bool = false, paused: Bool) {
        switch stage {
        case "done": self = .done
        case "owner_answer", "owner_gate": self = .needsYou
        case "blocked_or_failed": self = .blocked
        case "working": self = paused ? .paused : .working
        case "ci": self = paused ? .paused : .ci
        case "queued", "waiting_on_dep": self = reviewed ? .waiting : .notStarted
        default: self = .other(stage.replacingOccurrences(of: "_", with: " "))
        }
    }

    public init(_ task: FactoryTask, paused: Bool) {
        self.init(stage: task.stage, reviewed: task.steps.contains { $0.name == "review" && $0.state != "todo" }, paused: paused)
    }

    public var word: String {
        switch self {
        case .needsYou: "waiting on you"
        case .blocked: "blocked"
        case .working: "working"
        case .ci: "waiting on CI"
        case .paused: "paused"
        case .waiting: "waiting on others"
        case let .other(word): word
        case .notStarted: "not started"
        case .done: "done"
        }
    }

    public var tone: Tone {
        switch self {
        case .done: .done
        case .needsYou: .needsYou
        case .working, .ci: .working
        case .blocked, .paused, .waiting, .other, .notStarted: .quiet
        }
    }
}

/// How a step is drawn: a short mark in a task's row, an icon on its page.
public enum FactoryStepMark: Hashable, Sendable {
    case done, now(FactoryTaskStatus.Tone), skipped, ended, toCome

    init(state: String, of status: FactoryTaskStatus) {
        switch state {
        case "done": self = .done
        case "now": self = .now(status.tone)
        case "skipped": self = .skipped
        case "ended": self = .ended
        default: self = .toCome
        }
    }
}

extension FactoryTask {
    /// "split", "dropped" or "closed": how the task ended without a merge.
    var endedStep: String? { steps.first { $0.state == "ended" }.map { $0.name.trimmed.nonEmpty ?? "ended" } }
}

extension FactoryProjectHead {
    /// Nothing moves: stopped, or running but nothing can start.
    public var isPaused: Bool { state == .stopped || (state == .running && blocked == true) }
}

extension String {
    /// The daemon's words start small; on a line of their own they start with a capital.
    public var capitalizedFirst: String { prefix(1).uppercased() + dropFirst() }
}

public struct FactoryProjectBoard {
    public struct Row: Identifiable {
        public let task: FactoryTask
        public let status: FactoryTaskStatus
        /// The one line under the title: what happens now, or what the task waits for.
        public let text: String
        /// How long the agent on it has worked.
        public let time: String?
        /// One per step; none for a task that is done or not begun.
        public let marks: [FactoryStepMark]
        public var id: String { task.ref }
        public var ref: String { task.ref }

        init(_ task: FactoryTask, in head: FactoryProjectHead, unfinished: Set<String>, now: Date) {
            let status = FactoryTaskStatus(task, paused: head.isPaused), why = task.whyWaiting?.trimmed.nonEmpty
            var words: String?
            switch status {
            case .done: words = task.steps.last.map { $0.text?.trimmed.nonEmpty ?? $0.name }
            case .needsYou: break
            case .blocked: words = why
            case _ where status != .notStarted && head.isPaused: words = FactoryTaskStatus.paused.word
            case _ where head.state == .stopped:
                let after = task.after.filter(unfinished.contains)
                words = after.isEmpty ? "next" : "after \(after.joined(separator: ", "))"
            case _ where task.runRole != nil:
                let step = task.steps.first { $0.state == "now" }
                words = step?.text?.components(separatedBy: ";").first?.trimmed.nonEmpty ?? step?.name
            default: words = why
            }
            self.task = task
            self.status = status
            text = (words ?? status.word).capitalizedFirst
            time = status == .working && task.runRole != nil
                ? task.runStartedAt.map { Agent.duration(now.timeIntervalSince($0)) } : nil
            marks = [.done, .notStarted].contains(status) ? [] : task.steps.map { .init(state: $0.state, of: status) }
        }
    }

    /// The tasks under one heading of the Board.
    public struct TaskGroup: Identifiable {
        public let status: FactoryTaskStatus
        public let tasks: [Row]
        public var id: FactoryTaskStatus { status }
        public var title: String { status == .needsYou ? "Needs you" : status.word.capitalizedFirst }
    }

    public let summary: FactoryAgentsList.Item
    public let openAsks: [PendingAction]
    public let activeGroups: [TaskGroup]
    public let notStartedTasks: [Row]
    public let doneTasks: [Row]
    public let live: Bool

    public init(head: FactoryProjectHead, tasks: [FactoryTask], asks: [PendingAction] = [],
                live: Bool = false, now: Date = .now) {
        openAsks = asks.filter { $0.factory?.project == head.id }
        summary = .init(head: head, coordinatorDialog: nil, coordinatorBlocked: false, openAsks: openAsks.count)
        self.live = live
        // As the daemon does: a dropped or split task still holds the ones after it, a closed one does not (flow.UnmetDeps).
        let unfinished = Set(tasks.filter { $0.stage != "done" || $0.steps.contains { ["dropped", "split"].contains($0.name) } }.map(\.ref))
        let rows = tasks.sorted { $0.layer < $1.layer }.map { Row($0, in: head, unfinished: unfinished, now: now) }
        // CI is work too.
        var groups = Dictionary(grouping: rows) { $0.status == .ci ? .working : $0.status }
        notStartedTasks = groups.removeValue(forKey: .notStarted) ?? []
        doneTasks = (groups.removeValue(forKey: .done) ?? []).sorted { ($0.task.endedAt ?? .distantPast) > ($1.task.endedAt ?? .distantPast) }
        activeGroups = groups.map { TaskGroup(status: $0.key, tasks: $0.value) }.sorted { $0.status < $1.status }
    }

    public var head: FactoryProjectHead { summary.head }
    public var stateWord: String { summary.stateWord }
    public var countsLine: String { summary.countsLine }
    public var notStartedFoldLabel: String { "Not started (\(notStartedTasks.count))" }
    public var opensNotStarted: Bool { activeGroups.isEmpty }
    public var doneFoldLabel: String { "Done (\(doneTasks.count))" }
    public var canStop: Bool { head.state == .running || (head.state == .finished && live) }
    public var canChangeGoal: Bool { head.folder?.trimmed.nonEmpty != nil }
    public var goalUndeliveredNote: String? {
        head.state == .running && head.goalUndelivered ? "The coordinator did not get the new goal. Give it the goal again." : nil
    }
    public var initialGoalDraft: String { goalUndeliveredNote != nil ? head.goal : "" }
    public var goalActionLabel: String { head.state == .finished ? "Reopen with a new goal" : "New goal" }
    public func goalForm(draft: String) -> FactoryGoalForm { .init(state: head.state, hasFolder: canChangeGoal, draft: draft) }
    public var resumeAccessibilityLabel: String { "Resume this project" }
    /// The engine's alerts that keep a coordinator from starting (flow.Alert.IsStopping, and agents_down).
    private var stopsCoordinator: Bool { ["no_pool", "disk", "consent_prompt", "agents_down"].contains(head.alert?.kind) }
    public var barNote: String? {
        if head.state == .stopped { return "Stopped. No agent is running. Resume goes on with the same goal." }
        if head.state == .finished { return live ? "Finished. An agent is still running." : "Finished. To go on, reopen it with a new goal." }
        if head.state == .running, head.livePane == nil, !stopsCoordinator {
            return "The coordinator is starting. Its terminal opens on the project's page."
        }
        return nil
    }
    public var stopConfirm: (title: String, message: String, keepLabel: String, confirmLabel: String) {
        ("Stop this project?", head.state == .finished ? "Its last running agent ends now. The project stays finished."
            : "Its running agents end now. Resume goes on with the same goal.", "Keep it running", "Stop the project")
    }

    public var isEmptyTasks: Bool { activeGroups.isEmpty && notStartedTasks.isEmpty && doneTasks.isEmpty }
    public var emptyTasksHeading: String { "No tasks yet" }
    public var emptyTasksDetail: String {
        guard head.state == .running else { return "The coordinator has not planned this project yet." }
        if head.blocked == true { return "Nothing can start until this is solved." }
        // Pressing Start on a plan already was the owner's start.
        return head.plan != nil
            ? "The coordinator plans from your plan. You do not need to say start."
            : "The coordinator plans when you say start."
    }
    public static func loadingMessage(projectName: String, computerName: String) -> String { "Loading \(projectName) from \(computerName)…" }
    public static func loadFailure(projectName: String, computerName: String, error: Error, linkUsable: Bool = true) -> (heading: String, detail: String, retryLabel: String) {
        ("Can't load \(projectName). Trying again.", "\(RequestFailure(error, linkUsable: linkUsable, name: computerName).message) The rest of the app still works.", "Try again")
    }

    /// A failed reload keeps what is on screen; only a first load shows the error.
    public static func afterFailedLoad<T>(_ shown: Result<T, Error>?, _ error: Error) -> Result<T, Error> {
        if let shown, case .success = shown { shown } else { .failure(error) }
    }

    /// The error page's reason. Offline has its own line and Try again, so a failed load adds no second one.
    public static func shownLoadError<T>(_ loaded: Result<T, Error>?, isOffline: Bool) -> Error? {
        if case let .failure(error) = loaded, !isOffline { error } else { nil }
    }

    public static func isProjectGone(_ error: Error) -> Bool { if case .rejected(404, _) = error as? DaemonError { true } else { false } }
    public static func stopErrorMessage(_ error: Error, computerName: String, linkUsable: Bool = true) -> String {
        factoryActionError(error, computerName: computerName, linkUsable: linkUsable, prefix: "Not stopped: ", retry: "press Stop again")
    }
}

public struct FactoryGoalForm: Equatable, Sendable {
    public let state: FactoryProjectState
    public let hasFolder: Bool
    public let draft: String
    public init(state: FactoryProjectState, hasFolder: Bool, draft: String) { self.state = state; self.hasFolder = hasFolder; self.draft = draft }

    public var isReopen: Bool { state == .finished }
    public var canSubmit: Bool { hasFolder && !draft.trimmed.isEmpty }
    public var title: String { isReopen ? "Reopen with a new goal" : "New goal" }
    public var fieldLabel: String { "New goal" }
    public var hint: String { "The folder and the settings stay as they are. " + (isReopen ? "To change a model first, use settings." : "The coordinator plans the new goal.") }
    public var quotaHint: String { "Starting runs agents on your model accounts. They use your quota." }
    public var submitLabel: String { state == .stopped ? "Start with this goal" : state == .finished ? "Reopen with this goal" : "Give it this goal" }
    public var cancelLabel: String { "Cancel" }
    public var emptyValidationMessage: String { "Write a goal first." }

    public static func errorMessage(_ error: Error, state: FactoryProjectState, computerName: String, linkUsable: Bool = true) -> String {
        factoryStartError(error, action: state == .finished ? "Reopen" : "New goal", computerName: computerName, linkUsable: linkUsable)
    }
}

public struct FactoryTaskDetail: Equatable, Sendable {
    public struct Step: Identifiable, Equatable, Sendable {
        public let id: Int
        public let name, state: String
        /// For the current step: what happens now, or what it waits for.
        public let text: String?
        public let mark: FactoryStepMark
        public var stateWord: String { state == "todo" ? "to come" : state }
        public var accessibilityLabel: String { text.map { "\(name), \(stateWord): \($0)" } ?? "\(name), \(stateWord)" }
    }

    public struct LastDecision: Equatable, Sendable {
        public let actorLabel, decision: String
        public let why: String?
        public let at: Date?
    }

    public let word: String
    public let tone: FactoryTaskStatus.Tone
    public let afterLine, runLine, runAccessibilityLabel, roundsLine, brief: String?
    public let steps: [Step]
    public let lastDecision: LastDecision?

    public init(task: FactoryTask, in head: FactoryProjectHead, now: Date = .now) {
        let status = FactoryTaskStatus(task, paused: head.isPaused), why = task.whyWaiting?.trimmed.nonEmpty
        word = task.endedStep ?? status.word
        tone = task.endedStep == nil ? status.tone : .quiet
        afterLine = String(FactoryGraph.phrase("After", task.after).dropFirst(2)).nonEmpty
        roundsLine = task.rounds > 0 ? "\(task.rounds) review \(task.rounds == 1 ? "round" : "rounds")" : nil
        brief = task.brief?.trimmed.nonEmpty
        steps = task.steps.enumerated().map { id, step in
            var text = step.text?.trimmed.nonEmpty
            if step.state == "now" {
                switch status {
                case .working, .ci: text = text ?? (task.runRole == nil ? why : nil)
                case .needsYou, .paused: text = status.word
                default: text = why ?? text
                }
            }
            return Step(id: id, name: step.name, state: step.state, text: text, mark: .init(state: step.state, of: status))
        }
        lastDecision = task.lastActorDecision.flatMap { e in
            e.decision?.trimmed.nonEmpty.map { LastDecision(actorLabel: e.by == "owner" ? "you" : e.by, decision: $0, why: e.why?.trimmed.nonEmpty, at: e.at) }
        }
        let role = task.runRole?.trimmed.nonEmpty, cli = task.runCLI?.trimmed.nonEmpty
        if head.state == .running, !head.isPaused, role != nil || cli != nil || task.runStartedAt != nil {
            let mins = task.runStartedAt.map { Int(max(0, now.timeIntervalSince($0)) / 60) }, model = task.model?.trimmed.nonEmpty
            runLine = [role, cli, model, task.runStartedAt.map { Agent.duration(now.timeIntervalSince($0)) }].compactMap { $0 }.joined(separator: " · ").nonEmpty
            let started = mins.map { "started \($0) \($0 == 1 ? "minute" : "minutes") ago" }
            let spoken = [role, cli, model, started].compactMap { $0 }.joined(separator: ", ")
            runAccessibilityLabel = spoken.isEmpty ? nil : "Running now: \(spoken)"
        } else { runLine = nil; runAccessibilityLabel = nil }
    }
}
