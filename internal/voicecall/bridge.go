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

// maxKnocks is how many connections are looked at at once; more are closed
// unread. Every program of this computer can connect.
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
	knocks chan struct{}

	mu      sync.Mutex
	open    *opening
	refused time.Time // when a refusal was last logged
}

// opening is a door that is open for one agent.
type opening struct {
	pids     func() []int
	line     *line
	mic, spk bool          // taken; guarded by Bridge.mu
	both     chan struct{} // closed when both are
	fail     chan error    // holds the first
}

func newBridge(ln net.Listener, log logging.Logger) *Bridge {
	ctx, cancel := context.WithCancel(context.Background())
	b := &Bridge{ln: ln, log: log, owns: ownsSocket, ctx: ctx, cancel: cancel, knocks: make(chan struct{}, maxKnocks)}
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
			select {
			case b.knocks <- struct{}{}:
				b.wg.Go(func() {
					defer func() { <-b.knocks }()
					b.knock(newPeer(c))
				})
			default:
				_ = c.Close()
			}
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
	o := &opening{pids: pids, both: make(chan struct{}), fail: make(chan error, 1)}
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
	b.mu.Unlock()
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

// knock lets one connection in, or not.
func (b *Bridge) knock(p *peer) {
	stop := context.AfterFunc(b.ctx, func() { _ = p.Close() })
	defer stop()
	b.mu.Lock()
	o := b.open
	b.mu.Unlock()
	if o == nil {
		b.refuse(p, "closed")
		return
	}
	// Who it is comes before what it says, and before any byte to it.
	ok, err := b.isAgent(p, o)
	if err != nil {
		o.giveUp(ErrUnchecked)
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

// isAgent checks that the process at the other end is one of the agent's.
func (b *Bridge) isAgent(p *peer, o *opening) (bool, error) {
	from, ok1 := p.RemoteAddr().(*net.TCPAddr)
	to, ok2 := p.LocalAddr().(*net.TCPAddr)
	if !ok1 || !ok2 || !from.IP.IsLoopback() {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(b.ctx, checkTimeout)
	defer cancel()
	return b.owns(ctx, o.pids(), from.Port, to.Port)
}

// refuse closes a connection that may not come in. The speaker connection is
// told why, in agy's own form; the other one could only be told by sound.
func (b *Bridge) refuse(p *peer, why string) {
	if mic, err := p.hello(); !mic && (err == nil || errors.Is(err, ErrChanged)) {
		_ = p.answer(closedDoor)
	}
	_ = p.Close()
	b.logRefusal(why)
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
