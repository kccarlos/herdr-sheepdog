import SheepdogKit
import SwiftUI
import UIKit

/// Settings > Voice: voice calls, off until the person has agreed. Only with a
/// daemon that knows them.
struct VoiceCallsSection: View {
    @EnvironmentObject private var model: SessionViewModel
    @State private var asking = false
    /// The switch was moved and the computer has not answered.
    @State private var busy = false
    @State private var error: String?

    private var agreement: VoiceCallAgreement? { model.settingsModel.daemonSettings?.voiceCalls }

    /// "Agreed on iPhone, 1 January".
    private var agreed: String? {
        agreement.flatMap {
            VoiceCallWords.agreed($0, ownDevice: model.settings.computers.computer(model.currentComputerID)?.deviceID,
                                  ownName: UIDevice.current.model) { $0.formatted(.dateTime.day().month(.wide)) }
        }
    }

    var body: some View {
        if let agreement {
            Section {
                Toggle(isOn: Binding(get: { agreement.on }, set: { $0 ? ask() : switchOff() })) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text("Voice calls")
                        if let agreed {
                            Text(agreed)
                                .font(.footnote)
                                .foregroundStyle(.secondary)
                                .accessibilityIdentifier("settings.voiceCalls.agreed")
                        }
                    }
                }
                .disabled(busy)
                .accessibilityIdentifier("settings.voiceCalls")
                .sheet(isPresented: $asking) {
                    CallAgreementView(
                        callee: nil, computer: model.currentComputerName, busy: model.calls.agreeing, error: model.calls.agreeError,
                        agree: { Task { if await model.calls.agree(nil) { asking = false } } },
                        close: { asking = false }
                    )
                }
                if let error {
                    Label(error, systemImage: "exclamationmark.triangle.fill")
                        .font(.footnote)
                        .foregroundStyle(Theme.danger)
                        .fixedSize(horizontal: false, vertical: true)
                }
            } footer: {
                Text("You talk to an agent’s own voice, such as Antigravity’s. Your microphone then goes to its maker. Switching it off ends a call that is on.")
            }
        }
    }

    private func ask() {
        error = nil
        model.calls.forgetError()
        asking = true
    }

    private func switchOff() {
        busy = true
        error = nil
        Task {
            error = await model.settingsModel.setVoiceCalls(false)
            busy = false
        }
    }
}
