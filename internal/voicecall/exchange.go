package voicecall

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io/fs"
	"math/big"
	"net"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/kccarlos/herdr-sheepdog/internal/factory"
	"github.com/kccarlos/herdr-sheepdog/internal/logging"
)

// lineTimeout is for reading the last line of the agent's program.
const lineTimeout = 2 * time.Second

// stored is FileName. The port stays when calls are switched off: agents live
// for days and have it in their environment.
type stored struct {
	Port      int       `json:"port,omitempty"`
	Agreement Agreement `json:"agreement"`
}

// Exchange implements Calls. Each call has one goroutine, run, which alone
// makes the calls to Host and to Phone that belong to it.
type Exchange struct {
	path string
	log  logging.Logger

	setMu  sync.Mutex // one Agree or Close at a time
	showMu sync.Mutex // held during Phone.Show, so that the states keep their order

	// mu is never held during a call to a Host, a Phone, a Dialer or a Line,
	// Line.Mic apart.
	mu     sync.Mutex
	host   Host
	phone  Phone
	kept   stored
	bridge *Bridge
	dialer Dialer // the bridge
	client bool   // one is attached
	knows  bool   // and it knows calls
	now    Call
	cur    *call
	closed bool
}

var (
	_ Calls  = (*Exchange)(nil)
	_ Dialer = (*Bridge)(nil)
	_ Line   = (*line)(nil)
)

// call is the one call, from its checks to the front desk's return. The fields
// below cancel are guarded by Exchange.mu.
type call struct {
	id, pane, device, via string
	agent                 Agent

	ctx    context.Context // ends when the call is to end
	cancel context.CancelFunc
	wake   chan struct{}
	done   chan struct{} // closed when the next one may start

	live  bool   // the checks passed
	over  bool   // it has ended, and the front desk is on its way back
	want  string // why it is to end, "" while it is not
	line  Line
	lost  time.Time // since when there is no client, zero while there is
	spoke time.Time // when somebody last spoke
	talks bool      // the client's speech detector hears the person
}

// New reads the setting and opens the port when calls are switched on.
func New(opts Options) *Exchange {
	x := &Exchange{path: filepath.Join(opts.Dir, FileName), log: opts.Log, now: Call{State: StateDesk}}
	if x.log == nil {
		x.log = logging.NopLogger{}
	}
	var kept stored
	if err := factory.ReadJSON(x.path, &kept); err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			x.log.Log(logSource, "voice.call_error", "", map[string]any{"stage": "read", "error": err.Error()})
		}
		return x // off: nobody is known to have agreed
	}
	x.kept = kept
	if !kept.Agreement.On {
		x.guard(kept.Port)
		return x
	}
	b, port, err := x.listen(kept.Port)
	if err == nil && port != kept.Port {
		x.kept.Port = port
		if err = factory.WriteJSON(x.path, x.kept); err != nil {
			b.Close()
		}
	}
	if err != nil {
		x.log.Log(logSource, "voice.call_error", "", map[string]any{"stage": "listen", "error": err.Error()})
		return x
	}
	x.bridge, x.dialer = b, b
	return x
}

// guard keeps a port that agents were given, with the door closed, while calls
// are switched off: another program that got it would be their microphone.
func (x *Exchange) guard(port int) {
	if port < PortMin || port > PortMax {
		return // never given out
	}
	ln, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		x.log.Log(logSource, "voice.call_error", "", map[string]any{"stage": "guard", "error": err.Error()})
		return
	}
	x.bridge = newBridge(ln, x.log)
	x.bridge.serve()
}

// listen opens port, or another one when it is taken or was never chosen.
func (x *Exchange) listen(port int) (*Bridge, int, error) {
	was, err := port, error(nil)
	for range 20 {
		if port < PortMin || port > PortMax {
			n, err := rand.Int(rand.Reader, big.NewInt(PortMax-PortMin+1))
			if err != nil {
				return nil, 0, err
			}
			port = PortMin + int(n.Int64())
		}
		var ln net.Listener
		if ln, err = net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port))); err == nil {
			if port != was {
				x.log.Log(logSource, "voice.call_port", "", map[string]any{"port": port, "was": was})
			}
			b := newBridge(ln, x.log)
			b.serve()
			return b, port, nil
		}
		port = 0
	}
	return nil, 0, err
}

func (x *Exchange) SetHost(h Host) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.host = h
}

func (x *Exchange) SetPhone(p Phone) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.phone = p
}

func (x *Exchange) Agreement() Agreement {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.kept.Agreement
}

func (x *Exchange) Addr() string {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.dialer == nil {
		return ""
	}
	return net.JoinHostPort("127.0.0.1", strconv.Itoa(x.kept.Port))
}

func (x *Exchange) Agree(device string, on bool) error {
	x.setMu.Lock()
	defer x.setMu.Unlock()
	x.mu.Lock()
	next, b, on0, closed := x.kept, x.bridge, x.dialer != nil, x.closed
	x.mu.Unlock()
	if closed {
		return errors.New("voicecall: Sheepdog is stopping")
	}
	if on == next.Agreement.On && on == on0 {
		return nil // who agreed first stays
	}
	if !on {
		next.Agreement = Agreement{}
		if err := factory.WriteJSON(x.path, next); err != nil {
			return err
		}
		x.mu.Lock()
		x.kept = next
		x.mu.Unlock()
		x.hangUp(ReasonSwitchedOff) // the door stays, and is closed (guard)
		return nil
	}
	port, fresh := next.Port, b == nil
	if fresh {
		var err error
		if b, port, err = x.listen(port); err != nil {
			return err
		}
	}
	next = stored{Port: port, Agreement: Agreement{On: true, At: second(time.Now()), Device: device}}
	if err := factory.WriteJSON(x.path, next); err != nil {
		if fresh {
			b.Close()
		}
		return err
	}
	x.mu.Lock()
	x.kept, x.bridge, x.dialer = next, b, b
	x.mu.Unlock()
	return nil
}

func (x *Exchange) Close() {
	x.setMu.Lock()
	defer x.setMu.Unlock()
	x.mu.Lock()
	x.closed = true
	x.mu.Unlock()
	x.hangUp(ReasonRestarted)
	x.mu.Lock()
	b := x.bridge
	x.bridge = nil
	x.mu.Unlock()
	if b != nil {
		b.Close()
	}
}

// hangUp lets no call begin any more, ends the one that is on and waits for
// that. Caller holds setMu.
func (x *Exchange) hangUp(reason string) {
	x.mu.Lock()
	c := x.cur
	x.dialer = nil
	if c != nil {
		c.stop(reason)
	}
	x.mu.Unlock()
	if c != nil {
		<-c.done
	}
}

// stop asks for the end. The first reason stays. Caller holds Exchange.mu.
func (c *call) stop(reason string) {
	if c.want == "" {
		c.want = reason
		c.cancel()
	}
}

func (c *call) poke() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

func (x *Exchange) Start(ctx context.Context, pane, device, via string) (Call, error) {
	c, err := x.reserve(ctx)
	if err != nil {
		return Call{}, err
	}
	c.pane, c.device, c.via = pane, device, via
	x.mu.Lock()
	host, phone := x.host, x.phone
	x.mu.Unlock()
	checks, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(c.ctx, cancel) // the daemon stops, or the client is gone
	agent, err := host.Check(checks, pane)
	stop()
	cancel()

	x.mu.Lock()
	if c.want != "" {
		err = nil // the answer is below, whatever the checks made of it
	}
	agreed := x.kept.Agreement.On && c.want != ReasonSwitchedOff
	refusal := (*Refusal)(nil)
	if !agreed && (err == nil || errors.As(err, &refusal) && (refusal.Reason == RefuseNoLine || refusal.Reason == RefuseQuestionOpen)) {
		err = Refuse(RefuseAgreeFirst)
	}
	if err == nil && (c.want != "" || x.dialer == nil) {
		err = Refuse(RefuseNoVoice)
		if c.want == "" {
			err = Refuse(RefuseNoLine) // the port could not be had
		}
	}
	if err != nil {
		x.cur = nil
		x.mu.Unlock()
		c.cancel()
		close(c.done)
		if errors.As(err, &refusal) && refusal.Reason == RefuseAgreeFirst && via == ViaWords && agent.Spoken != "" {
			x.showMu.Lock()
			phone.Show(Call{PaneID: pane, Spoken: agent.Spoken, State: StateAgree, Since: second(time.Now())})
			x.showMu.Unlock()
		}
		return Call{}, err
	}
	c.agent, c.live = agent, true
	x.now = Call{ID: c.id, PaneID: pane, Spoken: agent.Spoken, State: StateRinging, Since: second(time.Now()), CanInterrupt: agent.CanInterrupt}
	now, dialer := x.now, x.dialer
	x.mu.Unlock()

	x.logCall(c, map[string]any{"phase": StateRinging, "device": device, "via": via, "agent_version": agent.Version})
	x.show()
	go x.run(c, host, phone, dialer)
	return now, nil
}

// reserve makes the call the one of now, or refuses. A call that is over, and
// whose front desk is still on its way back, is waited for: Try again is quick.
func (x *Exchange) reserve(ctx context.Context) (*call, error) {
	for {
		x.mu.Lock()
		if x.host == nil || x.phone == nil || !x.client || !x.knows || x.closed {
			x.mu.Unlock()
			return nil, Refuse(RefuseNoVoice)
		}
		old := x.cur
		if old == nil {
			c := &call{id: newID(), wake: make(chan struct{}, 1), done: make(chan struct{})}
			c.ctx, c.cancel = context.WithCancel(context.Background())
			x.cur = c
			x.mu.Unlock()
			return c, nil
		}
		over := old.over
		x.mu.Unlock()
		if !over {
			return nil, Refuse(RefuseInCall)
		}
		select {
		case <-old.done:
		case <-ctx.Done():
			return nil, Refuse(RefuseInCall)
		}
	}
}

// run is a call from the front desk's last sentence to its return.
func (x *Exchange) run(c *call, host Host, phone Phone, dialer Dialer) {
	defer c.cancel()
	var on time.Time
	var line Line
	var reason, text string

	hold, cancel := context.WithTimeout(c.ctx, HoldTimeout)
	phone.Hold(hold)
	cancel()
	held := c.ctx.Err() == nil
	if held {
		host.Held(x.Now())
		var err error
		line, err = dialer.Dial(c.ctx, func() []int { return host.PIDs(c.pane) }, func(ctx context.Context) error { return host.Ring(ctx, c.pane) })
		if err != nil {
			reason, text = x.failed(c, host, err)
		}
	}
	if line != nil {
		x.mu.Lock()
		if c.want == "" {
			on = time.Now()
			c.line, c.spoke = line, on
			x.now.State, x.now.Since = StateOn, second(on)
		}
		x.mu.Unlock()
		if on.IsZero() { // Cancel came with the answer
			line.Close()
			line = nil
		}
	}
	if line != nil {
		x.show()
		x.logCall(c, map[string]any{"phase": StateOn})
		reason = x.talk(c, line, phone)
		line.Close()
		if reason == ReasonHungUp {
			if text = x.lastLine(c, host); text != "" {
				reason = ReasonAgentEnded
			}
		}
		text = EndText(reason, c.agent.Spoken, text)
	}

	off := time.Now()
	x.mu.Lock()
	if c.want != "" && (line == nil || reason == "") { // ended on purpose while it rang
		reason = c.want
		text = EndText(reason, c.agent.Spoken, "")
	}
	c.over = true
	x.now = Call{ID: c.id, PaneID: c.pane, Spoken: c.agent.Spoken, State: StateDesk, Since: second(off), CanInterrupt: c.agent.CanInterrupt, Reason: reason, Text: text}
	ended := Ended{Call: x.now, On: on, Off: off}
	if reason == ReasonReplaced {
		x.now = Call{State: StateDesk} // who took the voice has nothing to read
	}
	x.mu.Unlock()
	x.show()
	if held {
		host.Ended(ended)
	}
	x.sentenceOver(c)
	phone.Release()

	fields := map[string]any{"phase": "end", "reason": reason, "via": c.via}
	if line != nil {
		s := line.Stats()
		fields["seconds"] = int(off.Sub(on).Seconds())
		fields["bytes_up"], fields["bytes_dropped"], fields["bytes_down"] = s.Up, s.Dropped, s.Down
	}
	x.logCall(c, fields)
	// Last: who waits for done may close the log.
	x.mu.Lock()
	x.cur = nil
	x.mu.Unlock()
	close(c.done)
}

// sentenceOver waits, for at most TailTimeout, until the person has finished what
// they say as the call ends by itself. It was meant for the agent: the rest of it
// must not reach the front desk as an order of theirs.
func (x *Exchange) sentenceOver(c *call) {
	t := time.NewTimer(TailTimeout)
	defer t.Stop()
	for {
		x.mu.Lock()
		talks := c.talks
		x.mu.Unlock()
		if !talks {
			return
		}
		select {
		case <-c.wake:
		case <-c.ctx.Done(): // ended on purpose, or the client is gone
			return
		case <-t.C:
			return
		}
	}
}

// failed is the reason and the sentence of a call that nobody took.
func (x *Exchange) failed(c *call, host Host, err error) (reason, text string) {
	x.mu.Lock()
	want := c.want
	x.mu.Unlock()
	refusal := (*Refusal)(nil)
	switch {
	case want != "":
		return want, EndText(want, c.agent.Spoken, "")
	case errors.Is(err, ErrChanged):
		return ReasonChanged, EndText(ReasonChanged, c.agent.Spoken, "")
	case errors.As(err, &refusal): // something changed since the checks
		return ReasonNoAnswer, refusal.Text
	case errors.Is(err, ErrUnchecked):
		return ReasonNoAnswer, EndText(ReasonNoAnswer, c.agent.Spoken, "") + " Sheepdog could not check which program answered."
	case errors.Is(err, ErrNoAnswer):
		return ReasonNoAnswer, EndText(ReasonNoAnswer, c.agent.Spoken, x.lastLine(c, host))
	}
	x.log.Log(logSource, "voice.call_error", c.pane, map[string]any{"call": c.id, "stage": "ring", "error": err.Error()})
	return ReasonNoAnswer, EndText(ReasonNoAnswer, c.agent.Spoken, "")
}

// lastLine keeps to the promise of Host.LastLine also when the Host does not.
func (x *Exchange) lastLine(c *call, host Host) string {
	ctx, cancel := context.WithTimeout(c.ctx, lineTimeout)
	defer cancel()
	s := strings.Join(strings.FieldsFunc(host.LastLine(ctx, c.pane), func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
	if r := []rune(s); len(r) > MaxLastLine {
		s = string(r[:MaxLastLine-1]) + "…"
	}
	return s
}

// talk joins the line and the phone until one of them ends the call, and
// returns why.
func (x *Exchange) talk(c *call, line Line, phone Phone) (reason string) {
	t := time.NewTimer(0)
	defer t.Stop()
	for {
		x.mu.Lock()
		want, lost, spoke := c.want, c.lost, c.spoke
		x.mu.Unlock()
		if want != "" {
			return want
		}
		reason, until := ReasonIdle, spoke.Add(IdleTimeout)
		if !lost.IsZero() {
			reason, until = ReasonOffline, lost.Add(WaitTimeout)
		}
		left := time.Until(until)
		if left <= 0 {
			return reason
		}
		t.Reset(left)
		select {
		case <-c.ctx.Done():
		case <-c.wake:
		case <-t.C:
		case end := <-line.Done():
			return end.Reason
		case o := <-line.Out():
			if loud(o.PCM) {
				x.mu.Lock()
				c.spoke = time.Now()
				x.mu.Unlock()
			}
			if !lost.IsZero() {
				continue // nobody is there to hear it
			}
			if o.Clear {
				phone.Clear()
			} else {
				phone.Play(o.PCM)
			}
		}
	}
}

// loud: somebody speaks. A program may send silence for hours.
func loud(pcm []byte) bool {
	for i := 0; i+1 < len(pcm); i += 2 {
		if s := int16(uint16(pcm[i]) | uint16(pcm[i+1])<<8); s > 327 || s < -327 { // 1 %
			return true
		}
	}
	return false
}

// show sends the call as it stands, and forgets an end that was shown.
func (x *Exchange) show() {
	x.showMu.Lock()
	defer x.showMu.Unlock()
	x.mu.Lock()
	now, phone, reach := x.now, x.phone, x.client && x.knows
	x.mu.Unlock()
	if phone == nil || !reach {
		return
	}
	phone.Show(now)
	if now.State != StateDesk {
		return
	}
	x.mu.Lock()
	if x.now == now {
		x.now = Call{State: StateDesk}
	}
	x.mu.Unlock()
}

func (x *Exchange) End(id string) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.cur != nil && x.cur.live && x.cur.id == id {
		x.cur.stop(ReasonBack)
	}
}

func (x *Exchange) Now() Call {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.now
}

func (x *Exchange) Attached(knows bool) {
	x.mu.Lock()
	x.client, x.knows = true, knows
	if c := x.cur; c != nil {
		if !knows {
			c.stop(ReasonReplaced)
		}
		c.lost, c.talks = time.Time{}, false // it says anew whether somebody speaks
		if x.now.State == StateWaiting {
			x.now.State = StateOn
		}
		c.poke()
	}
	x.mu.Unlock()
	x.show()
}

func (x *Exchange) Lost() {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.client, x.knows = false, false
	c := x.cur
	if c == nil {
		return
	}
	c.talks = false
	if c.line == nil {
		c.stop(ReasonOffline) // no call begins without a phone
		return
	}
	c.lost = time.Now()
	if x.now.State == StateOn {
		x.now.State = StateWaiting
	}
	c.poke()
}

func (x *Exchange) Mic(pcm []byte) bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	c := x.cur
	if c == nil || !c.live {
		return false
	}
	if c.line != nil && !c.over {
		c.line.Mic(pcm)
	}
	return true
}

func (x *Exchange) Speaking(on bool) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if c := x.cur; c != nil {
		c.spoke, c.talks = time.Now(), on
		c.poke()
	}
}

func (x *Exchange) logCall(c *call, fields map[string]any) {
	fields["call"] = c.id
	x.log.Log(logSource, LogType, c.pane, fields)
}

func second(t time.Time) time.Time { return t.UTC().Truncate(time.Second) }

func newID() string {
	var b [6]byte
	_, _ = rand.Read(b[:]) // never fails
	return "c" + hex.EncodeToString(b[:])
}
