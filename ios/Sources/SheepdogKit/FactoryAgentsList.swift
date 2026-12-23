import Foundation

public struct FactoryAgentsList: Equatable, Sendable {
    public struct Item: Equatable, Identifiable, Sendable {
        public let head: FactoryProjectHead
        public let coordinatorDialog: PendingAction?
        public let coordinatorBlocked: Bool
        let openAsks: Int
        /// The folder, when another project on the computer has the same name.
        public internal(set) var path: String?

        public var id: String { head.id }
        public var kindWord: String { "factory" }
        public var stateWord: String { head.blocked == true ? "can't start" : head.state.rawValue }
        public var waitingOnYouCount: Int {
            max(openAsks, head.counts["owner_answer", default: 0] + head.counts["owner_gate", default: 0])
        }
        public var resumableFolder: String? {
            head.state == .stopped ? head.folder?.trimmed.nonEmpty : nil
        }
        /// "3 of 7 done · 1 waiting on you · 2 working". What is not started is said only by VoiceOver.
        public var countsLine: String { countWords(spoken: false).joined(separator: " · ") }

        private func countWords(spoken: Bool) -> [String] {
            var counts: [FactoryTaskStatus: Int] = [:]
            for (stage, count) in head.counts { counts[.init(stage: stage, paused: head.isPaused), default: 0] += count }
            let total = counts.values.reduce(0, +), done = counts.removeValue(forKey: .done) ?? 0
            counts[.needsYou] = waitingOnYouCount
            if !spoken { counts[.notStarted] = nil }
            return [total > 0 ? "\(done) of \(total) done" : "no tasks yet"]
                + counts.filter { $0.value > 0 }.sorted { $0.key < $1.key }.map { "\($0.value) \($0.key.word)" }
        }

        /// The tasks of each colour, in the order of `FactoryTaskStatus.Tone`.
        public var barCounts: [Int] {
            FactoryTaskStatus.Tone.allCases.map { tone in
                head.counts.reduce(0) { $0 + (FactoryTaskStatus(stage: $1.key, paused: head.isPaused).tone == tone ? $1.value : 0) }
            }
        }

        /// The width of each part of the bar: its share of the tasks, but at least 6 pt; 2 pt between two parts.
        public static func barWidths(_ counts: [Int], in width: Double) -> [Double] {
            let room = max(0, width - 2 * Double(counts.filter { $0 > 0 }.count - 1))
            var narrow: Set<Int> = []
            while true {
                let wide = counts.indices.filter { counts[$0] > 0 && !narrow.contains($0) }
                let rest = room - 6 * Double(narrow.count), tasks = Double(wide.reduce(0) { $0 + counts[$1] })
                let tooNarrow = wide.filter { rest * Double(counts[$0]) < 6 * tasks }
                if tooNarrow.isEmpty {
                    return counts.indices.map { counts[$0] == 0 ? 0 : narrow.contains($0) ? 6 : rest * Double(counts[$0]) / tasks }
                }
                narrow.formUnion(tooNarrow)
            }
        }

        /// The state's colour. "Can't start" is amber only when the owner can fix it.
        public var tone: FactoryTaskStatus.Tone {
            if head.blocked == true { return alertIsAmber ? .needsYou : .quiet }
            return head.state == .running ? .working : head.state == .finished ? .done : .quiet
        }

        public func caption(computerName: String?) -> String? {
            [head.folder, computerName].compactMap { $0?.trimmed.nonEmpty }.joined(separator: " · ").nonEmpty
        }

        public var alertLine: String? {
            guard let alert = head.alert else { return nil }
            // Another coordinator may have taken over: never say "not running" over its terminal.
            return alert.kind == "agents_down" && head.livePane == nil ? "The \(head.name) coordinator is not running: \(alert.cause)" : alert.cause
        }
        public var alertFixLine: String? { head.alert?.fix.map { "Fix: \($0)" } }
        /// Out of quota has no fix: the owner can only wait, so it stays gray.
        public var alertIsAmber: Bool { head.alert?.fix?.trimmed.nonEmpty != nil }
        public var stuckHeading: String { "The \(head.name) coordinator is stuck on a prompt" }
        public var stuckNoHint: String {
            "To say what to do instead, open \(head.name) and use the keys in its terminal."
        }
        public var accessibilitySummary: String {
            (["\(head.name) \(kindWord)", path].compactMap { $0 } + [head.goal, stateWord] + countWords(spoken: true)).joined(separator: ", ")
        }
        public var isSidebarWaiting: Bool { sidebarWaiting > 0 }
        private var sidebarWaiting: Int { waitingOnYouCount + (coordinatorBlocked ? 1 : 0) }
        public var sidebarMeta: String { sidebarWaiting > 0 ? "\(sidebarWaiting) waiting" : stateWord }
        public var sidebarAccessibilityLabel: String {
            let base = (["\(head.name) \(kindWord)", path].compactMap { $0 } + [stateWord]).joined(separator: ", ")
            return sidebarWaiting > 0 ? "\(base), \(sidebarWaiting) waiting on you" : base
        }
        public var accessibilityLabel: String {
            [accessibilitySummary, alertLine, alertFixLine,
             coordinatorBlocked ? "the coordinator is stuck on a prompt" : nil]
                .compactMap { $0 }.joined(separator: ", ")
        }
    }

    public let agents: Flock
    public let items: [Item]
    public let factoryAsks: [PendingAction]

    public init(agents: [Agent], heads: [FactoryProjectHead], questions: [PendingAction]) {
        let coordinators = Set(heads.compactMap(\.coordinatorPane).filter { !$0.isEmpty })
        let blocked = Set(agents.filter { $0.state == .blocked }.map(\.paneID))
        self.agents = Flock(agents.filter { !$0.isFactoryAgent && !coordinators.contains($0.paneID) })
        factoryAsks = questions.filter { $0.factory != nil }
        let asksByProject = Dictionary(grouping: factoryAsks) { $0.factory?.project }
        let names = Dictionary(grouping: heads, by: \.name)
        items = heads.map { head in
            let pane = head.coordinatorPane.flatMap { $0.isEmpty ? nil : $0 }
            let dialog = questions.first { $0.paneID == pane && $0.factory == nil }
            let stuck = head.state == .running && (dialog != nil || pane.map(blocked.contains) == true)
            return Item(head: head, coordinatorDialog: stuck ? dialog : nil, coordinatorBlocked: stuck, openAsks: asksByProject[head.id]?.count ?? 0,
                        path: names[head.name, default: []].count > 1 ? head.folder?.trimmed.nonEmpty : nil)
        }
    }

    public var needsYouHeads: [Item] { items.filter(\.coordinatorBlocked) }
    public var workingHeads: [Item] {
        items.filter { ($0.head.state == .running || $0.head.state == .unknown) && !$0.coordinatorBlocked }
    }
    public var stoppedHeads: [Item] { items.filter { $0.head.state == .stopped } }
    public var finishedHeads: [Item] { items.filter { $0.head.state == .finished } }
    public var hasStoppedSection: Bool { !stoppedHeads.isEmpty }
    public var waitingCount: Int { agents.waitingCount + needsYouHeads.count + factoryAsks.count }
    public var hasFactoryContent: Bool { !items.isEmpty || !factoryAsks.isEmpty }
    public var isEmpty: Bool { agents.isEmpty && !hasFactoryContent }

    public func settledAsk(from approval: ApprovalFlow.Card?) -> PendingAction? {
        guard let card = approval, card.pending.factory != nil, card.isSettled else { return nil }
        return factoryAsks.contains { $0.id == card.pending.id } ? nil : card.pending
    }

    public static func resumeErrorMessage(_ error: Error, computerName: String, linkUsable: Bool = true) -> String {
        factoryStartError(error, action: "Resume", computerName: computerName, linkUsable: linkUsable)
    }
}

func factoryStartError(_ error: Error, action: String, computerName: String, linkUsable: Bool) -> String {
    if let checks = error as? FactoryStartChecksError, !checks.results.isEmpty {
        return "Not started: a start check failed. Fix it, then press \(action) again."
    }
    if FactoryProjectBoard.isProjectGone(error) { return "This project is gone." }
    if case let .rejected(status, message) = error as? DaemonError {
        if status == 409 { return message.trimmed.isEmpty || message == "already_closed" ? "This project is finished. Give it a new goal." : message }
        if status == 400, !message.trimmed.isEmpty { return message }
    }
    return factoryActionError(error, computerName: computerName, linkUsable: linkUsable, prefix: "Not started: ", retry: "press \(action) again")
}

func factoryActionError(_ error: Error, computerName: String, linkUsable: Bool, prefix: String = "", retry: String) -> String {
    var needsPair = (error as? FactoryRefusal)?.code == "proof_required"
    if case let .rejected(403, msg) = error as? DaemonError, msg.hasPrefix("proof_required") {
        needsPair = true
    }
    if needsPair {
        return "\(prefix)\(computerName) no longer knows this phone. Pair this phone again in Settings ▸ \(computerName), then \(retry)."
    }
    return RequestFailure(error, linkUsable: linkUsable, name: computerName).message
}

public struct FactoryAskCardPresentation: Equatable, Sendable {
    /// The project, on the left of the card's header.
    public let name: String
    /// What it is about, on the right: "T10 · the coordinator asks".
    public let about: String?
    public let overrideFooter: String?
    public let command: String?
    public let accessibilityLabel: String

    public init?(_ pending: PendingAction) {
        guard let factory = pending.factory else { return nil }
        let agent = pending.agent?.trimmed ?? ""
        name = agent.isEmpty ? factory.project : agent
        var heading = [factory.task?.trimmed.nonEmpty].compactMap { $0 }
        var spoken = [name] + heading
        switch factory.kind {
        case _ where factory.askedBy == "worker": heading.append("the worker asks"); spoken.append("the worker asks")
        case "delete", "release": heading.append("the coordinator asks")
        case "rule": heading.append("setting"); spoken.append("a setting")
        case "override": heading.append("override"); spoken.append("override")
        default: break
        }
        about = heading.joined(separator: " · ").nonEmpty
        accessibilityLabel = spoken.count == 1 ? "\(name) needs your answer" : (spoken + ["needs your answer"]).joined(separator: ", ")
        let targets = pending.command?.trimmed ?? ""
        command = factory.kind == "override" && !targets.isEmpty ? targets : nil
        overrideFooter = factory.kind == "override"
            ? "Only you can answer this. A conflict, or a commit newer than this card, is not merged."
            : nil
    }

    public func optionAccessibilityLabel(_ option: PendingOption) -> String {
        let recommended = option.isRecommended ? " (Recommended)" : ""
        return option.displayLabel + recommended + (option.displayDetail.map { ". \($0)" } ?? "")
    }
}
