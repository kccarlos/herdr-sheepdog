package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/kccarlos/herdr-sheepdog/internal/brain/braintest"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/redact"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

// The person's own screen gets the last message of each of the four agents
// whole, paths and all, its secrets masked; the model and the state file get
// the journal's copy, at most 600 characters.
func TestLastMessageIsWholeForThePersonOnly(t *testing.T) {
	secret := "hunter2-not-a-real-secret"
	final := "Total fixed, see /work/w5/calc/total.go, key " + secret + ".\n" + strings.Repeat("A finding in the middle.\n", 200) + "UNHEARD-MIDDLE\n" + strings.Repeat("Another finding.\n", 200) + "What is next: nothing."
	want := strings.Replace(final, secret, redact.Mask, 1)
	q := jsonString(final)
	for kind, lines := range map[string][]string{
		"claude": {`{"type":"user","message":{"role":"user","content":"Fix it."}}`, `{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":` + q + `}]}}`},
		"codex":  {`{"type":"event_msg","payload":{"type":"user_message","message":"Fix it."}}`, `{"type":"event_msg","payload":{"type":"task_complete","last_agent_message":` + q + `}}`},
		"agy":    {`{"step_index":0,"type":"USER_INPUT","content":"<USER_REQUEST>\nFix it.\n</USER_REQUEST>"}`, `{"step_index":1,"type":"PLANNER_RESPONSE","content":` + q + `}`},
		"grok":   {`{"type":"user","content":[{"type":"text","text":"Fix it."}]}`, `{"type":"assistant","content":` + q + `}`},
	} {
		t.Run(kind, func(t *testing.T) {
			m := braintest.NewModel()
			m.EventDefault = announceReply("Auth fixed the total.", "idle", "", "", false)
			h := newBrainHarness(t, m, withWorkerLog(t.TempDir()), func(c *Config) { c.Redactor = redact.New(secret) })
			h.addAgent("w5:p1", "auth", kind, herdr.StateWorking)
			path := filepath.Join(t.TempDir(), "record.jsonl")
			if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := h.store.Update("w5:p1", func(a *state.Agent) {
				a.SessionSource, a.SessionKind, a.SessionValue = "herdr:"+kind, herdr.SessionKindPath, path
			}); err != nil {
				t.Fatal(err)
			}
			got, err := h.sup.LastMessage(context.Background(), "w5:p1")
			if err != nil || got.Text != want || got.Cut {
				t.Fatalf("LastMessage = %d runes, cut %v, %v; want %d", utf8.RuneCountInString(got.Text), got.Cut, err, utf8.RuneCountInString(want))
			}
			h.sup.touch("w5:p1")
			doneAuth(h)
			row, _ := h.store.Get("w5:p1")
			if len(row.Journal) != 1 || row.Journal[0].LastAssistant == "" || utf8.RuneCountInString(row.Journal[0].LastAssistant) > journalAssistantRunes {
				t.Fatalf("journal = %+v", row.Journal)
			}
			kept, _ := json.Marshal(row)
			heard, _ := json.Marshal(m.Calls())
			if len(m.Calls()) == 0 {
				t.Fatal("the model was not called")
			}
			for where, b := range map[string][]byte{"the row": kept, "the model": heard} {
				if strings.Contains(string(b), "UNHEARD-MIDDLE") || strings.Contains(string(b), secret) {
					t.Errorf("%s has the whole message or the secret", where)
				}
			}
		})
	}
}

// A key that stands across the end of a message too long to show is masked, not
// cut in half and shown.
func TestLastMessageMasksBeforeItCuts(t *testing.T) {
	secret := "hunter2-not-a-real-secret"
	h := newBrainHarness(t, braintest.NewModel(), withWorkerLog(t.TempDir()), func(c *Config) { c.Redactor = redact.New(secret) })
	h.addAgent("w5:p1", "auth", "grok", herdr.StateWorking)
	path := filepath.Join(t.TempDir(), "record.jsonl")
	text := strings.Repeat("一", workerlog.MaxMessage-10) + secret + " and more"
	if err := os.WriteFile(path, []byte(`{"type":"assistant","content":`+jsonString(text)+"}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := h.store.Update("w5:p1", func(a *state.Agent) {
		a.SessionSource, a.SessionKind, a.SessionValue = "herdr:grok", herdr.SessionKindPath, path
	}); err != nil {
		t.Fatal(err)
	}
	got, err := h.sup.LastMessage(context.Background(), "w5:p1")
	if err != nil || !got.Cut || strings.Contains(got.Text, "hunter2") || utf8.RuneCountInString(got.Text) != workerlog.MaxMessage {
		t.Errorf("%d runes, cut %v, %v, ends in %q", utf8.RuneCountInString(got.Text), got.Cut, err, got.Text[max(0, len(got.Text)-20):])
	}
}

// Without a message to show, the person reads why and where to look instead.
func TestLastMessageReasons(t *testing.T) {
	h := newBrainHarness(t, braintest.NewModel(), withWorkerLog(t.TempDir()))
	empty := filepath.Join(t.TempDir(), "record.jsonl")
	if err := os.WriteFile(empty, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.addAgent("w5:p1", "auth", "claude", herdr.StateWorking)
	for _, c := range []struct{ name, pane, kind, sessKind, value, want string }{
		{"gone", "w9:p9", "claude", "", "", "no_agent"},
		{"not reported", "w5:p1", "claude", "", "", "not_reported"},
		{"another kind", "w5:p1", "cursor", herdr.SessionKindID, "x", "unsupported_kind"},
		{"no file", "w5:p1", "grok", herdr.SessionKindID, "x", "not_found"},
		{"nothing said", "w5:p1", "claude", herdr.SessionKindPath, empty, "empty"},
	} {
		if _, err := h.store.Update("w5:p1", func(a *state.Agent) {
			a.Kind, a.SessionSource, a.SessionKind, a.SessionValue = c.kind, "", c.sessKind, c.value
		}); err != nil {
			t.Fatal(err)
		}
		_, err := h.sup.LastMessage(context.Background(), c.pane)
		var re *ReasonError
		if !errors.As(err, &re) || re.Reason != c.want || !strings.HasSuffix(err.Error(), ".") {
			t.Errorf("%s: %v (%+v), want %s", c.name, err, re, c.want)
		}
	}
}
