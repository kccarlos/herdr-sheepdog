@testable import SheepdogKit
import XCTest

/// What the current computer is told about the banner's push tokens.
@MainActor
final class BannerTokensTests: XCTestCase {
    private var computer: String? = "a"
    private var allowed = true
    /// The computers that are off.
    private var off: Set<String> = []
    private var calls: [String] = []
    private var tokens: BannerTokens!
    private var defaults: UserDefaults!
    private let suite = "sheepdog.tests.banner-tokens"

    override func setUp() async throws {
        defaults = UserDefaults(suiteName: suite)!
        defaults.removePersistentDomain(forName: suite)
        launch()
    }

    override func tearDown() async throws {
        tokens = nil
        defaults.removePersistentDomain(forName: suite)
    }

    private func launch() {
        tokens = BannerTokens(computer: { self.computer }, allowed: { self.allowed }, defaults: defaults, send: { id, call in
            self.calls.append("\(id) \(call)")
            if self.off.contains(id) { throw URLError(.notConnectedToInternet) }
        })
    }

    /// The calls since the last time.
    private func sent() async -> [String] {
        await tokens.telling?.value
        defer { calls = [] }
        return calls
    }

    func testTellsEachThingOnce() async {
        tokens.changed()
        var got = await sent()
        XCTAssertEqual(got, [], "nothing to say before iOS gives a token")
        tokens.startToken = "s"
        tokens.banner = ("t", true)
        tokens.changed()
        got = await sent()
        XCTAssertEqual(got, ["a allowStart(token: \"s\")", "a banner(token: \"t\", waitingOnly: true)"].reversed())
        tokens.banner = ("t", false)
        got = await sent()
        XCTAssertEqual(got, ["a banner(token: \"t\", waitingOnly: false)"], "the voice took it over")
        tokens.banner = nil
        tokens.banner = nil
        got = await sent()
        XCTAssertEqual(got, ["a noBanner"])
    }

    func testTheComputerTheAppLeftForgetsBoth() async {
        tokens.startToken = "s"
        tokens.banner = ("t", true)
        _ = await sent()
        computer = "b"
        tokens.changed()
        let got = await sent()
        XCTAssertEqual(got, ["a noBanner", "b banner(token: \"t\", waitingOnly: true)", "b allowStart(token: \"s\")", "a forbidStart"])
    }

    /// Also after the app was closed in between.
    func testAComputerThatWasOffForgetsLater() async {
        tokens.startToken = "s"
        _ = await sent()
        off = ["a"]
        computer = "b"
        tokens.changed()
        _ = await sent()
        off = []
        launch()
        tokens.changed()
        var got = await sent()
        XCTAssertEqual(got, ["a forbidStart"])
        tokens.changed()
        got = await sent()
        XCTAssertEqual(got, [])
    }

    func testWhatFailedIsSentAgain() async {
        off = ["a"]
        tokens.startToken = "s"
        _ = await sent()
        off = []
        tokens.changed()
        let got = await sent()
        XCTAssertEqual(got, ["a allowStart(token: \"s\")"])
    }

    func testTheSettingOffForbidsStarts() async {
        tokens.startToken = "s"
        _ = await sent()
        allowed = false
        tokens.changed()
        tokens.changed()
        var got = await sent()
        XCTAssertEqual(got, ["a forbidStart"])
        allowed = true
        tokens.changed()
        got = await sent()
        XCTAssertEqual(got, ["a allowStart(token: \"s\")"])
    }

    /// iOS wakes the app only to hand over a token: the request is under a
    /// background task, and a second one does not overtake it.
    func testOneAtATimeUnderABackgroundTask() async {
        final class Background: ActionBackground {
            var held = 0
            func begin(_ name: String) -> () -> Void { held += 1; return { self.held -= 1 } }
        }
        let background = Background(), before = ActionRunner.background
        ActionRunner.background = background
        defer { ActionRunner.background = before }
        let (gate, open) = AsyncStream<Void>.makeStream()
        let (started, startedSignal) = AsyncStream<Void>.makeStream()
        var log: [String] = []
        tokens = BannerTokens(computer: { "a" }, allowed: { true }, defaults: defaults, send: { _, call in
            log.append("\(call)")
            guard call == .banner(token: "t", waitingOnly: true) else { return }
            startedSignal.yield()
            for await _ in gate { break }
            log.append("first done")
        })
        tokens.banner = ("t", true)
        for await _ in started { break }
        tokens.banner = ("t", false)
        await Task.yield()
        XCTAssertEqual(background.held, 2)
        XCTAssertEqual(log.count, 1)
        open.yield()
        await tokens.telling?.value
        XCTAssertEqual(Array(log.dropFirst()), ["first done", "banner(token: \"t\", waitingOnly: false)"])
        XCTAssertEqual(background.held, 0)
    }
}
