import Foundation
import XCTest
@testable import SheepdogKit

/// Pure `SheepdogKit` unit tests for app-factory PR 13 (`dev/design/0015-app-factory.md`
/// §3.1, §4, D12, §10 row 13; `FactoryIPad*`, `FactoryWebGraph*`; `slice14-wording.md`).
final class FactoryIPadGraphTests: XCTestCase {
    private func decodeGraph(_ json: String) throws -> FactoryGraphView {
        try DaemonClient.decoder.decode(FactoryGraphView.self, from: Data(json.utf8))
    }

    private func decodeHeads(_ json: String) throws -> [FactoryProjectHead] {
        try DaemonClient.decoder.decode([FactoryProjectHead].self, from: Data(json.utf8))
    }

    /// Board layout stacks in compact, at accessibility text sizes, and in narrow regular-width
    /// Stage Manager / Split View windows instead of crushing the graph beside a fixed 340 pt list;
    /// when side by side, list width scales down in narrower regular widths so 3 board-sized layers
    /// fit without clipping.
    func testBoardLayoutThresholdAndAdaptiveListWidth() {
        let compact = FactoryBoardLayout(
            isRegular: false, isAccessibilitySize: false, availableWidth: 900
        )
        XCTAssertFalse(compact.sideBySide)
        XCTAssertNil(compact.listWidth)

        let ax5 = FactoryBoardLayout(
            isRegular: true, isAccessibilitySize: true, availableWidth: 900
        )
        XCTAssertFalse(ax5.sideBySide)
        XCTAssertNil(ax5.listWidth)

        for narrow: CGFloat in [0, 360, 520, 679] {
            let layout = FactoryBoardLayout(
                isRegular: true, isAccessibilitySize: false, availableWidth: narrow
            )
            XCTAssertFalse(layout.sideBySide, "width \(narrow) must stack vertically")
            XCTAssertNil(layout.listWidth, "width \(narrow)")
        }

        let minRegular = FactoryBoardLayout(
            isRegular: true, isAccessibilitySize: false, availableWidth: 680
        )
        XCTAssertTrue(minRegular.sideBySide)
        XCTAssertEqual(minRegular.listWidth, 280)
        XCTAssertGreaterThanOrEqual(680 - 32 - 16 - (minRegular.listWidth ?? 0), 350)

        let narrowSidebarLandscape = FactoryBoardLayout(
            isRegular: true, isAccessibilitySize: false, availableWidth: 790
        )
        XCTAssertTrue(narrowSidebarLandscape.sideBySide)
        let threeLayerBoardWidth: CGFloat = 3 * 118 + 2 * 20 + 2 * 12
        XCTAssertGreaterThanOrEqual(
            790 - 32 - 16 - (narrowSidebarLandscape.listWidth ?? 0), threeLayerBoardWidth,
            "3 board-sized layers (418 pt) fit unclipped beside the list at 790 pt detail width"
        )

        let wideLandscape = FactoryBoardLayout(
            isRegular: true, isAccessibilitySize: false, availableWidth: 860
        )
        XCTAssertTrue(wideLandscape.sideBySide)
        XCTAssertEqual(wideLandscape.listWidth, 340)
        XCTAssertGreaterThanOrEqual(860 - 32 - 16 - (wideLandscape.listWidth ?? 0), threeLayerBoardWidth)
    }

    /// iPad sidebar model: running & stopped projects in head order, finished counts in
    /// `factorySectionDetail`, filtered worker/coordinator panes, and offline rule.
    func testSidebarSectionsFactoryProjectsFilteringMetaAndOfflineRule() throws {
        let heads = try decodeHeads(#"""
        [{"id":"proj-1","name":"notes","goal":"A notes page with search","state":"running","counts":{"working":3,"owner_answer":1,"done":9},"folder":"~/code/notes","coordinator_pane":"coord-notes-1"},
         {"id":"proj-2","name":"photos","goal":"Faster thumbnails","state":"stopped","counts":{"done":2,"queued":4},"folder":"~/code/photos"},
         {"id":"proj-3","name":"recipes","goal":"Import recipes","state":"finished","counts":{"done":8},"folder":"~/code/recipes"},
         {"id":"proj-4","name":"docs","goal":"Docs site","state":"running","counts":{"working":1},"folder":"~/code/docs","coordinator_pane":"coord-docs-1"}]
        """#)
        let ask = PendingAction(id: "fask-1", paneID: "factory:proj-1", kind: "answer_prompt", question: "Delete table?",
                                options: [PendingOption(index: 1, label: "Keep it")], agent: "notes",
                                factory: FactoryAskMeta(project: "proj-1", task: "T10", kind: "delete"))
        let agents = [
            Agent(paneID: "p-pay", alias: "payments", workspaceLabel: "webapp", state: .working),
            Agent(paneID: "p-w8", alias: "worker-t8", workspaceLabel: "notes", state: .working, labels: ["sheepdog.project": "proj-1", "sheepdog.role": "worker"]),
            Agent(paneID: "coord-docs-1", alias: "docs-coord", workspaceLabel: "docs", state: .blocked),
        ]

        let comp = SidebarSections.Computer.computer(id: "work", name: "Work Mac", agents: agents, factoryHeads: heads, questions: [ask])
        XCTAssertTrue(comp.hasContent)
        XCTAssertEqual(comp.factoryProjects.map(\.id), ["proj-1", "proj-2", "proj-4"])
        XCTAssertEqual(comp.finishedFactoryCount, 1)
        XCTAssertEqual(comp.factorySectionDetail, "· 3, and 1 done")
        XCTAssertEqual(comp.spaces.flatMap(\.agents).map(\.alias), ["payments"])
        XCTAssertEqual(comp.factoryProjects[0].sidebarMeta, "1 waiting")
        XCTAssertTrue(comp.factoryProjects[0].isSidebarWaiting)
        XCTAssertEqual(comp.factoryProjects[0].sidebarAccessibilityLabel, "notes, factory project, running, 1 waiting on you")
        XCTAssertEqual(comp.factoryProjects[1].sidebarMeta, "stopped")
        XCTAssertFalse(comp.factoryProjects[1].isSidebarWaiting)
        XCTAssertEqual(comp.factoryProjects[1].sidebarAccessibilityLabel, "photos, factory project, stopped")
        XCTAssertEqual(comp.factoryProjects[2].sidebarMeta, "1 waiting")
        XCTAssertTrue(comp.factoryProjects[2].isSidebarWaiting)
        XCTAssertEqual(comp.factoryProjects[2].sidebarAccessibilityLabel, "docs, factory project, running, 1 waiting on you")

        let plain = SidebarSections.Computer.computer(id: "w", name: "W", agents: [], factoryHeads: try decodeHeads(#"[{"id":"p","name":"api","goal":"API","state":"running","counts":{"working":2}}]"#))
        XCTAssertEqual(plain.factorySectionDetail, "· 1")
        XCTAssertEqual(plain.factoryProjects[0].sidebarMeta, "running")
        XCTAssertFalse(plain.factoryProjects[0].isSidebarWaiting)
        XCTAssertEqual(plain.factoryProjects[0].sidebarAccessibilityLabel, "api, factory project, running")

        let doneOnly = SidebarSections.Computer.computer(id: "w", name: "W", agents: [], factoryHeads: [heads[2]])
        XCTAssertTrue(doneOnly.hasContent && doneOnly.factoryProjects.isEmpty)
        XCTAssertEqual(doneOnly.factorySectionDetail, "· 1 done")

        let emptyComp = SidebarSections.Computer.computer(id: "w", name: "W", agents: [])
        XCTAssertTrue(!emptyComp.hasContent && emptyComp.factorySectionDetail == nil)

        let snapshots = [
            ComputerSnapshot(id: "work", name: "Work Mac", isCurrent: true, reachability: .online, agents: agents, questions: [ask], factoryHeads: [heads[0], heads[3]]),
            ComputerSnapshot(id: "home", name: "Home Mac", isCurrent: false, reachability: .online, agents: [], questions: [], factoryHeads: [heads[1]]),
            ComputerSnapshot(id: "off", name: "Lab Mac", isCurrent: false, reachability: .offline(since: nil), agents: [], questions: [], factoryHeads: [heads[0]]),
        ]
        let multi = SidebarSections(snapshots: snapshots, currentID: "work", currentName: "Work Mac", currentAgents: agents)
        XCTAssertEqual(multi.computers.map(\.id), ["work", "home", "off"])
        XCTAssertEqual(multi.computers[0].factoryProjects.map(\.id), ["proj-1", "proj-4"])
        XCTAssertEqual(multi.computers[1].factoryProjects.map(\.id), ["proj-2"])
        XCTAssertTrue(multi.computers[2].factoryProjects.isEmpty)
        XCTAssertEqual(multi.agents.map(\.alias), ["payments"])
    }

    /// Multi-computer summary line: filters factory worker/coordinator panes out of ordinary
    /// agent counts, counts factory projects instead of saying "No agents", counts open factory
    /// asks and stuck coordinators without counting stuck workers, and never leaks counts offline.
    func testComputerSnapshotSummaryCountsFactoryProjectsAndFiltersFactoryPanes() throws {
        var utc = Calendar(identifier: .gregorian)
        utc.timeZone = TimeZone(identifier: "UTC")!
        let now = ISO8601DateFormatter().date(from: "2026-10-23T12:00:00Z")!
        let since = ISO8601DateFormatter().date(from: "2026-10-23T09:12:00Z")!

        let heads = try decodeHeads(#"""
        [{"id":"proj-1","name":"notes","goal":"A notes page with search","state":"running",
          "counts":{"working":2,"owner_answer":1,"done":4},"folder":"~/code/notes",
          "coordinator_pane":"coord-notes-1"},
         {"id":"proj-2","name":"photos","goal":"Organise albums","state":"stopped",
          "counts":{"done":1,"queued":1},"folder":"~/code/photos"},
         {"id":"proj-3","name":"recipes","goal":"Import recipes","state":"finished",
          "counts":{"done":4},"folder":"~/code/recipes"},
         {"id":"proj-4","name":"docs","goal":"Docs site","state":"running",
          "counts":{"working":1},"folder":"~/code/docs","coordinator_pane":"coord-docs-1"}]
        """#)
        let ask = PendingAction(
            id: "fask-1", paneID: "factory:proj-1", kind: "answer_prompt", question: "Delete table?",
            options: [PendingOption(index: 1, label: "Keep it")], agent: "notes",
            factory: FactoryAskMeta(project: "proj-1", task: "T10", kind: "delete")
        )
        let coordDialog = PendingAction(
            id: "ap-coord", paneID: "coord-docs-1", kind: "answer_prompt", question: "Allow gh pr list?",
            options: [PendingOption(index: 1, label: "Yes")], agent: "docs"
        )

        let homeOnlyFactory = ComputerSnapshot(
            id: "home", name: "Home Mac", isCurrent: false, reachability: .online,
            agents: [], questions: [], factoryHeads: [heads[1]]
        )
        XCTAssertEqual(homeOnlyFactory.summary(now: now, calendar: utc), "1 factory project")

        let twoProjectsWaiting = ComputerSnapshot(
            id: "home", name: "Home Mac", isCurrent: false, reachability: .online,
            agents: [], questions: [ask], factoryHeads: [heads[0], heads[2]]
        )
        XCTAssertEqual(twoProjectsWaiting.summary(now: now, calendar: utc), "2 factory projects · 1 waiting")

        let mixedAgents = [
            Agent(paneID: "p-pay", alias: "payments", workspaceLabel: "webapp", state: .working),
            Agent(paneID: "p-w8", alias: "worker-t8", workspaceLabel: "notes", state: .working,
                  labels: ["sheepdog.project": "proj-1", "sheepdog.role": "worker"]),
            Agent(paneID: "p-w9", alias: "worker-t9", workspaceLabel: "notes", state: .blocked,
                  labels: ["sheepdog.project": "proj-1", "sheepdog.role": "worker"]),
            Agent(paneID: "coord-docs-1", alias: "docs-coord", workspaceLabel: "docs", state: .blocked),
            Agent(paneID: "p-gone", alias: "gone", workspaceLabel: "webapp", state: .exited),
        ]
        var mixed = ComputerSnapshot(
            id: "work", name: "Work Mac", isCurrent: false, reachability: .online,
            agents: mixedAgents, questions: [ask, coordDialog], factoryHeads: [heads[0], heads[3]]
        )
        XCTAssertEqual(mixed.summary(now: now, calendar: utc), "1 agent · 2 factory projects · 2 waiting")

        mixed.reachability = .connecting
        XCTAssertEqual(mixed.summary(now: now, calendar: utc), "Connecting…")
        mixed.reachability = .offline(since: since)
        XCTAssertEqual(mixed.summary(now: now, calendar: utc), "Offline since 9:12")
        mixed.reachability = .offline(since: nil)
        XCTAssertEqual(mixed.summary(now: now, calendar: utc), "Offline")

        let empty = ComputerSnapshot(id: "e", name: "Empty Mac", isCurrent: false, reachability: .online)
        XCTAssertEqual(empty.summary(now: now, calendar: utc), "No agents")
    }
}

#if os(iOS)
import SwiftUI
import UIKit
@testable import Sheepdog

@MainActor
final class FactoryIPadAppModelTests: XCTestCase {
    /// AllAgentsView focus/scroll helpers must filter factory worker and coordinator panes
    /// on both the current computer and secondary computers instead of inserting nonexistent
    /// card keys into `expandedAgents`, while still expanding ordinary agents.
    func testAllAgentsFocusIgnoresFilteredFactoryPanesAndExpandsOrdinaryAgents() async throws {
        let suite = "FactoryIPadAppModelTests.\(UUID().uuidString)"
        let defaults = UserDefaults(suiteName: suite)!
        let cacheDir = FileManager.default.temporaryDirectory.appendingPathComponent(suite, isDirectory: true)
        let store = ComputerStore(defaults: defaults, secrets: InMemorySecretStore())
        let model = SessionViewModel(
            settings: SettingsStore(defaults: defaults, computers: store),
            cache: ConversationCache(directory: cacheDir)
        )
        defer {
            model.fleet.set([])
            defaults.removePersistentDomain(forName: suite)
            try? FileManager.default.removeItem(at: cacheDir)
        }

        let work = PairedComputer(
            daemonID: "work-id", name: "Work Mac", addresses: ["192.0.2.10:7777"],
            pin: "pw", deviceID: "dw", pairedAt: Date()
        )
        let home = PairedComputer(
            daemonID: "home-id", name: "Home Mac", addresses: ["198.51.100.20:7777"],
            pin: "ph", deviceID: "dh", pairedAt: Date()
        )
        model.settings.computers.save(work, address: "192.0.2.10:7777")
        model.settings.computers.save(home, address: "198.51.100.20:7777")
        model.settings.computers.currentID = "work-id"
        model.settings.hasBeenConfigured = true
        model.computersChanged()

        let workState = #"""
        {"agents":[
          {"pane_id":"p-pay","alias":"payments","state":"idle"},
          {"pane_id":"p-w8","alias":"worker-t8","state":"working",
           "labels":{"sheepdog.project":"proj-1","sheepdog.role":"worker"}},
          {"pane_id":"coord-notes-1","alias":"coord-notes","state":"blocked"}
        ],"questions":[],"factory":[
          {"id":"proj-1","name":"notes","goal":"Notes","state":"running",
           "counts":{"working":1},"coordinator_pane":"coord-notes-1"}
        ],"voice":{"mode":"off","status":"closed","muted":false,"stalled":false,"client_connected":false}}
        """#
        let homeState = #"""
        {"agents":[
          {"pane_id":"p-ed","alias":"editor","state":"working"},
          {"pane_id":"p-hw","alias":"worker-home","state":"working",
           "labels":{"sheepdog.project":"proj-2","sheepdog.role":"worker"}},
          {"pane_id":"coord-home-1","alias":"coord-home","state":"blocked"}
        ],"questions":[],"factory":[
          {"id":"proj-2","name":"photos","goal":"Photos","state":"running",
           "counts":{"working":1},"coordinator_pane":"coord-home-1"}
        ],"voice":{"mode":"off","status":"closed","muted":false,"stalled":false,"client_connected":false}}
        """#
        model.fleet.current?.accept(try DaemonClient.decoder.decode(DaemonState.self, from: Data(workState.utf8)))
        model.session("home-id")?.accept(try DaemonClient.decoder.decode(DaemonState.self, from: Data(homeState.utf8)))

        let ui = SceneUI()
        let host = UIHostingController(
            rootView: AllAgentsView(leading: nil).environmentObject(model).environment(ui)
        )
        let window = UIWindow(frame: CGRect(x: 0, y: 0, width: 1024, height: 768))
        window.rootViewController = host
        window.makeKeyAndVisible()
        host.view.layoutIfNeeded()
        defer {
            window.isHidden = true
            window.rootViewController = nil
        }
        func layout() {
            host.view.setNeedsLayout()
            host.view.layoutIfNeeded()
        }

        // The grid's scrollToFocus opens the target's computer section before it
        // checks that the card exists, so a collapsed section opening again says
        // this focus was handled; only then is "not inserted" worth asserting.
        let filteredTargets: [(focus: AgentFocus, forbiddenKey: String, computer: String)] = [
            (AgentFocus(paneID: "coord-notes-1"), "coord-notes-1", "work-id"),
            (AgentFocus(paneID: "p-w8"), "p-w8", "work-id"),
            (AgentFocus(computerID: "home-id", paneID: "p-hw"), "home-id|p-hw", "home-id"),
            (AgentFocus(computerID: "home-id", paneID: "coord-home-1"), "home-id|coord-home-1", "home-id"),
        ]
        for entry in filteredTargets {
            model.agentsModel.expandedAgents.removeAll()
            if model.agentsModel.isComputerExpanded(entry.computer) {
                model.agentsModel.toggleComputer(entry.computer)
            }
            model.navigation.focusedAgent = entry.focus
            await pump("All agents handles the focus on \(entry.forbiddenKey)") {
                layout()
                return model.agentsModel.isComputerExpanded(entry.computer)
            }
            XCTAssertFalse(
                model.agentsModel.expandedAgents.contains(entry.forbiddenKey),
                "filtered factory pane \(entry.forbiddenKey) must not be inserted into expandedAgents"
            )
        }

        model.agentsModel.expandedAgents.removeAll()
        model.navigation.focusedAgent = AgentFocus(paneID: "p-pay")
        await pump("All agents handles the focus on p-pay") {
            layout()
            return model.navigation.focusedAgent == nil
        }
        XCTAssertTrue(model.agentsModel.expandedAgents.contains("p-pay"))
        XCTAssertNil(model.navigation.focusedAgent)

        model.navigation.focusedAgent = AgentFocus(computerID: "home-id", paneID: "p-ed")
        await pump("All agents handles the focus on home-id|p-ed") {
            layout()
            return model.navigation.focusedAgent == nil
        }
        XCTAssertTrue(model.agentsModel.expandedAgents.contains("home-id|p-ed"))
        XCTAssertNil(model.navigation.focusedAgent)
    }

    /// In a narrow regular-width iPad window (e.g. a 760 pt Stage Manager window with sidebar
    /// leaving ~440 pt for the detail), `FactoryProjectView` must stack the graph below tasks at
    /// full detail width instead of crushing it beside a fixed 340 pt task column.
    func testNarrowRegularWidthWindowStacksInsteadOfCrushingGraph() async throws {
        let graphJSON = #"""
        {"protocol":1,"project":"proj-1","folder":"~/code/notes","tasks":[
          {"ref":"T1","title":"Notes page","stage":"done","after":[],"dependents":["T4","T7"],"layer":0,"rounds":0,"steps":[{"name":"merged","state":"done"}]},
          {"ref":"T6","title":"Storage","stage":"done","after":[],"dependents":["T8"],"layer":0,"rounds":0,"steps":[{"name":"split","state":"ended"}]},
          {"ref":"T9","title":"Export to PDF","stage":"done","after":[],"dependents":[],"layer":0,"rounds":0,"steps":[{"name":"dropped","state":"ended"}]},
          {"ref":"T4","title":"Search box","stage":"done","after":["T1"],"dependents":["T7","T10"],"layer":1,"rounds":0,"steps":[{"name":"merged","state":"done"}]},
          {"ref":"T7","title":"Search","stage":"working","why_waiting":"In review round 2","after":["T1","T4"],"dependents":[],"layer":2,"rounds":1,"steps":[{"name":"review","state":"now"}]},
          {"ref":"T8","title":"Tags","stage":"working","why_waiting":"Worker is working","after":["T6"],"dependents":[],"layer":2,"rounds":1,"steps":[{"name":"implementing","state":"now"}]},
          {"ref":"T10","title":"Import","stage":"owner_answer","why_waiting":"Delete the old notes table?","after":["T4"],"dependents":[],"layer":2,"rounds":0,"steps":[{"name":"implementing","state":"now"}]}
        ]}
        """#
        let stateJSON = #"""
        {"agents":[{"pane_id":"p-pay","alias":"payments","kind":"claude","state":"working","workspace_label":"webapp"}],
         "questions":[{"id":"fask-del-1","pane_id":"factory:proj-1","kind":"answer_prompt","agent":"notes",
           "question":"Delete the old notes table?","summary":"Delete the old notes table?",
           "factory":{"project":"proj-1","task":"T10","kind":"delete"},
           "options":[{"index":1,"label":"Keep it","default":true,"recommended":true},{"index":2,"label":"Delete it"}]}],
         "factory":[{"id":"proj-1","name":"notes","goal":"A notes page with search","state":"running",
           "counts":{"working":2,"owner_answer":1,"done":4},"folder":"~/code/notes"},
          {"id":"proj-2","name":"photos","goal":"Faster thumbnails","state":"stopped",
           "counts":{"done":2,"queued":4},"folder":"~/code/photos"}],
         "voice":{"mode":"off","status":"closed","muted":false,"stalled":false,"client_connected":false}}
        """#
        NarrowGraphURLStub.graphJSON = graphJSON
        NarrowGraphURLStub.stateJSON = stateJSON

        let suite = "FactoryIPadNarrowTests.\(UUID().uuidString)"
        let defaults = UserDefaults(suiteName: suite)!
        let cacheDir = FileManager.default.temporaryDirectory.appendingPathComponent(suite, isDirectory: true)
        let store = ComputerStore(defaults: defaults, secrets: InMemorySecretStore())
        let settings = SettingsStore(defaults: defaults, computers: store)
        settings.address = "127.0.0.1:7799"
        settings.hasBeenConfigured = true
        let model = SessionViewModel(settings: settings, cache: ConversationCache(directory: cacheDir))

        let endpoint = DaemonEndpoint(host: "127.0.0.1", port: 7799)
        let connection = ComputerConnection(computerID: "fixture-1", address: endpoint.display) { _ in
            let config = URLSessionConfiguration.ephemeral
            config.protocolClasses = [NarrowGraphURLStub.self]
            return DaemonClient(endpoint: endpoint, session: URLSession(configuration: config))
        }
        let workMac = ComputerModel(
            id: "fixture-1", name: "Work Mac", addresses: [endpoint.display], certExpires: nil,
            connection: connection, scheduler: ManualLinkClock(), demand: LinkDemand(isCurrent: true)
        )
        let decodedState = try DaemonClient.decoder.decode(DaemonState.self, from: Data(stateJSON.utf8))
        workMac.accept(decodedState)
        model.fleet.set([workMac])
        let head = try XCTUnwrap(decodedState.factory?.first)
        defer {
            workMac.stop()
            model.fleet.set([])
            defaults.removePersistentDomain(forName: suite)
            try? FileManager.default.removeItem(at: cacheDir)
        }

        let host = UIHostingController(
            rootView: NavigationStack {
                FactoryProjectView(initialHead: head, computerID: "fixture-1", onDismiss: {})
                    .environment(\.horizontalSizeClass, .regular)
            }
            .environmentObject(model)
            .frame(width: 440, height: 1600)
        )
        host.traitOverrides.horizontalSizeClass = .regular
        let scene = UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }.first
        let window = scene.map { UIWindow(windowScene: $0) } ?? UIWindow(frame: .zero)
        window.frame = CGRect(x: 0, y: 0, width: 440, height: 1600)
        window.traitOverrides.horizontalSizeClass = .regular
        window.rootViewController = host
        window.makeKeyAndVisible()
        defer {
            window.isHidden = true
            window.rootViewController = nil
        }

        func findScrollViews(in root: UIView) -> [UIScrollView] {
            var found: [UIScrollView] = []
            if let sv = root as? UIScrollView, !(sv is UITextView) { found.append(sv) }
            for sub in root.subviews { found.append(contentsOf: findScrollViews(in: sub)) }
            return found
        }

        var innerScroll: UIScrollView?
        await pump("the graph's scroll view in the narrow board") {
            host.view.setNeedsLayout()
            host.view.layoutIfNeeded()
            innerScroll = findScrollViews(in: host.view).dropFirst().first
            return innerScroll != nil
        }
        let graphScroll = try XCTUnwrap(
            innerScroll,
            "graph scroll view must render in narrow regular-width board (scrolls: \(findScrollViews(in: host.view).count))"
        )
        XCTAssertGreaterThanOrEqual(
            graphScroll.bounds.width, 350,
            "narrow regular-width board must stack the graph at full width instead of crushing it beside 340 pt tasks"
        )
        XCTAssertGreaterThanOrEqual(
            graphScroll.convert(graphScroll.bounds, to: window).minY, 600,
            "narrow regular-width board must stack the graph below the task list"
        )

        if let shotPath = ProcessInfo.processInfo.environment["SHEEPDOG_NARROW_SHOT"] {
            let ui = SceneUI()
            ui.detail = .factoryProject(computerID: "fixture-1", projectID: "proj-1")
            let shotSize = CGSize(width: 760, height: 740)
            let shotHost = UIHostingController(
                rootView: IPadRootView()
                    .environmentObject(model)
                    .environment(ui)
                    .environment(\.horizontalSizeClass, .regular)
                    .frame(width: shotSize.width, height: shotSize.height)
                    .clipped()
            )
            shotHost.traitOverrides.horizontalSizeClass = .regular
            let shotWindow = scene.map { UIWindow(windowScene: $0) } ?? UIWindow(frame: .zero)
            shotWindow.frame = CGRect(origin: .zero, size: shotSize)
            shotWindow.traitOverrides.horizontalSizeClass = .regular
            shotWindow.rootViewController = shotHost
            shotWindow.makeKeyAndVisible()
            defer {
                shotWindow.isHidden = true
                shotWindow.rootViewController = nil
            }
            let shotDeadline = Date().addingTimeInterval(5)
            var detailScroll: UIScrollView?
            while Date() < shotDeadline {
                shotHost.view.setNeedsLayout()
                shotHost.view.layoutIfNeeded()
                RunLoop.main.run(until: Date().addingTimeInterval(0.01)) // sleep-ok: screenshot loop, only with SHEEPDOG_NARROW_SHOT
                try await Task.sleep(nanoseconds: 20_000_000) // sleep-ok: screenshot loop, only with SHEEPDOG_NARROW_SHOT
                if let sv = findScrollViews(in: shotHost.view)
                    .filter({ $0.contentSize.height > $0.bounds.height + 100 })
                    .max(by: { $0.contentSize.height < $1.contentSize.height }) {
                    detailScroll = sv
                    break
                }
            }
            if let boardSV = detailScroll {
                let targetY = max(0, boardSV.contentSize.height - boardSV.bounds.height + 60)
                boardSV.setContentOffset(CGPoint(x: 0, y: targetY), animated: false)
                shotHost.view.setNeedsLayout()
                shotHost.view.layoutIfNeeded()
                RunLoop.main.run(until: Date().addingTimeInterval(0.05)) // sleep-ok: screenshot pacing, only with SHEEPDOG_NARROW_SHOT
                try await Task.sleep(nanoseconds: 100_000_000) // sleep-ok: screenshot pacing, only with SHEEPDOG_NARROW_SHOT
            }
            let bounds = shotHost.view.bounds
            let origin = CGPoint(
                x: max(0, (bounds.width - shotSize.width) / 2),
                y: max(0, (bounds.height - shotSize.height) / 2)
            )
            let renderer = UIGraphicsImageRenderer(size: shotSize)
            let data = renderer.pngData { ctx in
                ctx.cgContext.translateBy(x: -origin.x, y: -origin.y)
                shotWindow.drawHierarchy(in: shotWindow.bounds, afterScreenUpdates: true)
            }
            try data.write(to: URL(fileURLWithPath: shotPath))
        }
    }
}

private final class NarrowGraphURLStub: URLProtocol {
    static var graphJSON = ""
    static var stateJSON = ""

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        let url = request.url ?? URL(string: "http://127.0.0.1:7799/")!
        let body = url.path.contains("/graph") ? Self.graphJSON : Self.stateJSON
        let data = Data(body.utf8)
        let response = HTTPURLResponse(
            url: url, statusCode: 200, httpVersion: "HTTP/1.1",
            headerFields: ["Content-Type": "application/json"]
        )!
        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: data)
        client?.urlProtocolDidFinishLoading(self)
    }

    override func stopLoading() {}
}
#endif
