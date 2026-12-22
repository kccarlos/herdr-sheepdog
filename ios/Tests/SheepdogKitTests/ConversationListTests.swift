#if os(iOS)
import SwiftUI
import UIKit
import XCTest
@testable import Sheepdog
@testable import SheepdogKit

/// The conversation list hosted in a window, laid out as `PhoneRootView`
/// lays it out: the agent strip above it takes some of its height.
@MainActor
final class ConversationListTests: XCTestCase {
    @Observable
    final class Screen {
        var rows: [TimelineRow] = []
        var strip = false
    }

    private struct Host: View {
        let screen: Screen
        let animated: Bool

        var body: some View {
            VStack(spacing: 0) {
                if screen.strip { Color.clear.frame(height: 50) }
                ConversationView(rows: screen.rows, voiceName: "Sheepdog", ask: { _ in })
                    .frame(maxHeight: .infinity)
            }
            .transaction {
                guard !animated else { return }
                $0.disablesAnimations = true
                $0.animation = nil
            }
        }
    }

    /// Catches a blank conversation after a launch with no cache: the empty
    /// state ("Just talk") was measured as one of the lazy stack's rows, so
    /// the history that replaced it got a list much taller than its rows,
    /// scrolled to an end with nothing drawn there. Whether it happened
    /// depended on the number of rows, hence the range.
    /// Without animations, as under `-sheepdogNoAnimations`, where CI saw it.
    func testTheFirstHistoryShowsItsNewestRow() async throws {
        for count in 2 ... 24 {
            guard try await showsNewestRow(count: count, animated: false) else { return }
        }
    }

    /// The same with animations, and the history there before the screen's
    /// first turn is over. Catches the first rows' scroll being animated: it
    /// left the list short of its end or past it, in about one of three
    /// screens, hence the repeats.
    func testAHistoryInTheScreensFirstTurnShowsItsNewestRow() async throws {
        for _ in 1 ... 12 {
            guard try await showsNewestRow(count: 40, animated: true) else { return }
        }
    }

    private func showsNewestRow(count: Int, animated: Bool) async throws -> Bool {
        let scene = try XCTUnwrap(UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }.first)
        let screen = Screen()
        let window = UIWindow(windowScene: scene)
        window.frame = CGRect(x: 0, y: 0, width: 402, height: 700)
        window.rootViewController = UIHostingController(rootView: Host(screen: screen, animated: animated))
        window.isHidden = false
        defer {
            window.isHidden = true
            window.rootViewController = nil
        }
        window.layoutIfNeeded()
        let list = try XCTUnwrap(findSubview(ofType: UIScrollView.self, in: window))
        if !animated { await pumpPastQueuedWork() }
        // The state and the history answer within one frame.
        screen.strip = true
        if !animated { window.layoutIfNeeded() }
        screen.rows = history(count)
        // Laying out here by hand would hide what the animation does.
        if !animated { await pumpPastQueuedWork { window.layoutIfNeeded() } }
        // A scroll on its way past the end is there for a moment: it has to stay.
        var arrived: Date?
        return await pump("the newest of \(count) rows at the bottom of the list (content \(list.contentSize.height), offset \(list.contentOffset.y))") {
            let end = max(-list.adjustedContentInset.top, list.contentSize.height + list.adjustedContentInset.bottom - list.bounds.height)
            guard let space = spaceBelowTheLastDrawn(in: list), (0 ... 60).contains(space), abs(list.contentOffset.y - end) <= 2 else {
                arrived = nil
                return false
            }
            let since = arrived ?? Date()
            arrived = since
            return !animated || Date().timeIntervalSince(since) > 0.4
        }
    }

    /// From the lowest text or shape on screen to the bottom of the list;
    /// nil when nothing is drawn.
    private func spaceBelowTheLastDrawn(in list: UIScrollView) -> CGFloat? {
        var lowest: CGFloat?
        func walk(_ layer: CALayer) {
            guard !layer.isHidden else { return }
            if layer !== list.layer, layer.contents != nil || layer.backgroundColor != nil {
                let frame = layer.convert(layer.bounds, to: list.layer)
                if frame.width > 20, frame.height > 4, frame.height < list.bounds.height, frame.intersects(list.bounds) {
                    lowest = max(lowest ?? frame.maxY, frame.maxY)
                }
            }
            layer.sublayers?.forEach(walk)
        }
        walk(list.layer)
        return lowest.map { list.bounds.maxY - $0 }
    }

    private func findSubview<T: UIView>(ofType type: T.Type, in view: UIView) -> T? {
        if let match = view as? T { return match }
        for child in view.subviews {
            if let match = findSubview(ofType: type, in: child) { return match }
        }
        return nil
    }

    private func history(_ count: Int) -> [TimelineRow] {
        let start = Date().addingTimeInterval(-600)
        var items = (1 ..< count).map { i -> ConversationItem in
            let id = Int64(i), at = start.addingTimeInterval(Double(i) * 10)
            switch i % 4 {
            case 1: return ConversationItem(id: id, ts: at, kind: .shepherd, text: "what is going on", via: "typed")
            case 2: return ConversationItem(id: id, ts: at, kind: .dog, text: "No agents are running right now. Start one in herdr and I will keep an eye on it for you.")
            case 3: return ConversationItem(id: id, ts: at, kind: .approval, text: "qa asks to run printf.", agent: "qa", pendingID: "p\(i)", answered: false, resolution: .cancelled)
            default: return ConversationItem(id: id, ts: at, kind: .push, text: "qa has gone away; its pane closed.", agent: "qa")
            }
        }
        items.append(ConversationItem(id: Int64(count), ts: start.addingTimeInterval(590), kind: .notice, text: "Sheepdog started."))
        return ConversationTimeline.rows(history: items, live: [])
    }
}
#endif
