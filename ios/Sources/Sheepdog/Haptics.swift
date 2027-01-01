import AVFoundation
import CoreHaptics
import UIKit

/// The moments worth feeling: a session opening, something that needs a
/// decision (and its answer landing), and stopping the voice mid-sentence.
@MainActor
enum Haptics {
    static func connected() {
        UINotificationFeedbackGenerator().notificationOccurred(.success)
    }

    /// A push arrived. Light whatever its urgency: the "needs you" cue
    /// belongs to a new question with options, not to how loud the orchestrator
    /// wanted a push to be (review A3).
    static func push() {
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
    }

    static func stop() {
        UIImpactFeedbackGenerator(style: .rigid).impactOccurred()
    }

    /// A new question with options is waiting on you (`pending.created`):
    /// its own pattern — tap, tap, then a short swell — and a short
    /// two-note chime, so it is never mistaken for a push or a warning.
    static func needsYou() {
        NeedsYouCue.shared.play()
    }

    /// The daemon took the tapped answer.
    static func answered() {
        UINotificationFeedbackGenerator().notificationOccurred(.success)
    }

    /// The answer did not land (gone, or refused).
    static func answerFailed() {
        UINotificationFeedbackGenerator().notificationOccurred(.error)
    }

    /// Something needs a look, but nothing failed (the mic went quiet).
    static func warning() {
        UINotificationFeedbackGenerator().notificationOccurred(.warning)
    }

    static func tap() {
        UISelectionFeedbackGenerator().selectionChanged()
    }

    /// A new conversation started.
    static func newConversation() {
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
    }
}

/// What `NeedsYouChime` needs of an `AVAudioPlayer`; the tests pass their own.
protocol ChimePlayer: AnyObject {
    var currentTime: TimeInterval { get set }
    func prepareToPlay() -> Bool
    func play() -> Bool
    func stop()
}

extension AVAudioPlayer: ChimePlayer {}

/// Plays the chime without ever blocking the caller. Creating, preparing and
/// starting an `AVAudioPlayer` are synchronous calls to the audio service; on
/// a cloud Mac's simulator the main thread was found waiting for a lock in
/// `prepareToPlay`, 15 and 50 s after launch, and the app was frozen
/// (2026-12-21). So every call to the player is made on one private serial
/// queue. Questions behind a stuck call wait there and are dropped as late.
final class NeedsYouChime: @unchecked Sendable {
    /// A chime later than this is dropped. It goes with a haptic of under half
    /// a second: past about a second it no longer reads as the same cue, and
    /// the question is already on the screen.
    static let latest: Duration = .seconds(1)

    private let queue: DispatchQueue
    private let makePlayer: () -> ChimePlayer?
    private let now: () -> ContinuousClock.Instant
    /// Only used on `queue`.
    private var player: ChimePlayer?

    init(queue: DispatchQueue = DispatchQueue(label: "sheepdog.needs-you-chime", qos: .userInitiated),
         now: @escaping () -> ContinuousClock.Instant = { .now },
         makePlayer: @escaping () -> ChimePlayer? = NeedsYouChime.audioPlayer) {
        self.queue = queue
        self.now = now
        self.makePlayer = makePlayer
    }

    func play() {
        let asked = now()
        queue.async { [self] in
            if player == nil { player = makePlayer() }
            guard let player else { return }
            _ = player.prepareToPlay()
            guard now() - asked <= Self.latest else {
                // Preparing took the audio hardware; only stop() gives it
                // back when nothing plays.
                player.stop()
                return
            }
            player.currentTime = 0
            _ = player.play()
        }
    }

    private static func audioPlayer() -> ChimePlayer? {
        let player = try? AVAudioPlayer(data: NeedsYouCue.chime())
        player?.volume = 0.6
        return player
    }
}

protocol CueEngine: AnyObject {
    func start() throws
    func playCue() throws
}

/// Creating and starting the haptic engine held an iPhone 13's main thread for
/// 0.13 s at the first question, so, like the chime, it has its own queue.
final class NeedsYouVibration: @unchecked Sendable {
    private let queue: DispatchQueue
    private let makeEngine: () throws -> CueEngine?
    private let fallback: @MainActor @Sendable () -> Void
    private var engine: CueEngine?  // only used on `queue`

    init(queue: DispatchQueue = DispatchQueue(label: "sheepdog.needs-you-vibration", qos: .userInteractive),
         fallback: @escaping @MainActor @Sendable () -> Void = { Haptics.warning() },
         makeEngine: @escaping () throws -> CueEngine? = NeedsYouVibration.hapticEngine) {
        self.queue = queue
        self.fallback = fallback
        self.makeEngine = makeEngine
    }

    func play() {
        let asked = ContinuousClock.now
        queue.async { [self] in
            do {
                if engine == nil { engine = try makeEngine() }
                guard let engine else { return fallBack() }
                try engine.start()
                guard .now - asked <= NeedsYouChime.latest else { return }
                try engine.playCue()
            } catch {
                fallBack()
            }
        }
    }

    private func fallBack() { DispatchQueue.main.async { [fallback] in fallback() } }

    private static func hapticEngine() throws -> CueEngine? {
        guard CHHapticEngine.capabilitiesForHardware().supportsHaptics else { return nil }
        let engine = try CHHapticEngine()
        engine.isAutoShutdownEnabled = true
        return engine
    }
}

extension CHHapticEngine: CueEngine {
    func playCue() throws {
        let sharp = [CHHapticEventParameter(parameterID: .hapticIntensity, value: 1), CHHapticEventParameter(parameterID: .hapticSharpness, value: 0.9)]
        let events = [
            CHHapticEvent(eventType: .hapticTransient, parameters: sharp, relativeTime: 0),
            CHHapticEvent(eventType: .hapticTransient, parameters: sharp, relativeTime: 0.12),
            CHHapticEvent(eventType: .hapticContinuous, parameters: [
                CHHapticEventParameter(parameterID: .hapticIntensity, value: 0.6),
                CHHapticEventParameter(parameterID: .hapticSharpness, value: 0.3),
            ], relativeTime: 0.26, duration: 0.18),
        ]
        let pattern = try CHHapticPattern(events: events, parameters: [])
        try makePlayer(with: pattern).start(atTime: CHHapticTimeImmediate)
    }
}

/// The needs-you cue: a Core Haptics pattern and a 0.3 s chime. The chime
/// plays through `AVAudioPlayer` on the app's shared audio session — the
/// running voice session's route, AirPods included — rather than as a
/// system sound, which is not heard in AirPods mid-session.
@MainActor
final class NeedsYouCue {
    static let shared = NeedsYouCue()

    private let vibration = NeedsYouVibration()
    private let chime = NeedsYouChime()

    private init() {}

    func play() {
        vibration.play()
        #if DEBUG
        if DebugLaunch.demoSilent { return }
        #endif
        chime.play()
    }

    /// Short notes (hertz and seconds; E6 then A6 for a question) with soft
    /// edges, as a 16-bit mono WAV.
    nonisolated static func chime(_ notes: [(Double, Double)] = [(1318.5, 0.11), (1760.0, 0.17)], sampleRate: Double = 44_100) -> Data {
        var samples: [Int16] = []
        for (frequency, seconds) in notes {
            let count = Int(sampleRate * seconds)
            for i in 0 ..< count {
                let t = Double(i) / sampleRate
                let attack = min(1, t / 0.008)
                let release = min(1, Double(count - i) / (sampleRate * 0.06))
                let value = sin(2 * .pi * frequency * t) * 0.35 * attack * release
                samples.append(Int16(value * Double(Int16.max)))
            }
        }
        var data = Data()
        func append<T: FixedWidthInteger>(_ v: T) { withUnsafeBytes(of: v.littleEndian) { data.append(contentsOf: $0) } }
        let bytes = samples.count * 2
        data.append(contentsOf: Array("RIFF".utf8)); append(UInt32(36 + bytes))
        data.append(contentsOf: Array("WAVE".utf8)); data.append(contentsOf: Array("fmt ".utf8))
        append(UInt32(16)); append(UInt16(1)); append(UInt16(1))
        append(UInt32(sampleRate)); append(UInt32(sampleRate * 2)); append(UInt16(2)); append(UInt16(16))
        data.append(contentsOf: Array("data".utf8)); append(UInt32(bytes))
        for s in samples { append(s) }
        return data
    }
}
