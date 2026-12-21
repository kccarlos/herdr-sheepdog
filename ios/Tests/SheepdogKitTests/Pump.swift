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

/// Queues a marker on the main queue and pumps until it has run, so all the
/// main-queue work queued before it (a late `DispatchQueue.main.async`, a
/// main-actor task) has run too. `layout` runs before each check. Use it
/// before an assert that something did not happen, or happened only once.
@MainActor
func pumpPastQueuedWork(
    _ what: @autoclosure () -> String = "the main-queue work queued so far",
    file: StaticString = #filePath,
    line: UInt = #line,
    layout: () -> Void = {}
) async {
    var drained = false
    DispatchQueue.main.async { drained = true }
    await pump(what(), file: file, line: line) {
        layout()
        return drained
    }
}
