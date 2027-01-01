package web

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/cli"
	"github.com/kccarlos/herdr-sheepdog/internal/voice/wsproto"
)

// Catches: a program asked for another kind or without a paired device, Claude
// Code run again within 5 minutes, its numbers given for Codex's, a window that
// has started again, a time that Claude's numbers do not have, and the numbers
// in the log.
func TestPlanUsage(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	h.srv.deps.Supervisor = &fakeAgents{}
	if slices.Contains(h.srv.features(), wsproto.FeaturePlanUsage) {
		t.Error("listed without a program to ask")
	}
	now := time.Now()
	h.srv.deps.Now = func() time.Time { return now }
	runs, answer := 0, []cli.UsageWindow{{Minutes: 300, Left: 61, ResetsAt: now.Add(2 * time.Minute)}, {Minutes: 10080, Model: "Fable", Left: 83, ResetsAt: now.Add(time.Hour)}}
	h.srv.deps.PlanUsage = func(_ context.Context, kind cli.Backend) []cli.UsageWindow {
		runs++
		if kind == cli.Codex {
			return []cli.UsageWindow{{Minutes: 300, Left: 9, ResetsAt: now}, {Minutes: 10080, Left: 17, ResetsAt: now.Add(time.Hour), AsOf: now.Add(-time.Hour)}}
		}
		return answer
	}
	if !slices.Contains(h.srv.features(), wsproto.FeaturePlanUsage) {
		t.Error("not listed")
	}
	ticket := h.pairDevice().ticket
	h.asRemote()
	before := len(h.log.Tail(0))
	ask := func(kind string, wantLeft []int, wantRuns int) {
		t.Helper()
		var got struct{ Windows []cli.UsageWindow }
		code, _ := h.do(h.authedRequest("POST", "/api/usage/"+kind, ticket, nil, map[string]any{}), &got)
		var left []int
		for _, w := range got.Windows {
			left = append(left, w.Left)
		}
		for _, w := range got.Windows {
			if w.AsOf.IsZero() != (kind == "claude") {
				t.Errorf("%s is as of %v", kind, w.AsOf)
			}
		}
		if code != http.StatusOK || got.Windows == nil || !slices.Equal(left, wantLeft) || runs != wantRuns {
			t.Errorf("%s = %d %+v after %d runs, want %v after %d", kind, code, got.Windows, runs, wantLeft, wantRuns)
		}
	}
	ask("grok", nil, 0)
	ask("claude", []int{61, 83}, 1)
	now = now.Add(4 * time.Minute)
	ask("claude", []int{83}, 1)
	now, answer = now.Add(time.Minute), nil
	ask("claude", nil, 2)
	ask("claude", nil, 2) // not known is kept too
	ask("codex", []int{17}, 3)
	if code, _ := h.do(h.authedRequest("POST", "/api/usage/claude", "", nil, map[string]any{}), nil); code != http.StatusUnauthorized {
		t.Errorf("without a device = %d", code)
	}
	for _, ev := range h.log.Tail(0)[before:] {
		if p := string(ev.Payload); strings.Contains(p, "61") && strings.Contains(p, "left") {
			t.Errorf("%s has the numbers: %s", ev.Type, p)
		}
	}
}

// Catches: two sheets that open together each running Claude Code.
func TestPlanUsageRunsOnceAtATime(t *testing.T) {
	var u planUsage
	var runs atomic.Int32
	again, second := make(chan struct{}, 1), make(chan int, 1)
	var read func() []cli.UsageWindow
	read = func() []cli.UsageWindow {
		if runs.Add(1) > 1 {
			again <- struct{}{}
			return nil
		}
		go func() { second <- len(u.get(time.Now, read)) }()
		select { // the other one has this long to start a run of its own
		case <-again:
		case <-time.After(50 * time.Millisecond):
		}
		return make([]cli.UsageWindow, 1)
	}
	if first, other := len(u.get(time.Now, read)), <-second; first != 1 || other != 1 || runs.Load() != 1 {
		t.Errorf("got %d and %d windows from %d runs", first, other, runs.Load())
	}
}
