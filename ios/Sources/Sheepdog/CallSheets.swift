import SheepdogKit
import SwiftUI

/// The sheets before a voice call.
enum VoiceCallSheet: Equatable, Identifiable {
    /// The first time: what the person agrees to.
    case agree(VoiceCallee)
    /// Agreed, but this agent was started before.
    case started(VoiceCallee)
    case refused(VoiceCallee, VoiceCallRefusal)

    var id: String {
        switch self {
        case let .agree(callee): "agree.\(callee.paneID)"
        case let .started(callee): "started.\(callee.paneID)"
        case let .refused(callee, refusal): "refused.\(callee.paneID).\(refusal.reason.rawValue)"
        }
    }
}

/// One of them, wired to the session.
struct CallSheetView: View {
    let sheet: VoiceCallSheet
    @EnvironmentObject private var model: SessionViewModel

    private func close() { model.presentation.dismiss(.call(sheet)) }

    /// Nil where this computer's Sheepdog starts no agents.
    private var newAgent: (() -> Void)? {
        model.agentActionsAvailable ? { model.presentation.presentInstead(.newAgent) } : nil
    }

    var body: some View {
        switch sheet {
        case let .agree(callee):
            CallAgreementView(callee: callee, computer: model.currentComputerName, busy: model.calls.agreeing,
                              error: model.calls.agreeError, agree: { Task { _ = await model.calls.agree(callee) } }, close: close)
        case let .started(callee):
            CallNoteView(
                title: newAgent == nil ? "Calls are on." : "Calls are on. Start a new agent to talk.",
                text: "\(callee.name.isEmpty ? "This agent" : callee.name) was started before, so it can’t take calls. It goes on working as it is.",
                action: newAgent.map { CallNoteView.Action(title: "New agent", run: $0) }, later: "Later", close: close
            )
        case let .refused(callee, refusal):
            CallNoteView(
                title: VoiceCallWords.title(refusal.reason, name: callee.name),
                text: VoiceCallWords.sentence(refusal),
                action: action(refusal.reason, callee), later: "Not now", close: close
            )
        }
    }

    private func action(_ reason: VoiceCallRefusal.Reason, _ callee: VoiceCallee) -> CallNoteView.Action? {
        switch reason {
        case .noLine:
            return newAgent.map { CallNoteView.Action(title: "New agent", run: $0) }
        case .questionOpen:
            return CallNoteView.Action(title: "Show the question") { model.calls.showQuestion(of: callee, closing: sheet) }
        case .noVoice:
            return CallNoteView.Action(title: "Use here") {
                close()
                model.calls.useHere(callee)
            }
        case .agreeFirst, .otherComputer, .inCall, .notSupported, .typing, .notReady, .unknown:
            return nil
        }
    }
}

/// Filled with ink: what the sheet is for. Orange is Sheepdog's own.
private struct InkButtonStyle: ButtonStyle {
    @Environment(\.isEnabled) private var isEnabled

    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .font(.body.weight(.semibold))
            .foregroundStyle(Theme.surface)
            .multilineTextAlignment(.center)
            .padding(.horizontal, 16)
            .padding(.vertical, 8)
            .frame(maxWidth: .infinity, minHeight: 50)
            .background(RoundedRectangle(cornerRadius: 25, style: .continuous).fill(Theme.ink))
            .contentShape(RoundedRectangle(cornerRadius: 25, style: .continuous))
            .opacity(configuration.isPressed ? 0.7 : (isEnabled ? 1 : 0.45))
    }
}

/// As tall as what it says, and scrolling once that is more than the screen.
private struct FittedSheet<Content: View, Foot: View>: View {
    @ViewBuilder let content: () -> Content
    /// Stays in view at the largest text.
    @ViewBuilder let foot: () -> Foot
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @State private var contentHeight: CGFloat = 0
    @State private var footHeight: CGFloat = 0

    private var detents: Set<PresentationDetent> {
        guard !dynamicTypeSize.isAccessibilitySize, contentHeight > 0 else { return [.large] }
        return [.height(contentHeight + footHeight)]
    }

    var body: some View {
        VStack(spacing: 0) {
            ScrollView {
                content()
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(.horizontal, 20)
                    .padding(.top, 30)
                    .padding(.bottom, 12)
                    .onGeometryChange(for: CGFloat.self) { $0.size.height.rounded(.up) } action: { contentHeight = $0 }
            }
            .scrollBounceBehavior(.basedOnSize)
            foot()
                .padding(.horizontal, 16)
                .padding(.bottom, 12)
                .onGeometryChange(for: CGFloat.self) { $0.size.height.rounded(.up) } action: { footHeight = $0 }
        }
        .background(Theme.surface.ignoresSafeArea())
        .presentationBackground(Theme.surface)
        .presentationDetents(detents)
        .presentationDragIndicator(.visible)
    }
}

/// "Talk to blog directly?": where the microphone goes, who checks an approval,
/// what is kept and what it changes. Once; Agree is the only way on.
struct CallAgreementView: View {
    /// Nil from Settings.
    let callee: VoiceCallee?
    let computer: String
    let busy: Bool
    let error: String?
    let agree: () -> Void
    let close: () -> Void
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    private var program: VoiceCallProgram { callee?.program ?? .antigravity }
    private var largest: Bool { dynamicTypeSize.isAccessibilitySize }

    private var title: String {
        guard let name = callee?.name, !name.isEmpty else { return "Talk to your agent directly?" }
        return "Talk to \(name) directly?"
    }

    var body: some View {
        FittedSheet {
            VStack(alignment: .leading, spacing: 18) {
                Text(title)
                    .font(.title2.weight(.semibold))
                    .fontDesign(.rounded)
                    .foregroundStyle(Theme.ink)
                    .fixedSize(horizontal: false, vertical: true)
                    .accessibilityAddTraits(.isHeader)
                    .accessibilityIdentifier("call.agree.title")
                point("mic", "Your microphone goes to \(program.maker)",
                      "Through your own \(program.name) account on \(computer), not to Sheepdog’s voice service.")
                point("checkmark", "\(program.name) takes your approvals by voice",
                      "If you say yes, it may run a command. Sheepdog does not check it.")
                point("bubble.left", "Sheepdog does not record the call", "\(program.name) keeps it in its own chat.")
                point("plus", "New agents can take calls",
                      "Agents that run already cannot. On a Mac, new ones no longer use the Mac’s own microphone.")
                Text("You can switch this off in Settings.")
                    .font(.subheadline)
                    .foregroundStyle(Theme.muted)
                    .fixedSize(horizontal: false, vertical: true)
                if let error {
                    Label(error, systemImage: "exclamationmark.triangle.fill")
                        .font(.subheadline)
                        .foregroundStyle(Theme.danger)
                        .fixedSize(horizontal: false, vertical: true)
                        .accessibilityIdentifier("call.agree.error")
                }
                // After the last point at the largest text, so that it is read.
                if largest {
                    agreeButton
                    learnMore
                }
            }
        } foot: {
            if largest {
                Button("Not now", action: close)
                    .buttonStyle(PillButtonStyle())
                    .padding(.top, 10)
                    .accessibilityIdentifier("call.agree.notNow")
            } else {
                VStack(spacing: 4) {
                    agreeButton
                    HStack {
                        Button(action: close) {
                            Text("Not now")
                                .font(.subheadline.weight(.medium))
                                .foregroundStyle(Theme.muted)
                                .padding(.horizontal, 12)
                                .frame(minHeight: 44)
                                .contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)
                        .accessibilityIdentifier("call.agree.notNow")
                        Spacer(minLength: 8)
                        learnMore
                    }
                }
            }
        }
        .onChange(of: error) { if let error { AccessibilityNotification.Announcement(error).post() } }
    }

    private var agreeButton: some View {
        Button(action: agree) {
            HStack(spacing: 10) {
                Text("Agree")
                if busy { ProgressView().controlSize(.small).tint(Theme.surface) }
            }
        }
        .buttonStyle(InkButtonStyle())
        .disabled(busy)
        .accessibilityIdentifier("call.agree")
    }

    private var learnMore: some View {
        Link(destination: SetupHelp.privacyURL) {
            Text("Learn more")
                .font(.subheadline.weight(.medium))
                .foregroundStyle(Theme.primaryText)
                .padding(.horizontal, largest ? 0 : 12)
                .frame(minHeight: 44)
                .contentShape(Rectangle())
        }
        .accessibilityIdentifier("call.agree.learnMore")
    }

    private func point(_ symbol: String, _ title: String, _ text: String) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: 14) {
            if !largest {
                Image(systemName: symbol)
                    .font(.body.weight(.medium))
                    .foregroundStyle(Theme.ink)
                    .frame(width: 22)
                    .accessibilityHidden(true)
            }
            VStack(alignment: .leading, spacing: 2) {
                Text(title).font(.body.weight(.semibold)).foregroundStyle(Theme.ink)
                Text(text).font(.subheadline).foregroundStyle(Theme.muted)
            }
            .fixedSize(horizontal: false, vertical: true)
        }
        .accessibilityElement(children: .combine)
    }
}

/// A few words with one thing to do, or only OK.
struct CallNoteView: View {
    struct Action {
        let title: String
        let run: () -> Void
    }

    let title: String?
    let text: String
    let action: Action?
    /// The way out beside an action; alone it is OK.
    let later: String
    let close: () -> Void

    var body: some View {
        FittedSheet {
            VStack(alignment: .leading, spacing: 8) {
                if let title {
                    Text(title)
                        .font(.title2.weight(.semibold))
                        .fontDesign(.rounded)
                        .foregroundStyle(Theme.ink)
                        .fixedSize(horizontal: false, vertical: true)
                        .accessibilityAddTraits(.isHeader)
                        .accessibilityIdentifier("call.note.title")
                }
                Text(text)
                    .font(.body)
                    .foregroundStyle(Theme.ink)
                    .fixedSize(horizontal: false, vertical: true)
                    .accessibilityIdentifier("call.note.text")
            }
        } foot: {
            VStack(spacing: 4) {
                if let action {
                    Button(action.title, action: action.run)
                        .buttonStyle(InkButtonStyle())
                        .accessibilityIdentifier("call.note.action")
                    Button(action: close) {
                        Text(later)
                            .font(.subheadline.weight(.medium))
                            .foregroundStyle(Theme.muted)
                            .frame(maxWidth: .infinity, minHeight: 44)
                            .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .accessibilityIdentifier("call.note.close")
                } else {
                    Button("OK", action: close)
                        .buttonStyle(PillButtonStyle())
                        .accessibilityIdentifier("call.note.close")
                }
            }
            .padding(.top, 8)
        }
    }
}
