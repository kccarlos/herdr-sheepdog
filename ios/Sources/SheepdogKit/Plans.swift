import Foundation

/// A plan an outside assistant proposed (dev/design/0019-connect-assistants.md, section 6).
/// Nothing runs until the person starts it here.
public struct AssistantPlan: Decodable, Equatable, Identifiable, Sendable {
    /// What a daemon lists in `/api/hello` once people may start plans. Without it the app never
    /// asks for plans, so it has no card and no Start.
    public static let feature = "plans"

    public enum State: String, Decodable, Sendable {
        case waiting, starting, started, declined, expired, unknown
        public init(from decoder: Decoder) throws {
            self = State(rawValue: try decoder.singleValueContainer().decode(String.self)) ?? .unknown
        }
    }

    public let id, source, folder, title: String
    /// "local": a program on the computer itself, which the daemon cannot name.
    public let connection: String?
    public let folderName: String?
    /// A GitHub repository, owner/name, that Start clones into `folder`.
    public let repo: String?
    public let state: State
    public let createdAt: Date?
    /// Only a single plan's read has the words, the files and their fingerprint; the list does not.
    public let text: String?
    public private(set) var fingerprint: String?
    public let doneWhen: [String]?
    /// The assistant's list: its words, like the text.
    public let files: [ListedFile]?
    /// What is really there, in Sheepdog's words.
    public private(set) var added: [AddedFile]?
    /// What Start made: a factory project or an agent's pane.
    public let project, paneID: String?

    enum CodingKeys: String, CodingKey {
        case id, source, folder, repo, title, state, text, fingerprint, project, connection, files, added
        case folderName = "folder_name", createdAt = "created_at", doneWhen = "done_when", paneID = "pane_id"
    }

    public var isOpen: Bool { state == .waiting || state == .starting }
    /// The text in pieces VoiceOver can step through; joined by a blank line they are the whole text.
    public var paragraphs: [String] { (text ?? "").components(separatedBy: "\n\n") }
    public var heading: String { "Plan from \(source)" }
    public var wordsHeading: String { connection == "local" ? "Written by \(source)" : "The plan, in \(source)'s words" }
    /// Where a piece of the plan is among all of them: title, paragraphs, "Done when" and its lines.
    public func place(_ part: Int) -> String {
        let done = doneWhen?.count ?? 0, listed = files?.count ?? 0
        return "part \(part) of \(1 + paragraphs.count + (done == 0 ? 0 : done + 1) + (listed == 0 ? 0 : listed + 1)) of the plan"
    }
    /// Whether all but the files that were added is the same.
    func isSame(as other: AssistantPlan) -> Bool {
        func bare(_ plan: AssistantPlan) -> AssistantPlan {
            var plan = plan
            (plan.added, plan.fingerprint) = (nil, nil)
            return plan
        }
        return bare(self) == bare(other)
    }
    /// What Start does first, in Sheepdog's words: shown outside the frame of the assistant's.
    public var cloneNote: String? {
        repo.map { "Start clones the GitHub repository \($0) into \(folder). If that folder holds this repository already, it is used as it is. Cloning can take up to 5 minutes." }
    }
    public var rowNote: String { "\(folderName ?? folder) · " + (state == .starting ? "was starting" : "nothing runs yet") }

    public var status: String {
        switch state {
        case .waiting: "Nothing runs yet. It starts only when you press Start."
        case .starting: "Sheepdog began to start this plan. Look whether it runs before you press Start."
        case .started: project?.nonEmpty != nil ? "Started as a factory project." : "Started with one agent."
        case .declined: "Declined. Nothing was started."
        case .expired: "This plan expired. Nothing was started. Ask \(source) to send it again."
        case .unknown: "This app is too old to show what happened to this plan. Update it."
        }
    }
}

/// `POST /api/plans/{id}/check`: how sheepdog would run the plan, and why.
public struct PlanAdvice: Decodable, Equatable, Sendable {
    public let recommend, reason: String
    public let fix: String?
    public var recommendation: String { "Recommended: \(recommend == "factory" ? "Factory" : "One agent"). \(reason)" }
}

public enum PlanRunner: Hashable, Sendable {
    case factory
    case agent(kind: String)
}

/// The body of `POST /api/plans/{id}/start`.
public struct PlanStart: Codable, Equatable, Sendable {
    public let fingerprint, runAs: String
    public let kind: String?
    public let again: Bool?
    /// The repository the card shows: the daemon clones no other.
    public var repo: String?
    /// How many added files the card shows: the daemon starts no plan whose files an app does not show.
    public var files: Int?
    enum CodingKeys: String, CodingKey { case fingerprint, runAs = "as", kind, again, repo, files }
    /// A clone may take 5 minutes, and the start checks come after it.
    public var timeout: TimeInterval { repo == nil ? 60 : 420 }
}

/// The open plan card: the words on screen, what the person picked, and what the daemon said.
public struct PlanCard: Equatable, Sendable {
    public static let changedText = "The plan or its files changed. Read it again before you press Start."

    public private(set) var plan: AssistantPlan
    public var runner: PlanRunner?
    public private(set) var changed = false
    /// How often a read brought something new that needs another look.
    public private(set) var changes = 0
    public private(set) var message: String?
    public private(set) var checks: [FactoryStartCheck] = []
    private var again = false
    private var unanswered = false
    /// Files picked here that are not on the computer (PlanFiles.swift).
    public internal(set) var uploads: [PlanUpload] = []
    /// What was picked and is not read yet.
    public internal(set) var reading: PlanReading?
    /// Why a file was not removed.
    public var fileProblem: String?

    public init(_ plan: AssistantPlan) { self.plan = plan }

    /// What is known of the plan. After a Start without an answer the last read may be out of date.
    public var status: String { unanswered ? "It is not known yet whether this plan started." : plan.status }

    /// What Start sends: the fingerprint of the words on screen. Nil keeps Start off.
    public var start: PlanStart? {
        guard plan.isOpen, !isAdding, plan.text?.nonEmpty != nil, let fingerprint = plan.fingerprint?.nonEmpty, let runner else { return nil }
        var kind: String?
        if case let .agent(name) = runner { kind = name }
        return PlanStart(fingerprint: fingerprint, runAs: kind == nil ? "factory" : "agent", kind: kind, again: again ? true : nil, repo: plan.repo, files: plan.added?.count)
    }

    public var startHint: String {
        isAdding ? "Adding files. Start turns on when that is done."
            : runner == nil ? "Pick how to run it, below the plan. Then Start turns on."
            : "Starting runs agents on your model accounts. They use your quota."
    }

    public mutating func pressed() { changed = false; message = nil; checks = [] }
    /// Puts a fresh read on screen. Other words or files need a new look and a new pick, but not the
    /// person's own: what was picked here, or `removed`, the number of the file taken out here.
    public mutating func show(_ fresh: AssistantPlan, removed: Int? = nil) {
        let own = onlyOwnFiles(fresh, removed: removed)
        defer { plan = fresh; unanswered = false }
        if fresh.fingerprint != plan.fingerprint, !own {
            changed = true; changes += 1
            runner = nil; again = false; message = nil; checks = []
        } else if !fresh.isOpen || own {
            message = nil; checks = []
        } else if unanswered {
            message = fresh.state == .waiting ? "Not started. Press Start again." : nil
        }
    }

    /// Start or Decline failed. The caller then reads the plan again and calls `show`.
    public mutating func failed(_ error: Error, action: String, computerName: String, linkUsable: Bool) {
        if let refusal = error as? FactoryRefusal, refusal.code != "proof_required" {
            unanswered = false
            again = refusal.code == "start_unclear"
            message = refusal.code == "plan_changed" ? Self.changedText : refusal.message
        } else if let failure = error as? FactoryStartChecksError {
            unanswered = false
            checks = failure.results.filter { $0.status == "fail" }
            message = "Not started: a start check failed. Fix it, then press Start again."
        } else if ActionRunner.isTransport(error), action == "Start" {
            unanswered = true
            message = "\(computerName) did not answer, so the plan may have started. Look there before you press Start again."
        } else {
            message = factoryActionError(error, computerName: computerName, linkUsable: linkUsable,
                                         prefix: action == "Start" ? "Not started: " : "Not declined: ", retry: "press \(action) again")
        }
    }
}

extension DaemonClient {
    public func plans() async throws -> [AssistantPlan] {
        struct Reply: Decodable { let plans: [AssistantPlan] }
        return try await factoryReply(Reply.self, request: request(encodedPath: "/api/plans"), what: "the plan list").plans
    }

    public func plan(_ id: String) async throws -> AssistantPlan {
        try await factoryReply(AssistantPlan.self, request: request(encodedPath: planPath(id)), what: "the plan")
    }

    /// Runs the start checks on the computer: only for the card the person has open.
    public func checkPlan(_ id: String) async throws -> PlanAdvice {
        try await factoryReply(PlanAdvice.self, request: request(encodedPath: planPath(id) + "/check", method: "POST"), what: "the start checks")
    }

    public func startPlan(_ id: String, _ start: PlanStart) async throws -> AssistantPlan {
        let req = try request(encodedPath: planPath(id) + "/start", method: "POST", body: JSONEncoder().encode(start))
        return try await factoryReply(AssistantPlan.self, request: req, what: "the started plan", structuredRefusal: true)
    }

    public func declinePlan(_ id: String) async throws -> AssistantPlan {
        let req = try request(encodedPath: planPath(id) + "/decline", method: "POST")
        return try await factoryReply(AssistantPlan.self, request: req, what: "the declined plan", structuredRefusal: true)
    }

    func planPath(_ id: String) -> String { "/api/plans/\(factoryPathSegment(id))" }
}
