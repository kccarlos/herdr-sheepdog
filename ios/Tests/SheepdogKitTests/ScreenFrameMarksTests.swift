import Foundation
import XCTest
@testable import SheepdogKit

/// The screen session's measurement intervals (ios/docs/dev/screen-measurement.md):
/// FrameDecodeToPresent runs from a frame leaving the mailbox to its present,
/// TouchToFrame from an input being sent to the first present of a frame that
/// arrived after it. These tests drive ScreenFrameMarks with the renderer's
/// frame events and record what it begins and ends.
final class ScreenFrameMarksTests: XCTestCase {
    private final class Recorder: @unchecked Sendable {
        private let lock = NSLock()
        private var next = 0
        private var lines: [String] = []

        var log: [String] { lock.withLock { lines } }

        func begin(_ name: ScreenFrameMarks<Int>.Name) -> Int {
            lock.withLock {
                next += 1
                lines.append("begin \(name.rawValue) #\(next)")
                return next
            }
        }

        func end(_ name: ScreenFrameMarks<Int>.Name, _ id: Int) {
            lock.withLock { lines.append("end \(name.rawValue) #\(id)") }
        }
    }

    private func make() -> (ScreenFrameMarks<Int>, Recorder) {
        let recorder = Recorder()
        let marks = ScreenFrameMarks<Int>(begin: { recorder.begin($0) }, end: { recorder.end($0, $1) })
        return (marks, recorder)
    }

    func testSignpostNamesStayAsTheMetricsScriptReadsThem() {
        // ios/scripts/screen_metrics.py matches these exact names.
        XCTAssertEqual(ScreenFrameMarks<Int>.Name.frameDecodeToPresent.rawValue, "FrameDecodeToPresent")
        XCTAssertEqual(ScreenFrameMarks<Int>.Name.touchToFrame.rawValue, "TouchToFrame")
    }

    func testAFrameIntervalRunsFromSubmitToItsPresent() {
        let (marks, recorder) = make()
        marks.submitted(serial: 1)
        marks.presented(serial: 1, at: 10.0)
        XCTAssertEqual(recorder.log, ["begin FrameDecodeToPresent #1", "end FrameDecodeToPresent #1"])
    }

    func testAFrameReplacedBeforeItsDrawEndsAtTheNewerFramesPresent() {
        let (marks, recorder) = make()
        marks.submitted(serial: 1)
        marks.submitted(serial: 2)
        marks.presented(serial: 2, at: 10.0)
        // One interval open at a time: frame 1 waited until frame 2 reached the screen.
        XCTAssertEqual(recorder.log, ["begin FrameDecodeToPresent #1", "end FrameDecodeToPresent #1"])
        marks.submitted(serial: 3)
        XCTAssertEqual(recorder.log.last, "begin FrameDecodeToPresent #2")
    }

    func testADrawableThatWasNeverShownEndsNothing() {
        let (marks, recorder) = make()
        marks.submitted(serial: 1)
        marks.inputSent()
        marks.submitted(serial: 2)
        // Metal reports a presented time of 0 for a drawable it dropped.
        marks.presented(serial: 2, at: 0)
        XCTAssertEqual(recorder.log, ["begin FrameDecodeToPresent #1", "begin TouchToFrame #2"])
    }

    func testARedrawOfAnOlderFrameDoesNotEndANewerInterval() {
        let (marks, recorder) = make()
        marks.submitted(serial: 4)
        // A pointer move draws frame 3 again before frame 4 is drawn.
        marks.presented(serial: 3, at: 10.0)
        XCTAssertEqual(recorder.log, ["begin FrameDecodeToPresent #1"])
    }

    func testTouchEndsAtTheFirstPresentOfAFrameThatArrivedAfterTheInput() {
        let (marks, recorder) = make()
        marks.submitted(serial: 5)
        marks.presented(serial: 5, at: 10.0)
        marks.inputSent()
        // The local pointer redraws frame 5 at once: not the Mac's answer.
        marks.presented(serial: 5, at: 10.1)
        marks.submitted(serial: 6)
        marks.presented(serial: 6, at: 10.2)
        XCTAssertEqual(recorder.log, [
            "begin FrameDecodeToPresent #1", "end FrameDecodeToPresent #1",
            "begin TouchToFrame #2",
            "begin FrameDecodeToPresent #3", "end FrameDecodeToPresent #3",
            "end TouchToFrame #2",
        ])
    }

    func testInputWhileATouchIntervalIsOpenIsIgnored() {
        let (marks, recorder) = make()
        marks.inputSent()
        marks.inputSent()
        marks.submitted(serial: 1)
        marks.presented(serial: 1, at: 10.0)
        marks.inputSent()
        XCTAssertEqual(recorder.log.filter { $0.contains("TouchToFrame") }, [
            "begin TouchToFrame #1", "end TouchToFrame #1", "begin TouchToFrame #3",
        ])
    }
}
