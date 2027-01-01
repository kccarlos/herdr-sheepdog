import XCTest
@testable import SheepdogKit

/// The rules of a voice call: who hears the person, and when nobody may.
final class VoiceCallCoreTests: XCTestCase {
    private let t0 = Date(timeIntervalSince1970: 1_800_000_000)
    private let blog = VoiceCallee(paneID: "w3:p6", name: "blog")

    private func at(_ s: TimeInterval) -> Date { t0.addingTimeInterval(s) }

    private func call(_ state: VoiceCall.State, id: String = "c1", reason: VoiceCallEndReason? = nil, text: String? = nil) -> VoiceCall {
        VoiceCall(id: id, paneID: "w3:p6", spoken: "blog", state: state, since: t0, reason: reason, text: text)
    }

    /// Tapped, asked for, ringing and on.
    private func onCall() -> VoiceCallCore {
        var core = VoiceCallCore()
        _ = core.apply(.asked(blog), now: t0)
        _ = core.apply(.requested, now: t0)
        _ = core.apply(.accepted(call(.ringing)), now: t0)
        _ = core.apply(.message(call(.ringing)), now: t0)
        _ = core.apply(.message(call(.on)), now: t0)
        return core
    }

    /// The core and the session's microphone together, as `SessionViewModel`
    /// joins them: what `SessionCore` is told after each event.
    private struct Phone {
        var calls: VoiceCallCore
        var session: SessionCore
        /// The effects of the last change, without the haptics.
        var effects: [SessionEffect] = []

        mutating func happens(_ event: VoiceCallEvent, _ now: Date) {
            _ = calls.apply(event, now: now)
            tell(now)
        }

        mutating func tell(_ now: Date) {
            effects = session.apply(.callChanged(on: calls.isOn, micHeld: calls.micHeld), now: now)
        }
    }

    private func phone(talkMode: TalkMode = .openMic) -> Phone {
        var session = SessionCore(talkMode: talkMode)
        for event in [SessionEvent.connectTapped, .probeSucceeded(micGranted: true), .socketOpened, .status(.status(.connected)),
                      .audioStarted(gateClosed: talkMode == .holdToTalk)] {
            _ = session.apply(event, now: t0)
        }
        var phone = Phone(calls: onCall(), session: session)
        phone.tell(t0)
        return phone
    }

    // MARK: - Starting

    func testATapRingsAtOnceAndTheCallIsOn() {
        var core = VoiceCallCore()
        XCTAssertEqual(core.apply(.asked(blog), now: t0), [])
        XCTAssertTrue(core.large && core.isActive, "the screen comes at once")
        XCTAssertEqual(VoiceCallLook(core, muted: false, agentSpeaks: false, audio: .runs).kind, .ringing)
        _ = core.apply(.requested, now: t0)
        XCTAssertEqual(core.apply(.accepted(call(.ringing)), now: t0), [])
        XCTAssertEqual(core.stage, .ringing)
        XCTAssertEqual(core.apply(.message(call(.on)), now: at(3)), [.sound(.putThrough), .said(.on)])
        XCTAssertEqual(core.startedAt, at(3), "this device's clock, not the daemon's")
        XCTAssertFalse(core.micHeld)
    }

    /// Catches a call that goes on after Cancel because the daemon's answer
    /// with its id came later.
    func testCancelBeforeTheDaemonAnsweredEndsTheCallWhenItComes() {
        var core = VoiceCallCore()
        _ = core.apply(.asked(blog), now: t0)
        _ = core.apply(.requested, now: t0)
        XCTAssertEqual(core.apply(.backTapped, now: t0), [])
        XCTAssertFalse(core.isActive)
        XCTAssertEqual(core.apply(.accepted(call(.ringing)), now: at(1)), [.end("c1")])
        XCTAssertFalse(core.isActive)
        XCTAssertTrue(core.micHeld, "the daemon still has the call")
        _ = core.apply(.message(call(.desk, reason: .back)), now: at(1))
        XCTAssertFalse(core.micHeld)
    }

    /// Catches a call that arrives by itself (from another device) as a row.
    func testACallThatMovesHereOpensLarge() {
        var core = VoiceCallCore()
        _ = core.apply(.message(call(.on)), now: at(134))
        XCTAssertTrue(core.isOn && core.large)
        XCTAssertEqual(core.startedAt, t0)
        XCTAssertEqual(core.callee, blog)
    }

    func testAskedByVoiceBeforeTheAgreement() {
        var core = VoiceCallCore()
        XCTAssertEqual(core.apply(.message(call(.agree, id: "")), now: t0), [.askToAgree(blog)])
        XCTAssertFalse(core.isActive)
    }

    // MARK: - The pause

    /// The worst mistake: "yes", said to Shop tests' card, is heard by blog.
    func testNoSoundLeavesWhileAnotherAgentsQuestionIsOpen() {
        var p = phone()
        XCTAssertFalse(p.session.mic.off)
        p.happens(.opened("q2"), t0)
        XCTAssertEqual(p.effects, [.setCaptureMuted(true), .send(.mute(true))], "the source first, then the word")
        XCTAssertTrue(p.session.mic.off && p.session.daemonMute)
        XCTAssertTrue(p.calls.isOn, "the call goes on")
        p.happens(.opened(nil), t0)
        XCTAssertEqual(p.effects, [.send(.mute(false)), .setCaptureMuted(false), .startAudio])
        XCTAssertFalse(p.session.mic.off)
    }

    /// Catches a microphone that opens although the person had muted it, and
    /// an unmute in the pause that lets sound out.
    func testAfterThePauseTheMuteIsAsBefore() {
        var p = phone()
        _ = p.session.apply(.muteTapped, now: t0)
        p.happens(.opened("q2"), t0)
        XCTAssertEqual(p.effects, [], "shut already")
        p.happens(.opened(nil), t0)
        XCTAssertEqual(p.effects, [])
        XCTAssertTrue(p.session.mic.muted && p.session.mic.off, "muted stays muted")

        p.happens(.opened("q2"), t0)
        XCTAssertEqual(p.session.apply(.muteTapped, now: t0), [.haptic(.tap)], "nothing opens in the pause")
        XCTAssertTrue(p.session.mic.off)
        p.happens(.opened(nil), t0)
        XCTAssertFalse(p.session.mic.off)
    }

    /// Another agent's page counts while it can be seen: not under the large call.
    func testAPageWithAQuestionPausesOnlyWhileItIsInFront() {
        var core = onCall()
        _ = core.apply(.pages(ask: true, coveredByLarge: true), now: t0)
        XCTAssertFalse(core.isPaused, "the large call covers the page")
        _ = core.apply(.large(false), now: t0)
        XCTAssertTrue(core.isPaused)
        _ = core.apply(.pages(ask: false, coveredByLarge: true), now: t0)
        XCTAssertFalse(core.isPaused)
        _ = core.apply(.large(true), now: t0)
        _ = core.apply(.pages(ask: true, coveredByLarge: false), now: t0)
        XCTAssertTrue(core.isPaused, "on iPad the page stands beside the call")
    }

    // MARK: - The connection

    /// Catches sound that goes out before the app knows who hears it: the
    /// daemon puts a client that comes back straight into the call.
    func testAfterAReconnectTheCallsStateIsReadBeforeAnySound() {
        var p = phone()
        p.happens(.connectionLost, at(10))
        _ = p.session.apply(.socketClosed(reason: "connection lost", willRetry: true), now: at(10))
        XCTAssertEqual(VoiceCallLook(p.calls, muted: false, agentSpeaks: false, audio: .runs).kind, .reconnecting)
        _ = p.session.apply(.socketOpened, now: at(15))
        XCTAssertTrue(p.session.connection.socketMuted, "the socket says mute on open")
        _ = p.session.apply(.status(.status(.connected, muted: true)), now: at(15))
        XCTAssertTrue(p.session.mic.off)
        p.happens(.message(call(.on)), at(16))
        XCTAssertFalse(p.session.mic.off)
        XCTAssertTrue(p.calls.isOn && !p.calls.isReconnecting)
        XCTAssertEqual(p.calls.startedAt, t0, "the time goes on")
    }

    func testThirtySecondsAwayEndTheCallButNotTheHold() {
        var core = onCall()
        _ = core.apply(.connectionLost, now: at(10))
        XCTAssertEqual(core.apply(.tick, now: at(39)), [])
        XCTAssertEqual(core.apply(.tick, now: at(40)), [.said(.ended(VoiceCallEndReason.offlineText, desk: false)), .over])
        XCTAssertEqual(core.ended?.reason, .offline)
        XCTAssertTrue(core.micHeld, "the daemon may have noticed the loss later")
        var late = core
        _ = late.apply(.message(call(.on)), now: at(41))
        XCTAssertTrue(late.isOn && late.large, "still on: shown again")
        XCTAssertNil(late.ended)
        _ = core.apply(.message(call(.desk, reason: .offline, text: VoiceCallEndReason.offlineText)), now: at(60))
        XCTAssertFalse(core.micHeld)
        XCTAssertEqual(core.ended?.reason, .offline)
    }

    /// A daemon that was killed cannot send the end.
    func testADeskWithoutTheCallAfterALossMeansRestarted() {
        var core = onCall()
        _ = core.apply(.connectionLost, now: at(10))
        _ = core.apply(.message(VoiceCall(state: .desk)), now: at(12))
        XCTAssertEqual(core.ended, .init(callee: blog, reason: .restarted, text: "The call ended because Sheepdog restarted."))
        var older = onCall()
        _ = older.apply(.connectionLost, now: at(10))
        _ = older.apply(.callsUnknown, now: at(12))
        XCTAssertEqual(older.ended?.reason, .restarted)
        XCTAssertFalse(older.micHeld)
    }

    /// Catches Back without a connection: the daemon takes the phone back into
    /// the call, and the person believes to talk to Sheepdog.
    func testBackWhileOfflineEndsTheCallBeforeAnySound() {
        var core = onCall()
        _ = core.apply(.connectionLost, now: at(5))
        XCTAssertEqual(core.apply(.backTapped, now: at(6)).first, .end("c1"))
        XCTAssertFalse(core.isActive)
        XCTAssertEqual(core.apply(.endFailed("c1"), now: at(7)), [], "it waits for the connection")
        XCTAssertEqual(core.apply(.message(call(.on)), now: at(9)), [.end("c1")])
        XCTAssertFalse(core.isActive, "the call does not come back to the screen")
        XCTAssertTrue(core.micHeld)
        _ = core.apply(.message(call(.desk, reason: .back)), now: at(10))
        XCTAssertFalse(core.micHeld)
    }

    func testAnEndThatDidNotArriveShowsTheCallAgain() {
        var core = onCall()
        XCTAssertEqual(core.apply(.backTapped, now: at(5)), [.end("c1"), .sound(.back), .said(.back)])
        XCTAssertTrue(core.micHeld)
        XCTAssertEqual(core.apply(.endFailed("c1"), now: at(6)), [.readAgain])
        XCTAssertTrue(core.micHeld)
        _ = core.apply(.message(call(.on)), now: at(7))
        XCTAssertTrue(core.isOn && core.large)
    }

    // MARK: - Ends

    func testEveryEndShowsTheDaemonsSentenceAndBackShowsNothing() {
        for reason in VoiceCallEndReason.allCases where reason != .back {
            var core = onCall()
            _ = core.apply(.message(call(.desk, reason: reason, text: "Words of \(reason).")), now: at(5))
            XCTAssertEqual(core.ended, .init(callee: blog, reason: reason, text: "Words of \(reason)."))
            XCTAssertFalse(core.isActive || core.micHeld)
            // The daemon says it again to a client that attaches: once is enough.
            _ = core.apply(.endRead, now: at(6))
            _ = core.apply(.message(call(.desk, reason: reason, text: "Words of \(reason).")), now: at(7))
            XCTAssertNil(core.ended)
        }
        var back = onCall()
        XCTAssertEqual(back.apply(.message(call(.desk, reason: .back)), now: at(5)), [.sound(.back), .said(.back), .over])
        XCTAssertNil(back.ended)
        var replaced = onCall()
        _ = replaced.apply(.replaced, now: at(5))
        XCTAssertEqual(replaced.ended?.text, "The voice is on another device now.")
        XCTAssertEqual(replaced.ended?.reason.button, .useHere)
    }

    /// An end of an older call must not take down the one that rings now.
    func testTheEndOfAnOlderCallLeavesThisOne() {
        var core = onCall()
        _ = core.apply(.message(call(.desk, id: "c0", reason: .hungUp, text: "The blog agent hung up.")), now: at(1))
        XCTAssertTrue(core.isOn)
    }

    // MARK: - Hints

    func testTheTurnHintComesOnceAndNotWhereTheAgentCanBeInterrupted() {
        var core = onCall()
        _ = core.apply(.heard(agent: true, person: false), now: at(1))
        XCTAssertTrue(core.showsTurnHint)
        _ = core.apply(.heard(agent: false, person: false), now: at(4))
        XCTAssertFalse(core.showsTurnHint)
        _ = core.apply(.heard(agent: true, person: false), now: at(6))
        XCTAssertFalse(core.showsTurnHint, "once in a call")
    }

    func testTheTenthQuietMinuteIsAnnounced() {
        var core = onCall()
        _ = core.apply(.heard(agent: true, person: false), now: at(10))
        XCTAssertFalse(core.endsSoon(now: at(700)), "it still speaks")
        _ = core.apply(.heard(agent: false, person: false), now: at(700))
        XCTAssertFalse(core.endsSoon(now: at(700 + 539)))
        XCTAssertTrue(core.endsSoon(now: at(700 + 540)))
        _ = core.apply(.heard(agent: false, person: true), now: at(1250))
        XCTAssertFalse(core.endsSoon(now: at(1251)))
    }

    // MARK: - Hold to talk

    /// Catches a person who holds the orb to talk and is heard by nobody in a
    /// call, where there is no orb; and a mute that stays where Mute is hidden.
    func testHoldToTalkIsOpenInACallAndComesBackAfterwards() {
        var p = phone(talkMode: .holdToTalk)
        XCTAssertEqual(p.effects, [.setManualGate(nil)])
        _ = p.session.apply(.muteTapped, now: t0)
        XCTAssertTrue(p.session.mic.muted, "Mute works in a call")
        p.happens(.message(call(.desk, reason: .back)), at(5))
        XCTAssertEqual(p.effects.first, .setManualGate(false), "shut before the microphone opens")
        XCTAssertFalse(p.session.mic.muted)
        XCTAssertEqual(p.session.mic.talkMode, .holdToTalk)
    }

    // MARK: - Without this device's sound

    private func look(_ phone: Phone, agentSpeaks: Bool = false) -> VoiceCallLook {
        VoiceCallLook(phone.calls, muted: phone.session.mic.muted, agentSpeaks: agentSpeaks, audio: phone.session.callAudio)
    }

    /// Catches a call that says "Listening to you" after iOS kept the audio, the engine stopped or the
    /// microphone did not start, and one without a way back.
    func testWithoutSoundTheCallNeverSaysThatItListens() {
        let losses: [(SessionEvent, String)] = [(.interruption(paused: true), "iOS kept the audio"), (.audioStopped("gone"), "the engine stopped"),
                                                (.audioStartFailed("no"), "the microphone did not start")]
        for (loss, name) in losses {
            var p = phone()
            XCTAssertEqual(look(p).kind, .listening, name)
            XCTAssertFalse(p.session.callMicOff, name)
            _ = p.session.apply(loss, now: at(1))
            XCTAssertEqual(look(p).kind, .paused, name)
            XCTAssertTrue(look(p).canResume, name)
            XCTAssertFalse(look(p).hearsYou, name)
            XCTAssertTrue(p.session.callMicOff, "the Live Activity: \(name)")
            XCTAssertEqual(VoiceCallWords.state(look(p), name: "blog"), "Paused. blog can’t hear you", name)
        }
    }

    /// Catches a Resume that does nothing for an engine that is not running.
    func testResumeBringsTheSoundBack() {
        var p = phone()
        _ = p.session.apply(.interruption(paused: true), now: at(1))
        XCTAssertEqual(p.session.apply(.resumeTapped, now: at(2)), [.resumeAudio])
        _ = p.session.apply(.interruption(paused: false), now: at(2))
        XCTAssertEqual(look(p).kind, .listening)

        _ = p.session.apply(.audioStartFailed("no"), now: at(3))
        XCTAssertEqual(p.session.apply(.resumeTapped, now: at(4)), [.startAudio])
        XCTAssertEqual(look(p).kind, .paused, "not before it runs")
        _ = p.session.apply(.audioStarted(gateClosed: false), now: at(4))
        XCTAssertEqual(look(p).kind, .listening)
    }

    /// Catches "Listening" during a phone call, and a Resume that cannot work yet.
    func testWhileSomethingElseHasTheAudioTheCallIsPaused() {
        var p = phone()
        _ = p.session.apply(.audioTaken(true), now: at(1))
        XCTAssertEqual(look(p).kind, .paused)
        XCTAssertFalse(look(p).canResume)
        _ = p.session.apply(.audioTaken(false), now: at(2))
        XCTAssertEqual(look(p).kind, .listening)
    }

    /// Catches a mute that is lost, or hidden, behind Resume.
    func testAMutedCallIsMutedAgainAfterResume() {
        var p = phone()
        _ = p.session.apply(.muteTapped, now: at(1))
        _ = p.session.apply(.interruption(paused: true), now: at(2))
        XCTAssertTrue(look(p).canResume)
        _ = p.session.apply(.interruption(paused: false), now: at(3))
        XCTAssertEqual(look(p).kind, .muted)
    }
}
