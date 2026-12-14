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
        private var times: [Double] = []
        private var open: [ScreenFrameMarks<Int>.Name: Int] = [:]
        private var overlaps = 0
        private var strayEnds = 0

        var log: [String] { lock.withLock { lines } }
        /// The presented time each `.presented` end carried, in order.
        var presentedTimes: [Double] { lock.withLock { times } }
        /// Begins while an interval of the same kind was open, and ends of an interval not open.
        var violations: Int { lock.withLock { overlaps + strayEnds } }
        var openCount: Int { lock.withLock { open.count } }

        func begin(_ name: ScreenFrameMarks<Int>.Name) -> Int {
            lock.withLock {
                next += 1
                if open[name] != nil { overlaps += 1 }
                open[name] = next
                lines.append("begin \(name.rawValue) #\(next)")
                return next
            }
        }

        func end(_ name: ScreenFrameMarks<Int>.Name, _ id: Int, _ outcome: ScreenFrameMarks<Int>.Outcome) {
            lock.withLock {
                if open[name] == id { open[name] = nil } else { strayEnds += 1 }
                switch outcome {
                case let .presented(at: time):
                    times.append(time)
                    lines.append("end \(name.rawValue) #\(id)")
                case .dropped:
                    lines.append("end \(name.rawValue) #\(id) dropped")
                }
            }
        }
    }

    private func make() -> (ScreenFrameMarks<Int>, Recorder) {
        let recorder = Recorder()
        let marks = ScreenFrameMarks<Int>(begin: { recorder.begin($0) }, end: { recorder.end($0, $1, $2) })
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

    func testTheEndCarriesThePresentedTimeNotTheTimeTheHandlerRan() {
        let (marks, recorder) = make()
        marks.submitted(serial: 1)
        marks.inputSent()
        marks.submitted(serial: 2)
        marks.presented(serial: 2, at: 10.25)
        XCTAssertEqual(recorder.presentedTimes, [10.25, 10.25])
    }

    func testResetDropsOpenIntervalsAndALaterPresentEndsNothing() {
        let (marks, recorder) = make()
        marks.submitted(serial: 1)
        marks.inputSent()
        // Drawing suspended (the app leaves the foreground): no present will answer.
        marks.reset()
        marks.presented(serial: 1, at: 10.0)
        marks.presented(serial: 2, at: 10.1)
        XCTAssertEqual(recorder.log, [
            "begin FrameDecodeToPresent #1", "begin TouchToFrame #2",
            "end FrameDecodeToPresent #1 dropped", "end TouchToFrame #2 dropped",
        ])
        XCTAssertEqual(recorder.presentedTimes, [])
    }

    func testAfterAResetTheNextEventsOpenNewIntervals() {
        let (marks, recorder) = make()
        marks.submitted(serial: 1)
        marks.reset()
        marks.inputSent()
        marks.submitted(serial: 2)
        marks.presented(serial: 2, at: 10.0)
        XCTAssertEqual(Array(recorder.log.dropFirst(2)), [
            "begin TouchToFrame #2", "begin FrameDecodeToPresent #3",
            "end FrameDecodeToPresent #3", "end TouchToFrame #2",
        ])
    }

    func testResetWithNothingOpenEndsNothing() {
        let (marks, recorder) = make()
        marks.reset()
        XCTAssertEqual(recorder.log, [])
    }

    func testEventsFromManyThreadsKeepAtMostOneIntervalOfEachKindOpen() {
        // The renderer reports from its frame task and Metal's callback thread,
        // the touch input from the main thread. Run under TSan as well.
        let (marks, recorder) = make()
        DispatchQueue.concurrentPerform(iterations: 20_000) { i in
            switch i % 4 {
            case 0: marks.submitted(serial: UInt64(i))
            case 1: marks.inputSent()
            case 2: marks.presented(serial: UInt64(i), at: Double(i))
            default: if i % 400 == 3 { marks.reset() } else { marks.presented(serial: UInt64(i), at: 0) }
            }
        }
        marks.reset()
        XCTAssertEqual(recorder.violations, 0)
        XCTAssertEqual(recorder.openCount, 0)
        let begins = recorder.log.filter { $0.hasPrefix("begin") }.count
        let ends = recorder.log.filter { $0.hasPrefix("end") }.count
        XCTAssertGreaterThan(begins, 0)
        XCTAssertEqual(begins, ends)
    }
}
