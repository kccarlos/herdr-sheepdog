package supervisor

import (
	"context"
	"encoding/json"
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

// endedWorld is a spawnWorld whose agents' records are in a folder of its own.
type endedWorld struct {
	*spawnWorld
	dir, claude, codex string
	starts             map[int]string // when each running process started
}

func newEndedWorld(t *testing.T) *endedWorld {
	w := &endedWorld{spawnWorld: newSpawnWorld(t), dir: t.TempDir(), starts: map[int]string{}}
	w.claude, w.codex = filepath.Join(w.dir, "claude"), filepath.Join(w.dir, "codex")
	w.sup.cfg.DataDir = w.dir
	w.sup.cfg.WorkerLog = workerlog.New(workerlog.Options{
		ClaudeProjects: filepath.Join(w.claude, "projects"), ClaudeSessions: filepath.Join(w.claude, "sessions"), CodexSessions: w.codex,
		TreePIDs:  func(workerlog.ProcessRoots) []int { return nil },
		OpenFiles: func([]int) []string { return nil },
		ProcStart: func(pid int) string { return w.starts[pid] },
	})
	return w
}

func endedID(n int) string { return fmt.Sprintf("0199aaaa-1111-4222-8333-%012d", n) }

func (w *endedWorld) write(path, text string) {
	w.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		w.t.Fatal(err)
	}
}

// run is an agent at work in pane with the session id; end is what ends it.
func (w *endedWorld) run(pane, kind, id string, change ...func(*herdr.Transition)) (end func(...func(*herdr.Transition))) {
	w.t.Helper()
	w.write(filepath.Join(w.claude, "projects", "x", id+".jsonl"), "{}\n")
	w.write(filepath.Join(w.codex, "2026", "09", "17", "rollout-2026-09-17T10-00-00-"+id+".jsonl"), "{}\n")
	tr := herdr.Transition{PaneID: pane, To: herdr.StateIdle, At: w.clock.Now(), Agent: kind, Name: "Login fix", Cwd: w.bench,
		Session: &herdr.AgentSession{Source: "herdr:" + kind, Agent: kind, Kind: herdr.SessionKindID, Value: id}}
	for _, c := range change {
		c(&tr)
	}
	w.sup.HandleTransition(context.Background(), tr)
	return func(change ...func(*herdr.Transition)) {
		tr := herdr.Transition{PaneID: pane, From: herdr.StateIdle, To: herdr.StateUnknown, At: w.clock.Now(), Closed: true}
		for _, c := range change {
			c(&tr)
		}
		w.sup.HandleTransition(context.Background(), tr)
	}
}

func (w *endedWorld) listed() []string {
	ids := []string{}
	for _, e := range w.sup.EndedAgents(false) {
		ids = append(ids, e.ID)
	}
	return ids
}

func (w *endedWorld) wantListed(why string, ids ...string) {
	w.t.Helper()
	if got := w.listed(); len(got)+len(ids) > 0 && !reflect.DeepEqual(got, ids) {
		w.t.Errorf("%s: listed %v, want %v", why, got, ids)
	}
}

func (w *endedWorld) reopen(id string) (NewAgentResult, error) {
	return w.sup.UserReopen(context.Background(), id, false)
}

// Catches: another command line than the program documents, a new session
// instead of the old one, a lost name, and a file with more than ids, folder,
// name and time or with rights for others.
func TestAnEndedAgentIsOpenedAgain(t *testing.T) {
	for kind, args := range map[string][]any{"claude": {"--resume", endedID(1)}, "codex": {"resume", endedID(1)}} {
		t.Run(kind, func(t *testing.T) {
			w := newEndedWorld(t)
			end := w.run("w5:p1", kind, endedID(1))
			w.wantListed("it runs")
			end()
			w.wantListed("it ended", endedID(1))
			path := filepath.Join(w.dir, "ended_agents.json")
			var file []map[string]any
			b, _ := os.ReadFile(path)
			if err := json.Unmarshal(b, &file); err != nil || len(file) != 1 {
				t.Fatalf("file = %s, %v", b, err)
			}
			for _, k := range []string{"id", "kind", "name", "given", "cwd", "ended_at"} {
				delete(file[0], k)
			}
			if st, _ := os.Stat(path); len(file[0]) != 0 || st.Mode().Perm() != 0o600 {
				t.Errorf("file has %v beside the known, mode %v", file[0], st.Mode())
			}
			w.sup.ended, w.sup.endedRead = nil, false // the daemon starts again
			res, err := w.reopen(endedID(1))
			if err != nil || res.PaneID != "w20:p1" {
				t.Fatalf("%s: %+v, %v", kind, res, err)
			}
			if got := w.startParams(); len(got) != 1 || got[0]["kind"] != kind || !reflect.DeepEqual(got[0]["args"], args) {
				t.Errorf("agent.start = %v", got)
			}
			if got := w.params("workspace.create"); len(got) != 1 || got[0]["cwd"] != w.bench {
				t.Errorf("opened in %v", got)
			}
			w.wantListed("it is open again")
			if _, err := w.reopen(endedID(1)); !errors.Is(err, ErrNoSuchEnded) || len(w.startParams()) != 1 {
				t.Errorf("a second tap: %v", err)
			}
			// It ends before its program said which session it has.
			w.detect("w20:p1", "", herdr.StateIdle)
			if kind == "claude" {
				waitFor(t, func() bool { a, _ := w.store.Get("w20:p1"); return a.SessionValue == endedID(1) }, "the session on the row")
				w.sup.HandleTransition(context.Background(), herdr.Transition{PaneID: "w20:p1", To: herdr.StateUnknown, Released: true})
				w.wantListed("it ended again", endedID(1))
			}
		})
	}
}

// Catches a row for an agent that is not the user's, is not here, or that its
// program could not open.
func TestWhatIsNotListed(t *testing.T) {
	w := newEndedWorld(t)
	w.sup.SetPhoneShells(func(pane string) bool { return pane == "w5:p8" })
	w.run("w5:p1", "agy", endedID(1))()
	w.run("w5:p2", "claude", "x; rm -rf ~")()
	w.run("w5:p3", "claude", endedID(3), func(t *herdr.Transition) {
		t.Labels = map[string]string{"sheepdog.project": "p", "sheepdog.role": "coordinator"}
	})()
	w.run("studio~t1", "claude", endedID(4))()
	w.run("w5:p5", "claude", endedID(5), func(t *herdr.Transition) { t.Cwd = "" })()
	end := w.run("w5:p6", "claude", endedID(6))
	if err := os.RemoveAll(filepath.Join(w.claude, "projects")); err != nil {
		t.Fatal(err)
	}
	end() // nothing was said in it
	w.wantListed("none can be opened")

	// The shell's switch covers what ran in a phone shell.
	w.run("w5:p8", "claude", endedID(8))()
	w.wantListed("the shell is off")
	if _, err := w.reopen(endedID(8)); !errors.Is(err, ErrNoSuchEnded) {
		t.Errorf("reopened behind the switch: %v", err)
	}
	if got := w.sup.EndedAgents(true); len(got) != 1 {
		t.Errorf("the shell is on: %v", got)
	}
}

// A transcript's path is as good as the id, and a session reported after the
// row's last change is the one that ended.
func TestTheSessionThatEnded(t *testing.T) {
	w := newEndedWorld(t)
	w.run("w5:p1", "codex", endedID(1), func(t *herdr.Transition) {
		t.Session.Kind, t.Session.Value = herdr.SessionKindPath, "/x/rollout-2026-09-17T10-00-00-"+t.Session.Value+".jsonl"
	})()
	w.wantListed("by path", endedID(1))
	w.run("w5:p9", "claude", endedID(3))()
	w.run("w5:p2", "claude", endedID(2))(func(t *herdr.Transition) {
		t.Session = &herdr.AgentSession{Source: "herdr:claude", Kind: herdr.SessionKindID, Value: endedID(3)}
	})
	w.wantListed("after /clear", endedID(3), endedID(1))
}

func TestTheListIsShortAndForgets(t *testing.T) {
	w := newEndedWorld(t)
	for i := range 21 {
		w.run("w5:p1", "claude", endedID(i))()
	}
	if got := w.listed(); len(got) != 20 || got[0] != endedID(20) || got[19] != endedID(1) {
		t.Errorf("listed %v", got)
	}
	w.clock.Advance(14 * 24 * time.Hour)
	if got := w.listed(); len(got) != 20 {
		t.Errorf("on the last day: %d", len(got))
	}
	w.clock.Advance(time.Second)
	w.wantListed("after 14 days")
}

// Every refusal says why in plain words, starts nothing and keeps the row.
func TestWhyAnEndedAgentIsNotOpened(t *testing.T) {
	refused := func(w *endedWorld, id, reason, words string) {
		t.Helper()
		_, err := w.reopen(id)
		var re *ReasonError
		if !errors.As(err, &re) || re.Reason != reason || !strings.Contains(err.Error(), words) {
			t.Errorf("err = %v, want %s: %s", err, reason, words)
		}
		if n := len(w.startParams()); n != 0 {
			t.Errorf("%s: %d starts", reason, n)
		}
	}
	w := newEndedWorld(t)
	w.run("w5:p1", "claude", endedID(1))()

	session := filepath.Join(w.claude, "sessions", "77.json")
	w.write(session, `{"sessionId":"`+endedID(1)+`","procStart":"141"}`)
	w.starts[77] = "141"
	refused(w, endedID(1), ReasonRunning, "is open already")
	delete(w.starts, 77) // its file outlives it

	w.sup.reopening = map[string]bool{endedID(1): true} // another device's tap
	refused(w, endedID(1), ReasonRunning, "is open already")
	w.sup.reopening = nil

	end := w.run("w5:p2", "claude", endedID(1))
	w.wantListed("it runs in another pane")
	refused(w, endedID(1), ReasonRunning, "is open already")
	end()

	lookPath = func(string) (string, error) { return "", errors.New("not found") }
	refused(w, endedID(1), ReasonNotInstalled, "Claude is not installed on this computer")

	if err := os.Remove(w.bench); err != nil {
		t.Fatal(err)
	}
	refused(w, endedID(1), ReasonFolderGone, "is gone: "+w.bench)
	w.wantListed("none was opened", endedID(1))
}

// Catches: a way around New agent's folder rule and its cap, and a row lost
// when the program does not start.
func TestOpenAgainKeepsTheRulesOfNewAgent(t *testing.T) {
	w := newEndedWorld(t)
	w.run("w5:p1", "claude", endedID(1))()
	outside := t.TempDir()
	w.run("w5:p2", "claude", endedID(2), func(t *herdr.Transition) { t.Cwd = outside })()
	if _, err := w.reopen(endedID(2)); !errors.Is(err, brain.ErrNotPermitted) {
		t.Errorf("outside the project folders: %v", err)
	}
	w.noStart = true
	var se *StartError
	if _, err := w.reopen(endedID(1)); !errors.As(err, &se) || se.PaneID == "" {
		t.Errorf("a failed start: %v", err)
	}
	w.wantListed("it did not start", endedID(2), endedID(1))
	for range spawnMax {
		w.sup.spawns = append(w.sup.spawns, w.clock.Now())
	}
	if _, err := w.reopen(endedID(1)); !errors.Is(err, brain.ErrNotPermitted) {
		t.Errorf("past the cap: %v", err)
	}
	if _, err := w.sup.startAgent(context.Background(), spawnStart{Kind: "claude", Dir: "bench", Session: "--help"}); !errors.Is(err, ErrUserAction) {
		t.Errorf("not an id: %v", err)
	}
}
