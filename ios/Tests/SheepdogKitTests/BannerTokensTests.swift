@testable import SheepdogKit
import XCTest

/// What the current computer is told about the banner's push tokens.
@MainActor
final class BannerTokensTests: XCTestCase {
    private var computer: String? = "a"
    private var allowed = true
    private var failing = false
    private var calls: [String] = []
    private var tokens: BannerTokens!

    override func setUp() async throws {
        tokens = BannerTokens(computer: { self.computer }, allowed: { self.allowed }, send: { id, call in
            self.calls.append("\(id) \(call)")
            if self.failing { throw URLError(.notConnectedToInternet) }
        })
    }

    override func tearDown() async throws { tokens = nil }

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
        XCTAssertEqual(got, ["a allowStart(token: \"s\")", "a banner(token: \"t\", waitingOnly: true)"])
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
        XCTAssertEqual(got, ["a forbidStart", "b allowStart(token: \"s\")", "a noBanner", "b banner(token: \"t\", waitingOnly: true)"])
    }

    func testWhatFailedIsSentAgain() async {
        failing = true
        tokens.startToken = "s"
        _ = await sent()
        failing = false
        tokens.changed()
        let got = await sent()
        XCTAssertEqual(got, ["a allowStart(token: \"s\")"])
    }

    func testTheSettingOffForbidsStarts() async {
        allowed = false
        tokens.startToken = "s"
        tokens.changed()
        var got = await sent()
        XCTAssertEqual(got, ["a forbidStart"], "an earlier run may have allowed it")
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
        tokens = BannerTokens(computer: { "a" }, allowed: { true }, send: { _, call in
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
