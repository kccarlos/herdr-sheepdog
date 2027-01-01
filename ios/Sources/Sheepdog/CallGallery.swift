#if DEBUG
import SheepdogKit
import SwiftUI

/// `-sheepdogCallGallery <state>`: one state of the voice call on the whole
/// screen, from fixed values, for screenshots and a look at the large text
/// sizes. The states are the cases of `Shown`; add `long` or `zh` after one for
/// a long or a Chinese name.
struct CallGallery: View {
    enum Shown: String {
        case ringing, sentence, listening, quiet, speaking, hint, muted, reconnecting
        case asks, asksMuted, others, other, otherBoth, decision, stopped
        case agree, started, cannot, elsewhere, question, device
        case rows, ends, wayIn, column, columnAsks
    }

    private static var arguments: [String] {
        let all = ProcessInfo.processInfo.arguments
        return all.firstIndex(of: "-sheepdogCallGallery").map { Array(all[($0 + 1)...].prefix { !$0.hasPrefix("-") }) } ?? []
    }

    private let state = CallGallery.arguments.first.flatMap(Shown.init(rawValue:)) ?? .listening
    private let name: String = {
        if CallGallery.arguments.contains("long") { return "newsletter-and-release-notes-for-the-shop" }
        if CallGallery.arguments.contains("zh") { return "家庭相册整理与照片备份" }
        return "blog"
    }()

    var body: some View {
        content
            .accessibilityElement(children: .contain)
            .accessibilityIdentifier("call.gallery.\(state.rawValue)")
    }

    private var callee: VoiceCallee { VoiceCallee(paneID: "w2:p1", name: name) }

    @ViewBuilder private var content: some View {
        switch state {
        case .agree:
            sheet { CallAgreementView(callee: callee, computer: "Work Mac", busy: false, error: nil, agree: {}, close: {}) }
        case .started:
            sheet {
                CallNoteView(title: "Calls are on. Start a new agent to talk.",
                             text: "\(name) was started before, so it can’t take calls. It goes on working as it is.",
                             action: .init(title: "New agent", run: {}), later: "Later", close: {})
            }
        case .cannot:
            refusal(.noLine, "It was started before calls were on, or outside Sheepdog. Start a new agent to talk.", "New agent")
        case .elsewhere:
            refusal(.otherComputer, VoiceCallRefusal.otherComputer.text, nil)
        case .question:
            refusal(.questionOpen, "This agent is waiting for an answer. Answer it first, then talk to it.", "Show the question")
        case .device:
            refusal(.noVoice, "", "Use here")
        case .rows: rows
        case .ends: ends
        case .wayIn: wayIn
        case .column, .columnAsks:
            HStack(spacing: 0) {
                Theme.surface.ignoresSafeArea()
                CallLargeView(scene: scene, actions: CallActions(), column: true).frame(width: VoiceCallPlace.columnWidth)
            }
        default:
            CallLargeView(scene: scene, actions: CallActions())
                .environment(\.callCard, VoiceCallCardContext(paneID: callee.paneID, name: name, paused: scene.opened != nil))
                .statusBarHidden()
        }
    }

    // MARK: - The large call

    private var scene: CallScene {
        var out = CallScene(name: name, program: "Antigravity", stage: .on, look: VoiceCallLook(.listening),
                            since: Date(timeIntervalSinceNow: -134))
        switch state {
        case .ringing, .sentence:
            out.stage = .ringing
            out.look = VoiceCallLook(.ringing)
            out.sheepdogSpeaks = state == .sentence
        case .quiet: out.endsSoon = { _ in true }
        case .speaking: out.look = VoiceCallLook(.speaking)
        case .hint:
            out.look = VoiceCallLook(.speaking)
            out.turnHint = true
        case .muted:
            out.look = VoiceCallLook(.muted)
            out.muted = true
        case .stopped:
            out.look = VoiceCallLook(.paused, canResume: true)
            out.problem = "iOS kept the audio for something else."
        case .reconnecting: out.look = VoiceCallLook(.reconnecting)
        case .asks, .columnAsks: out.own = own
        case .asksMuted:
            out.own = own
            out.look = VoiceCallLook(.muted)
            out.muted = true
        case .others, .column: out.others = [.question(shop), .question(payments)]
        case .decision:
            out.look = VoiceCallLook(.paused)
            out.others = [garden, .question(shop)]
            out.opened = garden
        case .other, .otherBoth:
            out.look = VoiceCallLook(.paused)
            out.others = [.question(shop), .question(payments)]
            out.opened = .question(shop)
            if state == .otherBoth { out.own = own }
        default: break
        }
        return out
    }

    private static func card(_ id: String, pane: String, agent: String, question: String, command: String?) -> ApprovalFlow.Card {
        ApprovalFlow.Card(pending: PendingAction(
            id: id, paneID: pane, kind: "answer_prompt", question: question,
            options: [PendingOption(index: 0, label: "Yes"),
                      PendingOption(index: 1, label: "Yes, and always allow it in this conversation"),
                      PendingOption(index: 2, label: "No")],
            agent: agent, command: command
        ))
    }

    private var own: ApprovalFlow.Card {
        Self.card("q1", pane: callee.paneID, agent: name, question: "\(name) asks to run npm run build in site", command: "npm run build")
    }

    private var shop: ApprovalFlow.Card {
        Self.card("q2", pane: "w1:p1", agent: "Shop tests", question: "Shop tests asks to run npm test in shop", command: "npm test")
    }

    private var garden: VoiceCallAsk {
        .decision(computerID: "mac", head: ProjectHead(id: "p1", name: "Garden site"),
                  ProjectDecision(n: 1, text: "Keep the old blog, or drop it?", options: ["Keep it", "Drop it", "Keep it, but take it out of the menu"],
                                  reason: "Nothing links to it but the menu."))
    }

    private var payments: ApprovalFlow.Card {
        Self.card("q3", pane: "w3:p1", agent: "payments", question: "Keep the old refund rule?", command: nil)
    }

    // MARK: - The rest

    private func sheet<Content: View>(@ViewBuilder _ content: @escaping () -> Content) -> some View {
        Theme.surface.ignoresSafeArea().sheet(isPresented: .constant(true), content: content)
    }

    private func refusal(_ reason: VoiceCallRefusal.Reason, _ text: String, _ button: String?) -> some View {
        sheet {
            CallNoteView(title: VoiceCallWords.title(reason, name: name),
                         text: VoiceCallWords.sentence(VoiceCallRefusal(reason: reason, text: text)),
                         action: button.map { CallNoteView.Action(title: $0, run: {}) }, later: "Not now", close: {})
        }
    }

    private func page<Content: View>(@ViewBuilder _ content: () -> Content) -> some View {
        ScrollView {
            VStack(spacing: 16) { content() }.padding(12)
        }
        .background(Theme.surface.ignoresSafeArea())
    }

    private func row(_ look: VoiceCallLook, muted: Bool = false, asks: Bool = false) -> some View {
        CallRow(name: name, program: "Antigravity", look: look, since: Date(timeIntervalSinceNow: -134), muted: muted, asks: asks,
                show: {}, mute: {}, resume: {}, back: {})
    }

    private var rows: some View {
        page {
            row(VoiceCallLook(.listening))
            row(VoiceCallLook(.speaking))
            row(VoiceCallLook(.muted), muted: true)
            row(VoiceCallLook(.paused))
            row(VoiceCallLook(.paused, canResume: true))
            row(VoiceCallLook(.reconnecting))
            row(VoiceCallLook(.listening), asks: true)
            row(VoiceCallLook(.muted), muted: true, asks: true)
            CallOthersLine(name: "Shop tests", count: 1, open: {}).onCallGround()
            CallOthersLine(name: name, count: 2, open: {}).onCallGround()
        }
    }

    private func end(_ reason: VoiceCallEndReason, _ text: String) -> some View {
        CallEndLine(ended: .init(callee: callee, reason: reason, text: text), act: {}, close: {})
    }

    private var ends: some View {
        page {
            end(.hungUp, "The blog agent hung up.")
            end(.noAnswer, "Could not reach the blog agent. Antigravity says: Voice chat is not available in your region.")
            end(.replaced, VoiceCallEndReason.replacedText)
            end(.idle, "The call ended because nobody spoke for 10 minutes.")
            end(.failed, "The call ended because the sound no longer got through.")
        }
    }

    @FocusState private var focused: Bool

    private func field(can: Bool, text: String = "") -> some View {
        TerminalComposer(text: .constant(text), placeholder: "Ask \(name)…", enabled: true, sending: false, canStop: false,
                         focused: $focused, onSend: {}, onStop: {}, talk: TalkToIt(can: can, name: name, action: {}),
                         leading: { Image(systemName: "plus") })
    }

    private var wayIn: some View {
        page {
            field(can: true)
            field(can: false)
            field(can: true, text: "Draft the post")
        }
    }
}
#endif
