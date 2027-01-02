#if os(iOS)
import SwiftUI
import UIKit
import XCTest
@testable import Sheepdog
@testable import SheepdogKit

/// The real card of a change on an iPhone's page: the measured heights decide, which
/// `QuestionPresentationTests` only assumes.
@MainActor
final class FloatingQuestionsTests: XCTestCase {
    @MainActor private final class Seen { var height: CGFloat = 0 }

    private static let area: CGFloat = 726
    private static let head = """
    @@ -12,4 +12,9 @@
    -export async function send(body) {
    -  const res = await fetch(url, { body })
    -  return res.ok
    -}
    +export async function send(body, tries = 3) {
    +  for (let n = 0; n < tries; n++) {
    +    const res = await fetch(url, { body })
    +    if (res.ok) return true
    +    if (res.status < 500) return false
    +    await pause(2 ** (n + 1) * 1000)

    """

    private func file(_ path: String, _ state: PendingEdit.File.State = .shown) -> PendingEdit.File { .init(path: path, state: state, added: 41, deleted: 23) }

    private func question(_ edit: PendingEdit?) -> PendingAction {
        PendingAction(id: "q", paneID: "p", kind: "answer_prompt", question: "Do you want to make this edit to webhook.ts?",
                      options: [PendingOption(index: 1, label: "Yes"),
                                PendingOption(index: 2, label: "Yes, and switch to accept edits (auto-approve file edits and common file commands) for this session"),
                                PendingOption(index: 3, label: "No")],
                      agent: "payments", summary: "payments asks to run npm test in shop", command: edit == nil ? "npm test" : nil, edit: edit)
    }

    /// How high it stands on an iPhone's page once that no longer changes.
    private func height(_ question: PendingAction, size: DynamicTypeSize = .large, width: CGFloat = 402, room: CGFloat? = nil, offered: CGFloat = .infinity) async -> CGFloat {
        let seen = Seen()
        let view = FloatingQuestions(cards: [.init(pending: question)], area: Self.area, room: room, answer: { _, _ in })
            .padding(.horizontal, 12)
            .onGeometryChange(for: CGFloat.self) { $0.size.height } action: { seen.height = $0 }
            .frame(maxHeight: offered)
            .frame(width: width, height: 874, alignment: .bottom)
            .dynamicTypeSize(size)
        let window = UIWindow(frame: CGRect(x: 0, y: 0, width: width, height: 874))
        window.rootViewController = UIHostingController(rootView: view)
        window.makeKeyAndVisible()
        defer {
            window.isHidden = true
            window.rootViewController = nil
        }
        var last: CGFloat = -1
        await pump("it stands") {
            window.layoutIfNeeded()
            defer { last = seen.height }
            return seen.height > 0 && seen.height == last
        }
        return seen.height
    }

    /// Regression: on an iPhone every change but a short one stood behind "Answer".
    func testEveryChangeStandsOnAnIPhoneWithItsAnswers() async {
        let states: [(String, PendingEdit)] = [
            ("long", PendingEdit(state: .shown, hash: "h", added: 41, deleted: 23, files: [file("src/webhook.ts")], head: Self.head)),
            ("files", PendingEdit(state: .partly, hash: "h", added: 69, deleted: 23, files: [file("src/webhook.ts"), file("src/retry.ts"), file(".env", .sensitive)])),
            ("secret", PendingEdit(state: .partly, hash: "h", added: 1, files: [file(".env", .sensitive)])),
            ("unknown", PendingEdit(state: .unknown)),
            ("reading", PendingEdit(state: .reading)),
        ]
        for width in [402.0, 375] {
            for (name, edit) in states {
                let high = await height(question(edit), width: width)
                XCTAssertGreaterThan(high, 300, "\(name) at \(width): only the bar")
                XCTAssertLessThanOrEqual(high, Self.area * 0.8 + 1, "\(name) at \(width): its answers leave the screen")
            }
        }
    }

    /// Regression: at the largest text a card that fits with Yes and No under its question was folded.
    func testAtTheLargestTextYesAndNoStandUnderTheQuestion() async {
        let edit = PendingEdit(state: .shown, hash: "h", added: 41, deleted: 23, files: [file("src/webhook.ts")], head: Self.head)
        for (name, question) in [("a command", question(nil)), ("a change", question(edit))] {
            let high = await height(question, size: .accessibility5, room: 560)
            XCTAssertGreaterThan(high, 400, "\(name): only the bar")
            XCTAssertLessThanOrEqual(high, 560, name)
            let folded = await height(question, size: .accessibility5, room: 300)
            XCTAssertLessThan(folded, 400, "\(name): no room for the question with Yes and No")
        }
    }

    /// Regression: on an iPad's page, with the keyboard up, "Answer" was pressed to a strip with its word cut.
    func testTheBarKeepsItsHeightWhereThePageOffersLess() async {
        let bar = await height(question(nil), size: .accessibility5, room: 100)
        let pressed = await height(question(nil), size: .accessibility5, room: 100, offered: 90)
        XCTAssertGreaterThan(bar, 120)
        XCTAssertEqual(pressed, bar)
    }
}
#endif
