import SheepdogKit
import SwiftUI

/// Settings ▸ Models: which model the voice talks with (the voice provider)
/// and which one thinks for it (the orchestrator). Pushed from Settings rather
/// than living in its form, because every choice here applies at once on
/// the daemon.
struct ModelsView: View {
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    var body: some View {
        Form {
            Group {
                voiceSection
                brainSection
            }
            .listRowBackground(Theme.card)
        }
        .onPaper()
        .navigationTitle("Models")
        .navigationBarTitleDisplayMode(.inline)
        .task {
            async let providers: Void = model.settingsModel.loadVoiceProviders()
            async let brain: Void = model.settingsModel.loadBrainModels()
            _ = await (providers, brain)
        }
        .accessibilityIdentifier("models.list")
    }

    /// Off is a normal state, in the words the web page and the herdr panel use.
    static func offText(canAdd: Bool) -> String {
        "Off on this computer." + (canAdd ? " To add one, run `sheepdog setup`." : "")
    }

    private func offLine(canAdd: Bool, id: String) -> some View {
        Text(LocalizedStringKey(Self.offText(canAdd: canAdd)))
            .foregroundStyle(.secondary)
            .accessibilityIdentifier(id)
    }

    // MARK: - Voice

    @ViewBuilder
    private var voiceSection: some View {
        Section {
            if model.noVoice {
                offLine(canAdd: model.voiceNotChosen, id: "models.voice.off")
            } else if let list = model.settingsModel.voiceProviders, !list.providers.isEmpty {
                ForEach(list.providers) { option in
                    Button {
                        model.settingsModel.selectVoiceProvider(option.id)
                    } label: {
                        HStack(alignment: .firstTextBaseline) {
                            VStack(alignment: .leading, spacing: 2) {
                                Text(option.displayName)
                                    .foregroundStyle(option.isAvailable ? Color(.label) : Color(.tertiaryLabel))
                                if let detail = Self.providerDetail(option) {
                                    Text(detail)
                                        .font(.caption)
                                        .foregroundStyle(option.isAvailable ? Color(.secondaryLabel) : Color(.tertiaryLabel))
                                }
                            }
                            Spacer()
                            if option.id == list.provider {
                                Image(systemName: "checkmark")
                                    .font(.body.weight(.semibold))
                                    .foregroundStyle(Theme.ink)
                            }
                        }
                        .frame(minHeight: 44)
                    }
                    .disabled(!option.isAvailable || model.settingsModel.switchingProvider)
                    .accessibilityIdentifier("settings.voiceProvider.\(option.id)")
                    .accessibilityAddTraits(option.id == list.provider ? .isSelected : [])
                }
                if let current = list.current, current.offersModels, let models = current.models, !models.isEmpty {
                    voiceModelRow(current, models: models)
                    if let note = current.modelsNote {
                        Text(note)
                            .font(.caption)
                            .foregroundStyle(.secondary)
                            .accessibilityIdentifier("models.voiceModel.note")
                    }
                }
                if model.settingsModel.switchingProvider {
                    HStack {
                        ProgressView()
                        Text("Switching the live session…")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                }
            } else {
                LabeledContent("Voice", value: model.voiceProviderDisplay ?? "—")
                    .accessibilityIdentifier("models.voice.current")
            }
            if let error = model.settingsModel.providerError {
                Text(error)
                    .font(.caption)
                    .foregroundStyle(Color(.systemRed))
            }
        } header: {
            Text("Voice")
        } footer: {
            if !model.noVoice { Text(voiceFooter) }
        }
    }

    /// The current provider's model: a menu when there is a choice, a
    /// plain row when there is one model. The ids wrap rather than
    /// truncate; at accessibility sizes the label sits above the menu.
    @ViewBuilder
    private func voiceModelRow(_ current: VoiceProviderOption, models: [VoiceModelChoice]) -> some View {
        let selected = current.model ?? current.defaultModel ?? models[0].id
        if models.count == 1 {
            LabeledContent("Voice model", value: selected)
                .accessibilityIdentifier("models.voiceModel")
        } else {
            let picker = Picker("Voice model", selection: Binding(
                get: { selected },
                set: { model.settingsModel.selectVoiceModel($0) }
            )) {
                ForEach(models) { choice in
                    Text(choice.isDefault == true ? "\(choice.id) (default)" : choice.id).tag(choice.id)
                }
            }
            HStack(spacing: 8) {
                fitted(picker)
                .disabled(model.settingsModel.switchingProvider)
                .accessibilityIdentifier("models.voiceModel")
                // The picker already reads its label and the chosen model.
                .accessibilityHint("Changing it restarts the live voice session.")
                if model.settingsModel.refreshingVoiceModels {
                    ProgressView()
                        .accessibilityLabel("Updating the model list")
                }
            }
        }
    }

    /// A menu cuts a long value at accessibility sizes: a list of its own then.
    @ViewBuilder private func fitted(_ picker: some View) -> some View {
        if dynamicTypeSize.isAccessibilitySize {
            picker.pickerStyle(.navigationLink)
        } else {
            picker.pickerStyle(.menu)
        }
    }

    static func providerDetail(_ option: VoiceProviderOption) -> String? {
        var parts: [String] = []
        if let model = option.model { parts.append(model) }
        if !option.isAvailable {
            parts.append(option.reason.map { "Unavailable — \($0)" } ?? "Unavailable")
        } else if option.billedPerMinute {
            parts.append("Billed per minute")
        }
        return parts.isEmpty ? nil : parts.joined(separator: " · ")
    }

    private var voiceFooter: String {
        guard let list = model.settingsModel.voiceProviders, !list.providers.isEmpty else {
            return "This daemon offers one voice; there is nothing to switch."
        }
        var text = "Which model \(model.voiceName) talks with. The daemon switches the live session at once; the conversation and your agents carry over."
        if list.current?.offersModels == true {
            text += " A new voice model first says one test sentence; one that cannot run is refused. The model is remembered for each provider."
        }
        if list.providers.contains(where: { $0.billedPerMinute }) {
            text += " GPT-Live is billed per minute of open session, whether anyone is talking or not — End the session when you are done."
        }
        return text
    }

    // MARK: - Orchestrator

    @ViewBuilder
    private var brainSection: some View {
        Section {
            if let off = model.settingsModel.orchestratorOff {
                offLine(canAdd: off.needsKey, id: "models.brain.off")
            } else if let models = model.settingsModel.brainModels {
                fitted(Picker("Provider", selection: Binding(
                    get: { models.provider },
                    set: { provider in
                        // A provider's catalog first, then a model from it.
                        Task {
                            await model.settingsModel.loadBrainModels(provider: provider)
                            guard let catalog = model.settingsModel.brainModels, catalog.modelsProvider == provider else { return }
                            if let first = catalog.defaultModelForSwitch {
                                model.settingsModel.selectBrain(provider: provider, model: first)
                            } else {
                                model.settingsModel.brainError = "No model list for \(provider)" + (catalog.error.map { ": \($0)" } ?? "") + " — the orchestrator was left as it is."
                            }
                        }
                    }
                )) {
                    ForEach(models.providers) { provider in
                        Text(provider.available ? provider.displayName : "\(provider.displayName) (\(provider.reason ?? "unavailable"))")
                            .tag(provider.id)
                    }
                })
                .disabled(model.settingsModel.switchingBrain)
                .accessibilityIdentifier("models.brainProvider")
                fitted(Picker("Model", selection: Binding(
                    get: { models.model },
                    set: { model.settingsModel.selectBrain(provider: models.provider, model: $0) }
                )) {
                    ForEach(models.choices) { choice in
                        Text(choice.displayName ?? choice.name).tag(choice.name)
                    }
                })
                .disabled(model.settingsModel.switchingBrain)
                .accessibilityIdentifier("models.brainModel")
                if let error = models.error, !error.isEmpty {
                    Text("Model list not fresh: \(error)").font(.caption).foregroundStyle(.secondary)
                }
                if let notice = models.notice, !notice.isEmpty {
                    Text(notice).font(.footnote).foregroundStyle(.secondary).accessibilityIdentifier("models.brainNotice")
                }
            } else if let brain = model.brain?.display {
                LabeledContent("Orchestrator", value: brain)
            } else {
                Text("Loading…").foregroundStyle(.secondary)
            }
            if model.settingsModel.switchingBrain {
                HStack { ProgressView(); Text("Switching…").font(.caption).foregroundStyle(.secondary) }
            }
            if let error = model.settingsModel.brainError {
                Text(error).font(.caption).foregroundStyle(Color(.systemRed))
            }
        } header: {
            Text("Orchestrator")
        } footer: {
            if model.settingsModel.orchestratorOff == nil {
                Text("The model that decides what \(model.voiceName) says and does. Takes effect on the orchestrator's next turn; the daemon keeps the choice across restarts.")
            }
        }
    }
}
