import XCTest
@testable import SheepdogKit

/// The daemon's own samples (internal/voicecall/testdata/voicecall, which project.yml puts
/// in the test bundle) and what a newer one may send.
final class VoiceCallTests: XCTestCase {
    private func sample(_ name: String) throws -> Any {
        let url = try XCTUnwrap(Bundle(for: Self.self).url(forResource: name, withExtension: "json", subdirectory: "voicecall"), name)
        return try JSONSerialization.jsonObject(with: Data(contentsOf: url))
    }

    private func data(_ object: Any) throws -> Data { try JSONSerialization.data(withJSONObject: object) }

    /// Catches a field, a state or a reason the app reads under another name.
    func testEveryMessageOfTheDaemonIsRead() throws {
        let all = try XCTUnwrap(sample("messages") as? [[String: Any]])
        XCTAssertGreaterThan(all.count, 10)
        var ends: Set<VoiceCallEndReason> = []
        for entry in all {
            let name = try XCTUnwrap(entry["name"] as? String)
            let json = try XCTUnwrap(entry["message"] as? [String: Any])
            let message = try WSMessage.decode(data(json))
            guard message.type == .call else {
                XCTAssertEqual(message.features, [VoiceCall.feature], name)
                continue
            }
            let call = try XCTUnwrap(message.call, name)
            let sent = try XCTUnwrap(json["call"] as? [String: Any])
            XCTAssertNotEqual(call.state, .unknown, name)
            XCTAssertEqual(call.state.rawValue, sent["state"] as? String, name)
            XCTAssertEqual(call.id, sent["id"] as? String ?? "", name)
            XCTAssertEqual(call.paneID, sent["pane_id"] as? String ?? "", name)
            XCTAssertEqual(call.spoken, sent["spoken"] as? String ?? "", name)
            XCTAssertEqual(call.canInterrupt, sent["can_interrupt"] as? Bool, name)
            XCTAssertEqual(call.since != nil, sent["since"] != nil, name)
            XCTAssertEqual(call.text, sent["text"] as? String, name)
            XCTAssertEqual(call.reason?.rawValue, sent["reason"] as? String, name)
            if let reason = call.reason { ends.insert(reason) }
        }
        XCTAssertEqual(ends, Set(VoiceCallEndReason.allCases).subtracting([.unknown]), "a sample of every end")
    }

    func testOffersRefusalsRoutesAndSettingsAreRead() throws {
        for entry in try XCTUnwrap(sample("offers") as? [[String: Any]]) {
            let name = try XCTUnwrap(entry["name"] as? String)
            var agent: [String: Any] = ["pane_id": "w3:p6", "alias": "blog", "state": "idle"]
            agent["call"] = entry["call"]
            let read = try DaemonClient.decoder.decode(Agent.self, from: data(agent)).call
            guard let sent = entry["call"] as? [String: Any] else {
                XCTAssertNil(read, name)
                continue
            }
            let offer = try XCTUnwrap(read, name)
            XCTAssertEqual(offer.can, sent["can"] as? Bool, name)
            XCTAssertEqual(offer.reason?.rawValue, sent["reason"] as? String, name)
            XCTAssertEqual(offer.why, sent["why"] as? String, name)
        }
        var reasons: Set<VoiceCallRefusal.Reason> = []
        for entry in try XCTUnwrap(sample("refusals") as? [[String: Any]]) {
            let body = try XCTUnwrap(entry["body"] as? [String: String])
            let refusal = try XCTUnwrap(VoiceCallRefusal(body: data(body)))
            XCTAssertEqual(refusal.reason.rawValue, body["reason"])
            XCTAssertEqual(refusal.text, body["error"])
            reasons.insert(refusal.reason)
        }
        XCTAssertEqual(reasons, Set(VoiceCallRefusal.Reason.allCases).subtracting([.unknown]))
        let routes = try XCTUnwrap(sample("routes") as? [[String: Any]])
        let answer = try XCTUnwrap(routes.first?["answer"])
        XCTAssertEqual(try DaemonClient.decoder.decode(VoiceCall.self, from: data(answer)).state, .ringing)
        let settings = try XCTUnwrap(sample("settings") as? [[String: Any]]).map { entry in
            try DaemonClient.decoder.decode(DaemonSettings.self, from: data(entry.merging(["chattiness": "normal", "levels": [String]()]) { a, _ in a }))
        }
        XCTAssertEqual(settings.map { $0.voiceCalls?.on }, [false, true])
        XCTAssertEqual(settings.last?.voiceCalls?.device, "d4k2")
        XCTAssertNotNil(settings.last?.voiceCalls?.at)
    }

    /// Catches a newer daemon's value that makes the whole message, or the
    /// whole list of agents, unreadable.
    func testUnknownValuesNeverBreakDecoding() throws {
        let odd = try WSMessage.decode(Data(#"{"type":"call","call":{"id":"c1","state":"parked","reason":"moon","since":"yesterday","can_interrupt":"maybe","more":[1]}}"#.utf8))
        XCTAssertEqual(odd.call, VoiceCall(id: "c1", state: .unknown, reason: .unknown))
        for call in [#"{"can":false,"reason":"moon","why":"Not now."}"#, #""soon""#, "7", "null", #"{"can":"yes"}"#] {
            let agent = try DaemonClient.decoder.decode(Agent.self, from: Data(#"{"pane_id":"p","alias":"a","state":"idle","call":\#(call)}"#.utf8))
            XCTAssertNotEqual(agent.call?.can, true, call)
        }
        XCTAssertEqual(VoiceCallRefusal(body: Data(#"{"reason":"moon","error":"Not now."}"#.utf8)), VoiceCallRefusal(reason: .unknown, text: "Not now."))
        XCTAssertNil(VoiceCallRefusal(body: Data(#"{"error":"no such agent"}"#.utf8)))
    }

    /// The daemon and the web page use the same numbers (PlaybackStart, PlaybackCap).
    func testThePlaybackProfileOfACall() {
        XCTAssertEqual(PlaybackProfile.call, PlaybackProfile(floorMilliseconds: 250, ceilingMilliseconds: 800))
        // An agent's sound: 180 ms every 180 ms, each up to 60 ms late.
        var queue = PlaybackQueue(profile: .call)
        let piece = [Int16](repeating: 1000, count: 4320)
        for i in 0 ..< 50 {
            let late = [0, 0.06, 0.02, 0.05, 0.0][i % 5]
            _ = queue.push(piece, now: 100 + Double(i) * 0.18 + late)
        }
        XCTAssertEqual(queue.underruns, 0, "no stutter in a sentence")
    }

    // MARK: - Words

    func testLongNamesAreItInASentence() {
        let long = "Invoice import for the shop on Elm Street"
        XCTAssertEqual(VoiceCallWords.state(VoiceCallLook(.muted), name: "blog"), "Muted. blog can’t hear you")
        XCTAssertEqual(VoiceCallWords.state(VoiceCallLook(.muted), name: long), "Muted. It can’t hear you")
        XCTAssertEqual(VoiceCallWords.otherQuestion(name: long, paused: false), "Tap to answer. What you say goes to it.")
        XCTAssertEqual(VoiceCallWords.letter("家庭相册整理"), "家")
        XCTAssertEqual(VoiceCallWords.letter("blog"), "B")
    }

    func testTheQuestionLineSaysWhatWorksNow() {
        func line(_ look: VoiceCallLook, interrupt: Bool = false) -> String {
            VoiceCallWords.ownQuestion(look, name: "blog", canInterrupt: interrupt)
        }
        XCTAssertEqual(line(VoiceCallLook(.listening)), "Say it, or tap")
        XCTAssertEqual(line(VoiceCallLook(.speaking)), "Tap to answer", "it does not listen yet")
        XCTAssertEqual(line(VoiceCallLook(.speaking), interrupt: true), "Say it, or tap")
        for kind in [VoiceCallLook.Kind.muted, .paused, .reconnecting] {
            XCTAssertEqual(line(VoiceCallLook(kind)), "Tap. blog can’t hear you")
        }
        XCTAssertEqual(VoiceCallWords.rowQuestion(VoiceCallLook(.listening), canInterrupt: false), "Say it, or tap")
        XCTAssertEqual(VoiceCallWords.rowQuestion(VoiceCallLook(.speaking), canInterrupt: false), "Tap to answer")
        XCTAssertEqual(VoiceCallWords.rowQuestion(VoiceCallLook(.speaking), canInterrupt: true), "Say it, or tap")
        XCTAssertEqual(VoiceCallWords.rowQuestion(VoiceCallLook(.muted), canInterrupt: true), "Tap to answer")
    }

    /// Catches a banner that sends the person to an orb that a call has replaced.
    func testABannerInACallNamesResume() throws {
        for notice in [LocalNotice.audioNotGivenBack, .audioFailedToResume("x"), .audioStopped("The microphone went away.")] {
            let hint = VoiceCallWords.bannerHint(notice.text)
            XCTAssertFalse(hint.contains("orb"), hint)
        }
        XCTAssertEqual(VoiceCallWords.bannerHint("Finish the call or whatever is using audio, then tap the orb again."),
                       "Finish the call or whatever is using audio, then tap Resume again.")
    }

    func testTheTimeOfACall() {
        let start = Date(timeIntervalSince1970: 1000)
        func at(_ s: TimeInterval) -> String { VoiceCallWords.time(from: start, to: start.addingTimeInterval(s)) }
        XCTAssertEqual([at(-3), at(9), at(134), at(3734)], ["0:00", "0:09", "2:14", "1:02:14"])
    }
}
