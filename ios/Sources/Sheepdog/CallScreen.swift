import SheepdogKit
import SwiftUI

/// What the large call shows, as values: the app builds it from the session
/// (`SessionCallView`), the debug gallery from fixed states.
struct CallScene {
    var name: String
    var program: String
    var stage: VoiceCallCore.Stage
    var look: VoiceCallLook
    var since: Date?
    var muted = false
    var canInterrupt = false
    /// "It listens when it has finished speaking.", once in a call.
    var turnHint = false
    /// While it rings: Sheepdog still says its sentence.
    var sheepdogSpeaks = false
    /// The sound stopped (`look.canResume`): why.
    var problem: String?
    /// Nobody has spoken for nine minutes.
    var endsSoon: (Date) -> Bool = { _ in false }
    /// The called agent's own question.
    var own: ApprovalFlow.Card?
    /// Another agent's question, or a project's decision, opened over the call.
    var opened: VoiceCallAsk?
    /// Which one of the others it is, from 0.
    var openedIndex = 0
    var others: [VoiceCallAsk] = []
    /// Of an opened decision: the answer on its way, and why the last one was
    /// not taken.
    var answering: ProjectAnswering?
    var answerError: String?

    var rings: Bool { stage != .on }
}

struct CallActions {
    var mute: () -> Void = {}
    /// The sound stopped: take it back.
    var resume: () -> Void = {}
    /// Back to Sheepdog, and Cancel.
    var back: () -> Void = {}
    /// The page below shows; the call goes on.
    var small: () -> Void = {}
    var openChat: () -> Void = {}
    var openOthers: () -> Void = {}
    var next: () -> Void = {}
    var close: () -> Void = {}
    var answer: (String, [Int]) -> Void = { _, _ in }
    var remote: (String) -> RemoteQuestion? = { _ in nil }
    var choose: (VoiceCallAsk, ProjectDecision, Int) -> Void = { _, _, _ in }
    var dismiss: (VoiceCallAsk, ProjectDecision) -> Void = { _, _ in }
    var openProject: (ProjectRoute) -> Void = { _ in }
    /// Say something else: the field for it is on the project's page.
    var writeOwn: (VoiceCallAsk, ProjectDecision) -> Void = { _, _ in }
}

/// The large call (drawings CallRinging, CallListening, CallAsks, CallOther,
/// CallIPad): the whole screen on iPhone, a column beside the page on iPad.
/// Who it is, what it does now, and one big way back.
struct CallLargeView: View {
    let scene: CallScene
    let actions: CallActions
    var meter: VoiceMeter?
    /// iPad's column: the page stands beside it, so there is no way to make it
    /// small and no "Open its chat".
    var column = false

    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @GestureState private var pulled: CGFloat = 0

    private var largest: Bool { dynamicTypeSize.isAccessibilitySize }
    /// Ringing takes seconds: there is only Cancel, where Back stands later.
    private var canShrink: Bool { !column && !scene.rings }
    private var hasCard: Bool { scene.own != nil || scene.opened != nil }

    var body: some View {
        VStack(spacing: 0) {
            if largest {
                scroller { largestContent }
                Rectangle().fill(Theme.Call.outline).frame(height: 1)
                largestBar
            } else if scene.opened != nil {
                scroller { openedContent }
                bottom
            } else {
                topBar
                if scene.own != nil {
                    scroller { ownContent }
                } else {
                    plainContent
                }
                bottom
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Theme.Call.ground.ignoresSafeArea())
        .onCallGround()
        .offset(y: reduceMotion ? 0 : pulled)
        // Not where a question scrolls: the arrow is there as well.
        .simultaneousGesture(swipeDown, including: canShrink && !hasCard && !largest ? .all : .subviews)
        .animation(Theme.ease(reduceMotion: reduceMotion), value: scene.stage)
        .animation(Theme.ease(reduceMotion: reduceMotion), value: scene.opened?.id)
        .animation(Theme.ease(reduceMotion: reduceMotion), value: scene.own?.pending.id)
        .animation(Theme.ease(reduceMotion: reduceMotion), value: scene.others.count)
        .accessibilityElement(children: .contain)
        .accessibilityLabel("Call")
        .accessibilityIdentifier("call.large")
    }

    private var swipeDown: some Gesture {
        DragGesture(minimumDistance: 20)
            .updating($pulled) { value, state, _ in state = max(0, value.translation.height) }
            .onEnded { value in
                guard value.translation.height > 80, value.translation.height > abs(value.translation.width) else { return }
                actions.small()
            }
    }

    /// Content that fills the room it has, and scrolls when it needs more.
    private func scroller<Content: View>(@ViewBuilder _ content: () -> Content) -> some View {
        let content = content()
        return GeometryReader { area in
            ScrollView {
                content.frame(maxWidth: .infinity, minHeight: area.size.height, alignment: .top)
            }
            .scrollBounceBehavior(.basedOnSize)
        }
    }

    // MARK: - Above

    @ViewBuilder private var topBar: some View {
        VStack(spacing: 4) {
            if !column {
                HStack {
                    if canShrink { smallButton }
                    Spacer(minLength: 0)
                }
                .frame(minHeight: 44)
                .padding(.horizontal, 6)
            }
            othersLine
        }
        .padding(.top, column ? 12 : 0)
    }

    private var smallButton: some View {
        Button(action: actions.small) {
            Image(systemName: "chevron.down")
                .font(.system(size: 18, weight: .semibold))
                .foregroundStyle(Theme.ink)
                .frame(width: 44, height: 44)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .keyboardShortcut(.cancelAction) // Esc
        .accessibilityLabel("Show the page below; the call goes on")
        .accessibilityIdentifier("call.small")
    }

    @ViewBuilder private var othersLine: some View {
        if scene.opened == nil, let first = scene.others.first {
            CallOthersLine(name: first.name, count: scene.others.count, open: actions.openOthers)
                .padding(.horizontal, 12)
                .transition(.opacity)
                .accessibilitySortPriority(2)
        }
    }

    // MARK: - Who it is

    private var lead: String { scene.rings ? "Putting you through to" : "You are talking to" }

    @ViewBuilder private func face(_ size: CGFloat) -> some View {
        if let meter {
            MeteredCallFace(meter: meter, name: scene.name, look: scene.look, size: size)
        } else {
            CallFace(name: scene.name, look: scene.look, size: size)
        }
    }

    private var clock: some View {
        CallClock(before: scene.program, since: scene.rings ? nil : scene.since)
            .foregroundStyle(Theme.muted)
    }

    @ViewBuilder private var stateLine: some View {
        if !scene.rings {
            CallStateLine(look: scene.look, name: scene.name, asksToo: scene.opened != nil && scene.own != nil)
        }
    }

    private var spokenState: String {
        if scene.opened != nil, scene.own != nil { return "\(VoiceCallWords.subject(scene.name)) asks you too" }
        return VoiceCallWords.state(scene.look, name: scene.name)
    }

    /// Name, program and state as one element, without the running time.
    private func who<Content: View>(_ content: Content) -> some View {
        content
            .accessibilityElement(children: .ignore)
            .accessibilityLabel("\(lead) \(scene.name), \(scene.program)")
            .accessibilityValue(spokenState)
            .accessibilityAddTraits(.isHeader)
            .accessibilitySortPriority(5)
            .accessibilityIdentifier("call.who")
    }

    private var plainContent: some View {
        VStack(spacing: 0) {
            Spacer(minLength: 12)
            who(VStack(spacing: 2) {
                face(column ? 120 : 132)
                    .padding(.bottom, 24)
                Text(lead).font(.subheadline).foregroundStyle(Theme.muted)
                // 34 on one line, 28 when it needs two, then "…".
                ViewThatFits(in: .horizontal) {
                    Text(scene.name).font(.largeTitle.weight(.semibold)).lineLimit(1)
                    Text(scene.name).font(.title.weight(.semibold)).lineLimit(2)
                }
                .fontDesign(.rounded)
                .foregroundStyle(Theme.ink)
                clock.font(.subheadline)
                stateLine.padding(.top, 20)
            }
            .multilineTextAlignment(.center))
            hint.padding(.top, 6)
            Spacer(minLength: 12)
        }
        .padding(.horizontal, 24)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .contentShape(Rectangle())
    }

    /// The same in one strip, where a question needs the room.
    private var strip: some View {
        who(HStack(spacing: 18) {
            face(60)
            VStack(alignment: .leading, spacing: 1) {
                Text(lead).font(.footnote).foregroundStyle(Theme.muted)
                HStack(alignment: .firstTextBaseline, spacing: 8) {
                    Text(scene.name)
                        .font(.title2.weight(.semibold))
                        .fontDesign(.rounded)
                        .foregroundStyle(Theme.ink)
                        .lineLimit(1)
                        .truncationMode(.tail)
                    clock.font(.footnote).lineLimit(1).fixedSize()
                }
                CallStateLine(look: scene.look, name: scene.name, asksToo: scene.opened != nil && scene.own != nil, font: .subheadline)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        }
        .padding(.leading, 22)
        .padding(.trailing, 16)
        .padding(.vertical, 12))
    }

    /// One line under the state, for what just matters.
    @ViewBuilder private var hint: some View {
        Group {
            if scene.rings {
                Text(scene.sheepdogSpeaks ? VoiceCallWords.sentenceHint : VoiceCallWords.soundHint)
                    .padding(.top, 14)
            } else if scene.look.kind == .reconnecting {
                Text(VoiceCallWords.reconnectHint)
            } else if scene.look.canResume, let problem = scene.problem {
                Text(problem).accessibilityIdentifier("call.problem")
            } else if scene.turnHint {
                Text(VoiceCallWords.turnHint)
            } else {
                TimelineView(.periodic(from: .now, by: 5)) { context in
                    // A space keeps the line's height: nothing above it moves.
                    Text(scene.endsSoon(context.date) ? VoiceCallWords.idleHint : " ")
                        .accessibilityHidden(!scene.endsSoon(context.date))
                }
            }
        }
        .font(.subheadline)
        .foregroundStyle(Theme.muted)
        .multilineTextAlignment(.center)
        .fixedSize(horizontal: false, vertical: true)
    }

    // MARK: - Questions

    private var ownContent: some View {
        VStack(spacing: 10) {
            strip
            Spacer(minLength: 4)
            ownHint
            ownCard
        }
        .padding(.bottom, 16)
    }

    private var ownHint: some View {
        Text(VoiceCallWords.ownQuestion(scene.look, name: scene.name, canInterrupt: scene.canInterrupt))
            .font(.body.weight(.semibold))
            .foregroundStyle(Theme.ink)
            .multilineTextAlignment(.center)
            .fixedSize(horizontal: false, vertical: true)
            .padding(.horizontal, 24)
            .accessibilitySortPriority(2)
            .accessibilityIdentifier("call.ownHint")
    }

    @ViewBuilder private var ownCard: some View {
        if let own = scene.own {
            card(own, accessory: nil)
                .transition(reduceMotion ? .opacity : .move(edge: .bottom).combined(with: .opacity))
        }
    }

    private func card(_ card: ApprovalFlow.Card, accessory: AnyView?) -> some View {
        let remote = actions.remote(card.pending.id)
        return ApprovalCardView(
            card: card,
            idPrefix: "call.question",
            remote: remote,
            accessory: accessory,
            answer: { actions.answer(card.pending.id, $0) }
        )
        .padding(.horizontal, 12)
        // A card is one question: another one is another view, with its own
        // half second before it takes a touch.
        .id(card.pending.id)
        .accessibilitySortPriority(2)
    }

    /// What is opened: an agent's question, or a project's decision.
    @ViewBuilder private func ask(_ ask: VoiceCallAsk) -> some View {
        switch ask {
        case let .question(question):
            card(question, accessory: AnyView(openedButtons))
        case let .decision(computerID, head, decision):
            let project = ProjectRoute(computerID: computerID, id: head.id)
            ProjectDecisionCard(
                decision: decision, name: head.name, answering: scene.answering, error: scene.answerError, accessory: AnyView(openedButtons),
                open: { actions.openProject(project) }, writeOwn: { actions.writeOwn(ask, decision) }, dismiss: { actions.dismiss(ask, decision) }, choose: { actions.choose(ask, decision, $0) }
            )
            .padding(.horizontal, 12)
            .modifier(StandsStill(mark: SettleMark(id: ask.id)))
            .id(ask.id)
            .accessibilitySortPriority(2)
        }
    }

    private var openedContent: some View {
        VStack(spacing: 10) {
            openedCard.padding(.top, 8)
            Spacer(minLength: 8)
            strip
        }
    }

    @ViewBuilder private var openedCard: some View {
        if let opened = scene.opened {
            ask(opened)
                .transition(reduceMotion ? .opacity : .move(edge: .top).combined(with: .opacity))
        }
    }

    /// "1 of 2 ›" and the way to close the card without an answer.
    private var openedButtons: some View {
        HStack(spacing: 0) {
            if scene.others.count > 1 {
                Button(action: actions.next) {
                    HStack(spacing: 4) {
                        Text("\(scene.openedIndex + 1) of \(scene.others.count)").monospacedDigit()
                        Image(systemName: "chevron.right").font(.caption.weight(.semibold))
                    }
                    .font(.footnote.weight(.semibold))
                    .foregroundStyle(Theme.blockedText)
                    .fixedSize()
                    .frame(minWidth: 44, minHeight: 44)
                    .contentShape(Rectangle())
                }
                .accessibilityLabel("Show the next question")
                .accessibilityValue("\(scene.openedIndex + 1) of \(scene.others.count)")
                .accessibilityIdentifier("call.next")
            }
            Button(action: actions.close) {
                Image(systemName: "xmark")
                    .font(.footnote.weight(.bold))
                    .foregroundStyle(Theme.ink)
                    .frame(width: 44, height: 44)
                    .contentShape(Rectangle())
            }
            .accessibilityLabel("Close, answer later")
            .accessibilityIdentifier("call.close")
        }
        .buttonStyle(.plain)
        // The 44 pt reach past the card's header line.
        .padding(.vertical, -13)
        .padding(.trailing, -10)
    }

    // MARK: - Below

    private var bottom: some View {
        VStack(spacing: 10) {
            if !scene.rings, scene.opened == nil || scene.look.canResume {
                HStack(spacing: 10) {
                    if scene.look.canResume { resumeButton } else { muteButton }
                    if !column, scene.opened == nil { chatButton }
                }
            }
            backButton
            if !scene.rings, scene.opened == nil, column || scene.own == nil { onHold }
        }
        .padding(.horizontal, 16)
        .padding(.top, 8)
        .padding(.bottom, column ? 20 : 10)
    }

    private var onHold: some View {
        Text(VoiceCallWords.onHold)
            .font(.footnote)
            .foregroundStyle(Theme.muted)
            .multilineTextAlignment(.center)
            .fixedSize(horizontal: false, vertical: true)
    }

    private var muteButton: some View {
        Button(action: actions.mute) {
            HStack(spacing: 9) {
                Image(systemName: scene.muted ? "mic.slash" : "mic").accessibilityHidden(true)
                Text(scene.muted ? "Unmute" : "Mute")
            }
        }
        .buttonStyle(CallButtonStyle(kind: scene.muted ? .unmute : .plain))
        .accessibilitySortPriority(3)
        .accessibilityIdentifier("call.mute")
    }

    /// In the place of Mute: until then nobody hears the person.
    private var resumeButton: some View {
        Button(action: actions.resume) {
            HStack(spacing: 9) {
                Image(systemName: "play.fill").accessibilityHidden(true)
                Text(VoiceCallWords.resume)
            }
        }
        .buttonStyle(CallButtonStyle(kind: .unmute))
        .accessibilityHint("Turns the sound of the call on again")
        .accessibilitySortPriority(3)
        .accessibilityIdentifier("call.resume")
    }

    private var chatButton: some View {
        Button(action: actions.openChat) {
            HStack(spacing: 9) {
                Image(systemName: "bubble.left").accessibilityHidden(true)
                Text("Open its chat")
            }
        }
        .buttonStyle(CallButtonStyle())
        .accessibilityIdentifier("call.chat")
    }

    private var backButton: some View {
        Button(action: actions.back) {
            if scene.rings {
                Text("Cancel")
            } else {
                HStack(spacing: 10) {
                    DogHead(size: 30)
                    Text(VoiceCallWords.backToSheepdog)
                }
            }
        }
        .buttonStyle(CallButtonStyle(kind: scene.rings ? .plain : .back, height: 56))
        .accessibilitySortPriority(4)
        .accessibilityIdentifier(scene.rings ? "call.cancel" : "call.back")
    }

    // MARK: - The largest text

    /// Everything but Back and Mute scrolls.
    private var largestContent: some View {
        VStack(alignment: .leading, spacing: 14) {
            if canShrink, scene.opened == nil { smallButton.padding(.leading, -12) }
            if let opened = scene.opened {
                ask(opened).padding(.horizontal, -12)
                largestWho(short: false)
            } else if let own = scene.own {
                largestWho(short: true)
                ownHint.padding(.horizontal, -24)
                card(own, accessory: nil).padding(.horizontal, -12)
            } else {
                largestWho(short: false)
                hint
            }
            if scene.look.canResume { resumeButton }
            othersLine.padding(.horizontal, -12)
            if !scene.rings, scene.opened == nil {
                if !column { chatButton }
                onHold
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.horizontal, 20)
        .padding(.vertical, 16)
    }

    private func largestWho(short: Bool) -> some View {
        who(VStack(alignment: .leading, spacing: 4) {
            face(short ? 60 : 84).padding(10)
            if !short { Text(lead).font(.subheadline).foregroundStyle(Theme.muted) }
            Text(scene.name)
                .font(.title.weight(.semibold))
                .fontDesign(.rounded)
                .foregroundStyle(Theme.ink)
                .lineLimit(2)
            if !short {
                clock.font(.subheadline)
                stateLine
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading))
    }

    private var largestBar: some View {
        HStack(spacing: 10) {
            // Resume has its word in the text above.
            if !scene.rings, !scene.look.canResume {
                CallMuteIcon(look: scene.look, muted: scene.muted, size: 64, action: actions.mute)
                    .accessibilitySortPriority(3)
            }
            Button(action: actions.back) {
                Text(scene.rings ? "Cancel" : VoiceCallWords.backToSheepdog)
                    .fixedSize(horizontal: false, vertical: true)
            }
            .buttonStyle(CallButtonStyle(kind: scene.rings ? .plain : .back, height: 64))
            .accessibilitySortPriority(4)
            .accessibilityIdentifier(scene.rings ? "call.cancel" : "call.back")
        }
        // Two lines at most: the bar must leave room to read.
        .dynamicTypeSize(...DynamicTypeSize.accessibility3)
        .padding(.horizontal, 16)
        .padding(.vertical, 12)
    }
}
