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
        UserDefaults().removePersistentDomain(forName: suite)
        directory = FileManager.default.temporaryDirectory.appendingPathComponent("NoVoiceTests-\(UUID().uuidString)", isDirectory: true)
    }

    override func tearDown() {
        UserDefaults().removePersistentDomain(forName: suite)
        try? FileManager.default.removeItem(at: directory)
    }

    /// An app on one computer whose `/api/state` says `voice`.
    private func makeModel(voice: String) throws -> SessionViewModel {
        NoVoiceStub.voice = voice
        let defaults = try XCTUnwrap(UserDefaults(suiteName: suite))
        let store = SettingsStore(defaults: defaults, computers: ComputerStore(defaults: defaults, secrets: MemorySecretStore()))
        store.address = "127.0.0.1:9"
        store.hasBeenConfigured = true
        let model = SessionViewModel(settings: store, cache: ConversationCache(directory: directory))
        let endpoint = try XCTUnwrap(store.endpoint)
        let connection = ComputerConnection(computerID: "c", address: endpoint.display) { _ in
            let config = URLSessionConfiguration.ephemeral
            config.protocolClasses = [NoVoiceStub.self]
            return DaemonClient(endpoint: endpoint, session: URLSession(configuration: config))
        }
        model.fleet.set([ComputerModel(id: "c", name: "Mac", addresses: [endpoint.display], certExpires: nil,
                                       connection: connection, scheduler: ManualLinkClock(), demand: LinkDemand(isCurrent: false))])
        model.fleet.makeCurrent("c")
        model.attachCurrent()
        return model
    }

    func testNoVoiceOffersNoTalking() async throws {
        let model = try makeModel(voice: #""mode":"off","status":"closed""#)
        defer { model.fleet.set([]) }
        await model.refreshState(quiet: true)

        XCTAssertEqual(model.shownVoiceState, .voiceOff)
        XCTAssertEqual(VoiceBarModel(state: model.shownVoiceState).orbAction, .none)
        XCTAssertEqual(model.statusLine, "No voice · answer by tapping")

        model.handle(route: .talk) // Siri, the Action Button, Control Center
        XCTAssertFalse(model.voice.wantsConnection)
        XCTAssertEqual(model.notices.banner?.message, "Voice is off on your computer.")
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

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }
    override func stopLoading() {}

    override func startLoading() {
        let isState = request.url?.path == "/api/state"
        let body = isState ? #"{"agents":[],"voice":{\#(Self.voice),"muted":false,"stalled":false,"client_connected":false}}"# : "{}"
        let response = HTTPURLResponse(url: request.url!, statusCode: isState ? 200 : 404, httpVersion: "HTTP/1.1", headerFields: nil)!
        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: Data(body.utf8))
        client?.urlProtocolDidFinishLoading(self)
    }
}
#endif
