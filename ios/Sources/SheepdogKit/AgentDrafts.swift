import Foundation
import Observation

/// Words typed to an agent and not sent yet.
@MainActor
@Observable
public final class PromptDraft {
    public var text = "" {
        didSet { if text != oldValue { changed?(false) } }
    }
    /// Written on the lines of its changes.
    public let comments = DiffComments()
    /// `AgentDrafts` writes the words down; true: at once.
    @ObservationIgnored var changed: ((_ now: Bool) -> Void)?
    @ObservationIgnored private var onTheWay: [String] = []

    public init() {}

    /// New agent's words: the computer that keeps them, and the one they are written for now.
    @ObservationIgnored fileprivate var home: String?
    @ObservationIgnored public fileprivate(set) var target: String?

    /// A file that was uploaded to `computer`. It may come when the words are for another one, which does
    /// not have it.
    public func attach(_ path: String, on computer: String) {
        if computer == target { text = Attachments.inserting(path, into: text) }
    }

    /// The words are for `computer` from now on. The files of the one before are not there.
    fileprivate func write(for computer: String?) {
        guard computer != target else { return }
        target = computer
        text = Attachments.withoutNewUploads(text)
    }

    /// What was in the field before a waiting message came into it to be changed.
    @ObservationIgnored private var aside: String?
    public var isEditing: Bool { aside != nil }

    /// What the file may keep: never words that are on their way, nor a message `AgentOutboxes` has.
    var kept: String {
        let words = aside ?? (onTheWay.contains(text.trimmed) ? "" : text)
        return target == home ? words : Attachments.withoutNewUploads(words)
    }

    /// A waiting message's words come into the field. What was there is put aside.
    public func beginEdit(_ words: String) {
        if aside == nil { aside = text }
        text = words
    }

    /// The field is as it was before.
    public func endEdit() {
        guard let before = aside else { return }
        aside = nil
        text = before
        changed?(true)
    }

    /// `words` are being sent. Until `finished`, they stay in the field and out of the file: if the
    /// app ends meanwhile, a message that arrived does not come back.
    public func sending(_ words: String) {
        onTheWay.append(words.trimmed)
        changed?(true)
    }

    public func finished(_ words: String, arrived: Bool) {
        if let index = onTheWay.firstIndex(of: words.trimmed) { onTheWay.remove(at: index) }
        if arrived { clear(sent: words) }
        changed?(true)
    }

    /// `words` reached the agent: the field is empty again, unless it holds other words by now.
    public func clear(sent words: String) {
        if text.trimmed == words.trimmed { text = "" }
    }

    /// The most of a message a quote takes.
    static let quoteLines = 12, quoteCharacters = 600

    /// `words` as "> " lines after what is typed, with a new line under them to write on.
    public func quote(_ words: String) {
        let whole = words.trimmed
        guard !whole.isEmpty else { return }
        var part = String(whole.split(separator: "\n", omittingEmptySubsequences: false).prefix(Self.quoteLines)
            .joined(separator: "\n").prefix(Self.quoteCharacters)).trimmed
        if part != whole { part += "…" }
        let quoted = part.split(separator: "\n", omittingEmptySubsequences: false).map { "> \($0)" }.joined(separator: "\n")
        var before = text
        while before.last?.isWhitespace == true { before.removeLast() }
        text = (before.isEmpty ? "" : before + "\n\n") + quoted + "\n"
    }

    /// Words that were held come back to be changed, before what was typed since.
    public func putBack(_ words: String) {
        text = text.trimmed.isEmpty ? words : words + "\n\n" + text
    }
}

/// What the user writes on question cards and has not sent, by question. One question can be on
/// several cards at once, which share it. Only in memory.
@MainActor
@Observable
public final class OwnWordsDrafts {
    public var words: [String: String] = [:]
    /// The keyboard is in one of the fields.
    public var typing = false

    public init() {}
}

/// The unsent words of each agent's window, the comments on its diff, New agent's first prompt, and the
/// words for each project's lead.
/// Every window on an agent shares one draft. With a file, they outlive the app. The words can be
/// private: the file has complete protection (no one can read it while the device is locked), is
/// left out of backups, and an entry goes when it is sent or emptied, when its computer is
/// unpaired, and 14 days after its last change.
@MainActor
public final class AgentDrafts {
    static let maxAge: TimeInterval = 14 * 24 * 60 * 60

    private struct Place: Hashable {
        let computer: String
        /// Empty for New agent's first prompt, "project:…" for a project.
        let paneID: String
    }

    private struct Entry: Codable {
        var computer: String
        var paneID: String
        var firstSeen: Date?
        var text: String
        var comments: [DiffComment]
        var general: String
        var changed: Date

        var isEmpty: Bool { text.trimmed.isEmpty && comments.isEmpty && general.trimmed.isEmpty }
    }

    private var drafts: [Place: (firstSeen: Date?, draft: PromptDraft)] = [:]
    /// What the file holds, or is about to.
    private var entries: [Place: Entry] = [:]
    private let file: URL?
    private let now: () -> Date
    /// The file was read, or there is none. Before that, nothing is written over it.
    private var loaded = false
    private var unwritten = false
    private var forgotten: Set<String> = []
    private var pending: Task<Void, Never>?

    /// Application Support/drafts.json.
    public static var standardFile: URL? {
        let folder = try? FileManager.default.url(for: .applicationSupportDirectory, in: .userDomainMask, appropriateFor: nil, create: true)
        return folder?.appendingPathComponent("drafts.json")
    }

    /// Without a file, the drafts last as long as this object.
    public init(file: URL? = nil, now: @escaping () -> Date = Date.init) {
        self.file = file
        self.now = now
        load()
    }

    /// The agent's draft, on the computer with this daemon id. Pane ids are used again: a later agent
    /// in the pane (`Agent.firstSeen`) starts with an empty one, and the earlier agent's is forgotten.
    public func draft(computer: String, agent: Agent) -> PromptDraft {
        draft(at: Place(computer: computer, paneID: agent.paneID), firstSeen: agent.firstSeen)
    }

    /// New agent's first prompt for this computer.
    /// If it was last written for another one, the files that only that one has go.
    public func newAgent(computer: String) -> PromptDraft {
        let draft = self.draft(at: Place(computer: computer, paneID: ""), firstSeen: nil)
        if draft.home == nil { (draft.home, draft.target) = (computer, computer) }
        draft.write(for: computer)
        return draft
    }

    /// New agent goes on for another computer. The words stay; only an empty field shows what was left
    /// unsent for that one.
    public func newAgent(_ draft: PromptDraft, for computer: String?) -> PromptDraft {
        draft.write(for: computer)
        if let computer, draft.text.trimmed.isEmpty { return newAgent(computer: computer) }
        return draft
    }

    /// The unsent words to a project's lead. They are the project's: a fresh lead keeps them.
    public func project(computer: String, id: String) -> PromptDraft {
        draft(at: Place(computer: computer, paneID: "project:\(id)"), firstSeen: nil)
    }

    /// New project's goal.
    public func newProject(computer: String) -> PromptDraft { project(computer: computer, id: "") }

    /// The computer was removed from the app.
    public func forget(computer: String) {
        load()
        forgotten.insert(computer)
        drafts = drafts.filter { $0.key.computer != computer }
        entries = entries.filter { $0.key.computer != computer }
        unwritten = true
        write()
    }

    /// Writes what is not written yet, now: the app goes to the background.
    public func flush() {
        load()
        if unwritten { write() }
    }

    private func draft(at place: Place, firstSeen: Date?) -> PromptDraft {
        load()
        if let kept = drafts[place], kept.firstSeen == firstSeen { return kept.draft }
        // A list that does not know the agent yet has no `firstSeen`: it takes nothing away.
        if let firstSeen, let entry = entries[place], entry.firstSeen != firstSeen {
            entries[place] = nil
            unwritten = true
            write()
        }
        let draft = PromptDraft()
        drafts[place] = (firstSeen: firstSeen, draft: draft)
        restore(draft, at: place, firstSeen: firstSeen)
        draft.changed = { [weak self, weak draft] now in
            if let draft { self?.note(draft, at: place, now: now) }
        }
        draft.comments.changed = { [weak draft] now in draft?.changed?(now) }
        return draft
    }

    private func restore(_ draft: PromptDraft, at place: Place, firstSeen: Date?) {
        guard let entry = entries[place], entry.firstSeen == firstSeen else { return }
        draft.comments.restore(entry.comments, general: entry.general)
        draft.text = entry.text
    }

    private func note(_ draft: PromptDraft, at place: Place, now writeNow: Bool) {
        // A reply can come for an agent that has left the pane.
        guard let live = drafts[place], live.draft === draft else { return }
        let comments = draft.comments.kept
        let entry = Entry(computer: place.computer, paneID: place.paneID, firstSeen: live.firstSeen,
                          text: draft.kept, comments: comments.list, general: comments.general, changed: now())
        if entry.isEmpty {
            // Nothing of this agent's to delete: a draft without `firstSeen` leaves the entry be.
            guard let old = entries[place], old.firstSeen == live.firstSeen else { return }
            entries[place] = nil
            unwritten = true
            write()
            return
        }
        if let old = entries[place], old.firstSeen == entry.firstSeen, old.text == entry.text,
           old.comments == entry.comments, old.general == entry.general {
            if writeNow, unwritten { write() }
            return
        }
        entries[place] = entry
        unwritten = true
        if writeNow {
            write()
        } else {
            pending?.cancel()
            pending = Task { [weak self] in
                try? await Task.sleep(for: .seconds(1))
                if !Task.isCancelled { self?.write() }
            }
        }
    }

    /// A file that cannot be read may only be locked: it is tried again later and not written over.
    /// A damaged one is read as empty.
    private func load() {
        guard !loaded, let file else { return }
        var data = Data()
        do {
            data = try Data(contentsOf: file)
        } catch let error as CocoaError where error.code == .fileReadNoSuchFile {
        } catch {
            return
        }
        loaded = true
        for entry in (try? JSONDecoder().decode([Entry].self, from: data)) ?? [] {
            let place = Place(computer: entry.computer, paneID: entry.paneID)
            if forgotten.contains(entry.computer) || expired(entry) {
                unwritten = true
            } else if entries[place] == nil {
                entries[place] = entry
            }
        }
        // Opened while the file was locked.
        for (place, live) in drafts where live.draft.text.isEmpty && live.draft.comments.list.isEmpty {
            restore(live.draft, at: place, firstSeen: live.firstSeen)
        }
        if unwritten { write() }
    }

    private func expired(_ entry: Entry) -> Bool {
        now().timeIntervalSince(entry.changed) >= Self.maxAge
    }

    private func write() {
        pending?.cancel()
        pending = nil
        guard loaded, var url = file else { return }
        entries = entries.filter { !expired($0.value) }
        do {
            if entries.isEmpty {
                if FileManager.default.fileExists(atPath: url.path) { try FileManager.default.removeItem(at: url) }
            } else {
                try FileManager.default.createDirectory(at: url.deletingLastPathComponent(), withIntermediateDirectories: true)
                try JSONEncoder().encode(Array(entries.values)).write(to: url, options: [.atomic, .completeFileProtection])
                // An atomic write makes a new file: say it again each time.
                var values = URLResourceValues()
                values.isExcludedFromBackup = true
                try? url.setResourceValues(values)
            }
            unwritten = false
        } catch {
            // Tried again at the next change, and when the app goes to the background.
        }
    }
}
