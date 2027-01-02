package projects

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/cli"
	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/herdr"
	"github.com/kccarlos/herdr-sheepdog/internal/workerlog"
)

const voiceHeard = "the old sight stays up"

type typed struct {
	pane, run, text string
	owner           bool
}

// fakeHost is a computer with agents that do what the test says.
type fakeHost struct {
	mu      sync.Mutex
	now     time.Time
	panes   int
	agents  map[string]*AgentNow
	typed   []typed
	holds   []string
	closed  []string
	wrong   []string // what reached an agent that is not the run's
	heldN   int
	notices []Notice
	starts  []StartSpec
	reopens []Run
	places  int
	windows []cli.UsageWindow

	newSession  bool // a thread that is opened again begins another session
	late        int  // looks until a held message that was typed is noted
	onReady     func()
	onStart     func(StartSpec) error
	onReopen    func(Run) error
	onPlace     func(Run) error
	onDeliver   func(Run, string) error // nil: it goes
	onInterrupt func(pane string) bool  // nil: every turn ends
	chats       map[string][]workerlog.ChatItem
	revs        map[string]string
}

func (h *fakeHost) clock() time.Time { h.mu.Lock(); defer h.mu.Unlock(); return h.now }

func (h *fakeHost) Ready(_ context.Context, s StartSpec) (string, error) {
	if h.onReady != nil {
		h.onReady()
	}
	return s.Folder, nil
}

func (h *fakeHost) Start(_ context.Context, s StartSpec) (Started, error) {
	if h.onStart != nil {
		if err := h.onStart(s); err != nil {
			return Started{}, err
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.panes++
	pane := fmt.Sprintf("w1:p%d", h.panes)
	h.starts = append(h.starts, s)
	h.agents[pane] = &AgentNow{Kind: s.Kind, State: herdr.StateIdle, Since: h.now, Session: "s-" + pane, FirstSeen: h.now.Add(time.Duration(h.panes))}
	return Started{Pane: pane, Cwd: s.Folder}, nil
}

func (h *fakeHost) Agent(pane string) (AgentNow, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if a := h.agents[pane]; a != nil {
		now := *a
		if a.HeldGoes {
			if h.late--; h.late == 0 {
				a.HeldSent, a.Held, a.HeldGoes = a.Held, "", false
			}
		}
		return now, true
	}
	return AgentNow{}, false
}

func (h *fakeHost) Deliver(_ context.Context, r Run, text string, owner bool) error {
	var err error
	if h.onDeliver != nil {
		err = h.onDeliver(r, text)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if err == nil || errors.Is(err, ErrUnsure) {
		h.typed = append(h.typed, typed{r.Pane, r.ID, text, owner})
	}
	h.ownLocked("Deliver", r)
	if a := h.agents[r.Pane]; err == nil && a != nil {
		a.State, a.Since = herdr.StateWorking, h.now
	}
	return err
}

func (h *fakeHost) ownLocked(what string, r Run) {
	if a := h.agents[r.Pane]; a != nil && !a.FirstSeen.Equal(r.FirstSeen) {
		h.wrong = append(h.wrong, what+" "+r.ID)
	}
}

// Interrupt presses no key at an agent that rests, as the supervisor's.
func (h *fakeHost) Interrupt(_ context.Context, r Run) (bool, error) {
	h.mu.Lock()
	h.ownLocked("Interrupt", r)
	a := h.agents[r.Pane]
	if a != nil && a.Held != "" {
		a.HeldStays = true
	}
	rests := a != nil && a.State == herdr.StateIdle && a.Question == ""
	h.mu.Unlock()
	ok := rests || h.onInterrupt == nil || h.onInterrupt(r.Pane)
	if ok && !rests {
		h.set(r.Pane, func(a *AgentNow) { a.State, a.Since = herdr.StateIdle, h.now })
	}
	return ok, nil
}

func (h *fakeHost) Close(_ context.Context, r Run) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.ownLocked("Close", r)
	h.closed = append(h.closed, r.Pane)
	delete(h.agents, r.Pane)
	return nil
}

func (h *fakeHost) Reopen(_ context.Context, r Run) (Started, error) {
	h.mu.Lock()
	h.reopens = append(h.reopens, r)
	h.mu.Unlock()
	if h.onReopen != nil {
		if err := h.onReopen(r); err != nil {
			return Started{}, err
		}
	}
	got, err := h.Start(context.Background(), StartSpec{Kind: r.Kind, Folder: r.Cwd})
	if r.Role == RoleThread && !h.newSession { // the program goes on in the same conversation
		h.set(got.Pane, func(a *AgentNow) { a.Session = r.Session })
	}
	got.Cwd += "/." // the same folder in other words
	return got, err
}

func (h *fakeHost) Place(_ context.Context, r Run) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.places++
	if h.onPlace == nil {
		return nil
	}
	return h.onPlace(r)
}

func (h *fakeHost) Hold(_ context.Context, pane, text string) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	a := h.agents[pane]
	if a.HeldStays {
		return "", refuse(CodeMessageWaits, "Another message waits that no longer goes by itself. Send, edit or delete it first.", "")
	}
	h.heldN++
	h.holds = append(h.holds, text)
	a.Held = fmt.Sprintf("held-%d", h.heldN)
	return a.Held, nil
}

// heldGoes sends the held message of a pane, and heldBack is the owner who
// takes it back.
func (h *fakeHost) heldGoes(pane string) {
	h.set(pane, func(a *AgentNow) {
		a.HeldSent, a.Held, a.HeldStays, a.State, a.Since = a.Held, "", false, herdr.StateWorking, h.now
	})
}

// heldGoesLate types the held message of a pane, and tells of it only after so
// many looks: herdr's answer takes its time.
func (h *fakeHost) heldGoesLate(pane string, looks int) {
	h.set(pane, func(a *AgentNow) {
		h.late, a.HeldGoes, a.State, a.Since = looks, true, herdr.StateWorking, h.now
	})
}

func (h *fakeHost) heldBack(pane string) {
	h.set(pane, func(a *AgentNow) { a.Held, a.HeldStays = "", false })
}

// Chat has pages of four items.
func (h *fakeHost) Chat(_ context.Context, r Run, q workerlog.ChatQuery) (workerlog.ChatPage, error) {
	id := r.ID
	if h.chats[r.Session] != nil { // the record of one session of it
		id = r.Session
	}
	all, rev := h.chats[id], h.revs[id]
	switch {
	case all == nil:
		return workerlog.ChatPage{}, errors.New("no record")
	case q.From != nil && q.Rev == rev:
		return workerlog.ChatPage{Rev: rev, Items: []workerlog.ChatItem{}, Unchanged: true}, nil
	}
	end := len(all)
	if q.Before != nil && q.Rev == rev {
		for end > 0 && all[end-1].Line >= *q.Before {
			end--
		}
	}
	from := max(0, end-4)
	return workerlog.ChatPage{Rev: rev, Items: all[from:end], More: from > 0, Reset: q.Rev != "" && q.Rev != rev}, nil
}

func (h *fakeHost) Picture(_ context.Context, r Run, ref string) (workerlog.Picture, error) {
	return workerlog.Picture{Name: r.ID + "/" + r.Session + ref}, nil
}

func (h *fakeHost) Usage(context.Context, string) []cli.UsageWindow { return h.windows }

func (h *fakeHost) Notify(_ context.Context, n Notice) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.notices = append(h.notices, n)
}

func (h *fakeHost) set(pane string, fn func(*AgentNow)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if a := h.agents[pane]; a != nil {
		fn(a)
	}
}

// logged keeps what goes into the event log.
type logged struct {
	mu    sync.Mutex
	lines []string
}

func (l *logged) Log(_, typ, pane string, payload any) {
	b, _ := json.Marshal(payload)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, typ+" "+pane+" "+string(b))
}

type rig struct {
	*testing.T
	*fakeHost
	e   *Engine
	log *logged
	dir string
	id  string
	n   int
}

// newRig has one project whose lead has its first text and rests.
func newRig(t *testing.T) *rig {
	r := &rig{T: t, dir: filepath.Join(t.TempDir(), "projects"), log: &logged{},
		fakeHost: &fakeHost{now: time.Date(2027, 1, 2, 9, 0, 0, 0, time.UTC), agents: map[string]*AgentNow{}}}
	t.Cleanup(func() {
		r.e.wg.Wait() // before the folder goes
		if len(r.wrong) > 0 {
			t.Errorf("it reached an agent of the owner's: %v", r.wrong)
		}
	})
	r.restart()
	r.id = r.create("Garden site")
	r.tick(0)
	r.rest("l1")
	r.typed = nil
	return r
}

func (r *rig) create(name string) string {
	r.Helper()
	h, err := r.e.Create(r.Context(), "phone", Create{Folder: filepath.Join(r.dir, "..", name), Goal: "Move the garden site.", Name: name})
	if err != nil {
		r.Fatal(err)
	}
	return h.ID
}

// restart is a new daemon over the same records.
func (r *rig) restart() {
	r.Helper()
	if r.e != nil {
		r.e.wg.Wait()
	}
	var err error
	r.e, err = New(Options{Dir: r.dir, Bin: "/opt/sheepdog", Host: r.fakeHost, Log: r.log, Now: r.clock, Zone: time.UTC})
	if err != nil {
		r.Fatal(err)
	}
}

// tick lets time pass and the loop look once.
func (r *rig) tick(d time.Duration) {
	r.mu.Lock()
	r.now = r.now.Add(d)
	r.mu.Unlock()
	r.e.step()
	r.e.wg.Wait()
}

func (r *rig) project() *Project {
	r.Helper()
	p, err := r.e.get(r.id)
	if err != nil {
		r.Fatal(err)
	}
	return p
}

func (r *rig) pane(run string) string { return r.project().run(run).Pane }

// rest ends the turn of a run, a second later.
func (r *rig) rest(run string) {
	r.mu.Lock()
	r.now = r.now.Add(time.Second)
	r.mu.Unlock()
	r.set(r.pane(run), func(a *AgentNow) { a.State, a.Since, a.Stop = herdr.StateIdle, r.now, nil })
}

func (r *rig) cmd(run, verb, target, text string, flags ...string) Reply {
	r.Helper()
	r.n++
	c := Command{ID: fmt.Sprintf("c-%d", r.n), Key: r.project().run(run).Key, Verb: verb, Target: target, Text: text, Flags: map[string][]string{}}
	for i := 0; i < len(flags); i += 2 {
		c.Flags[flags[i]] = append(c.Flags[flags[i]], flags[i+1])
	}
	out, err := r.e.Report(r.Context(), c)
	if err != nil {
		r.Fatal(err)
	}
	return out
}

func (r *rig) ok(run, verb, target, text string, flags ...string) Reply {
	r.Helper()
	out := r.cmd(run, verb, target, text, flags...)
	if !out.OK {
		r.Fatalf("%s %s = %+v", run, verb, out)
	}
	return out
}

func (r *rig) refused(code, run, verb, target, text string, flags ...string) {
	r.Helper()
	if out := r.cmd(run, verb, target, text, flags...); out.OK || out.Code != code || out.Why == "" {
		r.Fatalf("%s %s = %+v, want %s", run, verb, out, code)
	}
}

// thread starts one that has its task and works.
func (r *rig) thread(title string, flags ...string) string {
	r.Helper()
	r.ok("l1", VerbStart, "", title, append([]string{"brief", "Do " + title}, flags...)...)
	r.e.wg.Wait()
	r.tick(0)
	p := r.project()
	t := p.Runs[len(p.Runs)-1]
	if t.Phase != PhaseWorking {
		r.Fatalf("%s is %s", t.ID, t.Phase)
	}
	return t.ID
}

func (r *rig) act(a Act) View {
	r.Helper()
	v, err := r.e.Act(r.Context(), "phone", r.id, a)
	if err != nil {
		r.Fatalf("%s: %v", a.Verb, err)
	}
	return v
}

func (r *rig) view() View {
	r.Helper()
	v, err := r.e.View(r.id)
	if err != nil {
		r.Fatal(err)
	}
	return v
}

// sent are the texts a run got since the last call.
func (r *rig) sent(run string) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	left := []typed{}
	for _, t := range r.typed {
		if t.run == run {
			out = append(out, t.text)
		} else {
			left = append(left, t)
		}
	}
	r.typed = left
	return out
}

func codeOf(err error) string {
	var r *factory.Refusal
	if errors.As(err, &r) {
		return r.Code
	}
	return fmt.Sprint(err)
}

func (r *rig) onDisk() Project {
	r.Helper()
	var p Project
	b, err := os.ReadFile(filepath.Join(r.dir, r.id, recordFile))
	if err == nil {
		err = json.Unmarshal(b, &p)
	}
	if err != nil {
		r.Error(err)
	}
	return p
}

func has(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(text, p) {
			t.Errorf("%q is not in:\n%s", p, text)
		}
	}
}

const found = "I opened every page and found two dead links."
