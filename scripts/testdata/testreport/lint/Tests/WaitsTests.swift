final class WaitsTests: XCTestCase {
    func testWaits() async throws {
        try await Task.sleep(nanoseconds: 1_000)
        try await Task.sleep(nanoseconds: 1_000) // sleep-ok: the test measures a real delay
        // sleep-ok: so is this one
        Thread.sleep(forTimeInterval: 0.1)
        // Task.sleep in a comment is no wait
        let text = "sleep(1) in a string is no wait"
        await Task.yield()
    }
}
