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
    /// scrolled to an end with nothing drawn there. It takes the right
    /// number of rows: at 402x700 pt these were blank. Without animations,
    /// as under `-sheepdogNoAnimations`, where CI saw it.
    func testTheFirstHistoryShowsItsNewestRow() async throws {
        try await showNewestRow([4, 9, 10].map { ([], history($0)) }, animated: false)
    }

    /// The same with animations, and the history there before the screen's
    /// first turn is over. Catches the first rows' scroll being animated: it
    /// left some of the lists short of their end or past it, hence several.
    func testAHistoryInTheScreensFirstTurnShowsItsNewestRow() async throws {
        try await showNewestRow(Array(repeating: ([], history(40)), count: 12), animated: true)
    }

    /// Hosts a 402x700 pt screen for each pair, all at once, and gives it the
    /// first rows and then the second: in its first turn when animated, else
    /// once it is drawn.
    private func showNewestRow(_ screens: [([TimelineRow], [TimelineRow])], animated: Bool) async throws {
        let scene = try XCTUnwrap(UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }.first)
        let hosts = try screens.map { before, after in
            let screen = Screen()
            screen.rows = before
            let window = UIWindow(windowScene: scene)
            window.frame = CGRect(x: 0, y: 0, width: 402, height: 700)
            window.rootViewController = UIHostingController(rootView: Host(screen: screen, animated: animated))
            window.isHidden = false
            window.layoutIfNeeded()
            return try (window: window, screen: screen, after: after, list: XCTUnwrap(findSubview(ofType: UIScrollView.self, in: window)))
        }
        defer {
            for host in hosts {
                host.window.isHidden = true
                host.window.rootViewController = nil
            }
        }
        if !animated { await pumpPastQueuedWork() }
        for host in hosts {
            // The state and the history answer within one frame.
            host.screen.strip = true
            if !animated { host.window.layoutIfNeeded() }
            host.screen.rows = host.after
        }
        // Laying out here by hand would hide what the animation does.
        if !animated { await pumpPastQueuedWork { hosts.forEach { $0.window.layoutIfNeeded() } } }
        // A scroll on its way past the end is in the right place for a
        // moment: the lists have to be there and stand still.
        var places: [CGFloat] = [], wrong: [String] = [], still = 0
        await pump("the newest row at the bottom of every list; wrong: \(wrong.count) of \(hosts.count) (\(wrong.first ?? ""))") {
            let now = hosts.flatMap { [$0.list.contentOffset.y, $0.list.contentSize.height] }
            wrong = hosts.filter { !showsItsEnd($0.list) }
                .map { "\($0.after.count) rows, content \($0.list.contentSize.height), offset \($0.list.contentOffset.y)" }
            still = wrong.isEmpty && now == places ? still + 1 : 0
            places = now
            return still == 5
        }
    }

    private func showsItsEnd(_ list: UIScrollView) -> Bool {
        let end = max(-list.adjustedContentInset.top, list.contentSize.height + list.adjustedContentInset.bottom - list.bounds.height)
        guard let space = spaceBelowTheLastDrawn(in: list) else { return false }
        return (0 ... 60).contains(space) && abs(list.contentOffset.y - end) <= 2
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
