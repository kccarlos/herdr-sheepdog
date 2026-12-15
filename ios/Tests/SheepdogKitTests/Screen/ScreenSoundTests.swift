#if os(iOS)
import RemoteDesktopCore
import XCTest
@testable import Sheepdog

/// `ScreenSound` with a fake sound stream and fake players: a fresh player
/// for every start, each stopped once, and no stream asked for while held.
@MainActor
final class ScreenSoundTests: XCTestCase {
    private final class Output: AudioOutput, @unchecked Sendable {
        var calls = 0
        func chunks() -> AsyncStream<AudioChunk> {
            calls += 1
            return AsyncStream { $0.finish() }
        }
    }

    private final class Player: ScreenAudioPlaying {
        var starts = 0
        var stops = 0
        func start(_ chunks: AsyncStream<AudioChunk>) { starts += 1 }
        func stop() { stops += 1 }
        var counts: (scheduled: Int, dropped: Int, underruns: Int) { (7, 1, 0) }
    }

    func testVoiceStopsMacSoundAndAFreshPlayerStartsAfterIt() {
        let output = Output()
        var players: [Player] = []
        var lines: [String] = []
        let sound = ScreenSound(output: output, makePlayer: { let p = Player(); players.append(p); return p }, log: { lines.append($0) })

        sound.update(on: false, suspended: false, voiceHeld: false)
        XCTAssertEqual(players.count, 0, "off at connect")
        sound.update(on: true, suspended: false, voiceHeld: false)
        sound.update(on: true, suspended: false, voiceHeld: true)
        let callsWhileHeld = output.calls
        sound.update(on: true, suspended: false, voiceHeld: true)
        XCTAssertEqual(output.calls, callsWhileHeld, "no stream while the voice holds the audio session")
        sound.update(on: true, suspended: false, voiceHeld: false)
        sound.update(on: true, suspended: true, voiceHeld: false)
        sound.update(on: true, suspended: false, voiceHeld: false)
        sound.stop()

        XCTAssertEqual(players.count, 3, "never a stopped player again")
        XCTAssertEqual(players.map(\.starts), [1, 1, 1])
        XCTAssertEqual(players.map(\.stops), [1, 1, 1])
        XCTAssertEqual(output.calls, 3)
        XCTAssertEqual(lines, ["screen sound=off", "screen sound=on",
                               "screen sound chunks=7/1/0", "screen sound=held-voice", "screen sound=on",
                               "screen sound chunks=7/1/0", "screen sound=held-background", "screen sound=on",
                               "screen sound chunks=7/1/0"])
    }
}
#endif
