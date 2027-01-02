import CryptoKit
import XCTest
@testable import SheepdogKit

/// The Live Activity's content (`LiveActivityContent`): what the lock
/// screen shows, built from the session and the agents.
final class LiveActivityContentTests: XCTestCase {
    private let t0 = Date(timeIntervalSince1970: 1_800_000_000)

    private func agent(_ alias: String, _ state: Agent.State, pane: String? = nil, since: TimeInterval = 0, block: String? = nil, answered: Bool? = nil) -> Agent {
        Agent(paneID: pane ?? "p-\(alias)", alias: alias, state: state, stateSince: t0.addingTimeInterval(since),
              lastBlock: block.map { Agent.Block(question: $0, answered: answered) })
    }

    private func question(_ pane: String, _ text: String?, id: String? = nil, summary: String? = nil) -> PendingAction {
        PendingAction(id: id ?? "q-\(pane)", paneID: pane, kind: "answer_prompt", spokenSummary: summary, question: text)
    }

    private func make(_ state: SessionState = .listening, muted: Bool = false, agents: [Agent] = [], questions: [PendingAction] = [], computer: String? = nil, suspended: Bool = false) -> LiveActivityContent? {
        LiveActivityContent.make(state: state, muted: muted, agents: agents, questions: questions, computer: computer, suspendedInBackground: suspended)
    }

    // MARK: - Hold to talk

    func testHoldToTalkSaysWhatATapDoes() {
        let idle = LiveActivityContent.make(state: .listening, muted: false, holdToTalk: true)
        XCTAssertEqual(idle?.title, "Tap to talk")
        XCTAssertEqual(idle?.accessibilityLabel(voiceName: "Sheepdog"), "Tap to talk to Sheepdog")
        let talking = LiveActivityContent.make(state: .listening, muted: false, holdToTalk: true, talking: true)
        XCTAssertEqual(talking?.title, "Talking — tap to send")
        XCTAssertEqual(talking?.accessibilityLabel(voiceName: "Sheepdog"), "Talking. Tap to send")
        // Talking over the voice reads as talking; the voice's own phase otherwise.
        XCTAssertEqual(LiveActivityContent.make(state: .speaking, muted: false, holdToTalk: true, talking: true)?.title, "Talking — tap to send")
        XCTAssertEqual(LiveActivityContent.make(state: .speaking, muted: false, holdToTalk: true)?.title, "Speaking")
        XCTAssertEqual(LiveActivityContent.make(state: .reconnecting, muted: false, holdToTalk: true, talking: true)?.title, "Reconnecting…")
    }

    func testOpenMicKeepsListeningAndIgnoresTalking() {
        let open = LiveActivityContent.make(state: .listening, muted: false, holdToTalk: false, talking: true)
        XCTAssertEqual(open?.title, "Listening")
        XCTAssertEqual(open?.talking, false)
    }

    func testHoldToTalkSurvivesEncodingAndOldPayloadsDecode() throws {
        let c = LiveActivityContent(phase: .listening, holdToTalk: true, talking: true)
        let back = try JSONDecoder().decode(LiveActivityContent.self, from: JSONEncoder().encode(c))
        XCTAssertEqual(back, c)
        let old = try JSONDecoder().decode(LiveActivityContent.self, from: Data(#"{"phase":"listening","muted":false}"#.utf8))
        XCTAssertFalse(old.holdToTalk)
        XCTAssertFalse(old.talking)
    }

    // MARK: - Phase and words

    func testNoSessionMeansNoActivity() {
        XCTAssertNil(make(.disconnected))
        XCTAssertNil(make(.disconnected, suspended: true))
    }

    func testEverySessionStateMapsToAPhase() {
        let expected: [SessionState: LiveActivityContent.Phase] = [
            .connecting: .connecting, .reconnecting: .reconnecting,
            .voiceOff: .voiceOff, .audioPaused: .paused, .noMicrophone: .noMicrophone,
            .stalled: .thinking, .thinking: .thinking, .speaking: .speaking,
            .muted: .muted, .silent: .listening, .listening: .listening, .idle: .listening,
        ]
        for state in SessionState.allCases where state != .disconnected {
            XCTAssertEqual(make(state)?.phase, expected[state], "\(state)")
        }
    }

    func testPausedInTheBackgroundSaysSoEvenWhileTheSocketIsClosed() {
        XCTAssertEqual(make(.listening, suspended: true)?.phase, .locked)
        XCTAssertEqual(make(.listening, suspended: true)?.title, "Paused while locked")
        // Paused in the background, the link closes `/ws` on purpose (no
        // demand with Keep listening off): still "paused", never
        // "Reconnecting…" on the lock screen. Nothing retries meanwhile.
        XCTAssertEqual(make(.reconnecting, suspended: true)?.phase, .locked)
        XCTAssertEqual(make(.connecting, suspended: true)?.phase, .locked)
        XCTAssertEqual(make(.reconnecting, suspended: false)?.phase, .reconnecting)
    }

    func testTitles() {
        XCTAssertEqual(make(.listening)?.title, "Listening")
        XCTAssertEqual(make(.speaking)?.title, "Speaking")
        XCTAssertEqual(make(.muted, muted: true)?.title, "Muted")
        XCTAssertEqual(make(.reconnecting)?.title, "Reconnecting…")
        XCTAssertEqual(make(.voiceOff)?.title, "Voice is off")
    }

    func testPhaseRawValuesAreTheWireStrings() {
        XCTAssertEqual(LiveActivityContent.Phase.allCases.map(\.rawValue),
                       ["connecting", "reconnecting", "listening", "speaking", "thinking", "muted", "locked", "paused", "no_microphone", "voice_off", "away"])
    }

    // MARK: - Counts and rows

    func testCountsOnlyRunningAgents() {
        let c = make(agents: [
            agent("a", .working), agent("b", .working), agent("c", .done), agent("d", .idle),
            agent("e", .blocked), agent("f", .exited),
        ])
        XCTAssertEqual(c?.working, 2)
        XCTAssertEqual(c?.done, 1)
        XCTAssertEqual(c?.waiting, 1)
        XCTAssertEqual(c?.countsText, "2 working · 1 done")
    }

    func testRowsFollowTheQuestionsThenHowLongTheyWaited() {
        let agents = [
            agent("late", .blocked, since: 300, block: "Late?"),
            agent("early", .blocked, since: 100, block: "Early?"),
            agent("asked", .blocked, since: 900),
            agent("busy", .working),
        ]
        let c = make(agents: agents, questions: [question("p-asked", "Run npm test in webapp?")])
        XCTAssertEqual(c?.rows.map(\.agent), ["asked", "early", "late"])
        XCTAssertEqual(c?.rows.map(\.question), ["Run npm test in webapp?", "Early?", "Late?"])
        XCTAssertEqual(c?.rows.first?.url.absoluteString, "sheepdog://window/p-asked")
    }

    /// The banner had the current computer's first; the cards and the next agent go by age.
    func testTheOldestQuestionComesFirstOverAllComputers() {
        var here = question("p-here", "Here?"), there = question("p-there", "There?")
        here.createdAt = t0.addingTimeInterval(60)
        there.createdAt = t0
        let home = ComputerSnapshot(id: "home", name: "Home Mac", isCurrent: false, reachability: .online, agents: [agent("there", .blocked)], questions: [there])
        let c = LiveActivityContent.make(state: .listening, muted: false, agents: [agent("here", .blocked)], questions: [here], computer: "Work Mac", others: [home])
        XCTAssertEqual(c?.rows.map(\.agent), ["there", "here"])
        XCTAssertEqual(c?.rows.map(\.computer), ["Home Mac", nil])
    }

    func testAtMostThreeRowsButEveryWaitingAgentIsCounted() {
        let agents = (1...5).map { agent("a\($0)", .blocked, since: Double($0)) }
        let c = make(agents: agents)
        XCTAssertEqual(c?.rows.count, 3)
        XCTAssertEqual(c?.waiting, 5)
    }

    func testTheQuestionFallsBackThroughWhatIsKnown() {
        let agents = [
            agent("spoken", .blocked, since: 1),
            agent("block", .blocked, since: 2, block: "Which branch?"),
            agent("answered", .blocked, since: 3, block: "Old question", answered: true),
        ]
        let c = make(agents: agents, questions: [question("p-spoken", nil, summary: "Wants to push to main")])
        XCTAssertEqual(c?.rows.map(\.question), ["Wants to push to main", "Which branch?", "Needs you"])
    }

    func testQuestionsAreOneLineAndCut() {
        let long = String(repeating: "word ", count: 60)
        let c = make(agents: [agent("a", .blocked)], questions: [question("p-a", "First line\n\n  second   line")])
        XCTAssertEqual(c?.rows.first?.question, "First line second line")
        let cut = make(agents: [agent("a", .blocked)], questions: [question("p-a", long)])
        XCTAssertEqual(cut?.rows.first?.question.count, LiveActivityContent.questionLimit)
        XCTAssertEqual(cut?.rows.first?.question.last, "…")
    }

    // MARK: - One computer and several

    func testOneComputerHasNoComputerName() {
        let c = make(agents: [agent("a", .blocked), agent("b", .working)])
        XCTAssertNil(c?.computer)
        XCTAssertNil(c?.rows.first?.computer)
        XCTAssertEqual(c?.subtitle(voiceName: "Rex"), "1 working")
        XCTAssertEqual(make()?.subtitle(voiceName: "Rex"), "Rex")
    }

    func testSeveralComputersNameTheCurrentOneAndOnlyOtherRowsGetAChip() {
        let c = make(agents: [agent("a", .blocked), agent("b", .working)], computer: "Work Mac")
        XCTAssertEqual(c?.subtitle(voiceName: "Rex"), "Work Mac · 1 working")
        XCTAssertNil(c?.rows.first?.computer)
        let other = LiveActivityContent.Row(pane: "w2:p1", agent: "blog", question: "Publish?", computer: "Home Mac", computerID: "home")
        XCTAssertEqual(other.url.absoluteString, "sheepdog://window/w2:p1?computer=home")
        XCTAssertEqual(other.accessibilityLabel, "blog asks: Publish?, on Home Mac")
    }

    // MARK: - What fits

    func testVisibleRowsLeaveTheLastSlotForTheRest() {
        let rows = (1...3).map { LiveActivityContent.Row(pane: "p\($0)", agent: "a\($0)", question: "Q\($0)?") }
        let three = LiveActivityContent(phase: .listening, rows: rows)
        XCTAssertEqual(three.visibleRows(slots: 3).rows.count, 3)
        XCTAssertEqual(three.visibleRows(slots: 3).more, 0)
        XCTAssertEqual(three.visibleRows(slots: 2).rows.count, 1)
        XCTAssertEqual(three.visibleRows(slots: 2).more, 2)
        XCTAssertEqual(three.visibleRows(slots: 1).rows.count, 0)
        XCTAssertEqual(three.visibleRows(slots: 1).more, 3)

        let five = LiveActivityContent(phase: .listening, rows: rows, waiting: 5)
        XCTAssertEqual(five.visibleRows(slots: 3).rows.map(\.agent), ["a1", "a2"])
        XCTAssertEqual(five.visibleRows(slots: 3).more, 3)

        let one = LiveActivityContent(phase: .listening, rows: [rows[0]])
        XCTAssertEqual(one.visibleRows(slots: 1).rows.count, 1)
        XCTAssertEqual(one.visibleRows(slots: 1).more, 0)

        XCTAssertEqual(LiveActivityContent.moreText(3, afterRows: true), "3 more waiting")
        XCTAssertEqual(LiveActivityContent.moreText(3, afterRows: false), "3 agents waiting")
        XCTAssertEqual(LiveActivityContent.moreText(1, afterRows: false), "1 agent waiting")
    }

    func testRowsWithoutTextStillCountAsWaiting() {
        // A pushed update may carry counts only.
        let counts = LiveActivityContent(phase: .locked, waiting: 2, working: 1)
        XCTAssertEqual(counts.visibleRows(slots: 3).rows.count, 0)
        XCTAssertEqual(counts.visibleRows(slots: 3).more, 2)
    }

    // MARK: - VoiceOver

    func testAccessibilitySentences() {
        let c = make(.speaking, muted: true, agents: [agent("a", .blocked), agent("b", .blocked), agent("c", .working)], computer: "Work Mac")
        XCTAssertEqual(c?.accessibilityLabel(voiceName: "Rex"),
                       "Rex is speaking, on Work Mac. Microphone muted. 2 agents waiting for an answer. 1 working, 0 done")
        XCTAssertEqual(c?.compactAccessibilityLabel, "Speaking, muted, 2 waiting")
        XCTAssertEqual(make(.muted, muted: true)?.accessibilityLabel(voiceName: "Rex"), "Microphone muted. Rex can still talk")
        XCTAssertEqual(make(agents: [agent("a", .blocked)], questions: [question("p-a", "Run tests?")])?.rows.first?.accessibilityLabel,
                       "a asks: Run tests?")
    }

    // MARK: - The wire

    func testEncodesWithinActivityKitsLimitAtMostContent() throws {
        let long = String(repeating: "x", count: 500)
        let agents = (1...10).map { agent(long + "\($0)", .blocked, pane: "w\($0):p\($0)", since: Double($0)) }
        let questions = agents.map { question($0.paneID, String(repeating: "é ", count: 400)) }
        var c = try XCTUnwrap(make(agents: agents, questions: questions, computer: long))
        c.rows = c.rows.map { var r = $0; r.computer = String(long.prefix(LiveActivityContent.nameLimit)); r.computerID = String(repeating: "f", count: 64); return r }
        let data = try JSONEncoder().encode(c)
        // The whole update, push envelope included, must stay under 4 KB.
        XCTAssertLessThan(data.count, 3000, "\(data.count) bytes")
    }

    func testRoundTripsAndDecodesLeniently() throws {
        let c = LiveActivityContent(phase: .muted, muted: true, computer: "Work Mac",
                                    rows: [.init(pane: "w1:p1", agent: "a", question: "Q?", computer: "Home Mac", computerID: "home")],
                                    waiting: 2, working: 1, done: 4)
        let data = try JSONEncoder().encode(c)
        XCTAssertEqual(try JSONDecoder().decode(LiveActivityContent.self, from: data), c)
        let json = try XCTUnwrap(String(data: data, encoding: .utf8))
        XCTAssertTrue(json.contains("\"computer_id\":\"home\""), json)

        let odd = #"{"phase":"howling","waiting":1}"#
        let decoded = try JSONDecoder().decode(LiveActivityContent.self, from: Data(odd.utf8))
        XCTAssertEqual(decoded.phase, .listening)
        XCTAssertEqual(decoded.waiting, 1)
        XCTAssertEqual(decoded.rows, [])
    }

    // MARK: - Pushed updates

    /// What the daemon pushes (internal/push ActivityState): the phase and
    /// counts in the clear, the rows sealed with the phone's content key.
    func testOpensThePushedRowsWithTheContentKey() throws {
        let key = SymmetricKey(size: .bits256)
        let keyData = key.withUnsafeBytes { Data($0) }
        let rows = #"{"rows":[{"pane":"w1:p1","agent":"auth-fix","question":"Run npm test?"}]}"#
        let box = try AES.GCM.seal(Data(rows.utf8), using: key)
        let c = (box.ciphertext + box.tag).base64EncodedString()
        let n = box.nonce.withUnsafeBytes { Data($0) }.base64EncodedString()
        let pushed = #"{"phase":"away","muted":false,"rows":[],"waiting":2,"working":1,"done":0,"sealed":{"c":"\#(c)","n":"\#(n)"}}"#
        let content = try JSONDecoder().decode(LiveActivityContent.self, from: Data(pushed.utf8))
        XCTAssertEqual(content.phase, .away)
        XCTAssertEqual(content.title, "Not listening")
        XCTAssertFalse(content.waitingOnly, "a voice session's banner, or a daemon that does not say: the buttons stay")
        let waiting = try JSONDecoder().decode(LiveActivityContent.self, from: Data(pushed.replacingOccurrences(of: #""muted":false"#, with: #""waiting_only":true"#).utf8))
        XCTAssertTrue(waiting.waitingOnly)
        XCTAssertEqual(waiting.title, "Waiting for you")
        XCTAssertEqual(content.rows, [])
        XCTAssertNotNil(content.sealed)

        let opened = content.opened(key: keyData)
        XCTAssertNil(opened.sealed)
        XCTAssertEqual(opened.rows.map(\.agent), ["auth-fix"])
        XCTAssertEqual(opened.rows.first?.url.absoluteString, "sheepdog://window/w1:p1")
        XCTAssertEqual(opened.waiting, 2)
        XCTAssertEqual(opened.visibleRows(slots: 3).more, 1)

        // No key, or the wrong one: the counts still show.
        XCTAssertEqual(content.opened(key: nil), content)
        XCTAssertEqual(content.opened(key: Data(repeating: 7, count: 32)), content)
        XCTAssertEqual(content.visibleRows(slots: 3).more, 2)
    }

    // MARK: - The banner without a voice session

    func testTheWaitingBannerSaysWhoWaitsAndNothingAboutAVoice() {
        let waiting = LiveActivityContent.waitingBanner(agents: [agent("a", .blocked), agent("b", .working)], questions: [question("p-a", "Run it?")])
        XCTAssertEqual(waiting.phase, .away, "what the daemon pushes, so the next push changes nothing")
        XCTAssertTrue(waiting.waitingOnly)
        XCTAssertEqual(waiting.rows.map(\.question), ["Run it?"])
        XCTAssertEqual(waiting.title, "Waiting for you")
        XCTAssertEqual(waiting.accessibilityLabel(voiceName: "Sheepdog"), "Sheepdog. 1 agent waiting for an answer. 1 working, 0 done")
        XCTAssertEqual(waiting.islandCenterTitle(isStale: true), "May be out of date")
        XCTAssertFalse(waiting.compactAccessibilityLabel(isStale: true).contains("voice session"))
        // A voice banner of an app that is away, with nobody waiting.
        XCTAssertEqual(LiveActivityContent(phase: .away).title, "Not listening")
        XCTAssertEqual(LiveActivityContent(phase: .away).islandCenterTitle(isStale: true), LiveActivityContent.staleTitle)
    }

    func testKeepsTheNewestBannerThatShowsWhoWaits() {
        let voice = LiveActivityContent(phase: .listening, waiting: 1)
        var away = LiveActivityContent(phase: .away, waiting: 1)
        XCTAssertNil(LiveActivityContent.bannerToKeep([(voice, t0), (away, t0)]), "left by a voice session")
        away.waitingOnly = true
        XCTAssertEqual(LiveActivityContent.bannerToKeep([(voice, t0 + 9), (away, t0), (away, t0 + 5), (away, nil)]), 2)
    }

    /// The daemon ends the banner when only muted spaces wait; so does the app.
    func testNobodyWaitsWhenOnlyAMutedSpaceDoes() {
        var muted = agent("a", .blocked)
        muted.attention = AgentAttention(group: .needsYou, muted: true)
        XCTAssertEqual(LiveActivityContent.waitingBanner(agents: [muted], questions: []).waiting, 0)
        XCTAssertEqual(LiveActivityContent.waitingBanner(agents: [muted, agent("b", .blocked)], questions: []).waiting, 2)
    }

    func testRefreshComesWellBeforeStale() {
        XCTAssertLessThan(LiveActivityContent.refreshInterval * 2, LiveActivityContent.staleAfter)
    }
}
