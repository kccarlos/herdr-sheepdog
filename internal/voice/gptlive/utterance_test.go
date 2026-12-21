package gptlive

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/voice"
)

// settle lets the input utterance settle: once the reader has handled
// what c sent, SettleWait passes and a housekeeping pass ends it.
func settle(t *testing.T, s *Session, c *fakeConn, l *recLog, clk *testClock, cfg Config) {
	t.Helper()
	readerDone(t, c, l)
	clk.Advance(cfg.SettleWait)
	s.tick()
	s.mu.Lock()
	open := s.inputOpen
	s.mu.Unlock()
	if open {
		t.Fatal("the utterance did not settle")
	}
}

// TestUnclaimedWordsDoNotGlueToTheNextUtterance: an utterance the model
// answered itself (no delegation) must not be prefixed to the next one —
// seen live, "Which agent was that about" + "Stop" was no bare stop, so
// stop never ran.
func TestUnclaimedWordsDoNotGlueToTheNextUtterance(t *testing.T) {
	cfg := testConfig()
	calls := make(chan voice.ToolCall, 4)
	cfg.Handler = func(_ context.Context, call voice.ToolCall) (voice.ToolResult, error) {
		calls <- call
		return voice.ToolResult{Spoken: "ok", Scheduling: voice.UrgencyIdle}, nil
	}
	cfg.Classify = func(text string) (voice.ToolCall, bool) {
		if strings.EqualFold(strings.Trim(strings.TrimSpace(text), ".!"), "stop") {
			return voice.ToolCall{Name: voice.ToolStop}, true
		}
		return voice.ToolCall{Name: voice.ToolToSupervisor, Args: map[string]any{"text": text}}, true
	}
	cfg.SettleWait = 40 * time.Millisecond
	cfg.IdleClose = 10 * time.Second
	s, d, l, clk := startClocked(t, cfg)
	s.ClientAttached(true)
	_ = s.SendAudio(tone(3000, 640))
	waitFor(t, "open", s.Live)
	c := d.last()
	c.server(map[string]any{"type": evInputTranscript, "delta": "Which agent was that about"})
	settle(t, s, c, l, clk, cfg)
	clk.Advance(settledKeep) // past settledKeep
	c.server(map[string]any{"type": evInputTranscript, "delta": " Stop"})
	settle(t, s, c, l, clk, cfg)
	select {
	case call := <-calls:
		if call.Name != voice.ToolStop {
			t.Fatalf("call %+v", call)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("stop not run")
	}
}

// TestLateDelegationTakesTheSettledUtterance: a delegation that arrives
// just after the utterance settled still gets its words.
func TestLateDelegationTakesTheSettledUtterance(t *testing.T) {
	cfg := testConfig()
	got := make(chan voice.ToolCall, 1)
	cfg.Handler = func(_ context.Context, call voice.ToolCall) (voice.ToolResult, error) {
		got <- call
		return voice.ToolResult{Spoken: "ok"}, nil
	}
	cfg.SettleWait = 30 * time.Millisecond
	s, d, l, clk := startClocked(t, cfg)
	s.ClientAttached(true)
	_ = s.SendAudio(tone(3000, 640))
	waitFor(t, "open", s.Live)
	c := d.last()
	c.server(map[string]any{"type": evInputTranscript, "delta": "How is docs doing"})
	settle(t, s, c, l, clk, cfg)
	c.server(map[string]any{"type": evDelegationCreated, "delegation": map[string]any{"id": "item_late", "target": "client"}})
	select {
	case call := <-got:
		if call.Args["text"] != "How is docs doing" {
			t.Fatalf("call %+v", call)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no call")
	}
}

// TestTurnCompleteWaitsForTheShepherdsUtterance: the model's speech
// ending while the user talks must not emit EventTurnComplete (it
// closes the supervisor's voice input mid-utterance); it follows when
// the utterance settles, after the user's later words and before the
// final fragment.
func TestTurnCompleteWaitsForTheShepherdsUtterance(t *testing.T) {
	cfg := testConfig()
	cfg.SettleWait = 150 * time.Millisecond
	s, d, l, clk := startClocked(t, cfg)
	s.ClientAttached(true)
	_ = s.SendAudio(tone(3000, 640))
	waitFor(t, "open", s.Live)
	c := d.last()
	c.server(map[string]any{"type": evOutputTranscript, "delta": "Allow it?"})
	c.server(map[string]any{"type": evInputTranscript, "delta": " Yes"})
	readerDone(t, c, l)
	clk.Advance(cfg.SpeechHold) // the model's speech ends while the user talks
	s.tick()
	c.server(map[string]any{"type": evInputTranscript, "delta": " please"})
	settle(t, s, c, l, clk, cfg)
	var order []string
	waitFor(t, "final", func() bool {
		for {
			select {
			case ev := <-s.Events():
				switch e := ev.(type) {
				case voice.EventTurnComplete:
					order = append(order, "turn_complete")
				case voice.EventTranscript:
					if e.Dir == voice.DirIn {
						if e.Final {
							order = append(order, "final")
						} else {
							order = append(order, "in")
						}
					}
				}
			default:
				return len(order) > 0 && order[len(order)-1] == "final"
			}
		}
	})
	if strings.Join(order, ",") != "in,in,turn_complete,final" {
		t.Fatalf("order %v, want in,in,turn_complete,final", order)
	}
}

// TestPausedSentenceIsRelayedWhole: the 2026-09-23 23:53:26 shape — a
// pause longer than SettleWait mid-sentence settles the first half, then
// the second half settles too before the delegation arrives. The relay
// carries the whole sentence, not the tail ("sometimes").
func TestPausedSentenceIsRelayedWhole(t *testing.T) {
	cfg := testConfig()
	got := make(chan voice.ToolCall, 1)
	cfg.Handler = func(_ context.Context, call voice.ToolCall) (voice.ToolResult, error) {
		got <- call
		return voice.ToolResult{Spoken: "ok"}, nil
	}
	cfg.SettleWait = 40 * time.Millisecond
	s, d, l, clk := startClocked(t, cfg)
	s.ClientAttached(true)
	_ = s.SendAudio(tone(3000, 640))
	waitFor(t, "open", s.Live)
	c := d.last()
	for _, delta := range []string{"Tell the sheepdog claude", " that the iOS app voice still have lags."} {
		c.server(map[string]any{"type": evInputTranscript, "delta": delta})
	}
	settle(t, s, c, l, clk, cfg) // the pause: the first half settles
	for _, delta := range []string{" The status switch", " to mute sometimes"} {
		c.server(map[string]any{"type": evInputTranscript, "delta": delta})
	}
	settle(t, s, c, l, clk, cfg) // the second half settles too
	c.server(map[string]any{"type": evDelegationCreated, "delegation": map[string]any{"id": "item_paused", "target": "client"}})
	select {
	case call := <-got:
		want := "Tell the sheepdog claude that the iOS app voice still have lags. The status switch to mute sometimes"
		if call.Args["text"] != want {
			t.Fatalf("relayed %q, want %q", call.Args["text"], want)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no call")
	}
}
