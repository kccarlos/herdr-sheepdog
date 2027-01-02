import XCTest
@testable import SheepdogKit

/// The daemon's samples of a project (`internal/projects/testdata`), which its Go tests keep equal to
/// its types: what the app reads here is what it gets.
enum ProjectSamples {
    private final class BundleToken {}

    static func data(_ name: String) throws -> Data {
        let url = try XCTUnwrap(Bundle(for: BundleToken.self).url(forResource: name, withExtension: "json", subdirectory: "testdata"),
                                "missing sample \(name).json in the test bundle")
        return try Data(contentsOf: url)
    }

    static func head(_ name: String = "head") throws -> ProjectHead {
        try DaemonClient.decoder.decode(ProjectHead.self, from: data(name))
    }

    static func detail(_ name: String = "view") throws -> ProjectDetail {
        try DaemonClient.decoder.decode(ProjectDetail.self, from: data(name))
    }

    /// The whole chat of the sample, over both leads, asked for as the app does.
    static func chat() throws -> AgentChatLog {
        struct Case: Decodable {
            struct Query: Decodable { var rev: String?; var before: Int64? }
            var query: Query
            var answer: AgentChatPage
        }
        let cases = try DaemonClient.decoder.decode([Case].self, from: data("chat"))
        var log = AgentChatLog()
        log.apply(try XCTUnwrap(cases.first { $0.query.rev == nil }).answer, to: .newest)
        while let ask = log.olderAsk {
            guard case let .older(rev, before) = ask else { break }
            log.apply(try XCTUnwrap(cases.first { $0.query.rev == rev && $0.query.before == before }, "no sample for \(ask)").answer, to: ask)
        }
        return log
    }

    /// A chat that the app has read.
    static func log(_ page: AgentChatPage) -> AgentChatLog {
        var log = AgentChatLog()
        log.apply(page, to: .newest)
        return log
    }
}
