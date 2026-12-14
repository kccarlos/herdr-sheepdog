import RemoteDesktopCore
import RemoteDesktopSimulated
import ScreenProbeCore
import Synchronization
import Testing

@Suite struct OptionsTests {
    @Test func readsHostPortUserCodecAndVirtualDisplay() throws {
        let options = try ProbeOptions.parse(["--user", "tester", "--codec", "h264", "--virtual", "1180x820", "mac.example:5901"])
        #expect(options.host == "mac.example")
        #expect(options.port == 5901)
        #expect(options.username == "tester")
        #expect(options.codec == .h264)
        #expect(options.virtualDisplay == PixelSize(width: 1180, height: 820))
    }

    @Test func defaultsToPort5900AutomaticCodecAndTheMacsOwnDisplays() throws {
        let options = try ProbeOptions.parse(["--user", "tester", "mac.example"])
        #expect(options.port == 5900)
        #expect(options.codec == .automatic)
        #expect(options.virtualDisplay == nil)
    }

    @Test func refusesAPasswordInTheArguments() {
        #expect(throws: ProbeError.self) { try ProbeOptions.parse(["--user", "tester", "--password", "x", "mac.example"]) }
    }

    @Test func needsAUserAndAHost() {
        #expect(throws: ProbeError.self) { try ProbeOptions.parse(["mac.example"]) }
        #expect(throws: ProbeError.self) { try ProbeOptions.parse(["--user", "tester"]) }
        #expect(throws: ProbeError.self) { try ProbeOptions.parse(["--user", "tester", "--codec", "vp9", "mac.example"]) }
    }
}

@Suite struct LadderTests {
    private func request(_ mode: SessionOptions.ModePreference) -> ConnectionRequest {
        ConnectionRequest(
            options: SessionOptions(mode: mode),
            transport: SimulatedTransport(),
            prompts: StaticPromptHandler(username: "demo", password: "demo")
        )
    }

    @Test func reportsHighPerformanceWithCodecDisplayAndSound() async {
        let attempts = await runLadder(backend: SimulatedBackend(), codecWait: .seconds(5), request: request)
        #expect(attempts.count == 1)
        guard case .connected(let asked, let seen) = attempts.first else { Issue.record("not connected"); return }
        #expect(asked == .automatic)
        #expect(seen.mode == .highPerformance)
        #expect(seen.codec == "HEVC 4:4:4")
        #expect(seen.displays == ["2560x1600 px, scale 2.0, physical"])
        #expect(seen.audio == "available")
    }

    @Test func reportsStandardWithNoCodecAndWhySoundIsMissing() async {
        var scenario = SimulationScenario()
        scenario.offeredModes = [.standard]
        let attempts = await runLadder(backend: SimulatedBackend(scenario: scenario), codecWait: .milliseconds(200), request: request)
        guard case .connected(_, let seen) = attempts.first else { Issue.record("not connected"); return }
        #expect(seen.mode == .standard)
        #expect(seen.codec == nil)
        #expect(seen.audio.hasPrefix("unavailable"))
    }

    @Test func fallsBackToStandardAndKeepsTheReasonHighPerformanceFailed() async {
        let attempts = await runLadder(backend: FailsHighPerformanceOnce(), codecWait: .milliseconds(200), request: request)
        #expect(attempts.count == 2)
        guard case .failed(let firstAsked, let reason) = attempts.first else { Issue.record("first did not fail"); return }
        #expect(firstAsked == .automatic)
        #expect(reason.contains("mediaBlocked"))
        guard case .connected(let secondAsked, _) = attempts.last else { Issue.record("fallback did not connect"); return }
        #expect(secondAsked == .require(.standard))
    }

    @Test func stopsAtAFailureThatIsNotAboutTheMode() async {
        var scenario = SimulationScenario()
        scenario.failure = (phase: .authenticating, error: .authenticationFailed(detail: nil))
        let attempts = await runLadder(backend: SimulatedBackend(scenario: scenario), codecWait: .milliseconds(200), request: request)
        #expect(attempts.count == 1)
        guard case .failed = attempts.first else { Issue.record("expected a failure"); return }
    }
}

@Suite struct ReportTests {
    @Test func namesTheModeAndSaysStandardHasNoVideoCodec() {
        let seen = ProbeObservation(mode: .standard, security: "SRP", codec: nil, displays: ["1024x768 px, scale 1.0, physical"], audio: "unavailable (requiresMode(highPerformance))")
        let text = renderReport([.connected(asked: .automatic, seen)])
        #expect(text.contains("mode: Standard"))
        #expect(text.contains("codec: none (Standard"))
        #expect(text.contains("display: 1024x768 px, scale 1.0, physical"))
        #expect(text.contains("audio: unavailable"))
    }

    @Test func redactsTheHostAndAnyIPv4Address() {
        let text = Redactor.redact("connecting to mac.example, then 192.168.0.12:5901", host: "mac.example")
        #expect(!text.contains("mac.example"))
        #expect(!text.contains("192.168"))
    }
}

/// Fails the first attempt as a blocked media path would, then connects in the mode asked for.
final class FailsHighPerformanceOnce: RemoteDesktopBackend {
    private let calls = Mutex(0)
    private let inner = SimulatedBackend()
    var descriptor: BackendDescriptor { inner.descriptor }

    func connect(_ request: ConnectionRequest) async throws(ConnectionFailure) -> any RemoteSession {
        let call = calls.withLock { $0 += 1; return $0 }
        if call == 1 { throw .modeUnavailable(mode: .highPerformance, reason: .mediaBlocked) }
        return try await inner.connect(request)
    }
}
