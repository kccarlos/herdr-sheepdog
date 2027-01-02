package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/supervisor"
	"github.com/kccarlos/herdr-sheepdog/internal/voice/wsproto"
)

// Later and Put away over HTTP, each undone with the body the daemon gave: the
// statuses, the counts, and that a put-off question is still listed, is not in
// the banner, and was sent no key.
func TestLaterAndPutAwayRoutes(t *testing.T) {
	h := newHarness(t, harnessOpts{marks: true})
	if !slices.Contains(h.srv.features(), wsproto.FeatureAgentLater) {
		t.Fatalf("features = %v", h.srv.features())
	}
	inject := func(path string, body map[string]any) {
		t.Helper()
		if code, b := h.postJSON(path, body, nil); code != http.StatusOK {
			t.Fatalf("%s = %d %s", path, code, b)
		}
	}
	inject("/api/inject/blocked", map[string]any{"pane_id": "e2e:asks", "alias": "shop", "kind": "codex", "screen": screenFixture(t, "codex-approval-prompt.screen.txt")})
	inject("/api/inject/pane", map[string]any{"pane_id": "e2e:work", "alias": "build", "kind": "codex", "state": "working", "screen": "Running...\n"})
	inject("/api/inject/state", map[string]any{"pane_id": "e2e:work", "state": "done", "screen": "All pass.\n"})

	type view struct {
		Agents []struct {
			PaneID    string                    `json:"pane_id"`
			Attention supervisor.AgentAttention `json:"attention"`
		} `json:"agents"`
		Questions []struct {
			ID string `json:"id"`
		} `json:"questions"`
		Counts supervisor.AttentionCounts `json:"attention_counts"`
	}
	look := func() (v view) {
		t.Helper()
		h.getJSON("/api/state", &v)
		return v
	}
	type moved struct {
		Attention supervisor.AgentAttention `json:"attention"`
		Undo      json.RawMessage           `json:"undo"`
	}
	move := func(path, body string, want int) (m moved) {
		t.Helper()
		if code, b := h.rawPost(path, body, &m); code != want {
			t.Fatalf("POST %s %s = %d %s, want %d", path, body, code, b, want)
		}
		return m
	}

	const later, away = "/api/agents/e2e:asks/later", "/api/agents/e2e:work/put-away"
	before := look()
	if len(before.Questions) != 1 || before.Counts != (supervisor.AttentionCounts{NeedsYou: 1, DoneUnread: 1}) {
		t.Fatalf("before = %+v", before)
	}
	id := before.Questions[0].ID
	until := time.Now().Add(time.Hour).Format(time.RFC3339)
	put := move(later, fmt.Sprintf(`{"pending_id": %q, "until": %q}`, id, until), http.StatusOK)
	gone := move(away, `{"on": true, "turn": 1}`, http.StatusOK)
	if put.Attention.Later == nil || !gone.Attention.PutAway || gone.Attention.Unread {
		t.Fatalf("moved: %+v, %+v", put.Attention, gone.Attention)
	}
	if v := look(); v.Counts != (supervisor.AttentionCounts{Later: 1, PutAway: 1}) || len(v.Questions) != 1 {
		t.Errorf("counts = %+v, questions %+v: an older app still shows the card", v.Counts, v.Questions)
	}
	if snap := h.srv.activityState(); snap.Waiting != 0 || len(snap.Rows) != 0 || waits(h.srv) {
		t.Errorf("the banner still counts it: %+v", snap)
	}
	if waits, _ := h.srv.waitingPanes(); len(waits) != 0 {
		t.Errorf("the banner still waits for it: %v", waits)
	}
	move(later, string(put.Undo), http.StatusOK)
	move(away, string(gone.Undo), http.StatusOK)
	if v := look(); v.Counts != before.Counts {
		t.Errorf("after both undos: %+v, want %+v", v.Counts, before.Counts)
	}

	move(later, fmt.Sprintf(`{"pending_id": %q}`, id), http.StatusBadRequest)
	move(later, fmt.Sprintf(`{"pending_id": "ap-old", "until": %q}`, until), http.StatusConflict)
	move(away, `{"on": true, "turn": 7}`, http.StatusConflict)
	move(away, `{"on": true}`, http.StatusBadRequest)
	move("/api/agents/e2e:nope/put-away", `{"on": true, "turn": 1}`, http.StatusNotFound)
	for _, ev := range h.log.Tail(0) {
		if ev.Type == "pending.confirmed" {
			t.Errorf("a move answered the question: %s", ev.Payload)
		}
	}
}

// A daemon that keeps no marks serves neither and says so.
func TestLaterAbsentWithoutMarks(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	if slices.Contains(h.srv.features(), wsproto.FeatureAgentLater) {
		t.Errorf("features = %v", h.srv.features())
	}
	if code, _ := h.rawPost("/api/agents/p/later", `{"pending_id": "x", "off": true}`, nil); code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503", code)
	}
}

func waits(s *Server) bool {
	_, ok := s.waitingSince(time.Time{})
	return ok
}
