package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/brain/braintest"
	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
)

// A tap on New agent needs no words of the user's and spends none; the
// directory and kind rails still hold.
func TestUserNewAgentIsTheUsersTap(t *testing.T) {
	w := newSpawnWorld(t)
	res, err := w.sup.UserNewAgent(context.Background(), NewAgentRequest{Kind: "claude", Dir: "bench"})
	if err != nil {
		t.Fatal(err)
	}
	if res.PaneID != "w20:p1" || res.Spoken != "Claude is ready in bench." || res.Blocked {
		t.Errorf("result = %+v", res)
	}
	if starts := w.startParams(); len(starts) != 1 || starts[0]["kind"] != "claude" || starts[0]["pane_id"] != "w20:p1" {
		t.Fatalf("agent.start = %v", starts)
	}
	ev := w.log.ofType("supervisor.spawn")
	if len(ev) != 1 || ev[0].Payload.(map[string]any)["via"] != "user" {
		t.Fatalf("supervisor.spawn = %+v", ev)
	}

	for name, req := range map[string]NewAgentRequest{
		"outside roots": {Kind: "claude", Dir: "/etc"},
		"unknown kind":  {Kind: "bash", Dir: "bench"},
		"not installed": {Kind: "gemini", Dir: "bench"},
		"bad branch":    {Kind: "codex", Dir: "bench", Worktree: "../main"},
		"lock branch":   {Kind: "codex", Dir: "bench", Worktree: "fix.lock"},
	} {
		if _, err := w.sup.UserNewAgent(context.Background(), req); err == nil {
			t.Errorf("%s: started", name)
		} else if name != "outside roots" && !errors.Is(err, ErrUserAction) {
			t.Errorf("%s: %v is not a bad request", name, err)
		} else if name == "outside roots" && !errors.Is(err, brain.ErrNotPermitted) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// The refusal is the same for a tap, but its words are the person's, and what
// they say to do works.
func TestAFolderOutsideTheProjectsSaysHowToUseIt(t *testing.T) {
	w := newSpawnWorld(t)
	w.sup.cfg.OpenFolder = "herdr workspace create --cwd"
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	dir := filepath.Join(home, "it's mine")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	start := func() error {
		_, err := w.sup.UserNewAgent(ctx, NewAgentRequest{Kind: "claude", Dir: "~/it's mine"})
		return err
	}
	_, _, space := w.sup.NewSpace(ctx, "~/it's mine", "", "")
	for what, err := range map[string]error{"agent": start(), "space": space} {
		if !errors.Is(err, brain.ErrNotPermitted) {
			t.Fatalf("%s: err = %v, want the rule to hold", what, err)
		}
		if msg := err.Error(); !strings.HasSuffix(msg, `: herdr workspace create --cwd '`+home+`/it'\''s mine'`) || strings.Contains(msg, "supervisor.") {
			t.Errorf("%s: %s", what, msg)
		}
	}
	// What the command does: the folder is open in herdr.
	w.srv.SetPane(herdr.PaneInfo{PaneID: "w9:p1", WorkspaceID: "w9", Cwd: dir})
	if err := start(); err != nil {
		t.Errorf("after the command: %v", err)
	}
}

func TestUserNewAgentInAFreshWorktree(t *testing.T) {
	oldGit(t)
	w := newSpawnWorld(t)
	w.srv.Handle("worktree.create", func(p json.RawMessage) (any, error) {
		pane := herdr.PaneInfo{PaneID: "w30:p1", WorkspaceID: "w30", Cwd: w.bench + "-fix-login", Status: herdr.StateUnknown}
		w.srv.SetPane(pane)
		w.srv.SetScreen(pane.PaneID, "❯ ")
		return map[string]any{"type": "worktree_created", "root_pane": pane}, nil
	})
	gitRepo(t, w.bench)
	opts, err := w.sup.Spaces(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !opts.Worktrees || kindList(opts.Kinds) != "claude:Claude codex:Codex agy:Antigravity" || len(opts.Folders) != 2 {
		t.Fatalf("options = %+v", opts)
	}
	res, err := w.sup.UserNewAgent(context.Background(), NewAgentRequest{Kind: "codex", Dir: "bench", Worktree: "fix-login", Text: "fix the login test"})
	if err != nil {
		t.Fatal(err)
	}
	if res.PaneID != "w30:p1" || !strings.Contains(res.Spoken, "a new worktree fix-login of bench") {
		t.Errorf("result = %+v", res)
	}
	created := w.params("worktree.create")
	if len(created) != 1 || created[0]["cwd"] != w.bench || created[0]["branch"] != "fix-login" || created[0]["focus"] != false {
		t.Fatalf("worktree.create = %v", created)
	}
	if len(w.params("workspace.create")) != 0 {
		t.Error("a workspace was opened in the project folder too")
	}

	// The app shows its own screens for these.
	for name, c := range map[string]struct {
		req    NewAgentRequest
		reason string
	}{
		"not git":       {NewAgentRequest{Kind: "codex", Dir: "app", Worktree: "fix-app"}, ReasonNotGit},
		"checked out":   {NewAgentRequest{Kind: "codex", Dir: "bench", Worktree: "main"}, ReasonBranchExists},
		"not installed": {NewAgentRequest{Kind: "gemini", Dir: "bench"}, ReasonNotInstalled},
	} {
		_, err := w.sup.UserNewAgent(context.Background(), c.req)
		var re *ReasonError
		if !errors.As(err, &re) || re.Reason != c.reason || !errors.Is(err, ErrUserAction) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	// A worktree typed by hand: herdr makes new ones only from the main
	// folder, so that is what the refusal names.
	side := filepath.Join(filepath.Dir(w.bench), "side")
	if out, err := exec.Command("git", "-C", w.bench, "worktree", "add", "-q", side).CombinedOutput(); err != nil {
		t.Fatalf("git worktree add: %v: %s", err, out)
	}
	_, err = w.sup.UserNewAgent(context.Background(), NewAgentRequest{Kind: "codex", Dir: side, Worktree: "fix-two"})
	if !errors.Is(err, ErrUserAction) || !strings.HasSuffix(err.Error(), side+" is a worktree; for a new one, use the repository's main folder, "+w.bench) {
		t.Errorf("from a worktree: %v", err)
	}
	if len(w.params("worktree.create")) != 1 {
		t.Error("a refused worktree reached herdr")
	}
	// A bare repository has no main folder to send them to.
	bare, its := filepath.Join(filepath.Dir(w.bench), "bare.git"), filepath.Join(filepath.Dir(w.bench), "bare-side")
	for _, args := range [][]string{{"clone", "-q", "--bare", w.bench, bare}, {"-C", bare, "worktree", "add", "-q", "-b", "other", its}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	_, err = w.sup.UserNewAgent(context.Background(), NewAgentRequest{Kind: "codex", Dir: its, Worktree: "fix-three"})
	if !errors.Is(err, ErrUserAction) || !strings.Contains(err.Error(), "a worktree of a bare repository") || len(w.params("worktree.create")) != 1 {
		t.Errorf("from a bare repository's worktree: %v", err)
	}
	// An existing branch checked out nowhere opens (herdr checks it out).
	if out, err := exec.Command("git", "-C", w.bench, "branch", "spare").CombinedOutput(); err != nil {
		t.Fatalf("git branch: %v: %s", err, out)
	}
	_, err = w.sup.UserNewAgent(context.Background(), NewAgentRequest{Kind: "codex", Dir: "bench", Worktree: "spare"})
	var spareErr *ReasonError
	if errors.As(err, &spareErr) {
		t.Errorf("spare branch refused: %v", err)
	}
	if len(w.params("worktree.create")) != 2 {
		t.Error("the spare branch did not reach herdr")
	}
}

// oldGit puts a git before 2.31 on PATH: it prints --path-format back instead
// of taking it (Debian 11, Ubuntu 20.04).
func oldGit(t *testing.T) {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	shim := "#!/bin/sh\nfor a; do shift; if [ \"$a\" = --path-format=absolute ]; then echo \"$a\"; else set -- \"$@\" \"$a\"; fi; done\nexec '" + git + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(shim), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// gitRepo makes dir a git repository whose branch main has one commit.
func gitRepo(t *testing.T, dir string) {
	t.Helper()
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "--allow-empty", "-m", "start"},
	} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
}

// The user's name for a new agent replaces the placeholder once the
// launch is done.
func TestUserNewAgentTakesTheUsersName(t *testing.T) {
	w := newSpawnWorld(t)
	res, err := w.sup.UserNewAgent(context.Background(), NewAgentRequest{Kind: "claude", Dir: "bench", Name: "  Login   fix "})
	if err != nil {
		t.Fatal(err)
	}
	w.detect(res.PaneID, "", herdr.StateIdle)
	waitFor(t, func() bool { return len(w.params("agent.rename")) == 1 }, "agent.rename")
	if r := w.params("agent.rename")[0]; r["target"] != "w20:p1" || r["name"] != "Login fix" {
		t.Errorf("agent.rename = %v", r)
	}
	long := NewAgentRequest{Kind: "claude", Dir: "bench", Name: strings.Repeat("x", 61)}
	if _, err := w.sup.UserNewAgent(context.Background(), long); !errors.Is(err, ErrUserAction) {
		t.Errorf("a 61-character name: %v", err)
	}
}

// Catches: herdr-core refuses every name, and the user's was lost with it.
func TestANewAgentKeepsItsNameWhenHerdrRefusesIt(t *testing.T) {
	w := newSpawnWorld(t)
	w.srv.Handle("agent.rename", func(json.RawMessage) (any, error) { return nil, errors.New("no names here") })
	res, err := w.sup.UserNewAgent(context.Background(), NewAgentRequest{Kind: "claude", Dir: "bench", Name: "Login fix"})
	if err != nil {
		t.Fatal(err)
	}
	w.detect(res.PaneID, "", herdr.StateIdle)
	waitFor(t, func() bool { row, _ := w.store.Get(res.PaneID); return state.Say(row) == "Login fix" }, "the name on the row")
}

// Any installed kind herdr supports starts by tap, agy included; the
// orchestrator's kinds stay brain.SpawnKinds.
func TestUserNewAgentStartsAgy(t *testing.T) {
	w := newSpawnWorld(t)
	res, err := w.sup.UserNewAgent(context.Background(), NewAgentRequest{Kind: "agy", Dir: "app"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Spoken != "Antigravity is ready in app." {
		t.Errorf("result = %+v", res)
	}
	if starts := w.startParams(); len(starts) != 1 || starts[0]["kind"] != "agy" {
		t.Fatalf("agent.start = %v", starts)
	}
	w.hear("open an antigravity in bench")
	if _, err := w.spawn(brain.SpawnRequest{Dir: "bench", Kind: "agy"}); err == nil {
		t.Error("the orchestrator started agy")
	}
}

// An agent started from an assistant's plan gets the framed goal; the orchestrator
// and the voice know its task by the plan's title.
func TestUserNewAgentFromAPlanIsNamedByItsTitle(t *testing.T) {
	w := newSpawnWorld(t)
	if _, err := w.sup.UserNewAgent(context.Background(), NewAgentRequest{Kind: "claude", Dir: "bench", Text: factory.PlanGoal("pln-1", "Dark mode", "Add it.")}); err != nil {
		t.Fatal(err)
	}
	// The instruction goes while the move to idle is still being handled:
	// that move must not finish it.
	sent := func() bool { return w.log.count("supervisor.spawn_instruction") == 1 }
	inMove(w.harness, func() {
		for end := time.Now().Add(processInfoTimeout); !sent() && time.Now().Before(end); {
			time.Sleep(time.Millisecond)
		}
	})
	w.detect("w20:p1", "", herdr.StateIdle)
	waitFor(t, sent, "supervisor.spawn_instruction")
	if got := w.promptRequests(); len(got) != 1 || !strings.Contains(got[0][1], "The owner read this plan") {
		t.Errorf("first prompt = %v, want the frame", got)
	}
	row, _ := w.store.Get("w20:p1")
	if p, _ := w.store.Pending(); row.CurrentTask != "Dark mode" || !strings.HasSuffix(p.SpokenSummary, " to dark mode.") {
		t.Errorf("task = %q, said %q, want the plan's title", row.CurrentTask, p.SpokenSummary)
	}
}

// inMove runs fn once inside the next HandleTransition, after the row has its
// new state and before the finish is announced.
func inMove(h *harness, fn func()) {
	var ran atomic.Bool
	h.srv.Handle("pane.process_info", func(json.RawMessage) (any, error) {
		if ran.CompareAndSwap(false, true) {
			fn()
		}
		return map[string]any{"type": "pane_process_info", "process_info": shellInfo(nil)}, nil
	})
}

// A move to idle finishes the instruction that was there before it, and no other.
func TestMoveToIdleAndTheNextInstruction(t *testing.T) {
	const pane = "w5:p1"
	running := func(t *testing.T) *harness {
		h := newHarness(t)
		h.addAgent(pane, "auth", "claude", herdr.StateIdle)
		h.send(pane, "do A")
		h.clock.Advance(time.Second)
		h.transition(pane, herdr.StateIdle, herdr.StateWorking)
		h.clock.Advance(time.Second)
		return h
	}
	t.Run("a refused send does not bring the finished task back", func(t *testing.T) {
		h := running(t)
		asked, refuse, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
		h.srv.Handle("agent.prompt", func(json.RawMessage) (any, error) {
			close(asked)
			<-refuse
			return nil, errors.New("refused")
		})
		go func() { defer close(done); h.send(pane, "do B") }()
		<-asked
		inMove(h, func() { close(refuse); <-done })
		h.transition(pane, herdr.StateWorking, herdr.StateIdle)
		if row, _ := h.store.Get(pane); row.CurrentTask != "" {
			t.Errorf("an idle agent still has the task %q", row.CurrentTask)
		}
	})
	t.Run("the same words sent again are a new instruction", func(t *testing.T) {
		h := running(t)
		inMove(h, func() { h.send(pane, "do A") })
		h.transition(pane, herdr.StateWorking, herdr.StateIdle)
		if row, _ := h.store.Get(pane); row.CurrentTask != "do A" {
			t.Errorf("task = %q, want the second one", row.CurrentTask)
		}
	})
	t.Run("looking at a finished agent keeps the next instruction", func(t *testing.T) {
		h := running(t)
		h.transition(pane, herdr.StateWorking, herdr.StateDone)
		h.send(pane, "do B")
		h.transition(pane, herdr.StateDone, herdr.StateIdle)
		h.transition(pane, herdr.StateIdle, herdr.StateWorking)
		h.say("stop")
		assertStopped(t, h, stopPhaseInterrupt, StopTriggerBareWord)
	})
}

// "started on" and the fact about a queued instruction name a plan by its title too.
func TestStartedAndQueuedNameAPlanByItsTitle(t *testing.T) {
	goal := factory.PlanGoal("pln-1", "Dark mode", "Add it.")
	h := newBrainHarness(t, braintest.NewModel(), func(c *Config) { c.Chattiness = string(Chatty) })
	h.addAgent("w5:p1", "auth", "claude", herdr.StateIdle)
	h.send("w5:p1", goal)
	h.clock.Advance(time.Second)
	h.transition("w5:p1", herdr.StateIdle, herdr.StateWorking)
	if got := h.pusher.all(); len(got) == 0 || got[len(got)-1].Text != `auth started on "Dark mode".` {
		t.Errorf("pushes = %+v", got)
	}
	h.clock.Advance(10 * time.Second)
	h.send("w5:p1", goal) // typed into the running turn
	h.clock.Advance(5 * time.Second)
	h.say("stop")
	if ev := h.log.ofType("supervisor.stopped"); len(ev) != 1 || payload(ev[0])["queued"] != "Dark mode" {
		t.Errorf("supervisor.stopped = %+v", ev)
	}
}

// A tap start that herdr detects at its trust question has started; one
// that never shows up fails with its pane, left at the shell prompt.
func TestUserNewAgentBlockedAndFailed(t *testing.T) {
	w := newSpawnWorld(t)
	w.startAs = herdr.StateBlocked
	res, err := w.sup.UserNewAgent(context.Background(), NewAgentRequest{Kind: "claude", Dir: "bench"})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Blocked || res.Spoken != "Claude started in bench and asks a question first." {
		t.Errorf("result = %+v", res)
	}

	w.noStart = true
	_, err = w.sup.UserNewAgent(context.Background(), NewAgentRequest{Kind: "codex", Dir: "app"})
	var se *StartError
	if !errors.As(err, &se) || se.PaneID != "w20:p2" || !strings.Contains(err.Error(), "Codex did not start in app: herdr did not see it running") {
		t.Fatalf("err = %v", err)
	}
	if w.log.count("supervisor.spawn_not_ready") != 1 {
		t.Error("no supervisor.spawn_not_ready")
	}
}

func TestUserCloseRenameInterrupt(t *testing.T) {
	h := closeWorld(t, braintest.NewModel())
	// The protected agent closes on the user's tap (the app confirmed it
	// by name); no words were said.
	if _, err := h.sup.UserClose(context.Background(), "w1:p1"); err != nil {
		t.Fatal(err)
	}
	if closed := h.srv.RequestsFor("pane.close"); len(closed) != 1 {
		t.Errorf("pane.close = %v", closed)
	}
	h.sup.cfg.OwnPane = "w2:p1"
	if _, err := h.sup.UserClose(context.Background(), "w2:p1"); !errors.Is(err, brain.ErrNotPermitted) {
		t.Errorf("close of the daemon's own pane = %v", err)
	}
	if _, err := h.sup.UserClose(context.Background(), "w9:p9"); !errors.Is(err, ErrNoSuchAgent) {
		t.Errorf("close of an unknown pane = %v", err)
	}
	if _, err := h.sup.UserRename(context.Background(), "w2:p1", "   "); !errors.Is(err, ErrUserAction) {
		t.Errorf("empty name = %v", err)
	}
	if echo, err := h.sup.UserRename(context.Background(), "w2:p1", "voice  app"); err != nil || !strings.Contains(echo, "voice app") {
		t.Errorf("rename = %q, %v", echo, err)
	}
	if _, err := h.sup.UserInterrupt(context.Background(), "w9:p9"); !errors.Is(err, ErrNoSuchAgent) {
		t.Errorf("interrupt of an unknown pane = %v", err)
	}
}

// Where no state comes for OpenCode, its start is done when its input line shows,
// not after the 60 s that ended in "not ready"; its first task goes in then.
func TestUserNewAgentWithoutAStateIsReadyAtItsInputLine(t *testing.T) {
	w := newSpawnWorld(t)
	w.startAs = herdr.StateUnknown
	oldLook := lookPath
	lookPath = func(name string) (string, error) { return "/usr/local/bin/" + name, nil }
	t.Cleanup(func() { lookPath = oldLook })
	var mu sync.Mutex
	looks := 0
	w.sup.herdr = &spawnScreens{spawnHerdr: w.sup.herdr.(spawnHerdr), read: func() string {
		mu.Lock()
		defer mu.Unlock()
		if looks++; looks < 3 {
			return "~/bench\n\n❯ opencode                      14:32:07" // the shell line that started it
		}
		return fixture(t, "opencode-done.screen.txt")
	}}
	res, err := w.sup.UserNewAgent(context.Background(), NewAgentRequest{Kind: "opencode", Dir: "bench", Text: "fix the login test"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Spoken != "OpenCode is ready in bench." {
		t.Errorf("result = %+v", res)
	}
	mu.Lock()
	if looks < 3 {
		t.Errorf("ready after %d looks, while the shell line still showed", looks)
	}
	mu.Unlock()
	w.sup.HandleTransition(context.Background(), herdr.Transition{PaneID: "w20:p1", To: herdr.StateUnknown, At: w.clock.Now(), Agent: "opencode", WorkspaceID: "w20", WorkspaceLabel: "bench", Cwd: w.bench})
	waitFor(t, func() bool { return w.log.count("supervisor.spawn_instruction") == 1 }, "supervisor.spawn_instruction")
	if got := w.promptRequests(); len(got) != 1 || !strings.Contains(got[0][1], "fix the login test") {
		t.Errorf("first prompt = %v, want the task once", got)
	}
}

// spawnHerdr is what a start needs of the backend.
type spawnHerdr interface {
	Herdr
	Spawner
}

// spawnScreens gives every read of a pane the text of read.
type spawnScreens struct {
	spawnHerdr
	read func() string
}

func (s *spawnScreens) Read(_ context.Context, paneID string, source herdr.ReadSource, _ int) (herdr.ReadResult, error) {
	return herdr.ReadResult{PaneID: paneID, Source: source, Text: s.read()}, nil
}

// Catches: a tapped model not reaching the agent's command line, or a name
// that is not one reaching it.
func TestUserNewAgentStartsWithTheModel(t *testing.T) {
	w := newSpawnWorld(t)
	if _, err := w.sup.UserNewAgent(context.Background(), NewAgentRequest{Kind: "claude", Dir: "app", Model: "haiku; rm -rf ~"}); !errors.Is(err, ErrUserAction) || len(w.startParams()) != 0 {
		t.Fatalf("bad model: err = %v, agent.start = %v", err, w.startParams())
	}
	if _, err := w.sup.UserNewAgent(context.Background(), NewAgentRequest{Kind: "claude", Dir: "app", Model: "anthropic/haiku"}); err != nil {
		t.Fatal(err)
	}
	starts := w.startParams()
	if len(starts) != 1 {
		t.Fatalf("agent.start = %v", starts)
	}
	if args, _ := starts[0]["args"].([]any); !slices.Equal(args, []any{"--model", "anthropic/haiku"}) {
		t.Errorf("agent.start args = %v", args)
	}
	view, err := w.sup.Spaces(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range view.Kinds {
		if (k.Kind == "claude") != slices.Contains(k.Models, "opus") {
			t.Errorf("kind %s models = %v", k.Kind, k.Models)
		}
	}
}

// Catches: a tapped effort not reaching a program's command line, in that
// program's own words, or a word that is not one of its levels reaching it.
func TestUserNewAgentStartsWithTheEffort(t *testing.T) {
	w := newSpawnWorld(t)
	for _, bad := range []string{"extreme", "auto", "high --dangerously-skip-permissions"} {
		if _, err := w.sup.UserNewAgent(context.Background(), NewAgentRequest{Kind: "claude", Dir: "app", Effort: bad}); !errors.Is(err, ErrUserAction) || len(w.startParams()) != 0 {
			t.Fatalf("effort %q: err = %v, agent.start = %v", bad, err, w.startParams())
		}
	}
	if _, err := w.sup.UserNewAgent(context.Background(), NewAgentRequest{Kind: "claude", Dir: "app", Effort: "high"}); err != nil {
		t.Fatal(err)
	}
	if args, _ := w.startParams()[0]["args"].([]any); !slices.Equal(args, []any{"--effort", "high"}) {
		t.Errorf("claude args = %v", args)
	}
	if got, want := spawnArgs("codex", "gpt-6-luna", "low"), []string{"-m", "gpt-6-luna", "-c", "model_reasoning_effort=low"}; !slices.Equal(got, want) {
		t.Errorf("codex args = %q, want %q", got, want)
	}
}
