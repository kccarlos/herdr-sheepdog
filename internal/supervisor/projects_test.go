package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os/exec"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/brain"
	"github.com/kccarlos/herdr-sheepdog/internal/brain/braintest"
	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/projects"
	"github.com/kccarlos/herdr-sheepdog/internal/push"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

// fakeEngine is the engine as the supervisor's events see it: who is in which
// pane, and which panes were poked.
type fakeEngine struct {
	roles map[string]string
	pokes chan string
}

func (e *fakeEngine) Poke(pane string) {
	select {
	case e.pokes <- pane:
	default:
	}
}

func (e *fakeEngine) RoleOf(pane string) (projects.Tag, bool) {
	role, ok := e.roles[pane]
	return projects.Tag{ID: "p3k9", Role: role}, ok
}

const (
	projectPane = "w5:p1"
	// inputScreen is Claude Code at rest, with a suggestion in its input line.
	inputScreen = "────────\n\x1b[0m❯ \x1b[2mTry something\x1b[0m\n────────\n  status"
	projectKey  = "p3k9.l1.h7w2m4qk9x3c"
	oneReport   = "[sheepdog p3k9 #7] 1 report.\n> t2 returned: Two dead links.\nCommand: sheepdog project --run " + projectKey + " status"
)

var projectRun = projects.Run{ID: "l1", Role: projects.RoleLead, Kind: "claude", Key: projectKey, Pane: projectPane}

// ready is a lead that rested long enough, with nothing in the way.
func ready(h *harness) *harness {
	h.t.Helper()
	h.sup.SetProjects(&fakeEngine{roles: map[string]string{projectPane: projects.RoleLead}, pokes: make(chan string, 100)})
	h.addAgent(projectPane, "garden", "claude", herdr.StateIdle)
	h.srv.SetScreen(projectPane, inputScreen)
	h.clock.Advance(time.Minute)
	return h
}

func (h *harness) deliver(run projects.Run, text string, owner bool) error {
	return h.sup.ProjectHost().Deliver(context.Background(), run, text, owner)
}

// Each refusal of design 7.2: its own error, and not a letter typed.
func TestDeliverTypesNothingWhenItMayNot(t *testing.T) {
	wait := func(code string) error { return projects.ErrWait{Code: code} }
	fails := func(h *harness, method string) {
		h.srv.Handle(method, func(json.RawMessage) (any, error) { return nil, errors.New("down") })
	}
	hold := func(h *harness) {
		if _, err := h.sup.ProjectHost().Hold(context.Background(), projectPane, "and lint"); err != nil {
			h.t.Fatal(err)
		}
	}
	for _, c := range []struct {
		name string
		want error
		do   func(h *harness, r *projects.Run)
	}{
		{"no agent", projects.ErrGone, func(_ *harness, r *projects.Run) { r.Pane = "w9:p9" }},
		{"it left, and only herdr knows", projects.ErrGone, func(h *harness, _ *projects.Run) { h.srv.RemoveAgent(projectPane) }},
		{"another program", projects.ErrGone, func(_ *harness, r *projects.Run) { r.Kind = "codex" }},
		{"another one of the same program", projects.ErrGone, func(h *harness, r *projects.Run) { r.FirstSeen = h.clock.Now().Add(-time.Hour) }},
		{"another session", projects.ErrSession, func(h *harness, r *projects.Run) {
			r.Session = "one"
			_, _ = h.store.Update(projectPane, func(a *state.Agent) { a.SessionKind, a.SessionValue = herdr.SessionKindID, "two" })
		}},
		{"at work", wait(projects.WaitBusy), func(h *harness, _ *projects.Run) {
			h.transition(projectPane, herdr.StateIdle, herdr.StateWorking)
		}},
		{"at work, and only herdr knows", wait(projects.WaitBusy), func(h *harness, _ *projects.Run) { h.srv.SetStatus(projectPane, herdr.StateWorking) }},
		{"at rest too short", wait(projects.WaitBusy), func(h *harness, _ *projects.Run) {
			h.transition(projectPane, herdr.StateIdle, herdr.StateWorking)
			h.transition(projectPane, herdr.StateWorking, herdr.StateDone)
			h.clock.Advance(2 * time.Second)
		}},
		{"a question", wait(projects.WaitAsks), func(h *harness, _ *projects.Run) {
			h.block(projectPane, "claude-permission-prompt.screen.txt")
			h.clock.Advance(time.Minute)
		}},
		{"a question of an agent said to be at rest", wait(projects.WaitAsks), func(h *harness, _ *projects.Run) {
			h.srv.SetScreen(projectPane, fixture(h.t, "claude-permission-prompt.screen.txt"))
			h.transition(projectPane, herdr.StateIdle, herdr.StateWorking)
			h.transition(projectPane, herdr.StateWorking, herdr.StateDone)
			h.srv.SetScreen(projectPane, inputScreen)
			h.clock.Advance(time.Minute)
			if !h.sup.asks(projectPane) {
				h.t.Fatal("no question is open")
			}
		}},
		{"something unread", wait(projects.WaitAsks), func(h *harness, _ *projects.Run) {
			h.sup.recordUnread(context.Background(), projectPane, "")
		}},
		{"a menu", wait(projects.WaitMenu), func(h *harness, _ *projects.Run) {
			h.srv.SetScreen(projectPane, fixture(h.t, "claude-askuserquestion.screen.txt"))
		}},
		{"no input line", wait(projects.WaitMenu), func(h *harness, _ *projects.Run) { h.srv.SetScreen(projectPane, "Loading…") }},
		{"unsent words", wait(projects.WaitTyping), func(h *harness, _ *projects.Run) {
			h.srv.SetScreen(projectPane, "────────\n\x1b[0m❯ fix the\n────────\n  status")
		}},
		{"unsent words without any colour", wait(projects.WaitTyping), func(h *harness, _ *projects.Run) {
			h.srv.SetScreen(projectPane, fixture(h.t, "claude-typed-plain.screen.txt"))
		}},
		{"a held message", wait(projects.WaitOwnerFirst), func(h *harness, _ *projects.Run) { hold(h) }},
		{"herdr is down", wait(projects.WaitUnreachable), func(h *harness, _ *projects.Run) { h.srv.Close() }},
		{"no screen", wait(projects.WaitUnreachable), func(h *harness, _ *projects.Run) { fails(h, "pane.read") }},
		{"herdr is down and a message is held", wait(projects.WaitOwnerFirst), func(h *harness, _ *projects.Run) { hold(h); h.srv.Close() }},
	} {
		t.Run(c.name, func(t *testing.T) {
			h, run := ready(newHarness(t)), projectRun
			c.do(h, &run)
			if err := h.deliver(run, oneReport, false); err != c.want { //nolint:errorlint // they are returned as they are
				t.Errorf("Deliver = %v, want %v", err, c.want)
			}
			if got := h.promptRequests(); len(got) != 0 {
				t.Errorf("typed %q", got)
			}
		})
	}
}

// A wake is nobody's instruction: the orchestrator is not told that the user
// typed, and the row does not say so. Of the owner's words it hears just those,
// never the reports below them, whose last line has the run's key.
func TestDeliverSaysWhoSpeaks(t *testing.T) {
	m := braintest.NewModel()
	h := ready(newBrainHarness(t, m))
	lockFree := false
	base := h.sup.herdr
	h.sup.herdr = &ansiIntercept{interceptHerdr{Herdr: base, onPrompt: func(ctx context.Context, pane, text string) (herdr.AgentInfo, error) {
		select {
		case h.sup.paneSend(pane).ch <- struct{}{}:
			lockFree = true
		default:
		}
		return base.Prompt(ctx, pane, text)
	}}}
	if err := h.deliver(projectRun, oneReport, false); err != nil {
		t.Fatal(err)
	}
	if lockFree {
		t.Error("typed without the pane's lock")
	}
	if got := h.promptRequests(); len(got) != 1 || got[0] != [2]string{projectPane, oneReport} {
		t.Errorf("typed %q", got)
	}
	if row, _ := h.store.Get(projectPane); row.CurrentTask != "" || row.LastInteraction != nil {
		t.Errorf("the wake is on the row as the owner's: %q, %v", row.CurrentTask, row.LastInteraction)
	}
	// herdr still lists it at rest.
	if err := h.deliver(projectRun, oneReport, false); err != error(projects.ErrWait{Code: projects.WaitBusy}) { //nolint:errorlint // as above
		t.Errorf("a second one at once = %v", err)
	}
	if err := h.sup.HoldMessage(projectPane, "and lint"); err != nil {
		t.Fatal(err)
	}
	h.sup.sendDueHeld()
	h.sup.replies.Wait()
	if got := h.promptRequests(); len(got) != 1 {
		t.Errorf("a held message went right behind it: %q", got)
	}
	if _, err := h.sup.TakeHeld(projectPane, h.sup.HeldMessages()[projectPane].ID); err != nil {
		t.Fatal(err)
	}

	h.clock.Advance(time.Minute)
	if err := h.deliver(projectRun, "The old site stays up.\n\n"+oneReport, true); err != nil {
		t.Fatal(err)
	}
	if row, _ := h.store.Get(projectPane); row.CurrentTask != "The old site stays up." || !h.sup.runningShepherdTask(row) {
		t.Errorf("current task = %q", row.CurrentTask)
	}
	h.say("anything new?")
	told := lastCall(t, m)
	if strings.Count(told, "the user typed a prompt") != 1 || !strings.Contains(told, "The old site stays up.") || strings.Contains(told, "dead links") {
		t.Errorf("the orchestrator was told:\n%s", told)
	}
}

// ansiIntercept is an interceptHerdr that still reads colours.
type ansiIntercept struct{ interceptHerdr }

func (h *ansiIntercept) ReadANSI(ctx context.Context, pane string, src herdr.ReadSource, lines int) (herdr.ReadResult, error) {
	return h.Herdr.(ANSIReader).ReadANSI(ctx, pane, src, lines)
}

// Only a send that may have arrived is unsure: a refusal of herdr's is not.
func TestDeliverUnsure(t *testing.T) {
	for _, c := range []struct{ got, want error }{
		{herdr.ErrNoReply, projects.ErrUnsure},
		{herdr.ErrAgentBlocked, projects.ErrWait{Code: projects.WaitAsks}},
	} {
		h := ready(newHarness(t))
		h.sup.herdr = &ansiIntercept{interceptHerdr{Herdr: h.sup.herdr, onPrompt: func(context.Context, string, string) (herdr.AgentInfo, error) {
			return herdr.AgentInfo{}, c.got
		}}}
		if err := h.deliver(projectRun, oneReport, false); !errors.Is(err, c.want) {
			t.Errorf("%v: Deliver = %v, want %v", c.got, err, c.want)
		}
	}
}

// Stop all says "stopped" from this: never because a key was sent, and never
// for a turn that is about to begin.
func TestProjectInterrupt(t *testing.T) {
	for _, c := range []struct {
		name    string
		do      func(h *harness)
		stopsAt int32 // the Ctrl-C that stops it, 0 for none
		keys    int32
		want    bool
	}{
		{"it stops", func(h *harness) { h.transition(projectPane, herdr.StateIdle, herdr.StateWorking) }, 1, 1, true},
		{"it works on", func(h *harness) { h.transition(projectPane, herdr.StateIdle, herdr.StateWorking) }, 0, 2, false},
		{"at rest", func(*harness) {}, 0, 0, true},
		{"at a question that stays", func(h *harness) { h.block(projectPane, "claude-permission-prompt.screen.txt") }, 0, 1, false},
		{"a text was just sent", func(h *harness) {
			if err := h.deliver(projectRun, oneReport, false); err != nil {
				h.t.Fatal(err)
			}
		}, 0, 0, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := ready(newHarness(t))
			c.do(h)
			if c.stopsAt == 0 && c.keys == 2 {
				h.srv.SetScreen(projectPane, claudeWorkingScreen)
			}
			sent := ctrlCStopsAfter(h, projectPane, c.stopsAt)
			got, err := h.sup.ProjectHost().Interrupt(context.Background(), projectRun)
			if err != nil || got != c.want || sent.Load() != c.keys {
				t.Errorf("stopped = %v, %v with %d keys; want %v with %d", got, err, sent.Load(), c.want, c.keys)
			}
		})
	}
}

// What the phone and the voice hear of a project's agents (design 7.6). The
// worst fault here is a question that nobody hears of.
func TestProjectQuiet(t *testing.T) {
	quota := `{"type":"event_msg","payload":{"type":"error","message":"You've hit your usage limit. Try again in 2 hours.","codex_error_info":"usage_limit_exceeded"}}`
	lost := `{"type":"event_msg","payload":{"type":"error","message":"stream disconnected before completion"}}`
	fails := func(line string) func(t *testing.T, w *muteWorld) {
		return func(t *testing.T, w *muteWorld) {
			setSessionLines(t, w.harness, projectPane, "codex", `{"type":"event_msg","payload":{"type":"user_message","message":"Go."}}`, line)
			doneAuth(w.harness)
		}
	}
	finish := func(_ *testing.T, w *muteWorld) { doneAuth(w.harness) }
	owed := func(t *testing.T, w *muteWorld) {
		now := w.clock.Now()
		if _, err := w.store.Update(projectPane, func(a *state.Agent) { a.CurrentTask, a.LastInteraction = "keep the blog", &now }); err != nil {
			t.Fatal(err)
		}
		doneAuth(w.harness)
	}
	promised := func(t *testing.T, w *muteWorld) {
		if _, err := w.sup.createPromise(projectPane, brain.PromiseRequest{Text: "tell me when it's done", Event: "done"}); err != nil {
			t.Fatal(err)
		}
		doneAuth(w.harness)
	}
	exit := func(_ *testing.T, w *muteWorld) { w.exit(projectPane, herdr.StateWorking) }
	asks := func(_ *testing.T, w *muteWorld) { w.block(projectPane, "codex-approval-prompt.screen.txt") }
	asksAtEnd := func(t *testing.T, w *muteWorld) {
		w.srv.SetScreen(projectPane, fixture(t, "codex-update-menu.screen.txt"))
		w.transition(projectPane, herdr.StateWorking, herdr.StateDone)
	}
	const lead, thread, none = projects.RoleLead, projects.RoleThread, ""
	for _, c := range []struct {
		name, role string
		do         func(t *testing.T, w *muteWorld)
		kind       string // of the one push; "" for silence
	}{
		{"a finish", thread, finish, ""},
		{"a finish", lead, finish, ""},
		{"a finish", none, finish, push.KindDone},
		{"a question", thread, asks, push.KindApproval},
		{"a question", lead, asks, push.KindApproval},
		{"a question at the end of a turn", thread, asksAtEnd, push.KindApproval},
		{"a failure", thread, fails(lost), ""},
		{"a failure", lead, fails(lost), push.KindFailed},
		{"a usage limit", lead, fails(quota), ""},
		{"an exit at work", thread, exit, ""},
		{"an exit at work", lead, exit, push.KindFailed},
		{"the end of the owner's instruction", lead, owed, push.KindDone},
		{"a promise", thread, promised, push.KindDone},
	} {
		t.Run(c.name+" of a "+c.role, func(t *testing.T) {
			w := newMuteWorld(t, nil, Chatty)
			roles := map[string]string{projectPane: c.role}
			maps.DeleteFunc(roles, func(_, role string) bool { return role == "" })
			w.sup.SetProjects(&fakeEngine{roles: roles, pokes: make(chan string, 100)})
			w.aged(t, projectPane)
			before := len(w.pusher.all())
			c.do(t, w)
			w.clock.Advance(finishLongest)
			w.sup.sendDueFinishes()
			kinds := ""
			for _, n := range w.fn.all() {
				kinds += n.Kind
			}
			if kinds != c.kind {
				t.Errorf("pushed %q, want %q", kinds, c.kind)
			}
			if said := len(w.pusher.all()) > before; said != (c.kind != "") {
				t.Errorf("spoken = %v: %+v", said, w.pusher.all()[before:])
			}
		})
	}
}

// The engine learns of a move, and why a turn stopped, until the next begins.
func TestProjectAgentNow(t *testing.T) {
	w := newMuteWorld(t, nil, Chatty)
	e := &fakeEngine{pokes: make(chan string, 100)}
	w.sup.SetProjects(e)
	setSessionLines(t, w.harness, projectPane, "codex",
		`{"type":"event_msg","payload":{"type":"error","message":"You've hit your usage limit. Try again in 2 hours.","codex_error_info":"usage_limit_exceeded"}}`)
	doneAuth(w.harness)
	now, ok := w.sup.ProjectHost().Agent(projectPane)
	if !ok || now.Kind != "codex" || now.Stop == nil || now.Stop.Kind != workerlog.StopQuota || len(e.pokes) == 0 {
		t.Errorf("after the limit: %+v, %v, %d pokes", now, ok, len(e.pokes))
	}
	w.transition(projectPane, herdr.StateDone, herdr.StateWorking)
	w.block(projectPane, "codex-approval-prompt.screen.txt")
	now, _ = w.sup.ProjectHost().Agent(projectPane)
	if q := w.store.Questions(); now.Stop != nil || len(q) != 1 || now.Question != q[0].ID {
		t.Errorf("at the question: %+v, want %+v", now, q)
	}
}

// Each notice is told once, with the project in the push, and a muted space
// stays silent.
func TestProjectNotify(t *testing.T) {
	w := newMuteWorld(t, nil, Normal)
	before := len(w.pusher.all())
	n := projects.Notice{Project: "p3k9", Name: "Garden site", Pane: projectPane, Text: "Garden site asks: Keep the blog?", Event: 31, NeedsYou: true}
	host := w.sup.ProjectHost()
	host.Notify(context.Background(), n)
	host.Notify(context.Background(), n)
	w.mute(t)
	n.Event++
	host.Notify(context.Background(), n)
	got := w.fn.all()
	if len(got) != 1 || got[0].Kind != push.KindProject || got[0].ProjectID != "p3k9" || got[0].PaneID != projectPane || !got[0].NeedsYou || len(w.pusher.all()) != before+1 {
		t.Errorf("pushed %+v, said %+v", got, w.pusher.all()[before:])
	}
}

// seesStarts has the table learn of each agent as soon as herdr starts it.
func (w *spawnWorld) seesStarts(kind string) {
	w.log.on = func(typ string) {
		if typ == "supervisor.spawn" {
			starts := w.startParams()
			pane, _ := starts[len(starts)-1]["pane_id"].(string)
			w.sup.HandleTransition(context.Background(), herdr.Transition{PaneID: pane, To: herdr.StateIdle, At: w.clock.Now(), Agent: kind})
		}
	}
}

// A project's agent starts with exactly the arguments of the engine, where it
// says, and outside the cap for the user's own taps.
func TestProjectStart(t *testing.T) {
	const allow = "--allowedTools=Bash(/opt/sheepdog project:*)"
	w := newSpawnWorld(t)
	w.seesStarts("claude")
	w.srv.Handle("worktree.create", func(json.RawMessage) (any, error) {
		pane := herdr.PaneInfo{PaneID: "w30:p1", WorkspaceID: "w30", Cwd: "/trees/t2", Status: herdr.StateUnknown}
		w.srv.SetPane(pane)
		w.srv.SetScreen(pane.PaneID, "t2 ❯ ")
		return map[string]any{"type": "worktree_created", "root_pane": pane}, nil
	})
	if out, err := exec.Command("git", "init", "-q", w.bench).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	host := w.sup.ProjectHost()
	start := func(spec projects.StartSpec) projects.Started {
		t.Helper()
		spec.Project, spec.Kind, spec.Folder, spec.Args = "p3k9", "claude", w.bench, []string{allow}
		got, err := host.Start(context.Background(), spec)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	tabs := true
	w.srv.Handle("tab.create", func(p json.RawMessage) (any, error) {
		if !tabs {
			return nil, errors.New("no tabs here")
		}
		pane := herdr.PaneInfo{PaneID: "w20:p8", WorkspaceID: "w20", Cwd: w.bench, Status: herdr.StateUnknown}
		w.srv.SetPane(pane)
		w.srv.SetScreen(pane.PaneID, "bench ❯ ")
		return map[string]any{"type": "tab_created", "root_pane": pane}, nil
	})
	lead := start(projects.StartSpec{Run: "l1", Name: "Garden site"})
	beside := start(projects.StartSpec{Run: "t1", Name: strings.Repeat("花", 40), Beside: lead.Pane, Model: "haiku"})
	tree := start(projects.StartSpec{Run: "t2", Name: "Header", Beside: lead.Pane, Branch: "sheepdog/p3k9/t2"})
	if want := (projects.Started{Pane: "w20:p1", Cwd: w.bench}); lead != want || beside.Cwd != w.bench || tree != (projects.Started{Pane: "w30:p1", Cwd: "/trees/t2"}) {
		t.Errorf("started %+v, %+v, %+v", lead, beside, tree)
	}
	if got := w.params("workspace.create"); len(got) != 1 || got[0]["label"] != "Garden site" {
		t.Errorf("workspace.create = %v", got)
	}
	// Another split of the lead's terminal would leave no readable screen.
	if got := w.params("tab.create"); len(got) != 1 || got[0]["workspace_id"] != "w20" || got[0]["label"] != strings.Repeat("花", 40) || beside.Pane != "w20:p8" {
		t.Errorf("tab.create = %v, started in %s", got, beside.Pane)
	}
	if got := w.params("pane.split"); len(got) != 0 {
		t.Errorf("pane.split = %v", got)
	}
	if got := w.params("worktree.create"); len(got) != 1 || got[0]["branch"] != "sheepdog/p3k9/t2" || got[0]["cwd"] != w.bench {
		t.Errorf("worktree.create = %v", got)
	}
	var args []any
	for _, p := range w.startParams() {
		args = append(args, p["args"])
	}
	if want := []any{[]any{allow}, []any{"--model", "haiku", allow}, []any{allow}}; !reflect.DeepEqual(args, want) {
		t.Errorf("arguments %v, want %v", args, want)
	}
	if got := w.promptRequests(); len(got) != 0 {
		t.Errorf("a start typed %q", got)
	}
	// Three started, and the user's own three are all there still.
	for range spawnMax {
		if _, err := w.sup.UserNewAgent(context.Background(), NewAgentRequest{Kind: "claude", Dir: "app"}); err != nil {
			t.Fatal(err)
		}
	}
	start(projects.StartSpec{Run: "t3", Name: "Links"})
	tabs = false
	split := len(w.params("pane.split"))
	start(projects.StartSpec{Run: "t4", Name: "Forms", Beside: lead.Pane})
	if got := w.params("pane.split"); len(got) != split+1 || got[split]["target_pane_id"] != lead.Pane {
		t.Errorf("without tabs: pane.split = %v", got)
	}
}

// Ready opens nothing and says what is wrong by its code.
func TestProjectReady(t *testing.T) {
	w := newSpawnWorld(t)
	for _, c := range []struct {
		spec projects.StartSpec
		code string
	}{
		{projects.StartSpec{Kind: "claude", Folder: w.bench}, ""},
		{projects.StartSpec{Kind: "claude", Folder: "/"}, projects.CodeFolder},
		{projects.StartSpec{Kind: "agy", Folder: w.bench}, projects.CodeNotKind},
		{projects.StartSpec{Kind: "claude", Folder: w.bench, Branch: "sheepdog/p3k9/t2"}, projects.CodeNoWorktree},
		{projects.StartSpec{Kind: "claude", Folder: w.bench, Model: "x --dangerously"}, projects.CodeBadInput},
	} {
		folder, err := w.sup.ProjectHost().Ready(context.Background(), c.spec)
		var r *factory.Refusal
		if c.code == "" && (err != nil || folder != w.bench) || c.code != "" && (!errors.As(err, &r) || r.Code != c.code || strings.HasPrefix(r.Why, "not permitted")) {
			t.Errorf("%+v: %q, %v; want %q", c.spec, folder, err, c.code)
		}
	}
	if len(w.startParams())+len(w.params("workspace.create")) != 0 {
		t.Error("it opened something")
	}
}

// The lead comes back with its conversation and the same allow rule, and its
// chat can be read while it is gone.
func TestProjectReopen(t *testing.T) {
	w := newEndedWorld(t)
	w.seesStarts("claude")
	end := w.run("w5:p1", "claude", endedID(1))
	end()
	run := projects.Run{ID: "l1", Kind: "claude", Key: projectKey, Pane: "w5:p1", Session: endedID(1), Cwd: w.bench, Args: []string{"--allowedTools=x"}}
	if _, err := w.sup.ProjectHost().Chat(context.Background(), run, workerlog.ChatQuery{}); err != nil {
		t.Errorf("the chat of a lead that is gone: %v", err)
	}
	got, err := w.sup.ProjectHost().Reopen(context.Background(), run)
	if err != nil || got != (projects.Started{Pane: "w20:p1", Cwd: w.bench}) {
		t.Fatalf("Reopen = %+v, %v", got, err)
	}
	if p := w.startParams(); len(p) != 1 || !reflect.DeepEqual(p[0]["args"], []any{"--resume", endedID(1), "--allowedTools=x"}) {
		t.Errorf("agent.start = %v", p)
	}
}

// Guards against Stop all that a held message undoes: the agent is at rest, no
// key is needed, and the message would go a moment later.
func TestProjectInterruptKeepsTheHeldMessage(t *testing.T) {
	h := holding(t)
	h.sup.SetProjects(&fakeEngine{pokes: make(chan string, 100)})
	h.transition(heldPane, herdr.StateWorking, herdr.StateDone)
	host := h.sup.ProjectHost()
	now, _ := host.Agent(heldPane)
	h.clock.Advance(time.Minute)
	run := projects.Run{Kind: now.Kind, Pane: heldPane, FirstSeen: now.FirstSeen}
	if ok, err := host.Interrupt(context.Background(), run); !ok || err != nil {
		t.Fatalf("Interrupt = %v, %v", ok, err)
	}
	h.due(time.Minute)
	h.wantHeld("after the stop", 0, heldStopped)
	now, _ = host.Agent(heldPane)
	if !now.HeldStays || now.Held == "" {
		t.Errorf("the engine sees %+v", now)
	}
	var refused *factory.Refusal
	if _, err := host.Hold(context.Background(), heldPane, "More"); !errors.As(err, &refused) || refused.Code != projects.CodeMessageWaits || refused.Why != string(errHeldStays) {
		t.Errorf("Hold = %v", err)
	}
	id := now.Held
	if _, err := h.sup.SendHeld(context.Background(), heldPane, id); err != nil {
		t.Fatal(err)
	}
	if now, _ = host.Agent(heldPane); now.HeldSent != id || now.Held != "" {
		t.Errorf("after it went the engine sees %+v", now)
	}
}

// Guards against an engine that takes the owner's words for taken back while
// they are being typed, or between the two things that are kept of their end.
func TestProjectSeesTheHeldMessageGo(t *testing.T) {
	h := holding(t)
	h.sup.SetProjects(&fakeEngine{pokes: make(chan string, 100)})
	h.transition(heldPane, herdr.StateWorking, herdr.StateDone)
	host := h.sup.ProjectHost()
	was, _ := host.Agent(heldPane)
	var saw []projects.AgentNow
	h.log.on = func(typ string) {
		if typ == "agent.held" {
			now, _ := host.Agent(heldPane)
			saw = append(saw, now)
		}
	}
	if _, err := h.sup.SendHeld(context.Background(), heldPane, was.Held); err != nil {
		t.Fatal(err)
	}
	if len(saw) != 2 || was.HeldGoes || !saw[0].HeldGoes || saw[0].Held != was.Held || saw[1].HeldGoes || saw[1].Held != "" || saw[1].HeldSent != was.Held {
		t.Errorf("held %+v, then %+v", was, saw)
	}
}

// Guards against a key or a close for an agent that the user started in the
// terminal of a run that is gone.
func TestProjectLeavesAnotherAgentAlone(t *testing.T) {
	h := ready(newHarness(t))
	h.transition(projectPane, herdr.StateIdle, herdr.StateWorking)
	run := projectRun
	run.FirstSeen = h.clock.Now().Add(-time.Hour)
	sent := ctrlCStopsAfter(h, projectPane, 1)
	host := h.sup.ProjectHost()
	if ok, err := host.Interrupt(context.Background(), run); ok || !errors.Is(err, projects.ErrGone) || sent.Load() != 0 {
		t.Errorf("Interrupt = %v, %v with %d keys", ok, err, sent.Load())
	}
	if err := host.Close(context.Background(), run); err != nil || len(h.srv.RequestsFor("pane.close")) != 0 {
		t.Errorf("Close = %v, closed %v", err, h.srv.RequestsFor("pane.close"))
	}
}

// Guards against an agent that comes up after its start was given up: it would
// work for no run and count against no limit.
func TestProjectStartThatFailsLeavesNoTerminal(t *testing.T) {
	w := newSpawnWorld(t)
	w.srv.Handle("agent.start", func(json.RawMessage) (any, error) { return nil, errors.New("no such program") })
	spec := projects.StartSpec{Project: "p3k9", Run: "t1", Kind: "claude", Folder: w.bench, Name: "Links"}
	if _, err := w.sup.ProjectHost().Start(context.Background(), spec); err == nil {
		t.Fatal("it started")
	}
	if got := w.params("pane.close"); len(got) != 1 || got[0]["pane_id"] != "w20:p1" {
		t.Errorf("pane.close = %v", got)
	}
}
