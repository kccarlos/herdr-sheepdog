import Foundation

/// The filter of the task graph (design section 2). One value for all projects.
public enum FactoryGraphFilter: String, CaseIterable, Sendable {
    case notDone, working, all

    /// The stored value; nil or unreadable reads as `.notDone`.
    public init(stored: String?) { self = stored.flatMap(Self.init(rawValue:)) ?? .notDone }

    /// The table of design section 2, for a task alone (the dropped/split rule needs the
    /// whole graph and is in `FactoryGraph.init`).
    public func keeps(_ task: FactoryTask, hasAsk: Bool) -> Bool {
        if hasAsk || self == .all { return true }
        switch task.stage {
        case "done": return false
        case "queued", "waiting_on_dep": return self == .notDone
        default: return true
        }
    }
}

/// The boxes and lines left after the filter and the fold rules F1 to F6, F8, F9, F11.
public struct FactoryGraph: Equatable, Sendable {
    public enum Kind: Equatable, Sendable { case task, doneFold, notStartedFold }

    public struct Box: Equatable, Identifiable, Sendable {
        public let id: String
        public let kind: Kind
        /// Refs of the tasks in the box, in the order of the input.
        public let taskRefs: [String]
        /// A task's state word ("working", or the name of its `ended` step); "" for a fold.
        public let word: String
        public let needsYou: Bool
        /// By the stage, so a paused project still opens at them.
        public let isWorking: Bool
        /// Its dot, and the colour of its word everywhere else.
        public let tone: FactoryTaskStatus.Tone
        public let isDashed: Bool
        /// nil for a box with no line (drawn under the columns).
        public let column: Int?
        public let accessibilityLabel: String
    }

    public struct Line: Equatable, Hashable, Sendable {
        public let from: String
        public let to: String
    }

    public enum Message: Equatable, Sendable { case everyTaskDone, nothingWorking }

    public let boxes: [Box]
    public let lines: [Line]
    public let message: Message?
    public let columnCount: Int
    /// Tasks drawn as a box of their own, and tasks inside a fold.
    public let shownCount: Int
    public let foldedCount: Int
    /// "Task graph, 5 tasks shown, 9 folded"; nothing folded: "Task graph, 14 tasks shown".
    public let accessibilityLabel: String
    /// Box ids in VoiceOver order: tasks that need you, the other tasks column by column
    /// (boxes with no line last), then folds.
    public let accessibilityOrder: [String]

    /// `asks` are the open asks of the project; one with a task ref marks that task as needing you.
    /// Two tasks with one ref are one box: the last one wins. `paused` is the project's `isPaused`.
    public init(tasks allTasks: [FactoryTask], filter: FactoryGraphFilter, asks: [PendingAction] = [], held: String? = nil, paused: Bool = false) {
        var seen: Set<String> = []
        let tasks = Array(allTasks.reversed().filter { seen.insert($0.ref).inserted }.reversed())
        let byRef = Dictionary(uniqueKeysWithValues: tasks.map { ($0.ref, $0) })
        let asked = Set(asks.compactMap { $0.factory?.task })
        let shown = Set(tasks.filter { filter.keeps($0, hasAsk: asked.contains($0.ref)) }.map(\.ref))
        let folding = filter != .all
        let awaited = Set(tasks.filter { $0.stage != "done" }.flatMap(\.after))
        var kept = Set(tasks.filter { t in
            // A dropped or split task still holds up what waits for it.
            shown.contains(t.ref)
                || (t.stage == "done" && awaited.contains(t.ref) && ["dropped", "split"].contains(t.endedStep))
        }.map(\.ref))
        // A held task is kept too, but not the one done task: it is drawn anyway (F1).
        if let held, byRef[held] != nil, tasks.filter({ $0.stage == "done" && !kept.contains($0.ref) }).map(\.ref) != [held] {
            kept.insert(held)
        }

        // What each task waits for, and what waits for it. F4: a missing or repeated ref adds nothing;
        // only a lower layer counts, so a bad input cannot make a circle. F5: no line enters a done task.
        var before: [String: [String]] = [:], after: [String: [String]] = [:]
        for t in tasks where !(folding && t.stage == "done") {
            for dep in Self.unique(t.after) where (byRef[dep]?.layer ?? .max) < t.layer {
                before[t.ref, default: []].append(dep)
                after[dep, default: []].append(t.ref)
            }
        }
        // The kept tasks behind and ahead of each task, over any number of steps.
        func reach(_ order: [FactoryTask], _ next: [String: [String]]) -> [String: Set<String>] {
            var found: [String: Set<String>] = [:]
            for t in order {
                found[t.ref] = (next[t.ref] ?? []).reduce(into: []) { refs, n in
                    refs.formUnion(found[n] ?? [])
                    if kept.contains(n) { refs.insert(n) }
                }
            }
            return found
        }
        let byLayer = tasks.sorted { $0.layer < $1.layer }
        let behind = reach(byLayer, before), ahead = reach(byLayer.reversed(), after)

        // F1 to F3: which box each task is in.
        let loneDone = tasks.filter { $0.stage == "done" && !kept.contains($0.ref) }.count == 1
        var boxOf: [String: String] = [:], members: [String: [FactoryTask]] = [:], ids: [String] = []
        var kinds: [String: Kind] = [:]
        for t in tasks {
            let done = t.stage == "done"
            let kind: Kind = kept.contains(t.ref) || (done && loneDone) ? .task : done ? .doneFold : .notStartedFold
            let id: String
            switch kind {
            case .task: id = t.ref
            case .doneFold: id = "fold:done"
            case .notStartedFold:
                id = "fold:" + [behind, ahead].map { ($0[t.ref] ?? []).sorted().joined(separator: ",") }.joined(separator: "|")
            }
            if members[id] == nil { ids.append(id) }
            boxOf[t.ref] = id
            kinds[id] = kind
            members[id, default: []].append(t)
        }

        // F4: one line between two boxes. F6: a line at a fold goes when others join its boxes.
        let joined = Self.unique(tasks.flatMap { t in
            (before[t.ref] ?? []).map { Line(from: boxOf[$0]!, to: boxOf[t.ref]!) }
        }).filter { $0.from != $0.to }
        let next = Dictionary(grouping: joined, by: \.from).mapValues { $0.map(\.to) }
        func longWay(_ line: Line) -> Bool {
            var stack = (next[line.from] ?? []).filter { $0 != line.to }, visited: Set<String> = []
            while let id = stack.popLast() {
                if id == line.to { return true }
                if visited.insert(id).inserted { stack += next[id] ?? [] }
            }
            return false
        }
        let lines = joined.filter { (kinds[$0.from] == .task && kinds[$0.to] == .task) || !longWay($0) }

        var column: [String: Int] = [:]
        for line in lines { column[line.from] = 0; column[line.to] = 0 }
        for _ in ids { // a box sits one column after the last box it waits for
            let last = column
            for line in lines { column[line.to] = max(column[line.to]!, column[line.from]! + 1) }
            if column == last { break }
        }

        boxes = ids.map { id in
            let inside = members[id]!, kind = kinds[id]!, t = inside[0]
            let isTask = kind == .task
            let refs = Set(inside.map(\.ref))
            func outside(_ links: [String: [String]]) -> [String] {
                let near = Set(inside.flatMap { links[$0.ref] ?? [] }).subtracting(refs)
                return tasks.map(\.ref).filter(near.contains)
            }
            let status = FactoryTaskStatus(t, paused: paused)
            let word = isTask ? t.endedStep ?? status.word.trimmed.nonEmpty ?? "unknown" : ""
            let needsYou = isTask && (asked.contains(t.ref) || status == .needsYou)
            let name = isTask ? [t.ref, t.title.trimmed, word].filter { !$0.isEmpty }.joined(separator: ", ")
                : "\(inside.count) \(kind == .doneFold ? "done" : "not started") \(inside.count == 1 ? "task" : "tasks"), folded"
            let label = name + Self.phrase("after", isTask ? Self.unique(t.after).filter { byRef[$0] != nil } : outside(before))
                + Self.phrase("before", isTask ? Self.unique(t.dependents).filter { byRef[$0] != nil } : outside(after))
            return Box(id: id, kind: kind, taskRefs: inside.map(\.ref), word: word,
                       needsYou: needsYou,
                       isWorking: isTask && ["working", "ci"].contains(t.stage),
                       tone: needsYou ? .needsYou : kind == .doneFold ? .done : !isTask || t.endedStep != nil ? .quiet : status.tone,
                       isDashed: isTask && (t.endedStep != nil || ["queued", "waiting_on_dep"].contains(t.stage)),
                       column: column[id], accessibilityLabel: label)
        }
        self.lines = lines
        message = tasks.isEmpty || !kept.isEmpty ? nil : tasks.allSatisfy { $0.stage == "done" } ? .everyTaskDone : .nothingWorking
        columnCount = (column.values.max() ?? -1) + 1
        shownCount = boxes.filter { $0.kind == .task }.count
        foldedCount = tasks.count - shownCount
        accessibilityLabel = "Task graph, \(shownCount) \(shownCount == 1 ? "task" : "tasks") shown"
            + (foldedCount > 0 ? ", \(foldedCount) folded" : "")
        func place(_ box: Box) -> (Int, Int) { (box.needsYou ? 0 : box.kind == .task ? 1 : 2, box.column ?? .max) }
        accessibilityOrder = boxes.enumerated().sorted { a, b in
            place(a.element) != place(b.element) ? place(a.element) < place(b.element) : a.offset < b.offset
        }.map(\.element.id)
    }

    private static func unique<T: Hashable>(_ items: [T]) -> [T] {
        var seen: Set<T> = []
        return items.filter { seen.insert($0).inserted }
    }

    /// ", after T1, T2 and T3"; after three refs, ", after T1, T2, T3 and 4 more".
    static func phrase(_ word: String, _ refs: [String]) -> String {
        guard let last = refs.last else { return "" }
        let named = refs.count > 3 ? Array(refs.prefix(3)) : refs.dropLast()
        let end = refs.count > 3 ? "\(refs.count - 3) more" : last
        return ", \(word) " + (named.isEmpty ? end : named.joined(separator: ", ") + " and " + end)
    }
}
