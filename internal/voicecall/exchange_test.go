package voicecall

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/logging"
)

// desk is the Phone and the Host of the tests. It writes down what it is asked,
// in order, and calls back from inside, as the contract allows.
type desk struct {
	x *Exchange

	mu    sync.Mutex
	log   []string
	shown []Call
	ended []Ended

	check    error
	ring     func(context.Context) error
	pids     func() []int
	line     string
	holdTime time.Duration

	checkTime   time.Duration
	releaseTime time.Duration
}

func (d *desk) note(s string) {
	d.x.Now()
	d.x.Mic(nil)
	d.x.End("another call")
	d.mu.Lock()
	d.log = append(d.log, s)
	d.mu.Unlock()
}

// notes returns what was asked since the last time.
func (d *desk) notes() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	s := strings.Join(d.log, " ")
	d.log = nil
	return s
}

func (d *desk) last() Call {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.shown[len(d.shown)-1]
}

func (d *desk) Hold(ctx context.Context) {
	select {
	case <-ctx.Done():
	case <-time.After(d.holdTime):
	}
	d.note("hold")
}
func (d *desk) Release() {
	time.Sleep(d.releaseTime) // sleep-ok: the bubble's virtual clock; the tests with a real agent leave it at 0
	if d.x.Mic(nil) {         // the sound is the call's until Release returns
		d.note("release")
	}
}
func (d *desk) Play([]byte) { d.note("play") }
func (d *desk) Clear()      { d.note("clear") }
func (d *desk) Show(c Call) {
	d.note(strings.TrimSuffix(c.State+":"+c.Reason, ":"))
	d.mu.Lock()
	d.shown = append(d.shown, c)
	d.mu.Unlock()
}
func (d *desk) Check(ctx context.Context, _ string) (Agent, error) {
	if d.checkTime > 0 {
		select {
		case <-ctx.Done():
			return Agent{}, ctx.Err()
		case <-time.After(d.checkTime):
		}
	}
	return Agent{Spoken: "blog", Version: "1.6.7"}, d.check
}
func (d *desk) PIDs(string) []int {
	if d.pids == nil {
		return nil
	}
	return d.pids()
}
func (d *desk) Ring(ctx context.Context, _ string) error {
	d.note("ring")
	if d.ring == nil {
		return nil
	}
	return d.ring(ctx)
}
func (d *desk) LastLine(context.Context, string) string { return d.line }
func (d *desk) Held(Call)                               { d.note("held") }
func (d *desk) Ended(e Ended) {
	d.note("ended")
	d.mu.Lock()
	d.ended = append(d.ended, e)
	d.mu.Unlock()
}

// fakeLine is a call over nothing.
type fakeLine struct {
	out  chan Out
	done chan End
	mu   sync.Mutex
	mic  int
	shut bool
}

func (l *fakeLine) Mic(b []byte)     { l.mu.Lock(); l.mic += len(b); l.mu.Unlock() }
func (l *fakeLine) Out() <-chan Out  { return l.out }
func (l *fakeLine) Done() <-chan End { return l.done }
func (l *fakeLine) Close()           { l.mu.Lock(); l.shut = true; l.mu.Unlock() }
func (l *fakeLine) Stats() Stats     { return Stats{} }

type fakeDialer struct {
	line  *fakeLine
	err   error
	takes time.Duration
}

func (f *fakeDialer) Dial(ctx context.Context, _ func() []int, ring func(context.Context) error) (Line, error) {
	if err := ring(ctx); err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(f.takes):
	}
	if f.err != nil {
		return nil, f.err
	}
	return f.line, nil
}

// testExchange is switched on, with a client that knows calls.
func testExchange(t *testing.T) (*Exchange, *desk, *fakeDialer) {
	t.Helper()
	f := &fakeDialer{takes: time.Second, line: &fakeLine{out: make(chan Out), done: make(chan End, 1)}}
	x := New(Options{Dir: t.TempDir()})
	x.kept.Agreement.On, x.dialer = true, f
	d := &desk{x: x, holdTime: time.Second, releaseTime: 10 * time.Millisecond}
	x.SetHost(d)
	x.SetPhone(d)
	x.Attached(true)
	if got := d.notes(); got != "desk" {
		t.Errorf("a client that attaches is shown %q", got)
	}
	return x, d, f
}

func begin(t *testing.T, x *Exchange) Call {
	t.Helper()
	c, err := x.Start(t.Context(), "w1:p1", "d1", ViaAgent)
	if err != nil || c.State != StateRinging {
		t.Fatalf("start: %+v %v", c, err)
	}
	return c
}

// on starts a call and waits until the agent answered.
func on(t *testing.T, x *Exchange, d *desk) Call {
	t.Helper()
	c := begin(t, x)
	time.Sleep(3 * time.Second) // sleep-ok: the bubble's virtual clock
	if got := d.notes(); got != "ringing hold held ring on" {
		t.Fatalf("a call begins with %q", got)
	}
	return c
}

// Guards against two voices at once and a front desk that stays on hold: every
// end goes the same way back, in this order, with its own reason and sentence.
func TestEnds(t *testing.T) {
	const wayBack = " ended release"
	for name, c := range map[string]struct {
		set  func(d *desk, f *fakeDialer)
		then func(x *Exchange, d *desk, f *fakeDialer, id string) // once it is on
		want string                                               // after "ringing hold"
		text string
	}{
		"button": {then: func(x *Exchange, _ *desk, _ *fakeDialer, id string) { x.End(id); x.End(id) }, want: " held ring on desk:back" + wayBack},
		"goodbye": {then: func(_ *Exchange, _ *desk, f *fakeDialer, _ string) { f.line.done <- End{ReasonHungUp} },
			want: " held ring on desk:hung_up" + wayBack, text: "The blog agent hung up."},
		"quota": {set: func(d *desk, _ *fakeDialer) { d.line = "  The limit\x1b is\nreached. " + strings.Repeat("x", 300) },
			then: func(_ *Exchange, _ *desk, f *fakeDialer, _ string) { f.line.done <- End{ReasonHungUp} },
			want: " held ring on desk:agent_ended" + wayBack, text: "The call ended. Antigravity says: The limit is reached. " + strings.Repeat("x", 177) + "…"},
		"another protocol": {then: func(_ *Exchange, _ *desk, f *fakeDialer, _ string) { f.line.done <- End{ReasonChanged} },
			want: " held ring on desk:changed" + wayBack, text: EndText(ReasonChanged, "", "")},
		"another protocol while it rings": {set: func(_ *desk, f *fakeDialer) { f.err = ErrChanged },
			want: " held ring desk:changed" + wayBack, text: EndText(ReasonChanged, "", "")},
		"no answer": {set: func(d *desk, f *fakeDialer) { f.err, d.line = ErrNoAnswer, "No voice here." },
			want: " held ring desk:no_answer" + wayBack, text: "Could not reach the blog agent. Antigravity says: No voice here."},
		"a question came before the key": {set: func(d *desk, _ *fakeDialer) {
			d.ring = func(context.Context) error { return Refuse(RefuseQuestionOpen) }
		},
			want: " held ring desk:no_answer" + wayBack, text: RefusalText[RefuseQuestionOpen]},
		"herdr fails": {set: func(d *desk, _ *fakeDialer) {
			d.ring = func(context.Context) error { return errors.New("socket closed") }
		},
			want: " held ring desk:no_answer" + wayBack, text: "Could not reach the blog agent."},
		"cancel before the key": {set: func(d *desk, _ *fakeDialer) { d.holdTime = time.Hour },
			then: func(x *Exchange, _ *desk, _ *fakeDialer, id string) { x.End(id) }, want: " desk:back release"},
		"cancel while it rings": {set: func(_ *desk, f *fakeDialer) { f.takes = time.Hour },
			then: func(x *Exchange, _ *desk, _ *fakeDialer, id string) { x.End(id) }, want: " held ring desk:back" + wayBack},
		"the daemon stops": {then: func(x *Exchange, _ *desk, _ *fakeDialer, _ string) { x.Close() },
			want: " held ring on desk:restarted" + wayBack, text: "The call ended because Sheepdog restarted."},
		"switched off": {then: func(x *Exchange, _ *desk, _ *fakeDialer, _ string) {
			if err := x.Agree("d1", false); err != nil {
				panic(err)
			}
		}, want: " held ring on desk:switched_off" + wayBack, text: EndText(ReasonSwitchedOff, "", "")},
		"nobody speaks": {then: func(_ *Exchange, _ *desk, f *fakeDialer, _ string) {
			for range 11 { // agy sends silence, and that is nobody
				time.Sleep(time.Minute) // sleep-ok: the bubble's virtual clock
				select {
				case f.line.out <- Out{PCM: make([]byte, 100)}:
				default:
				}
			}
		}, want: " held ring on" + strings.Repeat(" play", 9) + " desk:idle" + wayBack, text: EndText(ReasonIdle, "", "")},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				x, d, f := testExchange(t)
				if c.set != nil {
					c.set(d, f)
				}
				if x.Mic([]byte{1, 0}) {
					t.Error("the sound before the call is not the front desk's")
				}
				id := begin(t, x).ID
				if !x.Mic([]byte{1, 0}) {
					t.Error("the front desk hears the ringing")
				}
				time.Sleep(3 * time.Second) // sleep-ok: the bubble's virtual clock
				if c.then != nil {
					c.then(x, d, f, id)
				}
				time.Sleep(time.Second) // sleep-ok: the bubble's virtual clock
				if got := d.notes(); got != "ringing hold"+c.want {
					t.Errorf("got  %s\nwant ringing hold%s", got, c.want)
				}
				if got := d.last(); got.Text != c.text || got.ID != id {
					t.Errorf("shown %+v, want the text %q", got, c.text)
				}
				if x.Mic([]byte{1, 0}) {
					t.Error("the front desk does not hear again")
				}
				if strings.Contains(c.want, " on ") != f.line.shut {
					t.Errorf("line closed: %v", f.line.shut)
				}
				for _, e := range d.ended {
					if strings.Contains(c.want, " on ") == e.On.IsZero() {
						t.Errorf("answered at %v", e.On)
					}
				}
			})
		})
	}
}

// Guards against a call to nobody, and one that is lost with a short gap.
func TestClientLost(t *testing.T) {
	away := func(t *testing.T, d time.Duration) (*Exchange, *desk, Call) {
		x, desk, f := testExchange(t)
		c := on(t, x, desk)
		x.Lost()
		if got := x.Now().State; got != StateWaiting {
			t.Errorf("state %q", got)
		}
		f.line.out <- Out{PCM: []byte{1, 9}}
		f.line.out <- Out{Clear: true}
		time.Sleep(d) // sleep-ok: the bubble's virtual clock
		synctest.Wait()
		return x, desk, c
	}
	t.Run("29 s", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			x, d, c := away(t, 29*time.Second)
			x.Attached(true)
			time.Sleep(time.Minute) // sleep-ok: the bubble's virtual clock
			if got := d.notes(); got != "on" || d.last().Since != x.Now().Since || x.Now().ID != c.ID {
				t.Errorf("got %q and %+v", got, x.Now())
			}
			x.Close()
		})
	})
	t.Run("31 s", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			x, d, c := away(t, 31*time.Second)
			if got := d.notes(); got != "ended release" {
				t.Errorf("got %q", got)
			}
			x.Attached(true)
			if got := d.last(); got.ID != c.ID || got.Text != "The call ended while you were offline." {
				t.Errorf("shown %+v", got)
			}
			x.Attached(true) // and told once
			if got := d.last(); got.ID != "" || got.State != StateDesk {
				t.Errorf("shown again %+v", got)
			}
		})
	})
	t.Run("ended before the phone has the voice again", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			x, d, c := away(t, 5*time.Second)
			x.End(c.ID)
			time.Sleep(time.Second) // sleep-ok: the bubble's virtual clock
			if got := d.notes(); got != "ended release" {
				t.Errorf("got %q", got)
			}
			x.Attached(true)
			if got := d.last(); got.ID != c.ID || got.Reason != ReasonBack || got.Text != "" {
				t.Errorf("shown %+v", got)
			}
		})
	})
	t.Run("another device", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			x, d, _ := testExchange(t)
			on(t, x, d)
			x.Attached(true)
			synctest.Wait()
			if got := d.notes(); got != "on" {
				t.Errorf("one that knows calls: %q", got)
			}
			x.Attached(false)
			time.Sleep(time.Second) // sleep-ok: the bubble's virtual clock
			if got := d.notes(); got != "ended release" || d.ended[0].Call.Reason != ReasonReplaced {
				t.Errorf("one that does not: %q", got)
			}
		})
	})
	t.Run("while it rings", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			x, d, _ := testExchange(t)
			begin(t, x)
			time.Sleep(1500 * time.Millisecond) // sleep-ok: the bubble's virtual clock
			x.Lost()
			time.Sleep(time.Second) // sleep-ok: the bubble's virtual clock
			if got := d.notes(); got != "ringing hold held ring ended release" || d.ended[0].Call.Reason != ReasonOffline {
				t.Errorf("got %q", got)
			}
		})
	})
}

// Guards against a call that starts where it must not, and against a key that is
// pressed for it.
func TestRefusals(t *testing.T) {
	refused := func(t *testing.T, x *Exchange, via, want string) {
		t.Helper()
		_, err := x.Start(t.Context(), "w1:p1", "d1", via)
		var r *Refusal
		if !errors.As(err, &r) || r.Reason != want || r.Text == "" {
			t.Errorf("refused with %v, want %s", err, want)
		}
	}
	synctest.Test(t, func(t *testing.T) {
		x, d, _ := testExchange(t)
		d.check = Refuse(RefuseNoLine)
		refused(t, x, ViaAgent, RefuseNoLine)
		d.check = nil

		c := on(t, x, d)
		refused(t, x, ViaAgent, RefuseInCall)
		x.End(c.ID)
		synctest.Wait() // over, and the front desk is on its way back: Start waits
		begin(t, x)
		x.Close()
		d.notes()
		refused(t, x, ViaAgent, RefuseNoVoice)
	})
	synctest.Test(t, func(t *testing.T) {
		x, d, _ := testExchange(t)
		x.Attached(false)
		refused(t, x, ViaAgent, RefuseNoVoice)
		x.Lost()
		refused(t, x, ViaAgent, RefuseNoVoice)
		x.Attached(true)
		d.notes()

		// Before the agreement no agent has a line, and that is not the reason.
		x.kept.Agreement.On, d.check = false, Refuse(RefuseNoLine)
		refused(t, x, ViaAgent, RefuseAgreeFirst)
		if got := d.notes(); got != "" {
			t.Errorf("the button shows %q", got)
		}
		refused(t, x, ViaWords, RefuseAgreeFirst)
		if got := d.notes(); got != "agree" || d.last().Spoken != "blog" {
			t.Errorf("the spoken wish shows %q", got)
		}
		d.check = Refuse(RefuseNotSupported)
		refused(t, x, ViaWords, RefuseNotSupported)
		if x.Mic(nil) {
			t.Error("a refused call keeps the sound")
		}
	})
}

// Guards against agents that lose their line at a restart of the daemon, a port
// that is open before the person agreed or after they took it back, and an
// address that belongs to another program.
func TestSettingAndPort(t *testing.T) {
	dir := t.TempDir()
	open := func(x *Exchange) bool {
		c, err := net.Dial("tcp4", "127.0.0.1:"+port(x))
		if err == nil {
			_ = c.Close()
		}
		return err == nil
	}
	x := New(Options{Dir: dir})
	if files, _ := os.ReadDir(dir); x.Addr() != "" || x.Agreement().On || len(files) != 0 {
		t.Fatalf("before the agreement: address %q, files %v", x.Addr(), files)
	}
	if err := x.Agree("d1", true); err != nil {
		t.Fatal(err)
	}
	addr, agreed := x.Addr(), x.Agreement()
	if !open(x) || agreed.Device != "d1" || agreed.At.IsZero() {
		t.Fatalf("address %q, agreement %+v", addr, agreed)
	}
	if err := x.Agree("d2", true); err != nil || x.Agreement() != agreed {
		t.Errorf("agreed twice: %v %+v", err, x.Agreement())
	}
	x.Close()

	x = New(Options{Dir: dir})
	if x.Addr() != addr || x.Agreement() != agreed || !open(x) {
		t.Errorf("after a restart: %q %+v", x.Addr(), x.Agreement())
	}
	if err := x.Agree("d1", false); err != nil || x.Addr() != "" || x.Agreement() != (Agreement{}) {
		t.Errorf("switched off: %v %q %+v", err, x.Addr(), x.Agreement())
	}
	// Agents still have the address: nobody else may get it, also after a restart.
	guarded := func(when string) {
		t.Helper()
		if ln, err := net.Listen("tcp4", addr); err == nil {
			_ = ln.Close()
			t.Errorf("%s: another program can take the port", when)
		}
		c, err := net.Dial("tcp4", addr)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = c.Close() }()
		_, _ = io.WriteString(c, speakerHello+"\n")
		if b, _ := io.ReadAll(c); string(b) != answerErr+closedDoor+"\n" {
			t.Errorf("%s: answer %q", when, b)
		}
	}
	guarded("switched off")
	x.Close()
	x = New(Options{Dir: dir})
	guarded("switched off, after a restart")
	if x.Addr() != "" {
		t.Errorf("agents get %q", x.Addr())
	}
	if err := x.Agree("d1", true); err != nil || x.Addr() != addr {
		t.Errorf("switched on again: %v %q", err, x.Addr())
	}
	x.Close()

	other, err := net.Listen("tcp4", addr)
	if err != nil {
		t.Fatalf("the port is still open after the end: %v", err)
	}
	if x = New(Options{Dir: dir}); x.Addr() == addr {
		t.Errorf("address of another program: %q", x.Addr())
	}
	if err := x.Agree("d1", false); err != nil {
		t.Fatal(err)
	}
	if err := x.Agree("d1", true); err != nil || x.Addr() == addr || !open(x) {
		t.Errorf("the port was taken: %v %q", err, x.Addr())
	}
	// The same at a start, and the new one is kept.
	was := x.Addr()
	x.Close()
	another, err := net.Listen("tcp4", was)
	if err != nil {
		t.Fatal(err)
	}
	x = New(Options{Dir: dir})
	moved := x.Addr()
	if moved == was || !open(x) {
		t.Errorf("the port is taken at the start: %q", moved)
	}
	x.Close()
	_, _ = other.Close(), another.Close()
	if x = New(Options{Dir: dir}); x.Addr() != moved {
		t.Errorf("the new port was not kept: %q, want %q", x.Addr(), moved)
	}
	x.Close()

	// A file that cannot be read is nobody's agreement.
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte(`{"agreement":{"on":tru`), 0o600); err != nil {
		t.Fatal(err)
	}
	if x = New(Options{Dir: dir}); x.Addr() != "" || x.Agreement().On {
		t.Errorf("a broken file opens %q", x.Addr())
	}
}

func port(x *Exchange) string { _, p, _ := net.SplitHostPort(x.Addr()); return p }

// memory is a Logger that keeps everything.
type memory struct {
	mu    sync.Mutex
	lines []string
}

func (m *memory) Log(source, typ, pane string, payload any) {
	b, _ := json.Marshal([]any{source, typ, pane, payload})
	m.mu.Lock()
	m.lines = append(m.lines, string(b))
	m.mu.Unlock()
}

func (m *memory) all() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return strings.Join(m.lines, "\n")
}

var _ logging.Logger = (*memory)(nil)

// Guards against the rest of a sentence to the agent that reaches the front desk
// as an order of the person's, and a front desk that never comes back for it.
func TestSentenceOverTheEnd(t *testing.T) {
	for name, c := range map[string]struct {
		talks bool
		stops time.Duration // after the end; 0: never
		end   string
		want  time.Duration // until the front desk hears
	}{
		"nobody speaks":      {false, 0, ReasonHungUp, 0},
		"a sentence":         {true, 2 * time.Second, ReasonHungUp, 2 * time.Second},
		"another protocol":   {true, time.Second, ReasonChanged, time.Second},
		"no end of it":       {true, 0, ReasonHungUp, TailTimeout},
		"the person ends it": {true, 0, "", 0},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				x, d, f := testExchange(t)
				call := on(t, x, d)
				x.Speaking(c.talks)
				start := time.Now()
				if c.end == "" {
					x.End(call.ID)
				} else {
					f.line.done <- End{c.end}
				}
				if c.stops > 0 {
					time.AfterFunc(c.stops, func() { x.Speaking(false) })
				}
				synctest.Wait()
				if d.last().State != StateDesk {
					t.Error("the phone is not told at once")
				}
				for x.Mic([]byte{1, 0}) {
					time.Sleep(time.Millisecond) // sleep-ok: the bubble's virtual clock
				}
				if got := time.Since(start); got < c.want || got > c.want+50*time.Millisecond {
					t.Errorf("the front desk hears after %v, want %v", got, c.want)
				}
			})
		})
	}
}

// Guards against a daemon that cannot stop, and a phone that waits, while herdr
// does not answer the checks of a call.
func TestChecksEndWithTheCall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		x, d, _ := testExchange(t)
		d.checkTime = time.Hour
		done := make(chan error, 1)
		go func() { _, err := x.Start(t.Context(), "w1:p1", "d1", ViaAgent); done <- err }()
		synctest.Wait()
		start := time.Now()
		x.Close()
		var r *Refusal
		if err := <-done; !errors.As(err, &r) || r.Reason != RefuseNoVoice || time.Since(start) != 0 {
			t.Errorf("%v after %v", err, time.Since(start))
		}
	})
}
