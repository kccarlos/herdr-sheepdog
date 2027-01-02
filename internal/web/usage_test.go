package web

import (
	"bytes"
	"context"
	"encoding/json"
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
// Code run again within 5 minutes, its numbers given for Codex's, a window left
// out because its time has come (the page says so instead), a time that Claude's
// numbers do not have, and the numbers in the log.
func TestPlanUsage(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	h.srv.deps.Supervisor = &fakeAgents{}
	if slices.Contains(h.srv.features(), wsproto.FeaturePlanUsage) {
		t.Error("listed without a program to ask")
	}
	now := time.Now()
	h.srv.deps.Now = func() time.Time { return now }
	runs, answer := 0, []cli.UsageWindow{{Minutes: 300, Left: 61, ResetsAt: now.Add(2 * time.Minute)}, {Minutes: 10080, Model: "Fable", Left: 83, ResetsAt: now.Add(time.Hour)}}
	h.srv.deps.PlanUsage = func(_ context.Context, kind cli.Backend) ([]cli.UsageWindow, error) {
		runs++
		if kind == cli.Codex {
			return []cli.UsageWindow{{Minutes: 300, Left: 9, ResetsAt: now, AsOf: now.Add(-time.Hour)}, {Minutes: 10080, Left: 17, ResetsAt: now.Add(time.Hour), AsOf: now.Add(-time.Hour)}}, nil
		}
		return answer, nil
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
	ask("claude", []int{61, 83}, 1)
	now, answer = now.Add(time.Minute), nil
	ask("claude", nil, 2)
	ask("claude", nil, 2) // not known is kept too
	ask("codex", []int{9, 17}, 3)
	if code, _ := h.do(h.authedRequest("POST", "/api/usage/claude", "", nil, map[string]any{}), nil); code != http.StatusUnauthorized {
		t.Errorf("without a device = %d", code)
	}
	for _, ev := range h.log.Tail(0)[before:] {
		if p := string(ev.Payload); strings.Contains(p, "61") && strings.Contains(p, "left") {
			t.Errorf("%s has the numbers: %s", ev.Type, p)
		}
	}
}

// Catches: two pages that open together each running Claude Code.
func TestPlanUsageRunsOnceAtATime(t *testing.T) {
	var u planUsage
	var runs atomic.Int32
	again, second := make(chan struct{}, 1), make(chan int, 1)
	windows := func(read func() ([]cli.UsageWindow, error)) int {
		got, _ := u.get(time.Now, read)
		return len(got)
	}
	var read func() ([]cli.UsageWindow, error)
	read = func() ([]cli.UsageWindow, error) {
		if runs.Add(1) > 1 {
			again <- struct{}{}
			return nil, cli.ErrUsage
		}
		go func() { second <- windows(read) }()
		select { // the other one has this long to start a run of its own
		case <-again:
		case <-time.After(50 * time.Millisecond):
		}
		return make([]cli.UsageWindow, 1), nil
	}
	if first, other := windows(read), <-second; first != 1 || other != 1 || runs.Load() != 1 {
		t.Errorf("got %d and %d windows from %d runs", first, other, runs.Load())
	}
}

// packed is an answer without its white space.
func packed(raw json.RawMessage) string {
	var b bytes.Buffer
	_ = json.Compact(&b, raw)
	return b.String()
}

// Catches: a failure that looks like "not known", one that takes the numbers
// from before with it or shows them as new, and a run again within 5 minutes
// after one that failed.
func TestPlanUsageFailed(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	h.srv.deps.Supervisor = &fakeAgents{}
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	h.srv.deps.Now = func() time.Time { return now }
	runs, err := 0, cli.ErrUsage
	h.srv.deps.PlanUsage = func(context.Context, cli.Backend) ([]cli.UsageWindow, error) {
		runs++
		if err != nil {
			return nil, err
		}
		return []cli.UsageWindow{{Minutes: 10080, Group: "Gemini", Left: 94}}, nil
	}
	ask := func(what, want string, wantRuns int) {
		t.Helper()
		var got json.RawMessage
		if code, _ := h.postJSON("/api/usage/agy", map[string]any{}, &got); code != http.StatusOK || packed(got) != want || runs != wantRuns {
			t.Errorf("%s: %d %s after %d runs, want %s after %d", what, code, got, runs, want, wantRuns)
		}
	}
	ask("failed", `{"windows":[],"failed":true}`, 1)
	err, now = nil, now.Add(4*time.Minute)
	ask("once in 5 minutes", `{"windows":[],"failed":true}`, 1)
	now = now.Add(time.Minute)
	ask("read", `{"windows":[{"minutes":10080,"group":"Gemini","left":94}]}`, 2)
	err, now = cli.ErrUsage, now.Add(time.Hour)
	old := `{"windows":[{"minutes":10080,"group":"Gemini","left":94,"as_of":"2027-01-01T12:05:00Z"}]}`
	ask("failed after", old, 3)
	now = now.Add(time.Hour)
	ask("and again", old, 4)
}

// Catches: the page offered without its route, a program without a name, and a
// list that asks a program what is left.
func TestUsageKinds(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	h.srv.deps.Supervisor = &fakeAgents{}
	h.srv.deps.PlanUsage = func(context.Context, cli.Backend) ([]cli.UsageWindow, error) {
		t.Error("the list asked a program")
		return nil, nil
	}
	if slices.Contains(h.srv.features(), wsproto.FeatureUsagePage) {
		t.Error("offered without a list")
	}
	h.srv.deps.UsageKinds = func() []cli.Backend { return []cli.Backend{cli.Claude, cli.Codex, cli.Agy, "odd"} }
	if !slices.Contains(h.srv.features(), wsproto.FeatureUsagePage) {
		t.Error("not offered")
	}
	var got json.RawMessage
	const want = `{"kinds":[{"kind":"claude","name":"Claude Code"},{"kind":"codex","name":"Codex"},{"kind":"agy","name":"Antigravity"}]}`
	if code := h.getJSON("/api/usage/kinds", &got); code != http.StatusOK || packed(got) != want {
		t.Errorf("%d %s", code, got)
	}
}
