package web

import (
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/kccarlos/herdr-sheepdog/internal/edit"
)

// Regression: the page or the app gets no change, an answer to another change is
// taken, or the event stream carries its lines.
func TestPendingEdit(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	shot, err := os.ReadFile("../../testdata/herdr/claude-2.1.354-edit.screen.txt")
	if err != nil {
		t.Fatal(err)
	}
	if code, body := h.postJSON("/api/inject/blocked", map[string]any{"pane_id": "fake:1", "alias": "auth", "kind": "claude", "screen": string(shot)}, nil); code != http.StatusOK {
		t.Fatalf("inject blocked = %d %s", code, body)
	}
	var st StateResponse
	h.getJSON("/api/state", &st)
	if len(st.Questions) != 1 || st.Questions[0].Edit == nil || st.PendingAction == nil || st.PendingAction.Edit == nil {
		t.Fatalf("questions = %+v", st.Questions)
	}
	id, v := st.Questions[0].ID, *st.Questions[0].Edit
	if v.State != edit.Shown || v.Hash == "" || v.Head != "@@ -1,2 +1,2 @@\n-apple 2\n+apple 3\n pear 4\n" || !v.Whole || v.Source != edit.FromScreen {
		t.Errorf("edit = %+v", v)
	}
	var full edit.Full
	if code := h.getJSON("/api/pending/"+id+"/edit", &full); code != http.StatusOK || full.Hash != v.Hash || len(full.Files) != 1 || full.Files[0].Diff != v.Head {
		t.Errorf("full = %d %+v", code, full)
	}
	if code := h.getJSON("/api/pending/ap-none/edit", nil); code != http.StatusNotFound {
		t.Errorf("another id = %d, want 404", code)
	}
	if !slices.Contains(h.srv.features(), "pending-edit") {
		t.Errorf("features = %v", h.srv.features())
	}
	for _, tc := range []struct {
		body   map[string]any
		code   int
		reason string
	}{
		{map[string]any{"edit_hash": "b3"}, http.StatusConflict, "edit_changed"},
		{map[string]any{"edit_seen": "unknown"}, http.StatusConflict, "edit_changed"},
		{map[string]any{"edit_seen": "yes"}, http.StatusBadRequest, ""},
		{map[string]any{"edit_seen": "unknown", "edit_hash": v.Hash}, http.StatusBadRequest, ""},
		{map[string]any{"edit_hash": v.Hash}, http.StatusOK, ""},
	} {
		tc.body["id"], tc.body["option"] = id, 1
		var got struct{ Error, Reason string }
		if code, body := h.postJSON("/api/pending/answer", tc.body, &got); code != tc.code || got.Reason != tc.reason {
			t.Errorf("%v = %d %s, want %d %q", tc.body, code, body, tc.code, tc.reason)
		}
	}
	for _, ev := range h.log.Tail(0) {
		if strings.HasPrefix(ev.Type, "pending.") || strings.HasPrefix(ev.Type, "web.pending") {
			if strings.Contains(string(ev.Payload), "apple") {
				t.Errorf("%s has a line of the change: %s", ev.Type, ev.Payload)
			}
		}
	}
}
