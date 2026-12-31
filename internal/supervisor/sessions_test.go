package supervisor

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/attention"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

const (
	carriedA = "aaaaaaaa-1111-4111-8111-111111111111"
	carriedB = "bbbbbbbb-2222-4222-8222-222222222222"
)

// setFront makes process fg the foreground process of a terminal.
func setFront(h *harness, pane string, fg uint32, argv ...string) {
	h.srv.SetProcessInfo(herdr.ProcessInfo{PaneID: pane, ShellPID: 100, ForegroundProcessGroup: fg,
		ForegroundProcesses: []herdr.ProcessItem{{PID: fg, Name: filepath.Base(argv[0]), Argv: argv}}})
}

// remoteControl is a terminal t1 whose foreground process 200 has the
// sessions 201 and 202 below it, each with a record that says who it is.
func remoteControl(t *testing.T) (h *harness, proc *fakeProcFS, file func(pid int, sid, more string), look func() []AgentSession) {
	t.Helper()
	proc = newFakeProcFS(t)
	h = newHarness(t, proc.option())
	h.addAgent("t1", "shop", "claude", herdr.StateUnknown)
	setFront(h, "t1", 200, "claude", "remote-control")
	proc.setTree(200, 201, 202)
	file = func(pid int, sid, more string) {
		t.Helper()
		proc.write(t, filepath.Join("claude", "projects", "-work-shop", sid+".jsonl"), fmt.Sprintf(`{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"I am %s."}]}}`+"\n", sid))
		proc.write(t, filepath.Join("claude", "sessions", fmt.Sprintf("%d.json", pid)), fmt.Sprintf(`{"sessionId":%q,"cwd":"/work/shop","entrypoint":"sdk-cli","startedAt":%d000%s}`, sid, pid, more))
	}
	look = func() []AgentSession {
		h.sup.sessions.at = time.Now().Add(-sessionsFresh - time.Second) // the last look is old
		h.sup.LookForSessions(context.Background())
		return h.sup.Sessions()
	}
	return h, proc, file, look
}

func TestEachSessionHasItsOwnCardAndChat(t *testing.T) {
	h, _, file, look := remoteControl(t)
	file(201, carriedA, `,"name":"Fix the login","nameSource":"auto","status":"busy","statusUpdatedAt":5000`)
	file(202, carriedB, `,"name":"orch-0c","nameSource":"derived","status":"idle"`)
	list := look()
	var got []string
	for _, c := range list {
		got = append(got, strings.Join([]string{c.PaneID, c.Terminal, c.Spoken, string(c.State), c.StateSince.UTC().Format("05"), c.Cwd, c.WorkspaceLabel}, "|"))
	}
	want := []string{
		"t1." + carriedA + "|t1|Fix the login|working|05|/work/shop|shop",
		"t1." + carriedB + "|t1|shop bbbb|idle|22|/work/shop|shop", // since it started, second 202
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
	for i, sid := range []string{carriedA, carriedB} {
		page, err := h.sup.Chat(context.Background(), list[i].PaneID, workerlog.ChatQuery{})
		if err != nil || len(page.Items) != 1 || page.Items[0].Text != "I am "+sid+"." {
			t.Errorf("chat of %s = %+v, %v", sid, page, err)
		}
		if m, err := h.sup.LastMessage(context.Background(), list[i].PaneID); err != nil || m.Text != "I am "+sid+"." {
			t.Errorf("last message of %s = %+v, %v", sid, m, err)
		}
	}
	// The terminal has no conversation of its own to mix them up with.
	var re *ReasonError
	if _, err := h.sup.Chat(context.Background(), "t1", workerlog.ChatQuery{}); !errors.As(err, &re) || re.Reason != workerlog.ReasonCarrier {
		t.Errorf("chat of the terminal: %v", err)
	}
	// Nothing that acts on agents meets a session: the table does not have it.
	if rows := h.store.List(); len(rows) != 1 || rows[0].PaneID != "t1" {
		t.Errorf("the table has %+v", rows)
	}
	if names := h.sup.SpokenNames(); strings.Contains(strings.Join(names, ","), "login") {
		t.Errorf("the voice was told of %q", names)
	}
}

func TestSessionStates(t *testing.T) {
	_, _, file, look := remoteControl(t)
	for more, want := range map[string]herdr.State{
		`,"status":"busy"`: herdr.StateWorking, `,"status":"idle"`: herdr.StateIdle,
		`,"status":"waiting"`: herdr.StateUnknown, `,"status":7`: herdr.StateUnknown, ``: herdr.StateUnknown,
	} {
		file(201, carriedA, more)
		if list := look(); len(list) != 1 || list[0].State != want {
			t.Errorf("%s: %+v, want %s", more, list, want)
		}
	}
}

// "waiting" is a session that asks the user something where it was started. It
// keeps the state of no known word, and clients are told when it starts to wait.
func TestSessionThatWaitsNeedsTheUser(t *testing.T) {
	h, _, file, look := remoteControl(t)
	var told []any
	for _, status := range []string{"something-new", "waiting"} {
		file(201, carriedA, fmt.Sprintf(`,"status":%q`, status))
		look()
		evs := h.log.ofType("agent.attention")
		told = append(told, evs[len(evs)-1].Payload.(map[string]any)["group"])
	}
	if list := h.sup.Sessions(); len(list) != 1 || list[0].State != herdr.StateUnknown || list[0].Group() != attention.GroupNeedsYou {
		t.Errorf("%+v", list)
	}
	if want := []any{attention.GroupRunning, attention.GroupNeedsYou}; !reflect.DeepEqual(told, want) {
		t.Errorf("told %v, want %v", told, want)
	}
}

// With nobody listening the last look can be days old: whoever asks then gets a
// new one, and otherwise nobody waits.
func TestStaleSessionsAreLookedAtBeforeTheyAreListed(t *testing.T) {
	h, _, file, look := remoteControl(t)
	file(201, carriedA, `,"status":"busy"`)
	look()
	file(201, carriedA, `,"status":"idle"`)
	for _, c := range []struct {
		age  time.Duration
		want herdr.State
	}{{sessionsStale / 2, herdr.StateWorking}, {sessionsStale + time.Second, herdr.StateIdle}} {
		h.sup.sessions.mu.Lock()
		h.sup.sessions.at = time.Now().Add(-c.age)
		h.sup.sessions.mu.Unlock()
		if list := h.sup.Sessions(); len(list) != 1 || list[0].State != c.want {
			t.Errorf("a look %v old: %+v, want %s", c.age, list, c.want)
		}
		h.sup.LookForSessions(context.Background()) // wait for the look it may have begun
		h.sup.sessions.mu.Lock()
		// A copy: a look that is still under way reads the old one.
		h.sup.sessions.list = slices.Clone(h.sup.sessions.list)
		h.sup.sessions.list[0].State = herdr.StateWorking
		h.sup.sessions.mu.Unlock()
	}
}

// Two sessions that people gave one name can still be told apart.
func TestSessionsWithOneName(t *testing.T) {
	_, _, file, look := remoteControl(t)
	file(201, carriedA, `,"name":"Login"`)
	file(202, carriedB, `,"name":"Login"`)
	if list := look(); len(list) != 2 || list[0].Spoken != "Login aaaa" || list[1].Spoken != "Login bbbb" {
		t.Errorf("%+v", list)
	}
}

// A session that ends goes, with its chat; the terminal lives on. Clients are
// told of each change once.
func TestSessionEndsWhileItsTerminalLives(t *testing.T) {
	h, proc, file, look := remoteControl(t)
	told := func() (out []string) {
		for _, ev := range h.log.ofType("agent.attention") {
			out = append(out, ev.PaneID[len("t1."):len("t1.")+4]+" "+fmt.Sprint(ev.Payload.(map[string]any)["group"]))
		}
		return out
	}
	file(201, carriedA, `,"status":"busy"`)
	file(202, carriedB, `,"status":"busy"`)
	look()
	look()
	file(202, carriedB, `,"status":"idle"`)
	look()
	proc.setTree(200, 202)
	if list := look(); len(list) != 1 || list[0].PaneID != "t1."+carriedB {
		t.Fatalf("%+v", list)
	}
	var re *ReasonError
	if _, err := h.sup.Chat(context.Background(), "t1."+carriedA, workerlog.ChatQuery{}); !errors.As(err, &re) || re.Reason != reasonNoAgent {
		t.Errorf("chat of the ended one: %v", err)
	}
	if got, want := told(), []string{"aaaa working", "bbbb working", "bbbb done", "aaaa not_running"}; !reflect.DeepEqual(got, want) {
		t.Errorf("told %q, want %q", got, want)
	}
	// herdr does not answer: the cards stay.
	h.srv.Close()
	if list := look(); len(list) != 1 {
		t.Errorf("without an answer: %+v", list)
	}
}

// Another kind of agent, and a worker of the factory, keep their terminal.
func TestOtherTerminalsCarryNothing(t *testing.T) {
	h, _, file, look := remoteControl(t)
	file(201, carriedA, "")
	h.addAgent("t2", "docs", "codex", herdr.StateWorking)
	setFront(h, "t2", 200, "claude", "remote-control")
	if list := look(); len(list) != 1 || list[0].Terminal != "t1" {
		t.Errorf("%+v", list)
	}
	h.sup.HandleTransition(context.Background(), herdr.Transition{PaneID: "t1", To: herdr.StateWorking, Agent: "claude", Labels: map[string]string{"sheepdog.project": "p1"}})
	if list := look(); len(list) != 0 {
		t.Errorf("a factory terminal: %+v", list)
	}
}

// Only `claude remote-control` in front makes a carrier. Whatever else has a
// session below it, also one that says sdk-cli, keeps its chat and its keys.
func TestOnlyRemoteControlCarriesSessions(t *testing.T) {
	h, _, file, look := remoteControl(t)
	file(201, carriedA, "")
	for _, c := range []struct {
		argv []string
		want int
	}{
		{[]string{"claude", "remote-control"}, 1}, {[]string{"/usr/local/bin/claude", "rc", "--name", "x"}, 1},
		{[]string{"claude"}, 0}, {[]string{"claude", "--continue"}, 0}, {[]string{"claude", "fix", "remote-control"}, 0},
		{[]string{"npx", "claude"}, 0}, {[]string{"op", "run", "--", "claude", "remote-control"}, 0}, {[]string{"rsync-helper", "sync"}, 0},
	} {
		setFront(h, "t1", 200, c.argv...)
		if list := look(); len(list) != c.want {
			t.Errorf("%q carries %d, want %d", c.argv, len(list), c.want)
		}
		_, err := h.sup.Chat(context.Background(), "t1", workerlog.ChatQuery{})
		if ordinary := err == nil; ordinary != (c.want == 0) {
			t.Errorf("%q: the terminal's own chat: %v", c.argv, err)
		}
	}
}

// Its file is half written: the card stays as it was.
func TestSessionStaysWhileItsFileIsWritten(t *testing.T) {
	_, proc, file, look := remoteControl(t)
	file(201, carriedA, `,"status":"busy"`)
	file(202, carriedB, "")
	look()
	proc.write(t, filepath.Join("claude", "sessions", "201.json"), `{"sessionId":"aaa`)
	if list := look(); len(list) != 2 || list[0].PaneID != "t1."+carriedA || list[0].State != herdr.StateWorking {
		t.Errorf("%+v", list)
	}
}

func TestTwoProcessesWithOneSessionAreOneCard(t *testing.T) {
	_, _, file, look := remoteControl(t)
	file(201, carriedA, `,"status":"idle","statusUpdatedAt":5000`)
	file(202, carriedA, `,"status":"busy","statusUpdatedAt":6000`)
	if list := look(); len(list) != 1 || list[0].State != herdr.StateWorking {
		t.Errorf("%+v", list)
	}
}

// slowHerdr answers only when it is let, or when it has no more time.
type slowHerdr struct {
	Herdr
	asked, let chan struct{}
}

func (s slowHerdr) ProcessInfo(ctx context.Context, pane string) (herdr.ProcessInfo, error) {
	s.asked <- struct{}{}
	select {
	case <-s.let:
	case <-ctx.Done():
		return herdr.ProcessInfo{}, ctx.Err()
	}
	return s.Herdr.(ProcessInspector).ProcessInfo(ctx, pane)
}

// GET /api/state gets the last list while a look goes on.
func TestSessionsDoNotWaitForALook(t *testing.T) {
	h, _, file, look := remoteControl(t)
	file(201, carriedA, "")
	look()
	slow := slowHerdr{Herdr: h.sup.herdr, asked: make(chan struct{}, 9), let: make(chan struct{})}
	h.sup.herdr = slow
	file(202, carriedB, "")
	h.sup.sessions.at = time.Now().Add(-sessionsStale / 2) // old, not stale
	first := h.sup.Sessions()
	<-slow.asked // the look it began is under way
	if again := h.sup.Sessions(); len(first) != 1 || len(again) != 1 {
		t.Errorf("%+v, then %+v", first, again)
	}
	close(slow.let)
	h.sup.LookForSessions(context.Background()) // waits for the one under way
	if list := h.sup.Sessions(); len(list) != 2 {
		t.Errorf("after the look: %+v", list)
	}
}

// Two sessions in one folder that Claude Code gave no real name are told apart
// by what the user first said, which is read once. A real name wins.
func TestSessionsAreCalledByTheirFirstWords(t *testing.T) {
	_, proc, file, look := remoteControl(t)
	file(201, carriedA, `,"name":"orch-0c","nameSource":"derived"`)
	file(202, carriedB, `,"name":"orch-0d","nameSource":"derived"`)
	record := func(sid, words string) {
		proc.write(t, filepath.Join("claude", "projects", "-work-shop", sid+".jsonl"), fmt.Sprintf(`{"type":"user","message":{"role":"user","content":%q}}`+"\n", words))
	}
	names := func(want ...string) {
		t.Helper()
		var got []string
		for _, c := range look() {
			got = append(got, c.Spoken)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%q, want %q", got, want)
		}
	}
	names("shop aaaa", "shop bbbb")
	record(carriedA, "Fix the login.\nIt fails on Mondays.")
	names("Fix the login", "shop bbbb")
	record(carriedA, "Something else")
	record(carriedB, "Write the release notes for everything we shipped this month")
	names("Fix the login", "Write the release notes for everything…")
	file(202, carriedB, `,"name":"Release notes","nameSource":"auto"`)
	record(carriedB, "x")
	names("Fix the login", "Release notes")
}
