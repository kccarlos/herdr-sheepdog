@testable import SheepdogKit
import XCTest

/// What the current computer is told about the banner's push tokens.
@MainActor
final class BannerTokensTests: XCTestCase {
    private var computer: String? = "a"
    private var device = "phone-1"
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
        tokens = BannerTokens(computer: { self.computer }, device: { _ in self.device }, allowed: { self.allowed }, defaults: defaults, send: { id, call in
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
        tokens.banner = ("t", true)
        _ = await sent()
        off = []
        tokens.changed()
        let got = await sent()
        XCTAssertEqual(got, ["a banner(token: \"t\", waitingOnly: true)", "a allowStart(token: \"s\")"])
    }

    /// No answer does not mean that the computer did not take the call.
    func testALostAnswerCountsNeitherWay() async {
        off = ["a", "b"]
        tokens.startToken = "s"
        _ = await sent()
        computer = "b"
        tokens.changed()
        var got = await sent()
        XCTAssertEqual(got, ["b allowStart(token: \"s\")", "a forbidStart"], "a may have the token")

        off = []
        computer = "a"
        tokens.changed()
        _ = await sent()
        off = ["a", "b"]
        computer = "b"
        tokens.changed()
        _ = await sent()
        off = []
        computer = "a"
        tokens.changed()
        got = await sent()
        XCTAssertEqual(got, ["a allowStart(token: \"s\")", "b forbidStart"], "a may have forgotten the token")
    }

    func testPairedAgainTheComputerGetsBothAgain() async {
        tokens.startToken = "s"
        tokens.banner = ("t", true)
        _ = await sent()
        device = "phone-2"
        tokens.changed()
        let got = await sent()
        XCTAssertEqual(got, ["a banner(token: \"t\", waitingOnly: true)", "a allowStart(token: \"s\")"])
    }

    /// Each computer that is off takes seconds to fail.
    func testANewTokenDoesNotWaitForAllThatAreOff() async {
        defaults.set(["x", "y", "z"], forKey: "push.bannerHolders")
        var log: [String] = []
        tokens = BannerTokens(computer: { "a" }, allowed: { true }, defaults: defaults, send: { id, call in
            log.append("\(id) \(call)")
            guard call == .forbidStart else { return }
            if self.tokens.banner == nil { self.tokens.banner = ("t", true) }
            throw URLError(.timedOut)
        })
        tokens.changed()
        await tokens.telling?.value // the first round, which starts the second
        await tokens.telling?.value
        XCTAssertEqual(log.firstIndex(of: "a banner(token: \"t\", waitingOnly: true)"), 1, "\(log)")
        XCTAssertEqual(log.count, 5, "then all three")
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
