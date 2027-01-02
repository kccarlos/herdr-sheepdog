import Foundation

/// What the New factory project sheet shows: a folder, one sentence, and only what stops Start
/// (`dev/design/0016-factory-ui.md` §4).
public struct FactoryNewProjectForm: Equatable, Sendable {
    public struct FolderOption: Identifiable, Equatable, Sendable {
        public let path: String
        public let git: Bool
        public let isExistingProject: Bool
        /// Shown when another folder has the same name.
        public internal(set) var shownPath: String?
        public var id: String { path }
        public var name: String { path.split(separator: "/").last.map(String.init) ?? path }
        public var isSelectable: Bool { !isExistingProject }
        public var accessibilityLabel: String { [name, shownPath, mark].compactMap { $0 }.joined(separator: ", ") }
        /// Why it can't be started; nil when it can.
        public var mark: String? {
            isExistingProject ? "Already a factory project. Open it to give it a new goal." : git ? nil : "Not a git repository"
        }
    }

    public static let notGitText = "This folder is not a git repository. Pick another folder, or make it one."
    public static let goalHint = "One sentence is enough. The coordinator asks about the rest."
    public static let intro =
        "An agent, the coordinator, talks it over with you. Then it plans the tasks, and other agents build and review them."
    public static let startedMessage = "Started. The coordinator asks you before it plans."
    public static let checkFailureMessage =
        "Can't run the start checks: sheepdog did not answer in time. Check that sheepdog is running, then check again."

    public let folders: [FolderOption]
    public let selectedFolder: String?
    /// The failed checks of the picked folder. Other warnings do not stop a project, so they are not shown.
    public let problems: [FactoryStartCheck]
    /// A full disk does not stop Start either, but the factory then holds every agent, so it is said.
    public let diskWarning: FactoryStartCheck?
    private let hasGoal: Bool

    /// `checks` are the results so far by folder: a late answer about another folder is never this one's.
    public init(spaces: SpacesView? = nil, heads: [FactoryProjectHead], selectedFolder: String?,
                goal: String, checks: [String: [FactoryStartCheck]] = [:]) {
        let existing = Set(heads.compactMap(\.folder).map(Self.normalizePath))
        var seen: Set<String> = []
        let candidates = (spaces?.spaces.map { ($0.path, $0.git) } ?? [])
            + (spaces?.folders.map { ($0.path, $0.git) } ?? [])
            + heads.compactMap { $0.folder.map { ($0, true) } }
        var folders: [FolderOption] = candidates.compactMap { path, git in
            let clean = Self.normalizePath(path)
            guard !clean.isEmpty, seen.insert(clean).inserted else { return nil }
            return FolderOption(path: clean, git: git, isExistingProject: existing.contains(clean))
        }
        let names = Dictionary(grouping: folders, by: \.name)
        for i in folders.indices where names[folders[i].name, default: []].count > 1 { folders[i].shownPath = folders[i].path }
        self.folders = folders
        self.selectedFolder = selectedFolder.map(Self.normalizePath)?.nonEmpty
        let results = self.selectedFolder.flatMap { checks[$0] } ?? []
        problems = results.filter { $0.status == "fail" }
        diskWarning = results.first { $0.name == "disk" && $0.status == "warn" }
        hasGoal = !goal.trimmed.isEmpty
    }

    private var selected: FolderOption? { selectedFolder.flatMap { path in folders.first { $0.path == path } } }
    public var isEmptyFolders: Bool { folders.isEmpty }
    private var hasFolder: Bool { selected?.isSelectable == true && selected?.git == true }
    /// The folder to run the start checks in, once there is also something to start.
    public var folderToCheck: String? { hasFolder && hasGoal ? selectedFolder : nil }
    /// The daemon checks again at Start, so only a known problem turns it off.
    public var canStart: Bool { folderToCheck != nil && problems.isEmpty }
    public var startHint: String {
        if !hasFolder { return selected?.isSelectable == true ? Self.notGitText : "Start turns on when a folder is picked." }
        if !hasGoal { return "Start turns on when you say what you want to work on." }
        return problems.isEmpty ? "Starting runs agents on your model accounts. They use your quota."
            : "Start turns on when no check fails."
    }
    /// The rows of the checks card: what fails, then the full disk.
    public var shownChecks: [FactoryStartCheck] { problems + (diskWarning.map { [$0] } ?? []) }
    private var diskAnnouncement: String? {
        diskWarning.map { "Warning: \($0.detail?.trimmed.nonEmpty ?? "the disk is full")." }
    }
    /// What VoiceOver hears when the checks answer; nil when the card shows nothing.
    public var checksAnnouncement: String? {
        [problemsSummary, diskAnnouncement].compactMap { $0 }.joined(separator: " ").nonEmpty
    }
    /// What VoiceOver hears after Check again when nothing fails: not "all clear" while the disk is full.
    public var canStartAnnouncement: String {
        ["No check fails. You can start.", diskAnnouncement].compactMap { $0 }.joined(separator: " ")
    }
    public var problemsSummary: String? {
        switch problems.count {
        case 0: nil
        case 1: "1 check failed. Fix it, then check again."
        case let count: "\(count) checks failed. Fix them, then check again."
        }
    }

    public static func normalizePath(_ path: String) -> String {
        var value = path.trimmed
        while value.count > 1, value.hasSuffix("/") {
            value.removeLast()
        }
        return value
    }

    public static func spacesFailureMessage(
        _ result: Result<SpacesView, Error>? = .failure(DaemonError.rejected(status: 502, message: "")),
        computerName: String, linkUsable: Bool = true
    ) -> String {
        guard case let .failure(error) = result else {
            return "No folders to pick yet. Open a workspace in herdr on \(computerName), then try again."
        }
        if case .rejected(status: 502, _) = error as? DaemonError {
            return "No folders to pick: herdr cannot be reached on \(computerName). "
                + "Open herdr-app on \(computerName), then try again."
        }
        return RequestFailure(error, linkUsable: linkUsable, name: computerName).message
    }

    public static func startErrorMessage(_ error: Error, computerName: String, linkUsable: Bool = true) -> String {
        factoryStartError(error, action: "Start", computerName: computerName, linkUsable: linkUsable)
    }

    public static func isFactoryUnavailable(_ error: Error) -> Bool {
        guard case .rejected(status: 503, _) = error as? DaemonError else { return false }
        return true
    }
}
