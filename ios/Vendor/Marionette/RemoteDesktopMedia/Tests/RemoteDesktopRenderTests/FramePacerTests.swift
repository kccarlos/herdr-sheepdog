// Copyright © 2026 the Sheepdog authors
// SPDX-License-Identifier: Apache-2.0
// Modified for Sheepdog (2026-12-14): new file, tests for FramePacer.

@testable import RemoteDesktopRender
import Testing

/// The pacer on a fake clock: times are seconds, refreshes 1/60 s apart.
struct FramePacerTests {
    private let refresh = 1.0 / 60

    @Test func theFirstRequestDrawsAtOnceAndStartsTheTicks() {
        var pacer = FramePacer()
        #expect(pacer.requestDraw(at: 10) == .drawAndStartTicking)
        #expect(pacer.isTicking)
    }

    /// Two frames in one refresh used to be two draws: the second queued behind the first and
    /// waited for a drawable. Now it waits for the next tick, and only one draw happens there.
    @Test func moreRequestsInOneRefreshMakeOneDrawAtTheNextTick() {
        var pacer = FramePacer()
        _ = pacer.requestDraw(at: 10)
        #expect(pacer.requestDraw(at: 10.004) == .wait)
        #expect(pacer.requestDraw(at: 10.008) == .wait)
        #expect(pacer.tick(at: 10 + refresh) == .draw)
        #expect(pacer.tick(at: 10 + 2 * refresh) == .wait)
    }

    @Test func aRequestAfterATickWithNothingDrawnDrawsAtOnce() {
        var pacer = FramePacer()
        _ = pacer.requestDraw(at: 10)
        #expect(pacer.tick(at: 10 + refresh) == .wait)
        #expect(pacer.requestDraw(at: 10 + 1.5 * refresh) == .draw)
        #expect(pacer.requestDraw(at: 10 + 1.6 * refresh) == .wait)
    }

    @Test func theTicksStopAfterTheIdleLimitAndARequestStartsThemAgain() {
        var pacer = FramePacer()
        _ = pacer.requestDraw(at: 10)
        #expect(pacer.tick(at: 10 + FramePacer.idleLimit / 2) == .wait)
        #expect(pacer.isTicking)
        #expect(pacer.tick(at: 10 + FramePacer.idleLimit + refresh) == .stopTicking)
        #expect(!pacer.isTicking)
        #expect(pacer.tick(at: 10 + FramePacer.idleLimit + 2 * refresh) == .wait)
        #expect(pacer.requestDraw(at: 11) == .drawAndStartTicking)
    }

    @Test func requestsKeepTheTicksGoing() {
        var pacer = FramePacer()
        var now = 10.0
        _ = pacer.requestDraw(at: now)
        for _ in 0..<30 {
            now += refresh
            #expect(pacer.tick(at: now) != .stopTicking)
            _ = pacer.requestDraw(at: now + 0.001)
        }
        #expect(pacer.isTicking)
    }

    /// The ticks come on the main thread; when it is busy, a frame does not wait for it for long.
    @Test func aRequestDrawsAtOnceWhenNoTickCameForTooLong() {
        var pacer = FramePacer()
        _ = pacer.requestDraw(at: 10)
        #expect(pacer.requestDraw(at: 10 + FramePacer.tickLimit / 2) == .wait)
        #expect(pacer.requestDraw(at: 10 + FramePacer.tickLimit + 0.001) == .draw)
        #expect(pacer.requestDraw(at: 10 + FramePacer.tickLimit + 0.002) == .wait)
    }
}
