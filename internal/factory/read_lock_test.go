package factory

import (
	"slices"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/factory/flow"
)

// TestReadsDoNotWaitForPass catches the slow Settings page: a pass holds e.mu
// for a whole project pass (git, hc, launches), and SettingRows and Asks used
// to queue behind it. They read the atomic state files and a separate probe
// cache, so they answer at once with the right content while e.mu is held.
func TestReadsDoNotWaitForPass(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	eng := New(Paths{DataDir: t.TempDir()}, nil)
	st := flow.State{Settings: flow.DefaultSettings(), Asks: []flow.Ask{{ID: "ask-1", Project: "p1", Kind: flow.KindRelease, Gated: true, Question: "Q?", Options: []string{"Yes", "No"}, Recommend: "Yes", At: now, Status: flow.AskStatusOpen}}}
	if err := SaveState(eng.Paths.State("p1"), st); err != nil {
		t.Fatal(err)
	}
	eng.probeMu.Lock()
	eng.cliProbes = map[string]cachedCLIProbe{"agy": {at: now, known: true, facts: flow.CLIFacts{Installed: true, SignedIn: true, Models: map[string]bool{"gemini-4-neon": true}}}}
	eng.probeMu.Unlock()

	type result struct {
		rows []flow.SettingRow
		asks []flow.Ask
		err  error
	}
	done := make(chan result, 1)
	eng.mu.Lock() // a pass in progress, held until the reads have answered
	go func() {
		rows, err := eng.SettingRows("p1")
		done <- result{rows, eng.Asks(true), err}
	}()
	var got result
	select {
	case got = <-done:
	case <-time.After(5 * time.Second): // failure bound only
		eng.mu.Unlock()
		t.Fatal("SettingRows/Asks waited for e.mu held by a pass")
	}
	eng.mu.Unlock()
	if got.err != nil {
		t.Fatal(got.err)
	}
	if len(got.asks) != 1 || got.asks[0].ID != "ask-1" {
		t.Fatalf("Asks(true) = %+v, want ask-1", got.asks)
	}
	i := slices.IndexFunc(got.rows, func(row flow.SettingRow) bool { return row.Models != nil })
	if i < 0 || !slices.Equal(got.rows[i].Models["agy"], []string{"gemini-4-neon"}) {
		t.Fatalf("rows lost the cached agy models: %+v", got.rows)
	}
}
