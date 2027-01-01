package web

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
)

// codeRepo is a repository with one commit on main, a checked-out branch
// "work", and an origin whose main is the same as last fetched.
func codeRepo(t *testing.T) string {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_COUNT", "0")
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	gitT(t, dir, "init", "-q", "-b", "main")
	commitT(t, dir, "a.txt", "one\n")
	gitT(t, dir, "config", "remote.origin.url", "https://example.invalid/r.git")
	gitT(t, dir, "update-ref", "refs/remotes/origin/main", "HEAD")
	gitT(t, dir, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	gitT(t, dir, "switch", "-qc", "work")
	return dir
}

func commitT(t *testing.T, dir, name, text string) {
	t.Helper()
	writeT(t, filepath.Join(dir, name), text)
	gitT(t, dir, "add", name)
	gitT(t, dir, "commit", "-qm", name)
}

// fetched puts commits on origin's main, made from it by change, and comes
// back to work: what a fetch after somebody's push leaves.
func fetched(t *testing.T, dir string, change func()) {
	t.Helper()
	gitT(t, dir, "switch", "-q", "--detach", "origin/main")
	change()
	gitT(t, dir, "update-ref", "refs/remotes/origin/main", "HEAD")
	gitT(t, dir, "switch", "-q", "work")
}

func wantLine(t *testing.T, dir, want string) {
	t.Helper()
	if got := codeLine(context.Background(), gitRunner{bin: "git", dir: dir}); got != want {
		t.Errorf("line = %q, want %q", got, want)
	}
}

func TestCodeLineCounts(t *testing.T) {
	dir := codeRepo(t)
	wantLine(t, dir, "all on main")
	commitT(t, dir, "b.txt", "b\n")
	wantLine(t, dir, "1 commit not on main yet")
	commitT(t, dir, "b.txt", "b\nb\n")
	wantLine(t, dir, "2 commits not on main yet")
	writeT(t, filepath.Join(dir, "a.txt"), "two\n")
	writeT(t, filepath.Join(dir, "new", "x"), "x\n")
	writeT(t, filepath.Join(dir, "new", "y"), "y\n")
	wantLine(t, dir, "3 files not committed")
}

// Merged on this computer, but not on the remote: "all on main" would hide
// that nobody else has it.
func TestCodeLineLocalMainAhead(t *testing.T) {
	dir := codeRepo(t)
	gitT(t, dir, "switch", "-q", "main")
	commitT(t, dir, "b.txt", "b\n")
	wantLine(t, dir, "1 commit not on origin/main yet")
	// A branch from there owes only its own commit to main.
	gitT(t, dir, "switch", "-qc", "next")
	commitT(t, dir, "c.txt", "c\n")
	wantLine(t, dir, "1 commit not on main yet")
}

// A squash leaves the commits off main. The same content there says it, also
// after main went on elsewhere; once main changed the same file nothing can.
func TestCodeLineSquash(t *testing.T) {
	dir := codeRepo(t)
	commitT(t, dir, "b.txt", "b\n")
	commitT(t, dir, "b.txt", "b\nb\n")
	gitT(t, dir, "config", "branch.work.remote", "origin")
	gitT(t, dir, "config", "branch.work.merge", "refs/heads/work")
	gitT(t, dir, "config", "remote.origin.fetch", "+refs/heads/*:refs/remotes/origin/*")
	gitT(t, dir, "update-ref", "refs/remotes/origin/work", "work")
	fetched(t, dir, func() { commitT(t, dir, "b.txt", "b\nb\n"); commitT(t, dir, "c.txt", "c\n") })
	wantLine(t, dir, "all on main")
	fetched(t, dir, func() { commitT(t, dir, "b.txt", "later\n") })
	wantLine(t, dir, "2 commits not on main yet")
	gitT(t, dir, "update-ref", "-d", "refs/remotes/origin/work") // the remote deleted the merged branch
	wantLine(t, dir, "")
}

// A rebase merge gives the commits new ids, and main may go on in the file.
func TestCodeLineRebased(t *testing.T) {
	dir := codeRepo(t)
	commitT(t, dir, "b.txt", "b\n")
	fetched(t, dir, func() {
		commitT(t, dir, "c.txt", "c\n")
		gitT(t, dir, "cherry-pick", "work")
		commitT(t, dir, "b.txt", "later\n")
	})
	wantLine(t, dir, "all on main")
}

// Where the answer is not certain there is none.
func TestCodeLineUnsure(t *testing.T) {
	for name, change := range map[string]func(t *testing.T, dir string){
		"no default branch": func(t *testing.T, dir string) {
			gitT(t, dir, "branch", "-qm", "main", "trunk")
			dropOrigin(t, dir)
			gitT(t, dir, "config", "--unset", "remote.origin.url")
		},
		"remote never fetched": dropOrigin,
		"no common history": func(t *testing.T, dir string) {
			gitT(t, dir, "checkout", "-q", "--orphan", "o")
			commitT(t, dir, "z", "z\n")
		},
		"main is on another remote": func(t *testing.T, dir string) {
			gitT(t, dir, "config", "remote.upstream.url", "x")
			commitT(t, dir, "b", "b\n")
		},
		"a submodule is not looked in": func(t *testing.T, dir string) {
			commitT(t, dir, ".gitmodules", "")
			gitT(t, dir, "update-ref", "refs/remotes/origin/main", "HEAD")
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := codeRepo(t)
			change(t, dir)
			wantLine(t, dir, "")
		})
	}
}

func dropOrigin(t *testing.T, dir string) {
	gitT(t, dir, "symbolic-ref", "-d", "refs/remotes/origin/HEAD")
	gitT(t, dir, "update-ref", "-d", "refs/remotes/origin/main")
}

// The repository's own settings name programs; a look nobody asked for runs
// none of them, and does not call a file changed that only its filter knows.
func TestCodeLineRunsNoFilter(t *testing.T) {
	dir := codeRepo(t)
	ran := filepath.Join(t.TempDir(), "ran")
	commitT(t, dir, ".gitattributes", "*.bin filter=evil\n")
	commitT(t, dir, "x.bin", "x\n")
	gitT(t, dir, "config", "filter.evil.clean", "touch '"+ran+"'; cat")
	gitT(t, dir, "config", "filter.evil.required", "true")
	gitT(t, dir, "config", "core.fsmonitor", "touch '"+ran+"'")
	writeT(t, filepath.Join(dir, "x.bin"), "y\n")
	wantLine(t, dir, "")
	if _, err := os.Stat(ran); err == nil {
		t.Error("a program from the repository's settings ran")
	}
	writeT(t, filepath.Join(dir, "x.bin"), "x\n")
	writeT(t, filepath.Join(dir, "a.txt"), "two\n")
	wantLine(t, dir, "1 file not committed")
}

// codeHarness serves the look; the returned func waits for the next change
// of a line.
func codeHarness(t *testing.T) (*harness, func()) {
	t.Helper()
	h := newHarness(t, harnessOpts{})
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	events := h.log.Subscribe(ctx)
	tap := h.log.Tap(codeTapBuffer)
	go h.srv.watchCode(ctx, tap)
	return h, func() {
		t.Helper()
		deadline := time.After(10 * time.Second)
		for {
			select {
			case ev := <-events:
				if ev.Type == "agent.code_state" {
					return
				}
			case <-deadline:
				t.Fatal("no agent.code_state")
			}
		}
	}
}

func (h *harness) codeLines() map[string]string {
	h.t.Helper()
	var st StateResponse
	h.getJSON("/api/state", &st)
	out := map[string]string{}
	for _, a := range st.Agents {
		out[a.PaneID] = a.CodeState
	}
	return out
}

func (h *harness) moveTo(pane, to string) {
	h.t.Helper()
	if code, body := h.postJSON("/api/inject/state", map[string]any{"pane_id": pane, "state": to}, nil); code != http.StatusOK {
		h.t.Fatalf("inject %s = %d %s", to, code, body)
	}
}

// The line comes with a stop, for every agent in the folder, goes while one
// of them works, and is right again when somebody opens the agent.
func TestCodeStateFollowsTheAgent(t *testing.T) {
	dir := codeRepo(t)
	h, changed := codeHarness(t)
	trackIn(t, h, "w1:p1", dir)
	trackIn(t, h, "w1:p2", dir)
	h.moveTo("w1:p2", "idle")
	h.moveTo("w1:p1", "done")
	changed()
	if got := h.codeLines(); got["w1:p1"] != "all on main" || got["w1:p2"] != "all on main" {
		t.Fatalf("after the stop: %v", got)
	}
	h.moveTo("w1:p1", "working")
	if got := h.codeLines(); got["w1:p1"] != "" || got["w1:p2"] != "" {
		t.Fatalf("while one works: %v", got)
	}
	writeT(t, filepath.Join(dir, "a.txt"), "two\n")
	h.moveTo("w1:p1", "done")
	changed()
	if got := h.codeLines(); got["w1:p1"] != "1 file not committed" {
		t.Fatalf("after the second stop: %v", got)
	}
	gitT(t, dir, "checkout", "-q", "a.txt") // by hand, in a terminal
	if code, body := h.postJSON("/api/agents/w1:p1/code-state", map[string]any{}, nil); code != http.StatusAccepted {
		t.Fatalf("open = %d %s", code, body)
	}
	changed()
	if got := h.codeLines(); got["w1:p1"] != "all on main" {
		t.Fatalf("after the open: %v", got)
	}
}

// The folders of the changes view's rules, and an agent on another computer,
// whose folder may exist here too, have no line.
func TestCodeStateRefusedFolders(t *testing.T) {
	dir := codeRepo(t)
	h, _ := codeHarness(t)
	t.Setenv("HOME", dir)
	if st := h.srv.codeAt(context.Background(), dir); st.line != "" {
		t.Errorf("home = %q", st.line)
	}
	t.Setenv("HOME", t.TempDir())
	if st := h.srv.codeAt(context.Background(), dir); st.line != "all on main" {
		t.Errorf("no longer home = %q", st.line)
	}
	if st := h.srv.codeAt(context.Background(), t.TempDir()); st.line != "" {
		t.Errorf("no repository = %q", st.line)
	}
	c := newCodeStates(time.Now)
	c.seen[dir] = codeState{root: dir, line: "all on main"}
	far := state.Agent{PaneID: "studio/w1:p1", Cwd: dir, State: herdr.StateIdle}
	if got := c.of(far, nil).line; got != "" {
		t.Errorf("another computer = %q", got)
	}
}

// Only the end of a turn is a stop: a start of the daemon with many agents at
// rest looks at none, and agents that stop together in one folder share a look.
func TestCodeLooksAreFew(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	for _, pane := range []string{"w1:p1", "w1:p2"} {
		trackIn(t, h, pane, "/x")
	}
	for _, from := range []herdr.State{"", herdr.StateDone, herdr.StateUnknown} {
		h.srv.codeMoved(herdr.Transition{PaneID: "w1:p1", From: from, To: herdr.StateIdle})
	}
	if _, ok := h.srv.code.next(); ok {
		t.Error("an agent that did not work was looked at")
	}
	h.srv.codeMoved(herdr.Transition{PaneID: "w1:p1", From: herdr.StateWorking, To: herdr.StateDone})
	h.srv.codeMoved(herdr.Transition{PaneID: "w1:p2", From: herdr.StateBlocked, To: herdr.StateIdle})
	if cwd, ok := h.srv.code.next(); !ok || cwd != "/x" {
		t.Fatalf("next = %q %v", cwd, ok)
	}
	h.srv.code.ask("/x", false) // opened while git looks
	if _, ok := h.srv.code.next(); ok {
		t.Error("a second look at one folder")
	}
}

// A look that a stop overtook may be older than the agent's work.
func TestCodeLookOvertaken(t *testing.T) {
	c := newCodeStates(time.Now)
	for stop, kept := range map[string]bool{"/r": false, "/r/sub": false, "/other": true} {
		c.ask("/r", true)
		c.next()
		c.forget(stop)
		if got := c.keep("/r", codeState{root: "/r", line: "all on main"}); got != kept {
			t.Errorf("a stop in %s: kept = %v", stop, got)
		}
		c.forget("")
	}
}
