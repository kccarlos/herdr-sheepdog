#if os(iOS)
import Foundation
import SwiftUI
import UIKit
import XCTest
@testable import Sheepdog
@testable import SheepdogKit
import UserNotifications

/// Notification actions, multi-computer tap routing, foreground suppression,
/// and per-computer push registration state (audit findings 6, 7, and 8).
@MainActor
final class NotificationRoutingTests: XCTestCase {
    private let suite = "sheepdog.tests.notification-routing"
    private var defaults: UserDefaults!
    private var cacheDir: URL!

    override func setUp() async throws {
        try await super.setUp()
        defaults = UserDefaults(suiteName: suite)!
        defaults.removePersistentDomain(forName: suite)
        cacheDir = FileManager.default.temporaryDirectory.appendingPathComponent("sheepdog-notif-\(UUID().uuidString)", isDirectory: true)
        ActionRaceStub.reset()
    }

    override func tearDown() async throws {
        ActionRaceStub.reset()
        defaults.removePersistentDomain(forName: suite)
        try? FileManager.default.removeItem(at: cacheDir)
        try await super.tearDown()
    }

    private func makeModel() -> SessionViewModel {
        let store = ComputerStore(defaults: defaults, secrets: InMemorySecretStore())
        let settings = SettingsStore(defaults: defaults, computers: store)
        return SessionViewModel(settings: settings, cache: ConversationCache(directory: cacheDir))
    }

    // MARK: - Finding 6: Cold background action candidate endpoints & staggered answer

    func testCandidateEndpointsOrdersRememberedWinnerThenPreferredThenRemaining() {
        let store = ComputerStore(defaults: defaults, secrets: InMemorySecretStore())
        let computer = PairedComputer(
            daemonID: "home",
            name: "Home Mac",
            addresses: ["192.0.2.10:7777", "198.51.100.20:7777", "203.0.113.30:7777"],
            pin: "pin_test_home",
            deviceID: "dev-1",
            pairedAt: Date()
        )
        store.save(computer, address: "192.0.2.10:7777")
        LinkWinnerDefaults(defaults: defaults).save([.cellular: "203.0.113.30:7777"], computerID: "home")

        let cellularOrder = store.candidateEndpoints(for: "home", interface: .cellular).map(\.display)
        XCTAssertEqual(cellularOrder, ["203.0.113.30:7777", "192.0.2.10:7777", "198.51.100.20:7777"])

        let unknownInterfaceOrder = store.candidateEndpoints(for: "home", interface: nil).map(\.display)
        XCTAssertEqual(unknownInterfaceOrder, ["192.0.2.10:7777", "198.51.100.20:7777", "203.0.113.30:7777"])
    }

    func testColdBackgroundAnswerRacesAddressesAndAnswersOnceOnWinner() async throws {
        let creds = DeviceCredentials(daemonID: "home", secrets: InMemorySecretStore())
        creds.computer = PairedComputer(
            daemonID: "home",
            name: "Home Mac",
            addresses: ["192.0.2.10:7777", "198.51.100.20:7777"],
            pin: "pin_test",
            deviceID: "dev-1",
            pairedAt: Date()
        )
        creds.adopt(SessionTicket(ticket: "tk", expires: Date().addingTimeInterval(3600)))
        let lan = try XCTUnwrap(DaemonEndpoint(text: "192.0.2.10:7777", secure: true, credentials: creds))
        let remote = try XCTUnwrap(DaemonEndpoint(text: "198.51.100.20:7777", secure: true, credentials: creds))
        ActionRaceStub.unreachableHosts = ["192.0.2.10"]

        let winner = try await PushActions.answerPending(
            id: "ap-1",
            option: 1,
            endpoints: [lan, remote],
            stagger: 0.02,
            makeClient: { endpoint in
                let config = URLSessionConfiguration.ephemeral
                config.protocolClasses = [ActionRaceStub.self]
                let session = URLSession(configuration: config)
                return DaemonClient(endpoint: endpoint, session: session)
            }
        )

        XCTAssertEqual(winner.display, "198.51.100.20:7777")
        XCTAssertEqual(ActionRaceStub.answeredHosts, ["198.51.100.20"], "POST /api/pending/answer should run once on the winning endpoint")
    }

    // MARK: - Finding 7: Notification tap routing across computers and iPad

    func testOpenInsteadUserInfoPreservesComputerID() throws {
        let payload = PushPayload(
            kind: "approval",
            paneID: "w1:p1",
            agent: "auth",
            pendingID: "ap-1",
            computer: "home-id",
            options: [PendingOption(index: 1, label: "Yes")]
        )
        let roundTrip = try XCTUnwrap(PushPayload(userInfo: payload.openInsteadUserInfo()))
        XCTAssertEqual(roundTrip.computer, "home-id")
        XCTAssertEqual(roundTrip.paneID, "w1:p1")
        XCTAssertEqual(roundTrip.agent, "auth")
    }

    func testFocusAgentRoutesToSecondaryComputerUncollapsesAndExpandsNamespacedCard() {
        let model = makeModel()
        let work = PairedComputer(daemonID: "work-id", name: "Work Mac", addresses: ["192.0.2.10:7777"], pin: "pin_w", deviceID: "dw", pairedAt: Date())
        let home = PairedComputer(daemonID: "home-id", name: "Home Mac", addresses: ["198.51.100.20:7777"], pin: "pin_h", deviceID: "dh", pairedAt: Date())
        model.settings.computers.save(work, address: "192.0.2.10:7777")
        model.settings.computers.save(home, address: "198.51.100.20:7777")
        model.settings.computers.currentID = "work-id"
        model.settings.hasBeenConfigured = true
        model.computersChanged()
        model.endpointChanged()

        // Collapse Home Mac and push a terminal route on the stack first.
        model.agentsModel.toggleComputer("home-id")
        XCTAssertFalse(model.agentsModel.isComputerExpanded("home-id"))
        model.navigation.path.append(AgentWindowRoute(paneID: "%1"))

        model.focusAgent(AgentFocus(computerID: "home-id", paneID: "%1"))

        XCTAssertEqual(model.navigation.pane, .flock)
        XCTAssertTrue(model.navigation.path.isEmpty, "focusing an agent card should pop any pushed terminal route")
        XCTAssertEqual(model.navigation.focusedAgent, AgentFocus(computerID: "home-id", paneID: "%1"))
        XCTAssertTrue(model.agentsModel.isComputerExpanded("home-id"), "collapsed target computer section should open")
        XCTAssertTrue(model.agentsModel.expandedAgents.contains("home-id|%1"), "remote computer card should expand under its namespaced key")
        XCTAssertFalse(model.agentsModel.expandedAgents.contains("%1"), "current computer's colliding %1 card should not be expanded")
    }

    func testAComputersNameFoldsOnlyItsSectionAndOpensItAgain() {
        let agents = makeModel().agentsModel
        agents.toggleComputer("home-id")
        XCTAssertFalse(agents.isComputerExpanded("home-id"))
        XCTAssertTrue(agents.isComputerExpanded("work-id"), "the other computer stays open")
        agents.toggleComputer("home-id")
        XCTAssertTrue(agents.isComputerExpanded("home-id"))
    }

    func testIPadRegularWidthSwitchesDetailToAllAgentsWhenFocusingAgent() async {
        let model = makeModel()
        let work = PairedComputer(daemonID: "work-id", name: "Work Mac", addresses: ["192.0.2.10:7777"], pin: "pin_w", deviceID: "dw", pairedAt: Date())
        model.settings.computers.save(work, address: "192.0.2.10:7777")
        model.settings.computers.currentID = "work-id"
        model.settings.hasBeenConfigured = true
        model.computersChanged()
        model.endpointChanged()

        let root = MainView()
            .environmentObject(model)
            .environment(\.horizontalSizeClass, .regular)
            .environment(\.appPhase, .active)
        let host = UIHostingController(rootView: root)
        let window = UIWindow(frame: CGRect(x: 0, y: 0, width: 1024, height: 768))
        window.rootViewController = host
        window.makeKeyAndVisible()
        defer {
            window.isHidden = true
            window.rootViewController = nil
        }
        await pump("MainView reports which screen is in front") {
            host.view.layoutIfNeeded()
            return model.hasReportedScreen
        }
        // A later report queued after the first one would be in place before the assert.
        await pumpPastQueuedWork { host.view.layoutIfNeeded() }

        XCTAssertFalse(model.viewingAgentsScreen, "iPad starts on Conversation detail")

        model.focusAgent(AgentFocus(computerID: "work-id", paneID: "%1"))
        await pump("focusing an agent on regular-width iPad should switch detail to All agents") {
            host.view.setNeedsLayout()
            host.view.layoutIfNeeded()
            return model.viewingAgentsScreen
        }
    }

    func testTappingRemovedComputerNotificationRefusesAndDoesNotRevealRemainingComputerAgent() async throws {
        let model = makeModel()
        defer { model.fleet.set([]) }

        // Pair A and B, then remove A so only B remains paired with its own %1.
        let compA = PairedComputer(daemonID: "computer-a", name: "Studio Mac", addresses: ["192.0.2.10:7777"], pin: "pin_a", deviceID: "da", pairedAt: Date())
        let compB = PairedComputer(daemonID: "computer-b", name: "Work Mac", addresses: ["198.51.100.20:7777"], pin: "pin_b", deviceID: "db", pairedAt: Date())
        model.settings.computers.save(compA, address: "192.0.2.10:7777")
        model.settings.computers.save(compB, address: "198.51.100.20:7777")
        model.settings.computers.remove("computer-a")
        model.settings.computers.currentID = "computer-b"
        model.settings.hasBeenConfigured = true
        model.computersChanged()

        let endB = try XCTUnwrap(model.settings.computers.endpoint(for: "computer-b"))
        let runtimeB = ComputerModel(
            id: "computer-b",
            name: "Work Mac",
            addresses: [endB.display],
            certExpires: nil,
            connection: ComputerConnection(computerID: "computer-b", address: endB.display) { _ in
                let config = URLSessionConfiguration.ephemeral
                config.protocolClasses = [ActionRaceStub.self]
                return DaemonClient(endpoint: endB, session: URLSession(configuration: config))
            },
            scheduler: ManualLinkClock(),
            demand: LinkDemand(isCurrent: true)
        )
        let agentB = try DaemonClient.decoder.decode(
            Agent.self,
            from: Data(#"{"pane_id":"%1","alias":"billing","state":"working"}"#.utf8)
        )
        runtimeB.accept(DaemonState(agents: [agentB], pendingAction: nil, questions: [], voice: .init(mode: "gemini", status: "ready")))
        model.fleet.set([runtimeB])
        model.fleet.makeCurrent("computer-b")
        model.attachCurrent()

        XCTAssertEqual(model.computerCount, 1)
        XCTAssertFalse(model.showsComputerLabels, "single remaining computer does not show computer sections")
        XCTAssertEqual(model.navigation.pane, .conversation)

        let push = PushCoordinator(
            defaults: defaults,
            store: model.settings.computers,
            makeSettings: { model.settings },
            makeKeyStore: { _ in PushContentKeyStore(service: "sheepdog.tests.notif.\(UUID().uuidString)", account: "key", accessGroup: nil) },
            namesSuite: "\(suite).names.\(UUID().uuidString)",
            makeClient: { endpoint in
                let config = URLSessionConfiguration.ephemeral
                config.protocolClasses = [ActionRaceStub.self]
                return DaemonClient(endpoint: endpoint, session: URLSession(configuration: config))
            },
            notifyOpenHandler: { _, _ in },
            removeDeliveredHandler: { _ in }
        )
        push.model = model

        let root = MainView()
            .environmentObject(model)
            .environment(\.horizontalSizeClass, .compact)
            .environment(\.appPhase, .active)
        let host = UIHostingController(rootView: root)
        let window = UIWindow(frame: CGRect(x: 0, y: 0, width: 390, height: 844))
        window.rootViewController = host
        window.makeKeyAndVisible()
        defer {
            window.isHidden = true
            window.rootViewController = nil
        }
        await pump("MainView reports which screen is in front") {
            host.view.layoutIfNeeded()
            return model.hasReportedScreen
        }

        // Tap A's notification for %1 after A was removed.
        let payloadFromRemovedA = PushPayload(kind: "done", paneID: "%1", agent: "deploy", computer: "computer-a")
        await push.handle(
            action: "com.apple.UNNotificationDefaultActionIdentifier",
            payload: payloadFromRemovedA,
            notificationID: "notif-removed-a"
        )
        // The refusal shows its banner on the path that would have focused the card.
        // After the marker, any main-queue work the tap queued (a late focus) has run.
        await pump("the removed computer's warning banner") { model.notices.banner != nil }
        await pumpPastQueuedWork {
            host.view.setNeedsLayout()
            host.view.layoutIfNeeded()
        }

        XCTAssertEqual(model.notices.banner?.tone, .warning)
        XCTAssertEqual(model.notices.banner?.message, "That computer is no longer paired.")
        XCTAssertEqual(model.navigation.pane, .conversation, "tapping a removed computer's notification must not switch to Agents")
        XCTAssertNil(model.navigation.focusedAgent, "removed computer's focus must not be queued or consumed")
        XCTAssertFalse(model.agentsModel.expandedAgents.contains("%1"), "remaining computer B's colliding %1 card must not expand")
        XCTAssertFalse(model.agentsModel.expandedAgents.contains("computer-a|%1"))
    }

    func testRemovedComputerNotificationRefusedAcrossZeroAndMultiplePairedComputers() {
        // 1. Multiple computers paired (B and C), notification names removed A.
        let multi = makeModel()
        defer { multi.fleet.set([]) }
        let compB = PairedComputer(daemonID: "computer-b", name: "Work Mac", addresses: ["198.51.100.20:7777"], pin: "pin_b", deviceID: "db", pairedAt: Date())
        let compC = PairedComputer(daemonID: "computer-c", name: "Home Mac", addresses: ["203.0.113.30:7777"], pin: "pin_c", deviceID: "dc", pairedAt: Date())
        multi.settings.computers.save(compB, address: "198.51.100.20:7777")
        multi.settings.computers.save(compC, address: "203.0.113.30:7777")
        multi.settings.computers.currentID = "computer-b"
        multi.settings.hasBeenConfigured = true
        multi.computersChanged()
        multi.endpointChanged()
        multi.navigation.path.append(AgentWindowRoute(paneID: "%2"))

        multi.focusAgent(AgentFocus(computerID: "computer-a", paneID: "%1"))

        XCTAssertEqual(multi.notices.banner?.tone, .warning)
        XCTAssertEqual(multi.notices.banner?.message, "That computer is no longer paired.")
        XCTAssertEqual(multi.navigation.pane, .conversation)
        XCTAssertEqual(multi.navigation.path.count, 1, "refused notification must not pop open navigation routes")
        XCTAssertNil(multi.navigation.focusedAgent)
        XCTAssertTrue(multi.agentsModel.expandedAgents.isEmpty)

        // 2. Zero paired computers, notification names removed A.
        let empty = makeModel()
        empty.focusAgent(AgentFocus(computerID: "computer-a", paneID: "%1"))

        XCTAssertEqual(empty.notices.banner?.tone, .warning)
        XCTAssertEqual(empty.notices.banner?.message, "That computer is no longer paired.")
        XCTAssertNil(empty.navigation.focusedAgent)
        XCTAssertTrue(empty.agentsModel.expandedAgents.isEmpty)

        // 3. Explicit computer on sheepdog://window route also refuses a removed computer.
        multi.notices.banner = nil
        multi.navigation.path = NavigationPath()
        multi.handle(route: .window("%1", computer: "computer-a"))
        XCTAssertEqual(multi.notices.banner?.message, "That computer is no longer paired.")
        XCTAssertTrue(multi.navigation.path.isEmpty, "removed computer window route must not open current computer's %1")
    }

    // MARK: - A plan's notification

    private func pairTwo(_ model: SessionViewModel) {
        for (id, address) in [("work-id", "192.0.2.10:7777"), ("home-id", "198.51.100.20:7777")] {
            model.settings.computers.save(PairedComputer(daemonID: id, name: id, addresses: [address], pin: "pin", deviceID: id, pairedAt: Date()), address: address)
        }
        model.settings.computers.currentID = "work-id"
        model.settings.hasBeenConfigured = true
        model.computersChanged()
    }

    private func tapPlan(_ computer: String, _ coordinator: PushCoordinator) async {
        await coordinator.handle(action: UNNotificationDefaultActionIdentifier,
                                 payload: PushPayload(kind: "plan", paneID: "", computer: computer, planID: "pln-1"), notificationID: "n")
    }

    private func makeTapCoordinator(_ model: SessionViewModel) -> PushCoordinator {
        let settings = model.settings, names = suite
        return PushCoordinator(defaults: defaults, store: settings.computers, makeSettings: { settings },
                               makeKeyStore: { _ in PushContentKeyStore() }, namesSuite: names, makeClient: { DaemonClient(endpoint: $0) })
    }

    func testAPlanTapBeforeTheScreenExistsOpensThatComputersPlanWithoutSwitching() async {
        let model = makeModel()
        defer { model.fleet.set([]) }
        pairTwo(model)
        let coordinator = makeTapCoordinator(model)
        await tapPlan("home-id", coordinator)
        coordinator.model = model
        XCTAssertEqual(model.presentation.current, .plan("pln-1", computerID: "home-id"))
        XCTAssertEqual(model.currentComputerID, "work-id")
    }

    func testAPlanTapTakesTheSpacesSheetsPlaceAndWaitsBehindConsent() async {
        let model = makeModel()
        defer { model.fleet.set([]) }
        pairTwo(model)
        let coordinator = makeTapCoordinator(model)
        coordinator.model = model
        model.presentation.present(.spaces)
        await tapPlan("home-id", coordinator)
        XCTAssertEqual(model.presentation.current, .plan("pln-1", computerID: "home-id"))

        model.presentation.dismissAll()
        model.presentation.present(.consent)
        await tapPlan("home-id", coordinator)
        XCTAssertEqual(model.presentation.current, .consent, "the question keeps its screen")
        model.presentation.dismiss(.consent)
        XCTAssertEqual(model.presentation.current, .plan("pln-1", computerID: "home-id"))
    }

    func testAPlanTapWaitsBehindSettingsWithAPageOpen() async {
        let model = makeModel()
        defer { model.fleet.set([]) }
        pairTwo(model)
        let coordinator = makeTapCoordinator(model)
        coordinator.model = model
        model.navigation.settingsRoute = .models
        let host = UIHostingController(rootView: SettingsView(meter: model.voice.meter).environmentObject(model))
        let window = UIWindow(frame: CGRect(x: 0, y: 0, width: 390, height: 844))
        window.rootViewController = host
        window.makeKeyAndVisible()
        defer {
            window.isHidden = true
            window.rootViewController = nil
        }
        await pump("Settings opens on the page and says it is in use") {
            host.view.layoutIfNeeded()
            return model.navigation.settingsRoute == nil
        }
        await pumpPastQueuedWork { host.view.layoutIfNeeded() }
        model.presentation.present(.settings)
        await tapPlan("home-id", coordinator)
        XCTAssertEqual(model.presentation.current, .settings, "the page and what is typed on it stay")
        model.presentation.dismiss(.settings)
        XCTAssertEqual(model.presentation.current, .plan("pln-1", computerID: "home-id"))
    }

    func testTheLastOfTwoPlanTapsWinsWhileASheetCloses() async {
        let model = makeModel()
        defer { model.fleet.set([]) }
        pairTwo(model)
        model.presentation.present(.spaces)
        model.presentation.appeared(.spaces)
        model.presentation.dismiss(.spaces)
        model.openPlan("pln-1", computerID: "home-id")
        model.openPlan("pln-2", computerID: "home-id")
        model.presentation.didDismiss()
        XCTAssertEqual(model.presentation.current, .plan("pln-2", computerID: "home-id"))
        model.presentation.dismiss(.plan("pln-2", computerID: "home-id"))
        XCTAssertNil(model.presentation.current, "the earlier tap is gone")
    }

    func testAPlanWaitingForItsTurnIsDroppedWithItsComputer() async {
        let model = makeModel()
        defer { model.fleet.set([]) }
        pairTwo(model)
        // No address and no runtime: the unpair request has nowhere to go, so nothing waits for it.
        let gone = PairedComputer(daemonID: "gone-id", name: "Old Mac", addresses: [], pin: "pin", deviceID: "d", pairedAt: Date())
        model.settings.computers.save(gone, address: "")
        model.presentation.present(.consent)
        model.openPlan("pln-1", computerID: "gone-id")
        await model.removeComputer("gone-id")
        XCTAssertEqual(model.notices.banner?.message, AgentFocus.unpairedComputerMessage)
        model.presentation.dismiss(.consent)
        XCTAssertNil(model.presentation.current)
    }

    func testAPlanTapForARemovedComputerSaysSoAndOpensNothing() async {
        let model = makeModel()
        defer { model.fleet.set([]) }
        pairTwo(model)
        let coordinator = makeTapCoordinator(model)
        coordinator.model = model
        await tapPlan("gone-id", coordinator)
        XCTAssertNil(model.presentation.current)
        XCTAssertEqual(model.notices.banner?.message, AgentFocus.unpairedComputerMessage)
    }

    // MARK: - Finding 8: Foreground banner suppression, multi-computer registration & retry on .online

    func testForegroundPresentationPolicyPerComputerAndScreen() {
        let approvalOnHome = PushPayload(
            kind: "approval",
            paneID: "h1:p1",
            pendingID: "q1",
            computer: "home-id",
            options: [PendingOption(index: 1, label: "Yes")]
        )
        let doneOnWork = PushPayload(kind: "done", paneID: "w1:p1", computer: "work-id")
        let approvalOnWork = PushPayload(
            kind: "approval",
            paneID: "w1:p1",
            pendingID: "q2",
            computer: "work-id",
            options: [PendingOption(index: 1, label: "Yes")]
        )
        let doneOnHome = PushPayload(kind: "done", paneID: "h1:p1", computer: "home-id")

        // Secondary computer offline / stream closed while current computer is online -> DO NOT suppress.
        XCTAssertFalse(PushPolicy.shouldSuppressForegroundBanner(
            payload: approvalOnHome,
            currentComputerID: "work-id",
            currentLinkUsable: true,
            currentEventsOpen: true,
            voiceConnected: true,
            viewingAgents: true,
            otherComputerEventsOpen: false
        ))

        // Secondary computer stream open + answerable approval -> suppress (floating remote card shows it).
        XCTAssertTrue(PushPolicy.shouldSuppressForegroundBanner(
            payload: approvalOnHome,
            currentComputerID: "work-id",
            currentLinkUsable: true,
            currentEventsOpen: true,
            voiceConnected: false,
            viewingAgents: false,
            otherComputerEventsOpen: true
        ))

        // Secondary computer stream open + non-question done while on Conversation -> DO NOT suppress.
        XCTAssertFalse(PushPolicy.shouldSuppressForegroundBanner(
            payload: doneOnHome,
            currentComputerID: "work-id",
            currentLinkUsable: true,
            currentEventsOpen: true,
            voiceConnected: true,
            viewingAgents: false,
            otherComputerEventsOpen: true
        ))

        // Current computer online, voice off, on Conversation:
        // - approval -> suppress (floating card shows it)
        // - done -> DO NOT suppress (no card and voice is off)
        XCTAssertTrue(PushPolicy.shouldSuppressForegroundBanner(
            payload: approvalOnWork,
            currentComputerID: "work-id",
            currentLinkUsable: true,
            currentEventsOpen: true,
            voiceConnected: false,
            viewingAgents: false,
            otherComputerEventsOpen: false
        ))
        XCTAssertFalse(PushPolicy.shouldSuppressForegroundBanner(
            payload: doneOnWork,
            currentComputerID: "work-id",
            currentLinkUsable: true,
            currentEventsOpen: true,
            voiceConnected: false,
            viewingAgents: false,
            otherComputerEventsOpen: false
        ))

        // Current computer done while viewing Agents OR while voice is connected -> suppress.
        XCTAssertTrue(PushPolicy.shouldSuppressForegroundBanner(
            payload: doneOnWork,
            currentComputerID: "work-id",
            currentLinkUsable: true,
            currentEventsOpen: true,
            voiceConnected: false,
            viewingAgents: true,
            otherComputerEventsOpen: false
        ))
        XCTAssertTrue(PushPolicy.shouldSuppressForegroundBanner(
            payload: doneOnWork,
            currentComputerID: "work-id",
            currentLinkUsable: true,
            currentEventsOpen: true,
            voiceConnected: true,
            viewingAgents: false,
            otherComputerEventsOpen: false
        ))
    }

    /// "New device paired to …" is on no screen and the voice does not say it. Hiding its banner
    /// while the person talks, or looks at Agents, would hide that someone else got in.
    func testAPushThatNamesNoAgentIsAlwaysShown() {
        for sender in ["work-id", "home-id", nil] {
            let push = PushPayload(userInfo: ["sheepdog": ["kind": "a kind from a newer daemon", "pane_id": "", "event_id": "e1", "computer": sender ?? ""]])
            XCTAssertNotNil(push)
            for (voice, agents) in [(true, false), (false, true), (true, true)] {
                XCTAssertFalse(PushPolicy.shouldSuppressForegroundBanner(
                    payload: push,
                    currentComputerID: "work-id",
                    currentLinkUsable: true,
                    currentEventsOpen: true,
                    voiceConnected: voice,
                    viewingAgents: agents,
                    otherComputerEventsOpen: true
                ), "from \(sender ?? "an unnamed computer"), voice \(voice), Agents \(agents)")
            }
        }
    }

    func testPushRegistrationStateTracksMultipleComputersAcrossFailover() {
        var state = PushRegistrationState()
        state.recordSuccess(computerID: "work-id", endpointDisplay: "192.0.2.10:7777")
        state.recordSuccess(computerID: "home-id", endpointDisplay: "198.51.100.20:7777")

        // Both computers remain registered; failing over work-id to a second IP stays registered.
        XCTAssertTrue(state.isRegistered(computerID: "work-id", endpointDisplay: "203.0.113.30:7777"))
        XCTAssertTrue(state.isRegistered(computerID: "home-id", endpointDisplay: "198.51.100.20:7777"))

        // An error on home-id does not overwrite work-id's clean status.
        state.recordNoService(computerID: "home-id", endpointDisplay: "198.51.100.20:7777")
        XCTAssertTrue(state.isRegistered(computerID: "work-id", endpointDisplay: "192.0.2.10:7777"))
        XCTAssertNil(state.error(computerID: "work-id", endpointDisplay: "192.0.2.10:7777"))
        XCTAssertFalse(state.isRegistered(computerID: "home-id", endpointDisplay: "198.51.100.20:7777"))
        XCTAssertEqual(state.error(computerID: "home-id", endpointDisplay: "198.51.100.20:7777"), "This daemon has no notification service.")

        // Unregistering work-id leaves other entries untouched.
        state.recordSuccess(computerID: "home-id", endpointDisplay: "198.51.100.20:7777")
        state.unregister(computerID: "work-id")
        XCTAssertFalse(state.isRegistered(computerID: "work-id", endpointDisplay: "192.0.2.10:7777"))
        XCTAssertTrue(state.isRegistered(computerID: "home-id", endpointDisplay: "198.51.100.20:7777"))
    }

    func testComputerModelFiresOnOnlineWhenLinkComesOnline() async {
        let network = FakeComputerNetwork()
        let clock = ManualLinkClock()
        let connection = ComputerConnection(computerID: "home", address: "home", makeRequests: { network.makeRequests($0) })
        let computer = ComputerModel(
            id: "home",
            name: "Home Mac",
            addresses: ["home"],
            certExpires: nil,
            connection: connection,
            scheduler: clock,
            demand: LinkDemand(isCurrent: true)
        )
        var onlineTransitions = 0
        computer.onOnline = { onlineTransitions += 1 }
        computer.start()
        await settle(5)
        computer.stop()

        XCTAssertEqual(onlineTransitions, 1)
    }

    func testRetractsAnsweredQuestionNotificationsAcrossComputersAndLifecycles() async {
        let model = makeModel()
        defer { model.fleet.set([]) }

        let home = PairedComputer(daemonID: "home", name: "Home Mac", addresses: ["192.0.2.10:7777"], pin: "pin_h", deviceID: "dh", pairedAt: Date())
        let work = PairedComputer(daemonID: "work", name: "Work Mac", addresses: ["198.51.100.20:7777"], pin: "pin_w", deviceID: "dw", pairedAt: Date())
        model.settings.computers.save(home, address: "192.0.2.10:7777")
        model.settings.computers.save(work, address: "198.51.100.20:7777")
        model.settings.computers.currentID = "home"
        model.settings.hasBeenConfigured = true
        model.computersChanged()
        model.endpointChanged()

        let opt = [PendingOption(index: 1, label: "Yes")]
        var delivered: [(id: String, payload: PushPayload)] = [
            ("n-home-closed", PushPayload(kind: "approval", paneID: "%1", pendingID: "q-closed", computer: "home", options: opt)),
            ("n-home-open", PushPayload(kind: "approval", paneID: "%2", pendingID: "q-open", computer: "home", options: opt)),
            ("n-home-done", PushPayload(kind: "done", paneID: "%1", computer: "home")),
            ("n-work-unknown", PushPayload(kind: "approval", paneID: "%1", pendingID: "q-closed", computer: "work", options: opt)),
            ("n-work-bg", PushPayload(kind: "approval", paneID: "%2", pendingID: "q-work-bg", computer: "work", options: opt)),
            ("n-removed", PushPayload(kind: "approval", paneID: "%1", pendingID: "q-closed", computer: "removed", options: opt)),
        ]
        var removedBatches: [[String]] = []
        let push = PushCoordinator(
            defaults: defaults,
            store: model.settings.computers,
            makeSettings: { model.settings },
            makeKeyStore: { _ in PushContentKeyStore(service: "sheepdog.tests.notif.\(UUID().uuidString)", account: "key", accessGroup: nil) },
            namesSuite: "\(suite).names.\(UUID().uuidString)",
            makeClient: { DaemonClient(endpoint: $0) },
            notifyOpenHandler: { _, _ in },
            removeDeliveredHandler: { ids in
                removedBatches.append(ids)
                delivered.removeAll { ids.contains($0.id) }
            }
        )
        push.deliveredProvider = { delivered }
        push.model = model

        // Both computers start with unknown state (`lastState == nil`): nothing is cleared.
        await settle(5)
        XCTAssertEqual(removedBatches, [])

        // App open: `home` reports `q-open` still open and `q-closed` gone; `work` is still unknown.
        let openHome = PendingAction(id: "q-open", paneID: "%2", kind: "answer_prompt", options: opt)
        model.fleet.model("home")?.accept(DaemonState(agents: [], pendingAction: openHome, questions: [openHome], voice: .init(mode: "gemini", status: "ready")))
        await settle(5)
        XCTAssertEqual(delivered.map(\.id), ["n-home-open", "n-home-done", "n-work-unknown", "n-work-bg", "n-removed"])

        // Running app: `q-open` closes on `home` (e.g. `/events` `pending.confirmed`).
        model.fleet.model("home")?.questionResolved("q-open", as: .confirmed, answer: "Yes", via: "tap")
        await settle(5)
        XCTAssertEqual(delivered.map(\.id), ["n-home-done", "n-work-unknown", "n-work-bg", "n-removed"])

        // Running in background (voice session) or reopening: `work` answers state with `q-work-bg` still open,
        // then closes `q-work-bg` while in background.
        model.enteredBackground()
        let openWork = PendingAction(id: "q-work-bg", paneID: "%2", kind: "answer_prompt", options: opt)
        model.fleet.model("work")?.accept(DaemonState(agents: [], pendingAction: openWork, questions: [openWork], voice: .init(mode: "gemini", status: "ready")))
        await settle(5)
        XCTAssertEqual(delivered.map(\.id), ["n-home-done", "n-work-bg", "n-removed"])

        model.fleet.model("work")?.accept(DaemonState(agents: [], pendingAction: nil, questions: [], voice: .init(mode: "gemini", status: "ready")))
        await settle(5)
        XCTAssertEqual(delivered.map(\.id), ["n-home-done", "n-removed"])
    }

    /// A silent push takes only its own computer's settled questions off and sets
    /// that computer's number; with the switch off it does nothing.
    func testASilentPushRemovesTheAnsweredQuestion() async throws {
        let model = makeModel()
        defer { model.fleet.set([]) }
        pairTwo(model)
        let folder = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString, isDirectory: true)
        defer { try? FileManager.default.removeItem(at: folder) }
        let numbers = NeedsYouStore(folder: folder.appendingPathComponent("numbers", isDirectory: true))
        let questions = SettledQuestions(folder: folder.appendingPathComponent("settled", isDirectory: true))
        var removed: [String] = []
        let push = PushCoordinator(
            defaults: defaults,
            store: model.settings.computers,
            makeSettings: { model.settings },
            makeKeyStore: { _ in PushContentKeyStore(service: "sheepdog.tests.notif.\(UUID().uuidString)", account: "key", accessGroup: nil) },
            namesSuite: "\(suite).names.\(UUID().uuidString)",
            numbers: numbers,
            makeClient: { DaemonClient(endpoint: $0) },
            removeDeliveredHandler: { removed += $0 }
        )
        push.deliveredProvider = {
            [
                ("work", PushPayload(kind: "approval", paneID: "%1", pendingID: "q1", computer: "work-id")),
                ("work-open", PushPayload(kind: "approval", paneID: "%2", pendingID: "q2", computer: "work-id")),
                ("home", PushPayload(kind: "approval", paneID: "%1", pendingID: "q1", computer: "home-id")),
            ]
        }
        func silent(_ computer: String) -> [AnyHashable: Any] {
            ["aps": ["content-available": 1], "sheepdog": ["kind": "settled", "pending_ids": ["q1"], "needs_you": 1, "at": 1_800_000_000_000, "computer": computer] as [String: Any]]
        }
        let off = await push.settle(silent("work-id"), isOn: false, questions: questions)
        let stranger = await push.settle(silent("not-paired"), isOn: true, questions: questions)
        XCTAssertFalse(off)
        XCTAssertFalse(stranger)
        XCTAssertEqual(removed, [])
        let done = await push.settle(silent("work-id"), isOn: true, questions: questions)
        XCTAssertTrue(done)
        XCTAssertEqual(removed, ["work"])
        XCTAssertEqual(numbers.entry("work-id")?.count, 1)
        XCTAssertNil(numbers.entry("not-paired"))
        XCTAssertTrue(questions.contains(pendingID: "q1", computer: "work-id"))
    }
}

private final class ActionRaceStub: URLProtocol {
    private static let lock = NSLock()
    nonisolated(unsafe) private static var state = (
        unreachableHosts: Set<String>(),
        answeredHosts: [String]()
    )

    static var unreachableHosts: Set<String> {
        get { lock.withLock { state.unreachableHosts } }
        set { lock.withLock { state.unreachableHosts = newValue } }
    }

    static var answeredHosts: [String] {
        lock.withLock { state.answeredHosts }
    }

    static func reset() {
        lock.withLock { state = (unreachableHosts: [], answeredHosts: []) }
    }

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }
    override func stopLoading() {}

    override func startLoading() {
        let host = request.url?.host ?? ""
        if Self.unreachableHosts.contains(host) {
            client?.urlProtocol(self, didFailWithError: URLError(.cannotConnectToHost))
            return
        }
        let path = request.url?.path ?? ""
        switch path {
        case "/api/hello":
            respond(200, [
                "name": "sheepdog",
                "version": "test",
                "auth": "token",
                "ws": "/ws",
                "audio": ["in_hz": 16000, "out_hz": 24000, "format": "pcm16"],
            ])
        case "/api/pending/answer":
            Self.lock.withLock { Self.state.answeredHosts.append(host) }
            respond(200, ["ok": true, "spoken": "Yes"])
        default:
            respond(404, ["error": "not found"])
        }
    }

    private func respond(_ status: Int, _ object: [String: Any]) {
        let response = HTTPURLResponse(
            url: request.url!,
            statusCode: status,
            httpVersion: "HTTP/1.1",
            headerFields: ["Content-Type": "application/json"]
        )!
        let data = (try? JSONSerialization.data(withJSONObject: object)) ?? Data()
        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: data)
        client?.urlProtocolDidFinishLoading(self)
    }
}
#endif
