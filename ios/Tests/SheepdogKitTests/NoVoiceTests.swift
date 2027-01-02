#if os(iOS)
@testable import Sheepdog
@testable import SheepdogKit
import XCTest

/// A computer with no voice (`voice.mode` "off") is not an error: nothing
/// invites to talk or asks for the microphone.
@MainActor
final class NoVoiceTests: XCTestCase {
    private let suite = "sheepdog.tests.no-voice"
    private var directory: URL!

    override func setUp() {
        NoVoiceStub.version = "v0.2.26"
        UserDefaults().removePersistentDomain(forName: suite)
        directory = FileManager.default.temporaryDirectory.appendingPathComponent("NoVoiceTests-\(UUID().uuidString)", isDirectory: true)
    }

    override func tearDown() {
        UserDefaults().removePersistentDomain(forName: suite)
        try? FileManager.default.removeItem(at: directory)
    }

    /// An app on one computer whose `/api/state` says `voice`. A loose address
    /// has no pairing, so the session itself knows this computer as "".
    private func makeModel(voice: String, id: String = "c") throws -> SessionViewModel {
        NoVoiceStub.voice = voice
        NoVoiceStub.agents = ""
        NoVoiceStub.brainInState = ""
        let defaults = try XCTUnwrap(UserDefaults(suiteName: suite))
        let store = SettingsStore(defaults: defaults, computers: ComputerStore(defaults: defaults, secrets: MemorySecretStore()))
        store.address = "127.0.0.1:9"
        store.hasBeenConfigured = true
        let model = SessionViewModel(settings: store, cache: ConversationCache(directory: directory))
        let endpoint = try XCTUnwrap(store.endpoint)
        let connection = ComputerConnection(computerID: id, address: endpoint.display) { _ in
            let config = URLSessionConfiguration.ephemeral
            config.protocolClasses = [NoVoiceStub.self]
            return DaemonClient(endpoint: endpoint, session: URLSession(configuration: config))
        }
        model.fleet.set([ComputerModel(id: id, name: "Mac", addresses: [endpoint.display], certExpires: nil,
                                       connection: connection, scheduler: ManualLinkClock(), demand: LinkDemand(isCurrent: false))])
        model.fleet.makeCurrent(id)
        model.attachCurrent()
        return model
    }

    func testNoVoiceOffersNoTalking() async throws {
        let model = try makeModel(voice: #""mode":"off","no_voice":true,"status":"closed""#)
        defer { model.fleet.set([]) }
        await model.refreshState(quiet: true)

        XCTAssertEqual(model.shownVoiceState, .voiceOff)
        XCTAssertEqual(VoiceBarModel(state: model.shownVoiceState).orbAction, .none)
        XCTAssertEqual(model.statusLine, "No voice · answer by tapping")

        model.handle(route: .talk) // Siri, the Action Button, Control Center
        await pump("the banner") { model.notices.banner != nil }
        XCTAssertFalse(model.voice.wantsConnection)
        XCTAssertEqual(model.notices.banner?.message, "Voice is off on your computer.")
        XCTAssertEqual(model.notices.banner?.hint?.contains("sheepdog setup"), true)
    }

    /// Setup cannot change `--voice=off`, so it is not advised.
    func testAVoiceOffForThisRunAdvisesNoSetup() async throws {
        let model = try makeModel(voice: #""mode":"off","status":"closed""#)
        defer { model.fleet.set([]) }
        await model.refreshState(quiet: true)

        model.showNoVoice()
        XCTAssertEqual(model.notices.banner?.hint, "You can still see your agents and answer them.")
    }

    /// A voice added while the app was in the background: "Talk to Sheepdog"
    /// asks again instead of trusting the old answer.
    func testAVoiceAddedSinceTheLastAnswerCanBeTalkedTo() async throws {
        let model = try makeModel(voice: #""mode":"off","no_voice":true,"status":"closed""#)
        defer { model.fleet.set([]) }
        model.agreeToAIServices()
        await model.refreshState(quiet: true)

        NoVoiceStub.voice = #""mode":"gemini","status":"closed""#
        model.handle(route: .talk)
        await pump("the session starts") { model.voice.wantsConnection }
        model.voice.stop()
    }

    func testTheVoiceIsOffBannerGoesWhenAVoiceIsAdded() async throws {
        let model = try makeModel(voice: #""mode":"off","no_voice":true,"status":"closed""#)
        defer { model.fleet.set([]) }
        await model.refreshState(quiet: true)
        model.showNoVoice()
        XCTAssertNotNil(model.notices.banner)

        NoVoiceStub.voice = #""mode":"gemini","status":"closed""#
        await model.refreshState(quiet: true)
        XCTAssertNil(model.notices.banner)
    }

    /// A computer that cannot be reached is offline, with its retry.
    func testAnUnreachableComputerReadsAsOfflineNotAsVoiceless() async throws {
        let model = try makeModel(voice: #""mode":"off","status":"closed""#)
        defer { model.fleet.set([]) }
        await model.refreshState(quiet: true)

        model.fleet.current?.setPath(NetworkPath(satisfied: false))
        XCTAssertEqual(model.shownVoiceState, .disconnected)
        XCTAssertNotEqual(model.statusLine, "No voice · answer by tapping")
    }

    /// Catches the orange counts of a computer that is away: what was kept of it cannot be answered.
    func testAKeptQuestionIsNotCountedAsWaiting() async throws {
        let model = try makeModel(voice: #""mode":"off","status":"closed""#, id: "")
        NoVoiceStub.agents = #"{"pane_id":"p1","alias":"shop-tests","state":"blocked"}"#
        defer { NoVoiceStub.agents = ""; model.fleet.set([]) }
        await model.refreshState(quiet: true)
        XCTAssertEqual(model.waitingEverywhere, 1)
        XCTAssertEqual(model.currentComputerID, model.fleet.currentID)

        model.fleet.current?.setPath(NetworkPath(satisfied: false))
        model.fleet.current?.setDemand(LinkDemand(isCurrent: true, phase: .active, voiceOn: true))
        XCTAssertEqual(model.fleet.current?.link.state, .noNetwork)
        XCTAssertEqual(model.flock.running.count, 1, "the agent itself is kept")
        XCTAssertEqual(model.waitingEverywhere, 0)
    }

    /// Catches a second iPad window offering "Use here" for a voice there is not.
    func testWithNoVoiceNoWindowOffersToMoveIt() {
        XCTAssertFalse(SessionCapsule.audioElsewhere(noVoice: true, ownsAudio: false, heldElsewhere: true))
        XCTAssertTrue(SessionCapsule.audioElsewhere(noVoice: false, ownsAudio: false, heldElsewhere: false))
    }

    /// "Talk to Sheepdog" from a cold launch connects before the state is
    /// known: it must end before the microphone question.
    func testAConnectThatFindsNoVoiceEndsBeforeTheMicrophone() async throws {
        let model = try makeModel(voice: #""mode":"off","status":"closed""#)
        defer { model.fleet.set([]) }
        model.agreeToAIServices()

        model.connect()
        XCTAssertTrue(model.voice.wantsConnection)
        await pump("the session ends") { !model.voice.wantsConnection }
        XCTAssertFalse(model.presentation.isShowing(.primer(.microphone)))
        XCTAssertEqual(model.notices.banner?.message, "Voice is off on your computer.")
    }

    /// The orb on a computer that is too old says what to update instead of
    /// staying on "Connecting…", and finds the computer again once it is updated.
    func testAConnectToATooOldComputerSaysWhatToUpdate() async throws {
        let model = try makeModel(voice: #""mode":"off","status":"closed""#)
        defer { model.fleet.set([]) }
        model.agreeToAIServices()
        NoVoiceStub.version = "v0.1.42"
        let link = try XCTUnwrap(model.fleet.current)
        link.setDemand(LinkDemand())
        link.start()
        await pump("the first check calls it too old") { link.snapshot.updateMessage == ProtocolHandshake.daemonTooOldMessage }

        model.connect()
        await pump("the session ends") { !model.voice.wantsConnection }
        XCTAssertEqual(model.notices.banner?.message, ProtocolHandshake.daemonTooOldMessage)

        NoVoiceStub.version = "v0.2.26"
        model.connect()
        await pump("the session goes on to the voice check") { !model.voice.wantsConnection }
        XCTAssertEqual(model.notices.banner?.message, "Voice is off on your computer.")
        await pump("the link checks again") { link.reachability.isOnline }
    }

    /// Settings ▸ Models: an orchestrator that is off is a quiet line, not the
    /// daemon's own words in red; a real failure is still an error.
    func testAnOrchestratorThatIsOffIsNotAnError() async throws {
        let model = try makeModel(voice: #""mode":"off","no_voice":true,"status":"closed""#)
        defer { model.fleet.set([]) }
        await model.refreshState(quiet: true)
        XCTAssertTrue(model.voiceNotChosen)

        for (body, needsKey) in [(#"{"error":"off (no Gemini key)","key":"GEMINI_API_KEY"}"#, true), (#"{"error":"off (--brain=off)"}"#, false)] {
            NoVoiceStub.brain = (503, body)
            await model.settingsModel.loadBrainModels()
            XCTAssertEqual(model.settingsModel.orchestratorOff, OrchestratorOff(needsKey: needsKey))
            XCTAssertNil(model.settingsModel.brainError)
        }
        NoVoiceStub.brain = (500, #"{"error":"broken"}"#)
        await model.settingsModel.loadBrainModels()
        XCTAssertNotNil(model.settingsModel.brainError)
        XCTAssertNil(model.settingsModel.orchestratorOff, "one line or the other")

        XCTAssertEqual(ModelsView.offText(canAdd: false), "Off on this computer.")
        XCTAssertEqual(ModelsView.offText(canAdd: true), "Off on this computer. To add one, run `sheepdog setup`.")
    }

    /// Catches a typed line asking for AI consent when no voice and no
    /// orchestrator is there to answer it; with a text model it still asks.
    func testATypedLineNeedsSomethingToAnswerIt() async throws {
        let model = try makeModel(voice: #""mode":"off","status":"closed""#)
        defer { model.fleet.set([]) }
        await model.refreshState(quiet: true)
        let sent = await model.sendTyped("hello")
        XCTAssertFalse(sent)
        XCTAssertFalse(model.canAsk)
        XCTAssertFalse(model.presentation.isShowing(.consent))

        NoVoiceStub.brainInState = #","brain":{"provider":"deepseek"}"#
        await model.refreshState(quiet: true)
        XCTAssertTrue(model.canAsk)
        _ = await model.sendTyped("hello")
        XCTAssertTrue(model.presentation.isShowing(.consent))
    }

    func testAVoiceWithoutItsKeyIsStillAVoice() async throws {
        let model = try makeModel(voice: #""mode":"gemini","status":"closed","setup_needed":true"#)
        defer { model.fleet.set([]) }
        await model.refreshState(quiet: true)

        XCTAssertEqual(model.shownVoiceState, .disconnected)
        XCTAssertEqual(model.statusLine, "Tap the orb to connect")
    }
}

private final class NoVoiceStub: URLProtocol {
    nonisolated(unsafe) static var voice = ""
    nonisolated(unsafe) static var agents = ""
    nonisolated(unsafe) static var version = "v0.2.26"
    nonisolated(unsafe) static var brain = (404, "{}")
    /// The `brain` member of `/api/state`, or nothing.
    nonisolated(unsafe) static var brainInState = ""

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }
    override func stopLoading() {}

    override func startLoading() {
        let isState = request.url?.path == "/api/state"
        let other = request.url?.path == "/api/brain/models" ? Self.brain : (404, "{}")
        let body = isState ? #"{"agents":[\#(Self.agents)],"voice":{\#(Self.voice),"muted":false,"stalled":false,"client_connected":false},"version":"\#(Self.version)"\#(Self.brainInState)}"# : other.1
        let response = HTTPURLResponse(url: request.url!, statusCode: isState ? 200 : other.0, httpVersion: "HTTP/1.1", headerFields: nil)!
        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: Data(body.utf8))
        client?.urlProtocolDidFinishLoading(self)
    }
}
#endif
