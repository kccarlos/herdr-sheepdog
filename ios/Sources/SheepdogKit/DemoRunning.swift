import Foundation

/// The demo's background work (`DemoBoard.running`): what each of its agents started, as
/// `GET /api/agents/{pane}/running` lists it.
enum DemoRunning {
    static func counts(_ pane: String) -> RunningCounts? {
        let items = items(pane, start: .distantPast)
        let agents = items.filter { $0.state == .running && $0.kind == .agent }.count
        let all = items.filter { $0.state == .running }.count
        return all == 0 ? nil : RunningCounts(commands: all - agents, agents: agents)
    }

    /// The times count back from the moment the demo began.
    static func items(_ pane: String, start: Date) -> [RunningItem] {
        func ago(_ minutes: Double) -> Date { start.addingTimeInterval(-minutes * 60) }
        switch pane {
        case DemoWorld.authPane:
            return [
                RunningItem(id: "a1", kind: .agent, title: "Check the login under load", state: .running, began: ago(3)),
                RunningItem(id: "a2", kind: .agent, title: "Read the logs of the last failure", state: .running, began: ago(1)),
            ]
        case DemoWorld.migrationPane:
            return [
                RunningItem(id: "c1", kind: .command, title: "Build the app for release", state: .running, began: ago(12),
                            output: "Compiling 212 of 340 files\n  cart/total.ts\n  cart/items.ts\n  orders/model.ts\n  orders/schema.ts\nWarning: orders/old.ts is not used\nCompiling 213 of 340 files"),
                RunningItem(id: "c2", kind: .command, title: "Run the browser tests", state: .failed, began: ago(10), ended: ago(8),
                            output: "✓ adds an item to the cart\n✓ shows the total\n✗ pays with a saved card\n  Waited 30 s for the button “Pay”\n\n2 passed, 1 failed"),
                RunningItem(id: "a3", kind: .agent, title: "Find every caller of send()", state: .done, began: ago(13), ended: ago(10),
                            answer: "send() is called in three places: the webhook, the retry job and one test.\n\nThe retry job does not look at the answer. That is the one to change."),
                RunningItem(id: "c3", kind: .command, title: "Watch the test folder", state: .stopped, began: ago(55), ended: ago(15)),
                RunningItem(id: "c4", kind: .command, title: "Copy the test database", state: .unknown, began: ago(40)),
            ]
        case DemoWorld.searchPane:
            return [
                RunningItem(id: "c5", kind: .command, title: "Run the browser tests", state: .failed, began: ago(4), ended: ago(2), output: "2 passed, 1 failed"),
            ]
        default: return []
        }
    }
}
