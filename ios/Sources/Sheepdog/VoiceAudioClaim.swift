import Observation

/// A voice holds the audio session, so Mac sound must not play (R6). Each
/// voice reports for itself and stops counting once it is gone. Held until
/// one reports: a process with no voice keeps Mac sound off.
@MainActor @Observable
final class VoiceAudioClaim {
    static let shared = VoiceAudioClaim()
    private struct Entry { weak var owner: AnyObject?; var held: Bool }
    private var entries: [ObjectIdentifier: Entry] = [:]
    var held: Bool {
        let live = entries.values.filter { $0.owner != nil }
        return live.isEmpty || live.contains { $0.held }
    }

    /// Reads untracked and assigns the whole table (a subscript's modify reads
    /// too): a voice made inside a SwiftUI update (the demo's @StateObject)
    /// would otherwise subscribe that update, and the next voice's report
    /// would invalidate it mid-update (an AttributeGraph abort).
    func set(_ held: Bool, by owner: AnyObject) {
        var next = _entries
        let old = next[ObjectIdentifier(owner)]
        guard old?.held != held || old?.owner == nil else { return }
        next[ObjectIdentifier(owner)] = Entry(owner: owner, held: held)
        entries = next
    }
}
