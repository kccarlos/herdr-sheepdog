import CoreGraphics
import Foundation
import XCTest
@testable import SheepdogKit

/// One task of a test graph; `GraphFixtures.tasks` turns a list of them into daemon tasks.
struct GT {
    var ref: String
    var stage: String
    var after: [String]
    /// Name of the `ended` step: "dropped", "split" or "closed" (stage is then "done").
    var ended: String?
    var layer: Int?
    var title: String?

    init(_ ref: String, _ stage: String = "working", after: [String] = [], ended: String? = nil,
         layer: Int? = nil, title: String? = nil) {
        self.ref = ref
        self.stage = stage
        self.after = after
        self.ended = ended
        self.layer = layer
        self.title = title
    }
}

struct SeededRandom {
    private var state: UInt64

    init(_ seed: UInt64) { state = seed &* 2_862_933_555_777_941_757 &+ 3_037_000_493 }

    mutating func next() -> UInt64 {
        state = state &* 6_364_136_223_846_793_005 &+ 1_442_695_040_888_963_407
        return state >> 33
    }

    mutating func int(_ n: Int) -> Int { Int(next() % UInt64(n)) }
    mutating func chance(_ p: Double) -> Bool { Double(next() % 10_000) / 10_000 < p }
    mutating func pick<T>(_ items: [T]) -> T { items[int(items.count)] }
}

enum GraphFixtures {
    /// Daemon tasks (decoded from JSON, as the app gets them). `layer` is the longest path to a
    /// root over the dependencies that exist, unless a spec sets it. `dependents` is filled in.
    static func tasks(_ specs: [GT]) -> [FactoryTask] {
        var firstByRef: [String: GT] = [:]
        for s in specs where firstByRef[s.ref] == nil { firstByRef[s.ref] = s }
        var memo: [String: Int] = [:]
        func layer(_ ref: String, _ seen: Set<String>) -> Int {
            if let m = memo[ref] { return m }
            guard let s = firstByRef[ref], !seen.contains(ref) else { return 0 }
            let deps = s.after.filter { firstByRef[$0] != nil && !seen.contains($0) && $0 != ref }
            let l = s.layer ?? (deps.map { layer($0, seen.union([ref])) + 1 }.max() ?? 0)
            memo[ref] = l
            return l
        }
        let json: [[String: Any]] = specs.map { s in
            var seenDependents: [String] = []
            for o in specs where o.after.contains(s.ref) && !seenDependents.contains(o.ref) { seenDependents.append(o.ref) }
            let steps: [[String: Any]] = s.ended.map { [["name": $0, "state": "ended"]] } ?? []
            return ["ref": s.ref, "title": s.title ?? "Title of \(s.ref)", "stage": s.stage, "after": s.after,
                    "dependents": seenDependents, "layer": s.layer ?? layer(s.ref, []), "rounds": 0, "steps": steps]
        }
        let data = try! JSONSerialization.data(withJSONObject: json)
        return try! DaemonClient.decoder.decode([FactoryTask].self, from: data)
    }

    static func ask(on task: String?, id: String = "fask-1") -> PendingAction {
        PendingAction(id: id, paneID: "factory:proj-1", kind: "answer_prompt", question: "Ok?", options: [],
                      agent: "notes", factory: FactoryAskMeta(project: "proj-1", task: task, kind: "delete"))
    }

    static func graph(_ specs: [GT], _ filter: FactoryGraphFilter, asks: [String] = [], held: String? = nil) -> FactoryGraph {
        FactoryGraph(tasks: tasks(specs), filter: filter, asks: asks.enumerated().map { ask(on: $1, id: "fask-\($0)") }, held: held)
    }

    /// The nine tasks of design section 6, example 2.
    static func nine(t7AlsoAfterT9: Bool = false) -> [GT] {
        [GT("T1", "done"), GT("T2", "done"), GT("T3", "done", after: ["T1"]), GT("T4", "done", after: ["T2"]),
         GT("T5", "working", after: ["T3"]), GT("T6", "owner_answer", after: ["T3", "T4"]),
         GT("T7", "waiting_on_dep", after: t7AlsoAfterT9 ? ["T5", "T9"] : ["T5"]), GT("T8", "queued", after: ["T6"]),
         GT("T9", "done", ended: "dropped")]
    }

    /// Design section 6, example 3: D waits for B and C, which wait for A.
    static func diamond(c: String) -> [GT] {
        [GT("A", "working"), GT("B", "queued", after: ["A"]), GT("C", c, after: ["A"]), GT("D", "blocked_or_failed", after: ["B", "C"])]
    }

    /// The shape of design section 6, example 1: 160 tasks in 11 layers, 153 done, 111 dependencies,
    /// 5 working and 2 queued ones that wait only for done tasks.
    static func realShape(seed: UInt64) -> [GT] {
        var rnd = SeededRandom(seed)
        let sizes = [73, 38, 16, 9, 5, 3, 3, 4, 3, 4, 2]
        var specs: [GT] = []
        var byLayer: [[Int]] = []
        for (l, k) in sizes.enumerated() {
            byLayer.append([])
            for _ in 0..<k {
                byLayer[l].append(specs.count)
                specs.append(GT("T\(specs.count + 1)", "done", layer: l))
            }
        }
        let openLayers = [0, 0, 0, 1, 1, 3, 4]
        var open = Set<Int>()
        for (i, l) in openLayers.enumerated() {
            let taken = openLayers[..<i].filter { $0 == l }.count
            let idx = byLayer[l][byLayer[l].count - 1 - taken]
            specs[idx].stage = i < 5 ? "working" : "queued"
            open.insert(idx)
        }
        var count = 0
        for i in specs.indices where specs[i].layer! > 0 {
            specs[i].after.append(specs[rnd.pick(byLayer[specs[i].layer! - 1].filter { !open.contains($0) })].ref)
            count += 1
        }
        let far = specs.indices.filter { specs[$0].layer! > 1 }
        var skips = 0
        while count < 111 {
            let i = rnd.pick(far)
            let l = specs[i].layer!
            let pool = skips < 16 ? byLayer[0..<(l - 1)].flatMap { $0 } : byLayer[l - 1]
            let dep = specs[rnd.pick(pool.filter { !open.contains($0) })].ref
            if !specs[i].after.contains(dep) { specs[i].after.append(dep); count += 1; skips += 1 }
        }
        return specs
    }

    /// A random graph with every awkward input: missing and repeated dependencies, unknown stages,
    /// dropped, split and closed tasks, asks (also on done tasks), a held ref that may not exist.
    static func random(seed: UInt64) -> (specs: [GT], asks: [String], held: String?) {
        var rnd = SeededRandom(seed)
        let stages = ["done", "done", "working", "queued", "waiting_on_dep", "ci", "owner_gate", "owner_answer",
                      "blocked_or_failed", "mystery"]
        let n = 1 + rnd.int(30)
        var specs: [GT] = []
        for i in 0..<n {
            var s = GT("T\(i)", rnd.pick(stages))
            if s.stage == "done", rnd.chance(0.3) { s.ended = rnd.pick(["dropped", "split", "closed"]) }
            for j in 0..<i where rnd.chance(0.15) { s.after.append("T\(j)") }
            if i > 0, rnd.chance(0.1), let d = s.after.first { s.after.append(d) }
            if rnd.chance(0.08) { s.after.append("GONE\(i)") }
            specs.append(s)
        }
        let asks = specs.filter { _ in rnd.chance(0.1) }.map(\.ref)
        let held: String? = rnd.pick([nil, "T\(rnd.int(n))", "NOPE"])
        return (specs, asks, held)
    }
}

extension FactoryGraph {
    func box(_ id: String) -> Box? { boxes.first { $0.id == id } }
    var ids: Set<String> { Set(boxes.map(\.id)) }
    var lineNames: Set<String> { Set(lines.map { "\($0.from)>\($0.to)" }) }
    /// The box that holds a task.
    func box(holding ref: String) -> Box? { boxes.first { $0.taskRefs.contains(ref) } }
}

/// True when the segment passes through the inside of the rectangle (touching the edge is fine).
func segment(_ a: CGPoint, _ b: CGPoint, crosses rect: CGRect) -> Bool {
    let r = rect.insetBy(dx: 0.5, dy: 0.5)
    guard r.width > 0, r.height > 0 else { return false }
    var t0: CGFloat = 0, t1: CGFloat = 1
    let dx = b.x - a.x, dy = b.y - a.y
    for (p, q) in [(-dx, a.x - r.minX), (dx, r.maxX - a.x), (-dy, a.y - r.minY), (dy, r.maxY - a.y)] {
        if p == 0 {
            if q < 0 { return false }
        } else {
            let t = q / p
            if p < 0 { if t > t1 { return false }; t0 = max(t0, t) } else { if t < t0 { return false }; t1 = min(t1, t) }
        }
    }
    return t0 < t1
}
