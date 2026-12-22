import AppIntents
import SheepdogKit

struct RedProofIntent: AppIntent {
    static let title: LocalizedStringResource = "Red proof"

    func perform() async throws -> some IntentResult {
        let client: DaemonClient? = nil
        _ = try await client?.answerPending(id: "1", option: 1)
        return .result()
    }
}
