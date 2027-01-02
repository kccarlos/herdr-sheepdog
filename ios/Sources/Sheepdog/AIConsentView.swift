import SheepdogKit
import SwiftUI

/// What an AI personal assistant on the web gets, and the way there, for both places a person
/// decides about sharing. True before and after the shared gateway opens.
private let assistantFacts = "Only if you connect one. It gets your computer, folder, agent and project names, their states, what waits for you and, for plans, task titles and pull request links. Never your screens, commands or questions. It passes through a Cloudflare gateway, yours or the Sheepdog project's shared one. The gateway reads it in passing and stores no questions, answers, plans or files; its code is open source. Cloudflare also sees IP addresses. The gateway keeps your computer's name and sign-in records until you disconnect or 90 days unused, and Cloudflare can restore them for 30 more."

/// The one-time screen before the first real voice session or typed line:
/// what goes where, what the app's developer gets (never your voice, text or screens), and how to
/// take it back. After a withdrawal the same screen is the way back.
/// Agree is the only thing that turns sending on.
struct AIConsentView: View {
    private let consent: AIConsentModel
    let model: SessionViewModel

    init(model: SessionViewModel) {
        self.model = model
        consent = model.consent
    }

    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    private var withdrawn: Bool { consent.decision == .withdrawn }

    var body: some View {
        VStack(spacing: 0) {
            ScrollView {
                VStack(spacing: 14) {
                    MascotCard(name: "MascotListening", width: 100)
                        .frame(maxHeight: 110)
                        .padding(.top, 8)
                    Text(withdrawn ? "Sending to AI services is off" : model.showsNoVoice ? "What you type goes to AI services" : "Your voice goes to AI services")
                        .font(.title.weight(.bold))
                        .fontDesign(.rounded)
                        .foregroundStyle(Theme.ink)
                        .multilineTextAlignment(.center)
                        .fixedSize(horizontal: false, vertical: true)
                        .accessibilityAddTraits(.isHeader)
                        .accessibilityIdentifier("consent.title")
                    if withdrawn {
                    Text(lead)
                        .font(.body)
                        .foregroundStyle(Theme.muted)
                        .multilineTextAlignment(.center)
                        .fixedSize(horizontal: false, vertical: true)
                        .accessibilityIdentifier("consent.lead")
                    }
                    VStack(alignment: .leading, spacing: 16) {
                        fact("arrow.up.right", "What is sent",
                             (model.showsNoVoice ? "What you type (and what you say, if you add a voice)" : "What you say and type") + ", and what your agents' screens show. A photo you attach goes to your computer, and the coding agent you send it to passes it to its own AI service.")
                        fact("desktopcomputer", "Where it goes",
                             "To your own computer, then to \(model.aiServicesSummary). They have their own terms.")
                        fact("lock.shield", "What we get",
                             "Sheepdog's developer never sees your voice, typed lines, photos or screens. Our push relay forwards notifications it cannot read.")
                        fact("person.wave.2", "AI personal assistants", assistantFacts)
                    }
                    .padding(16)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(RoundedRectangle(cornerRadius: Theme.Radius.card).fill(Theme.card))
                    .overlay(RoundedRectangle(cornerRadius: Theme.Radius.card).strokeBorder(Theme.line, lineWidth: 1))
                    .padding(.top, 4)
                    Text("You can turn this off any time in Settings > Privacy.")
                        .font(.footnote)
                        .foregroundStyle(Theme.muted)
                        .multilineTextAlignment(.center)
                        .fixedSize(horizontal: false, vertical: true)
                }
                .padding(.horizontal, 24)
                .padding(.bottom, 12)
                // At the accessibility sizes the buttons scroll with the
                // text: pinned, they would leave a few lines to read.
                if dynamicTypeSize.isAccessibilitySize { buttons.padding(.top, 8) }
            }
            .scrollBounceBehavior(.basedOnSize)
            if !dynamicTypeSize.isAccessibilitySize { buttons.padding(.top, 8) }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Theme.surface.ignoresSafeArea())
        .interactiveDismissDisabled()
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("consent.screen")
    }

    private var buttons: some View {
            VStack(spacing: 4) {
                Button { model.agreeToAIServices() } label: {
                    Text(withdrawn ? "Turn it back on" : "Agree")
                        .font(.body.weight(.semibold))
                        .foregroundStyle(Theme.onAccent)
                        .frame(maxWidth: .infinity, minHeight: 50)
                        .background(Capsule().fill(Color.accentColor))
                }
                .buttonStyle(.plain)
                .accessibilityIdentifier("consent.agree")
                let secondary = dynamicTypeSize.isAccessibilitySize ? AnyLayout(VStackLayout(spacing: 0)) : AnyLayout(HStackLayout(spacing: 8))
                secondary {
                    Link(destination: SetupHelp.privacyURL) {
                        Text("Learn more")
                            .font(.body.weight(.medium))
                            .foregroundStyle(Theme.primaryText)
                            .frame(maxWidth: .infinity, minHeight: 44)
                    }
                    .accessibilityIdentifier("consent.learnMore")
                    Button { model.declineAIServices() } label: {
                        Text("Not now")
                            .font(.body.weight(.medium))
                            .foregroundStyle(Theme.muted)
                            .frame(maxWidth: .infinity, minHeight: 44)
                    }
                    .buttonStyle(.plain)
                    .accessibilityIdentifier("consent.notNow")
                }
            }
            .padding(.horizontal, 24)
            .padding(.bottom, 12)
    }

    private var lead: String {
        if withdrawn {
            return "While this is off, Sheepdog starts no voice session and sends no typed lines. Your agents keep working, and the demo still works."
        }
        return ""
    }

    private func fact(_ symbol: String, _ title: String, _ text: String) -> some View {
        HStack(alignment: .top, spacing: 12) {
            Image(systemName: symbol)
                .font(.body)
                .foregroundStyle(Theme.primaryText)
                .frame(width: 28)
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 2) {
                Text(title)
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(Theme.ink)
                Text(text)
                    .font(.subheadline)
                    .foregroundStyle(Theme.muted)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
        .accessibilityElement(children: .combine)
    }
}

/// Settings > Privacy: the switch that sends the voice and typed lines to
/// AI services, and where to read more. Off blocks both, with the consent
/// screen as the way back.
struct PrivacyView: View {
    @EnvironmentObject private var model: SessionViewModel
    let consent: AIConsentModel

    var body: some View {
        Form {
            Group {
                Section {
                    Toggle("Send to AI services", isOn: Binding(
                        get: { consent.isAllowed },
                        set: { on in
                            if on { model.agreeToAIServices() } else { model.withdrawFromAIServices() }
                        }
                    ))
                    .tint(Color.accentColor)
                    .accessibilityIdentifier("privacy.aiSwitch")
                } footer: {
                    Text(footer)
                        .accessibilityIdentifier("privacy.aiFooter")
                }
                Section {
                    Text(assistantFacts)
                        .font(.subheadline)
                        .accessibilityIdentifier("privacy.assistants")
                } header: {
                    Text("AI personal assistants")
                } footer: {
                    Text("The switch above does not affect them. To disconnect one, run sheepdog setup on your computer.")
                }
                Section {
                    Link(destination: SetupHelp.privacyURL) {
                        Label("Privacy policy", systemImage: "hand.raised")
                    }
                    .tint(Theme.primaryText)
                    .accessibilityIdentifier("privacy.policy")
                }
            }
            .listRowBackground(Theme.card)
        }
        .onPaper()
        .navigationTitle("Privacy")
        .navigationBarTitleDisplayMode(.inline)
        .accessibilityIdentifier("privacy.list")
    }

    private var footer: String {
        let where_ = "Your voice and typed lines go to your own computer and from there to \(model.aiServicesSummary). Sheepdog's developer never sees them."
        if consent.isAllowed { return where_ }
        return "Off: no voice session starts and no typed line is sent. Your agents keep working. " + where_
    }
}
