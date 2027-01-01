import AVFoundation
import SheepdogKit
import SwiftUI

/// Where a call is shown beside the page (`VoiceCallPlace.resolve`).
enum VoiceCallPlace: Equatable {
    /// iPhone, and an iPad window as narrow: large over everything, or a row.
    case phone
    /// iPad without room for a column: the same, but its pages stay after a call.
    case row
    /// iPad: a column of its own; the page stands beside it.
    case column

    static let columnWidth: CGFloat = 350
    /// What the page keeps at least.
    static let pageWidth: CGFloat = 480
    /// The row's widest.
    static let rowWidth: CGFloat = 416

    /// On iPad, for a window this wide. Upright there is no column, as for the
    /// projects' side column.
    static func resolve(width: CGFloat, portrait: Bool, sidebarBeside: Bool) -> VoiceCallPlace {
        guard !portrait else { return .row }
        let page = width - columnWidth - (sidebarBeside ? CapsuleFrame.sidebarWidth : 0)
        return page >= pageWidth ? .column : .row
    }
}

/// The voice call to an agent: runs `VoiceCallCore` between the daemon, the
/// voice (`VoiceEngine`) and the screens. `SessionViewModel` hands it the
/// socket's events; it owns the way in (`start`), the sheets before a call and
/// what an end does.
@MainActor
@Observable
final class VoiceCallModel {
    @ObservationIgnored weak var session: SessionViewModel?
    private(set) var core = VoiceCallCore()
    /// The agent whose button was tapped, while the agreement is looked up.
    private(set) var checking: String?
    /// Agree was tapped and the computer has not answered.
    private(set) var agreeing = false
    private(set) var agreeError: String?
    /// Where this app shows the call. Set by the window that holds the voice.
    var place: VoiceCallPlace = .phone {
        didSet { if place != oldValue { pagesChanged() } }
    }

    /// The request for the call is out.
    @ObservationIgnored private var requested = false
    /// Counts the taps: an answer to the permission question can come after
    /// another tap.
    @ObservationIgnored private var attempt = 0
    /// Until the request is out: nobody waits for a voice that does not connect.
    @ObservationIgnored private var connecting: Task<Void, Never>?
    /// The person agreed just now: a refusal for want of a line is then news,
    /// not an error.
    @ObservationIgnored private var justAgreed = false
    /// The agents' pages on screen.
    private var pages: [UUID: VoiceCallPage] = [:]
    @ObservationIgnored private var inFront = InFront()
    /// Who spoke at the last event.
    @ObservationIgnored private var heard = Heard()
    /// The computer the call is on.
    @ObservationIgnored private var computerID = ""
    @ObservationIgnored private var patience: Task<Void, Never>?
    /// "Shop tests needs you.", said when nobody speaks.
    @ObservationIgnored private var unsaid: String?
    @ObservationIgnored private let now: () -> Date
    @ObservationIgnored private let sounds: VoiceCallSounds

    private struct InFront: Equatable {
        var asks = false
        var coveredByLarge = true
    }

    private struct Heard: Equatable {
        var agent = false
        var person = false
    }

    init(now: @escaping () -> Date = { Date() }) {
        self.now = now
        sounds = VoiceCallSounds()
    }

    // MARK: - What the screens show

    var look: VoiceCallLook {
        VoiceCallLook(core, muted: session?.voice.isMuted ?? false, agentSpeaks: session?.voice.isHeard ?? false,
                      audio: session?.voice.callAudio ?? .runs)
    }

    /// The call as a row: always there while the large one is not.
    var showsRow: Bool { core.isActive && !core.large && place != .column }

    /// Whether this agent can be talked to. Nil: show nothing (no voice of its
    /// own, the demo, or a call is on).
    func offer(_ agent: Agent, computer: String?) -> VoiceCallOffer? {
        guard let session, !session.isDemo, !core.isActive, let offer = agent.call else { return nil }
        if let computer, computer != session.currentComputerID {
            return VoiceCallOffer(can: false, reason: .otherComputer, why: VoiceCallRefusal.otherComputer.text)
        }
        return offer
    }

    /// This agent is the one in the call; `computer` is nil for the current one.
    func isOnCall(with paneID: String, computer: String?) -> Bool {
        computer == nil && core.isOn && core.isWith(paneID)
    }

    /// The called agent's own question.
    var ownQuestion: ApprovalFlow.Card? {
        guard core.isOn, let pane = core.callee?.paneID else { return nil }
        return session?.questionCard(for: pane)
    }

    /// What else waits, a project's decision too; without what the page in
    /// front shows already (`VoiceCallAsk.id`).
    func others(besides: Set<String> = []) -> [VoiceCallAsk] {
        guard core.isActive, let session else { return [] }
        return VoiceCallAsk.others(questions: session.floatingQuestions, decisions: decisions, called: core.callee?.paneID, besides: besides)
    }

    /// The open decisions of all projects that can be reached.
    var decisions: [VoiceCallAsk] {
        session?.fleet.models.flatMap { computer -> [VoiceCallAsk] in
            if case .offline = computer.reachability { return [] }
            return VoiceCallAsk.decisions(of: computer.projects.heads, on: computer.id)
        } ?? []
    }

    /// The other agent's question that is opened over the call.
    var openedAsk: VoiceCallAsk? { core.opened.flatMap { id in others().first { $0.id == id } } }

    /// It was answered or is gone: the card closes, and never shows another.
    var openedIsOver: Bool { core.opened != nil && openedAsk == nil }

    /// The sound stopped: why, in the banner's words, which the call covers.
    var audioProblem: String? { look.canResume ? session?.notices.banner?.message : nil }

    /// What the cards of other agents say while a call is on.
    var cardContext: VoiceCallCardContext? {
        guard core.isOn, let callee = core.callee else { return nil }
        return VoiceCallCardContext(paneID: callee.paneID, name: callee.name, paused: !look.hearsYou)
    }

    /// The Live Activity's call.
    var activity: LiveActivityContent.Call? {
        guard core.isOn, let callee = core.callee, let since = core.startedAt, let voice = session?.voice else { return nil }
        return .init(name: callee.name, program: callee.program.name, since: since,
                     micOff: core.micHeld || voice.core.callMicOff)
    }

    // MARK: - Talk to it

    /// The button on an agent's page, in the list and on its card.
    func talk(to agent: Agent, computer: String?, from sceneID: UUID?) {
        guard let offer = offer(agent, computer: computer) else { return }
        SceneCoordinator.shared.request(from: sceneID)
        let callee = VoiceCallee(paneID: agent.paneID, name: agent.displayName, program: .of(kind: agent.kind))
        guard offer.can else { return show(.refused(callee, offer.refusal)) }
        start(callee)
    }

    /// Calls `callee` on the current computer: the agreement first, then the
    /// voice if it is off, then the call. Also the way in for another screen
    /// that has an agent's terminal and name, such as a project's lead later.
    func start(_ callee: VoiceCallee) {
        guard let session, !core.isActive, checking == nil else { return }
        guard session.requireAIConsent(onAgree: { [weak self] in self?.start(callee) }) else { return }
        if session.settingsModel.daemonSettings?.voiceCalls?.on == true { return ring(callee) }
        checking = callee.paneID
        Task {
            await session.settingsModel.loadDaemonSettings()
            checking = nil
            // Not known: the daemon says so itself when it is asked for the call.
            if session.settingsModel.daemonSettings?.voiceCalls?.on == false { show(.agree(callee)) } else { ring(callee) }
        }
    }

    /// Agree: switched on, then the call is asked for again. Without a callee
    /// (the switch in Settings) nothing rings.
    func agree(_ callee: VoiceCallee?) async -> Bool {
        guard let session, !agreeing else { return false }
        agreeing = true
        agreeError = nil
        defer { agreeing = false }
        if let error = await session.settingsModel.setVoiceCalls(true) {
            agreeError = error
            return false
        }
        if let callee {
            session.presentation.dismiss(.call(.agree(callee)))
            justAgreed = true
            ring(callee)
        }
        return true
    }

    /// The sheet opens anew.
    func forgetError() { agreeError = nil }

    /// "Use here": the voice comes to this device, then it rings.
    func useHere(_ callee: VoiceCallee) {
        ring(callee, takesVoice: true)
    }

    private func ring(_ callee: VoiceCallee, takesVoice: Bool = false) {
        guard let session else { return }
        // The voice being off is no question: it connects. On another device it is.
        if session.voiceElsewhere, !takesVoice {
            return show(.refused(callee, VoiceCallRefusal(reason: .noVoice, text: "")))
        }
        requested = false
        attempt += 1
        computerID = session.currentComputerID
        send(.asked(callee))
        guard core.stage == .asking else { return }
        UIApplication.shared.sendAction(#selector(UIResponder.resignFirstResponder), to: nil, from: nil, for: nil)
        if !session.wantsConnection { session.connect() }
        watchTheConnection(callee)
        requestWhenReady()
    }

    /// The voice connects, or the call says why it cannot be. The person may
    /// take their time over the question for the microphone.
    private func watchTheConnection(_ callee: VoiceCallee) {
        connecting?.cancel()
        connecting = Task { [weak self] in
            var permission = AVAudioApplication.shared.recordPermission
            var waited = 0
            while waited < (permission == .undetermined ? 120 : VoiceCallCore.connectSeconds) {
                try? await Task.sleep(for: .seconds(1))
                guard !Task.isCancelled, let self, self.core.stage == .asking, !self.requested else { return }
                waited += 1
                let now = AVAudioApplication.shared.recordPermission
                if now != permission { (permission, waited) = (now, 0) }
            }
            self?.refused(VoiceCallRefusal(reason: .unknown, text: VoiceCallWords.notConnected), callee)
        }
    }

    /// The call is asked for once the daemon knows this device as the one with
    /// the voice.
    private func requestWhenReady() {
        guard core.stage == .asking, !requested, let session, let callee = core.callee else { return }
        let connection = session.voice.core.connection
        guard connection.socket == .open, case let .ready(_, _, features) = connection.handshake else { return }
        requested = true
        guard features.contains(VoiceCall.feature) else {
            return refused(VoiceCallRefusal(reason: .unknown, text: ""), callee)
        }
        let pane = callee.paneID, mine = attempt
        Task {
            // iOS asks when nobody has answered yet: the voice also connects
            // without a microphone, a call makes no sense without one.
            let allowed = await AudioEngine.requestMicrophone()
            guard attempt == mine, core.stage == .asking else { return }
            guard allowed else {
                return refused(VoiceCallRefusal(reason: .unknown, text: AudioEngine.Failure.microphoneDenied.errorDescription ?? ""), callee)
            }
            if session.voice.callAudio == .noMicrophone { session.resumeAudio() }
            send(.requested)
            do {
                let call = try await session.action({ "call:\($0):\(pane)" }, .call) { try await $0.startCall(paneID: pane) }
                justAgreed = false
                send(.accepted(call))
            } catch {
                refused(error, callee)
            }
        }
    }

    private func refused(_ error: Error, _ callee: VoiceCallee) {
        // Cancelled, or the call is there after all: nothing to say.
        let waited = core.stage == .asking
        let agreed = justAgreed
        justAgreed = false
        send(.refused)
        guard waited, let session else { return }
        switch error {
        case is ComputerModel.Stale, is ComputerFleet.Moved, is CancellationError:
            break
        case let refusal as VoiceCallRefusal where refusal.reason == .agreeFirst:
            show(.agree(callee))
        case let refusal as VoiceCallRefusal where refusal.reason == .noLine && agreed:
            show(.started(callee))
        case let refusal as VoiceCallRefusal:
            show(.refused(callee, refusal))
        default:
            show(.refused(callee, VoiceCallRefusal(reason: .unknown, text: session.requestFailure(error).message)))
        }
    }

    private func show(_ sheet: VoiceCallSheet) {
        agreeError = nil
        session?.presentation.present(.call(sheet))
    }

    // MARK: - In the call

    /// Back to Sheepdog, and Cancel: wherever the call stands, it is over.
    func back() {
        guard core.isActive else { return }
        justAgreed = false
        send(.backTapped)
        showSheepdog()
    }

    func setLarge(_ large: Bool) { send(.large(large)) }

    /// The amber line: the oldest question, over the call.
    func openOthers(besides: Set<String> = []) {
        guard let first = others(besides: besides).first else { return }
        send(.large(true))
        send(.opened(first.id))
    }

    /// "1 of 2 ›": only a tap shows another question.
    func openNext() {
        let all = others().map(\.id)
        guard let id = core.opened, let at = all.firstIndex(of: id), all.count > 1 else { return }
        send(.opened(all[(at + 1) % all.count]))
    }

    func closeOpened() { send(.opened(nil)) }

    /// The project of a decision, where it can be answered in own words. The
    /// call goes on as a row.
    func openProject(_ route: ProjectRoute) {
        send(.opened(nil))
        send(.large(false))
        // Under the call it may be in front already.
        guard let session, !session.projectPages.shown.contains(route) else { return }
        session.openProject(route)
    }

    /// The called agent's page, on its chat; the call goes on as a row.
    func openChat() {
        guard let session, let pane = core.callee?.paneID else { return }
        send(.large(false))
        guard !isInFront(pane) else { return }
        if session.chatAvailable { session.navigation.opensChat = AgentWindowRoute(paneID: pane) }
        session.openAgentWindow(paneID: pane)
    }

    /// A refusal's Show the question.
    func showQuestion(of callee: VoiceCallee, closing sheet: VoiceCallSheet) {
        guard let session else { return }
        if isInFront(callee.paneID) { session.presentation.dismiss(.call(sheet)) } else { session.openAgentWindow(paneID: callee.paneID) }
    }

    // MARK: - After a call

    /// The line's button: Try again, or Use here.
    func endButton() {
        guard let ended = core.ended else { return }
        send(.endRead)
        switch ended.reason.button {
        case .tryAgain?: start(ended.callee)
        case .useHere?: session?.connect()
        case nil: break
        }
    }

    func endRead() { send(.endRead) }

    /// Every end is the same. iPhone: the Conversation, with Sheepdog's orb
    /// where the call was. iPad: the page stays and the capsule comes back.
    private func showSheepdog() {
        guard let session, place == .phone else { return }
        session.navigation.path = NavigationPath()
        session.navigation.pane = .conversation
    }

    // MARK: - The pages in front

    /// An agent's page, or a project's, is on screen.
    func pageShows(_ token: UUID, _ page: VoiceCallPage) {
        guard pages[token] != page else { return }
        pages[token] = page
        pagesChanged()
    }

    func pageGone(_ token: UUID) {
        guard pages.removeValue(forKey: token) != nil else { return }
        pagesChanged()
    }

    /// A page on screen has the row, so nothing else shows it.
    var hasAgentPage: Bool { pages.values.contains(where: \.hosts) }

    private func isInFront(_ pane: String) -> Bool { pages.values.contains { $0.isOf(pane) } }

    /// Another agent's page with an open question is in front: the microphone
    /// pauses (`VoiceCallCore.isPaused`).
    private func pagesChanged() {
        let next = InFront(asks: pages.values.contains { $0.asksAnother(than: core.callee?.paneID) },
                           coveredByLarge: place != .column)
        guard next != inFront else { return }
        inFront = next
        send(.pages(ask: next.asks, coveredByLarge: next.coveredByLarge))
    }

    // MARK: - Questions that arrive

    /// A new question. In a call no sound: one soft touch for another agent's,
    /// nothing for the called agent's own, which it asks aloud.
    func cue(_ question: PendingAction) {
        guard core.isActive else { return Haptics.needsYou() }
        guard question.paneID != core.callee?.paneID else { return }
        cue(VoiceCallAsk.question(ApprovalFlow.Card(pending: question)))
    }

    /// A decision came: it has no event of its own in the voice's stream.
    func decisionsChanged(from old: [String], to new: [String]) {
        guard core.isActive, let id = new.first(where: { !old.contains($0) }), let ask = decisions.first(where: { $0.id == id }) else { return }
        cue(ask)
    }

    private func cue(_ ask: VoiceCallAsk) {
        Haptics.push()
        unsaid = "\(ask.name) needs you."
        sayWhenQuiet()
    }

    private func sayWhenQuiet() {
        guard let words = unsaid, let voice = session?.voice, !voice.isHeard, !voice.hearsPerson else { return }
        unsaid = nil
        AccessibilityNotification.Announcement(words).post()
    }

    // MARK: - The voice's events

    func receive(_ call: VoiceCall) {
        if let session, !core.isActive { computerID = session.currentComputerID }
        send(.message(call))
    }

    func socket(_ event: VoiceSocket.Event) {
        switch event {
        case let .closed(reason, _) where reason == "replaced":
            send(.replaced)
        case .closed, .failed, .paused:
            send(.connectionLost)
        case let .handshake(.ready(_, _, features)):
            if core.awaitsState, !features.contains(VoiceCall.feature) { send(.callsUnknown) }
        case .handshake, .opened, .control, .audio:
            break
        }
    }

    /// The person's voice session began or ended.
    func voiceChanged() {
        guard let session, !session.wantsConnection, core.isActive || core.micHeld else { return }
        // Try now and Talk to end a session and begin the next in one go: until
        // it is clear which, nobody is heard.
        send(.connectionLost)
        Task {
            guard !session.wantsConnection || session.currentComputerID != computerID else { return }
            let wasActive = core.isActive
            send(.voiceEnded)
            if wasActive { showSheepdog() }
        }
    }

    func voicePublished() {
        guard let voice = session?.voice else { return }
        let next = Heard(agent: voice.isHeard, person: voice.hearsPerson)
        if next != heard {
            heard = next
            if core.isActive { send(.heard(agent: next.agent, person: next.person)) }
        }
        requestWhenReady()
        if unsaid != nil { sayWhenQuiet() }
    }

    /// The line about the end says it already.
    func explains(_ banner: SessionBanner) -> Bool { banner == .replaced && core.ended?.reason == .replaced }

    // MARK: - The core

    func send(_ event: VoiceCallEvent) {
        var next = core
        let effects = next.apply(event, now: now())
        let changed = next != core
        if changed { core = next }
        // The microphone before anything else.
        session?.voice.callChanged(on: core.isOn, micHeld: core.micHeld)
        for effect in effects { run(effect) }
        guard changed else { return }
        pagesChanged()
        watchTheLoss()
        if !core.isActive { unsaid = nil }
        // The Live Activity follows the call, too.
        if let session { session.voiceEngineDidPublish(session.voice) }
    }

    /// A lost connection has 30 s.
    private func watchTheLoss() {
        guard core.isReconnecting else {
            patience?.cancel()
            patience = nil
            return
        }
        guard patience == nil else { return }
        patience = Task { [weak self] in
            try? await Task.sleep(for: .seconds(VoiceCallCore.waitSeconds + 0.5))
            guard !Task.isCancelled else { return }
            self?.patience = nil
            self?.send(.tick)
        }
    }

    private func run(_ effect: VoiceCallEffect) {
        guard let session else { return }
        switch effect {
        case let .end(id):
            let computer = computerID == session.currentComputerID ? nil : computerID
            Task {
                do {
                    try await session.action({ "call-end:\($0):\(id)" }, .quiet, computer: computer) { try await $0.endCall(id: id) }
                } catch {
                    send(.endFailed(id))
                }
            }
        case .readAgain:
            session.voice.reopenSocket()
        case let .askToAgree(callee):
            show(.agree(callee))
        case let .sound(sound):
            sounds.play(sound)
        case let .said(said):
            announce(said)
        case .over:
            showSheepdog()
        }
    }

    private func announce(_ said: VoiceCallEffect.Said) {
        let desk = session?.voice.isMuted == true ? "Back to Sheepdog." : "Back to Sheepdog. Listening."
        let words: String
        switch said {
        case .on:
            guard let callee = core.callee else { return }
            words = VoiceCallWords.onCall(name: callee.name, program: callee.program.name)
        case .back: words = desk
        case let .ended(text, atDesk): words = atDesk ? "\(text) \(desk)" : text
        }
        AccessibilityNotification.Announcement(words).post()
    }
}

/// The two short sounds of a call, made in code like the question's chime and
/// played the same way: put through rises, back falls.
@MainActor
struct VoiceCallSounds {
    private let putThrough = NeedsYouChime(makePlayer: { VoiceCallSounds.player([(659.3, 0.10), (987.8, 0.18)]) })
    private let back = NeedsYouChime(makePlayer: { VoiceCallSounds.player([(987.8, 0.10), (659.3, 0.18)]) })

    func play(_ sound: VoiceCallEffect.Sound) {
        #if DEBUG
        if DebugLaunch.demoSilent || DebugLaunch.fakeVoice { return }
        #endif
        switch sound {
        case .putThrough: putThrough.play()
        case .back: back.play()
        }
    }

    private nonisolated static func player(_ notes: [(Double, Double)]) -> ChimePlayer? {
        let player = try? AVAudioPlayer(data: NeedsYouCue.chime(notes))
        player?.volume = 0.5
        return player
    }
}
