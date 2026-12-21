// "// accepted" marks a wait the lint lets through, "// reported" one it reports.
final class PollTests: XCTestCase {
    private func waitUntil(timeout: TimeInterval = 3, _ condition: () -> Bool) async throws {
        let deadline = Date().addingTimeInterval(timeout)
        while !condition() {
            if Date() > deadline { throw URLError(.timedOut) }
            try await Task.sleep(nanoseconds: 20_000_000) // accepted
        }
    }

    func testPolls() async throws {
        while !element.isTappable, Date() < deadline { usleep(150_000) } // accepted
        repeat {
            if hittable() { return }
            usleep(200_000) // accepted
        } while Date() < deadline
        for _ in 0 ..< 500 where !done() { try await Task.sleep(for: .milliseconds(10)) } // accepted
        for _ in 0 ..< 25 {
            if condition() { return }
            try? await Task.sleep(nanoseconds: 10_000_000) // accepted
        }
        while !found {
            if Date() > deadline {
                XCTFail("timed out")
                return
            }
            RunLoop.main.run(until: Date().addingTimeInterval(0.01)) // accepted
            try await Task.sleep(nanoseconds: 10_000_000) // accepted
        }
    }

    func testNotPolls() async throws {
        sleep(1) // reported
        while clock.sleeping == 0 { await Task.yield() } // reported
        for _ in 0 ..< 4 {
            sleep(1) // reported
            tap()
            if gone { return }
        }
        // A window that asserts nothing appears; the assertion is no way out.
        while Date() < deadline {
            XCTAssertFalse(sheet.exists)
            usleep(200_000) // reported
        }
        // A fixed count that never looks at a state.
        for i in 0 ..< 10 {
            XCTAssertTrue(confirm.exists, "still up after \(i * 200) ms")
            usleep(200_000) // reported
        }
        while Date() < deadline, answered < 2 {
            if let button = buttons.first(where: { $0.exists }) {
                button.tap()
                Thread.sleep(forTimeInterval: 1) // reported
            } else {
                Thread.sleep(forTimeInterval: 0.5) // accepted
            }
        }
        while !condition() {
            if Date() > deadline { return }
            Task { try await Task.sleep(nanoseconds: 1) } // reported
        }
        while !condition() {
            if Date() > deadline { return }
            Task {
                try await Task.sleep(nanoseconds: 1) // reported
            }
        }
    }
}
