import SheepdogKit
import SwiftUI

private struct CallCardKey: EnvironmentKey {
    static let defaultValue: VoiceCallCardContext? = nil
}

extension EnvironmentValues {
    /// A voice call is on, and with whom (`ApprovalCardView`, `ProjectDecisionCard`).
    var callCard: VoiceCallCardContext? {
        get { self[CallCardKey.self] }
        set { self[CallCardKey.self] = newValue }
    }
}

/// The large call, filled from the session.
struct SessionCallView: View {
    var column = false
    @EnvironmentObject private var model: SessionViewModel
    @State private var last = Last()

    /// The last scene, so that the view does not go blank while it leaves.
    private final class Last { var scene: CallScene? }

    private var scene: CallScene? {
        let calls = model.calls
        guard let callee = calls.core.callee else { return nil }
        let others = calls.others()
        let core = calls.core
        let opened = calls.openedAsk
        let page = projectPage(opened)
        return CallScene(
            name: callee.name,
            program: callee.program.name,
            stage: core.stage,
            look: calls.look,
            since: core.startedAt,
            muted: model.voice.isMuted,
            canInterrupt: core.canInterrupt,
            turnHint: core.showsTurnHint,
            sheepdogSpeaks: !core.isOn && model.voice.isHeard,
            problem: calls.audioProblem,
            endsSoon: { core.endsSoon(now: $0) },
            own: calls.ownQuestion,
            opened: opened,
            openedIndex: others.firstIndex { $0.id == core.opened } ?? 0,
            others: others,
            answering: page?.answering,
            answerError: page?.answerError.flatMap { error in
                if case let .decision(_, _, decision)? = opened, decision.n == error.n { return error.text }
                return nil
            }
        )
    }

    /// Of an opened decision: its answer goes the way it goes from the page.
    private func projectPage(_ ask: VoiceCallAsk?) -> ProjectPageModel? {
        guard case let .decision(computerID, head, _)? = ask else { return nil }
        return model.projectPages.page(ProjectRoute(computerID: computerID, id: head.id), model)
    }

    private var actions: CallActions {
        let calls = model.calls
        let ownerID = model.currentComputerID
        return CallActions(
            mute: { model.voice.toggleMute() },
            resume: { model.resumeAudio() },
            back: { calls.back() },
            small: { calls.setLarge(false) },
            openChat: { calls.openChat() },
            openOthers: { calls.openOthers() },
            next: { calls.openNext() },
            close: { calls.closeOpened() },
            answer: { model.answer(question: $0, options: $1, on: ownerID) },
            remote: { model.remoteQuestion($0) },
            choose: { ask, decision, option in projectPage(ask)?.choose(decision, option: option) },
            dismiss: { ask, decision in projectPage(ask)?.dismiss(decision) },
            openProject: { calls.openProject($0) },
            writeOwn: { ask, decision in
                guard let page = projectPage(ask) else { return }
                page.write(to: decision)
                calls.openProject(page.route)
            }
        )
    }

    var body: some View {
        let shown = scene ?? last.scene
        let _ = { last.scene = shown }()
        if let shown {
            CallLargeView(scene: shown, actions: actions, meter: model.voice.meter, column: column)
        }
    }
}

/// Around a main window's layout: the large call over everything, and what its
/// questions say. Inside the session's chrome, whose sheets stay above it.
struct CallLayer: ViewModifier {
    @EnvironmentObject private var model: SessionViewModel
    private let scenes = SceneCoordinator.shared
    @Environment(\.sceneID) private var sceneID
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    private var calls: VoiceCallModel { model.calls }
    private var large: Bool {
        calls.core.isActive && calls.core.large && calls.place != .column && scenes.isOwner(sceneID)
    }

    func body(content: Content) -> some View {
        let large = large
        content
            .accessibilityHidden(large)
            .overlay {
                ZStack {
                    if large {
                        SessionCallView()
                            .accessibilityAddTraits(.isModal)
                            .accessibilityAction(.escape) { if calls.core.isOn { calls.setLarge(false) } }
                            .transition(reduceMotion ? .opacity : .move(edge: .bottom))
                    }
                }
                .animation(Theme.ease(reduceMotion: reduceMotion), value: large)
            }
            .environment(\.callCard, calls.cardContext)
            // Dark on brown cannot be read, and the app has no say in its colour.
            .statusBarHidden(large)
            .onChange(of: calls.openedIsOver) { _, over in
                if over { calls.closeOpened() }
            }
            .onChange(of: calls.decisions.map(\.id)) { old, new in
                if scenes.isOwner(sceneID) { calls.decisionsChanged(from: old, to: new) }
            }
            .onChange(of: calls.core.stage) { old, new in
                // iPad without room for a column: large while it rings, then a
                // row. A call that comes from another device opens large.
                if calls.place == .row, new == .on, old == .ringing || old == .asking { calls.setLarge(false) }
            }
            .onChange(of: calls.place) { old, new in
                if old == .column, new == .row, calls.core.isOn { calls.setLarge(false) }
            }
    }
}

/// `callCard` for views that a list draws in cells of its own, kept up to date there.
struct CallCardSays: ViewModifier {
    @EnvironmentObject private var model: SessionViewModel

    func body(content: Content) -> some View { content.environment(\.callCard, model.calls.cardContext) }
}

// MARK: - The row

/// The row, filled from the session, with the line about the others above it
/// (`besides`: what the page shows itself, `VoiceCallAsk.id`).
struct SessionCallRow: View {
    var besides: Set<String> = []
    /// Off where each question stands on its agent's card.
    var showsOthers = true
    @EnvironmentObject private var model: SessionViewModel

    var body: some View {
        let calls = model.calls
        if let callee = calls.core.callee {
            let others = showsOthers ? calls.others(besides: besides) : []
            VStack(spacing: 8) {
                if let first = others.first {
                    CallOthersLine(name: first.name, count: others.count) { calls.openOthers(besides: besides) }
                        .onCallGround()
                }
                CallRow(
                    name: callee.name,
                    program: callee.program.name,
                    look: calls.look,
                    since: calls.core.startedAt,
                    muted: model.voice.isMuted,
                    asks: calls.ownQuestion != nil,
                    canInterrupt: calls.core.canInterrupt,
                    meter: model.voice.meter,
                    show: { calls.setLarge(true) },
                    mute: { model.voice.toggleMute() },
                    resume: { model.resumeAudio() },
                    back: { calls.back() }
                )
            }
            .frame(maxWidth: VoiceCallPlace.rowWidth)
            .frame(maxWidth: .infinity)
        }
    }
}

/// The line about a call that ended by itself.
struct SessionCallEnd: View {
    @EnvironmentObject private var model: SessionViewModel

    var body: some View {
        if let ended = model.calls.core.ended {
            CallEndLine(ended: ended, act: { model.calls.endButton() }, close: { model.calls.endRead() })
                .frame(maxWidth: VoiceCallPlace.rowWidth)
                .frame(maxWidth: .infinity)
        }
    }
}

/// On an agent's page or a project's, directly above the message field: the row
/// in a call, and after one on iPad, where the page stays, how it ended.
struct CallPageBar: View {
    /// The questions the page shows itself (`VoiceCallAsk.id`).
    var besides: Set<String> = []
    /// The first of two pages side by side, not the second.
    var first = true
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.sceneID) private var sceneID
    private let scenes = SceneCoordinator.shared

    var body: some View {
        if first, sceneID != nil, scenes.isOwner(sceneID) {
            if model.calls.showsRow {
                SessionCallRow(besides: besides)
            } else if !model.calls.core.isActive {
                SessionCallEnd()
            }
        }
    }
}

/// Tells the call that an agent's page or a project's is on screen, and who asks
/// there: the microphone pauses for another than the called agent.
struct CallPageReport: ViewModifier {
    /// The agent; of a project, its lead.
    let pane: String
    let computer: String?
    let asker: VoiceCallPage.Asker?
    /// It has a `CallPageBar`, and is the first of two pages.
    let hosts: Bool
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.sceneID) private var sceneID
    private let scenes = SceneCoordinator.shared
    @State private var token = UUID()

    private var page: VoiceCallPage {
        VoiceCallPage(paneID: pane, computer: computer, asker: asker, hosts: hosts && sceneID != nil && scenes.isOwner(sceneID))
    }

    func body(content: Content) -> some View {
        content
            .onChange(of: page, initial: true) { _, page in model.calls.pageShows(token, page) }
            // Back from a page pushed over this one.
            .onAppear { model.calls.pageShows(token, page) }
            .onDisappear { model.calls.pageGone(token) }
    }
}

/// On a pushed page with no message field (a shell, a project): the row in the
/// place of the capsule.
struct CallPushedRow: ViewModifier {
    /// A page that has no dock of its own is in front.
    let pushed: Bool
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.sceneID) private var sceneID
    private let scenes = SceneCoordinator.shared

    func body(content: Content) -> some View {
        let shows = pushed && model.calls.showsRow && !model.calls.hasAgentPage && scenes.isOwner(sceneID)
        content.safeAreaInset(edge: .bottom, spacing: 0) {
            if shows {
                SessionCallRow()
                    .padding(.horizontal, 12)
                    .padding(.bottom, 4)
            }
        }
    }
}

// MARK: - iPad

/// The column beside the page, while a call is on and there is room.
struct CallColumn: View {
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.sceneID) private var sceneID
    private let scenes = SceneCoordinator.shared
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    private var shows: Bool { model.calls.core.isActive && model.calls.place == .column && scenes.isOwner(sceneID) }

    var body: some View {
        ZStack {
            if shows {
                SessionCallView(column: true)
                    .frame(width: VoiceCallPlace.columnWidth)
                    .transition(reduceMotion ? .opacity : .move(edge: .trailing))
            }
        }
        .animation(Theme.ease(reduceMotion: reduceMotion), value: shows)
    }
}

/// Sets where this app shows a call; only the window that holds the voice does.
struct CallPlaceSetter: ViewModifier {
    let place: VoiceCallPlace
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.sceneID) private var sceneID
    private let scenes = SceneCoordinator.shared

    private struct Value: Equatable {
        var place: VoiceCallPlace
        var owns: Bool
    }

    func body(content: Content) -> some View {
        content.onChange(of: Value(place: place, owns: scenes.isOwner(sceneID)), initial: true) { _, value in
            if value.owns { model.calls.place = value.place }
        }
    }
}

// MARK: - The agents' cards

/// The ways in on an agent's card. Views of their own: a call changes often,
/// and the cards must not be drawn anew with it.
struct CardTalkButton: View {
    /// The round button of a closed row, or "Talk to it" in the open card.
    enum Style { case row, details }
    let agent: Agent
    let computer: String?
    let style: Style
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.sceneID) private var sceneID

    private func talk() { model.calls.talk(to: agent, computer: computer, from: sceneID) }

    var body: some View {
        if let offer = model.calls.offer(agent, computer: computer) {
            switch style {
            case .row:
                // Only where a tap calls: why not is said on the open card.
                if offer.can {
                    Button(action: talk) {
                        Image(systemName: "waveform")
                            .font(.system(size: 16, weight: .medium))
                            .foregroundStyle(Theme.ink)
                            .frame(width: 36, height: 36)
                            .background(Circle().fill(Theme.card))
                            .overlay(Circle().strokeBorder(Theme.ink, lineWidth: 1))
                            .frame(width: 44, height: 44)
                            .contentShape(Circle())
                            .hoverEffect()
                    }
                    .buttonStyle(.plain)
                    .padding(.top, -6)
                    .accessibilityLabel("Talk to \(agent.displayName)")
                    .accessibilityIdentifier("flock.agent.\(agent.alias).talk")
                }
            case .details:
                TalkToItButton(can: offer.can, name: agent.displayName, identifier: "flock.agent.\(agent.alias).talkToIt", action: talk)
            }
        }
    }
}

/// "On a call" in the place of the state, on the called agent's card.
struct CardCallState<Usual: View>: View {
    let agent: Agent
    let computer: String?
    @ViewBuilder let usual: () -> Usual
    @EnvironmentObject private var model: SessionViewModel

    var body: some View {
        if model.calls.isOnCall(with: agent.paneID, computer: computer) {
            HStack(spacing: 6) {
                AgentSquare(name: agent.displayName, size: 20)
                Text(VoiceCallWords.onACall)
                    .font(.footnote.weight(.semibold))
                    .foregroundStyle(Theme.ink)
            }
            .padding(.leading, 5)
            .padding(.trailing, 10)
            .padding(.vertical, 4)
            .background(Capsule().fill(Theme.Call.ground))
            .onCallGround()
            .accessibilityElement(children: .ignore)
            .accessibilityLabel(VoiceCallWords.onACall)
            .accessibilityIdentifier("flock.agent.\(agent.alias).onCall")
        } else {
            usual()
        }
    }
}
