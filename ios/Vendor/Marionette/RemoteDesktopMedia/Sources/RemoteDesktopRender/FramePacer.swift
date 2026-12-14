// Copyright © 2026 the Sheepdog authors
// SPDX-License-Identifier: Apache-2.0
// Modified for Sheepdog (2026-12-14): new file, paces the renderer's draws to the display.

import Foundation
import QuartzCore

/// Decides when ``DisplayRenderer`` draws: at most once per display refresh.
///
/// Drawing on every request let frames and pointer moves that come faster than the display queue
/// up for drawables: each draw waited a refresh for one, and what it showed reached the screen
/// refreshes late. Now a request draws at once if nothing was drawn since the last tick, and
/// otherwise waits for the next tick, where one draw shows the newest state (the renderer keeps
/// only that). The ticks run while requests come and stop after ``idleLimit`` without one. Times
/// are seconds on any one clock.
struct FramePacer: Sendable {
    enum Action: Equatable, Sendable {
        case wait
        case draw
        case drawAndStartTicking
        case stopTicking
    }

    /// How long the ticks keep going without a request.
    static let idleLimit = 0.1
    /// How long a request waits for a tick that does not come (the main thread is busy) before it
    /// draws anyway, as it did before pacing.
    static let tickLimit = 0.05

    private(set) var isTicking = false
    private var drawnSinceTick = false
    private var isPending = false
    private var lastRequest = 0.0
    private var lastDraw = 0.0

    mutating func requestDraw(at now: Double) -> Action {
        lastRequest = now
        guard isTicking else {
            isTicking = true
            return drawn(at: now, .drawAndStartTicking)
        }
        if !drawnSinceTick || now - lastDraw >= Self.tickLimit {
            return drawn(at: now, .draw)
        }
        isPending = true
        return .wait
    }

    mutating func tick(at now: Double) -> Action {
        guard isTicking else { return .wait }
        drawnSinceTick = false
        if isPending {
            return drawn(at: now, .draw)
        }
        if now - lastRequest >= Self.idleLimit {
            isTicking = false
            return .stopTicking
        }
        return .wait
    }

    private mutating func drawn(at now: Double, _ action: Action) -> Action {
        drawnSinceTick = true
        isPending = false
        lastDraw = now
        return action
    }
}

/// Calls back once per display refresh while started.
protocol DisplayTicker: AnyObject, Sendable {
    /// Starts the ticks, or replaces the callback of running ones.
    func start(_ onTick: @escaping @Sendable () -> Void)
    func stop()
}

#if canImport(UIKit)
/// A `CADisplayLink` on the main run loop, at the display's own rate.
final class DisplayLinkTicker: DisplayTicker, @unchecked Sendable {
    /// Touched on the main thread only.
    private var link: CADisplayLink?
    private var onTick: (@Sendable () -> Void)?

    /// The link's target. A display link keeps its target, so this one holds the ticker weakly
    /// and ends the link once the ticker is gone.
    private final class Target: NSObject {
        weak var ticker: DisplayLinkTicker?

        init(_ ticker: DisplayLinkTicker) {
            self.ticker = ticker
        }

        @objc func fire(_ link: CADisplayLink) {
            guard let ticker else { return link.invalidate() }
            ticker.onTick?()
        }
    }

    func start(_ onTick: @escaping @Sendable () -> Void) {
        onMain { [self] in
            self.onTick = onTick
            guard link == nil else { return }
            let link = CADisplayLink(target: Target(self), selector: #selector(Target.fire(_:)))
            link.add(to: .main, forMode: .common)
            self.link = link
        }
    }

    func stop() {
        onMain { [self] in
            link?.invalidate()
            link = nil
            onTick = nil
        }
    }

    private func onMain(_ body: @escaping @Sendable () -> Void) {
        if Thread.isMainThread { body() } else { DispatchQueue.main.async(execute: body) }
    }
}
#endif
