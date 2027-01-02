package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/brain/braintest"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/push"
	"github.com/kccarlos/herdr-sheepdog/internal/state"
	"github.com/kccarlos/herdr-sheepdog/internal/voice"
	"github.com/kccarlos/herdr-sheepdog/internal/voicecall"
)

// The calls of these tests are the real bridge, and the agent is fakeagy, a
// process of its own; herdr is the fake server, whose key goes to fakeagy.

const (
	agyPane = "w7:p1"
	agyIdle = "agy-1.6.4-idle.screen.txt"
	agyAsks = "agy-1.6.4-command-wide.screen.txt"
	agyMenu = "agy-1.6.4-model-menu.screen.txt"
)

var fakeagyBuilt atomic.Bool

var fakeagy = sync.OnceValues(func() (string, error) {
	fakeagyBuilt.Store(true)
	dir, err := os.MkdirTemp("", "fakeagy")
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "fakeagy")
	if out, err := exec.Command("go", "build", "-o", path, "../voicecall/fakeagy").CombinedOutput(); err != nil {
		return "", errors.New(string(out))
	}
	return path, nil
})

// phone is the hub of these tests.
type phone struct {
	mu    sync.Mutex
	shown []voicecall.Call
}

func (*phone) Hold(context.Context) {}
func (*phone) Release()             {}
func (*phone) Play([]byte)          {}
func (*phone) Clear()               {}
func (p *phone) Show(c voicecall.Call) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.shown = append(p.shown, c)
}

func (p *phone) last() voicecall.Call {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.shown[len(p.shown)-1]
}

func TestMain(m *testing.M) {
	linePause = 10 * time.Millisecond // here, for calls in parallel
	code := m.Run()
	if fakeagyBuilt.Load() {
		if path, err := fakeagy(); err == nil {
			_ = os.RemoveAll(filepath.Dir(path))
		}
	}
	os.Exit(code)
}

type callWorld struct {
	*harness
	calls *voicecall.Exchange
	phone *phone
	notes *fakeNotifier
}

// newCallWorld has one agy with a line, at rest, and a client that knows calls.
func newCallWorld(t *testing.T, mk func(*testing.T, ...func(*Config)) *harness) *callWorld {
	t.Helper()
	w := &callWorld{phone: &phone{}, notes: &fakeNotifier{}}
	w.harness = mk(t, func(c *Config) { c.Notifier = w.notes })
	w.calls = voicecall.New(voicecall.Options{Dir: w.dir, Log: w.log})
	if err := w.calls.Agree("d1", true); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(w.calls.Close)
	w.sup.SetCalls(w.calls)
	w.calls.SetPhone(w.phone)
	w.calls.Attached(true)
	w.agy(w.calls.Addr())
	return w
}

// agy starts fakeagy in agyPane with this address in its environment.
func (w *callWorld) agy(addr string) {
	w.t.Helper()
	path, err := fakeagy()
	if err != nil {
		w.t.Fatal(err)
	}
	cmd := exec.Command(path)
	cmd.Env = append(os.Environ(), voicecall.EnvMic+"="+addr)
	keys, err := cmd.StdinPipe()
	if err != nil {
		w.t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		w.t.Fatal(err)
	}
	w.t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	w.addAgent(agyPane, "blog", "agy", herdr.StateIdle)
	w.srv.SetScreen(agyPane, fixture(w.t, agyIdle))
	w.srv.SetProcessInfo(herdr.ProcessInfo{PaneID: agyPane, ShellPID: 1, ForegroundProcessGroup: uint32(cmd.Process.Pid),
		ForegroundProcesses: []herdr.ProcessItem{{PID: uint32(cmd.Process.Pid), Name: "agy"}}})
	w.srv.Handle("pane.send_keys", func(p json.RawMessage) (any, error) {
		if strings.Contains(string(p), `"f6"`) && strings.Contains(string(p), agyPane) {
			_, _ = io.WriteString(keys, "\x1b[17~")
		}
		return map[string]any{"type": "ok"}, nil
	})
}

func (w *callWorld) start() (voicecall.Call, error) {
	return w.calls.Start(w.t.Context(), agyPane, "d1", voicecall.ViaAgent)
}

func (w *callWorld) on() voicecall.Call {
	w.t.Helper()
	c, err := w.start()
	if err != nil {
		w.t.Fatal(err)
	}
	waitFor(w.t, func() bool { return w.phone.last().State == voicecall.StateOn }, "answer")
	return c
}

// over waits until the front desk is back.
func (w *callWorld) over() {
	w.t.Helper()
	waitFor(w.t, func() bool { return !w.calls.Mic(nil) }, "end")
}

// spoken are the pushes that the front desk would say aloud.
func (w *callWorld) spoken() (out []string) {
	for _, p := range w.pusher.all() {
		if p.Urgency != voice.UrgencySilent {
			out = append(out, p.Text)
		}
	}
	return out
}

func (w *callWorld) silent() string {
	var out []string
	for _, p := range w.pusher.all() {
		if p.Urgency == voice.UrgencySilent {
			out = append(out, p.Text)
		}
	}
	return strings.Join(out, "\n")
}

// Guards against two voices at once, a question of the called agent that is
// announced though its own voice asks it, news of others that is spoken or lost,
// and a front desk that does not know that there was a call.
func TestCallKeepsTheFrontDeskQuiet(t *testing.T) {
	m := braintest.NewModel()
	w := newCallWorld(t, func(t *testing.T, o ...func(*Config)) *harness { return newBrainHarness(t, m, o...) })
	w.addAgent("w5:p1", "auth", "claude", herdr.StateWorking)
	w.addAgent("w6:p1", "docs", "claude", herdr.StateWorking)
	c := w.on()
	if got := w.sendKeysRequests(); !slices.Equal(got, [][2]string{{agyPane, "f6"}}) {
		t.Fatalf("keys %v", got)
	}
	said, models := len(w.spoken()), len(m.Calls())

	w.block(agyPane, agyAsks)
	w.block("w5:p1", "claude-permission-prompt.screen.txt")
	w.transition("w6:p1", herdr.StateWorking, herdr.StateDone)
	if got := w.spoken()[said:]; len(got) != 0 {
		t.Errorf("said in the call: %q", got)
	}
	if got := len(m.Calls()) - models; got != 0 {
		t.Errorf("%d calls to a model", got)
	}
	if qs := w.store.Questions(); len(qs) != 2 {
		t.Errorf("%d questions have a card, want that of the called agent too", len(qs))
	}
	w.notes.mu.Lock()
	for _, n := range w.notes.ns {
		if n.PaneID == agyPane {
			t.Errorf("the phone is told of the called agent: %+v", n)
		}
	}
	if !slices.ContainsFunc(w.notes.ns, func(n push.Notification) bool { return n.PaneID == "w5:p1" && n.NeedsYou }) {
		t.Errorf("the phone is not told of the other one: %+v", w.notes.ns)
	}
	w.notes.mu.Unlock()

	w.sup.push(agyPane, "Antigravity is gone.", voice.UrgencyInterrupt)

	// agy heard the answer, and goes on.
	w.srv.SetScreen(agyPane, fixture(t, agyIdle))
	w.transition(agyPane, herdr.StateBlocked, herdr.StateWorking)
	question, _ := w.pending()
	w.calls.End(c.ID)
	w.over()
	if got := w.spoken()[said:]; !slices.Equal(got, []string{question.SpokenSummary}) {
		t.Errorf("said after the button: %q", got)
	}
	silent := w.silent()
	for _, want := range []string{"The user talked with the Antigravity agent by its own voice from ", "You did not hear it. It is working now.", notSaid + "docs finished."} {
		if !strings.Contains(silent, want) {
			t.Errorf("the front desk is not told %q:\n%s", want, silent)
		}
	}
	if strings.Contains(silent, notSaid+"Antigravity is") {
		t.Errorf("the front desk is told what the called agent did:\n%s", silent)
	}
	answered := 0
	for _, l := range w.log.ofType(voicecall.LogType) {
		if b, _ := json.Marshal(l.Payload); strings.Contains(string(b), `"answered":"in_call"`) {
			answered++
		}
	}
	if answered != 1 {
		t.Errorf("%d questions logged as answered in the call", answered)
	}
}

// Guards against an answer nobody gave: words from before the call, or that the
// voice hands on late, must not answer a question in it or after it.
func TestWordsBeforeACallAnswerNothing(t *testing.T) {
	w := newCallWorld(t, newHarness)
	w.addAgent("w5:p1", "auth", "claude", herdr.StateWorking)
	w.block("w5:p1", "claude-permission-prompt.screen.txt")
	w.hear("yes")
	c := w.on()
	w.hear("yes please") // trails in
	w.relay("yes")
	p, _ := w.pending()
	w.sup.mu.Lock()
	_, why := w.sup.railInputLocked(p, p.Options[0].Keys) // of a turn that began before
	w.sup.mu.Unlock()
	if why == "" {
		t.Error("the rail takes the words from before the call")
	}
	w.calls.End(c.ID)
	w.over()
	w.relay("yes")
	if got := w.sendKeysRequests(); len(got) != 1 {
		t.Errorf("keys %v, want only the one that calls", got)
	}
	if p, ok := w.pending(); !ok || p.PaneID != "w5:p1" {
		t.Errorf("the question is gone: %+v %v", p, ok)
	}
}

// Guards against a yes to a question nobody heard: one that came during a call,
// of the called agent or of another. Words answer it only after it was told; a tap
// is on its card, and always does.
func TestQuestionOfACallIsToldBeforeWordsAnswerIt(t *testing.T) {
	keys := func(w *callWorld) int { return len(w.sendKeysRequests()) - 1 } // without the one that calls
	tell := func(w *callWorld) {                                            // the front desk says its last line
		all := w.pusher.all()
		id, _ := w.pusher.tagsOf(len(all) - 1)[tagPendingID].(string)
		w.sup.OnVoiceEvent(voice.EventPush{Text: all[len(all)-1].Text, Urgency: voice.UrgencyIdle, PendingID: id})
	}
	// Each call waits to tell which connection is the microphone: side by side.
	for name, pane := range map[string]string{"another agent": "w5:p1", "the called agent": agyPane} {
		call := func(t *testing.T) *callWorld {
			w := newCallWorld(t, newHarness)
			w.addAgent("w5:p1", "auth", "claude", herdr.StateWorking)
			c := w.on()
			if pane == agyPane {
				w.block(pane, agyAsks)
			} else {
				w.block(pane, "claude-permission-prompt.screen.txt")
			}
			w.calls.End(c.ID)
			w.over()
			return w
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := call(t)
			res := w.say("yes")
			if keys(w) != 0 || !strings.Contains(res.Spoken, "while you were on a call") {
				t.Errorf("not told: %d keys, %q", keys(w), res.Spoken)
			}
			w.say("yes") // that answer has told it
			if keys(w) != 1 {
				t.Errorf("told by the answer: %d keys", keys(w))
			}
		})
		t.Run(name+", said after the call", func(t *testing.T) {
			t.Parallel()
			w := call(t)
			if p, _ := w.pending(); !strings.Contains(w.spoken()[len(w.spoken())-1], strings.TrimRight(p.SpokenSummary, ".?")) {
				t.Errorf("said %q", w.spoken())
			}
			tell(w)
			w.say("yes")
			if keys(w) != 1 {
				t.Errorf("%d keys", keys(w))
			}
		})
		t.Run(name+", a tap", func(t *testing.T) {
			t.Parallel()
			w := call(t)
			p, _ := w.pending()
			if _, err := w.sup.AnswerTap(t.Context(), p.ID, 1); err != nil || keys(w) != 1 {
				t.Errorf("%v, %d keys", err, keys(w))
			}
		})
	}
	t.Run("asked before the call, and not said yet", func(t *testing.T) {
		t.Parallel()
		w := newCallWorld(t, newHarness)
		w.addAgent("w5:p1", "auth", "claude", herdr.StateWorking)
		w.block("w5:p1", "claude-permission-prompt.screen.txt")
		w.calls.End(w.on().ID)
		w.over()
		w.say("yes")
		if keys(w) != 0 {
			t.Errorf("%d keys", keys(w))
		}
	})
	t.Run("several", func(t *testing.T) {
		t.Parallel()
		w := newCallWorld(t, newHarness)
		w.addAgent("w5:p1", "auth", "claude", herdr.StateWorking)
		c := w.on()
		w.block("w5:p1", "claude-permission-prompt.screen.txt")
		w.block(agyPane, agyAsks)
		w.calls.End(c.ID)
		w.over()
		if got := w.spoken(); got[len(got)-1] != "Two agents are waiting for you." {
			t.Errorf("said %q", got)
		}
		tell(w)
		w.say("yes")
		if keys(w) != 0 {
			t.Errorf("%d keys for a question that only was counted", keys(w))
		}
	})
}

// Guards against a question of the factory that came during a call and is never
// said: it was taken for said, and the phone alone had it.
func TestFactoryQuestionIsReadOutAfterTheCall(t *testing.T) {
	w := newCallWorld(t, newHarness)
	c := w.on()
	w.sup.cfg.Factory = newFakeFactory()
	w.sup.factoryMu.Lock()
	w.sup.factoryAsks = []state.PendingAction{{ID: factoryAskPrefix + "a1", PaneID: factoryPanePrefix + "p1", Kind: state.PendingAnswerPrompt, Question: "Tag it?",
		Options: []state.Option{{Label: "Tag"}, {Label: "Wait"}}, CreatedAt: w.clock.Now(), Factory: &state.FactoryAsk{Project: "p1", ProjectName: "notes"}}}
	w.sup.factoryMu.Unlock()
	w.sup.SetVoiceConnected(true)
	if got := w.spoken(); len(got) != 0 {
		t.Errorf("said in the call: %q", got)
	}
	w.calls.End(c.ID)
	w.over()
	if got := w.spoken(); !slices.Equal(got, []string{"notes: Tag it? Options: 1, Tag; 2, Wait."}) {
		t.Errorf("said after it: %q", got)
	}
}

// Guards against a key that lands where it must not: in another program, in a
// question, a menu or a half-written line, or in an agy that would open the
// microphone of this computer.
func TestNoKeyWhereItMustNotGo(t *testing.T) {
	refusal := func(reason string) func(error) bool {
		return func(err error) bool {
			var r *voicecall.Refusal
			return errors.As(err, &r) && r.Reason == reason && r.Text != ""
		}
	}
	gone := func(err error) bool { return errors.Is(err, ErrNoSuchAgent) }
	for name, c := range map[string]struct {
		do   func(w *callWorld)
		want func(error) bool
	}{
		"another program": {func(w *callWorld) { _, _ = w.store.Update(agyPane, func(a *state.Agent) { a.Kind = "claude" }) }, refusal(voicecall.RefuseNotSupported)},
		"a factory's": {func(w *callWorld) {
			_, _ = w.store.Update(agyPane, func(a *state.Agent) { a.Labels = map[string]string{"sheepdog.project": "p1"} })
		}, refusal(voicecall.RefuseNotSupported)},
		"it left, and only herdr knows": {func(w *callWorld) { w.srv.RemoveAgent(agyPane) }, gone},
		"another one, and only herdr knows": {func(w *callWorld) {
			w.srv.SetAgent(herdr.AgentInfo{PaneID: agyPane, Agent: "claude", Status: herdr.StateIdle})
		}, gone},
		"no line":          {func(w *callWorld) { w.agy("") }, refusal(voicecall.RefuseNoLine)},
		"an old port":      {func(w *callWorld) { w.agy("127.0.0.1:1") }, refusal(voicecall.RefuseNoLine)},
		"no process":       {func(w *callWorld) { w.srv.SetProcessInfo(herdr.ProcessInfo{PaneID: agyPane}) }, refusal(voicecall.RefuseNoLine)},
		"a question":       {func(w *callWorld) { w.block(agyPane, agyAsks) }, refusal(voicecall.RefuseQuestionOpen)},
		"one not yet seen": {func(w *callWorld) { w.srv.SetScreen(agyPane, fixture(w.t, agyAsks)) }, refusal(voicecall.RefuseQuestionOpen)},
		"a menu":           {func(w *callWorld) { w.srv.SetScreen(agyPane, fixture(w.t, agyMenu)) }, refusal(voicecall.RefuseQuestionOpen)},
		"a strange screen": {func(w *callWorld) { w.srv.SetScreen(agyPane, "Loading…") }, refusal(voicecall.RefuseNotReady)},
		"unsent words": {func(w *callWorld) {
			w.srv.SetScreen(agyPane, strings.Replace(fixture(w.t, agyIdle), "\n>\n", "\n> fix the\n", 1))
		}, refusal(voicecall.RefuseTyping)},
		"no screen": {func(w *callWorld) {
			w.srv.Handle("pane.read", func(json.RawMessage) (any, error) { return nil, errors.New("down") })
		}, refusal(voicecall.RefuseNotReady)},
		"herdr is down": {func(w *callWorld) { w.srv.Close() }, func(err error) bool { return err != nil }},
	} {
		t.Run(name, func(t *testing.T) {
			w := newCallWorld(t, newHarness)
			c.do(w)
			if _, err := w.start(); !c.want(err) {
				t.Errorf("Start = %v", err)
			}
			if w.calls.Mic(nil) {
				t.Error("the front desk is on hold")
			}

			// The same between the checks and the key.
			w = newCallWorld(t, newHarness)
			host := callHost{w.sup}
			if _, err := host.Check(t.Context(), agyPane); err != nil {
				t.Fatal(err)
			}
			c.do(w)
			if err := host.Ring(t.Context(), agyPane); err == nil {
				t.Error("Ring has no error")
			}
			if got := w.sendKeysRequests(); len(got) != 0 {
				t.Errorf("keys %v", got)
			}
		})
	}
	t.Run("another agy took its place", func(t *testing.T) {
		w := newCallWorld(t, newHarness)
		host := callHost{w.sup}
		if _, err := host.Check(t.Context(), agyPane); err != nil {
			t.Fatal(err)
		}
		_, _ = w.store.Update(agyPane, func(a *state.Agent) { a.FirstSeen = a.FirstSeen.Add(time.Hour) })
		if err := host.Ring(t.Context(), agyPane); !gone(err) || len(w.sendKeysRequests()) != 0 {
			t.Errorf("Ring = %v, keys %v", err, w.sendKeysRequests())
		}
		if got := host.PIDs(agyPane); got != nil {
			t.Errorf("its processes %v may connect", got)
		}
	})
	t.Run("another agy came during the checks", func(t *testing.T) {
		w := newCallWorld(t, newHarness)
		host := callHost{w.sup}
		if _, err := host.Check(t.Context(), agyPane); err != nil {
			t.Fatal(err)
		}
		w.sup.herdr = readHerdr{Client: w.client, colours: true, gap: func() {
			_, _ = w.store.Update(agyPane, func(a *state.Agent) { a.FirstSeen = a.FirstSeen.Add(time.Hour) })
		}}
		if err := host.Ring(t.Context(), agyPane); !gone(err) || len(w.sendKeysRequests()) != 0 {
			t.Errorf("Ring = %v, keys %v", err, w.sendKeysRequests())
		}
	})
	t.Run("at work", func(t *testing.T) {
		w := newCallWorld(t, newHarness)
		w.transition(agyPane, herdr.StateIdle, herdr.StateWorking)
		w.calls.End(w.on().ID)
	})
}

// Guards against an end that leaves the person without a word, and one that
// shows them what a command printed.
func TestEndOfACall(t *testing.T) {
	idle := fixture(t, agyIdle)
	box := strings.LastIndex(idle[:strings.LastIndex(idle, "\n>\n")], "\n") // the rule over the input box
	with := func(rows string) string { return idle[:box] + "\n" + rows + idle[box:] }
	before := with("  ⎿  Voice stopped: you are over your limit.")
	for name, c := range map[string]struct {
		screen string
		text   string
		said   string
	}{
		"goodbye":                 {with("  ⎿  Stopped voice chat"), "The Antigravity agent hung up.", "The Antigravity agent hung up."},
		"nothing new":             {idle, "The Antigravity agent hung up.", "The Antigravity agent hung up."},
		"the plan, over two rows": {with("  ⎿  You have reached the limit\n     of your plan."), "The call ended. Antigravity says: You have reached the limit of your plan.", "The call ended."},
		"a reason of last time":   {before, "The Antigravity agent hung up.", "The Antigravity agent hung up."},
		"a command's output":      {with("  ⎿  password=hunter2"), "The Antigravity agent hung up.", "The Antigravity agent hung up."},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel() // each call waits to tell which connection is the microphone
			w := newCallWorld(t, newHarness)
			w.srv.SetScreen(agyPane, before)
			w.on()
			queue := &drained{fakePusher: w.pusher, queued: []voice.QueuedPush{{Text: "auth finished.", Urgency: voice.UrgencyIdle}, {Text: "a fact", Urgency: voice.UrgencySilent}}}
			w.sup.pusher = queue
			w.srv.SetScreen(agyPane, c.screen)
			if err := exec.Command("kill", pidOf(w)).Run(); err != nil {
				t.Fatal(err)
			}
			w.over()
			if got := w.phone.last().Text; got != c.text {
				t.Errorf("shown %q", got)
			}
			if got := w.spoken(); !slices.Equal(got, []string{c.said}) {
				t.Errorf("said %q", got)
			}
			if got := w.silent(); !strings.Contains(got, notSaid+"auth finished.\na fact\n") {
				t.Errorf("of the queue the front desk has\n%s", got)
			}
			for _, l := range w.log.ofType(voicecall.LogType) {
				if b, _ := json.Marshal(l); strings.Contains(string(b), "plan") || strings.Contains(string(b), "hunter2") {
					t.Errorf("words in the log: %s", b)
				}
			}
		})
	}
}

// drained is a voice session with a queue.
type drained struct {
	*fakePusher
	queued []voice.QueuedPush
}

func (d *drained) DrainPushes() []voice.QueuedPush {
	q := d.queued
	d.queued = nil
	return q
}

func pidOf(w *callWorld) string {
	info, err := w.client.ProcessInfo(context.Background(), agyPane)
	if err != nil {
		w.t.Fatal(err)
	}
	b, _ := json.Marshal(info.ForegroundProcesses[0].PID)
	return string(b)
}

// Guards against a message of the user's that is typed into the agent while they
// talk with it.
func TestHeldMessageWaitsForTheCall(t *testing.T) {
	w := newCallWorld(t, newHarness)
	if err := w.sup.HoldMessage(agyPane, "and the tests"); err != nil {
		t.Fatal(err)
	}
	w.clock.Advance(time.Minute)
	c := w.on()
	w.sup.sendDueHeld() // claims a message before it returns, and types it later
	if held := w.store.HeldMessages()[agyPane]; held.ID == "" || held.Sending {
		t.Errorf("sent in the call: %+v", held)
	}
	w.calls.End(c.ID)
	w.over()
	w.sup.sendDueHeld()
	waitFor(t, func() bool { return len(w.promptRequests()) == 1 }, "message after the call")
}

// Guards against a button that says yes where the call is then refused, and one
// that nobody can find before the agreement.
func TestCallOffer(t *testing.T) {
	w := newCallWorld(t, newHarness)
	offer := func() voicecall.Offer {
		row, _ := w.store.Get(agyPane)
		if o := w.sup.CallOffer(t.Context(), row); o != nil {
			return *o
		}
		return voicecall.Offer{}
	}
	yes := voicecall.Offer{Can: true, Voice: voicecall.VoiceOwn}
	no := voicecall.Cannot(voicecall.RefuseNoLine)
	if got := offer(); got != yes {
		t.Errorf("with a line: %+v", got)
	}
	w.srv.SetProcessInfo(herdr.ProcessInfo{PaneID: agyPane})
	if got := offer(); got != yes {
		t.Errorf("read again at once: %+v", got)
	}
	w.block(agyPane, agyAsks)
	if got := offer(); got != voicecall.Cannot(voicecall.RefuseQuestionOpen) {
		t.Errorf("at a question: %+v", got)
	}
	w.srv.SetScreen(agyPane, fixture(t, agyIdle))
	w.transition(agyPane, herdr.StateBlocked, herdr.StateWorking)
	w.clock.Advance(2 * offerKeep)
	if got := offer(); got != no {
		t.Errorf("without one: %+v", got)
	}
	w.agy(w.calls.Addr()) // the look failed, and the next one does not
	w.clock.Advance(offerRetry)
	if got := offer(); got != yes {
		t.Errorf("a while after a no: %+v", got)
	}
	if err := w.calls.Agree("d1", false); err != nil {
		t.Fatal(err)
	}
	if got := offer(); got != yes {
		t.Errorf("before the agreement: %+v", got)
	}
	_, _ = w.store.Update(agyPane, func(a *state.Agent) { a.Kind = "claude" })
	if got := offer(); got != (voicecall.Offer{}) {
		t.Errorf("another program: %+v", got)
	}
}

// Guards against an agy without a line, also in a new worktree, and against the
// address in the environment of every other program.
func TestOnlyAgyGetsTheAddress(t *testing.T) {
	w := newSpawnWorld(t)
	w.srv.Handle("worktree.create", func(json.RawMessage) (any, error) {
		pane := herdr.PaneInfo{PaneID: "w30:p1", WorkspaceID: "w30", Cwd: w.bench}
		w.srv.SetPane(pane)
		return map[string]any{"type": "worktree_created", "root_pane": pane}, nil
	})
	calls := voicecall.New(voicecall.Options{Dir: w.dir})
	t.Cleanup(calls.Close)
	w.sup.SetCalls(calls)
	git := exec.Command("sh", "-c", "git init -q . && git -c user.name=a -c user.email=a@example.com commit -q --allow-empty -m a")
	git.Dir = w.bench
	if out, err := git.CombinedOutput(); err != nil {
		t.Fatalf("%s %v", out, err)
	}
	last := func(method string) map[string]any {
		all := w.params(method)
		env, _ := all[len(all)-1]["env"].(map[string]any)
		if env["DISABLE_AUTO_UPDATE"] != "true" {
			t.Errorf("%s: env %v", method, env)
		}
		return env
	}
	start := func(kind, branch string) {
		t.Helper()
		w.clock.Advance(spawnWindow)
		if _, err := w.sup.UserNewAgent(t.Context(), NewAgentRequest{Kind: kind, Dir: "bench", NewSpace: true, Worktree: branch}); err != nil {
			t.Fatal(err)
		}
	}
	start("agy", "")
	if got := last("workspace.create"); got[voicecall.EnvMic] != nil {
		t.Errorf("before the agreement: %v", got)
	}
	if err := calls.Agree("d1", true); err != nil {
		t.Fatal(err)
	}
	start("claude", "")
	if got := last("workspace.create"); got[voicecall.EnvMic] != nil {
		t.Errorf("Claude Code: %v", got)
	}
	start("agy", "")
	if got := last("workspace.create"); got[voicecall.EnvMic] != calls.Addr() {
		t.Errorf("agy: %v, want %s", got, calls.Addr())
	}
	start("agy", "fix-login")
	split, closed := w.params("pane.split"), w.params("pane.close")
	if len(split) != 1 || split[0]["target_pane_id"] != "w30:p1" || last("pane.split")[voicecall.EnvMic] != calls.Addr() {
		t.Errorf("worktree: split %v", split)
	}
	if len(closed) != 1 || closed[0]["pane_id"] != "w30:p1" {
		t.Errorf("worktree: closed %v", closed)
	}
	if started := w.startParams(); started[len(started)-1]["pane_id"] == "w30:p1" {
		t.Error("it starts in the pane without the variable")
	}
}
