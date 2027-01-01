package voicecall

import (
	"context"
	"errors"
	"net"
	"sync"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/logging"
)

const logSource = "voicecall"

// maxKnocks is how many connections are looked at at once. Every program of this
// computer can connect. Those that are refused and those that are checked are
// counted apart, so that silent strangers do not keep the agent out.
const maxKnocks = 8

// Bridge listens at the one address (design 4.1) and plays `agy mic-serve`. The
// door is closed but during a Dial.
type Bridge struct {
	ln   net.Listener
	log  logging.Logger
	owns func(ctx context.Context, pids []int, peer, own int) (bool, error)

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	doors  chan struct{} // held while a connection is refused; none free: closed unread
	checks chan struct{} // held while a connection is checked; none free: the next one waits

	mu      sync.Mutex
	open    *opening
	refused time.Time // when a refusal was last logged
}

// opening is a door that is open for one agent.
type opening struct {
	pids     func() []int
	line     *line
	mic, spk bool          // taken; guarded by Bridge.mu
	unsure   bool          // a connection could not be checked; guarded too
	both     chan struct{} // closed when both are
	over     chan struct{} // closed when the door is
	fail     chan error    // holds the first
}

func newBridge(ln net.Listener, log logging.Logger) *Bridge {
	ctx, cancel := context.WithCancel(context.Background())
	b := &Bridge{ln: ln, log: log, owns: ownsSocket, ctx: ctx, cancel: cancel, doors: make(chan struct{}, maxKnocks), checks: make(chan struct{}, maxKnocks)}
	return b
}

// serve accepts until Close.
func (b *Bridge) serve() {
	b.wg.Go(func() {
		for {
			c, err := b.ln.Accept()
			if b.ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				if err == nil {
					_ = c.Close()
				}
				return
			}
			if err != nil { // too many open files, for one
				select {
				case <-b.ctx.Done():
				case <-time.After(100 * time.Millisecond):
				}
				continue
			}
			p := newPeer(c)
			if o := b.opening(); o != nil {
				select {
				case b.checks <- struct{}{}:
					b.wg.Go(func() { b.knock(p, o) })
					continue
				case <-o.over:
				case <-b.ctx.Done():
				}
			}
			b.refuse(p, "closed")
		}
	})
}

// Close closes the port and returns when nothing is left. A Line lives on until
// its own Close.
func (b *Bridge) Close() {
	b.cancel()
	_ = b.ln.Close()
	b.wg.Wait()
}

// Dial implements Dialer.
func (b *Bridge) Dial(ctx context.Context, pids func() []int, ring func(context.Context) error) (Line, error) {
	short, cancel := context.WithTimeout(ctx, RingTimeout)
	defer cancel()
	o := &opening{pids: pids, both: make(chan struct{}), over: make(chan struct{}), fail: make(chan error, 1)}
	b.mu.Lock()
	if b.open != nil {
		b.mu.Unlock()
		return nil, errors.New("voicecall: another agent is being called")
	}
	o.line = newLine(func(kind byte) {
		b.log.Log(logSource, "voice.call_frame", "", map[string]any{"unknown": int(kind)})
	})
	b.open = o
	b.mu.Unlock()

	err := ring(short)
	if err == nil {
		select {
		case <-o.both:
		case err = <-o.fail:
		case <-o.line.ended:
			err = ErrNoAnswer
			if o.line.end.Reason == ReasonChanged { // set before ended was closed
				err = ErrChanged
			}
		case <-b.ctx.Done():
			err = ErrNoAnswer
		case <-short.Done():
			err = ErrNoAnswer
		}
	}
	b.mu.Lock()
	b.open = nil
	if errors.Is(err, ErrNoAnswer) && o.unsure {
		err = ErrUnchecked // perhaps it was the agent
	}
	b.mu.Unlock()
	close(o.over)
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		o.line.Close()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	return o.line, nil
}

func (b *Bridge) opening() *opening {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.open
}

// knock lets one connection in while the door is open, or not.
func (b *Bridge) knock(p *peer, o *opening) {
	defer func() { <-b.checks }()
	stop := context.AfterFunc(b.ctx, func() { _ = p.Close() })
	defer stop()
	// Who it is comes before what it says, and before any byte to it.
	ok, err := b.isAgent(p, o)
	if err != nil {
		b.mu.Lock()
		o.unsure = true
		b.mu.Unlock()
		b.refuse(p, "unchecked")
		return
	}
	if !ok {
		b.refuse(p, "stranger")
		return
	}
	mic, err := p.hello()
	if errors.Is(err, ErrChanged) {
		o.giveUp(ErrChanged)
		_ = p.answer("Update Sheepdog to talk to this agent")
		_ = p.Close()
		return
	}
	if err != nil {
		_ = p.Close()
		return
	}
	if why := b.letIn(o, p, mic, stop); why != "" {
		if !mic {
			_ = p.answer(closedDoor)
		}
		_ = p.Close()
		b.logRefusal(why)
	}
}

// letIn gives the connection to the line of o, or says why not.
func (b *Bridge) letIn(o *opening, p *peer, mic bool, stop func() bool) (why string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	taken := &o.spk
	if mic {
		taken = &o.mic
	}
	if b.open != o || *taken {
		return "third"
	}
	if !stop() { // the bridge closes, and p with it
		return "closed"
	}
	if mic {
		o.line.microphone(p)
	} else {
		// A new socket has room for this line: it cannot block.
		if p.answer("") != nil {
			return "gone"
		}
		o.line.speaker(p)
	}
	if *taken = true; o.mic && o.spk {
		close(o.both)
	}
	return ""
}

func (o *opening) giveUp(err error) {
	select {
	case o.fail <- err:
	default:
	}
}

var loopback = net.IPv4(127, 0, 0, 1)

// isAgent checks that the process at the other end is one of the agent's.
func (b *Bridge) isAgent(p *peer, o *opening) (bool, error) {
	from, ok1 := p.RemoteAddr().(*net.TCPAddr)
	to, ok2 := p.LocalAddr().(*net.TCPAddr)
	// The owner is looked up by the two ports at this one address. Another
	// loopback address with the agent's port is another program.
	if !ok1 || !ok2 || !from.IP.Equal(loopback) || !to.IP.Equal(loopback) {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(b.ctx, checkTimeout)
	defer cancel()
	return b.owns(ctx, o.pids(), from.Port, to.Port)
}

// refuse closes a connection that may not come in. The speaker connection is
// told why, in agy's own form; the other one could only be told by sound.
// It returns at once.
func (b *Bridge) refuse(p *peer, why string) {
	b.logRefusal(why)
	select {
	case b.doors <- struct{}{}:
	default:
		_ = p.Close()
		return
	}
	b.wg.Go(func() {
		defer func() { <-b.doors }()
		stop := context.AfterFunc(b.ctx, func() { _ = p.Close() })
		defer stop()
		if mic, err := p.hello(); !mic && (err == nil || errors.Is(err, ErrChanged)) {
			_ = p.answer(closedDoor)
		}
		_ = p.Close()
	})
}

// logRefusal logs at most one refusal a minute: any program can knock for ever.
func (b *Bridge) logRefusal(why string) {
	b.mu.Lock()
	quiet := time.Since(b.refused) < time.Minute
	if !quiet {
		b.refused = time.Now()
	}
	b.mu.Unlock()
	if !quiet {
		b.log.Log(logSource, "voice.call_refused", "", map[string]any{"why": why})
	}
}
