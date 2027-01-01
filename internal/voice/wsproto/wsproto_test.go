package wsproto

import (
	"strings"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	cases := []struct {
		name string
		msg  Message
		want string // substrings that must appear on the wire
	}{
		{"mute", Mute(true), `"type":"mute","on":true`},
		{"silence", Silence(true), `"type":"silence","on":true`},
		{"speaking", Speaking(true), `{"type":"speaking","on":true}`},
		{"playback", Playback(PlaybackFlushed, 0), `{"type":"playback","state":"flushed","played_ms":0}`},
		{"playback-drained", Playback(PlaybackDrained, 4200), `"state":"drained","played_ms":4200`},
		{"drain", Drain("2026-10-08T00:48:51.950Z", 3900, 3800, 7800, DrainEarly), `{"type":"drain","played_ms":3800,"at":"2026-10-08T00:48:51.950Z","received_ms":7800,"buffer_ms":3900,"reason":"early"}`},
		{"cancel", Cancel(), `{"type":"cancel"}`},
		{"text", SimulateText("yes go ahead"), `"text":"yes go ahead"`},
		{"ping", Ping(), `{"type":"ping"}`},
		{"flush", Flush(), `{"type":"flush"}`},
		{"status", Status(VoiceReconnecting, true, ""), `"voice":"reconnecting","muted":true`},
		{"status-reason", Status(VoiceClosed, false, "replaced"), `"reason":"replaced"`},
		{"transcript", Transcript(DirOut, "hello", false), `"dir":"out","final":false`},
		{"error", Error("boom"), `"message":"boom"`},
		{"pong", Pong(), `{"type":"pong"}`},
		{"client-ready", ClientReady(1, ClientInfo{Name: "sheepdog-ios", Version: "0.2.0", Platform: "ios"}), `{"type":"client-ready","protocol":1,"client":{"name":"sheepdog-ios","version":"0.2.0","platform":"ios"}}`},
		{"call", CallFrame(Call{State: CallDesk}), `{"type":"call","call":{"state":"desk","can_interrupt":false}}`},
		{"bot-ready", BotReady(1, 1, "0.4.2", []string{FeaturePlayback}), `{"type":"bot-ready","protocol":1,"min_protocol":1,"daemon":{"version":"0.4.2"},"features":["playback"]}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b, err := tc.msg.Encode()
			if err != nil {
				t.Fatalf("encode: %v", err)
			}
			if !strings.Contains(string(b), tc.want) {
				t.Fatalf("wire %s does not contain %s", b, tc.want)
			}
			back, err := Parse(b)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			if back.Type != tc.msg.Type || back.Text != tc.msg.Text || back.Voice != tc.msg.Voice || back.Dir != tc.msg.Dir || back.State != tc.msg.State {
				t.Fatalf("round trip mismatch: %+v vs %+v", back, tc.msg)
			}
		})
	}
}

func TestParseRejects(t *testing.T) {
	bad := []string{
		`{}`,
		`{"type":"mute"}`,
		`{"type":"silence"}`,
		`{"type":"speaking"}`,
		`{"type":"playback"}`,
		`{"type":"playback","state":"paused","played_ms":1}`,
		`{"type":"playback","state":"drained"}`,
		`{"type":"playback","state":"flushed","played_ms":-5}`,
		`{"type":"drain","buffer_ms":0,"played_ms":10}`,
		`{"type":"drain","at":"yesterday","buffer_ms":0,"played_ms":10}`,
		`{"type":"drain","at":"2026-10-08T00:48:51Z","played_ms":10}`,
		`{"type":"drain","at":"2026-10-08T00:48:51Z","buffer_ms":-1,"played_ms":10}`,
		`{"type":"text"}`,
		`{"type":"status","voice":"weird"}`,
		`{"type":"transcript","dir":"sideways"}`,
		`{"type":"error"}`,
		`{"type":"nope"}`,
		`{"type":"client-ready"}`,
		`{"type":"bot-ready","protocol":1}`,
		`{"type":"call"}`,
		`{"type":"call","call":{"state":"busy"}}`,
		`{"type":"call","call":{"state":"on","pane_id":"w1:p1","spoken":"blog","since":"2027-01-02T09:02:00Z"}}`,
		`{"type":"call","call":{"state":"on","id":"c1","spoken":"blog","since":"2027-01-02T09:02:00Z"}}`,
		`{"type":"call","call":{"state":"desk","id":"c1","pane_id":"w1:p1","spoken":"blog","since":"2027-01-02T09:02:00Z"}}`,
		`not json`,
	}
	for _, in := range bad {
		if _, err := Parse([]byte(in)); err == nil {
			t.Errorf("Parse(%s) accepted", in)
		}
	}
}

func TestParsePlaybackStartedNeedsNoPlayed(t *testing.T) {
	m, err := Parse([]byte(`{"type":"playback","state":"started"}`))
	if err != nil || m.State != PlaybackStarted || m.PlayedMs != nil {
		t.Fatalf("started without played_ms: %+v %v", m, err)
	}
}

func TestPingAEC(t *testing.T) {
	m, err := Parse([]byte(`{"type":"ping","aec":"false"}`))
	if err != nil || m.AEC != AECOff {
		t.Fatalf("Parse = %+v, %v", m, err)
	}
	for v, want := range map[string]bool{AECOn: true, AECOff: true, AECUnknown: true, "": false, "yes": false} {
		if ValidAEC(v) != want {
			t.Errorf("ValidAEC(%q) = %v", v, !want)
		}
	}
}

func TestSilenceAndPingTimingStamps(t *testing.T) {
	speechEnd, seq, rtt := 312, 48, 26
	var mono int64 = 123456
	m := Silence(true)
	m.SpeechEndMs, m.Seq, m.MonoMs, m.RTTMs = &speechEnd, &seq, &mono, &rtt
	b, err := m.Encode()
	if err != nil {
		t.Fatalf("encode silence with stamps: %v", err)
	}
	back, err := Parse(b)
	if err != nil {
		t.Fatalf("parse silence with stamps: %v", err)
	}
	if back.SpeechEndMs == nil || *back.SpeechEndMs != 312 || back.Seq == nil || *back.Seq != 48 || back.MonoMs == nil || *back.MonoMs != 123456 || back.RTTMs == nil || *back.RTTMs != 26 {
		t.Fatalf("round-trip silence stamps = %+v", back)
	}
	for _, bad := range []string{
		`{"type":"silence","on":true,"speech_end_ms":-1}`,
		`{"type":"silence","on":true,"seq":-1}`,
		`{"type":"silence","on":true,"mono_ms":-5}`,
		`{"type":"ping","rtt_ms":-2}`,
		`{"type":"client-ready","protocol":1,"mono_ms":-1}`,
	} {
		if _, err := Parse([]byte(bad)); err == nil {
			t.Errorf("Parse(%s) accepted negative timing stamp", bad)
		}
	}
}
