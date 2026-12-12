import Foundation
import XCTest
@testable import SheepdogKit

/// Runs the task page's shared cases (`ios/Tests/Fixtures/factory-task.json`)
/// through `FactoryTaskDetail`. The herdr-app panel's `model/task.js` runs the
/// same file under `node --test`, so the phone and the panel word a task the
/// same way (docs/dev/design/herdr-app.md, section 7, PR 11).
final class FactoryTaskFixtureTests: XCTestCase {
    private final class BundleToken {}

    private struct Last: Decodable, Equatable {
        var actor: String
        var decision: String
        var why: String?
        var at: String?
    }

    private struct Expect: Decodable {
        var stage: String
        var after, rounds, run, brief: String?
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
            let d = FactoryTaskDetail(task: task, projectName: "notes", projectState: state, now: now)
            XCTAssertEqual(d.stageLabel, expect.stage, name)
            XCTAssertEqual(d.afterLine, expect.after, name)
            XCTAssertEqual(d.roundsLine, expect.rounds, name)
            XCTAssertEqual(d.runLine, expect.run, name)
            XCTAssertEqual(d.brief, expect.brief, name)
            XCTAssertEqual(d.steps.map { [$0.name, $0.stateWord] }, expect.steps, name)
            XCTAssertEqual(d.lastDecision.map { Last(actor: $0.actorLabel, decision: $0.decision, why: $0.whyLine) }, expect.last.map { Last(actor: $0.actor, decision: $0.decision, why: $0.why) }, name)
            XCTAssertEqual(d.lastDecision?.at, expect.last?.at.flatMap { RFC3339Date.date(from: $0) }, name)
        }
    }
}
