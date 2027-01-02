import XCTest

/// Multi-finger touch paths for the measurement scene (ScreenSceneUITests).
/// XCUITest has no public two-finger drag, so this goes through XCTest's own
/// event synthesizer (XCPointerEventPath, XCSynthesizedEventRecord) by name.
/// Test-only; it never ships in the app.
enum SynthesizedTouches {
    /// One finger's path: (offset in seconds, point in screen points); the
    /// finger goes down at the first point and lifts after the last.
    typealias Path = [(TimeInterval, CGPoint)]

    /// Plays the paths together and waits until they have been delivered.
    static func play(_ paths: [Path], name: String = "scene") throws {
        let touches = try begin(paths, name: name)
        let longest = paths.compactMap { $0.last?.0 }.max() ?? 0
        XCTAssertEqual(XCTWaiter().wait(for: [touches.done], timeout: longest + 30), .completed)
        if let failure = touches.failure { throw failure }
    }

    /// Touches on their way.
    final class Touches {
        let done = XCTestExpectation(description: "touches delivered")
        fileprivate(set) var failure: NSError?
    }

    /// Plays the paths and comes back at once, to look at the screen while the fingers are on it.
    static func begin(_ paths: [Path], name: String = "scene") throws -> Touches {
        guard let pathClass = NSClassFromString("XCPointerEventPath") as? NSObject.Type,
              let recordClass = NSClassFromString("XCSynthesizedEventRecord") as? NSObject.Type else {
            throw XCTSkip("XCTest has no XCPointerEventPath here")
        }
        typealias InitPath = @convention(c) (AnyObject, Selector, CGPoint, Double) -> AnyObject
        typealias Move = @convention(c) (AnyObject, Selector, CGPoint, Double) -> Void
        typealias Lift = @convention(c) (AnyObject, Selector, Double) -> Void
        typealias InitRecord = @convention(c) (AnyObject, Selector, NSString, Int64) -> AnyObject
        typealias Add = @convention(c) (AnyObject, Selector, AnyObject) -> Void
        typealias Synthesize = @convention(c) (AnyObject, Selector, AnyObject, @escaping @convention(block) (Bool, NSError?) -> Void) -> Void

        func imp<T>(_ cls: AnyClass, _ sel: Selector, _: T.Type) -> T {
            unsafeBitCast(class_getMethodImplementation(cls, sel), to: T.self)
        }
        let initRecordSel = NSSelectorFromString("initWithName:interfaceOrientation:")
        let record = imp(recordClass, initRecordSel, InitRecord.self)(
            recordClass.perform(NSSelectorFromString("alloc")).takeUnretainedValue(), initRecordSel, name as NSString,
            Int64(XCUIDevice.shared.orientation.rawValue))
        for path in paths {
            guard let (start, first) = path.first, let end = path.last?.0 else { continue }
            let initSel = NSSelectorFromString("initForTouchAtPoint:offset:")
            let event = imp(pathClass, initSel, InitPath.self)(
                pathClass.perform(NSSelectorFromString("alloc")).takeUnretainedValue(), initSel, first, start)
            let moveSel = NSSelectorFromString("moveToPoint:atOffset:")
            for (offset, point) in path.dropFirst() { imp(pathClass, moveSel, Move.self)(event, moveSel, point, offset) }
            let liftSel = NSSelectorFromString("liftUpAtOffset:")
            imp(pathClass, liftSel, Lift.self)(event, liftSel, end + 0.01)
            let addSel = NSSelectorFromString("addPointerEventPath:")
            imp(recordClass, addSel, Add.self)(record, addSel, event)
        }
        guard let synthesizer = XCUIDevice.shared.perform(NSSelectorFromString("eventSynthesizer"))?.takeUnretainedValue() else {
            throw XCTSkip("XCUIDevice has no eventSynthesizer here")
        }
        let touches = Touches()
        let synthesizeSel = NSSelectorFromString("synthesizeEvent:completion:")
        imp(type(of: synthesizer) as! AnyClass, synthesizeSel, Synthesize.self)(synthesizer, synthesizeSel, record) { _, error in
            touches.failure = error
            touches.done.fulfill()
        }
        return touches
    }

    /// A straight line from `from` to `to` over `seconds`, sampled at 60 Hz,
    /// starting at `offset` (after `hold` seconds still, for a long press).
    static func line(from: CGPoint, to: CGPoint, seconds: TimeInterval, offset: TimeInterval = 0, hold: TimeInterval = 0) -> Path {
        var path: Path = [(offset, from)]
        if hold > 0 { path.append((offset + hold, from)) }
        let steps = max(1, Int(seconds * 60))
        for i in 1...steps {
            let f = Double(i) / Double(steps)
            path.append((offset + hold + seconds * f, CGPoint(x: from.x + (to.x - from.x) * f, y: from.y + (to.y - from.y) * f)))
        }
        return path
    }
}
