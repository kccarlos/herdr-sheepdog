import Foundation

/// How the app reaches one computer that is not the current one: its
/// `/api/state`, polled and nudged by its `/events` (app-redesign.md
/// section 4, option A).
public enum Reachability: Equatable, Sendable {
    /// Not heard from yet.
    case connecting
    case online
    /// It stopped answering; `since` is when it last did (nil: never).
    /// `update`: it answers, but one side is too old (the words to show).
    case offline(since: Date?, update: String? = nil)

    public var isOnline: Bool { self == .online }

    /// A computer's, read from its link: the one source that knows. A blip
    /// inside the quiet period is still "connecting"; past it, and for
    /// anything a retry does not fix by itself, it is offline since the
    /// last time anything succeeded.
    public init(_ link: ComputerLink) {
        switch link.state {
        case .online, .degraded:
            self = .online
        case .idle, .waiting:
            self = .connecting
        case let .connecting(_, outage):
            self = outage?.long == true ? .offline(since: link.lastSeen) : .connecting
        case let .incompatible(message):
            self = .offline(since: link.lastSeen, update: message)
        case .offline, .noNetwork, .untrustedAnswer, .refused:
            self = .offline(since: link.lastSeen)
        }
    }
}

/// A computer's header on the Agents page, All agents and the iPad sidebar
/// (UI reach pass A): its name, also with one computer, a mark on the voice
/// computer, its summary, and Show screen for a Mac whose saved probe
/// found Screen Sharing. The voice moves only from the capsule's Talk to.
public struct ComputerHeader: Equatable, Sendable {
    /// The waveform after the name: none on other computers, the accent
    /// colour while the voice is here, grey when it cannot be (offline)
    /// or the session ended (Start voice session talks here again).
    public enum Voice: Equatable, Sendable { case none, here, idle }

    public var id: String
    public var name: String
    public var summary: String
    public var offline: Bool
    public var needsUpdate: Bool
    public var voice: Voice
    /// Several computers: the name is a fold button with a chevron.
    public var foldable: Bool
    public var showsScreen: Bool

    public init(_ snapshot: ComputerSnapshot, voiceRunning: Bool, computerCount: Int, screenSharing: ScreenSharingResult?,
                isDemo: Bool, now: Date = Date(), calendar: Calendar = .current) {
        id = snapshot.id
        name = isDemo ? "Demo Mac" : snapshot.name
        summary = snapshot.summary(now: now, calendar: calendar)
        if case .offline = snapshot.reachability { offline = true } else { offline = false }
        needsUpdate = snapshot.updateMessage != nil
        voice = !snapshot.isCurrent ? .none : offline || !voiceRunning ? .idle : .here
        foldable = computerCount > 1
        showsScreen = !isDemo && screenSharing == .mac
    }

    /// "Work Mac, voice is here, 5 agents, 1 waiting"; "…, voice is here,
    /// ended, …" after End; "…, voice is here, offline since 9:12".
    public var accessibilityLabel: String {
        let said = summary.replacingOccurrences(of: " · ", with: ", ")
        let mark: [String] = switch voice {
        case .none: []
        case .here: ["voice is here"]
        case .idle: offline ? ["voice is here"] : ["voice is here", "ended"]
        }
        return ([name] + mark + [said.prefix(1).lowercased() + said.dropFirst()]).joined(separator: ", ")
    }

    /// With one computer the fold state is ignored: an old fold would
    /// hide its agents with no chevron to undo it.
    public static func isExpanded(_ id: String, collapsed: Set<String>, computerCount: Int) -> Bool {
        computerCount <= 1 || !collapsed.contains(id)
    }
}

/// One paired computer as the several-computers UI shows it: the Talk to
/// rows, the Agents page's sections, the iPad sidebar and Settings ▸
/// Computers. Each comes from its computer's `ComputerModel`; the current
/// one's link from the session.
public struct ComputerSnapshot: Equatable, Sendable, Identifiable {
    public var id: String
    public var name: String
    public var isCurrent: Bool
    public var reachability: Reachability
    public var agents: [Agent]
    public var questions: [PendingAction]
    public var factoryHeads: [FactoryProjectHead]
    /// Talk to may switch here now (`ComputerModel.canTalkTo`): a computer
    /// that is backing off is not switched to, even inside the quiet period
    /// that still reads "Connecting…".
    public var canTalkTo: Bool

    public init(id: String, name: String, isCurrent: Bool, reachability: Reachability, agents: [Agent] = [], questions: [PendingAction] = [], factoryHeads: [FactoryProjectHead] = [], canTalkTo: Bool? = nil) {
        self.id = id
        self.name = name
        self.isCurrent = isCurrent
        self.reachability = reachability
        self.agents = agents
        self.questions = questions
        self.factoryHeads = factoryHeads
        if let canTalkTo {
            self.canTalkTo = canTalkTo
        } else if case .offline = reachability {
            self.canTalkTo = false
        } else {
            self.canTalkTo = true
        }
    }

    public var running: [Agent] { agents.filter { $0.state.isRunning } }
    public var waitingCount: Int { running.filter { $0.state == .blocked }.count }
    public var factoryList: FactoryAgentsList {
        FactoryAgentsList(agents: agents, heads: factoryHeads, questions: questions)
    }

    /// "4 agents · 1 waiting", "1 factory project", "No agents",
    /// "Offline since 9:12", "Connecting…".
    public func summary(now: Date = Date(), calendar: Calendar = .current) -> String {
        switch reachability {
        case .connecting:
            return "Connecting…"
        case .offline(_, _?):
            return "Update needed"
        case let .offline(since, _):
            guard let since else { return "Offline" }
            return "Offline since \(Self.time(since, now: now, calendar: calendar))"
        case .online:
            let list = factoryList
            return Self.summaryLine(
                agents: list.agents.running.count, projects: list.items.count, waiting: list.waitingCount
            )
        }
    }

    /// Joins non-zero agent, factory-project, and waiting counts, or returns "No agents".
    public static func summaryLine(agents: Int, projects: Int, waiting: Int) -> String {
        let parts = [
            agents > 0 ? (agents == 1 ? "1 agent" : "\(agents) agents") : nil,
            projects > 0 ? (projects == 1 ? "1 factory project" : "\(projects) factory projects") : nil,
            waiting > 0 ? "\(waiting) waiting" : nil,
        ].compactMap { $0 }
        return parts.isEmpty ? "No agents" : parts.joined(separator: " · ")
    }

    /// What to update when the app and this computer cannot work together.
    public var updateMessage: String? {
        guard case let .offline(_, update) = reachability else { return nil }
        return update
    }

    /// "Last seen 9:12." for an offline computer that answered before, nil
    /// otherwise.
    public func lastSeen(now: Date = Date(), calendar: Calendar = .current) -> String? {
        guard case let .offline(since?, _) = reachability else { return nil }
        return "Last seen \(Self.time(since, now: now, calendar: calendar))."
    }

    /// "9:12" today, else "Mon 9:12".
    static func time(_ date: Date, now: Date, calendar: Calendar) -> String {
        let f = DateFormatter()
        f.locale = Locale(identifier: "en_US_POSIX")
        f.calendar = calendar
        f.timeZone = calendar.timeZone
        f.dateFormat = calendar.isDate(date, inSameDayAs: now) ? "H:mm" : "EEE H:mm"
        return f.string(from: date)
    }
}

/// A question from another computer, as the floating stack and the
/// Agents page carry it: the computer, the agent's space, and an id that
/// cannot collide with the current computer's (question ids are only
/// unique within one daemon).
public struct RemoteQuestion: Equatable, Sendable {
    public var computerID: String
    public var computerName: String
    /// The agent's space ("blog"), else the agent's name.
    public var place: String
    public var pending: PendingAction

    public init(computerID: String, computerName: String, place: String, pending: PendingAction) {
        self.computerID = computerID
        self.computerName = computerName
        self.place = place
        self.pending = pending
    }

    /// "Home Mac · blog".
    public var label: String { place.isEmpty ? computerName : "\(computerName) · \(place)" }

    /// The question with its id made unique across computers.
    public var namespaced: PendingAction {
        var p = pending
        p.id = Self.id(computer: computerID, question: pending.id)
        return p
    }

    static let prefix = "remote:"

    public static func id(computer: String, question: String) -> String { "\(prefix)\(computer)|\(question)" }

    /// The computer and the daemon's own id of a namespaced question id;
    /// nil for the current computer's.
    public static func parse(_ id: String) -> (computer: String, question: String)? {
        guard id.hasPrefix(prefix) else { return nil }
        let rest = id.dropFirst(prefix.count)
        guard let bar = rest.firstIndex(of: "|") else { return nil }
        return (String(rest[rest.startIndex ..< bar]), String(rest[rest.index(after: bar)...]))
    }
}

extension QuestionOrder {
    /// The other computers' questions after the current one's, oldest
    /// first across all of them (a question without a time goes last, in
    /// the order it came).
    public static func others(_ questions: [RemoteQuestion]) -> [RemoteQuestion] {
        questions.enumerated().sorted { a, b in
            switch (a.element.pending.createdAt, b.element.pending.createdAt) {
            case let (x?, y?) where x != y: return x < y
            case (_?, nil): return true
            case (nil, _?): return false
            default: return a.offset < b.offset
            }
        }.map(\.element)
    }
}
