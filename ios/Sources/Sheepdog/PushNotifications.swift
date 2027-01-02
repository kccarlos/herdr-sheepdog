import ActivityKit
import SheepdogKit
import SwiftUI
import UIKit
import UserNotifications

/// The app delegate, for the two things SwiftUI's `App` does not give: the
/// APNs device token, and a notification-center delegate set before
/// launch finishes (otherwise a cold start from a notification action
/// loses the response).
final class AppDelegate: NSObject, UIApplicationDelegate {
    func application(_ application: UIApplication, didFinishLaunchingWithOptions launchOptions: [UIApplication.LaunchOptionsKey: Any]? = nil) -> Bool {
        MainActor.assumeIsolated { PushCoordinator.shared.launched() }
        Self.useRoundedNavigationTitles()
        #if DEBUG
        if DebugLaunch.noAnimations { UIView.setAnimationsEnabled(false) }
        if let payload = DebugLaunch.tappedNotification {
            Task { await PushCoordinator.shared.handle(action: UNNotificationDefaultActionIdentifier, payload: payload, notificationID: "debug") }
        }
        #endif
        return true
    }

    /// The iPhone turns only for a screen session (`ScreenRotation`).
    func application(_ application: UIApplication, supportedInterfaceOrientationsFor window: UIWindow?) -> UIInterfaceOrientationMask {
        MainActor.assumeIsolated { ScreenRotation.orientations }
    }

    /// Brand type: navigation titles (large and inline) in SF Rounded; body
    /// text everywhere stays the default SF. `.fontDesign` on a view does
    /// not reach the bar's title, so it goes through the bar's attributes.
    static func useRoundedNavigationTitles() {
        func rounded(_ style: UIFont.TextStyle, _ weight: UIFont.Weight) -> UIFont {
            let size = UIFont.preferredFont(forTextStyle: style).pointSize
            let base = UIFont.systemFont(ofSize: size, weight: weight)
            guard let design = base.fontDescriptor.withDesign(.rounded) else { return base }
            return UIFont(descriptor: design, size: size)
        }
        let appearance = UINavigationBarAppearance()
        appearance.configureWithDefaultBackground()
        appearance.largeTitleTextAttributes = [.font: rounded(.largeTitle, .bold)]
        appearance.titleTextAttributes = [.font: rounded(.headline, .semibold)]
        let bar = UINavigationBar.appearance()
        bar.standardAppearance = appearance
        bar.compactAppearance = appearance
        bar.scrollEdgeAppearance = appearance
    }

    func application(_ application: UIApplication, didRegisterForRemoteNotificationsWithDeviceToken deviceToken: Data) {
        MainActor.assumeIsolated { PushCoordinator.shared.didRegister(deviceToken: deviceToken) }
    }

    func application(_ application: UIApplication, didFailToRegisterForRemoteNotificationsWithError error: Error) {
        MainActor.assumeIsolated { PushCoordinator.shared.didFailToRegister(error) }
    }

    /// A silent push (`SilentPush`): iOS woke the app, or it runs.
    func application(_ application: UIApplication, didReceiveRemoteNotification userInfo: [AnyHashable: Any],
                     fetchCompletionHandler completionHandler: @escaping (UIBackgroundFetchResult) -> Void) {
        Task { @MainActor in completionHandler(await PushCoordinator.shared.settle(userInfo) ? .newData : .noData) }
    }

    /// Swiped away from the app switcher: take the Live Activity and the
    /// Now Playing entry with it (the next launch ends any it missed).
    func applicationWillTerminate(_ application: UIApplication) {
        MainActor.assumeIsolated { PushCoordinator.shared.model?.away.tearDown() }
    }
}

/// Phone notifications: asks for permission after the first successful
/// connection (not on first launch), registers with APNs, hands the device
/// token to the daemon (`POST /api/push/register`) and keeps it there
/// across token and address changes, answers Approve / Decline from the
/// notification through `POST /api/pending/answer`, and opens the agent's
/// Agents card on a tap. While the session is live in the foreground the
/// banner is suppressed — the app already shows the card.
@MainActor
@Observable
final class PushCoordinator: NSObject, UNUserNotificationCenterDelegate {
    static let shared = PushCoordinator()

    /// The screen, once SwiftUI has built it (nil during a background launch
    /// for a notification action).
    @ObservationIgnored weak var model: SessionViewModel? {
        didSet {
            applyPendingTap()
            model?.onQuestionsChanged = { [weak self] id, closed in
                self?.reconcileQuestions(computerID: id, closedID: closed)
                self?.countNeedsYou(id)
            }
            if model !== oldValue { for c in model?.fleet.models ?? [] where c.lastState != nil { reconcileQuestions(computerID: c.id); countNeedsYou(c.id) } }
        }
    }

    private(set) var authorization: UNAuthorizationStatus = .notDetermined
    /// The device token (hex), once APNs gave one.
    private(set) var deviceToken: String?
    /// Per-computer registration state and errors.
    private var registrationState = PushRegistrationState()
    private var apnsError: String?
    var registrationError: String? {
        if let apnsError { return apnsError }
        let endpoint = makeSettings().endpoint
        return registrationState.error(computerID: store.currentID, endpointDisplay: endpoint?.display ?? "")
    }
    /// `GET /api/push/status` of the current daemon.
    private(set) var daemonStatus: PushStatus?
    private(set) var daemonStatusError: String?
    /// The same of every computer that answered, by its id ("" without one).
    private var statuses: [String: PushStatus] = [:]

    private let defaults: UserDefaults
    private let store: ComputerStore
    private let makeSettings: () -> SettingsStore
    private let makeKeyStore: (String?) -> PushContentKeyStore
    private let namesSuite: String
    private let numbers: NeedsYouStore
    private let makeClient: @Sendable (DaemonEndpoint) -> DaemonClient
    private let notifyOpenHandler: ((PushPayload, String) async -> Void)?
    private let removeDeliveredHandler: (([String]) -> Void)?
    @ObservationIgnored var deliveredProvider: (() async -> [(id: String, payload: PushPayload)])?
    /// The Lock Screen banner's push tokens, for the current computer.
    @ObservationIgnored private(set) lazy var banner = BannerTokens(
        computer: { [store, makeSettings] in makeSettings().endpoint == nil ? nil : store.currentID ?? "" },
        device: { [store] in store.computer($0)?.deviceID },
        allowed: { [makeSettings] in makeSettings().waitingBanner && ActivityAuthorizationInfo().areActivitiesEnabled },
        defaults: defaults,
        send: { [weak self] id, call in try await self?.tell(id, call) }
    )
    private var center: UNUserNotificationCenter { UNUserNotificationCenter.current() }
    /// The last tap's destination, until the screen is there to show it.
    @ObservationIgnored private var pendingTap: ((SessionViewModel) -> Void)?
    @ObservationIgnored private var targetEpochs: [String: Int] = [:]
    @ObservationIgnored private var statusEpoch = 0

    private func epochKey(for id: String?) -> String { id ?? "_bare" }

    private func bumpTargetEpoch(for id: String?) {
        let key = epochKey(for: id)
        targetEpochs[key, default: 0] &+= 1
    }

    private func bumpAllTargetEpochs() {
        for key in Array(targetEpochs.keys) { targetEpochs[key, default: 0] &+= 1 }
        targetEpochs["_bare", default: 0] &+= 1
        for id in store.ids { targetEpochs[id, default: 0] &+= 1 }
    }

    private func isTargetStillValid(id: String?, endpoint: DaemonEndpoint) -> Bool {
        if let id {
            return store.computer(id) != nil
        }
        return store.count == 0 && makeSettings().endpoint?.display == endpoint.display
    }

    private enum Key {
        static let token = "push.deviceToken"
        static let registeredTargets = "push.registeredTargets"
        static let asked = "push.askedPermission"
    }

    /// Debug builds talk to APNs' sandbox, TestFlight and App Store builds
    /// to production — from the Info.plist key project.yml sets per
    /// configuration, the same split as the `aps-environment` entitlement.
    static let environment = PushEnvironment(infoValue: Bundle.main.object(forInfoDictionaryKey: "SheepdogPushEnvironment") as? String)

    override private convenience init() {
        let rootStore = PushContentKeyStore()
        self.init(
            defaults: .standard,
            store: .shared,
            makeSettings: { SettingsStore() },
            makeKeyStore: { id in id.map { PushContentKeyStore.forComputer($0) } ?? rootStore },
            namesSuite: PushContentKeyStore.appGroup,
            makeClient: { DaemonClient(endpoint: $0) }
        )
    }

    init(
        defaults: UserDefaults,
        store: ComputerStore,
        makeSettings: @escaping () -> SettingsStore,
        makeKeyStore: @escaping (String?) -> PushContentKeyStore,
        namesSuite: String,
        numbers: NeedsYouStore = NeedsYouStore(),
        makeClient: @escaping @Sendable (DaemonEndpoint) -> DaemonClient,
        notifyOpenHandler: ((PushPayload, String) async -> Void)? = nil,
        removeDeliveredHandler: (([String]) -> Void)? = nil,
        initialDeviceToken: String? = nil
    ) {
        self.defaults = defaults
        self.store = store
        self.makeSettings = makeSettings
        self.makeKeyStore = makeKeyStore
        self.namesSuite = namesSuite
        self.numbers = numbers
        self.makeClient = makeClient
        self.notifyOpenHandler = notifyOpenHandler
        self.removeDeliveredHandler = removeDeliveredHandler
        super.init()
        if let initialDeviceToken {
            defaults.set(initialDeviceToken, forKey: Key.token)
        }
        deviceToken = defaults.string(forKey: Key.token)
        registrationState = PushRegistrationState(registeredTargets: Set(defaults.stringArray(forKey: Key.registeredTargets) ?? []))
    }

    private func persistRegistrationTargets() {
        if registrationState.registeredTargets.isEmpty {
            defaults.removeObject(forKey: Key.registeredTargets)
        } else {
            defaults.set(Array(registrationState.registeredTargets).sorted(), forKey: Key.registeredTargets)
        }
    }

    // MARK: - Launch and permission

    func launched() {
        center.delegate = self
        makeKeyStore(nil).syncCopies(computers: targets().map(\.id))
        let approve = UNNotificationAction(identifier: PushActions.approve, title: "Approve", options: [.authenticationRequired])
        // Approve and Decline both ask for the passcode here, and only here:
        // the keys are readable after the first unlock on purpose
        // (`DeviceKey`, `ComputerStore.shared`), so without
        // `.authenticationRequired` anyone holding a locked phone could
        // answer. Never remove it.
        let decline = UNNotificationAction(identifier: PushActions.decline, title: "Decline", options: [.authenticationRequired, .destructive])
        let approval = UNNotificationCategory(identifier: PushActions.approvalCategory, actions: [approve, decline], intentIdentifiers: [], options: [])
        let agent = UNNotificationCategory(identifier: PushActions.agentCategory, actions: [], intentIdentifiers: [], options: [])
        center.setNotificationCategories([approval, agent])
        VoiceLiveActivity.shared.onPushToken = { [weak self] in self?.banner.banner = $0 }
        VoiceLiveActivity.shared.mayWait = { [weak self] in self?.mayShowWaiting ?? false }
        VoiceLiveActivity.shared.observe()
        Task { await refreshAuthorization() }
        watchStartToken(issued: Activity<VoiceSessionAttributes>.pushToStartToken)
    }

    /// `issued`: the token iOS gave before this launch, which the updates
    /// need not repeat.
    func watchStartToken(issued: Data?) {
        if let issued { banner.startToken = PushToken.hex(issued) }
        Task {
            for await token in Activity<VoiceSessionAttributes>.pushToStartTokenUpdates { banner.startToken = PushToken.hex(token) }
        }
    }

    /// Settings ▸ Notifications: a banner when an agent waits.
    var showsWaitingBanner: Bool {
        get { makeSettings().waitingBanner }
        set {
            makeSettings().waitingBanner = newValue
            if !newValue { VoiceLiveActivity.shared.endWaiting() }
            banner.changed()
        }
    }

    /// Settings ▸ Notifications: also when an agent finishes. Every computer is
    /// told at once; one that is away is told when it is back, as it no
    /// longer counts as registered.
    var notifiesFinishes: Bool {
        get { makeSettings().notifiesFinishes }
        set {
            makeSettings().notifiesFinishes = newValue
            registrationState.reset()
            Task { await register() }
        }
    }

    /// Settings ▸ Notifications ▸ When I'm at the computer: alerts wait a
    /// little. Told to every computer as `notifiesFinishes` is.
    var waitsAtComputer: Bool {
        get { makeSettings().waitsAtComputer }
        set {
            makeSettings().waitsAtComputer = newValue
            registrationState.reset()
            Task { await register() }
        }
    }

    var offersAwayChoice: Bool { AwayChoice.isOffered(Array(statuses.values)) }

    /// The computers on which waiting changes nothing, one line each.
    var awayNotes: [String] {
        AwayChoice.notes(store.computers.map { (name: $0.displayName, status: statuses[$0.daemonID]) })
    }

    /// Asks every computer, each on its own: one that is away holds up no other.
    func loadStatuses() {
        for target in targets() {
            Task {
                guard let status = try? await onComputer(target.id, endpoint: target.endpoint, { try await $0.pushStatus() }) else { return }
                statuses[target.id ?? ""] = status
            }
        }
    }

    var mayShowWaiting: Bool { showsWaitingBanner && makeSettings().endpoint != nil }

    private func tell(_ id: String, _ call: BannerCall) async throws {
        let paired = id.isEmpty ? nil : id
        guard let endpoint = paired.map({ store.endpoint(for: $0) }) ?? makeSettings().endpoint else { return }
        try await onComputer(paired, endpoint: endpoint) { client -> Void in
            switch call {
            case let .allowStart(token): try await client.allowBannerStart(token: token, environment: PushCoordinator.environment)
            case .forbidStart: try await client.forbidBannerStart()
            case let .banner(token, waitingOnly): try await client.registerLiveActivity(token: token, environment: PushCoordinator.environment, waitingOnly: waitingOnly)
            case .noBanner: try await client.endLiveActivity()
            }
        }
    }

    /// The session opened: the moment the app has proved it can reach the
    /// daemon. Asks once per install, and only when this daemon can send
    /// notifications at all (`/api/push/status` enabled): a daemon without
    /// an APNs key from the team that signed this app can never deliver
    /// one, so asking would promise something that cannot happen.
    func sessionConnected() {
        Task {
            await refreshAuthorization()
            switch authorization {
            case .authorized, .provisional, .ephemeral:
                if deviceToken != nil {
                    let current = makeSettings().endpoint
                    if let current, !registrationState.isRegistered(computerID: store.currentID, endpointDisplay: current.display) {
                        await register()
                    }
                }
                return
            case .notDetermined:
                break
            default:
                return
            }
            guard !defaults.bool(forKey: Key.asked) else { return }
            await loadDaemonStatus()
            guard PushPolicy.shouldAskPermission(daemon: daemonStatus) else { return }
            defaults.set(true, forKey: Key.asked)
            guard await model?.ask(.notifications) ?? true else { return }
            let granted = (try? await center.requestAuthorization(options: [.alert, .sound, .badge])) ?? false
            await refreshAuthorization()
            if granted { UIApplication.shared.registerForRemoteNotifications() }
        }
    }

    /// Retries push registration when a computer's link transitions `.online`
    /// after being unreachable on launch.
    func computerCameOnline(id: String?, endpoint: DaemonEndpoint?) {
        banner.changed()
        guard deviceToken != nil, let endpoint else { return }
        switch authorization {
        case .authorized, .provisional, .ephemeral:
            guard !registrationState.isRegistered(computerID: id, endpointDisplay: endpoint.display) else { return }
            Task { await registerTarget(id: id, endpoint: endpoint) }
        default:
            break
        }
    }

    /// On launch and on every return to the foreground: register again
    /// when allowed (Apple's advice: the token can change), and take the
    /// device off the daemon when notifications were turned off.
    func refreshAuthorization() async {
        banner.changed()
        tidyNumber()
        let settings = await center.notificationSettings()
        authorization = settings.authorizationStatus
        switch settings.authorizationStatus {
        case .authorized, .provisional, .ephemeral:
            UIApplication.shared.registerForRemoteNotifications()
        case .denied:
            if let token = deviceToken {
                await unregisterEverywhere(token: token)
                forgetToken()
            }
        case .notDetermined:
            break
        @unknown default:
            break
        }
    }

    // MARK: - Token

    func didRegister(deviceToken data: Data) {
        let hex = PushToken.hex(data)
        let previous = deviceToken
        deviceToken = hex
        defaults.set(hex, forKey: Key.token)
        apnsError = nil
        if previous != hex { bumpAllTargetEpochs() }
        Task {
            // A new token replaces the old one on every computer.
            if let previous, previous != hex { await unregisterEverywhere(token: previous) }
            await register()
        }
    }

    func didFailToRegister(_ error: Error) {
        apnsError = "APNs refused: \(error.plainWords)"
    }

    /// The computers or the address changed: register again with every
    /// computer (each keeps its own registration and content key). With
    /// nothing paired, the keys go.
    func endpointChanged(from old: DaemonEndpoint?) {
        banner.changed()
        let current = makeSettings().endpoint
        if current == nil { VoiceLiveActivity.shared.endWaiting() }
        let sameCurrent = old.map { current.map(ConversationCache.key(for:)) == ConversationCache.key(for: $0) } ?? (current == nil)
        if !sameCurrent || current == nil {
            daemonStatus = nil
            daemonStatusError = nil
            statusEpoch &+= 1
        }
        guard deviceToken != nil else {
            if current == nil {
                bumpAllTargetEpochs()
                removeAllKeys()
                registrationState.reset()
                persistRegistrationTargets()
            }
            writeNames()
            return
        }
        Task { await register() }
    }

    /// Where the token goes: every paired computer by its id, or the bare
    /// loopback address of the tests (nil id).
    private func targets() -> [(id: String?, endpoint: DaemonEndpoint)] {
        let paired = store.ids.compactMap { id in store.endpoint(for: id).map { (id: Optional(id), endpoint: $0) } }
        if !paired.isEmpty { return paired }
        return makeSettings().endpoint.map { [(id: nil, endpoint: $0)] } ?? []
    }

    /// A request to one computer through its runtime, on the address its
    /// link uses now (not the stored preferred one). Before the models
    /// exist (a launch, a notification action that woke the app) it goes
    /// straight to the stored endpoint.
    private func onComputer<T>(_ id: String?, endpoint: DaemonEndpoint, _ body: @escaping @Sendable (DaemonClient) async throws -> T) async throws -> T {
        if let fleet = model?.fleet, let computer = id.flatMap({ fleet.model($0) }) ?? (id == nil ? fleet.current : nil) {
            return try await computer.request(as: DaemonClient.self, body)
        }
        let client = makeClient(endpoint)
        defer { client.invalidate() }
        return try await body(client)
    }

    private func keys(for id: String?) -> PushContentKeyStore {
        makeKeyStore(id)
    }

    /// Registers one computer or bare endpoint and updates `registrationState`.
    private func registerTarget(id: String?, endpoint: DaemonEndpoint) async {
        guard let token = deviceToken else { return }
        let key = epochKey(for: id)
        let epoch = targetEpochs[key, default: 0]
        do {
            let registration = PushRegistration(token: token, environment: Self.environment, device: UIDevice.current.name, finishes: makeSettings().notifiesFinishes,
                                                silent: SilentPush.isOn ? true : nil, when: makeSettings().waitsAtComputer ? .away : nil)
            let answer = try await onComputer(id, endpoint: endpoint) { try await $0.registerPushDevice(registration) }
            guard deviceToken == token,
                  targetEpochs[key, default: 0] == epoch,
                  isTargetStillValid(id: id, endpoint: endpoint)
            else { return }
            if let contentKey = answer?.contentKey {
                keys(for: id).store(base64: contentKey)
            } else {
                keys(for: id).remove()
            }
            if answer != nil {
                registrationState.recordSuccess(computerID: id, endpointDisplay: endpoint.display)
            } else {
                registrationState.recordNoService(computerID: id, endpointDisplay: endpoint.display)
            }
            persistRegistrationTargets()
        } catch let error as DaemonError {
            guard deviceToken == token,
                  targetEpochs[key, default: 0] == epoch,
                  isTargetStillValid(id: id, endpoint: endpoint)
            else { return }
            registrationState.recordError(error.message, computerID: id, endpointDisplay: endpoint.display)
        } catch {
            guard deviceToken == token,
                  targetEpochs[key, default: 0] == epoch,
                  isTargetStillValid(id: id, endpoint: endpoint)
            else { return }
            registrationState.recordError(error.plainWords, computerID: id, endpointDisplay: endpoint.display)
        }
    }

    /// `POST /api/push/register` to every paired computer. Idempotent on
    /// the daemon, so it is sent on every launch with a token. Each
    /// answer's content key replaces that computer's stored one; a
    /// computer without a push service leaves no key behind.
    func register() async {
        writeNames()
        let targets = targets()
        guard !targets.isEmpty else {
            bumpAllTargetEpochs()
            removeAllKeys()
            registrationState.reset()
            persistRegistrationTargets()
            return
        }
        guard deviceToken != nil else { return }
        for target in targets {
            await registerTarget(id: target.id, endpoint: target.endpoint)
        }
        // The one key from before several computers.
        if targets.contains(where: { $0.id != nil }) { keys(for: nil).remove() }
        await loadDaemonStatus()
    }

    /// Takes the token off one computer (Remove), with that computer's key.
    func unregister(computer id: String) async {
        bumpTargetEpoch(for: id)
        if store.currentID == id || store.currentID == nil {
            daemonStatus = nil
            daemonStatusError = nil
            statusEpoch &+= 1
        }
        keys(for: id).remove()
        statuses[id] = nil
        tidyNumber(without: id)
        registrationState.unregister(computerID: id)
        persistRegistrationTargets()
        guard let token = deviceToken, let endpoint = store.endpoint(for: id) else { return }
        _ = try? await onComputer(id, endpoint: endpoint) { try await $0.unregisterPush(token: token) }
    }

    /// Takes the token off every computer, with their keys.
    private func unregisterEverywhere(token: String) async {
        bumpAllTargetEpochs()
        for target in targets() {
            keys(for: target.id).remove()
            _ = try? await onComputer(target.id, endpoint: target.endpoint) { try await $0.unregisterPush(token: token) }
        }
        registrationState.reset()
        persistRegistrationTargets()
    }

    private func removeAllKeys() {
        keys(for: nil).remove()
        for id in store.ids { keys(for: id).remove() }
    }

    /// The names the extension adds to alerts, only with several computers.
    func writeNames() {
        let computers = store.computers
        PushComputerNames.write(Dictionary(computers.map { ($0.daemonID, $0.displayName) }, uniquingKeysWith: { a, _ in a }), suite: namesSuite)
    }

    private func forgetToken() {
        bumpAllTargetEpochs()
        daemonStatus = nil
        daemonStatusError = nil
        statusEpoch &+= 1
        removeAllKeys()
        registrationState.reset()
        persistRegistrationTargets()
        deviceToken = nil
        defaults.removeObject(forKey: Key.token)
    }

    func loadDaemonStatus() async {
        guard let endpoint = makeSettings().endpoint else {
            daemonStatus = nil
            daemonStatusError = nil
            return
        }
        let targetID = store.currentID
        let targetKey = ConversationCache.key(for: endpoint)
        statusEpoch &+= 1
        let epoch = statusEpoch
        do {
            let status = try await onComputer(targetID, endpoint: endpoint) { try await $0.pushStatus() }
            guard statusEpoch == epoch,
                  store.currentID == targetID,
                  makeSettings().endpoint.map(ConversationCache.key(for:)) == targetKey
            else { return }
            daemonStatus = status
            daemonStatusError = nil
        } catch let error as DaemonError {
            guard statusEpoch == epoch,
                  store.currentID == targetID,
                  makeSettings().endpoint.map(ConversationCache.key(for:)) == targetKey
            else { return }
            daemonStatusError = error.message
        } catch {
            guard statusEpoch == epoch,
                  store.currentID == targetID,
                  makeSettings().endpoint.map(ConversationCache.key(for:)) == targetKey
            else { return }
            daemonStatusError = error.plainWords
        }
    }

    /// One line for Settings: is this phone registered with this daemon.
    var phoneLine: String {
        switch authorization {
        case .denied: return "Off in iOS Settings"
        case .notDetermined: return daemonStatus?.canSend == true ? "Asked after the first connection" : "Not needed yet"
        default: break
        }
        if let error = registrationError { return error }
        guard deviceToken != nil else { return "Waiting for Apple" }
        if let endpoint = makeSettings().endpoint,
           registrationState.isRegistered(computerID: store.currentID, endpointDisplay: endpoint.display) {
            return "Registered"
        }
        return "Not registered yet"
    }

    // MARK: - UNUserNotificationCenterDelegate

    // The completion-handler forms, called back on the main thread: UIKit
    // asserts when they come from another thread, and the async forms'
    // thunk called them from wherever the method finished (a tap from the
    // lock screen crashed on it).
    nonisolated func userNotificationCenter(_ center: UNUserNotificationCenter, willPresent notification: UNNotification,
                                            withCompletionHandler completionHandler: @escaping (UNNotificationPresentationOptions) -> Void) {
        let payload = PushPayload(userInfo: notification.request.content.userInfo)
        Task { @MainActor in
            // Suppress only when the target computer's live stream / screen
            // or voice already shows this update in the foreground.
            let isShown = model?.showsProject(of: payload) ?? model?.shouldSuppressForegroundPush(payload) ?? false
            completionHandler(isShown ? [] : [.banner, .list, .sound])
        }
    }

    nonisolated func userNotificationCenter(_ center: UNUserNotificationCenter, didReceive response: UNNotificationResponse,
                                            withCompletionHandler completionHandler: @escaping () -> Void) {
        let payload = PushPayload(userInfo: response.notification.request.content.userInfo)
        let action = response.actionIdentifier
        let identifier = response.notification.request.identifier
        Task { @MainActor in
            if let payload { await handle(action: action, payload: payload, notificationID: identifier) }
            completionHandler()
        }
    }

    func handle(action: String, payload: PushPayload, notificationID: String) async {
        guard let answer = PushActions.answer(actionIdentifier: action, payload: payload) else {
            if action == PushActions.approve || action == PushActions.decline {
                // Nothing that action can mean for this prompt: let the
                // user answer it on the card.
                await notifyOpenInstead(payload, reason: "Open Sheepdog to answer this one.")
            } else if action != UNNotificationDismissActionIdentifier {
                if let plan = payload.planID {
                    pendingTap = { $0.openPlan(plan, computerID: payload.computer) }
                    applyPendingTap()
                } else if let project = payload.projectID {
                    pendingTap = { $0.openProject(project, computerID: payload.computer) }
                    applyPendingTap()
                } else {
                    focus(AgentFocus(computerID: payload.computer, paneID: payload.paneID))
                }
            }
            return
        }
        // Answered strictly on the computer that asked; never guessed or
        // routed to whatever computer happens to be current now.
        let target = PushActionTarget.resolve(
            payload: payload,
            store: store,
            bareEndpoint: store.count == 0 ? makeSettings().endpoint : nil,
            interface: model?.fleet.path.interface
        )
        let targetID: String?
        let candidates: [DaemonEndpoint]
        switch target {
        case let .refused(reason):
            await notifyOpenInstead(payload, reason: reason)
            return
        case let .paired(id, endpoints):
            targetID = id
            candidates = endpoints
        case let .bare(endpoint):
            targetID = nil
            candidates = [endpoint]
        }
        let task = UIApplication.shared.beginBackgroundTask(withName: "answer approval")
        defer { UIApplication.shared.endBackgroundTask(task) }
        let pendingID = answer.pendingID
        let option = answer.option.index
        do {
            if let computer = targetID.flatMap({ model?.fleet.model($0) }) ?? (targetID == nil && store.count == 0 ? model?.fleet.current : nil) {
                // The running app: through the question's phase on its
                // computer, under the question's own key, so its cards show
                // it on its way and a tap on one joins this answer instead
                // of sending a second.
                try await computer.answerFromNotification(question: pendingID, option: answer.option)
            } else {
                let winner = try await PushActions.answerPending(id: pendingID, option: option, endpoints: candidates, makeClient: makeClient)
                if let targetID, candidates.count > 1 {
                    store.recordRaceWinner(winner.display, for: targetID, interface: model?.fleet.path.interface)
                }
            }
            if let removeDeliveredHandler {
                removeDeliveredHandler([notificationID])
            } else {
                center.removeDeliveredNotifications(withIdentifiers: [notificationID])
            }
            Task { await model?.refreshState(quiet: true) }
        } catch DaemonError.pendingGone {
            await notifyOpenInstead(payload, reason: ApprovalFlow.goneMessage + " Open Sheepdog to see where things are.")
        } catch let error as DaemonError {
            await notifyOpenInstead(payload, reason: "Couldn't answer: \(error.message)")
        } catch {
            await notifyOpenInstead(payload, reason: "Couldn't answer: \(error.plainWords)")
        }
    }

    /// An action cannot bring the app forward from the background, so a
    /// stale or failed answer leaves a notification whose tap opens the
    /// agent's card instead.
    private func notifyOpenInstead(_ payload: PushPayload, reason: String) async {
        if let notifyOpenHandler {
            await notifyOpenHandler(payload, reason)
            return
        }
        let content = UNMutableNotificationContent()
        content.title = payload.agent ?? "Sheepdog"
        content.body = reason
        content.threadIdentifier = payload.paneID
        content.categoryIdentifier = PushActions.agentCategory
        content.userInfo = payload.openInsteadUserInfo()
        let request = UNNotificationRequest(identifier: "open-\(payload.pendingID ?? payload.paneID)", content: content, trigger: nil)
        try? await center.add(request)
    }

    /// A tap on a notification: the app on that agent's Agents card.
    func focus(_ target: AgentFocus) {
        pendingTap = target.paneID.isEmpty ? nil : { $0.focusAgent(target) }
        applyPendingTap()
    }

    func focus(paneID: String) {
        focus(AgentFocus(paneID: paneID))
    }

    private func applyPendingTap() {
        guard let model, let tap = pendingTap else { return }
        pendingTap = nil
        tap(model)
    }

    // MARK: - The number on the icon

    /// What this computer shows under Needs you now, as the app sees it.
    private func countNeedsYou(_ id: String) {
        guard let c = model?.fleet.models.first(where: { $0.id == id }), c.lastState != nil, store.computer(id) != nil else { return }
        if numbers.see(c.needsYouCount, computer: id) { showNumber() }
    }

    /// Drops the computers that are not paired any more, and with `removed` one
    /// that is about to go. While the phone is locked the pairings may not be
    /// readable: no change then.
    private func tidyNumber(without removed: String? = nil) {
        if UIApplication.shared.isProtectedDataAvailable { numbers.keep(computers: Set(store.ids).subtracting([removed].compactMap { $0 })) }
        showNumber()
    }

    private func showNumber() {
        center.setBadgeCount(numbers.total(), withCompletionHandler: nil)
    }

    // MARK: - A question that was answered

    /// Takes the alerts of settled questions off the phone. False when `userInfo`
    /// is no such push.
    func settle(_ userInfo: [AnyHashable: Any], isOn: Bool = SilentPush.isOn, questions: SettledQuestions = SettledQuestions()) async -> Bool {
        guard isOn, let push = SettledPush(userInfo: userInfo, keys: makeKeyStore(nil).allKeys()), store.computer(push.computer) != nil else { return false }
        questions.add(push) // first: an alert can come while the others are read
        if numbers.record(push.needsYou, at: push.at, computer: push.computer) { showNumber() }
        removeDelivered(await delivered().filter { push.settles(pendingID: $0.payload.pendingID, computer: $0.payload.computer) }.map { $0.id })
        return true
    }

    private func delivered() async -> [(id: String, payload: PushPayload)] {
        if let deliveredProvider { return await deliveredProvider() }
        return await center.deliveredNotifications().compactMap { n in PushPayload(userInfo: n.request.content.userInfo).map { (n.request.identifier, $0) } }
    }

    private func removeDelivered(_ ids: [String]) {
        guard !ids.isEmpty else { return }
        if let removeDeliveredHandler { removeDeliveredHandler(ids) } else { center.removeDeliveredNotifications(withIdentifiers: ids) }
    }

    func reconcileQuestions(computerID: String, closedID: String? = nil) {
        Task {
            let list = await delivered()
            guard let c = model?.fleet.models.first(where: { $0.id == computerID }), closedID != nil || c.lastState != nil else { return }
            let open = Set(c.questions.map(\.id)).union(c.approval?.isSettled == false ? [c.approval!.pending.id] : [])
            let ids = PushPolicy.closedQuestionNotificationIDs(in: list, computerID: computerID, pairedComputerIDs: Set(store.ids), open: open, closedID: closedID)
            removeDelivered(ids)
        }
    }
}

/// Settings ▸ Models: whether notifications reach this phone.
struct NotificationsSection: View {
    let push: PushCoordinator
    @State private var waitingBanner = true
    @State private var finishes = false
    @State private var waits = false

    var body: some View {
        Section {
            LabeledContent("This phone", value: push.phoneLine)
                .accessibilityIdentifier("push.phone")
            LabeledContent("Daemon", value: push.daemonStatus?.summary ?? push.daemonStatusError ?? "—")
                .accessibilityIdentifier("push.daemon")
            if push.authorization == .denied {
                Button("Open iOS Settings") {
                    if let url = URL(string: UIApplication.openNotificationSettingsURLString) {
                        UIApplication.shared.open(url)
                    }
                }
            }
        } header: {
            Text("Notifications")
        } footer: {
            Text(PushPolicy.explanation(daemon: push.daemonStatus))
        }
        .task {
            push.loadStatuses()
            await push.loadDaemonStatus()
        }
        if push.daemonStatus?.finishChoice == true {
            Section {
                TwoAnswers(first: "When an agent needs me or fails", second: "Also when an agent finishes", isSecond: $finishes)
                    .accessibilityIdentifier("push.finishes")
                    .onAppear { finishes = push.notifiesFinishes }
                    .onChange(of: finishes) { _, on in if on != push.notifiesFinishes { push.notifiesFinishes = on } }
            } header: {
                Text("Notify me")
            } footer: {
                Text("An agent fails when it stops on an error, hits its usage limit or exits while it was busy. A finish comes after a few quiet seconds, and several together come as one. You always hear about the work you asked for yourself. This goes for all your computers.")
            }
        }
        if push.offersAwayChoice {
            Section {
                TwoAnswers(first: "Notify me anyway", second: "Wait a little, or until I leave", isSecond: $waits)
                    .accessibilityIdentifier("push.away")
                    .onAppear { waits = push.waitsAtComputer }
                    .onChange(of: waits) { _, on in if on != push.waitsAtComputer { push.waitsAtComputer = on } }
            } header: {
                Text("When I'm at the computer")
            } footer: {
                VStack(alignment: .leading, spacing: 10) {
                    Text("This is about the computer the agent runs on: unlocked, and used in the last 3 minutes. A question still comes after 2 minutes, a finish after 15.")
                    if waits {
                        ForEach(push.awayNotes, id: \.self) { note in
                            Label(note, systemImage: "desktopcomputer").font(.subheadline).foregroundStyle(Theme.ink)
                        }
                    }
                }
            }
        }
        Section {
            Toggle("Show on the Lock Screen when an agent waits", isOn: $waitingBanner)
                .accessibilityIdentifier("push.waitingBanner")
                .onAppear { waitingBanner = push.showsWaitingBanner }
                .onChange(of: waitingBanner) { _, on in if on != push.showsWaitingBanner { push.showsWaitingBanner = on } }
        } footer: {
            Text("With the app closed, a banner shows who is waiting on the Lock Screen and in the Dynamic Island until you answer. The first time, tap Always Allow on the banner, so that it can update and go away. Your computer needs a Sheepdog version that can do this, and Live Activities must be on in iOS Settings ▸ Sheepdog.")
        }
    }
}

/// Two answers, one of them chosen. Not an inline `Picker`: its ✓ has the app's tint whatever one sets,
/// and orange means that an agent needs the user.
private struct TwoAnswers: View {
    let first: LocalizedStringKey
    let second: LocalizedStringKey
    @Binding var isSecond: Bool

    var body: some View {
        row(first, chosen: !isSecond) { isSecond = false }
        row(second, chosen: isSecond) { isSecond = true }
    }

    private func row(_ words: LocalizedStringKey, chosen: Bool, choose: @escaping () -> Void) -> some View {
        Button(action: choose) {
            HStack(spacing: 12) {
                Text(words).frame(maxWidth: .infinity, alignment: .leading)
                Image(systemName: "checkmark").fontWeight(.medium).opacity(chosen ? 1 : 0).accessibilityHidden(true)
            }
            .foregroundStyle(Theme.ink)
            .contentShape(Rectangle())
        }
        .accessibilityAddTraits(chosen ? .isSelected : [])
    }
}
