import SheepdogKit
import SwiftUI

/// What floats at the foot of a screen, the same on iPhone and iPad: the
/// open questions, the first-run coach mark and the voice capsule, which
/// the keyboard button turns into the composer (`CapsuleComposer`). One
/// implementation: the iPhone puts it in a bottom safe-area inset across
/// the screen, the iPad in the detail's, at the capsule's own width
/// (`IPadDock`).
struct FloatingDock: View {
    let menus: SessionMenus
    /// The screen's height above the keyboard (`FloatingQuestions.area`).
    let questionArea: CGFloat
    /// The open questions float above the capsule. Off where each sits on
    /// its agent's card instead (the Agents pane).
    let showsQuestions: Bool
    /// At the foot of the iPad sidebar beside a terminal: no composer, whose
    /// keyboard would take the terminal's.
    var docked = false

    @EnvironmentObject private var model: SessionViewModel
    @Environment(SceneUI.self) private var ui
    private let scenes = SceneCoordinator.shared
    @Environment(\.sceneID) private var sceneID
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Environment(\.motionNamespace) private var motionNamespace
    @Namespace private var fallbackNamespace
    @FocusState private var composerFocused: Bool

    private var motion: Namespace.ID { motionNamespace ?? fallbackNamespace }

    /// A voice call is on: Sheepdog is on hold, and this is the call's place.
    private var inCall: Bool { model.calls.core.isActive && scenes.isOwner(sceneID) }

    var body: some View {
        VStack(spacing: 8) {
            // Also in a call: it has 5 seconds.
            if !docked { ProjectUndoBar() }
            if !docked { RowUndoBar() }
            ZStack(alignment: .bottom) {
                if inCall {
                    // The sidebar's foot stays empty: the row is on the page.
                    if !docked, model.calls.showsRow, !model.calls.hasAgentPage {
                        SessionCallRow(showsOthers: showsQuestions).transition(.opacity)
                    }
                } else {
                    VStack(spacing: 8) {
                        if scenes.isOwner(sceneID), !model.calls.hasAgentPage { SessionCallEnd() }
                        dock
                    }
                    .transition(.opacity)
                }
            }
        }
        .animation(Theme.ease(reduceMotion: reduceMotion), value: inCall)
        .onChange(of: inCall) { if inCall { ui.typing = false } }
        // The conversation is not in front any more: the line after an answer is over.
        .onChange(of: showsQuestions) { if !showsQuestions { model.afterAnswer.left(.conversation) } }
        .onDisappear { if showsQuestions { model.afterAnswer.left(.conversation) } }
    }

    /// "Later" in the ⋯ of a card, for the agent's own computer.
    private func laterMenu(_ question: PendingAction) -> AnyView? {
        let remote = model.remoteQuestion(question.id), computer = remote?.computerID
        let agents = computer.map { id in model.agentsModel.agents(on: id, model.session(id)?.agents ?? []) } ?? model.agentsModel.agents
        guard let agent = agents.first(where: { $0.paneID == question.paneID }), case .later? = model.rowMove(agent, computer: computer) else { return nil }
        return AnyView(LaterCardMenu(name: agent.displayName) { model.putOff(agent, until: $0, computer: computer) })
    }

    private var dock: some View {
        VStack(spacing: 8) {
            // Every open question floats above the capsule.
            let cards = showsQuestions ? model.floatingQuestions : []
            if !cards.isEmpty {
                let ownerID = model.currentComputerID
                FloatingQuestions(
                    cards: cards,
                    voiceQuestionID: model.approval?.pending.id,
                    time: { question in
                        let agent = model.flock.all.first { $0.paneID == question.paneID }
                        let back = agent?.attention?.backFromLater == true ? LaterWords.back : nil
                        return [back, agent?.timeInState(at: DemoClock.now())].compactMap { $0 }.joined(separator: " · ").trimmedOrNil
                    },
                    area: questionArea,
                    remote: { model.remoteQuestion($0) },
                    talkTo: { model.talk(to: $0) },
                    later: { laterMenu($0) }
                ) { id, indexes in
                    model.afterAnswer.answering(model.questionKey(id), at: .conversation)
                    model.answer(question: id, options: indexes, on: ownerID)
                }
                .modifier(OwnWordsAt(place: .conversation))
                .transition(reduceMotion ? .opacity : .move(edge: .bottom).combined(with: .opacity))
            }
            if showsQuestions, model.afterAnswer.lines[.conversation] != nil {
                NextLine(place: .conversation, words: ui.typing ? "typing" : "")
                    .padding(.horizontal, 12)
                    .padding(.vertical, 10)
                    .background(RoundedRectangle(cornerRadius: Theme.Radius.large, style: .continuous).fill(Theme.surface))
            }

            // A window that does not hold the audio shows no coach mark and
            // no composer: its capsule says "In another window".
            if scenes.isOwner(sceneID), !model.voiceElsewhere, model.voice.showCoachMark {
                CoachMarkView(text: VoiceBarModel.coachMark(voiceName: model.voiceName)) {
                    model.voice.dismissCoachMark()
                }
                .padding(.horizontal, 4)
                .dynamicTypeSize(...DynamicTypeSize.xxxLarge)
                .transition(reduceMotion ? .opacity : .move(edge: .bottom).combined(with: .opacity))
                .onAppear {
                    AccessibilityNotification.Announcement(VoiceBarModel.coachMark(voiceName: model.voiceName)).post()
                }
            }

            ZStack {
                if ui.typing, !docked, model.canAsk, scenes.isOwner(sceneID), !model.voiceElsewhere {
                    CapsuleComposer(
                        voiceName: model.voiceName,
                        sending: model.conversationModel.sendingTyped,
                        error: model.conversationModel.typedError,
                        focused: $composerFocused,
                        send: { await model.sendTyped($0) },
                        close: {
                            guard ui.typing else { return }
                            withAnimation(Theme.ease(reduceMotion: reduceMotion)) { ui.typing = false }
                            model.conversationModel.typedError = nil
                        }
                    )
                    .modifier(MorphSurface(namespace: motion, reduceMotion: reduceMotion))
                    .transition(.opacity)
                } else {
                    // Grows with the text at every size; the capsule caps
                    // its own height and scrolls inside past it.
                    SessionCapsule(menus: menus, showsType: !docked)
                        .modifier(MorphSurface(namespace: motion, reduceMotion: reduceMotion))
                        .transition(.opacity)
                }
            }
        }
    }
}

/// The dock on iPad: one capsule per window, `CapsuleFrame.width` wide,
/// centred in the content area and so never over the sidebar. It slides
/// to the new centre when the sidebar shows or hides or the window
/// resizes (the brand ease; under Reduce Motion it jumps).
struct IPadDock: View {
    let menus: SessionMenus
    let questionArea: CGFloat
    let showsQuestions: Bool
    /// The sidebar lies over this detail (portrait, shown). Beside it, the
    /// detail already excludes the sidebar's width.
    let sidebarOverlays: Bool

    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    /// The detail's width, measured.
    @State private var detailWidth: CGFloat = 0

    var body: some View {
        let content = CapsuleFrame.content(window: detailWidth, sidebarShown: sidebarOverlays)
        // Before the first measure the capsule has its usual width, not 0.
        let width = detailWidth > 0 ? CapsuleFrame.width(content: content) : CapsuleFrame.width
        let shift = CapsuleFrame.centerX(window: detailWidth, sidebarShown: sidebarOverlays) - detailWidth / 2
        FloatingDock(menus: menus, questionArea: questionArea, showsQuestions: showsQuestions)
            .frame(width: width)
            .frame(maxWidth: .infinity)
            .onGeometryChange(for: CGFloat.self) { $0.size.width.rounded() } action: { detailWidth = $0 }
            .offset(x: shift)
            .animation(reduceMotion ? nil : Theme.ease, value: shift)
            .animation(reduceMotion ? nil : Theme.ease, value: width)
            .padding(.bottom, 4)
    }
}
