import Foundation

extension FactoryAgentsList {
    /// What the list shows under Needs you, without the projects. The daemon
    /// counts the same for its alerts (`NeedsYou` in internal/web/needs_you.go).
    public var needsYouCount: Int {
        agents.running.filter { $0.group == .needsYou }.count + needsYouHeads.count + factoryAsks.count
    }
}

extension ComputerModel {
    /// This computer's part of the number on the app's icon.
    public var needsYouCount: Int {
        FactoryAgentsList(agents: agents, heads: factoryHeads, questions: questions).needsYouCount + projects.needsYou.count
    }
}
