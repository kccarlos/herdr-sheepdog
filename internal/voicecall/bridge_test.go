package voicecall

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/kccarlos/herdr-sheepdog/internal/logging"
)

// The tests of this file run the bridge over pipes and a made-up clock. The
// sockets and the process check are real in process_test.go.

const agentPort, strangerPort = 41000, 42000

type pipeEnd struct {
	net.Conn
	from int
}

func (p pipeEnd) RemoteAddr() net.Addr {
	return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: p.from}
}
func (p pipeEnd) LocalAddr() net.Addr { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 20001} }

type pipeListener struct {
	conns chan net.Conn
	done  chan struct{}
}

func (l *pipeListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.conns:
		return c, nil
	case <-l.done:
		return nil, net.ErrClosed
	}
}
func (l *pipeListener) Close() error   { close(l.done); return nil }
func (l *pipeListener) Addr() net.Addr { return &net.TCPAddr{} }

// connect is a program that opens a connection from a port.
func (l *pipeListener) connect(from int) net.Conn {
	ours, theirs := net.Pipe()
	l.conns <- pipeEnd{ours, from}
	return theirs
}

func testBridge(t *testing.T) (*Bridge, *pipeListener) {
	t.Helper()
	ln := &pipeListener{conns: make(chan net.Conn), done: make(chan struct{})}
	b := newBridge(ln, logging.NopLogger{})
	b.owns = func(_ context.Context, _ []int, peer, _ int) (bool, error) { return peer == agentPort, nil }
	b.serve()
	return b, ln
}

func onePID() []int { return []int{1} }

// agent is the agent's program once it is connected.
type agent struct {
	mic, spk net.Conn
	r        *bufio.Reader // of spk
}

func (a *agent) speaker(ln *pipeListener, hello ...string) {
	a.spk = ln.connect(agentPort)
	a.r = bufio.NewReader(a.spk)
	for i, part := range hello {
		if i > 0 {
			time.Sleep(200 * time.Millisecond) // sleep-ok: the bubble's virtual clock
		}
		_, _ = io.WriteString(a.spk, part)
	}
}

// swallow reads the microphone so that the stream flows.
func (a *agent) swallow() { _, _ = io.Copy(io.Discard, a.mic) }

func (a *agent) send(kind byte, payload []byte) {
	_, _ = a.spk.Write(append(binary.LittleEndian.AppendUint32([]byte{kind}, uint32(len(payload))), payload...))
}

func answerOf(r io.Reader) string {
	b := make([]byte, 200)
	n, _ := r.Read(b)
	return string(b[:n])
}

// dialed is a bridge with a call that is on.
func dialed(t *testing.T) (*Bridge, *agent, *line) {
	t.Helper()
	b, ln := testBridge(t)
	a := &agent{}
	l, err := b.Dial(t.Context(), onePID, func(context.Context) error {
		a.mic = ln.connect(agentPort)
		a.speaker(ln, speakerHello+"\n")
		if got := answerOf(a.r); got != answerOK {
			t.Errorf("answer %q", got)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return b, a, l.(*line)
}

// Guards against a call that never begins: agy may open either connection
// first, send its header in pieces, and wait for OK before it opens the other.
// And against sound that goes out before the other end is known.
func TestDialTakesBothConnections(t *testing.T) {
	for name, first := range map[string]string{"microphone first": "mic", "speaker first, and waits for OK": "speaker"} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b, ln := testBridge(t)
				defer b.Close()
				const micPort = agentPort + 1
				var checked sync.Map // by the port it comes from
				b.owns = func(_ context.Context, _ []int, peer, _ int) (bool, error) {
					time.Sleep(800 * time.Millisecond) // sleep-ok: the bubble's virtual clock; lsof on a busy Mac
					checked.Store(peer, true)
					return true, nil
				}
				heard := make(chan struct{})
				a := &agent{}
				openMic := func() {
					a.mic = ln.connect(micPort)
					go func() {
						_, err := io.ReadFull(a.mic, make([]byte, FrameBytes))
						if _, ok := checked.Load(micPort); err != nil || !ok {
							t.Errorf("first sound: %v, checked before it: %v", err, ok)
						}
						close(heard)
						a.swallow()
					}()
				}
				l, err := b.Dial(t.Context(), onePID, func(context.Context) error {
					if first == "mic" {
						openMic()
					}
					a.speaker(ln, "JETSKI-", "AUDIO/1 speaker rate=", "24000\n")
					got := answerOf(a.r)
					if _, ok := checked.Load(agentPort); got != answerOK || !ok {
						t.Errorf("answer %q, checked before it: %v", got, ok)
					}
					if first == "speaker" {
						openMic()
					}
					return nil
				})
				if err != nil {
					t.Fatal(err)
				}
				<-heard
				l.Close()
			})
		})
	}
}

// Guards against another program that speaks to the agent or hears it: before a
// call, from another process while one starts, and as a third connection.
func TestDoorIsClosed(t *testing.T) {
	refused := answerErr + closedDoor + "\n"
	try := func(t *testing.T, ln *pipeListener, from int, when string) {
		t.Helper()
		spk := ln.connect(from)
		_, _ = io.WriteString(spk, speakerHello+"\n")
		if b, _ := io.ReadAll(spk); string(b) != refused {
			t.Errorf("%s: the speaker connection got %q", when, b)
		}
		if b, _ := io.ReadAll(ln.connect(from)); len(b) != 0 {
			t.Errorf("%s: the microphone connection got %d bytes", when, len(b))
		}
	}
	synctest.Test(t, func(t *testing.T) {
		b, ln := testBridge(t)
		try(t, ln, agentPort, "no call")

		a := &agent{}
		l, err := b.Dial(t.Context(), onePID, func(context.Context) error {
			try(t, ln, strangerPort, "another process while it rings")
			a.mic = ln.connect(agentPort)
			go a.swallow()
			time.Sleep(time.Second) // sleep-ok: the bubble's virtual clock
			if b, _ := io.ReadAll(ln.connect(agentPort)); len(b) != 0 {
				t.Errorf("a second microphone got %d bytes", len(b))
			}
			a.speaker(ln, speakerHello+"\n")
			if got := answerOf(a.r); got != answerOK {
				t.Errorf("the agent got %q", got)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		try(t, ln, agentPort, "a third connection in a call")
		l.Close()

		start := time.Now()
		_, err = b.Dial(t.Context(), onePID, func(context.Context) error { return nil })
		if took := time.Since(start); !errors.Is(err, ErrNoAnswer) || took != RingTimeout {
			t.Errorf("nobody connects: %v after %v", err, took)
		}
		try(t, ln, agentPort, "after the ringing")

		// What cannot be checked is refused, and the call fails for it.
		b.owns = func(context.Context, []int, int, int) (bool, error) { return false, errors.New("no lsof") }
		start = time.Now()
		_, err = b.Dial(t.Context(), onePID, func(context.Context) error { try(t, ln, agentPort, "unchecked"); return nil })
		if !errors.Is(err, ErrUnchecked) || time.Since(start) != RingTimeout {
			t.Errorf("unchecked: %v after %v", err, time.Since(start))
		}
		b.Close()
	})
}

// Guards against a flood of connections that holds memory and processes for
// ever, and against a daemon that cannot stop while they are open.
func TestKnocksAreBounded(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, ln := testBridge(t)
		for range maxKnocks {
			ln.connect(strangerPort)
		}
		start := time.Now()
		if b, err := io.ReadAll(ln.connect(strangerPort)); len(b) != 0 || err != nil || time.Since(start) != 0 {
			t.Errorf("one too many got %q, %v after %v", b, err, time.Since(start))
		}
		b.Close()
		if took := time.Since(start); took != 0 {
			t.Errorf("closing took %v", took)
		}
	})
}

// Guards against a program that keeps the agent out of its own call: silent
// connections that hold every place, before the call and in it, and one that
// cannot be checked.
func TestStrangersDoNotKeepTheAgentOut(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, ln := testBridge(t)
		defer b.Close()
		b.owns = func(_ context.Context, _ []int, peer, _ int) (bool, error) {
			time.Sleep(20 * time.Millisecond) // sleep-ok: the bubble's virtual clock
			if peer == strangerPort+1 {
				return false, errors.New("permission denied")
			}
			return peer == agentPort, nil
		}
		crowd := func() {
			for i := range 3 * maxKnocks {
				ln.connect(strangerPort + i%2)
			}
		}
		crowd()
		a := &agent{}
		l, err := b.Dial(t.Context(), onePID, func(context.Context) error {
			crowd()
			a.mic = ln.connect(agentPort)
			go a.swallow()
			a.speaker(ln, speakerHello+"\n")
			if got := answerOf(a.r); got != answerOK {
				t.Errorf("the agent got %q", got)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		l.Close()
	})
}

// Guards against a new agy that makes noise or hangs the daemon: another header
// while it rings.
func TestAnotherHeader(t *testing.T) {
	for name, hello := range map[string]string{
		"version":   "JETSKI-AUDIO/2 speaker rate=24000\n",
		"rate":      "JETSKI-AUDIO/1 speaker rate=48000\n",
		"field":     "JETSKI-AUDIO/1 speaker rate=24000 channels=2\n",
		"no end":    strings.Repeat("x", 300),
		"half":      "JETSKI-AUDIO/1 spea",
		"websocket": "GET / HTTP/1.1\r\n",
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b, ln := testBridge(t)
				defer b.Close()
				start := time.Now()
				_, err := b.Dial(t.Context(), onePID, func(context.Context) error {
					go (&agent{}).speaker(ln, hello)
					return nil
				})
				limit := time.Duration(0)
				if name == "half" {
					limit = time.Second // for the rest of it
				}
				if !errors.Is(err, ErrChanged) || time.Since(start) > limit {
					t.Errorf("%v after %v", err, time.Since(start))
				}
			})
		})
	}
}

// The same with the frames of a call that is on. The sound of a whole frame
// before the bad one is heard, and nothing of the bad one.
func TestAnotherFrame(t *testing.T) {
	good := bytes.Repeat([]byte{1, 2}, 100)
	for name, c := range map[string]struct {
		bad    []byte
		hangUp bool
		waits  time.Duration // for the rest of the frame
		want   string
	}{
		"too long":         {bad: []byte{'A', 1, 0, 16, 0}, want: ReasonChanged},
		"another too long": {bad: []byte("ZZZZZ"), want: ReasonChanged},
		"odd":              {bad: []byte{'A', 3, 0, 0, 0, 9, 9, 9}, want: ReasonChanged},
		"half, and waits":  {bad: []byte{'A', 8, 0, 0, 0, 9, 9}, waits: wordTime, want: ReasonChanged},
		"half a head":      {bad: []byte{'A', 8}, waits: wordTime, want: ReasonChanged},
		"half, and gone":   {bad: []byte{'A', 8, 0, 0, 0, 9, 9}, hangUp: true, want: ReasonHungUp},
		"gone":             {hangUp: true, want: ReasonHungUp},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b, a, l := dialed(t)
				defer b.Close()
				defer l.Close()
				go a.swallow()
				go func() {
					a.send('Z', []byte("unknown, and skipped by its length"))
					a.send('A', good)
					_, _ = a.spk.Write(c.bad)
					if c.hangUp {
						_ = a.spk.Close()
					}
				}()
				if o := <-l.Out(); !bytes.Equal(o.PCM, good) {
					t.Errorf("heard %v", o)
				}
				start := time.Now()
				select {
				case o := <-l.Out():
					t.Errorf("heard %v of the bad frame", o)
				case end := <-l.Done():
					if took := time.Since(start); end.Reason != c.want || took != c.waits {
						t.Errorf("ended with %q after %v, want %q after %v", end.Reason, took, c.want, c.waits)
					}
				case <-time.After(time.Minute):
					t.Error("the call goes on")
				}
			})
		})
	}
}

// Guards against an agent that sends where it has nothing to say: a new agy
// with another use of the microphone connection.
func TestMicrophoneConnectionSpeaks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, a, l := dialed(t)
		defer b.Close()
		defer l.Close()
		go a.swallow()
		_, _ = a.mic.Write([]byte("hello"))
		if end := <-l.Done(); end.Reason != ReasonChanged {
			t.Errorf("ended with %q", end.Reason)
		}
	})
}

// Guards against an agent that waits for ever for the end of a sentence, because
// the stream stops in a pause, and against one that answers seconds late after a
// stall of the network.
func TestMicrophoneStream(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, a, l := dialed(t)
		defer b.Close()
		defer l.Close()
		read := func(d time.Duration) []byte {
			buf := make([]byte, int(d/FrameEvery)*FrameBytes)
			if _, err := io.ReadFull(a.mic, buf); err != nil {
				t.Fatal(err)
			}
			return buf
		}
		read(100 * time.Millisecond) // what waited while the speaker connected
		start := time.Now()
		time.Sleep(100 * time.Millisecond) // sleep-ok: the bubble's virtual clock; an agent that is late gets what it missed
		if got := read(2 * time.Second); len(bytes.Trim(got, "\x00")) != 0 {
			t.Error("the pause is not silent")
		}
		if took := time.Since(start); took < 1900*time.Millisecond || took > 2*time.Second {
			t.Errorf("2 s of silence took %v", took)
		}

		// Three seconds at once, each with its own sample: the last is heard.
		var burst []byte
		for s := range 3 {
			burst = append(burst, bytes.Repeat([]byte{byte(s + 1), 0}, MicBuffer/2)...)
		}
		for len(burst) > 0 { // frames as a phone sends them
			l.Mic(burst[:3200])
			burst = burst[3200:]
		}
		got := read(1500 * time.Millisecond)
		if n := bytes.Count(got, []byte{3, 0}); n != MicBuffer/2 || bytes.Contains(got, []byte{2, 0}) {
			t.Errorf("heard %d samples of the last second, want %d, and nothing older", n, MicBuffer/2)
		}
		if s := l.Stats(); s.Up != MicBuffer || s.Dropped != 2*MicBuffer {
			t.Errorf("stats %+v", s)
		}
	})
}

// Guards against a daemon that blocks, or keeps all sound, for an agent that no
// longer reads, and a call that stays on with it.
func TestAgentStopsReading(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, _, l := dialed(t)
		defer b.Close()
		defer l.Close()
		start := time.Now()
		for range 1000 {
			l.Mic(make([]byte, 3200))
		}
		if took := time.Since(start); took != 0 || len(l.up) > MicBuffer {
			t.Errorf("took %v, keeps %d bytes", took, len(l.up))
		}
		end := <-l.Done()
		if took := time.Since(start); end.Reason != ReasonFailed || took > wordTime {
			t.Errorf("ended with %q after %v", end.Reason, took)
		}
	})
}

// Guards against old words after an interruption, and against sound that piles
// up while nobody takes it.
func TestClearDropsWhatWaits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b, a, l := dialed(t)
		defer b.Close()
		defer l.Close()
		go a.swallow()
		second := func(v byte) []byte { return bytes.Repeat([]byte{v, 0}, DownRate) }
		for v := range byte(5) {
			a.send('A', second(v+1))
		}
		synctest.Wait()
		if l.size > OutBuffer {
			t.Errorf("%d bytes wait", l.size)
		}
		a.send('C', nil)
		a.send('A', second(9))
		synctest.Wait()
		if o := <-l.Out(); !o.Clear {
			t.Errorf("first comes %d bytes of %d", len(o.PCM), o.PCM[0])
		}
		if o := <-l.Out(); o.Clear || o.PCM[0] != 9 {
			t.Errorf("then comes %v", o.Clear)
		}
		// A Clear is not lost when much sound follows it.
		a.send('C', nil)
		for range 4 {
			a.send('A', second(7))
		}
		synctest.Wait()
		if o := <-l.Out(); !o.Clear {
			t.Error("the Clear is gone")
		}
	})
}
