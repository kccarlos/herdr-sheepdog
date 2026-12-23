import Foundation
import XCTest
@testable import SheepdogKit

/// Runs the task page's shared cases (`ios/Tests/Fixtures/factory-task.json`)
/// through `FactoryTaskDetail`. The herdr-app panel's `model/task.js` runs the
/// same file under `node --test`, so both read a task's steps, run and last
/// decision the same way (dev/design/0018-herdr-app.md, section 7, PR 11). The
/// task's word is the phone's own (dev/design/0022-ios-factory-pages.md section 4).
final class FactoryTaskFixtureTests: XCTestCase {
    private final class BundleToken {}

    private struct Last: Decodable, Equatable {
        var actor: String
        var decision: String
        var why: String?
        var at: String?
    }

    private struct Expect: Decodable {
        var run, brief: String?
        var steps: [[String]]
        var last: Last?
    }

    func testSharedCases() throws {
        let url = try XCTUnwrap(Bundle(for: BundleToken.self).url(forResource: "factory-task", withExtension: "json"),
                                "missing fixture factory-task.json in the test bundle")
        let root = try XCTUnwrap(JSONSerialization.jsonObject(with: Data(contentsOf: url)) as? [String: Any])
        let cases = try XCTUnwrap(root["cases"] as? [[String: Any]])
        XCTAssertFalse(cases.isEmpty)
        for c in cases {
            let name = c["name"] as? String ?? "?"
            let task = try DaemonClient.decoder.decode(FactoryTask.self, from: JSONSerialization.data(withJSONObject: try XCTUnwrap(c["task"])))
            let expect = try JSONDecoder().decode(Expect.self, from: JSONSerialization.data(withJSONObject: try XCTUnwrap(c["expect"])))
            let state = try XCTUnwrap(FactoryProjectState(rawValue: c["state"] as? String ?? ""), name)
            let now = try XCTUnwrap(RFC3339Date.date(from: c["now"] as? String ?? ""), name)
            let head = try DaemonClient.decoder.decode(FactoryProjectHead.self, from: Data(#"{"id":"proj-1","name":"notes","goal":"A notes page","state":"\#(state.rawValue)"}"#.utf8))
            let d = FactoryTaskDetail(task: task, in: head, now: now)
            XCTAssertEqual(d.runLine, expect.run, name)
            XCTAssertEqual(d.brief, expect.brief, name)
            XCTAssertEqual(d.steps.map { [$0.name, $0.stateWord] }, expect.steps, name)
            XCTAssertEqual(d.lastDecision.map { Last(actor: $0.actorLabel, decision: $0.decision, why: $0.why.map { "Why: \($0)" }) }, expect.last.map { Last(actor: $0.actor, decision: $0.decision, why: $0.why) }, name)
            XCTAssertEqual(d.lastDecision?.at, expect.last?.at.flatMap { RFC3339Date.date(from: $0) }, name)
        }
    }
}
