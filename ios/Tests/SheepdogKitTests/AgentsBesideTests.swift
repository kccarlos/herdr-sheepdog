#if os(iOS)
import SheepdogKit
@testable import Sheepdog
import XCTest

/// The agents a window offers in its Split picker and ⋯ ▸ Switch agent
/// (`SessionViewModel.agents(beside:)`, read by AgentPanes and
/// AgentScreenView): a factory worker (by its label) and a coordinator (by
/// its project's `coordinator_pane`, even blocked) are never offered.
/// Not covered: that both menus call `agents(beside:)`. A view that reads
/// `model.flock` again passes this test; the review accepted that gap
/// when the UI test was lowered (#1039).
@MainActor
final class AgentsBesideTests: XCTestCase {
    func testSplitAndSwitchLeaveOutFactoryWorkersAndCoordinators() throws {
        let suite = "AgentsBesideTests.\(UUID().uuidString)"
        let defaults = try XCTUnwrap(UserDefaults(suiteName: suite))
        let cacheDir = FileManager.default.temporaryDirectory.appendingPathComponent(suite, isDirectory: true)
        let store = ComputerStore(defaults: defaults, secrets: InMemorySecretStore())
        let model = SessionViewModel(settings: SettingsStore(defaults: defaults, computers: store), cache: ConversationCache(directory: cacheDir))
        defer {
            model.fleet.set([])
            defaults.removePersistentDomain(forName: suite)
            try? FileManager.default.removeItem(at: cacheDir)
        }
        let work = PairedComputer(daemonID: "work-id", name: "Work Mac", addresses: ["192.0.2.10:7777"], pin: "pw", deviceID: "dw", pairedAt: Date())
        model.settings.computers.save(work, address: "192.0.2.10:7777")
        model.settings.computers.currentID = "work-id"
        model.settings.hasBeenConfigured = true
        model.computersChanged()

        let state = #"""
        {"agents":[
          {"pane_id":"p-pay","alias":"payments","kind":"claude","state":"working","workspace_label":"webapp"},
          {"pane_id":"p-api","alias":"api","kind":"codex","state":"idle","workspace_label":"webapp"},
          {"pane_id":"p-w8","alias":"worker-t8","kind":"codex","state":"working","workspace_label":"notes",
           "labels":{"sheepdog.project":"proj-1","sheepdog.role":"worker"}},
          {"pane_id":"coord-notes-1","alias":"coord-notes","kind":"claude","state":"blocked","workspace_label":"notes"}],
         "factory":[{"id":"proj-1","name":"notes","goal":"A notes page","state":"running","counts":{"working":2},
           "coordinator_pane":"coord-notes-1"}],
         "voice":{"mode":"off","status":"closed","muted":false,"stalled":false,"client_connected":false}}
        """#
        model.fleet.current?.accept(try DaemonClient.decoder.decode(DaemonState.self, from: Data(state.utf8)))

        XCTAssertEqual(model.flock.all.count, 4, "the state reached the model")
        XCTAssertEqual(model.agents(beside: "p-pay").map(\.alias), ["api"], "beside payments: api only")
        XCTAssertEqual(model.agents(beside: "p-api").map(\.alias), ["payments"])
    }
}
#endif
