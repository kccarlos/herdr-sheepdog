import Foundation

/// A project that was made without a goal: what its page says until the first message starts the lead.
public enum ProjectBeginning {
    /// The two ways to begin that the page offers. A tap sends the words as the owner's first message.
    public enum Starter: String, CaseIterable, Identifiable, Sendable {
        case recentWork, plan

        public var id: Self { self }

        public var title: String {
            switch self {
            case .recentWork: "Pick up recent work"
            case .plan: "Make a plan"
            }
        }

        /// - Parameter suggests: the computer's lead can suggest threads (`Projects.suggestFeature`).
        public func words(suggests: Bool) -> String {
            switch self {
            case .recentWork where suggests:
                "Look at the recent work in this folder and change nothing. Tell me where it stands, then suggest up to three things; start nothing yet."
            case .recentWork:
                "Look at the recent work in this folder and change nothing. Tell me where it stands, then suggest up to three next steps and ask me which to start."
            case .plan:
                "Help me plan this project. Look at the folder and change nothing, then ask me what you need to know, one question at a time."
            }
        }
    }

    /// How far the first message of this device is.
    public enum Step: Equatable, Sendable {
        case none
        /// It is on its way: the lead starts, and that takes a while.
        case going
        /// The computer has it. What was read of the project may still be from before.
        case arrived
    }

    /// The project as this device shows it: with its first message on the way it is no longer empty.
    public static func head(_ head: ProjectHead, _ step: Step) -> ProjectHead {
        guard head.notStarted, step != .none else { return head }
        var head = head
        head.notStarted = false
        head.line = "The lead is starting"
        head.lineKind = .working
        head.lead.state = .starting
        return head
    }

    /// The computer has `words` as the first message, though no answer said so.
    public static func took(_ words: String, _ detail: ProjectDetail?) -> Bool {
        guard let detail, !detail.head.notStarted, !words.trimmed.isEmpty else { return false }
        return detail.goal.trimmed == words.trimmed
    }

    /// Words that the computer kept of a start that failed, for the field. Each are offered once: what the
    /// owner then takes out of the field does not come back.
    public static func returned(_ detail: ProjectDetail, _ step: Step, field: String, offered: String?) -> String? {
        let words = detail.draft.trimmed
        guard detail.head.notStarted, step == .none, !words.isEmpty, words != offered, field.trimmed.isEmpty else { return nil }
        return words
    }
}
