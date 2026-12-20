import XCTest

/// Turns the main run loop and lets main-actor tasks run until `condition`
/// holds, so a hosted SwiftUI view can lay out, run its `onChange` and
/// `task` work and answer a stub. The pass path ends on the state; the
/// timeout only bounds a failure, which is recorded at the caller's line with
/// `what`. Put any layout flush the condition needs inside it.
@MainActor
@discardableResult
func pump(
    _ what: @autoclosure () -> String = "the awaited state",
    timeout: TimeInterval = 5,
    file: StaticString = #filePath,
    line: UInt = #line,
    until condition: () -> Bool
) async -> Bool {
    let deadline = Date().addingTimeInterval(timeout)
    while !condition() {
        if Date() > deadline {
            XCTFail("timed out after \(timeout) s waiting for \(what())", file: file, line: line)
            return false
        }
        RunLoop.main.run(until: Date().addingTimeInterval(0.01))
        try? await Task.sleep(nanoseconds: 10_000_000)
    }
    return true
}
