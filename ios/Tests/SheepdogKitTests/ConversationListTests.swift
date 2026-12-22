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
    func testTheFirstHistoryShowsItsNewestRow() async throws {
        for count in 2 ... 24 {
            guard try await showsNewestRow(count: count, animated: false, afterLayout: true) else { return }
        }
    }

    /// The same with animations on and the history there as the screen
    /// appears: the list scrolled past its end.
    func testAHistoryThatArrivesAsTheScreenAppearsShowsItsNewestRow() async throws {
        for count in [9, 18, 40] {
            guard try await showsNewestRow(count: count, animated: true, afterLayout: false) else { return }
        }
    }

    private func showsNewestRow(count: Int, animated: Bool, afterLayout: Bool) async throws -> Bool {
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
        if afterLayout { await pumpPastQueuedWork() }
        // The state and the history answer within one frame.
        screen.strip = true
        if afterLayout { window.layoutIfNeeded() }
        screen.rows = history(count)
        await pumpPastQueuedWork { window.layoutIfNeeded() }
        return await pump("the newest of \(count) rows at the bottom of the list (content \(list.contentSize.height), offset \(list.contentOffset.y))") {
            guard let space = spaceBelowTheLastDrawn(in: list) else { return false }
            return (0 ... 60).contains(space)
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
