package web

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/voice"
)

// fetchCall is one call of a test VoiceModelFetcher, answered by the test.
type fetchCall struct {
	provider string
	answer   chan fetchAnswer
}

type fetchAnswer struct {
	models []string
	err    error
}

func modelIDs(p voice.ProviderInfo) string {
	var ids []string
	for _, m := range p.Models {
		ids = append(ids, m.ID)
	}
	return strings.Join(ids, ",")
}

// TestVoiceModelsLiveList: the providers GET answers at once from what it
// has and fetches the live lists in the background, at most once per
// cache time; ?refresh=1 waits for the fetch; a failed refresh keeps the
// last list ("stale" with the reason); a fetched model passes the PUT.
// Driven by a fetcher the test answers and a fake clock, with no sleeps.
// Catches a GET that blocks on Google, a fetch on every GET, a list
// emptied by a failed fetch, and a live model the PUT refuses.
func TestVoiceModelsLiveList(t *testing.T) {
	var mu sync.Mutex
	now := time.Date(2026, 12, 18, 6, 0, 0, 0, time.UTC)
	clock := func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	calls := make(chan fetchCall, 8)
	fetch := func(ctx context.Context, id string) ([]string, error) {
		c := fetchCall{provider: id, answer: make(chan fetchAnswer)}
		calls <- c
		select {
		case a := <-c.answer:
			return a.models, a.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	h := newHarness(t, harnessOpts{voice: true, switcher: true, voiceModels: fetch, now: clock})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// next answers the next two fetches (one per available provider).
	next := func(gemini, openai fetchAnswer) {
		t.Helper()
		for range 2 {
			select {
			case c := <-calls:
				if c.provider == "gemini" {
					c.answer <- gemini
				} else {
					c.answer <- openai
				}
			case <-ctx.Done():
				t.Fatal("no fetch started")
			}
		}
	}
	byID := func(r VoiceProvidersResponse) map[string]voice.ProviderInfo {
		m := map[string]voice.ProviderInfo{}
		for _, p := range r.Providers {
			m[p.ID] = p
		}
		return m
	}

	// ?refresh=1 starts the fetches and waits for them.
	got := make(chan VoiceProvidersResponse, 1)
	go func() {
		var r VoiceProvidersResponse
		h.getJSON("/api/voice/providers?refresh=1", &r)
		got <- r
	}()
	next(fetchAnswer{models: []string{"gemini-9-live", "gemini-live-1"}}, fetchAnswer{err: errors.New("openai: timeout")})
	r := byID(<-got)
	if g := r["gemini"]; g.ModelsSource != "live" || g.ModelsError != "" || g.ModelsFetchedAt == nil || modelIDs(g) != "gemini-live-1,gemini-3.8-live,gemini-9-live" {
		t.Errorf("gemini after a fetch = %+v", g)
	}
	if o := r["openai"]; o.ModelsSource != "builtin" || o.ModelsError != "openai: timeout" || modelIDs(o) != "gpt-live-1" {
		t.Errorf("openai after a failed first fetch = %+v", o)
	}
	if o := r["other"]; o.ModelsSource != "fixed" {
		t.Errorf("unavailable = %+v", o)
	}

	// A fetched model passes the PUT's check (a switch on the harness's
	// one fake session cannot be made twice).
	if err := h.sw.CheckVoice("gemini", "gemini-9-live"); err != nil {
		t.Errorf("a live model is refused: %v", err)
	}
	if err := h.sw.CheckVoice("openai", "gemini-9-live"); err == nil {
		t.Error("a Gemini live model is accepted on openai")
	}

	// Within the cache time a GET starts no fetch.
	var plain VoiceProvidersResponse
	h.getJSON("/api/voice/providers", &plain)
	h.srv.voiceModels.mu.Lock()
	for id, e := range h.srv.voiceModels.entries {
		if e.running != nil {
			t.Errorf("%s: a GET within the cache time started a fetch", id)
		}
	}
	h.srv.voiceModels.mu.Unlock()

	// After it, a plain GET answers before the fetch it starts ends, and
	// a failed refresh keeps the last list.
	mu.Lock()
	now = now.Add(voiceModelsTTL)
	mu.Unlock()
	go func() {
		var r VoiceProvidersResponse
		h.getJSON("/api/voice/providers", &r)
		got <- r
	}()
	select {
	case plain = <-got:
	case <-ctx.Done():
		t.Fatal("a plain GET waited for the fetch it started")
	}
	if g := byID(plain)["gemini"]; g.ModelsSource != "live" || !strings.Contains(modelIDs(g), "gemini-9-live") {
		t.Errorf("gemini while refreshing = %+v", g)
	}
	next(fetchAnswer{err: errors.New("gemini: 503")}, fetchAnswer{err: errors.New("openai: timeout")})
	waitFor(t, 5*time.Second, func() bool {
		var r VoiceProvidersResponse
		h.getJSON("/api/voice/providers", &r)
		g := byID(r)["gemini"]
		return g.ModelsSource == "stale" && g.ModelsError == "gemini: 503" && strings.Contains(modelIDs(g), "gemini-9-live")
	}, "gemini stale with the last list")
}
