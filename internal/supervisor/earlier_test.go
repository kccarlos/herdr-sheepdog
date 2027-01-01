package supervisor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

// record writes a conversation that no agent of Sheepdog had, in cwd, written
// last that long ago.
func (w *endedWorld) record(kind, id, cwd string, ago time.Duration) {
	w.t.Helper()
	path := filepath.Join(w.codex, "2026", "09", "17", "rollout-2026-09-17T10-00-00-"+id+".jsonl")
	text := `{"type":"session_meta","payload":{"id":"` + id + `","cwd":"` + cwd + `"}}` + "\n" + `{"type":"event_msg","payload":{"type":"user_message","message":"Mend the moon"}}` + "\n"
	if kind == "claude" {
		path = filepath.Join(w.claude, "projects", workerlog.ClaudeSlug(cwd), id+".jsonl")
		text = `{"type":"user","cwd":"` + cwd + `","message":{"role":"user","content":"Mend the moon"}}` + "\n"
	}
	w.write(path, text)
	at := w.clock.Now().Add(-ago)
	if err := os.Chtimes(path, at, at); err != nil {
		w.t.Fatal(err)
	}
}

func (w *endedWorld) earlier() []EndedAgent {
	w.t.Helper()
	list, err := w.sup.EarlierAgents(context.Background())
	if err != nil {
		w.t.Fatal(err)
	}
	return list
}

// Catches: a start that is not Open again's, a second tap that opens a second
// one before the first has said what it runs, and what was said in the log.
func TestAnEarlierConversationIsOpened(t *testing.T) {
	for kind, args := range map[string][]any{"claude": {"--resume", endedID(1)}, "codex": {"resume", endedID(1)}} {
		t.Run(kind, func(t *testing.T) {
			w := newEndedWorld(t)
			w.record(kind, endedID(1), w.bench, time.Hour)
			got := w.earlier()
			if len(got) != 1 || got[0].ID != endedID(1) || got[0].Kind != kind || got[0].Name != "Mend the moon" || got[0].Cwd != w.bench || !got[0].EndedAt.Equal(w.clock.Now().Add(-time.Hour)) {
				t.Fatalf("listed %+v", got)
			}
			if res, err := w.reopen(endedID(1)); err != nil || res.PaneID != "w20:p1" {
				t.Fatalf("opened %+v, %v", res, err)
			}
			if got := w.startParams(); len(got) != 1 || got[0]["kind"] != kind || !reflect.DeepEqual(got[0]["args"], args) {
				t.Errorf("agent.start = %v", got)
			}
			w.fgBusy = func() bool { return true } // the program runs, and its processes do not tell
			_, err := w.reopen(endedID(1))
			var re *ReasonError
			if !errors.As(err, &re) || re.Reason != ReasonRunning || len(w.startParams()) != 1 {
				t.Errorf("a second tap: %v, %d starts", err, len(w.startParams()))
			}
			if got := w.earlier(); len(got) != 0 {
				t.Errorf("still listed: %+v", got)
			}
			w.log.mu.Lock()
			defer w.log.mu.Unlock()
			if all := fmt.Sprint(w.log.events); strings.Contains(all, "moon") {
				t.Errorf("what was said is in the log: %s", all)
			}
		})
	}
}

// Catches two programs on one conversation, and a way around the rules of New
// agent and of the phone shell: none is listed, and none is opened.
func TestWhatIsNoEarlierConversation(t *testing.T) {
	running := func(err error) bool {
		var re *ReasonError
		return errors.As(err, &re) && re.Reason == ReasonRunning
	}
	unknown := func(err error) bool { return errors.Is(err, ErrNoSuchEnded) }
	for _, c := range []struct {
		name, kind string
		ago        time.Duration
		set        func(w *endedWorld) (cwd string)
		refused    func(error) bool
	}{
		{name: "written to a moment ago", kind: "codex", ago: 4 * time.Minute, refused: running},
		{name: "an agent of herdr without a row has it", kind: "codex", refused: running, set: func(w *endedWorld) string {
			w.srv.SetPane(herdr.PaneInfo{PaneID: "w7:p1", WorkspaceID: "w7", Cwd: filepath.Join(w.root, "app"), Agent: "codex", Session: &herdr.AgentSession{Kind: herdr.SessionKindID, Value: endedID(1)}})
			return w.bench
		}},
		{name: "an agent there does not say what it has", kind: "codex", refused: running, set: func(w *endedWorld) string {
			w.srv.SetPane(herdr.PaneInfo{PaneID: "w7:p1", WorkspaceID: "w7", Cwd: w.bench, Agent: "codex"})
			return w.bench
		}},
		{name: "Claude Code has it outside herdr", kind: "claude", refused: running, set: func(w *endedWorld) string {
			w.write(filepath.Join(w.claude, "sessions", "77.json"), `{"sessionId":"`+endedID(1)+`","procStart":"141"}`)
			w.starts[77] = "141"
			return w.bench
		}},
		{name: "outside the project folders", kind: "claude", set: func(w *endedWorld) string { return w.t.TempDir() },
			refused: func(err error) bool { return errors.Is(err, brain.ErrNotPermitted) }},
		{name: "its folder is gone", kind: "claude", set: func(w *endedWorld) string { return w.bench + "/gone" }, refused: func(err error) bool {
			var re *ReasonError
			return errors.As(err, &re) && re.Reason == ReasonFolderGone
		}},
		{name: "it is in Ended, from a phone shell that is off", kind: "claude", refused: unknown, set: func(w *endedWorld) string {
			w.sup.SetPhoneShells(func(string) bool { return true })
			w.run("w5:p1", "claude", endedID(1))()
			if err := os.RemoveAll(filepath.Join(w.claude, "projects")); err != nil {
				w.t.Fatal(err)
			}
			return w.bench
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newEndedWorld(t)
			cwd := w.bench
			if c.set != nil {
				cwd = c.set(w)
			}
			if c.ago == 0 {
				c.ago = time.Hour
			}
			w.record(c.kind, endedID(1), cwd, c.ago)
			if got := w.earlier(); len(got) != 0 {
				t.Errorf("listed %+v", got)
			}
			if _, err := w.reopen(endedID(1)); !c.refused(err) || len(w.startParams()) != 0 || strings.Contains(err.Error(), "moon") {
				t.Errorf("err = %v, %d starts", err, len(w.startParams()))
			}
		})
	}
}
