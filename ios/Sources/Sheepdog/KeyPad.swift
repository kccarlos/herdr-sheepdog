import SheepdogKit
import SwiftUI
import UIKit.UIGestureRecognizerSubclass

/// The keys of one window: when a press counts (`KeyClock`), and a held arrow (`KeyRepeat`). Every way
/// into the terminal asks it first, so that no key meant for the terminal answers a question that has
/// just come: the bar, the keys under ···, typing mode, a keyboard, a paste and a tap on the screen.
@MainActor
@Observable
final class KeyPad {
    private struct Held {
        let key: TermKey
        /// The agent's, when it began.
        let state: Agent.State?
        var beats: KeyRepeat
    }

    private(set) var clock = KeyClock()
    /// Pale but esc: a question has just come.
    private(set) var isPale = false
    /// Claude Code's own line is empty, as far as the screen says.
    private(set) var lineIsEmpty = false

    @ObservationIgnored weak var window: AgentWindowController?
    /// Milliseconds since the start of the device, as a touch has them.
    @ObservationIgnored var now: () -> Int = { Int(ProcessInfo.processInfo.systemUptime * 1000) }
    @ObservationIgnored private var wait: Task<Void, Never>?

    /// When the finger that is on the keys, or has just left them, came down.
    @ObservationIgnored private var touch: Int?
    @ObservationIgnored private var held: Held?
    @ObservationIgnored private var beating: Task<Void, Never>?
    /// The touch whose keys have gone out already: its lift is no key more.
    @ObservationIgnored private var repeated: Int?
    /// The last one that repeats has left.
    @ObservationIgnored private var lineIsFree = true
    @ObservationIgnored private var state: Agent.State?
    /// What a keyboard sent while the keys were dead. A key that is still held goes on by itself.
    @ObservationIgnored private var dropped: (bytes: [UInt8], at: Int)?

    // MARK: The agent

    /// Looks at the agent as the app has it at this moment, which can be newer than what is drawn.
    func look() {
        guard let seen = window?.agentNow() else { return }
        learn(seen.agent, question: seen.question)
    }

    func learn(_ agent: Agent, question: String?) {
        let ask = AgentKeys.ask(agent, question: question)
        var next = clock
        let came = next.learns(ask: ask, front: AgentKeys.front(kind: agent.kind, state: agent.state, asks: ask != nil), at: now())
        state = agent.state
        if let held, came || held.state != agent.state { lift() }
        if came { window?.modifiers = KeyModifiers() }
        settle(next)
    }

    /// The window is a shell, or has no agent in the list: today's bar.
    func learnNothing() {
        var next = clock
        _ = next.learns(ask: nil, front: [], at: now())
        settle(next)
    }

    /// Draws what changed, and looks again when time alone changes something.
    private func settle(_ next: KeyClock) {
        var next = next
        let now = now()
        _ = next.turns(at: now)
        if next != clock { clock = next }
        let pale = next.ask != nil && !next.types(at: now)
        if pale != isPale { isPale = pale }
        wait?.cancel()
        guard let at = next.next(after: now) else { return }
        wait = Task { [weak self] in
            try? await Task.sleep(for: .milliseconds(max(1, at - now)))
            guard let self, !Task.isCancelled else { return }
            self.settle(self.clock)
        }
    }

    /// The bar with this picture was drawn.
    func drawn(_ picture: Int) {
        var next = clock
        next.drawn(picture, at: now())
        settle(next)
    }

    /// The bar is not on the screen any more.
    func gone() {
        lift()
        touch = nil
        var next = clock
        next.gone()
        settle(next)
    }

    /// The window left the terminal, its agent, the connection or the screen.
    func end() {
        lift()
        if let window, !window.modifiers.isEmpty { window.modifiers = KeyModifiers() }
    }

    func screenChanged(_ lines: [String]) {
        let empty = AgentKeys.ownLineEmpty(lines) == true
        if empty != lineIsEmpty { lineIsEmpty = empty }
    }

    // MARK: The finger

    func touchDown(at time: TimeInterval) {
        let at = Int(time * 1000)
        touch = at
        var next = clock
        next.touches(true)
        settle(next)
    }

    func touchUp() {
        var next = clock
        next.touches(false)
        settle(next)
        // A button's action can come after the finger has left.
        let mine = touch
        Task { [weak self] in
            try? await Task.sleep(for: .milliseconds(300))
            guard let self, self.touch == mine else { return }
            self.touch = nil
        }
    }

    // MARK: What goes out

    /// Bytes for the terminal: may they go? `pressed`: when the key came down.
    func lets(_ bytes: [UInt8], pressed: Int? = nil) -> Bool {
        look()
        guard window?.isReachable != false else { return false }
        let now = now()
        if bytes == TermKey.esc.bytes {
            clock.escWent(at: now)
            return true
        }
        return clock.types(at: pressed ?? now)
    }

    /// The same for what a keyboard types. It repeats a held key and does not say so: what goes on from
    /// a key that was dropped is dropped too.
    func letsTyped(_ bytes: [UInt8]) -> Bool {
        let may = lets(bytes)
        let now = now()
        if may, let last = dropped, last.bytes != bytes || now - last.at > 150 { dropped = nil }
        if may, dropped == nil || bytes == TermKey.esc.bytes { return true }
        dropped = (bytes, now)
        return false
    }

    /// A key that stands still on the bar (⌨, ···), or one in More keys: runs `act` when it counts.
    func still(_ act: (_ pressed: Int) -> Void) {
        let at = touch ?? now()
        look()
        if window?.isReachable != false, clock.types(at: at) { act(at) }
    }

    func press(_ key: BarKey) {
        guard let window else { return }
        let at = touch ?? now()
        look()
        guard window.isReachable, at != repeated, clock.takes(key, at: at) else { return }
        switch key {
        case let .front(front):
            guard window.state.takesRawInput else {
                if front.times == 1 { window.send(termKey: front.key, pressed: at) }
                return
            }
            if front == .rewind {
                // As the screen is now, not as it was last read.
                guard !window.surface.readsBack, AgentKeys.ownLineEmpty(window.surface.accessibilityLines) == true else { return }
                clock.escWent(at: now())
            }
            window.sendRaw(front.bytes, pressed: at)
            Haptics.tap()
        case let .plain(plain):
            window.send(termKey: plain, pressed: at)
        case .ctrl:
            window.modifiers.ctrl.tap()
            Haptics.tap()
        }
    }

    /// Whether the computer takes this key now.
    func can(_ key: BarKey) -> Bool {
        guard let window, window.isReachable else { return false }
        if isPale, !key.isEsc { return false }
        switch key {
        case let .front(front):
            if front == .rewind { return window.state.takesRawInput && lineIsEmpty }
            return window.canSend(front.key)
        case let .plain(plain): return window.canSend(plain)
        case .ctrl: return window.state.takesRawInput
        }
    }

    // MARK: A held key

    func hold(_ key: TermKey) {
        guard key.repeats, let window, window.isReachable, window.state.takesRawInput else { return }
        let at = touch ?? now()
        look()
        guard clock.takes(.plain(key), at: at) else { return }
        lift()
        lineIsFree = true
        held = Held(key: key, state: state, beats: KeyRepeat(at: at))
        beating = Task { [weak self] in
            while !Task.isCancelled {
                guard let self, let held = self.held else { return }
                try? await Task.sleep(for: .milliseconds(max(1, held.beats.due - self.now())))
                guard !Task.isCancelled else { return }
                self.beat()
            }
        }
    }

    func beat() {
        look()
        guard let window, window.isReachable, window.state.takesRawInput, var next = held else { return lift() }
        let beat = next.beats.beat(at: now(), free: lineIsFree)
        held = next
        switch beat {
        case .wait: break
        case .end: lift()
        case .press:
            if repeated == nil || repeated != touch { Haptics.tap() }
            repeated = touch ?? next.beats.began
            lineIsFree = false
            window.sendRaw(next.key.bytes, pressed: next.beats.began) { [weak self] in self?.lineIsFree = true }
        }
    }

    func lift() {
        beating?.cancel()
        beating = nil
        held = nil
    }
}

extension AgentWindowController {
    /// Nothing that is pressed for a computer that cannot be reached goes out, now or later: what the app
    /// knows of the agent is old by then, also while the terminal's own line still stands.
    var isReachable: Bool {
        guard !isShell, let model else { return true }
        let id = computer ?? model.currentComputerID
        return model.isReachable(id) && !(model.offline.isUnheard(id) && agentNow() == nil)
    }

    /// The agent as the app has it at this moment, with the question that is open; nil for a shell and
    /// for an agent that is not in the list.
    func agentNow() -> (agent: Agent, question: String?)? {
        guard !isShell, let model, let agent = model.agent(for: AgentWindowRoute(paneID: paneID, computer: computer)) else { return nil }
        let card = computer.map { model.remoteCard(computer: $0, paneID: paneID) } ?? model.questionCard(for: paneID)
        return (agent, card.flatMap { $0.isSettled ? nil : $0.pending.id })
    }
}

/// Tells the pad when a finger comes down on the keys and when it leaves. It only watches: buttons and
/// scrolling go on as without it.
struct KeyTouches: UIGestureRecognizerRepresentable {
    let pad: KeyPad

    func makeUIGestureRecognizer(context: Context) -> Watcher {
        let watcher = Watcher(target: nil, action: nil)
        watcher.cancelsTouchesInView = false
        watcher.delaysTouchesEnded = false
        watcher.delegate = watcher
        watcher.pad = pad
        return watcher
    }

    func updateUIGestureRecognizer(_ recognizer: Watcher, context: Context) { recognizer.pad = pad }

    final class Watcher: UIGestureRecognizer, UIGestureRecognizerDelegate {
        weak var pad: KeyPad?
        private var fingers = 0

        override func touchesBegan(_ touches: Set<UITouch>, with event: UIEvent) {
            fingers += touches.count
            if let at = touches.map(\.timestamp).max() { pad?.touchDown(at: at) }
        }

        override func touchesEnded(_ touches: Set<UITouch>, with event: UIEvent) { left(touches) }
        override func touchesCancelled(_ touches: Set<UITouch>, with event: UIEvent) { left(touches) }

        private func left(_ touches: Set<UITouch>) {
            fingers -= touches.count
            guard fingers <= 0 else { return }
            state = .failed
        }

        override func reset() {
            super.reset()
            fingers = 0
            pad?.touchUp()
        }

        override func canPrevent(_ other: UIGestureRecognizer) -> Bool { false }
        override func canBePrevented(by other: UIGestureRecognizer) -> Bool { false }
        func gestureRecognizer(_ gestureRecognizer: UIGestureRecognizer, shouldRecognizeSimultaneouslyWith other: UIGestureRecognizer) -> Bool { true }
    }
}

/// Runs `act` once the next frame is on its way to the screen: what was just changed is drawn then.
@MainActor
final class NextFrame: NSObject {
    private var act: (() -> Void)?
    private var link: CADisplayLink?
    private var frames = 0

    static func after(_ act: @escaping () -> Void) {
        let next = NextFrame()
        next.act = act
        // The link keeps it until it is over.
        let link = CADisplayLink(target: next, selector: #selector(frame))
        next.link = link
        link.add(to: .main, forMode: .common)
    }

    @objc private func frame() {
        frames += 1
        guard frames == 2 else { return } // the first can come before the change was handed over
        link?.invalidate()
        link = nil
        act?()
        act = nil
    }
}
