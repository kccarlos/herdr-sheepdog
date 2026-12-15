import RemoteDesktopCore
import RemoteDesktopRender
import SheepdogKit

protocol ScreenAudioPlaying: AnyObject {
    func start(_ chunks: AsyncStream<AudioChunk>)
    func stop()
    var counts: (scheduled: Int, dropped: Int, underruns: Int) { get }
}

extension AudioPlayer: ScreenAudioPlaying {
    var counts: (scheduled: Int, dropped: Int, underruns: Int) { (statistics.scheduledChunks, statistics.droppedChunks, statistics.underruns) }
}

/// Plays the Mac's sound while `ScreenSoundRule` allows. A stopped
/// `AudioPlayer` keeps the audio session it set up, which the voice may have
/// changed since, so each start makes a new one.
@MainActor
final class ScreenSound {
    let available: Bool
    private let output: (any AudioOutput)?
    private let makePlayer: () -> any ScreenAudioPlaying
    private let log: (String) -> Void
    private var player: (any ScreenAudioPlaying)?
    private var state: ScreenSoundRule.State?

    init(output: (any AudioOutput)?, makePlayer: @escaping () -> any ScreenAudioPlaying = { AudioPlayer() },
         log: @escaping (String) -> Void = ScreenSessionLog.write) {
        (self.output, available, self.makePlayer, self.log) = (output, output != nil, makePlayer, log)
    }

    func update(on: Bool, suspended: Bool, voiceHeld: Bool) {
        let next = ScreenSoundRule.state(on: on, available: available, suspended: suspended, voiceHeld: voiceHeld)
        guard next != state else { return }
        if next != .on { stop() }
        state = next
        log("screen sound=\(next.rawValue)")
        guard next == .on, let output else { return }
        player = makePlayer()
        player?.start(output.chunks())
    }

    /// Stops and drops the player; logs its counts, never audio.
    func stop() {
        guard let player else { return }
        player.stop()
        self.player = nil
        log("screen sound chunks=\(player.counts.scheduled)/\(player.counts.dropped)/\(player.counts.underruns)")
    }
}
