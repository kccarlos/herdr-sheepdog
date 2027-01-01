import Foundation
import SheepdogKit

/// What the Settings and Health panes read from the daemon's settings
/// routes: the orchestrator's model catalog, the push chattiness and
/// languages, and the voice providers, with the flags and errors of
/// switching them. Split out of `SessionViewModel` (phase 8), so a catalog
/// or an error changing re-renders the panes that show it and nothing else.
/// Requests go through the session's current computer (`current`), so a
/// late reply from a computer the app left lands nowhere.
@MainActor
@Observable
final class SettingsModel {
    /// The orchestrator's catalog and choice; nil until loaded.
    private(set) var brainModels: BrainModels?
    private(set) var switchingBrain = false
    var brainError: String?
    private(set) var orchestratorOff: OrchestratorOff?
    /// The push chattiness; nil until loaded, and without an orchestrator.
    private(set) var daemonSettings: DaemonSettings?
    var settingsError: String?
    /// nil until loaded.
    private(set) var voiceProviders: VoiceProviders? {
        didSet { onVoiceProvidersChange?() }
    }
    private(set) var switchingProvider = false
    var providerError: String?
    /// A `?refresh=1` GET for a fresher model list is running.
    private(set) var refreshingVoiceModels = false

    /// Set by the session: runs requests on the current computer and takes
    /// the two things a switch tells it.
    @ObservationIgnored weak var session: SessionViewModel?
    /// The audio engine's jitter-buffer profile follows the provider.
    @ObservationIgnored var onVoiceProvidersChange: (() -> Void)?
    /// Incremented on every computer switch so late completions and defers
    /// from the computer the app left never overwrite the new computer's state.
    @ObservationIgnored private var generation = 0

    /// The computer changed: what was loaded was the old one's.
    func clear() {
        generation &+= 1
        brainModels = nil
        switchingBrain = false
        brainError = nil
        orchestratorOff = nil
        daemonSettings = nil
        settingsError = nil
        voiceProviders = nil
        switchingProvider = false
        providerError = nil
        refreshingVoiceModels = false
    }

    static func isSuperseded(_ error: Error) -> Bool {
        error is ComputerFleet.Moved || error is ComputerModel.Stale || error is CancellationError
    }

    // MARK: Voice provider (GET/PUT /api/voice/provider[s])

    func loadVoiceProviders() async {
        guard let session, session.settings.endpoint != nil else { return }
        let gen = generation
        do {
            let list = try await session.current { try await $0.voiceProviders() }
            // A switch in flight answers with the new list itself; this
            // older one must not land after it.
            guard generation == gen, !switchingProvider else { return }
            #if DEBUG
            // The fixture daemon (`--voice=off`) lists no providers.
            if list.providers.isEmpty, DebugLaunch.fakeProviders {
                // Keeps a model picked before: the screen loads again when
                // the voice model list (a pushed page at large text) closes.
                voiceProviders = Self.fakeProviders(current: voiceProviders?.provider ?? "gemini", model: voiceProviders?.current?.model)
                return
            }
            #endif
            voiceProviders = list
            if list.providers.contains(where: \.wantsModelRefresh) {
                await refreshVoiceModels(gen: gen)
            }
        } catch where Self.isSuperseded(error) || generation != gen {
            return
        } catch {
            // Hidden rather than an error: the picker is a convenience, and
            // the connection itself reports what is wrong.
            SheepdogLog.session.error("voice providers: \(String(describing: error), privacy: .public)")
            voiceProviders = nil
        }
    }

    /// One more GET with `?refresh=1` when a model list came from the
    /// built-in list or a failed refresh: the picker stays usable on what
    /// it has, and updates in place. A failure keeps what is shown.
    private func refreshVoiceModels(gen: Int) async {
        guard let session, !refreshingVoiceModels else { return }
        refreshingVoiceModels = true
        defer { if generation == gen { refreshingVoiceModels = false } }
        guard let list = try? await session.current({ try await $0.voiceProviders(refresh: true) }),
              generation == gen, !switchingProvider else { return }
        voiceProviders = list
    }

    /// Switches the current provider to `modelID` (the daemon has it say a
    /// test sentence first). Only for a provider whose list carried
    /// `models`; a refusal leaves the selection where it was, with the
    /// daemon's reason in `providerError`.
    func selectVoiceModel(_ modelID: String) {
        guard let list = voiceProviders, let id = list.provider, let current = list.current, current.offersModels,
              modelID != current.model, !switchingProvider else { return }
        switchingProvider = true
        providerError = nil
        let gen = generation
        Task { [weak self] in
            guard let self, let session = self.session else { return }
            defer {
                if self.generation == gen { self.switchingProvider = false }
            }
            do {
                let reply = try await session.current { try await $0.setVoiceProvider(id, model: modelID) }
                guard self.generation == gen else { return }
                self.voiceProviders = reply
                session.voiceProviderSelected(reply.provider)
                Haptics.tap()
            } catch where Self.isSuperseded(error) || self.generation != gen {
                return
            } catch let error as DaemonError {
                #if DEBUG
                if DebugLaunch.fakeProviders {
                    self.voiceProviders = Self.fakeProviders(current: id, model: modelID)
                    return
                }
                #endif
                self.providerError = error.message
            } catch {
                self.providerError = error.localizedDescription
            }
            guard self.generation == gen else { return }
            await session.refreshState(quiet: true)
        }
    }

    func selectVoiceProvider(_ id: String) {
        guard id != voiceProviders?.provider, !switchingProvider else { return }
        switchingProvider = true
        providerError = nil
        let gen = generation
        Task { [weak self] in
            guard let self, let session = self.session else { return }
            defer {
                if self.generation == gen { self.switchingProvider = false }
            }
            do {
                let list = try await session.current { try await $0.setVoiceProvider(id) }
                guard self.generation == gen else { return }
                self.voiceProviders = list
                session.voiceProviderSelected(list.provider)
                Haptics.tap()
            } catch where Self.isSuperseded(error) || self.generation != gen {
                return
            } catch let error as DaemonError {
                #if DEBUG
                if DebugLaunch.fakeProviders {
                    self.voiceProviders = Self.fakeProviders(current: id)
                    session.voiceProviderSelected(id)
                    return
                }
                #endif
                self.providerError = error.message
            } catch {
                self.providerError = error.localizedDescription
            }
            guard self.generation == gen else { return }
            await session.refreshState(quiet: true)
        }
    }

    #if DEBUG
    /// The contract's example, for screenshots against a daemon that lists
    /// no voice providers (the `--voice=off` fixture daemon).
    static func fakeProviders(current: String, model: String? = nil) -> VoiceProviders {
        let gemini = current == "gemini" ? model ?? "gemini-live-1" : "gemini-live-1"
        return VoiceProviders(
            provider: current,
            model: current == "openai" ? "gpt-live-1" : gemini,
            providers: [
                VoiceProviderOption(id: "gemini", label: "Gemini Live", model: gemini, available: true,
                                    models: [VoiceModelChoice(id: "gemini-live-1", isDefault: true), VoiceModelChoice(id: "gemini-4-live"), VoiceModelChoice(id: "gemini-3.8-live")],
                                    defaultModel: "gemini-live-1", modelsSource: "live"),
                VoiceProviderOption(id: "openai", label: "GPT-Live", model: "gpt-live-1", available: true, billing: "per_minute",
                                    models: [VoiceModelChoice(id: "gpt-live-1", isDefault: true)], defaultModel: "gpt-live-1", modelsSource: "live"),
            ]
        )
    }
    #endif

    // MARK: Orchestrator models

    func loadBrainModels(provider: String? = nil) async {
        guard let session else { return }
        let gen = generation
        do {
            let loaded = try await session.current { try await $0.brainModels(provider: provider) }
            guard generation == gen else { return }
            brainModels = loaded
            brainError = nil
            orchestratorOff = nil
        } catch where Self.isSuperseded(error) || generation != gen {
            return
        } catch let off as OrchestratorOff {
            brainModels = nil
            brainError = nil
            orchestratorOff = off
        } catch let error as DaemonError {
            orchestratorOff = nil
            brainError = error.message
        } catch {
            orchestratorOff = nil
            brainError = error.localizedDescription
        }
    }

    /// The orchestrator picker: provider and model for the orchestrator's next turn.
    func selectBrain(provider: String?, model: String) {
        guard !switchingBrain else { return }
        switchingBrain = true
        brainError = nil
        let gen = generation
        Task { [weak self] in
            guard let self, let session = self.session else { return }
            defer {
                if self.generation == gen { self.switchingBrain = false }
            }
            do {
                let updated = try await session.current { try await $0.setBrainModel(provider: provider, model: model) }
                guard self.generation == gen else { return }
                self.brainModels = updated
                Haptics.tap()
            } catch where Self.isSuperseded(error) || self.generation != gen {
                return
            } catch let error as DaemonError {
                self.brainError = error.message
            } catch {
                self.brainError = error.localizedDescription
            }
            guard self.generation == gen else { return }
            await session.refreshState(quiet: true)
        }
    }

    // MARK: Chattiness and languages

    func loadDaemonSettings() async {
        guard let session else { return }
        let gen = generation
        do {
            let loaded = try await session.current { try await $0.settings() }
            guard generation == gen else { return }
            daemonSettings = loaded
            settingsError = nil
        } catch where Self.isSuperseded(error) || generation != gen {
            return
        } catch let error as DaemonError {
            // No orchestrator is a 503: hide the control, say why.
            daemonSettings = nil
            settingsError = error.message
        } catch {
            settingsError = error.localizedDescription
        }
    }

    func setChattiness(_ level: String) {
        guard level != daemonSettings?.chattiness else { return }
        let gen = generation
        Task { [weak self] in
            guard let self, let session = self.session else { return }
            do {
                let updated = try await session.current { try await $0.setChattiness(level) }
                guard self.generation == gen else { return }
                self.daemonSettings = updated
                self.settingsError = nil
                Haptics.tap()
            } catch where Self.isSuperseded(error) || self.generation != gen {
                return
            } catch let error as DaemonError {
                self.settingsError = error.message
            } catch {
                self.settingsError = error.localizedDescription
            }
        }
    }

    /// Sends the language preference (most preferred first); the
    /// daemon's reply replaces the local copy, so the screen shows what
    /// it kept.
    func setLanguages(_ codes: [String]) {
        guard codes != (daemonSettings?.languages ?? []) else { return }
        if var optimistic = daemonSettings {
            optimistic.languages = codes
            daemonSettings = optimistic
        }
        let gen = generation
        Task { [weak self] in
            guard let self, let session = self.session else { return }
            do {
                let updated = try await session.current { try await $0.setLanguages(codes) }
                guard self.generation == gen else { return }
                self.daemonSettings = updated
                self.settingsError = nil
                Haptics.tap()
            } catch where Self.isSuperseded(error) || self.generation != gen {
                return
            } catch {
                guard self.generation == gen else { return }
                // Back to what the daemon has, then say why it refused.
                await self.loadDaemonSettings()
                guard self.generation == gen else { return }
                self.settingsError = (error as? DaemonError)?.message ?? error.localizedDescription
            }
        }
    }

    /// Voice calls, agreed to or taken back. Returns why it did not work.
    func setVoiceCalls(_ on: Bool) async -> String? {
        guard let session else { return nil }
        let gen = generation
        do {
            let updated = try await session.current { try await $0.setVoiceCalls(on) }
            guard generation == gen else { return nil }
            daemonSettings = updated
            settingsError = nil
            return nil
        } catch where Self.isSuperseded(error) || generation != gen {
            return nil
        } catch {
            return (error as? DaemonError)?.message ?? error.localizedDescription
        }
    }

    /// Keep the computer awake while agents work. The switch moves at once
    /// and goes back when the daemon refuses.
    func setKeepAwake(_ on: Bool) {
        guard var optimistic = daemonSettings, on != optimistic.keepAwake else { return }
        optimistic.keepAwake = on
        daemonSettings = optimistic
        let gen = generation
        Task { [weak self] in
            guard let self, let session = self.session else { return }
            do {
                let updated = try await session.current { try await $0.setKeepAwake(on) }
                guard self.generation == gen else { return }
                self.daemonSettings = updated
                self.settingsError = nil
                Haptics.tap()
            } catch where Self.isSuperseded(error) || self.generation != gen {
                return
            } catch {
                await self.loadDaemonSettings()
                guard self.generation == gen else { return }
                self.settingsError = (error as? DaemonError)?.message ?? error.localizedDescription
            }
        }
    }

    /// The Health pane's fan-out: catalog, chattiness and providers at once.
    func loadAll() async {
        async let models: Void = loadBrainModels()
        async let chattiness: Void = loadDaemonSettings()
        async let providers: Void = loadVoiceProviders()
        _ = await (models, chattiness, providers)
    }
}
