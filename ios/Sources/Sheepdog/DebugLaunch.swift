import Foundation
import SheepdogKit

#if DEBUG
/// Every `-sheepdog*` launch argument the debug app and the UI tests read,
/// gathered in one place instead of a `ProcessInfo.processInfo.arguments`
/// scattered through `SheepdogApp` and `SessionViewModel`. Debug builds only:
/// nothing here compiles into a release.
enum DebugLaunch {
    private static var arguments: [String] { ProcessInfo.processInfo.arguments }

    /// `-sheepdogResetState`: the walkthrough and screenshots start from a
    /// clean slate rather than whatever the last run saved.
    static var resetState: Bool { arguments.contains("-sheepdogResetState") }
    /// When the process started: an agent window that appears within a few
    /// seconds of it was restored from the last run, which a reset closes.
    static let launchedAt = Date()
    /// `-sheepdogProbeArgs`: puts an invisible element on the main screen, so
    /// a UI test can tell its launch arguments reached the app (a launch that
    /// joins a background launch of the app has none; see `noLiveActivity`).
    static var probeArgs: Bool { arguments.contains("-sheepdogProbeArgs") }
    /// No Live Activity for the voice session in a UI test or screenshot run
    /// (any `-sheepdog…` argument), unless `-sheepdogDemoLiveActivity` asks for
    /// one. A test that ends with the app killed mid-session leaves its
    /// activity behind. When Xcode reinstalls the app for the next
    /// `xcodebuild` run, the system ends that activity and launches the app in
    /// the background to tell it; if that launch beats XCUITest's own, the
    /// test's launch joins the background process, which has no arguments
    /// (seen in ReconnectUITests, 3 runs in 12, after any earlier voice test).
    static var noLiveActivity: Bool {
        demoLiveActivity == nil && arguments.contains { $0.hasPrefix("-sheepdog") }
    }
    /// `-sheepdogResetHints`: clears the one-time hints (also implied by
    /// `resetState`).
    static var resetHints: Bool { arguments.contains("-sheepdogResetHints") }
    /// `-sheepdogFakeVoice`: the voice states without a live session or a
    /// microphone.
    static var fakeVoice: Bool { arguments.contains("-sheepdogFakeVoice") }
    /// `-sheepdogFakeProviders`: the contract's example provider list,
    /// against a `--voice=off` daemon that reports none.
    static var fakeProviders: Bool { arguments.contains("-sheepdogFakeProviders") }
    /// `-sheepdogAskPush`: ask for notification permission after connecting
    /// even when started with `-sheepdogAddress` (the UI tests otherwise
    /// skip it, so no system alert covers what they tap).
    static var askPush: Bool { arguments.contains("-sheepdogAskPush") }
    /// `-sheepdogDemoSilent`: the demo without speech synthesis or speech
    /// recognition, so no audio unit starts and no permission is asked.
    /// For the UI tests: on Xcode Cloud's simulators the audio server hangs
    /// and the app aborts in `AURemoteIO::Initialize` (an RPC timeout).
    static var demoSilent: Bool { arguments.contains("-sheepdogDemoSilent") }
    /// `-sheepdogAskPrimers`: show the permission primers even when the
    /// UI tests start configured.
    static var askPrimers: Bool { arguments.contains("-sheepdogAskPrimers") }
    /// `-sheepdogAskConsent`: ask for the AI-services consent even when a
    /// UI test starts configured (the tests otherwise skip it).
    static var askConsent: Bool { arguments.contains("-sheepdogAskConsent") }
    /// `-sheepdogOpenDemo`: open the offline demo at launch, for the
    /// redesign screenshots (`RedesignShotsUITests`).
    static var openDemo: Bool { arguments.contains("-sheepdogOpenDemo") }
    /// `-sheepdogDemoPaused`: the demo's script never moves on (its clock
    /// stays at the start), so no agent finishes or asks: a UI test sees
    /// the opening state for as long as it needs, on a Mac of any speed.
    static var demoPaused: Bool { arguments.contains("-sheepdogDemoPaused") }
    /// `-sheepdogDemoClock HH:mm`: the demo's clock starts at that time today
    /// (its timestamps and "just now" durations follow), so the App Store
    /// screenshots agree with their 9:41 status bar.
    static var demoClockOffset: TimeInterval {
        guard let i = arguments.firstIndex(of: "-sheepdogDemoClock"), i + 1 < arguments.count else { return 0 }
        let parts = arguments[i + 1].split(separator: ":").compactMap { Int($0) }
        guard parts.count == 2, let target = Calendar.current.date(bySettingHour: parts[0], minute: parts[1], second: 0, of: Date()) else { return 0 }
        return target.timeIntervalSince(Date())
    }
    /// `-sheepdogRenderChurn`: the session view model announces a change
    /// ten times a second, as it does during a live voice session, so a
    /// UI test catches a view whose identity changes on every re-render (a
    /// sheet that closes and reopens forever) and a menu that flickers or
    /// closes while open.
    static var renderChurn: Bool { arguments.contains("-sheepdogRenderChurn") || renderChurnDelay > 0 }
    /// `-sheepdogRenderChurnAfter <seconds>`: the same churn, starting that
    /// long after launch, so a UI test can first tap its way to a screen.
    static var renderChurnDelay: Double {
        guard let i = arguments.firstIndex(of: "-sheepdogRenderChurnAfter"), i + 1 < arguments.count else { return 0 }
        return Double(arguments[i + 1]) ?? 0
    }
    /// `-sheepdogFrameChurn`: the demo's terminal moves a working agent's
    /// status line twenty times a second instead of once, so a UI test can
    /// count what re-renders per frame.
    static var frameChurn: Bool { arguments.contains("-sheepdogFrameChurn") }
    /// `-sheepdogCountRenders`: count model and window change
    /// announcements, terminal frames and the menus' body evaluations
    /// (`RenderProbe`), shown in a hidden element `debug.renders`.
    static var countRenders: Bool { arguments.contains("-sheepdogCountRenders") }
    /// `-sheepdogNoAnimations`: no UIKit or SwiftUI animations
    /// (`AppDelegate`, `View.debugAnimationsOff()`), for the UI tests that
    /// tap through screens: on a slow Mac a tap landed on a sheet or menu
    /// still moving in and was lost. The recordings and screenshots keep
    /// the motion.
    static var noAnimations: Bool { arguments.contains("-sheepdogNoAnimations") }
    /// MEASUREMENT BRANCH ONLY. `-sheepdogMenuMeasure`: the churn (if asked
    /// for) and the animations (held by `-sheepdogNoAnimations`) wait for the
    /// test's start signal, and the churn ends at its stop signal (`MenuMeasure`).
    static var menuMeasure: Bool { arguments.contains("-sheepdogMenuMeasure") }
    /// MEASUREMENT BRANCH ONLY. `-sheepdogMenuTick`: the positive control. The
    /// shell's ⋯ menu shows a counter that moves with the churn.
    static var menuTick: Bool { arguments.contains("-sheepdogMenuTick") }
    /// MEASUREMENT BRANCH ONLY. One suspect each, switched off:
    /// `-sheepdogMenuExpEnv`: the environment's actions (open a window, open
    /// a card, report a cover) are the same values on every render;
    /// `-sheepdogMenuExpDest`: the shell is pushed without its outer view,
    /// which observes the session;
    /// `-sheepdogMenuExpRoot`: the iPhone's NavigationStack sits in a view
    /// that does not observe the session.
    static var menuExpEnv: Bool { arguments.contains("-sheepdogMenuExpEnv") }
    static var menuExpDest: Bool { arguments.contains("-sheepdogMenuExpDest") }
    static var menuExpRoot: Bool { arguments.contains("-sheepdogMenuExpRoot") }
    /// `-sheepdogMenuExpBlank` (with Root): while a window is pushed, the
    /// stack's root is a blank view, so the root page re-renders nothing in it.
    static var menuExpBlank: Bool { arguments.contains("-sheepdogMenuExpBlank") }
    /// `-sheepdogMenuProbes`: the probes that could change what they measure
    /// (the toolbar's environment probe, the UIKit setter swizzles).
    static var menuProbes: Bool { arguments.contains("-sheepdogMenuProbes") }
    /// `-sheepdogMenuExpUIKit`: the shell's ⋯ menu on a plain UIKit button.
    static var menuExpUIKit: Bool { arguments.contains("-sheepdogMenuExpUIKit") }
    /// `-sheepdogDark`: dark mode for screenshots on a real device, whose setting stays as it is.
    static var dark: Bool { arguments.contains("-sheepdogDark") }

    /// `-sheepdogNoNetwork`: the phone has no network (a fixed path instead
    /// of `NWPathMonitor`), for the "No network" screens and their test.
    static var noNetwork: Bool { arguments.contains("-sheepdogNoNetwork") }
    /// `-sheepdogDemoUpdate`: the demo's daemon reports a newer release,
    /// so the update notice can be filmed without an older daemon
    /// (dev/launch-video.md, shot 10b).
    static var demoUpdate: UpdateInfo? { demoUpdate(arguments: arguments) }
    static func demoUpdate(arguments: [String]) -> UpdateInfo? {
        guard arguments.contains("-sheepdogDemoUpdate") else { return nil }
        return UpdateInfo(current: "v0.1.16", latest: "v0.1.17", available: true, how: "brew upgrade sheepdog", autoRestart: true)
    }
    /// `-sheepdogDemoRecording`: a prompt sent to a demo agent is answered
    /// as a daemon answers it, for the launch video's shot 8.
    static var demoRecording: Bool { arguments.contains("-sheepdogDemoRecording") }
    /// `-sheepdogSplashHold`: keep the splash up, for its screenshot.
    static var splashHold: Bool { arguments.contains("-sheepdogSplashHold") }
    /// `-sheepdogDemoMarkdown`: adds a finished agent whose task and last
    /// message are markdown, for screenshots (the fixture daemon cannot
    /// produce a worker transcript).
    static var demoMarkdown: Bool { arguments.contains("-sheepdogDemoMarkdown") }
    /// `-sheepdogDemoCard`: the demo asks "Show me the agents" by itself
    /// once the script has news (about 18 s in), so its card opens for screenshots.
    static var demoCard: Bool { arguments.contains("-sheepdogDemoCard") }
    /// `-sheepdogCardLabelSeconds <seconds>`: how long the card label
    /// stays (5 by default), so a slow CI Mac's test still sees it.
    static var cardLabelSeconds: Double {
        guard let i = arguments.firstIndex(of: "-sheepdogCardLabelSeconds"), i + 1 < arguments.count,
              let seconds = Double(arguments[i + 1]) else { return CardLabelState.duration }
        return seconds
    }
    /// `-sheepdogDemoCardAfter <seconds>`: with `-sheepdogDemoCard`, when
    /// the card comes (18 by default), so a test can first open another
    /// screen.
    static var demoCardDelay: Int {
        guard let i = arguments.firstIndex(of: "-sheepdogDemoCardAfter"), i + 1 < arguments.count,
              let seconds = Int(arguments[i + 1]) else { return 18 }
        return seconds
    }
    /// `-sheepdogDemoCardOn agents|draft`: with `-sheepdogDemoCard`, the
    /// delay starts when the Agents pane first appears, or an agent
    /// window's composer first holds text (so it has the keyboard), not at
    /// launch: a test sees the card arrive over that screen however long
    /// the launch took.
    static var demoCardOn: String? {
        guard let i = arguments.firstIndex(of: "-sheepdogDemoCardOn"), i + 1 < arguments.count else { return nil }
        let on = arguments[i + 1]
        precondition(["agents", "draft"].contains(on), "-sheepdogDemoCardOn agents|draft, not \(on)")
        return on
    }
    /// `-sheepdogDemoLiveActivity speaking|muted|listening`: show the voice
    /// session's Live Activity with two agents waiting, without a session,
    /// for the lock-screen and Dynamic Island screenshots.
    static var demoLiveActivity: SessionState? {
        guard let i = arguments.firstIndex(of: "-sheepdogDemoLiveActivity"), i + 1 < arguments.count else { return nil }
        return SessionState(rawValue: arguments[i + 1])
    }
    /// `-sheepdogDemoTerm busy|gone|herdr`: the demo's live window answers
    /// every open that way, for screenshots and UI tests of the observe
    /// banner and the error states.
    static var demoTerm: DemoTermTransport.Behavior {
        guard let i = arguments.firstIndex(of: "-sheepdogDemoTerm"), i + 1 < arguments.count else { return .normal }
        return DemoTermTransport.Behavior(rawValue: arguments[i + 1]) ?? .normal
    }
    /// `-sheepdogDemoNoFolders`: the demo without the folder picker, like a
    /// daemon older than `folders` (New agent's typed path).
    static var demoNoFolders: Bool { arguments.contains("-sheepdogDemoNoFolders") }
    /// `-sheepdogDemoSecondQuestion`: a second agent waits too, so two
    /// questions float at once (screenshots; its answer goes nowhere).
    static var demoSecondQuestion: Bool { arguments.contains("-sheepdogDemoSecondQuestion") }
    /// `-sheepdogDemoLongQuestion`: codex-payments asks a three-option
    /// question with descriptions instead of its command approval
    /// (`DemoWorld.longQuestion`), which goes to the compact bar on a phone.
    static var demoLongQuestion: Bool { arguments.contains("-sheepdogDemoLongQuestion") }
    /// `-sheepdogDemoAttention`: the demo with a fixed agent list and nothing
    /// scripted to change it: one unread done agent, one read one, one
    /// waiting and one working (`DemoWorld.seedAttention`), for the unread,
    /// pin and mute tests and screenshots.
    static var demoAttention: Bool { arguments.contains("-sheepdogDemoAttention") }
    static let secondQuestionAgent = Agent(
        paneID: "demo-blog", alias: "blog", kind: "claude", state: .blocked, stateSince: Date().addingTimeInterval(-60)
    )
    static let secondQuestion = PendingAction(
        id: "demo-blog-q", paneID: "demo-blog", kind: "answer_prompt",
        options: [PendingOption(index: 1, label: "Publish", isDefault: true), PendingOption(index: 2, label: "Not yet")],
        agent: "blog", summary: "Publish the draft to the staging site?"
    )
    /// The agent `-sheepdogDemoMarkdown` adds.
    static let markdownAgent = Agent(
        paneID: "demo-md", alias: "docs", kind: "claude", state: .done, stateSince: Date().addingTimeInterval(-240),
        lastTask: "Write the **install** section of the README and check `make install` on a clean machine",
        journal: [
            Agent.JournalEntry(at: Date().addingTimeInterval(-1500), event: "stop", lastAssistant: "Read the Makefile; install needs a PREFIX."),
            Agent.JournalEntry(at: Date().addingTimeInterval(-1080), event: "stop", lastAssistant: "Tried make install on a clean user: it needs ~/.local/bin on PATH."),
            Agent.JournalEntry(at: Date().addingTimeInterval(-600), event: "stop", lastAssistant: "Drafted the Install section; checking the macOS note."),
            Agent.JournalEntry(
            at: Date().addingTimeInterval(-240), event: "done",
            lastAssistant: "## Summary\nDone. The README now has an *Install* section:\n\n- `make install` copies the binary to `~/.local/bin`\n- a note on **unlinking first** on macOS\n1. build\n2. install\n\n```\nmake build && make install\n```\nSee [the docs](https://github.com/kccarlos/herdr-sheepdog).",
            filesTouched: ["README.md"], tools: ["Edit": 3, "Bash": 2]
        ),
        ]
    )
    /// `-sheepdogAddress 127.0.0.1:7799`: start configured, for the history
    /// walkthrough and screenshots.
    static var address: String? {
        guard let i = arguments.firstIndex(of: "-sheepdogAddress"), i + 1 < arguments.count else { return nil }
        return arguments[i + 1]
    }
    /// `-sheepdogComputers "Work Mac=127.0.0.1:7801;Home Mac=127.0.0.1:7802"`:
    /// start with these loopback fixture daemons as paired computers (plain
    /// HTTP, no pin), ids `fixture-1`, `fixture-2`, …, the first one
    /// current. For the several-computers tests and screenshots.
    static var computers: [PairedComputer]? {
        guard let i = arguments.firstIndex(of: "-sheepdogComputers"), i + 1 < arguments.count else { return nil }
        return arguments[i + 1].split(separator: ";").enumerated().compactMap { n, entry in
            let parts = entry.split(separator: "=", maxSplits: 1).map(String.init)
            guard parts.count == 2 else { return nil }
            var computer = PairedComputer(daemonID: "fixture-\(n + 1)", name: parts[0], addresses: [parts[1]], pin: "",
                                          deviceID: "", pairedAt: Date(timeIntervalSince1970: 1_800_000_000 + Double(n)))
            // -sheepdogScreenMacFound: each was seen as a Mac with Screen Sharing (a loopback fixture is never probed).
            if arguments.contains("-sheepdogScreenMacFound") { computer.screenSharing = ScreenSharingCheck(result: .mac, checkedAt: Date()) }
            return computer
        }
    }
}

/// Drives the voice states without a live session or a microphone
/// (`-sheepdogFakeVoice`): a slow sine for the mic level and matching gate
/// diagnostics, so screenshots and UI tests against a `--voice=off` daemon
/// show something moving.
struct FakeVoiceDriver {
    private var phase = 0.0

    mutating func tick(talkMode: TalkMode, holding: Bool, isMuted: Bool) -> (level: Float, diagnostics: CaptureGate.Diagnostics) {
        phase += 0.35
        let speakingNow = !isMuted && (talkMode == .openMic || holding)
        let level: Float = speakingNow ? Float(0.25 + 0.2 * sin(phase)) : 0
        let diagnostics = CaptureGate.Diagnostics(
            levelDBFS: speakingNow ? -31 + 4 * sin(phase) : -58,
            floorDBFS: -62,
            marginDB: 6,
            isOpen: speakingNow,
            opens: 4,
            spuriousOpens: 0,
            gatedFrames: 812,
            peak: speakingNow ? 9_400 : 30,
            manual: talkMode == .holdToTalk ? holding : nil
        )
        return (level, diagnostics)
    }
}
#endif
