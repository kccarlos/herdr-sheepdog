#if os(iOS)
import SwiftUI
import UIKit
import XCTest
@testable import Sheepdog
@testable import SheepdogKit

/// What the chat's rows show on the screen. The accessibility tree and the cells' heights are right
/// also where nothing is drawn, so this looks at the picture.
@MainActor
final class AgentChatListDrawTests: XCTestCase {
    private struct Page: View {
        let chat: AgentChatController
        var body: some View { AgentChatList(rows: chat.rows, chat: chat, agent: "payments") { _ in } }
    }

    private func outbox(_ state: OutboxMessage.State) -> AgentOutbox {
        let now = Date()
        return AgentOutbox([OutboxMessage(id: "a", text: "Also log every try.", written: now, state: state),
                            OutboxMessage(id: "b", text: "And run the tests.", written: now)],
                           situation: .init(link: .online), computer: "Work Mac", now: now)
    }

    /// Regression: after no reply, "This may have arrived", Send again, Edit and Delete left a blank hole
    /// until the chat changed once more; VoiceOver had them.
    func testWhatComesIntoARowIsDrawn() async throws {
        for next in [OutboxMessage.State.unsure, .refused(why: "The agent is gone", status: 500)] {
            let chat = AgentChatController()
            chat.outbox = outbox(.going)
            let window = UIWindow(frame: CGRect(x: 0, y: 0, width: 402, height: 874))
            window.windowScene = UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }.first
            window.rootViewController = UIHostingController(rootView: Page(chat: chat))
            window.makeKeyAndVisible()
            defer {
                window.isHidden = true
                window.rootViewController = nil
            }
            await pump("the first picture") { (rows(in: window).first.map { ink(in: window, $0) } ?? 0) > 50 }
            let before = rows(in: window)
            chat.outbox = outbox(next)
            await pump("the new heights") { zip(rows(in: window), before).contains { $0.height > $1.height + 40 } }
            await pumpPastQueuedWork()
            for (index, row) in rows(in: window).enumerated() {
                // Edit and Delete are the last line of both rows.
                XCTAssertGreaterThan(ink(in: window, CGRect(x: 0, y: row.maxY - 40, width: 402, height: 36)), 50, "\(next): row \(index) ends in a hole")
            }
        }
    }

    private func rows(in window: UIWindow) -> [CGRect] {
        (window.rootViewController?.view.firstList?.visibleCells ?? []).map { $0.convert($0.bounds, to: window) }.sorted { $0.minY < $1.minY }
    }

    /// How many points of a part of the window are not in the colour of its left edge.
    private func ink(in window: UIWindow, _ part: CGRect) -> Int {
        let format = UIGraphicsImageRendererFormat()
        format.scale = 1
        let image = UIGraphicsImageRenderer(bounds: part, format: format).image { _ in window.drawHierarchy(in: window.bounds, afterScreenUpdates: false) }
        guard let picture = image.cgImage else { return 0 }
        let width = picture.width, height = picture.height
        var bytes = [UInt8](repeating: 0, count: width * height * 4)
        guard let context = CGContext(data: &bytes, width: width, height: height, bitsPerComponent: 8, bytesPerRow: width * 4,
                                      space: CGColorSpaceCreateDeviceRGB(), bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue) else { return 0 }
        context.draw(picture, in: CGRect(x: 0, y: 0, width: width, height: height))
        var found = 0
        for y in 0 ..< height {
            let edge = (y * width + 2) * 4
            for x in 0 ..< width where (0 ..< 3).reduce(0, { $0 + abs(Int(bytes[(y * width + x) * 4 + $1]) - Int(bytes[edge + $1])) }) > 90 { found += 1 }
        }
        return found
    }
}

private extension UIView {
    var firstList: UICollectionView? { (self as? UICollectionView) ?? subviews.lazy.compactMap(\.firstList).first }
}
#endif
